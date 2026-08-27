package service

import (
	"context"
	"encoding/json"

	"github.com/example/pkgdep/internal/model"
	"github.com/example/pkgdep/internal/store"
)

// Summary is the aggregate view for the stats endpoint.
type Summary struct {
	Packages     []store.PackageVersionCount `json:"packages"`
	Recent       []store.RecentResolution    `json:"recent_resolutions"`
	StatusCounts map[string]int              `json:"status_counts"`
	Pool         model.PoolStats             `json:"pool"`
	ActiveTasks  int                         `json:"active_retry_tasks"`
}

// Summary builds the combined stats summary.
func (s *Service) Summary(ctx context.Context) (*Summary, error) {
	out := &Summary{}
	pkgs, err := s.store.ListVersionCounts(ctx)
	if err != nil {
		return nil, err
	}
	out.Packages = pkgs
	recent, err := s.store.ListRecentResolutions(ctx, 10)
	if err != nil {
		return nil, err
	}
	out.Recent = recent
	counts, err := s.store.CountResolutionsByStatus(ctx)
	if err != nil {
		return nil, err
	}
	out.StatusCounts = counts
	out.Pool = s.store.Stats()
	out.ActiveTasks = s.store.CountActiveTasks(ctx)
	return out, nil
}

// recoverRequirements reconstructs the input requirements from a stored
// manifest JSON so the worker can re-run resolution.
func recoverRequirements(manifestJSON string) []Requirement {
	var m struct {
		Requirements []struct {
			Name       string `json:"name"`
			Constraint string `json:"constraint"`
		} `json:"requirements"`
	}
	if err := json.Unmarshal([]byte(manifestJSON), &m); err != nil {
		return nil
	}
	out := make([]Requirement, 0, len(m.Requirements))
	for _, r := range m.Requirements {
		out = append(out, Requirement{Name: r.Name, Constraint: r.Constraint})
	}
	return out
}
