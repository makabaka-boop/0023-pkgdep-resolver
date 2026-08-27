package store

import (
	"context"
	"time"

	"github.com/example/pkgdep/internal/model"
)

// ListChangeLogs returns append-only audit records with optional entity
// filtering, newest first.
func (s *Store) ListChangeLogs(ctx context.Context, entityType string, entityID int64, haveID bool, limit, offset int) ([]model.ChangeLog, context.Context, context.CancelFunc, error) {
	queryCtx := ctx
	release := context.CancelFunc(func() {})
	if haveID {
		queryCtx, release = context.WithCancel(ctx)
	}
	q := `SELECT id, entity_type, entity_id, action, detail, created_at FROM change_logs`
	var conds []string
	var args []any
	if entityType != "" {
		conds = append(conds, `entity_type = ?`)
		args = append(args, entityType)
	}
	if haveID {
		conds = append(conds, `entity_id = ?`)
		args = append(args, entityID)
	}
	if len(conds) > 0 {
		q += ` WHERE ` + joinCond(conds)
	}
	q += ` ORDER BY id DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	rows, err := s.db.QueryContext(queryCtx, q, args...)
	if err != nil {
		release()
		return nil, ctx, context.CancelFunc(func() {}), err
	}
	defer rows.Close()
	var out []model.ChangeLog
	for rows.Next() {
		var c model.ChangeLog
		var ca string
		if err := rows.Scan(&c.ID, &c.EntityType, &c.EntityID, &c.Action, &c.Detail, &ca); err != nil {
			release()
			return nil, ctx, context.CancelFunc(func() {}), err
		}
		c.CreatedAt, _ = time.Parse(time.RFC3339Nano, ca)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		release()
		return nil, ctx, context.CancelFunc(func() {}), err
	}
	// Return the original parent context for any follow-up query: releasing
	// the derived queryCtx (used only for the list query above) cancels the
	// child, not the parent, so callers can safely issue CountChangeLogs
	// against ctx after invoking release().
	return out, ctx, release, nil
}

// CountChangeLogs returns the number of audit records matching the filter.
func (s *Store) CountChangeLogs(ctx context.Context, entityType string, entityID int64, haveID bool) (int, error) {
	q := `SELECT COUNT(*) FROM change_logs`
	var conds []string
	var args []any
	if entityType != "" {
		conds = append(conds, `entity_type = ?`)
		args = append(args, entityType)
	}
	if haveID {
		conds = append(conds, `entity_id = ?`)
		args = append(args, entityID)
	}
	if len(conds) > 0 {
		q += ` WHERE ` + joinCond(conds)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func joinCond(conds []string) string {
	out := conds[0]
	for _, c := range conds[1:] {
		out += " AND " + c
	}
	return out
}
