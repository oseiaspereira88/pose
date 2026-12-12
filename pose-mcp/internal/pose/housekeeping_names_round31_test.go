package pose

import "testing"

// Batch round 31, Names: retention takes only the review runtime names the
// engine generates, never a look-alike such as a backup or a long suffix.
func TestRetentionTakesOnlyGeneratedReviewRuntimeNames(t *testing.T) {
	for name, want := range map[string]string{
		"pose-review-run-1234567890":                               "review-runtime",
		"pose-review-run-3a9f00c1de":                               "review-runtime",
		"pose-review-run-backup":                                   "",
		"pose-review-run-Important2024":                            "",
		"pose-review-run-0123456789abcdef0123456789abcdef01234567": "",
	} {
		if got := leftoverFamilyOf(name); got != want {
			t.Errorf("%s: family %q, want %q", name, got, want)
		}
	}
}
