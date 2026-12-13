package pose

import "testing"

// Batch round 35, settings N72: the slug words that score are distinct
// words of four letters or more other than pose, spec and common words:
// pose-alpha and pose-beta share none.
func TestSlugsSharingOnlyPoseHaveNoAffinity(t *testing.T) {
	if n := slugWordsInCommon("pose-alpha", "pose-beta"); n != 0 {
		t.Fatalf("N72: pose-alpha and pose-beta share %d scoring words", n)
	}
	if n := slugWordsInCommon("pose-cache-reads", "pose-cache-writes"); n != 1 {
		t.Fatalf("N72: a shared distinct word scores %d", n)
	}
}
