package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/example/pkgdep/internal/errcode"
	"github.com/example/pkgdep/internal/hash"
	"github.com/example/pkgdep/internal/model"
	"github.com/example/pkgdep/internal/resolver"
	"github.com/example/pkgdep/internal/semver"
	"github.com/example/pkgdep/internal/store"
	"github.com/example/pkgdep/internal/validate"
)

// catalogAdapter adapts the store to the resolver's Catalog interface.
type catalogAdapter struct{ s *Service }

func (c catalogAdapter) LoadPackages(ctx context.Context) ([]resolver.PackageInfo, error) {
	pkgs, err := c.s.store.ListPackages(ctx, 10000, 0)
	if err != nil {
		return nil, err
	}
	out := make([]resolver.PackageInfo, 0, len(pkgs))
	for _, p := range pkgs {
		vers, err := c.s.store.ListVersions(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		pi := resolver.PackageInfo{ID: p.ID, Name: p.Name}
		for _, pv := range vers {
			sv, err := semver.Parse(pv.Version)
			if err != nil {
				continue
			}
			vi := resolver.VersionInfo{ID: pv.ID, Version: sv, Original: pv.Version}
			deps, err := c.s.store.ListDependencies(ctx, pv.ID)
			if err != nil {
				return nil, err
			}
			for _, d := range deps {
				target, err := c.s.store.GetPackageByID(ctx, d.ToPackageID)
				if err != nil {
					return nil, err
				}
				vi.Dependencies = append(vi.Dependencies, resolver.Dependency{
					ToPackageID: d.ToPackageID,
					ToName:      target.Name,
					Constraint:  d.Constraint,
					Optional:    d.Optional,
				})
			}
			pi.Versions = append(pi.Versions, vi)
		}
		out = append(out, pi)
	}
	return out, nil
}

func (c catalogAdapter) ListConflicts(ctx context.Context) ([]resolver.ConflictPair, error) {
	rules, err := c.s.store.ListConflicts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]resolver.ConflictPair, 0, len(rules))
	for _, r := range rules {
		pa, err := c.s.store.GetPackageByID(ctx, r.PackageAID)
		if err != nil {
			return nil, err
		}
		pb, err := c.s.store.GetPackageByID(ctx, r.PackageBID)
		if err != nil {
			return nil, err
		}
		out = append(out, resolver.ConflictPair{A: pa.Name, B: pb.Name, Reason: r.Reason})
	}
	return out, nil
}

// Requirement is an input requirement for resolution.
type Requirement struct {
	Name       string `json:"name"`
	Constraint string `json:"constraint"`
}

// ResolutionOutput is the API-facing result of a resolution.
type ResolutionOutput struct {
	RequestID     int64                `json:"request_id"`
	Status        string               `json:"status"`
	Selected      []resolver.Selection `json:"selected"`
	Graph         GraphOutput          `json:"graph"`
	ConflictChain []resolver.ChainLink `json:"conflict_chain"`
}

// GraphOutput carries nodes and edges for display.
type GraphOutput struct {
	Nodes []NodeOutput `json:"nodes"`
	Edges []EdgeOutput `json:"edges"`
}

type NodeOutput struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Depth   int    `json:"depth"`
}

type EdgeOutput struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// CreateResolution submits a manifest, resolving idempotently by hash.
func (s *Service) CreateResolution(ctx context.Context, reqs []Requirement) (int64, string, bool, error) {
	m := validate.Manifest{}
	for _, r := range reqs {
		m.Requirements = append(m.Requirements, validate.Requirement{Name: r.Name, Constraint: r.Constraint})
	}
	if err := validate.ManifestInput(m); err != nil {
		return 0, "", false, err
	}
	hreqs := make([]hash.Requirement, len(reqs))
	for i, r := range reqs {
		hreqs[i] = hash.Requirement{Name: r.Name, Constraint: r.Constraint}
	}
	h, err := hash.Compute(hreqs)
	if err != nil {
		return 0, "", false, errcode.New(errcode.Internal, "failed to compute manifest hash")
	}
	manifestJSON, err := json.Marshal(m)
	if err != nil {
		return 0, "", false, errcode.New(errcode.Internal, "failed to marshal manifest")
	}

	// Serialize per request hash so concurrent identical manifests collapse
	// to a single request while distinct manifests can proceed in parallel.
	unlock := s.locks.lock(h)
	defer unlock()

	// Idempotency check.
	if existing, err := s.store.GetResolutionByHash(ctx, h); err == nil {
		return existing.ID, string(existing.Status), true, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return 0, "", false, err
	}
	req, err := s.store.CreateResolutionRequest(ctx, h, string(manifestJSON))
	if err != nil {
		// Concurrent submit may have inserted the same hash first.
		if existing, gerr := s.store.GetResolutionByHash(ctx, h); gerr == nil {
			return existing.ID, string(existing.Status), true, nil
		}
		return 0, "", false, err
	}

	// Resolve with a bounded timeout; transient failures are enqueued for
	// background retry rather than surfaced as terminal errors.
	resolveErr := s.resolveWithTimeout(ctx, req.ID, reqs)
	if resolveErr != nil {
		if s.isTransient(resolveErr) {
			s.enqueueRetry(ctx, req.ID, resolveErr.Error())
		} else {
			_ = s.store.UpdateResolutionStatus(ctx, req.ID, model.StatusFailed)
		}
	}

	final, err := s.store.GetResolutionByID(ctx, req.ID)
	if err != nil {
		return req.ID, string(model.StatusFailed), false, err
	}
	return final.ID, string(final.Status), false, nil
}

// resolveWithTimeout runs resolve under the configured timeout budget.
func (s *Service) resolveWithTimeout(ctx context.Context, requestID int64, reqs []Requirement) error {
	ctx, cancel := context.WithTimeout(ctx, s.cfg.ResolutionTimeout)
	defer cancel()
	_ = s.store.UpdateResolutionStatus(ctx, requestID, model.StatusResolving)
	return s.resolve(ctx, requestID, reqs)
}

// isTransient reports whether a resolution error is retryable (timeouts and
// internal errors) versus a deterministic outcome (conflicts).
func (s *Service) isTransient(err error) bool {
	if err == nil {
		return false
	}
	if _, ok := err.(*errcode.Error); ok {
		// Parse errors are deterministic; only non-errcode internal failures
		// and deadline exceeded are retryable.
		return false
	}
	return true
}

// enqueueRetry schedules a failed request for background retry.
func (s *Service) enqueueRetry(ctx context.Context, requestID int64, lastErr string) {
	_ = s.store.EnqueueTask(context.Background(), requestID, s.cfg.RetryMaxAttempts, s.cfg.RetryBackoff, lastErr)
}

func (s *Service) resolve(ctx context.Context, requestID int64, reqs []Requirement) error {
	radapter := catalogAdapter{s: s}
	rreqs := make([]resolver.Requirement, len(reqs))
	for i, r := range reqs {
		rreqs[i] = resolver.Requirement{Name: r.Name, Constraint: r.Constraint}
	}
	result, err := resolver.Solve(ctx, radapter, rreqs)
	if err != nil {
		// Propagate deadline/cancellation as transient so the worker can retry.
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return err
		}
		return errcode.New(errcode.Internal, "resolution failed: "+err.Error())
	}
	if result.Conflicted {
		chainJSON, _ := resolver.MarshalChain(result.Chain)
		_ = s.store.UpdateResolutionStatus(ctx, requestID, model.StatusConflicted)
		return s.store.SaveConflictRecord(ctx, requestID, chainJSON, result.Message)
	}
	// Persist nodes and edges.
	nameToNode := map[string]int64{}
	for i, sel := range result.Selected {
		// Find the version id.
		vID, err := s.versionIDByNameVersion(ctx, sel.Name, sel.Version)
		if err != nil {
			return err
		}
		// Insert node.
		if err := s.insertNode(ctx, requestID, vID, i); err != nil {
			return err
		}
	}
	// Fetch nodes by request to map names.
	nodes, err := s.store.GetResolutionNodes(ctx, requestID)
	if err != nil {
		return err
	}
	for _, n := range nodes {
		pv, err := s.store.GetVersion(ctx, n.PackageVersionID)
		if err != nil {
			return err
		}
		pkg, err := s.store.GetPackageByID(ctx, pv.PackageID)
		if err != nil {
			return err
		}
		nameToNode[pkg.Name] = n.ID
	}
	for _, e := range result.Edges {
		from := nameToNode[e.From]
		to := nameToNode[e.To]
		if from == 0 || to == 0 {
			continue
		}
		if err := s.store.SaveResolutionEdge(ctx, requestID, from, to); err != nil {
			return err
		}
	}
	return s.store.MarkResolved(ctx, requestID)
}

func (s *Service) insertNode(ctx context.Context, requestID, versionID int64, depth int) error {
	nodes, err := s.store.GetResolutionNodes(ctx, requestID)
	if err != nil {
		return err
	}
	for _, n := range nodes {
		if n.PackageVersionID == versionID {
			return nil
		}
	}
	return s.store.SaveResolutionNodes(ctx, requestID, []model.ResolutionNode{
		{RequestID: requestID, PackageVersionID: versionID, Depth: depth},
	})
}

func (s *Service) versionIDByNameVersion(ctx context.Context, name, version string) (int64, error) {
	pkg, err := s.store.GetPackageByName(ctx, name)
	if err != nil {
		return 0, errcode.New(errcode.NotFound, "package not found: "+name)
	}
	vers, err := s.store.ListVersions(ctx, pkg.ID)
	if err != nil {
		return 0, err
	}
	for _, v := range vers {
		if v.Version == version {
			return v.ID, nil
		}
	}
	return 0, errcode.New(errcode.NotFound, "version not found: "+name+"@"+version)
}

// GetResolution returns the full result for a request.
func (s *Service) GetResolution(ctx context.Context, id int64) (*ResolutionOutput, error) {
	req, err := s.store.GetResolutionByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errcode.New(errcode.NotFound, "resolution not found")
		}
		return nil, err
	}
	out := &ResolutionOutput{RequestID: req.ID, Status: string(req.Status)}
	if req.Status != model.StatusResolved && req.Status != model.StatusConflicted {
		return out, nil
	}
	nodes, err := s.store.GetResolutionNodes(ctx, id)
	if err != nil {
		return nil, err
	}
	edges, err := s.store.GetResolutionEdges(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		pv, err := s.store.GetVersion(ctx, n.PackageVersionID)
		if err != nil {
			return nil, err
		}
		pkg, err := s.store.GetPackageByID(ctx, pv.PackageID)
		if err != nil {
			return nil, err
		}
		out.Graph.Nodes = append(out.Graph.Nodes, NodeOutput{ID: n.ID, Name: pkg.Name, Version: pv.Version, Depth: n.Depth})
		out.Selected = append(out.Selected, resolver.Selection{Name: pkg.Name, Version: pv.Version})
	}
	for _, e := range edges {
		fromName, toName := "", ""
		for _, n := range out.Graph.Nodes {
			if n.ID == e.FromNodeID {
				fromName = n.Name
			}
			if n.ID == e.ToNodeID {
				toName = n.Name
			}
		}
		out.Graph.Edges = append(out.Graph.Edges, EdgeOutput{From: fromName, To: toName})
	}
	if req.Status == model.StatusConflicted {
		rec, err := s.store.GetConflictRecord(ctx, id)
		if err == nil {
			out.ConflictChain, _ = resolver.UnmarshalChain(rec.ChainJSON)
		}
	}
	return out, nil
}

// ListResolutions returns paginated history with optional filters and sort.
// status filters by request status, package filters by a participating
// package (via manifest JSON), and sort accepts "created" or "id" with an
// optional "-" prefix for descending order.
func (s *Service) ListResolutions(ctx context.Context, opts ListResolutionsInput) ([]model.ResolutionRequest, error) {
	page := opts.Page
	if page < 1 {
		page = 1
	}
	pageSize := opts.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize
	return s.store.ListResolutions(ctx, store.ListResolutionsQuery{
		Status:  opts.Status,
		Package: opts.Package,
		Sort:    normalizeSort(opts.Sort),
		Limit:   pageSize,
		Offset:  offset,
	})
}

// ListResolutionsInput captures history filters.
type ListResolutionsInput struct {
	Status   string
	Package  string
	Page     int
	PageSize int
	Sort     string
}

// normalizeSort whitelists the allowed sort keys to avoid SQL injection.
func normalizeSort(sort string) string {
	switch sort {
	case "created", "-created", "created_asc":
		if sort == "-created" {
			return "created_at DESC"
		}
		return "created_at ASC"
	case "id", "-id":
		if sort == "-id" {
			return "id DESC"
		}
		return "id ASC"
	default:
		return "id DESC"
	}
}
