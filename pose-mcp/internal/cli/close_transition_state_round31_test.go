package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 31, Verify12: a spec that cannot be read, or a git diff that
// fails other than by finding a difference, does not confirm a close's
// publication.
func TestAnUnreadableTransitionConfirmsNoPublication(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	if _, known := closeTransitionState(root, "spec:no-such-spec"); known {
		t.Fatal("Verify12: a spec that cannot be read confirmed its publication")
	}
	rel := ".pose/specs/bundle/spec.md"
	raw, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, rel), []byte(strings.Replace(string(raw), "status: in-progress", "status: done", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if unpublished, known := closeTransitionState(root, "spec:bundle"); !unpublished || !known {
		t.Fatalf("the fixture's transition is not pending: %v %v", unpublished, known)
	}
	if out, err := exec.Command("git", "-C", root, "symbolic-ref", "HEAD", "refs/heads/no-such-branch").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if unpublished, known := closeTransitionState(root, "spec:bundle"); known {
		t.Fatalf("Verify12: a failed git diff confirmed the publication (unpublished=%v)", unpublished)
	}
}
