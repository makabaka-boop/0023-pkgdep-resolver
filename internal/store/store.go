package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/example/pkgdep/internal/model"

	_ "modernc.org/sqlite"
)

// Store wraps the SQLite connection and provides data access.
type Store struct {
	db                *sql.DB
	maxOpen           int
	packageListMu     sync.Mutex
	packageListOffset int
}

// New opens the SQLite database, applies migrations, and returns a Store.
// maxConns configures the connection pool size; SQLite serializes writers
// via WAL + busy_timeout while allowing concurrent readers.
func New(path string, maxConns ...int) (*Store, error) {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	pool := 1
	if len(maxConns) > 0 && maxConns[0] > 0 {
		pool = maxConns[0]
	}
	db.SetMaxOpenConns(pool)
	db.SetMaxIdleConns(pool)
	s := &Store{db: db, maxOpen: pool}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying database.
func (s *Store) Close() error { return s.db.Close() }

// Ping verifies the database is reachable.
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// DB exposes the raw handle to the service transaction layer.
func (s *Store) DB() *sql.DB { return s.db }

// Stats returns live connection pool statistics.
func (s *Store) Stats() model.PoolStats {
	st := s.db.Stats()
	return model.PoolStats{
		OpenConnections: st.OpenConnections,
		InUse:           st.InUse,
		Idle:            st.Idle,
		MaxOpenConns:    s.maxOpen,
	}
}

// IsUniqueViolation reports whether err is a SQLite unique-constraint failure.
func IsUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}
