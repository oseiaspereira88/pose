package pose

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 31, J13Fallback: a file record not resolved through blocks the
// directory move that contains it, so the directory never stands in for it.
func TestAnUntrustedFileRecordIsNotReplacedByItsDirectoryMove(t *testing.T) {
	same := func(p string) string { return p }
	tracked := func(p string) bool { return p == "arch/a.md" }
	idx := newRelocationIndex([]RelocationEntry{
		{From: "docs", To: "arch", Digest: RelocationDirectoryDigest, Kind: "directory"},
		{From: "docs/a.md", To: "elsewhere/a.md", Digest: "sha256:x", untrusted: true},
	}, same)
	if to, ok := idx.relocatedDestination("docs/a.md", tracked); ok {
		t.Fatalf("J13Fallback: docs/a.md resolved to %s through its directory", to)
	}
	idx = newRelocationIndex([]RelocationEntry{{From: "docs", To: "arch", Digest: RelocationDirectoryDigest, Kind: "directory"}}, same)
	if to, ok := idx.relocatedDestination("docs/a.md", tracked); !ok || to != "arch/a.md" {
		t.Fatalf("a directory move no longer resolves its files: %s %v", to, ok)
	}
}

// Batch round 31, J13Inherited and J13Snapshot: a chain's tracked
// destination must hold, in the worktree, the bytes its first file move
// carried.
func TestAChainEndsAtTheBytesItsFileMoveCarried(t *testing.T) {
	// The stopping file is read in the pinned commit too (batch round 33,
	// N1501): the fixture commits it.
	root := relocationRepo(t)
	writeRelocated(t, root, "arch/a.md", "carried\n")
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "a"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	digest, err := digestConfined(NativeFiles(), root, "arch/a.md")
	if err != nil {
		t.Fatal(err)
	}
	origin := &relocationOrigin{files: NativeFiles(), root: root}
	entries := []RelocationEntry{
		{From: "src/a.md", To: "docs/a.md", Digest: digest, origin: origin},
		{From: "docs", To: "arch", Digest: RelocationDirectoryDigest, Kind: "directory", origin: origin},
	}
	tracked := func(p string) bool { return p == "arch/a.md" }
	if to, ok := newRelocationIndex(entries, func(p string) string { return p }).relocatedDestination("src/a.md", tracked); !ok || to != "arch/a.md" {
		t.Fatalf("a chain carrying its bytes did not resolve: %s %v", to, ok)
	}
	writeRelocated(t, root, "arch/a.md", "other bytes\n")
	if to, ok := newRelocationIndex(entries, func(p string) string { return p }).relocatedDestination("src/a.md", tracked); ok {
		t.Fatalf("J13Snapshot: a directory hop to other bytes resolved to %s", to)
	}
	os.Remove(filepath.Join(root, "arch", "a.md"))
	if to, ok := newRelocationIndex(entries, func(p string) string { return p }).relocatedDestination("src/a.md", tracked); ok {
		t.Fatalf("J13Inherited: an index name over a deleted file resolved to %s", to)
	}
}

// Batch round 31, J13Fork: a committed fork stays a fork when one of its
// records is deleted in the worktree.
func TestDeletingOneSideOfACommittedForkKeepsItAmbiguous(t *testing.T) {
	root := relocationRepo(t)
	writeRelocated(t, root, "b/lib.go", "package lib\n")
	writeRelocated(t, root, "c/lib.go", "package lib\n")
	first, err := Evidence((Store{Root: root})).RecordRelocation("a/lib.go", "b/lib.go", "m")
	if err != nil {
		t.Fatal(err)
	}
	second := first
	second.To = "c/lib.go"
	raw, _ := json.MarshalIndent(second, "", "  ")
	dir := InstancePath(root, "relocations")
	if err := os.WriteFile(filepath.Join(dir, relocationEntryName(second)), append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	commitAll(t, root, "fork")
	os.Remove(filepath.Join(dir, relocationEntryName(second)))
	got := LoadRelocationsIn(NativeFiles(), root)
	for _, e := range got {
		if e.SchemaVersion == relocationJournalUnreadable {
			t.Fatalf("the journal did not read: %s", e.From)
		}
	}
	tracked := func(p string) bool { return strings.HasSuffix(p, "/lib.go") }
	if to, ok := newRelocationIndex(got, func(p string) string { return p }).relocatedDestination("a/lib.go", tracked); ok {
		t.Fatalf("J13Fork: deleting one committed side resolved a/lib.go to %s", to)
	}
	if out, err := exec.Command("git", "-C", root, "status", "--short").CombinedOutput(); err != nil || len(out) == 0 {
		t.Fatalf("fixture: the deletion is not in the worktree: %v %s", err, out)
	}
}

// Batch round 31, J13Reason: an artifact whose journaled destination holds
// other content is reported with that cause and its remedy, not as a file
// to commit.
func TestAChangedDestinationIsNamedAsTheCause(t *testing.T) {
	from, to := "docs/a.md", "arch/a.md"
	claims := []ArtifactClaim{{Spec: "alpha", Action: "created", Path: from}}
	moved := RelocationEntry{From: from, To: to, Digest: "sha256:x", Operation: "m", untrusted: true, untrustedWhy: "holds other content than the move carried"}
	_, graph := relocationExistence(t, ArtifactPolicy{}, claims, []string{to, ".pose/specs/alpha.md"}, []RelocationEntry{moved})
	raw, _ := json.Marshal(graph.Findings)
	if !strings.Contains(string(raw), "moved it to arch/a.md, which holds other content") || !strings.Contains(string(raw), "restore the moved file") {
		t.Fatalf("J13Reason: the changed destination is not named: %s", raw)
	}
	moved.untrustedWhy = ""
	_, graph = relocationExistence(t, ArtifactPolicy{}, claims, []string{to, ".pose/specs/alpha.md"}, []RelocationEntry{moved})
	raw, _ = json.Marshal(graph.Findings)
	if !strings.Contains(string(raw), "commit the artifact") {
		t.Fatalf("a missing artifact lost its remedy: %s", raw)
	}
}

// Batch round 31, J13Reason: the journal read says why a committed move's
// destination is not resolved through.
func TestAJournalReadNamesAChangedDestination(t *testing.T) {
	root := relocationRepo(t)
	writeRelocated(t, root, "arch/a.md", "carried\n")
	if _, err := Evidence((Store{Root: root})).RecordRelocation("docs/a.md", "arch/a.md", "m"); err != nil {
		t.Fatal(err)
	}
	commitAll(t, root, "move")
	writeRelocated(t, root, "arch/a.md", "edited later\n")
	got := LoadRelocationsIn(NativeFiles(), root)
	if len(got) != 1 || !got[0].untrusted || !strings.Contains(got[0].untrustedWhy, "other content") {
		t.Fatalf("J13Reason: the changed destination's cause is not kept: %+v", got)
	}
}
