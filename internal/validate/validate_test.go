package validate

import "testing"

func TestPackageName(t *testing.T) {
	valid := []string{"foo", "foo.bar", "foo-bar", "a/b", "a1", "foo_bar"}
	invalid := []string{"", "Foo", "-foo", "foo bar", "foo@bar", " a"}
	for _, n := range valid {
		if err := PackageName(n); err != nil {
			t.Errorf("PackageName(%q) unexpected err: %v", n, err)
		}
	}
	for _, n := range invalid {
		if err := PackageName(n); err == nil {
			t.Errorf("PackageName(%q) expected error", n)
		}
	}
}

func TestVersion(t *testing.T) {
	if err := Version("1.2.3"); err != nil {
		t.Errorf("Version(1.2.3) err: %v", err)
	}
	if err := Version("not-a-version"); err == nil {
		t.Error("expected error for invalid version")
	}
}

func TestConstraint(t *testing.T) {
	if err := Constraint("^1.2.3"); err != nil {
		t.Errorf("Constraint err: %v", err)
	}
	if err := Constraint(""); err == nil {
		t.Error("expected error for empty constraint")
	}
	if err := Constraint(">>1.0.0"); err == nil {
		t.Error("expected error for invalid constraint")
	}
}

func TestManifestInput(t *testing.T) {
	good := Manifest{Requirements: []Requirement{{Name: "a", Constraint: "^1.0.0"}}}
	if err := ManifestInput(good); err != nil {
		t.Errorf("good manifest err: %v", err)
	}
	if err := ManifestInput(Manifest{}); err == nil {
		t.Error("expected error for empty manifest")
	}
	if err := ManifestInput(Manifest{Requirements: []Requirement{{Name: "A", Constraint: "^1.0.0"}}}); err == nil {
		t.Error("expected error for invalid name")
	}
	dup := Manifest{Requirements: []Requirement{{Name: "a", Constraint: "1.0.0"}, {Name: "a", Constraint: "2.0.0"}}}
	if err := ManifestInput(dup); err == nil {
		t.Error("expected error for duplicate requirement")
	}
}
