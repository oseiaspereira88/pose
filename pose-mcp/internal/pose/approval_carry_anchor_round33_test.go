package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 33, Anchor7: a checkout anchor no run bound is judged from
// the scope's own last trailed commit, not from the subject head the
// digest leaves out: an untrailed edit and its revert before the anchor
// make it ambiguous even when the subject head names the revert.
func TestAnUnboundAnchorIsJudgedFromTheScopesOwnCommit(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(body string) {
		if err := os.WriteFile(filepath.Join(root, "a.go"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	capture := func(args ...string) ([]byte, error) {
		return exec.Command("git", append([]string{"-C", root, "--literal-pathspecs"}, args...)...).Output()
	}
	known := map[string]bool{"alpha": true, "other": true}
	git("init", "-q")
	write("package a\n")
	git("add", "-A")
	git("commit", "-q", "-m", "feat: a", "-m", "POSE-Spec: alpha")
	approved := map[string]bool{git("rev-parse", "HEAD"): true}
	if why := unboundAnchorAmbiguity(capture, "alpha", git("rev-parse", "HEAD"), []string{"a.go"}, known, approved); why != "" {
		t.Fatalf("the scope's own commit is ambiguous: %s", why)
	}
	write("package a\n// untrailed\n")
	git("commit", "-qam", "untrailed")
	write("package a\n")
	git("commit", "-qam", "revert")
	if why := unboundAnchorAmbiguity(capture, "alpha", git("rev-parse", "HEAD"), []string{"a.go"}, known, approved); !strings.Contains(why, "ambiguous") {
		t.Fatalf("Anchor7: an anchor on the revert of an untrailed edit carried: %q", why)
	}
	write("package a\n// other\n")
	git("commit", "-qam", "feat: other", "-m", "POSE-Spec: other")
	if why := unboundAnchorAmbiguity(capture, "beta", git("rev-parse", "HEAD"), []string{"a.go"}, map[string]bool{"beta": true}, approved); !strings.Contains(why, "no commit of this scope") {
		t.Fatalf("Anchor7: a scope with no commit of its own carried: %q", why)
	}
}

// Batch round 34, Anchor8: the start of the walk names exactly this scope:
// a revert tagged with a slug that only begins with it, after an untrailed
// edit, is no commit of the scope, so the edit stays in the walk.
func TestAnUnboundAnchorStartNamesTheScopeExactly(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(body string) {
		if err := os.WriteFile(filepath.Join(root, "a.go"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	capture := func(args ...string) ([]byte, error) {
		return exec.Command("git", append([]string{"-C", root, "--literal-pathspecs"}, args...)...).Output()
	}
	known := map[string]bool{"beta": true, "beta-extra": true}
	git("init", "-q")
	write("package a\n")
	git("add", "-A")
	git("commit", "-q", "-m", "feat: a", "-m", "POSE-Spec: beta")
	approved := map[string]bool{git("rev-parse", "HEAD"): true}
	write("package a\n// untrailed\n")
	git("commit", "-qam", "untrailed")
	write("package a\n")
	git("commit", "-qam", "revert", "-m", "POSE-Spec: beta-extra")
	if why := unboundAnchorAmbiguity(capture, "beta", git("rev-parse", "HEAD"), []string{"a.go"}, known, approved); !strings.Contains(why, "ambiguous") {
		t.Fatalf("Anchor8: a revert tagged beta-extra started beta's walk: %q", why)
	}
}

// Batch round 35, Anchor9 and Spacing9: the start is a commit of the
// approved change set, found whatever the trailer's spacing: a revert
// tagged exactly with the scope after an untrailed edit, outside that set,
// leaves the anchor ambiguous.
func TestAnUnboundAnchorStartIsInTheApprovedChangeSet(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(body string) {
		if err := os.WriteFile(filepath.Join(root, "a.go"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	capture := func(args ...string) ([]byte, error) {
		return exec.Command("git", append([]string{"-C", root, "--literal-pathspecs"}, args...)...).Output()
	}
	known := map[string]bool{"beta": true}
	git("init", "-q")
	write("package a\n")
	git("add", "-A")
	git("commit", "-q", "-m", "feat: a", "-m", "POSE-Spec:beta")
	approved := map[string]bool{git("rev-parse", "HEAD"): true}
	if why := unboundAnchorAmbiguity(capture, "beta", git("rev-parse", "HEAD"), []string{"a.go"}, known, approved); why != "" {
		t.Fatalf("Spacing9: a trailer without a space after the colon found no start: %q", why)
	}
	write("package a\n// untrailed\n")
	git("commit", "-qam", "untrailed")
	write("package a\n")
	git("commit", "-qam", "revert", "-m", "POSE-Spec: beta")
	if why := unboundAnchorAmbiguity(capture, "beta", git("rev-parse", "HEAD"), []string{"a.go"}, known, approved); !strings.Contains(why, "not in the approved change set") {
		t.Fatalf("Anchor9: a revert tagged beta outside the approved set started the walk: %q", why)
	}
}
