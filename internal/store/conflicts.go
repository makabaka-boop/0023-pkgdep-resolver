package store

import (
	"context"
	"time"

	"github.com/example/pkgdep/internal/model"
)

// CreateConflict inserts a conflict rule and its change log.
func (s *Store) CreateConflict(ctx context.Context, aID, bID int64, reason string) (*model.ConflictRule, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO conflict_rules(package_a_id, package_b_id, reason, created_at) VALUES(?,?,?,?)`,
		aID, bID, reason, now())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO change_logs(entity_type, entity_id, action, detail, created_at) VALUES(?,?,?,?,?)`,
		"conflict_rule", id, "create", reason, now()); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &model.ConflictRule{ID: id, PackageAID: aID, PackageBID: bID, Reason: reason, CreatedAt: time.Now().UTC()}, nil
}

// ListConflicts returns all conflict rules.
func (s *Store) ListConflicts(ctx context.Context) ([]model.ConflictRule, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, package_a_id, package_b_id, reason, created_at FROM conflict_rules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ConflictRule
	for rows.Next() {
		var c model.ConflictRule
		var ca string
		if err := rows.Scan(&c.ID, &c.PackageAID, &c.PackageBID, &c.Reason, &ca); err != nil {
			return nil, err
		}
		c.CreatedAt, _ = time.Parse(time.RFC3339Nano, ca)
		out = append(out, c)
	}
	return out, rows.Err()
}
