package semver

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in  string
		maj int64
		min int64
		pat int64
		pre int
		ok  bool
	}{
		{"1.2.3", 1, 2, 3, 0, true},
		{"0.1.0", 0, 1, 0, 0, true},
		{"1.0.0-alpha", 1, 0, 0, 1, true},
		{"1.0.0-alpha.1", 1, 0, 0, 2, true},
		{"1.0.0+build.5", 1, 0, 0, 0, true},
		{"1.0.0-rc.1+build", 1, 0, 0, 2, true},
		{"01.2.3", 0, 0, 0, 0, false},
		{"1.2", 0, 0, 0, 0, false},
		{"v1.2.3", 0, 0, 0, 0, false},
		{"1.2.3-", 0, 0, 0, 0, false},
	}
	for _, c := range cases {
		v, err := Parse(c.in)
		if c.ok != (err == nil) {
			t.Fatalf("Parse(%q) err=%v, want ok=%v", c.in, err, c.ok)
		}
		if !c.ok {
			continue
		}
		if v.Major != c.maj || v.Minor != c.min || v.Patch != c.pat {
			t.Fatalf("Parse(%q) = %d.%d.%d", c.in, v.Major, v.Minor, v.Patch)
		}
		if len(v.PreRelease) != c.pre {
			t.Fatalf("Parse(%q) pre len = %d, want %d", c.in, len(v.PreRelease), c.pre)
		}
	}
}

func TestCompare(t *testing.T) {
	ordered := []string{
		"1.0.0-alpha",
		"1.0.0-alpha.1",
		"1.0.0-alpha.beta",
		"1.0.0-beta",
		"1.0.0-beta.2",
		"1.0.0-beta.11",
		"1.0.0-rc.1",
		"1.0.0",
		"1.0.1",
		"1.1.0",
		"2.0.0",
	}
	for i := 0; i < len(ordered); i++ {
		for j := 0; j < len(ordered); j++ {
			a := MustParse(ordered[i])
			b := MustParse(ordered[j])
			got := Compare(a, b)
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got != want {
				t.Fatalf("Compare(%q,%q)=%d want %d", ordered[i], ordered[j], got, want)
			}
		}
	}
	// Build metadata is ignored.
	if Compare(MustParse("1.0.0+1"), MustParse("1.0.0+2")) != 0 {
		t.Fatal("build metadata should be ignored")
	}
}
