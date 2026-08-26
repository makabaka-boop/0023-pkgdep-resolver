package store

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/example/pkgdep/internal/model"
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

func TestListDependenciesReturnsEveryDeclaredDependency(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	source, err := s.CreatePackage(ctx, "source")
	if err != nil {
		t.Fatal(err)
	}

	singleTarget, err := s.CreatePackage(ctx, "single-target")
	if err != nil {
		t.Fatal(err)
	}
	singleVersion, err := s.CreateVersion(ctx, source.ID, "1.0.0", []model.DependencyEdge{{
		ToPackageID: singleTarget.ID,
		Constraint:  "^1.0.0",
		Optional:    true,
	}})
	if err != nil {
		t.Fatal(err)
	}
	single, err := s.ListDependencies(ctx, singleVersion.ID)
	if err != nil {
		t.Fatalf("list single dependency: %v", err)
	}
	if len(single) != 1 {
		t.Fatalf("single-dependency version: got %d dependencies, want 1", len(single))
	}
	if single[0].FromVersionID != singleVersion.ID ||
		single[0].ToPackageID != singleTarget.ID ||
		single[0].Constraint != "^1.0.0" ||
		!single[0].Optional {
		t.Fatalf("single-dependency version returned unexpected edge: %+v", single[0])
	}

	const dependencyTotal = 128
	want := make(map[int64]model.DependencyEdge, dependencyTotal)
	declared := make([]model.DependencyEdge, 0, dependencyTotal)
	for i := 0; i < dependencyTotal; i++ {
		target, err := s.CreatePackage(ctx, fmt.Sprintf("multi-target-%03d", i))
		if err != nil {
			t.Fatalf("create dependency target %d: %v", i, err)
		}
		edge := model.DependencyEdge{
			ToPackageID: target.ID,
			Constraint:  fmt.Sprintf(">=%d.0.0 <%d.0.0", i+1, i+2),
			Optional:    i%2 == 0,
		}
		declared = append(declared, edge)
		want[target.ID] = edge
	}
	multiVersion, err := s.CreateVersion(ctx, source.ID, "2.0.0", declared)
	if err != nil {
		t.Fatal(err)
	}

	for attempt := 1; attempt <= 16; attempt++ {
		got, err := s.ListDependencies(ctx, multiVersion.ID)
		if err != nil {
			t.Fatalf("list multiple dependencies on attempt %d: %v", attempt, err)
		}
		if len(got) != len(want) {
			t.Fatalf("multi-dependency version on attempt %d: got %d dependencies, want %d", attempt, len(got), len(want))
		}

		seen := make(map[int64]struct{}, len(got))
		for _, edge := range got {
			expected, ok := want[edge.ToPackageID]
			if !ok {
				t.Fatalf("attempt %d returned undeclared dependency: %+v", attempt, edge)
			}
			if _, duplicate := seen[edge.ToPackageID]; duplicate {
				t.Fatalf("attempt %d returned dependency target %d more than once", attempt, edge.ToPackageID)
			}
			seen[edge.ToPackageID] = struct{}{}
			if edge.FromVersionID != multiVersion.ID ||
				edge.Constraint != expected.Constraint ||
				edge.Optional != expected.Optional {
				t.Fatalf("attempt %d returned unexpected edge for target %d: got %+v, want %+v", attempt, edge.ToPackageID, edge, expected)
			}
		}
		for targetID := range want {
			if _, ok := seen[targetID]; !ok {
				t.Fatalf("attempt %d omitted declared dependency target %d", attempt, targetID)
			}
		}
	}
}
