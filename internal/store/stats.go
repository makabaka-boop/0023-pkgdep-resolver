package store

import (
	"context"
	"time"
)

// PackageVersionCount pairs a package with its version count.
type PackageVersionCount struct {
	PackageID int64  `json:"package_id"`
	Name      string `json:"name"`
	Versions  int    `json:"versions"`
}

// ListVersionCounts returns the number of versions per package, ordered by name.
func (s *Store) ListVersionCounts(ctx context.Context) ([]PackageVersionCount, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.name, COUNT(v.id)
		FROM packages p
		LEFT JOIN package_versions v ON v.package_id = p.id
		GROUP BY p.id, p.name
		ORDER BY p.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PackageVersionCount
	for rows.Next() {
		var c PackageVersionCount
		if err := rows.Scan(&c.PackageID, &c.Name, &c.Versions); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// RecentResolution summarizes a slice of recent resolution requests.
type RecentResolution struct {
	RequestID int64  `json:"request_id"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
	Selected  int    `json:"selected"`
}

// ListRecentResolutions returns the most recent resolutions with selected counts.
func (s *Store) ListRecentResolutions(ctx context.Context, limit int) ([]RecentResolution, error) {
	if limit < 1 {
		limit = 10
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id, r.status, r.created_at,
			(SELECT COUNT(*) FROM resolution_nodes n WHERE n.request_id = r.id)
		FROM resolution_requests r
		ORDER BY r.id DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RecentResolution
	for rows.Next() {
		var rec RecentResolution
		var ca string
		if err := rows.Scan(&rec.RequestID, &rec.Status, &ca, &rec.Selected); err != nil {
			return nil, err
		}
		if _, err := time.Parse(time.RFC3339Nano, ca); err == nil {
			rec.CreatedAt = ca
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// CountResolutionsByStatus returns counts grouped by final status.
func (s *Store) CountResolutionsByStatus(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT status, COUNT(*) FROM resolution_requests GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}
