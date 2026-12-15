package pose

import (
	"os"
	"path/filepath"
	"testing"
)

// TestADependencyMayHoldAnAdministrativeRecord covers batch round 52, cost
// N1: a declared dependency reaches an administrative record when it is one,
// lies in an administrative directory or encloses one, in either layout.
func TestADependencyMayHoldAnAdministrativeRecord(t *testing.T) {
	root := t.TempDir()
	for p, want := range map[string]bool{
		".":                       true,
		".pose":                   true,
		".pose/indexes":           true,
		".pose/state/sub":         true,
		".pose/state/policy.json": true,
		".pose/project":           true,
		".pose/review-runs":       true,
		".pose/specs":             false,
		"a":                       false,
		"a/.pose":                 false,
		// Layout 2 (batch round 53, cost N1).
		".pose/evidence/review-runs":            true,
		".pose/evidence/review-runs/r.json":     true,
		".pose/evidence":                        true,
		".pose/governance":                      true,
		".pose/governance/module-metadata.json": true,
		".pose/governance/policy":               false,
		".pose/knowledge/state/s.json":          true,
		".pose/project/specs":                   false,
		// The material matrix (batch round 54, cost N1).
		".pose/indexes/validation-matrix.json": false,
		// Not the matrix of this layout-1 instance (batch round 55, cost N1).
		".pose/governance/validation-matrix.json": true,
	} {
		if got := MayHoldAdministrativeRecord(root, p); got != want {
			t.Errorf("MayHoldAdministrativeRecord(%q) = %v, want %v", p, got, want)
		}
	}
}

// TestOnlyTheActiveMatrixIsExempt covers batch round 55, cost N1: in a
// layout-2 instance the matrix lives under governance, and the layout-1 name
// under index is no exemption.
func TestOnlyTheActiveMatrixIsExempt(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".pose"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte(`{"layout_version":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]bool{
		".pose/governance/validation-matrix.json": false,
		".pose/index/validation-matrix.json":      true,
		".pose/indexes/validation-matrix.json":    true,
	} {
		if got := MayHoldAdministrativeRecord(root, p); got != want {
			t.Errorf("layout 2: MayHoldAdministrativeRecord(%q) = %v, want %v", p, got, want)
		}
	}
}
