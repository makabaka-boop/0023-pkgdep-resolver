package validate

import (
	"regexp"

	"github.com/example/pkgdep/internal/errcode"
	"github.com/example/pkgdep/internal/semver"
)

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._/-]{0,127}$`)

// PackageName validates a package name against the documented pattern.
func PackageName(name string) error {
	if !nameRe.MatchString(name) {
		return errcode.WithDetails(errcode.InvalidInput, "invalid package name", map[string]any{"name": name})
	}
	return nil
}

// Version validates that the string is a SemVer 2.0.0 version.
func Version(v string) error {
	if _, err := semver.Parse(v); err != nil {
		return errcode.WithDetails(errcode.Unprocessable, "invalid semver version", map[string]any{"version": v})
	}
	return nil
}

// Constraint validates a constraint expression.
func Constraint(expr string) error {
	if expr == "" {
		return errcode.New(errcode.InvalidInput, "constraint must not be empty")
	}
	if _, err := semver.ParseConstraint(expr); err != nil {
		return errcode.WithDetails(errcode.Unprocessable, "invalid constraint expression", map[string]any{"constraint": expr})
	}
	return nil
}

// Requirement is a single manifest requirement.
type Requirement struct {
	Name       string `json:"name"`
	Constraint string `json:"constraint"`
}

// Manifest is a resolution manifest.
type Manifest struct {
	Requirements []Requirement `json:"requirements"`
}

// Manifest validates the full manifest input.
func ManifestInput(m Manifest) error {
	if len(m.Requirements) == 0 {
		return errcode.New(errcode.InvalidInput, "manifest must contain at least one requirement")
	}
	seen := map[string]bool{}
	for _, r := range m.Requirements {
		if err := PackageName(r.Name); err != nil {
			return err
		}
		if err := Constraint(r.Constraint); err != nil {
			return err
		}
		if seen[r.Name] {
			return errcode.WithDetails(errcode.InvalidInput, "duplicate requirement", map[string]any{"name": r.Name})
		}
		seen[r.Name] = true
	}
	return nil
}
