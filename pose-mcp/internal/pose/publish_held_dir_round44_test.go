package pose

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// heldDirFixture is a directory holding results.json with "old\n".
func heldDirFixture(t *testing.T) (string, string, *os.Root) {
	t.Helper()
	tmp := t.TempDir()
	target := filepath.Join(tmp, "results.json")
	if err := os.WriteFile(target, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir, err := os.OpenRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dir.Close() })
	return tmp, target, dir
}

// Batch round 44, relocation Retry23: a writer that replaces the name
// between the rename and its check is never published over by another
// attempt, nor undone; the prior result is kept aside.
func TestAWriterBeforeTheCheckIsNotRetriedOver(t *testing.T) {
	tmp, target, dir := heldDirFixture(t)
	writes := 0
	beforeHeldDirVerify = func(_ *os.Root, _ string) {
		if writes > 0 {
			return
		}
		writes++
		os.WriteFile(target+".other", []byte("other\n"), 0o644)
		os.Rename(target+".other", target)
	}
	calls := 0
	PublishFault = func(string) error { calls++; return nil }
	t.Cleanup(func() { beforeHeldDirVerify, PublishFault = nil, nil })
	if err := publishInHeldDir(dir, target, []byte("new\n"), 0o444); err == nil {
		t.Fatal("Retry23: a publication lost to another writer was not said")
	}
	if calls != 1 {
		t.Fatalf("Retry23: the write was attempted %d times over another writer", calls)
	}
	assertKeptAside(t, tmp, target, "other\n")
}

// Batch round 44, relocation Undo23: a writer that puts its result at the
// name after the undo took it back is never overwritten by the prior
// result, nor removed.
func TestAWriterAfterTheUndoClaimStays(t *testing.T) {
	tmp, target, dir := heldDirFixture(t)
	edits := 0
	beforeHeldDirVerify = func(_ *os.Root, base string) {
		// The published file is edited in place: the check fails while
		// the name is still this call's own.
		if edits < 3 {
			edits++
			os.Chmod(target, 0o644)
			os.WriteFile(target, []byte("bad\n"), 0o644)
		}
	}
	afterHeldDirClaim = func(_ *os.Root, _ string) {
		os.WriteFile(target+".other", []byte("other\n"), 0o644)
		os.Rename(target+".other", target)
	}
	t.Cleanup(func() { beforeHeldDirVerify, afterHeldDirClaim = nil, nil })
	err := publishInHeldDir(dir, target, []byte("new\n"), 0o444)
	if err == nil {
		t.Fatal("Undo23: the failed publication was not said")
	}
	assertKeptAside(t, tmp, target, "other\n")
	for _, name := range []string{"bad\n"} {
		entries, _ := os.ReadDir(tmp)
		for _, e := range entries {
			if raw, _ := os.ReadFile(filepath.Join(tmp, e.Name())); string(raw) == name {
				t.Fatalf("Undo23: this call's own bad file was left at %s", e.Name())
			}
		}
	}
}

// Batch round 44, relocation Swap23: the staging file lies in a private
// directory made for the write, named as an interrupted write is told, and
// both go once the write is published.
func TestTheStagingFileLiesInAPrivateDirectory(t *testing.T) {
	tmp, target, dir := heldDirFixture(t)
	seen := false
	PublishFault = func(string) error {
		entries, _ := os.ReadDir(tmp)
		for _, e := range entries {
			if e.Name() == "results.json" || !IsPublisherStaging(e.Name()) || !e.IsDir() {
				continue
			}
			info, err := os.Stat(filepath.Join(tmp, e.Name()))
			inner, ierr := os.Stat(filepath.Join(tmp, e.Name(), e.Name()))
			seen = seen || (err == nil && ierr == nil && (runtime.GOOS == "windows" || info.Mode().Perm() == 0o700) && inner.Mode().IsRegular())
		}
		return nil
	}
	t.Cleanup(func() { PublishFault = nil })
	if err := publishInHeldDir(dir, target, []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !seen {
		t.Fatal("Swap23: the staging file was not in a private directory")
	}
	entries, _ := os.ReadDir(tmp)
	if len(entries) != 1 {
		t.Fatalf("Swap23: names were left beside the result: %v", entries)
	}
}

// Batch round 45, relocation Retry24: a publication edited in place, the
// name still this call's own, is not staged again: a writer that reaches
// the name meanwhile is never published over, and the prior result is
// put back from aside.
func TestAnEditedPublicationIsNotStagedAgain(t *testing.T) {
	_, target, dir := heldDirFixture(t)
	beforeHeldDirVerify = func(_ *os.Root, _ string) {
		os.Chmod(target, 0o644)
		os.WriteFile(target, []byte("bad\n"), 0o644)
	}
	calls := 0
	PublishFault = func(string) error { calls++; return nil }
	t.Cleanup(func() { beforeHeldDirVerify, PublishFault = nil, nil })
	if err := publishInHeldDir(dir, target, []byte("new\n"), 0o444); err == nil {
		t.Fatal("Retry24: an edited publication was not said")
	}
	if calls != 1 {
		t.Fatalf("Retry24: the write was staged %d times", calls)
	}
	if raw, _ := os.ReadFile(target); string(raw) != "old\n" {
		t.Fatalf("Retry24: the prior result was not put back: %q", raw)
	}
}

// Batch round 45, relocation Undo24: with no prior result, a directory at
// the name fails the publication and is left where it is, under its name,
// and the reason is said.
func TestAForeignNameIsNotTakenAside(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "results.json")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "keep"), []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir, err := os.OpenRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	claims := 0
	afterHeldDirClaim = func(*os.Root, string) { claims++ }
	t.Cleanup(func() { afterHeldDirClaim = nil })
	if err := publishInHeldDir(dir, target, []byte("new\n"), 0o444); err == nil {
		t.Fatal("fixture: a file was published over a directory")
	}
	if claims != 0 {
		t.Fatal("Undo24: a name holding none of this call's objects was taken aside")
	}
	if raw, err := os.ReadFile(filepath.Join(target, "keep")); err != nil || string(raw) != "keep\n" {
		t.Fatalf("Undo24: the directory at the name was moved: %v", err)
	}
	entries, _ := os.ReadDir(tmp)
	if len(entries) != 1 {
		t.Fatalf("Undo24: names were left beside the target: %d", len(entries))
	}
}
