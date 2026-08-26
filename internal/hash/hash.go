package hash

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
)

// Manifest normalizes a manifest into canonical JSON then returns its sha256.
type Manifest struct {
	Requirements []Requirement `json:"requirements"`
}

type Requirement struct {
	Name       string `json:"name"`
	Constraint string `json:"constraint"`
}

// Compute produces a deterministic hash for structurally equal manifests.
func Compute(requirements []Requirement) (string, error) {
	// Normalize: sort by name, trim whitespace in constraint.
	sorted := make([]Requirement, len(requirements))
	copy(sorted, requirements)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	for i := range sorted {
		sorted[i].Constraint = normalizeConstraint(sorted[i].Constraint)
	}
	manifest := Manifest{Requirements: sorted}
	b, err := json.Marshal(manifest)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func normalizeConstraint(c string) string {
	return strings.Join(strings.Fields(c), " ")
}
