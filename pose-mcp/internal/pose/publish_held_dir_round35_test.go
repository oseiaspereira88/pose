package pose

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 35, relocation Stage17: a staging file replaced after it was
// synced and closed is never renamed over the target, nor removed.
func TestAReplacedStagingFileIsNotPublished(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "results.json")
	if err := os.WriteFile(target, []byte("evidence\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir, err := os.OpenRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	var swapped string
	PublishFault = func(string) error {
		entries, _ := os.ReadDir(tmp)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".results.json.") && e.IsDir() {
				swapped = filepath.Join(tmp, e.Name(), e.Name())
				other := filepath.Join(tmp, "forged")
				os.WriteFile(other, []byte("forged\n"), 0o644)
				os.Rename(other, swapped)
			}
		}
		return nil
	}
	defer func() { PublishFault = nil }()
	if err := publishInHeldDir(dir, target, []byte("new\n"), 0o644); err == nil {
		t.Fatal("Stage17: a replaced staging file was published")
	}
	if raw, _ := os.ReadFile(target); string(raw) != "evidence\n" {
		t.Fatalf("Stage17: the target was replaced: %q", raw)
	}
	if swapped == "" {
		t.Fatal("fixture: no staging file was seen")
	}
	if raw, _ := os.ReadFile(swapped); string(raw) != "forged\n" {
		t.Fatal("Stage17: the replacement at the staging name was removed")
	}
}

// Batch round 36, relocation Stage18: a staging file edited in place after
// its check, its size and time kept, is caught once published. As batch
// round 45, relocation Retry24, settles it, the write is not published
// again: the edited publication is undone and the failure is said.
func TestAnEditedStagingFileIsUndoneNotPublishedAgain(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "results.json")
	dir, err := os.OpenRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	edits := 0
	PublishFault = func(string) error {
		if edits > 0 {
			return nil
		}
		entries, _ := os.ReadDir(tmp)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".results.json.") && e.IsDir() {
				path := filepath.Join(tmp, e.Name(), e.Name())
				info, _ := os.Stat(path)
				os.Chmod(path, 0o644)
				f, _ := os.OpenFile(path, os.O_WRONLY, 0)
				f.WriteAt([]byte("bad\n"), 0)
				f.Close()
				os.Chtimes(path, info.ModTime(), info.ModTime())
				edits++
			}
		}
		return nil
	}
	defer func() { PublishFault = nil }()
	if err := publishInHeldDir(dir, target, []byte("new\n"), 0o444); err == nil {
		t.Fatal("Retry24: an edited publication was not said")
	}
	if edits != 1 {
		t.Fatal("fixture: the staging file was not edited")
	}
	if raw, err := os.ReadFile(target); err == nil {
		t.Fatalf("Retry24: an edited publication was left or published again: %q", raw)
	}
}

// Batch round 37, relocation Stage19: a staging file edited on every
// attempt fails the publication and leaves the prior result in place.
func TestAPublicationEditedEveryTimeKeepsThePriorResult(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "results.json")
	if err := os.WriteFile(target, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir, err := os.OpenRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	PublishFault = func(string) error {
		entries, _ := os.ReadDir(tmp)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".results.json.") && e.IsDir() {
				// The staging file lies in its private directory; the prior
				// result kept aside is a file of its own.
				path := filepath.Join(tmp, e.Name())
				if e.IsDir() {
					path = filepath.Join(path, e.Name())
				}
				if raw, _ := os.ReadFile(path); string(raw) == "old\n" {
					continue // the prior result kept aside
				}
				info, err := os.Stat(path)
				if err != nil {
					continue
				}
				os.Chmod(path, 0o644)
				f, _ := os.OpenFile(path, os.O_WRONLY, 0)
				f.WriteAt([]byte("bad\n"), 0)
				f.Close()
				os.Chmod(path, info.Mode().Perm())
				os.Chtimes(path, info.ModTime(), info.ModTime())
			}
		}
		return nil
	}
	defer func() { PublishFault = nil }()
	if err := publishInHeldDir(dir, target, []byte("new\n"), 0o444); err == nil {
		t.Fatal("Stage19: bad bytes were published")
	}
	if raw, _ := os.ReadFile(target); string(raw) != "old\n" {
		t.Fatalf("Stage19: the prior result was not kept: %q", raw)
	}
	entries, _ := os.ReadDir(tmp)
	if len(entries) != 1 {
		names := []string{}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("Stage19: names were left beside the result: %v", names)
	}
}

// Batch round 37, relocation Clean19: a replacement put at the staging name
// is not removed when the publication then fails.
func TestAFailedPublicationLeavesAReplacedStagingName(t *testing.T) {
	tmp := t.TempDir()
	dir, err := os.OpenRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	var replaced string
	PublishFault = func(string) error {
		entries, _ := os.ReadDir(tmp)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".results.json.") && e.IsDir() {
				replaced = filepath.Join(tmp, e.Name(), e.Name())
				// Created before the staging file goes, so it is another
				// inode.
				other := filepath.Join(tmp, "theirs")
				os.WriteFile(other, []byte("theirs\n"), 0o644)
				os.Rename(other, replaced)
			}
		}
		return errors.New("injected")
	}
	defer func() { PublishFault = nil }()
	if err := publishInHeldDir(dir, filepath.Join(tmp, "results.json"), []byte("new\n"), 0o644); err == nil {
		t.Fatal("fixture: the fault did not fail the publication")
	}
	if raw, err := os.ReadFile(replaced); err != nil || string(raw) != "theirs\n" {
		t.Fatalf("Clean19: the replacement at the staging name was removed: %q %v", raw, err)
	}
}

// round38Edit edits the staging file of results.json in place, same size
// and time, as a writer racing the publication would.
func round38Edit(tmp string) {
	entries, _ := os.ReadDir(tmp)
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".results.json.") || !e.IsDir() {
			continue
		}
		path := filepath.Join(tmp, e.Name(), e.Name())
		if raw, _ := os.ReadFile(path); string(raw) == "old\n" {
			continue
		}
		info, _ := os.Stat(path)
		os.Chmod(path, 0o644)
		f, _ := os.OpenFile(path, os.O_WRONLY, 0)
		f.WriteAt([]byte("bad\n"), 0)
		f.Close()
		os.Chmod(path, info.Mode().Perm())
		os.Chtimes(path, info.ModTime(), info.ModTime())
	}
}

// Batch round 38, relocation Retry20: with no prior result, an edited
// publication followed by a failing attempt leaves no bad result.
func TestAFailingRetryRemovesTheBadPublication(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "results.json")
	dir, err := os.OpenRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	calls := 0
	PublishFault = func(string) error {
		calls++
		if calls == 1 {
			round38Edit(tmp)
			return nil
		}
		return errors.New("injected")
	}
	defer func() { PublishFault = nil }()
	if err := publishInHeldDir(dir, target, []byte("new\n"), 0o444); err == nil {
		t.Fatal("fixture: the publication succeeded")
	}
	if raw, err := os.ReadFile(target); err == nil {
		t.Fatalf("Retry20: a bad publication was left live: %q", raw)
	}
}

// Batch round 38, relocation Backup20: a result that cannot be kept aside
// is not replaced.
func TestAnUnprotectedResultIsNotReplaced(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "results.json")
	os.WriteFile(target, []byte("old\n"), 0o644)
	dir, err := os.OpenRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	heldDirLinkAside = func(*os.Root, string) (string, error) { return "", errors.New("no links here") }
	defer func() { heldDirLinkAside = linkAsideInHeldDir }()
	if err := publishInHeldDir(dir, target, []byte("new\n"), 0o444); err == nil {
		t.Fatal("Backup20: an unprotected result was replaced")
	}
	if raw, _ := os.ReadFile(target); string(raw) != "old\n" {
		t.Fatalf("Backup20: the result changed: %q", raw)
	}
}

// Batch round 38, relocation Restore20: another writer's result at the
// name is not overwritten by the rollback.
func TestTheRollbackLeavesAnotherWritersResult(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "results.json")
	os.WriteFile(target, []byte("old\n"), 0o644)
	dir, err := os.OpenRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	PublishFault = func(string) error {
		other := filepath.Join(tmp, "other")
		os.WriteFile(other, []byte("theirs\n"), 0o644)
		os.Rename(other, target)
		return errors.New("injected")
	}
	defer func() { PublishFault = nil }()
	if err := publishInHeldDir(dir, target, []byte("new\n"), 0o444); err == nil {
		t.Fatal("fixture: the publication succeeded")
	}
	if raw, _ := os.ReadFile(target); string(raw) != "theirs\n" {
		t.Fatalf("Restore20: another writer's result was overwritten: %q", raw)
	}
}
