package store

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestUniquePackageName(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	if _, err := s.CreatePackage(ctx, "foo"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePackage(ctx, "foo"); err == nil {
		t.Fatal("expected unique constraint error")
	}
}

func TestChangeLogAppend(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	pkg, err := s.CreatePackage(ctx, "foo")
	if err != nil {
		t.Fatal(err)
	}
	var cnt int
	err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM change_logs WHERE entity_type='package' AND entity_id=? AND action='create'`, pkg.ID).Scan(&cnt)
	if err != nil {
		t.Fatal(err)
	}
	if cnt != 1 {
		t.Fatalf("expected 1 changelog, got %d", cnt)
	}
}

func TestVersionUnique(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	pkg, err := s.CreatePackage(ctx, "foo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateVersion(ctx, pkg.ID, "1.0.0", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateVersion(ctx, pkg.ID, "1.0.0", nil); err == nil {
		t.Fatal("expected unique constraint for duplicate version")
	}
}

func TestRetryTaskLifecycle(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	pkg, err := s.CreatePackage(ctx, "foo")
	if err != nil {
		t.Fatal(err)
	}
	_ = pkg
	// Create a request then enqueue a task.
	req, err := s.CreateResolutionRequest(ctx, "hash-retry", `{"requirements":[]}`)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EnqueueTask(ctx, req.ID, 3, 10, "boom"); err != nil {
		t.Fatal(err)
	}
	// It should be due immediately.
	tasks, err := s.DueTasks(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].RequestID != req.ID {
		t.Fatalf("unexpected tasks: %+v", tasks)
	}
	if s.CountActiveTasks(ctx) != 1 {
		t.Fatalf("expected 1 active task")
	}
	// Bump then drop.
	if err := s.BumpTask(ctx, tasks[0].ID, 10, "again"); err != nil {
		t.Fatal(err)
	}
	if err := s.DropTask(ctx, req.ID); err != nil {
		t.Fatal(err)
	}
	if s.CountActiveTasks(ctx) != 0 {
		t.Fatalf("expected 0 tasks after drop")
	}
}

func TestStatsQueries(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	pkg, _ := s.CreatePackage(ctx, "foo")
	if _, err := s.CreateVersion(ctx, pkg.ID, "1.0.0", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateVersion(ctx, pkg.ID, "1.1.0", nil); err != nil {
		t.Fatal(err)
	}
	counts, err := s.ListVersionCounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(counts) != 1 || counts[0].Versions != 2 {
		t.Fatalf("unexpected counts: %+v", counts)
	}
	recent, err := s.ListRecentResolutions(ctx, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 0 {
		t.Fatalf("expected no recent resolutions initially")
	}
	cMap, err := s.CountResolutionsByStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cMap) != 0 {
		t.Fatalf("expected no resolutions: %v", cMap)
	}
}

func TestTransactionRollback(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	// A conflict rule referencing a non-existent package should roll back.
	if _, err := s.CreateConflict(ctx, 99999, 99998, "bad"); err == nil {
		t.Fatal("expected foreign key error")
	}
	var cnt int
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM conflict_rules`).Scan(&cnt)
	if cnt != 0 {
		t.Fatalf("expected rollback (0 rules), got %d", cnt)
	}
}

func TestListPackagesCancellationReleasesBlockedQuery(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	if _, err := s.CreatePackage(ctx, "foo"); err != nil {
		t.Fatal(err)
	}

	// Keep the write transaction on the only connection so ListPackages must
	// wait for that connection until either its context is canceled or the
	// transaction is released.
	s.db.SetMaxOpenConns(1)
	s.db.SetMaxIdleConns(1)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`UPDATE packages SET updated_at = updated_at WHERE name = ?`, "foo"); err != nil {
		t.Fatal(err)
	}

	queryCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	start := make(chan struct{})
	entered := make(chan struct{})
	result := make(chan error, 1)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		close(entered)
		_, err := s.ListPackages(queryCtx, 20, 0)
		result <- err
	}()

	waitsBefore := s.db.Stats().WaitCount
	close(start)
	<-entered
	waitDeadline := time.NewTimer(5 * time.Second)
	waitPoll := time.NewTicker(time.Millisecond)
	defer waitDeadline.Stop()
	defer waitPoll.Stop()
	for s.db.Stats().WaitCount == waitsBefore {
		select {
		case <-waitDeadline.C:
			_ = tx.Rollback()
			wg.Wait()
			t.Fatal("ListPackages never blocked waiting for the held database connection")
		case <-waitPoll.C:
		}
	}

	// Cancellation must end the blocked query before the write transaction is
	// released. Releasing it earlier would hide an orphaned background query.
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			_ = tx.Rollback()
			wg.Wait()
			t.Fatalf("ListPackages error = %v, want context.Canceled", err)
		}
		wg.Wait()
	case <-time.After(2 * time.Second):
		_ = tx.Rollback()
		select {
		case lateErr := <-result:
			wg.Wait()
			t.Fatalf("ListPackages remained blocked after cancellation until the transaction was released; late error = %v", lateErr)
		case <-time.After(2 * time.Second):
			t.Fatal("ListPackages remained blocked even after cleanup released the transaction")
		}
	}
}
