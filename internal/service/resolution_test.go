package service

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"github.com/example/pkgdep/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	st, err := store.New(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return New(st)
}

func seedApp(t *testing.T, s *Service) {
	ctx := context.Background()
	if _, err := s.CreatePackage(ctx, "lib"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePackage(ctx, "app"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateVersion(ctx, "lib", "1.0.0", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateVersion(ctx, "app", "1.0.0", []DepInput{{To: "lib", Constraint: ">=1.0.0"}}); err != nil {
		t.Fatal(err)
	}
}

func TestIdempotentResolution(t *testing.T) {
	s := newTestService(t)
	seedApp(t, s)
	ctx := context.Background()
	reqs := []Requirement{{Name: "app", Constraint: "^1.0.0"}}
	id1, status1, idem1, err := s.CreateResolution(ctx, reqs)
	if err != nil {
		t.Fatal(err)
	}
	if idem1 {
		t.Fatal("first submit should not be idempotent")
	}
	if status1 != "resolved" {
		t.Fatalf("status=%s", status1)
	}
	id2, _, idem2, err := s.CreateResolution(ctx, reqs)
	if err != nil {
		t.Fatal(err)
	}
	if !idem2 {
		t.Fatal("second submit should be idempotent")
	}
	if id1 != id2 {
		t.Fatalf("ids differ: %d vs %d", id1, id2)
	}
}

func TestSummary(t *testing.T) {
	s := newTestService(t)
	seedApp(t, s)
	ctx := context.Background()
	sum, err := s.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Packages) != 2 {
		t.Fatalf("expected 2 packages, got %v", sum.Packages)
	}
	if sum.Pool.MaxOpenConns < 1 {
		t.Fatalf("expected pool max conns > 0, got %+v", sum.Pool)
	}
}

func TestListResolutionsPageSecondPageReturnsTotal(t *testing.T) {
	s := newTestService(t)
	seedApp(t, s)
	ctx := context.Background()

	if _, _, _, err := s.CreateResolution(ctx, []Requirement{{Name: "app", Constraint: "^1.0.0"}}); err != nil {
		t.Fatal(err)
	}

	page, err := s.ListResolutionsPage(ctx, ListResolutionsInput{Page: 2})
	if err != nil {
		t.Fatalf("list second page: %v", err)
	}
	if len(page.Items) != 0 {
		t.Fatalf("expected empty second page, got %d resolutions", len(page.Items))
	}
	if page.Total != 1 {
		t.Fatalf("expected total=1, got %d", page.Total)
	}
	if page.Page != 2 {
		t.Fatalf("expected page=2, got %d", page.Page)
	}
}

func TestOptionalDepResolution(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	if _, err := s.CreatePackage(ctx, "app"); err != nil {
		t.Fatal(err)
	}
	// Optional dependency on a package that does not exist.
	if _, err := s.CreateVersion(ctx, "app", "1.0.0", []DepInput{{To: "ghost", Constraint: ">=1.0.0", Optional: true}}); err == nil {
		t.Fatal("expected dependency target not found error for unknown package")
	}
	// But an existing target with optional edge should work.
	if _, err := s.CreatePackage(ctx, "lib"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateVersion(ctx, "lib", "1.0.0", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateVersion(ctx, "app", "1.0.0", []DepInput{{To: "lib", Constraint: ">=1.0.0", Optional: true}}); err != nil {
		t.Fatal(err)
	}
	id, status, _, err := s.CreateResolution(ctx, []Requirement{{Name: "app", Constraint: "1.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if status != "resolved" {
		t.Fatalf("status=%s id=%d", status, id)
	}
}

func TestConcurrentResolution(t *testing.T) {
	s := newTestService(t)
	seedApp(t, s)
	ctx := context.Background()
	reqs := []Requirement{{Name: "app", Constraint: "^1.0.0"}}
	const n = 20
	ids := make([]int64, n)
	var wg sync.WaitGroup
	var mu sync.Mutex
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id, _, _, err := s.CreateResolution(ctx, reqs)
			mu.Lock()
			ids[i] = id
			errs[i] = err
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil {
			t.Fatalf("err[%d]=%v", i, e)
		}
	}
	for i := 1; i < n; i++ {
		if ids[i] != ids[0] {
			t.Fatalf("concurrent ids differ: %d vs %d", ids[i], ids[0])
		}
	}
}
