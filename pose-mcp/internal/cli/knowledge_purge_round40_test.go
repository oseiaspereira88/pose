package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Batch round 40, knowledge Expiry10: a note replaced by an unexpired one
// while the purge waits for its lock is kept, under its name, and an
// eligible note left as judged is purged.
func TestAPurgeRemovesOnlyTheNoteItJudged(t *testing.T) {
	root, _ := archiveFixture(t)
	archived := filepath.Join(root, ".pose", "knowledge", "archive", "2020-01-02-stale.md")
	stale := "---\ntype: note\nslug: stale\nexpires_at: 2020-01-02\n---\n\n# stale\n"
	fresh := "---\ntype: note\nslug: stale\nexpires_at: 2999-01-01\n---\n\n# fresh\n"
	os.WriteFile(archived, []byte(stale), 0o644)
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	beforePurgeLock = func() {
		os.Remove(archived)
		os.WriteFile(archived, []byte(fresh), 0o644)
	}
	defer func() { beforePurgeLock = nil }()
	var out, errOut bytes.Buffer
	knowledgeHousekeepingAt(root, []string{"purge-archived", "--apply"}, &out, &errOut, now)
	if raw, err := os.ReadFile(archived); err != nil || string(raw) != fresh {
		t.Fatalf("Expiry10: the unexpired replacement was purged: %v %q\n%s%s", err, raw, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "KEPT|") || !strings.Contains(out.String(), "changed since it was judged") {
		t.Fatalf("Expiry10: the kept replacement was not said: %s %s", out.String(), errOut.String())
	}
	// Rewritten in place to the same size and time: only its own bytes
	// say it is no longer eligible.
	os.WriteFile(archived, []byte(stale), 0o644)
	info, _ := os.Stat(archived)
	same := strings.Replace(stale, "2020-01-02\n---", "2999-01-02\n---", 1)
	beforePurgeLock = func() {
		f, _ := os.OpenFile(archived, os.O_WRONLY, 0)
		f.WriteAt([]byte(same), 0)
		f.Close()
		os.Chtimes(archived, info.ModTime(), info.ModTime())
	}
	out.Reset()
	knowledgeHousekeepingAt(root, []string{"purge-archived", "--apply"}, &out, &errOut, now)
	if raw, err := os.ReadFile(archived); err != nil || string(raw) != same || !strings.Contains(out.String(), "no longer eligible") {
		t.Fatalf("Expiry10: a note no longer eligible was purged: %v %s", err, out.String())
	}
	beforePurgeLock = nil
	os.WriteFile(archived, []byte(stale), 0o644)
	out.Reset()
	knowledgeHousekeepingAt(root, []string{"purge-archived", "--apply"}, &out, &errOut, now)
	if _, err := os.Lstat(archived); !os.IsNotExist(err) || !strings.Contains(out.String(), "PURGED|") {
		t.Fatalf("the judged note was not purged: %v %s", err, out.String())
	}
	entries, _ := os.ReadDir(filepath.Dir(archived))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".pose-archiving-") {
			t.Fatalf("a claim was left behind: %s", e.Name())
		}
	}
}
