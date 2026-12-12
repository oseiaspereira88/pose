package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 28, N11IgnoreOutputBound: a rewrite that would outgrow the
// bound its input is read under is refused before anything is written.
func TestAnIgnoreRewritePastTheBoundIsRefused(t *testing.T) {
	root := t.TempDir()
	rule := ".pose/a\n"
	body := strings.Repeat(rule, (ignoreFileMaxBytes-1024)/len(rule))
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	moves := []LayoutMove{{From: ".pose/a", To: ".pose/a-much-longer-destination-path"}}
	if _, _, err := planIgnoreRewrite(root, moves); err == nil || !strings.Contains(err.Error(), "would exceed") {
		t.Fatalf("N11IgnoreOutputBound: a rewrite past %d bytes was planned: %v", ignoreFileMaxBytes, err)
	}
	// The same rewrite under the bound is planned.
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(rule), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, _, err := planIgnoreRewrite(root, moves); err != nil || !strings.Contains(string(out), ".pose/a-much-longer-destination-path") {
		t.Fatalf("a small rewrite was not planned: %v %q", err, out)
	}
}

// Batch round 28, N11StandalonePreviewBound: a standalone file past the
// relocation content bound is refused from its size, before it is read.
func TestAStandaloneFilePastTheBoundIsNotRead(t *testing.T) {
	full := filepath.Join(t.TempDir(), "big")
	f, err := os.Create(full)
	if err != nil {
		t.Fatal(err)
	}
	// A sparse file: its size is past the bound without the bytes on disk.
	if err := f.Truncate(relocationContentMaxBytes + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err := layoutFingerprint(full, ""); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("N11StandalonePreviewBound: a file past the bound was fingerprinted: %v", err)
	}
}

// Batch round 28, MigrationCapacityPreflight: a migration whose records
// would pass the journal's ceiling is refused before any move.
func TestTheMigrationReservesItsJournalRecords(t *testing.T) {
	root := relocationRepo(t)
	saved := relocationJournalMaxEntries
	t.Cleanup(func() { relocationJournalMaxEntries = saved })
	moves := []LayoutMove{{From: "a", To: "b", Dir: true}, {From: "c", To: "d", Dir: true}}
	journal := filepath.Join(root, ".pose", "relocations")
	// Batch round 30, J12Capacity: the count is the writer's, listed names,
	// new records and one temporary slot. Empty, two records need three.
	relocationJournalMaxEntries = 2
	if err := preflightLayoutRecords(root, journal, moves); err == nil || !strings.Contains(err.Error(), "past its ceiling") {
		t.Fatalf("MigrationCapacityPreflight: the preflight passed a journal that cannot take the plan: %v", err)
	}
	relocationJournalMaxEntries = 3
	if err := preflightLayoutRecords(root, journal, moves); err != nil && strings.Contains(err.Error(), "past its ceiling") {
		t.Fatalf("J12Capacity: an empty journal with room for two records was refused: %v", err)
	}
	// Three names the reader ignores still take slots.
	os.MkdirAll(journal, 0o755)
	for _, name := range []string{"notes.txt", "README", ".keep"} {
		os.WriteFile(filepath.Join(journal, name), []byte("x"), 0o644)
	}
	relocationJournalMaxEntries = 5
	if err := preflightLayoutRecords(root, journal, moves); err == nil || !strings.Contains(err.Error(), "past its ceiling") {
		t.Fatalf("J12Capacity: ignored names were not counted: %v", err)
	}
	relocationJournalMaxEntries = 100
	if err := preflightLayoutRecords(root, filepath.Join(root, ".pose", "relocations"), moves); err != nil && strings.Contains(err.Error(), "past its ceiling") {
		t.Fatalf("a journal with room was refused: %v", err)
	}
}
