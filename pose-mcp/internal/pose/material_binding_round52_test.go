package pose

import "testing"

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
		".pose/indexes/validation-matrix.json":    false,
		".pose/governance/validation-matrix.json": false,
	} {
		if got := MayHoldAdministrativeRecord(root, p); got != want {
			t.Errorf("MayHoldAdministrativeRecord(%q) = %v, want %v", p, got, want)
		}
	}
}
