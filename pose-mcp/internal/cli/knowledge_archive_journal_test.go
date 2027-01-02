package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-knowledge-archive-records-its-moves: an archived artifact stays
// resolvable at the path sealed evidence recorded, and a purge keeps an
// archived file the journal resolves a recorded path to.
func TestKnowledgeArchiveRecordsItsMoves(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	git := func(args ...string) {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	git("config", "user.name", "Dev")
	git("config", "user.email", "dev@example.invalid")
	rel := ".pose/knowledge/2020-01-01-note-old.md"
	if err := os.MkdirAll(filepath.Join(root, ".pose", "knowledge"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte("---\ntype: note\nslug: old\nexpires_at: 2020-02-01\n---\n\n# note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "note")
	var out, errOut bytes.Buffer
	if code := cmdKnowledgeHousekeeping(root, []string{"archive-expired", "--apply"}, &out, &errOut); code != 0 {
		t.Fatalf("archive: %d %s %s", code, out.String(), errOut.String())
	}
	resolved, err := posemodel.Evidence((posemodel.Store{Root: root})).ResolveRelocatedPath(rel)
	if err != nil || resolved != ".pose/knowledge/archive/2020-01-01-note-old.md" {
		t.Fatalf("R1: the archived note does not resolve from its recorded path: %q %v", resolved, err)
	}
	// R3: a citation of the archived artifact still resolves.
	r := render(&out, &errOut)
	if err := os.MkdirAll(filepath.Join(root, ".pose", "specs", "cites"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "specs", "cites", "spec.md"), []byte("---\nslug: cites\n---\n\nSee knowledge:old.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if failures := validateKnowledgeRefsWith(root, r); failures != 0 {
		t.Fatalf("R3: the archived artifact's citation does not resolve: %s", out.String())
	}
	out.Reset()
	if code := cmdKnowledgeHousekeeping(root, []string{"purge-archived", "--apply"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "KEPT|") {
		t.Fatalf("R2: the purge did not keep the journaled file: %d %s", code, out.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".pose", "knowledge", "archive", "2020-01-01-note-old.md")); err != nil {
		t.Fatalf("R2: the journaled file was purged: %v", err)
	}
}
