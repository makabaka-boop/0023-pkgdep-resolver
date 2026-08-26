package hash

import "testing"

func TestComputeDeterministic(t *testing.T) {
	a := []Requirement{{Name: "app", Constraint: "^1.0.0"}, {Name: "lib", Constraint: ">=2.0.0"}}
	b := []Requirement{{Name: "lib", Constraint: ">=2.0.0"}, {Name: "app", Constraint: "^1.0.0"}}
	ha, err := Compute(a)
	if err != nil {
		t.Fatal(err)
	}
	hb, err := Compute(b)
	if err != nil {
		t.Fatal(err)
	}
	if ha != hb {
		t.Fatalf("order should not affect hash: %s vs %s", ha, hb)
	}
	// Whitespace normalization.
	c := []Requirement{{Name: "app", Constraint: " >=1.0.0   <2.0.0 "}}
	d := []Requirement{{Name: "app", Constraint: ">=1.0.0 <2.0.0"}}
	hc, _ := Compute(c)
	hd, _ := Compute(d)
	if hc != hd {
		t.Fatalf("whitespace should normalize: %s vs %s", hc, hd)
	}
}

func TestComputeDifferent(t *testing.T) {
	a := []Requirement{{Name: "app", Constraint: "^1.0.0"}}
	b := []Requirement{{Name: "app", Constraint: "^2.0.0"}}
	ha, _ := Compute(a)
	hb, _ := Compute(b)
	if ha == hb {
		t.Fatal("different constraints should produce different hashes")
	}
}
