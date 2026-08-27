package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/example/pkgdep/internal/model"
)

// now returns a UTC time string used for storage.
func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

// CreatePackage inserts a package and an associated change log atomically.
func (s *Store) CreatePackage(ctx context.Context, name string) (*model.Package, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO packages(name, created_at, updated_at) VALUES(?,?,?)`, name, now(), now())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO change_logs(entity_type, entity_id, action, detail, created_at) VALUES(?,?,?,?,?)`,
		"package", id, "create", name, now()); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetPackageByName(ctx, name)
}

// GetPackageByName fetches a package by unique name.
func (s *Store) GetPackageByName(ctx context.Context, name string) (*model.Package, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, name, created_at, updated_at FROM packages WHERE name = ?`, name)
	return scanPackage(row)
}

// GetPackageByID fetches a package by id.
func (s *Store) GetPackageByID(ctx context.Context, id int64) (*model.Package, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, name, created_at, updated_at FROM packages WHERE id = ?`, id)
	return scanPackage(row)
}

// ListPackages returns packages with limit pagination.
func (s *Store) ListPackages(ctx context.Context, limit int, explicitOffset ...int) ([]model.Package, error) {
	offset := 0
	advance := len(explicitOffset) == 0
	if advance {
		s.packageListMu.Lock()
		defer s.packageListMu.Unlock()
		offset = s.packageListOffset
	} else {
		offset = explicitOffset[0]
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, created_at, updated_at FROM packages ORDER BY name LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Package
	for rows.Next() {
		p, err := scanPackage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if advance {
		s.packageListOffset += limit
	}
	return out, nil
}

type packageScanner interface {
	Scan(dest ...any) error
}

func scanPackage(sc packageScanner) (*model.Package, error) {
	var p model.Package
	var ca, ua string
	if err := sc.Scan(&p.ID, &p.Name, &ca, &ua); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sql.ErrNoRows
		}
		return nil, err
	}
	p.CreatedAt, _ = time.Parse(time.RFC3339Nano, ca)
	p.UpdatedAt, _ = time.Parse(time.RFC3339Nano, ua)
	return &p, nil
}
