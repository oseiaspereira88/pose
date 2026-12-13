package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 32, N5: a removal that fails is not printed as PURGED, and
// a journal that cannot be read is said as such, not as a resolution.
func TestAPurgeSaysWhatReallyHappened(t *testing.T) {
	root, _ := archiveFixture(t)
	stuck := filepath.Join(root, ".pose", "knowledge", "archive", "stuck.md")
	if err := os.MkdirAll(filepath.Join(stuck, "inner"), 0o755); err != nil { // a non-empty directory cannot be removed
		t.Fatal(err)
	}
	var err error
	if label, note := purgeLabel(root, stuck, true, &err); label == "PURGED" || err == nil || !strings.Contains(note, "removal failed") {
		t.Fatalf("N5: a failed removal read %q %q (%v)", label, note, err)
	}
	journal := posemodel.InstancePath(root, "relocations")
	if err := os.MkdirAll(journal, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(journal, "broken.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if label, note := purgeLabel(root, stuck, false, &err); label != "KEPT" || !strings.Contains(note, "cannot be read") || strings.Contains(note, "resolves a recorded path") {
		t.Fatalf("N5: an unreadable journal read as a resolution: %q %q", label, note)
	}
}

// Batch round 32, N6: the journal's chains are resolved once per journal
// content, not once per purge candidate.
func TestThePurgeResolvesTheJournalOncePerContent(t *testing.T) {
	root, note := archiveFixture(t)
	to := filepath.Join(root, ".pose", "knowledge", "archive")
	if err := archiveRecorded(root, note, filepath.Join(to, filepath.Base(note)), "knowledge-archive"); err != nil {
		t.Fatal(err)
	}
	first, _ := journaled(root, filepath.Join(to, "a.md"))
	cached := journalResolved.resolved
	second, _ := journaled(root, filepath.Join(to, "b.md"))
	if first || second || len(cached) == 0 {
		t.Fatalf("unexpected hold: %v %v %v", first, second, cached)
	}
	journalResolved.resolved[filepath.ToSlash(filepath.Join(".pose", "knowledge", "archive", "c.md"))] = true
	if held, _ := journaled(root, filepath.Join(to, "c.md")); !held {
		t.Fatal("N6: the journal was resolved again for an unchanged content")
	}
}

// Batch round 32, N9: taking the archive lock leaves the checkout clean.
func TestTheArchiveLockLeavesTheCheckoutClean(t *testing.T) {
	root, _ := archiveFixture(t)
	release, err := lockKnowledgeArchive(root)
	if err != nil {
		t.Fatal(err)
	}
	release()
	out, err := exec.Command("git", "-C", root, "status", "--porcelain", "--untracked-files=all").Output()
	if err != nil || strings.TrimSpace(string(out)) != "" {
		t.Fatalf("N9: the lock dirtied the checkout: %q %v", out, err)
	}
}
