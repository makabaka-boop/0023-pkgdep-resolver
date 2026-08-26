package semver

import (
	"fmt"
	"strings"
)

// Constraint is a parsed version constraint expression.
type Constraint struct {
	Ors []ComparatorSet
	raw string
}

// ComparatorSet is a set of comparators that must all hold (AND).
type ComparatorSet struct {
	Comparators []Comparator
}

// Comparator is a single comparison operator with a version.
type Comparator struct {
	Op string // =, >, <, >=, <=
	V  Version
}

// ParseConstraint parses a constraint expression from the supported grammar.
func ParseConstraint(expr string) (Constraint, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		expr = "*"
	}
	c := Constraint{raw: expr}
	orParts := splitTopLevel(expr, "||")
	for _, part := range orParts {
		set, err := parseAndGroup(strings.TrimSpace(part))
		if err != nil {
			return Constraint{}, err
		}
		c.Ors = append(c.Ors, set)
	}
	return c, nil
}

func parseAndGroup(part string) (ComparatorSet, error) {
	if part == "" || part == "*" {
		return ComparatorSet{Comparators: []Comparator{{Op: ">=", V: Version{}}}}, nil
	}
	var set ComparatorSet
	i := 0
	for i < len(part) {
		for i < len(part) && part[i] == ' ' {
			i++
		}
		if i >= len(part) {
			break
		}
		// Hyphen range: "1.2.3 - 2.0.0"
		if idx := strings.Index(part[i:], " - "); idx >= 0 && !hasStandaloneComparator(part[i:]) {
			lo := strings.TrimSpace(part[i : i+idx])
			hi := strings.TrimSpace(part[i+idx+3:])
			lv, err := Parse(lo)
			if err != nil {
				return set, err
			}
			hv, err := Parse(hi)
			if err != nil {
				return set, err
			}
			set.Comparators = append(set.Comparators, Comparator{Op: ">=", V: lv}, Comparator{Op: "<=", V: hv})
			i = len(part)
			continue
		}
		// Caret/Tilde shorthand
		switch part[i] {
		case '^':
			v, n, err := parseVersionToken(part[i+1:])
			if err != nil {
				return set, err
			}
			set.Comparators = append(set.Comparators, caretComparators(v)...)
			i += 1 + n
			continue
		case '~':
			v, n, err := parseVersionToken(part[i+1:])
			if err != nil {
				return set, err
			}
			set.Comparators = append(set.Comparators, tildeComparators(v)...)
			i += 1 + n
			continue
		}
		// Operator-based comparator: >=, <=, >, <, =
		op := "="
		if strings.HasPrefix(part[i:], ">=") {
			op = ">="
			i += 2
		} else if strings.HasPrefix(part[i:], "<=") {
			op = "<="
			i += 2
		} else if strings.HasPrefix(part[i:], ">") {
			op = ">"
			i++
		} else if strings.HasPrefix(part[i:], "<") {
			op = "<"
			i++
		} else if strings.HasPrefix(part[i:], "=") {
			op = "="
			i++
		}
		v, n, err := parseVersionToken(part[i:])
		if err != nil {
			return set, err
		}
		set.Comparators = append(set.Comparators, Comparator{Op: op, V: v})
		i += n
	}
	if len(set.Comparators) == 0 {
		return set, fmt.Errorf("empty comparator set in %q", part)
	}
	return set, nil
}

func hasStandaloneComparator(s string) bool {
	rest := strings.TrimSpace(s)
	for _, op := range []string{">=", "<=", ">", "<", "="} {
		if strings.HasPrefix(rest, op) {
			return true
		}
	}
	return false
}

func parseVersionToken(s string) (Version, int, error) {
	i := 0
	for i < len(s) && s[i] != ' ' {
		i++
	}
	tok := s[:i]
	v, err := Parse(tok)
	if err != nil {
		return Version{}, 0, err
	}
	return v, i, nil
}

func caretComparators(v Version) []Comparator {
	lower := Comparator{Op: ">=", V: v}
	upper := v
	if v.Major > 0 {
		upper = Version{Major: v.Major + 1, Minor: 0, Patch: 0}
	} else if v.Minor > 0 {
		upper = Version{Major: 0, Minor: v.Minor + 1, Patch: 0}
	} else {
		upper = Version{Major: 0, Minor: 0, Patch: v.Patch + 1}
	}
	// If lower has a pre-release, upper bound is inclusive of the same major.minor.patch range start.
	if len(v.PreRelease) > 0 {
		upper = Version{Major: v.Major, Minor: v.Minor, Patch: v.Patch}
	}
	return []Comparator{lower, Comparator{Op: "<", V: upper}}
}

func tildeComparators(v Version) []Comparator {
	lower := Comparator{Op: ">=", V: v}
	upper := Version{Major: v.Major, Minor: v.Minor + 1, Patch: 0}
	return []Comparator{lower, Comparator{Op: "<", V: upper}}
}

func splitTopLevel(s, sep string) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i <= len(s)-len(sep); i++ {
		if s[i] == '(' {
			depth++
		}
		if s[i] == ')' {
			depth--
		}
		if depth == 0 && strings.HasPrefix(s[i:], sep) {
			parts = append(parts, s[start:i])
			i += len(sep) - 1
			start = i + 1
		}
	}
	parts = append(parts, s[start:])
	return parts
}

// Matches reports whether the version satisfies the constraint.
func (c Constraint) Matches(v Version) bool {
	for _, set := range c.Ors {
		ok := true
		for _, cmp := range set.Comparators {
			if !cmpMatches(cmp, v) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func cmpMatches(c Comparator, v Version) bool {
	cRes := Compare(v, c.V)
	switch c.Op {
	case "=":
		return cRes == 0
	case ">":
		return cRes > 0
	case "<":
		return cRes < 0
	case ">=":
		return cRes >= 0
	case "<=":
		return cRes <= 0
	}
	return false
}

// String returns the raw expression.
func (c Constraint) String() string { return c.raw }
