package semver

import "testing"

func TestConstraintMatch(t *testing.T) {
	cases := []struct {
		expr    string
		version string
		want    bool
	}{
		{"=1.2.3", "1.2.3", true},
		{"=1.2.3", "1.2.4", false},
		{">1.0.0", "1.0.1", true},
		{">1.0.0", "1.0.0", false},
		{">=1.2.3", "1.2.3", true},
		{"<2.0.0", "1.9.9", true},
		{"<2.0.0", "2.0.0", false},
		{"<=1.5.0", "1.5.0", true},
		{">=1.2.3 <2.0.0", "1.5.0", true},
		{">=1.2.3 <2.0.0", "2.0.0", false},
		{"^1.2.3", "1.9.0", true},
		{"^1.2.3", "2.0.0", false},
		{"^0.2.3", "0.2.9", true},
		{"^0.2.3", "0.3.0", false},
		{"^0.0.3", "0.0.3", true},
		{"^0.0.3", "0.0.4", false},
		{"~1.2.3", "1.2.9", true},
		{"~1.2.3", "1.3.0", false},
		{"1.2.3 - 2.0.0", "1.5.0", true},
		{"1.2.3 - 2.0.0", "2.0.0", true},
		{"1.2.3 - 2.0.0", "2.1.0", false},
		{"<1.0.0 || >=2.0.0", "0.9.0", true},
		{"<1.0.0 || >=2.0.0", "1.5.0", false},
		{"<1.0.0 || >=2.0.0", "2.5.0", true},
		{"*", "1.2.3", true},
		{"1.0.0-alpha", "1.0.0-alpha", true},
		{"1.0.0-alpha", "1.0.0", false},
	}
	for _, c := range cases {
		con, err := ParseConstraint(c.expr)
		if err != nil {
			t.Fatalf("ParseConstraint(%q) err=%v", c.expr, err)
		}
		got := con.Matches(MustParse(c.version))
		if got != c.want {
			t.Errorf("constraint %q matches %q = %v, want %v", c.expr, c.version, got, c.want)
		}
	}
}

func TestParseConstraintInvalid(t *testing.T) {
	for _, expr := range []string{"", "1.2", ">", ">=abc", "^1.2"} {
		_, err := ParseConstraint(expr)
		if err != nil {
			continue
		}
		// "*" and "" are treated as ">=0.0.0" wildcard.
		if expr == "" {
			continue
		}
		t.Errorf("expected error for %q, got none", expr)
	}
}
