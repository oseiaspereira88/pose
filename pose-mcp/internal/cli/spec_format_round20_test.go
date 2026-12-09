package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Batch round 20, N1: a move whose journal entry cannot be written is undone
// and fails the command, in the JSON mode as well.
func TestAMoveThatCannotBeRecordedIsUndone(t *testing.T) {
	root := t.TempDir()
	specs := filepath.Join(root, ".pose", "specs")
	mustWrite(t, filepath.Join(specs, "2026-10-04-amended.md"), amendSpec)
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-qm", "base"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	// The journal's place is a file: no entry can be written there.
	mustWrite(t, filepath.Join(root, ".pose", "relocations"), "blocked\n")
	var out, errB bytes.Buffer
	code := 0
	inDir(t, root, func() {
		code = Main([]string{"spec-format", "migrate", "amended", "--format", "folder", "--json"}, &out, &errB)
	})
	if code == 0 {
		t.Fatalf("N1: an unrecorded move exited 0: %s", out.String())
	}
	if _, err := os.Stat(filepath.Join(specs, "2026-10-04-amended.md")); err != nil {
		t.Fatalf("N1: the unrecorded move was not undone: %v", err)
	}
}
