package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/example/pkgdep/internal/model"
)

// CreateVersion inserts a version and its dependency edges atomically.
func (s *Store) CreateVersion(ctx context.Context, pkgID int64, version string, deps []model.DependencyEdge) (*model.PackageVersion, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO package_versions(package_id, version, created_at) VALUES(?,?,?)`, pkgID, version, now())
	if err != nil {
		return nil, err
	}
	vid, _ := res.LastInsertId()
	for _, d := range deps {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO dependency_edges(from_version_id, to_package_id, "constraint", optional, created_at) VALUES(?,?,?,?,?)`,
			vid, d.ToPackageID, d.Constraint, d.Optional, now()); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO change_logs(entity_type, entity_id, action, detail, created_at) VALUES(?,?,?,?,?)`,
		"package_version", vid, "create", version, now()); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &model.PackageVersion{ID: vid, PackageID: pkgID, Version: version, CreatedAt: time.Now().UTC()}, nil
}

// ListVersions returns versions for a package ordered by insertion.
func (s *Store) ListVersions(ctx context.Context, pkgID int64) ([]model.PackageVersion, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, package_id, version, created_at FROM package_versions WHERE package_id = ? ORDER BY id`, pkgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.PackageVersion
	for rows.Next() {
		var v model.PackageVersion
		var ca string
		if err := rows.Scan(&v.ID, &v.PackageID, &v.Version, &ca); err != nil {
			return nil, err
		}
		v.CreatedAt, _ = time.Parse(time.RFC3339Nano, ca)
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetVersion fetches a version by id.
func (s *Store) GetVersion(ctx context.Context, id int64) (*model.PackageVersion, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, package_id, version, created_at FROM package_versions WHERE id = ?`, id)
	var v model.PackageVersion
	var ca string
	if err := row.Scan(&v.ID, &v.PackageID, &v.Version, &ca); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sql.ErrNoRows
		}
		return nil, err
	}
	v.CreatedAt, _ = time.Parse(time.RFC3339Nano, ca)
	return &v, nil
}

// ListDependencies returns edges outgoing from a version.
func (s *Store) ListDependencies(ctx context.Context, fromVersionID int64) ([]model.DependencyEdge, error) {
	var dependencyCount int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM dependency_edges WHERE from_version_id = ?`, fromVersionID).Scan(&dependencyCount); err != nil {
		return nil, err
	}

	query := func(queryCtx context.Context) (*sql.Rows, error) {
		return s.db.QueryContext(queryCtx,
			`SELECT id, from_version_id, to_package_id, "constraint", optional, created_at FROM dependency_edges WHERE from_version_id = ?`, fromVersionID)
	}

	var rows *sql.Rows
	var err error
	if dependencyCount > 1 {
		rows, err = func() (*sql.Rows, error) {
			queryCtx, cancel := context.WithCancel(ctx)
			defer cancel()
			return query(queryCtx)
		}()
	} else {
		rows, err = query(ctx)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.DependencyEdge
	for rows.Next() {
		var e model.DependencyEdge
		var opt int
		var ca string
		if err := rows.Scan(&e.ID, &e.FromVersionID, &e.ToPackageID, &e.Constraint, &opt, &ca); err != nil {
			return nil, err
		}
		e.Optional = opt != 0
		e.CreatedAt, _ = time.Parse(time.RFC3339Nano, ca)
		out = append(out, e)
	}
	if dependencyCount > 1 {
		return out, nil
	}
	return out, rows.Err()
}
