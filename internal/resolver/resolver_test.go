package resolver

import (
	"context"
	"testing"

	"github.com/example/pkgdep/internal/semver"
)

type fakeCatalog struct {
	pkgs      []PackageInfo
	conflicts []ConflictPair
}

func (f *fakeCatalog) LoadPackages(ctx context.Context) ([]PackageInfo, error) {
	return f.pkgs, nil
}
func (f *fakeCatalog) ListConflicts(ctx context.Context) ([]ConflictPair, error) {
	return f.conflicts, nil
}

func v(ver string, deps ...Dependency) VersionInfo {
	sv, _ := semver.Parse(ver)
	return VersionInfo{Version: sv, Original: ver, Dependencies: deps}
}

func pkg(name string, vers ...VersionInfo) PackageInfo {
	return PackageInfo{Name: name, Versions: vers}
}

func dep(to, c string) Dependency { return Dependency{ToName: to, Constraint: c} }

func optDep(to, c string) Dependency { return Dependency{ToName: to, Constraint: c, Optional: true} }

func TestSimpleResolution(t *testing.T) {
	c := &fakeCatalog{pkgs: []PackageInfo{
		pkg("app", v("1.0.0", dep("lib", ">=1.0.0"))),
		pkg("lib", v("1.0.0"), v("1.5.0")),
	}}
	res, err := Solve(context.Background(), c, []Requirement{{Name: "app", Constraint: "^1.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Conflicted {
		t.Fatalf("unexpected conflict: %+v", res.Chain)
	}
	if len(res.Selected) != 2 {
		t.Fatalf("expected 2 selections, got %v", res.Selected)
	}
	// lib should select highest version 1.5.0.
	for _, s := range res.Selected {
		if s.Name == "lib" && s.Version != "1.5.0" {
			t.Errorf("expected lib@1.5.0, got %s", s.Version)
		}
	}
}

func TestDeterministic(t *testing.T) {
	c := &fakeCatalog{pkgs: []PackageInfo{
		pkg("app", v("1.0.0", dep("lib", ">=1.0.0"))),
		pkg("lib", v("1.2.0"), v("1.3.0"), v("1.1.0")),
	}}
	r1, _ := Solve(context.Background(), c, []Requirement{{Name: "app", Constraint: "^1.0.0"}})
	r2, _ := Solve(context.Background(), c, []Requirement{{Name: "app", Constraint: "^1.0.0"}})
	if len(r1.Selected) != len(r2.Selected) {
		t.Fatal("selections differ")
	}
	for i := range r1.Selected {
		if r1.Selected[i] != r2.Selected[i] {
			t.Fatal("non-deterministic selection")
		}
	}
}

func TestCycleDetection(t *testing.T) {
	c := &fakeCatalog{pkgs: []PackageInfo{
		pkg("a", v("1.0.0", dep("b", ">=1.0.0"))),
		pkg("b", v("1.0.0", dep("a", ">=1.0.0"))),
	}}
	res, err := Solve(context.Background(), c, []Requirement{{Name: "a", Constraint: "^1.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Conflicted {
		t.Fatal("expected cycle conflict")
	}
}

func TestConflictRule(t *testing.T) {
	c := &fakeCatalog{
		pkgs: []PackageInfo{
			pkg("x", v("1.0.0")),
			pkg("y", v("1.0.0")),
		},
		conflicts: []ConflictPair{{A: "x", B: "y", Reason: "mutual"}},
	}
	res, err := Solve(context.Background(), c, []Requirement{{Name: "x", Constraint: "^1.0.0"}, {Name: "y", Constraint: "^1.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Conflicted {
		t.Fatal("expected conflict")
	}
	if len(res.Chain) == 0 {
		t.Fatal("expected conflict chain")
	}
}

func TestOptionalDependencySkipped(t *testing.T) {
	// An optional dependency on a package with no satisfying version should
	// be skipped without failing the resolution.
	c := &fakeCatalog{pkgs: []PackageInfo{
		pkg("app", v("1.0.0", optDep("missing-lib", ">=1.0.0"))),
	}}
	res, err := Solve(context.Background(), c, []Requirement{{Name: "app", Constraint: "^1.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Conflicted {
		t.Fatalf("optional dependency should not conflict: %+v", res.Chain)
	}
	if len(res.Selected) != 1 {
		t.Fatalf("expected only app selected, got %v", res.Selected)
	}
}

func TestOptionalDependencyAbsent(t *testing.T) {
	// Optional dependency on a package that does not exist at all is skipped.
	c := &fakeCatalog{pkgs: []PackageInfo{
		pkg("app", v("1.0.0", optDep("nope", "*"))),
	}}
	res, err := Solve(context.Background(), c, []Requirement{{Name: "app", Constraint: "^1.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Conflicted {
		t.Fatalf("optional absent package should not conflict: %+v", res.Chain)
	}
}

func TestOptionalDependencySatisfied(t *testing.T) {
	// Optional dependency that can be satisfied IS included in the selection.
	c := &fakeCatalog{pkgs: []PackageInfo{
		pkg("app", v("1.0.0", optDep("lib", ">=1.0.0"))),
		pkg("lib", v("1.2.0")),
	}}
	res, err := Solve(context.Background(), c, []Requirement{{Name: "app", Constraint: "^1.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Conflicted {
		t.Fatalf("unexpected conflict: %+v", res.Chain)
	}
	if len(res.Selected) != 2 {
		t.Fatalf("expected app and lib selected, got %v", res.Selected)
	}
}

func TestEmptyCandidates(t *testing.T) {
	c := &fakeCatalog{pkgs: []PackageInfo{
		pkg("app", v("1.0.0")),
	}}
	res, err := Solve(context.Background(), c, []Requirement{{Name: "app", Constraint: "^2.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Conflicted {
		t.Fatal("expected conflict for empty candidates")
	}
}
