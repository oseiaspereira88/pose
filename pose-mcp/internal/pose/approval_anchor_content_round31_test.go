package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 31, Anchor: an approval's anchor carries only when the tree
// it names holds what the approved bundle reviewed.
func TestAnAnchorMustHoldTheReviewedContent(t *testing.T) {
	root := relocationRepo(t)
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	os.WriteFile(filepath.Join(root, "beta.go"), []byte("package beta\n"), 0o644)
	os.WriteFile(filepath.Join(root, "gone.go"), []byte("package beta\n"), 0o644)
	run("add", "-A")
	run("commit", "-q", "-m", "reviewed")
	run("rm", "-q", "gone.go")
	run("commit", "-q", "-m", "reviewed removal")
	reviewed := run("rev-parse", "HEAD")
	os.WriteFile(filepath.Join(root, "beta.go"), []byte("package beta\n// untrailed\n"), 0o644)
	run("commit", "-qam", "untrailed edit")
	edited := run("rev-parse", "HEAD")
	git := func(args ...string) ([]byte, error) { return RawHistoryGit(root, args...).Output() }
	approved := ReviewBundle{}
	approved.Payload.Subject.Entries = []ReviewBundleSubjectEntry{
		{Path: "beta.go", Action: "modified", Digest: digestBytes([]byte("package beta\n"))},
		{Path: "gone.go", Action: "removed"},
	}
	if !approvalAnchorHoldsReviewedContent(git, approved, reviewed) {
		t.Fatal("the reviewed snapshot does not authenticate")
	}
	if approvalAnchorHoldsReviewedContent(git, approved, edited) {
		t.Fatal("Anchor: an anchor on a commit with an untrailed edit authenticated")
	}
	os.WriteFile(filepath.Join(root, "gone.go"), []byte("package beta\n"), 0o644)
	os.WriteFile(filepath.Join(root, "beta.go"), []byte("package beta\n"), 0o644)
	run("add", "-A")
	run("commit", "-q", "-m", "recreated")
	if approvalAnchorHoldsReviewedContent(git, approved, run("rev-parse", "HEAD")) {
		t.Fatal("Anchor: an anchor where a reviewed removal is undone authenticated")
	}
}
