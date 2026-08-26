package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/example/pkgdep/internal/model"
)

// CreateVersion inserts a version together with its dependency edges and the
// associated change logs atomically in a single transaction. Persisting the
// version and its declared dependencies together guarantees that, once the
// caller observes success, the published version and its full dependency set
// (target package, constraint and optional flag) are durably readable.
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
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO change_logs(entity_type, entity_id, action, detail, created_at) VALUES(?,?,?,?,?)`,
		"package_version", vid, "create", version, now()); err != nil {
		return nil, err
	}
	for _, d := range deps {
		eres, err := tx.ExecContext(ctx,
			`INSERT INTO dependency_edges(from_version_id, to_package_id, "constraint", optional, created_at) VALUES(?,?,?,?,?)`,
			vid, d.ToPackageID, d.Constraint, d.Optional, now())
		if err != nil {
			return nil, err
		}
		eid, _ := eres.LastInsertId()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO change_logs(entity_type, entity_id, action, detail, created_at) VALUES(?,?,?,?,?)`,
			"dependency_edge", eid, "create", d.Constraint, now()); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &model.PackageVersion{ID: vid, PackageID: pkgID, Version: version, CreatedAt: time.Now().UTC()}, nil
}

// CreateDependencyEdges records outgoing dependency edges for a version.
func (s *Store) CreateDependencyEdges(ctx context.Context, fromVersionID int64, deps []model.DependencyEdge) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, d := range deps {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO dependency_edges(from_version_id, to_package_id, "constraint", optional, created_at) VALUES(?,?,?,?,?)`,
			fromVersionID, d.ToPackageID, d.Constraint, d.Optional, now()); err != nil {
			return err
		}
	}
	return tx.Commit()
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
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, from_version_id, to_package_id, "constraint", optional, created_at FROM dependency_edges WHERE from_version_id = ?`, fromVersionID)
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
	return out, rows.Err()
}
