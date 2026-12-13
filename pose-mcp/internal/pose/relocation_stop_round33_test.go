package pose

import (
	"os/exec"
	"testing"
)

// Batch round 33, N1501: the file a chain stops at is read in the pinned
// commit: a destination only staged under a committed directory move
// resolves nothing.
func TestAChainStopsOnlyAtACommittedFile(t *testing.T) {
	root := relocationRepo(t)
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	writeRelocated(t, root, "new/other.md", "other\n")
	git("add", "-A")
	git("commit", "-q", "-m", "new")
	writeRelocated(t, root, "new/x.md", "staged\n")
	git("add", "new/x.md")
	origin := &relocationOrigin{files: NativeFiles(), root: root}
	entries := []RelocationEntry{{From: "old", To: "new", Digest: RelocationDirectoryDigest, Kind: "directory", origin: origin}}
	tracked := func(p string) bool { return p == "new/x.md" || p == "new/other.md" }
	idx := newRelocationIndex(entries, func(p string) string { return p })
	if to, ok := idx.relocatedDestination("old/x.md", tracked); ok {
		t.Fatalf("N1501: a staged file resolved as the end of a committed directory move: %s", to)
	}
	if to, ok := idx.relocatedDestination("old/other.md", tracked); !ok || to != "new/other.md" {
		t.Fatalf("a committed file under the move did not resolve: %s %v", to, ok)
	}
}
