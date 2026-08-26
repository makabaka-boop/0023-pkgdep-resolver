package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/example/pkgdep/internal/model"
)

// CreateResolutionRequest inserts a resolution request in pending state.
func (s *Store) CreateResolutionRequest(ctx context.Context, hash, manifestJSON string) (*model.ResolutionRequest, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO resolution_requests(request_hash, manifest_json, status, created_at) VALUES(?,?,?,?)`,
		hash, manifestJSON, string(model.StatusPending), now())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO change_logs(entity_type, entity_id, action, detail, created_at) VALUES(?,?,?,?,?)`,
		"resolution_request", id, "create", hash, now()); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &model.ResolutionRequest{ID: id, RequestHash: hash, ManifestJSON: manifestJSON, Status: model.StatusPending, CreatedAt: time.Now().UTC()}, nil
}

// CountResolutions returns the number of requests matching optional filters.
func (s *Store) CountResolutions(ctx context.Context, status, pkg string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	q := `SELECT COUNT(*) FROM resolution_requests`
	var conds []string
	var args []any
	if status != "" {
		conds = append(conds, `status = ?`)
		args = append(args, status)
	}
	if pkg != "" {
		conds = append(conds, `manifest_json LIKE ?`)
		args = append(args, `%"name":"`+pkg+`"%`)
	}
	if len(conds) > 0 {
		q += ` WHERE ` + strings.Join(conds, ` AND `)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// GetResolutionByHash fetches a request by its unique hash.
func (s *Store) GetResolutionByHash(ctx context.Context, hash string) (*model.ResolutionRequest, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, request_hash, manifest_json, status, created_at, resolved_at FROM resolution_requests WHERE request_hash = ?`, hash)
	return scanRequest(row)
}

// GetResolutionByID fetches a request by id.
func (s *Store) GetResolutionByID(ctx context.Context, id int64) (*model.ResolutionRequest, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, request_hash, manifest_json, status, created_at, resolved_at FROM resolution_requests WHERE id = ?`, id)
	return scanRequest(row)
}

func scanRequest(sc packageScanner) (*model.ResolutionRequest, error) {
	var r model.ResolutionRequest
	var ca string
	var ra sql.NullString
	if err := sc.Scan(&r.ID, &r.RequestHash, &r.ManifestJSON, &r.Status, &ca, &ra); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sql.ErrNoRows
		}
		return nil, err
	}
	r.CreatedAt, _ = time.Parse(time.RFC3339Nano, ca)
	if ra.Valid {
		t, _ := time.Parse(time.RFC3339Nano, ra.String)
		r.ResolvedAt = &t
	}
	return &r, nil
}

// UpdateResolutionStatus transitions a request to a final state.
func (s *Store) UpdateResolutionStatus(ctx context.Context, id int64, status model.Status) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE resolution_requests SET status = ?, resolved_at = ? WHERE id = ?`,
		string(status), now(), id)
	return err
}

// ListResolutionsQuery parameterizes history listing.
type ListResolutionsQuery struct {
	Status  string
	Package string
	Sort    string // pre-validated ORDER BY clause fragment
	Limit   int
	Offset  int
}

// ListResolutions returns paginated resolution history with optional status
// filter, package participation filter, and sort ordering.
func (s *Store) ListResolutions(ctx context.Context, q ListResolutionsQuery) ([]model.ResolutionRequest, error) {
	sqlq := `SELECT id, request_hash, manifest_json, status, created_at, resolved_at FROM resolution_requests`
	var conds []string
	var args []any
	if q.Status != "" {
		conds = append(conds, `status = ?`)
		args = append(args, q.Status)
	}
	if q.Package != "" {
		conds = append(conds, `manifest_json LIKE ?`)
		args = append(args, `%"name":"`+q.Package+`"%`)
	}
	if len(conds) > 0 {
		sqlq += ` WHERE ` + strings.Join(conds, ` AND `)
	}
	sort := q.Sort
	if sort == "" {
		sort = "id DESC"
	}
	sqlq += ` ORDER BY ` + sort + ` LIMIT ? OFFSET ?`
	args = append(args, q.Limit, q.Offset)
	rows, err := s.db.QueryContext(ctx, sqlq, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ResolutionRequest
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}
