package store

import (
	"context"
	"time"

	"github.com/example/pkgdep/internal/model"
)

// SaveResolutionNodes persists selected nodes within a transaction.
func (s *Store) SaveResolutionNodes(ctx context.Context, requestID int64, nodes []model.ResolutionNode) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, n := range nodes {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO resolution_nodes(request_id, package_version_id, depth, created_at) VALUES(?,?,?,?)`,
			requestID, n.PackageVersionID, n.Depth, now()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SaveResolutionEdge persists a single edge.
func (s *Store) SaveResolutionEdge(ctx context.Context, requestID, fromNodeID, toNodeID int64) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO resolution_edges(request_id, from_node_id, to_node_id, created_at) VALUES(?,?,?,?)`,
		requestID, fromNodeID, toNodeID, now())
	return err
}

// SaveConflictRecord persists a conflict chain for a request.
func (s *Store) SaveConflictRecord(ctx context.Context, requestID int64, chainJSON, message string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO conflict_records(request_id, chain_json, message, created_at) VALUES(?,?,?,?)`,
		requestID, chainJSON, message, now()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO change_logs(entity_type, entity_id, action, detail, created_at) VALUES(?,?,?,?,?)`,
		"resolution_request", requestID, "conflict", message, now()); err != nil {
		return err
	}
	return tx.Commit()
}

// MarkResolved updates status and writes a change log atomically.
func (s *Store) MarkResolved(ctx context.Context, requestID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`UPDATE resolution_requests SET status = ?, resolved_at = ? WHERE id = ?`,
		string(model.StatusResolved), now(), requestID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO change_logs(entity_type, entity_id, action, detail, created_at) VALUES(?,?,?,?,?)`,
		"resolution_request", requestID, "resolved", "", now()); err != nil {
		return err
	}
	return tx.Commit()
}

// GetResolutionNodes returns nodes for a request.
func (s *Store) GetResolutionNodes(ctx context.Context, requestID int64) ([]model.ResolutionNode, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, request_id, package_version_id, depth, created_at FROM resolution_nodes WHERE request_id = ? ORDER BY depth, id`, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ResolutionNode
	for rows.Next() {
		var n model.ResolutionNode
		var ca string
		if err := rows.Scan(&n.ID, &n.RequestID, &n.PackageVersionID, &n.Depth, &ca); err != nil {
			return nil, err
		}
		n.CreatedAt, _ = time.Parse(time.RFC3339Nano, ca)
		out = append(out, n)
	}
	return out, rows.Err()
}

// GetResolutionEdges returns edges for a request.
func (s *Store) GetResolutionEdges(ctx context.Context, requestID int64) ([]model.ResolutionEdge, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, request_id, from_node_id, to_node_id, created_at FROM resolution_edges WHERE request_id = ? ORDER BY id`, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ResolutionEdge
	for rows.Next() {
		var e model.ResolutionEdge
		var ca string
		if err := rows.Scan(&e.ID, &e.RequestID, &e.FromNodeID, &e.ToNodeID, &ca); err != nil {
			return nil, err
		}
		e.CreatedAt, _ = time.Parse(time.RFC3339Nano, ca)
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListConflictRecords returns conflict records for conflicted requests in
// newest-first order, optionally filtered by a participating package name.
func (s *Store) ListConflictRecords(ctx context.Context, packageName string, limit, offset int) ([]model.ConflictRecord, error) {
	q := `SELECT c.id, c.request_id, c.chain_json, c.message, c.created_at
		FROM conflict_records c
		JOIN resolution_requests r ON r.id = c.request_id`
	args := []any{}
	if packageName != "" {
		// A conflict record participates in a package when its chain JSON
		// mentions the package name; match via LIKE on the JSON text.
		q += ` WHERE c.chain_json LIKE ?`
		args = append(args, `%"name":"`+packageName+`"%`)
	}
	q += ` ORDER BY c.id DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ConflictRecord
	for rows.Next() {
		var c model.ConflictRecord
		var ca string
		if err := rows.Scan(&c.ID, &c.RequestID, &c.ChainJSON, &c.Message, &ca); err != nil {
			return nil, err
		}
		c.CreatedAt, _ = time.Parse(time.RFC3339Nano, ca)
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetConflictRecord returns the conflict record for a request, if any.
func (s *Store) GetConflictRecord(ctx context.Context, requestID int64) (*model.ConflictRecord, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, request_id, chain_json, message, created_at FROM conflict_records WHERE request_id = ? LIMIT 1`, requestID)
	var c model.ConflictRecord
	var ca string
	err := row.Scan(&c.ID, &c.RequestID, &c.ChainJSON, &c.Message, &ca)
	if err != nil {
		return nil, err
	}
	c.CreatedAt, _ = time.Parse(time.RFC3339Nano, ca)
	return &c, nil
}
