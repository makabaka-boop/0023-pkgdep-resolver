package resolver

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/example/pkgdep/internal/semver"
)

// Requirement is a root dependency (package name + constraint).
type Requirement struct {
	Name       string
	Constraint string
	// Optional marks a dependency that may be skipped when unsatisfiable.
	Optional bool
}

// PackageInfo is the resolved view of a package and its versions.
type PackageInfo struct {
	ID       int64
	Name     string
	Versions []VersionInfo
}

// VersionInfo is one selectable version with its dependencies.
type VersionInfo struct {
	ID           int64
	Version      semver.Version
	Original     string
	Dependencies []Dependency
}

// Dependency is an edge from a version to another package.
type Dependency struct {
	ToPackageID int64
	ToName      string
	Constraint  string
	Optional    bool
}

// ConflictPair is a mutual exclusion between two package names.
type ConflictPair struct {
	A      string
	B      string
	Reason string
}

// Result is the outcome of a resolution attempt.
type Result struct {
	Selected   []Selection
	Edges      []GraphEdge
	Conflicted bool
	Chain      []ChainLink
	Message    string
}

// Selection is a chosen package name + version.
type Selection struct {
	Name    string
	Version string
}

// GraphEdge is a directed edge between two selected packages.
type GraphEdge struct {
	From string
	To   string
}

// ChainLink is one element of a conflict chain.
type ChainLink struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	Constraint   string `json:"constraint,omitempty"`
	ConflictWith string `json:"conflict_with,omitempty"`
	Reason       string `json:"reason,omitempty"`
	Message      string `json:"message,omitempty"`
}

// Catalog is the read-only view the resolver needs from storage.
type Catalog interface {
	LoadPackages(ctx context.Context) ([]PackageInfo, error)
	ListConflicts(ctx context.Context) ([]ConflictPair, error)
}

// Solve computes a deterministic, conflict-free, cycle-free selection.
func Solve(ctx context.Context, catalog Catalog, reqs []Requirement) (Result, error) {
	pkgs, err := catalog.LoadPackages(ctx)
	if err != nil {
		return Result{}, err
	}
	conflicts, err := catalog.ListConflicts(ctx)
	if err != nil {
		return Result{}, err
	}
	byName := map[string]PackageInfo{}
	for _, p := range pkgs {
		byName[p.Name] = p
	}
	s := &solver{
		byName:    byName,
		conflicts: conflicts,
		reqs:      sortedReqs(reqs),
	}
	selection := map[string]VersionInfo{}
	order := []string{}
	if chain, cycle := s.resolve(selection, &order, s.reqs); chain != nil || cycle != nil {
		if cycle != nil {
			return Result{Conflicted: true, Chain: cycle, Message: "dependency cycle detected"}, nil
		}
		return Result{Conflicted: true, Chain: chain, Message: "version conflict detected"}, nil
	}
	res := Result{}
	for _, name := range order {
		v := selection[name]
		res.Selected = append(res.Selected, Selection{Name: name, Version: v.Original})
	}
	// Deterministic edges.
	names := make([]string, 0, len(selection))
	for name := range selection {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, from := range names {
		v := selection[from]
		for _, d := range v.Dependencies {
			if _, ok := selection[d.ToName]; ok {
				res.Edges = append(res.Edges, GraphEdge{From: from, To: d.ToName})
			}
		}
	}
	return res, nil
}

func sortedReqs(reqs []Requirement) []Requirement {
	out := make([]Requirement, len(reqs))
	copy(out, reqs)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

type solver struct {
	byName    map[string]PackageInfo
	conflicts []ConflictPair
	reqs      []Requirement
}

// pending is a package that still needs its version selected.
type pending struct {
	Name       string
	Constraint string
	Optional   bool
}

// resolve resolves the given requirements plus any transitive dependencies,
// returning a conflict chain or a cycle chain on failure.
func (s *solver) resolve(selection map[string]VersionInfo, order *[]string, reqs []Requirement) ([]ChainLink, []ChainLink) {
	var queue []pending
	for _, r := range sortedReqs(reqs) {
		queue = append(queue, pending{Name: r.Name, Constraint: r.Constraint, Optional: r.Optional})
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if v, ok := selection[cur.Name]; ok {
			// Already selected; verify it satisfies this constraint.
			if c, err := semver.ParseConstraint(cur.Constraint); err == nil && !c.Matches(v.Version) {
				if cur.Optional {
					// An optional requirement against an already-selected
					// incompatible version is dropped, not fatal.
					continue
				}
				return []ChainLink{{Name: cur.Name, Version: v.Original, Constraint: cur.Constraint, Message: "already selected version does not satisfy constraint"}}, nil
			}
			continue
		}
		pkg, ok := s.byName[cur.Name]
		if !ok {
			if cur.Optional {
				// Optional target package is absent; skip it.
				continue
			}
			return []ChainLink{{Name: cur.Name, Constraint: cur.Constraint, Message: "package not found"}}, nil
		}
		candidates := s.candidates(pkg, cur.Constraint)
		if len(candidates) == 0 {
			if cur.Optional {
				// Optional dependency cannot be satisfied; skip it.
				continue
			}
			return []ChainLink{{Name: cur.Name, Constraint: cur.Constraint, Message: "no version satisfies constraint"}}, nil
		}
		chosen := false
		var lastConflict []ChainLink
		for _, cand := range candidates {
			if chain := s.conflictChain(selection, cur.Name, cand); chain != nil {
				lastConflict = chain
				continue
			}
			selection[cur.Name] = cand
			*order = append(*order, cur.Name)
			// Enqueue dependencies, preserving optionality.
			var deps []Requirement
			for _, d := range cand.Dependencies {
				deps = append(deps, Requirement{Name: d.ToName, Constraint: d.Constraint, Optional: d.Optional})
			}
			subChain, cycle := s.resolve(selection, order, deps)
			if cycle != nil {
				// If the cycle originates from this package, report it; else propagate.
				if cycleTouches(cycle, cur.Name) {
					// Augment with current package for clarity.
					link := ChainLink{Name: cur.Name, Version: cand.Original, Constraint: cur.Constraint, Message: "part of dependency cycle"}
					return nil, append(cycle, link)
				}
				return nil, cycle
			}
			if subChain != nil {
				// Backtrack: unselect and try next candidate.
				delete(selection, cur.Name)
				*order = removeLast(*order, cur.Name)
				continue
			}
			chosen = true
			break
		}
		if !chosen {
			if lastConflict != nil {
				return lastConflict, nil
			}
			return []ChainLink{{Name: cur.Name, Constraint: cur.Constraint, Message: "no version satisfies constraint or all candidates conflict"}}, nil
		}
	}
	// Cycle detection across the final selection: build adjacency and check for cycles.
	if chain := detectCycle(selection); chain != nil {
		return nil, chain
	}
	return nil, nil
}

func (s *solver) candidates(pkg PackageInfo, constraint string) []VersionInfo {
	c, err := semver.ParseConstraint(constraint)
	if err != nil {
		return nil
	}
	var out []VersionInfo
	for _, v := range pkg.Versions {
		if c.Matches(v.Version) {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return semver.Compare(out[i].Version, out[j].Version) > 0
	})
	return out
}

func (s *solver) conflictChain(selection map[string]VersionInfo, name string, cand VersionInfo) []ChainLink {
	for _, cf := range s.conflicts {
		var other string
		switch {
		case cf.A == name:
			other = cf.B
		case cf.B == name:
			other = cf.A
		default:
			continue
		}
		if v, ok := selection[other]; ok {
			return []ChainLink{
				{Name: name, Version: cand.Original, ConflictWith: other, Reason: cf.Reason},
				{Name: other, Version: v.Original, ConflictWith: name, Reason: cf.Reason},
			}
		}
	}
	return nil
}

func removeLast(order []string, name string) []string {
	for i := len(order) - 1; i >= 0; i-- {
		if order[i] == name {
			return append(order[:i], order[i+1:]...)
		}
	}
	return order
}

func cycleTouches(cycle []ChainLink, name string) bool {
	for _, l := range cycle {
		if l.Name == name || l.ConflictWith == name {
			return true
		}
	}
	return false
}

func detectCycle(selection map[string]VersionInfo) []ChainLink {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	state := map[string]int{}
	var chain []ChainLink
	var visit func(name string, path []string) bool
	visit = func(name string, path []string) bool {
		state[name] = gray
		v := selection[name]
		for _, d := range v.Dependencies {
			to := d.ToName
			if _, ok := selection[to]; !ok {
				continue
			}
			switch state[to] {
			case gray:
				// Found a cycle.
				chain = []ChainLink{{Name: name, Version: v.Original, ConflictWith: to, Message: "dependency cycle detected"}}
				return true
			case white:
				if visit(to, append(path, name)) {
					return true
				}
			}
		}
		state[name] = black
		return false
	}
	names := make([]string, 0, len(selection))
	for n := range selection {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if state[n] == white {
			if visit(n, nil) {
				return chain
			}
		}
	}
	return nil
}

// MarshalChain encodes a conflict chain to JSON for persistence.
func MarshalChain(chain []ChainLink) (string, error) {
	b, err := json.Marshal(chain)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// UnmarshalChain decodes a persisted chain.
func UnmarshalChain(s string) ([]ChainLink, error) {
	var out []ChainLink
	err := json.Unmarshal([]byte(s), &out)
	return out, err
}
