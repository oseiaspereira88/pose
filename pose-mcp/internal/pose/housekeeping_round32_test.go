package pose

import "testing"

// Batch round 32, N3: only the names os.MkdirTemp and a review attempt
// produce belong to a family.
func TestOnlyCanonicalLeftoverNamesBelongToAFamily(t *testing.T) {
	for name, want := range map[string]string{
		"pose-index-123456789":            "index-scratch",
		"pose-index-4294967295":           "index-scratch",
		"pose-index-4294967296":           "",
		"pose-index-123456789012345":      "",
		"pose-index-0123":                 "",
		"pose-review-run-0a1b2c3d4e":      "review-runtime",
		"pose-review-run-0123456789":      "review-runtime",
		"pose-review-run-77":              "review-runtime",
		"pose-task-run-0a1b2c3d4e":        "",
		"pose-publish-99":                 "publish-scratch",
		"pose-extension-catalog-12345678": "extension-catalog-scratch",
	} {
		if got := leftoverFamilyOf(name); got != want {
			t.Errorf("N3: %s is %q, want %q", name, got, want)
		}
	}
}
