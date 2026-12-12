package pose

import (
	"strings"
	"testing"
	"time"
)

// Batch round 28, git-error-missing-detail: an unknown revision reports
// Git's own explanation, not only the exit status.
func TestAnUnknownRevisionKeepsGitsExplanation(t *testing.T) {
	root, _ := specNeedRepo(t)
	_, err := ChangedPaths(root, "no-such-revision..HEAD")
	if err == nil || !strings.Contains(err.Error(), "fatal: bad revision") {
		t.Fatalf("git-error-missing-detail: %v", err)
	}
}

// Batch round 28, glob-match-work: several globstars with a late
// mismatch settle in bounded work.
func TestManyGlobstarsSettleQuickly(t *testing.T) {
	glob := strings.Repeat("**/", 12) + "z"
	name := strings.TrimSuffix(strings.Repeat("a/", 40), "/")
	start := time.Now()
	if MatchSurfaceGlob(glob, name) {
		t.Fatal("matched")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("glob-match-work: %s", d)
	}
	for _, c := range []struct {
		glob, name string
		want       bool
	}{{"api/**/*.proto", "api/v1/x/y.proto", true}, {"**/b/**", "a/b/c", true}, {"**", "", true}, {"a/**/c", "a/c", true}, {"a/**/c", "a/b", false}} {
		if got := MatchSurfaceGlob(c.glob, c.name); got != c.want {
			t.Fatalf("%s vs %s: %v", c.glob, c.name, got)
		}
	}
}
