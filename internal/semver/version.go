package semver

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Version is a parsed semantic version per SemVer 2.0.0.
type Version struct {
	Major      int64
	Minor      int64
	Patch      int64
	PreRelease []string
	Build      []string
	Original   string
}

var versionRe = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-([0-9A-Za-z.-]+))?(?:\+([0-9A-Za-z.-]+))?$`)

// Parse parses a SemVer 2.0.0 string.
func Parse(s string) (Version, error) {
	m := versionRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return Version{}, fmt.Errorf("invalid semver %q", s)
	}
	major, _ := strconv.ParseInt(m[1], 10, 64)
	minor, _ := strconv.ParseInt(m[2], 10, 64)
	patch, _ := strconv.ParseInt(m[3], 10, 64)
	v := Version{Major: major, Minor: minor, Patch: patch, Original: s}
	if m[4] != "" {
		v.PreRelease = strings.Split(m[4], ".")
		for _, id := range v.PreRelease {
			if id == "" {
				return Version{}, fmt.Errorf("invalid pre-release in %q", s)
			}
		}
	}
	if m[5] != "" {
		v.Build = strings.Split(m[5], ".")
	}
	return v, nil
}

// MustParse parses or panics; for use where input is already validated.
func MustParse(s string) Version {
	v, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return v
}

// Compare returns -1, 0, or 1. Build metadata is ignored.
func Compare(a, b Version) int {
	if a.Major != b.Major {
		return cmpInt(a.Major, b.Major)
	}
	if a.Minor != b.Minor {
		return cmpInt(a.Minor, b.Minor)
	}
	if a.Patch != b.Patch {
		return cmpInt(a.Patch, b.Patch)
	}
	// Pre-release identifiers: absence means greater precedence.
	if len(a.PreRelease) == 0 && len(b.PreRelease) == 0 {
		return 0
	}
	if len(a.PreRelease) == 0 {
		return 1
	}
	if len(b.PreRelease) == 0 {
		return -1
	}
	return comparePreRelease(a.PreRelease, b.PreRelease)
}

func comparePreRelease(a, b []string) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] == b[i] {
			continue
		}
		ai, aok := strconv.ParseInt(a[i], 10, 64)
		bi, bok := strconv.ParseInt(b[i], 10, 64)
		if aok == nil && bok == nil {
			if ai != bi {
				return cmpInt(ai, bi)
			}
			continue
		}
		// Numeric identifiers have lower precedence than alphanumeric.
		if aok == nil {
			return -1
		}
		if bok == nil {
			return 1
		}
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return 0
}

func cmpInt(a, b int64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// String returns the original form when available.
func (v Version) String() string {
	if v.Original != "" {
		return v.Original
	}
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}
