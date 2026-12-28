package release

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type fixtureFiles struct{}

func (fixtureFiles) Lstat(p string) (os.FileInfo, error)     { return os.Lstat(p) }
func (fixtureFiles) ReadDir(p string) ([]os.DirEntry, error) { return os.ReadDir(p) }
func (fixtureFiles) MkdirAll(p string, m os.FileMode) error  { return os.MkdirAll(p, m) }

func TestCutResume(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	archive := filepath.Join(base, "archive")
	pending := filepath.Join(base, "unreleased")
	if err := os.Mkdir(pending, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pending, "one"), []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	fragments := []ReleaseFragment{{Path: "one", Digest: ReleaseDigest("one")}}
	read := func(path string) ([]byte, error) {
		b, e := os.ReadFile(path)
		if errors.Is(e, os.ErrNotExist) {
			return nil, nil
		}
		return b, e
	}
	inspect := func() *Inventory {
		plan, err := InspectInventory(fixtureFiles{}, read, base, archive, fragments, false)
		if err != nil {
			t.Fatal(err)
		}
		return plan
	}
	artifact := func(name string) Artifact { return Artifact{filepath.Join(base, name), []byte(name)} }
	cut := Cut{Intent: artifact("intent"), Notes: artifact("notes"), Manifest: artifact("manifest"), Receipt: artifact("receipt")}
	var steps []string
	stop := errors.New("interrupted")
	ops := Preparation{Files: fixtureFiles{}, Read: read, Begin: func() {}, Step: func(string) {}, Effect: func(string, string) {},
		Publish: func(step, path string, data []byte) error {
			steps = append(steps, step)
			return os.WriteFile(path, data, 0600)
		},
		RenameNoReplace: os.Rename, Recheck: func() error { return stop }, Gaps: func() []string { return nil }}
	if err := inspect().Commit(cut, ops); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	cut.IntentExists = true
	ops.Recheck = func() error { return nil }
	plan := inspect()
	if len(plan.Pending) != 0 {
		t.Fatal(plan.Pending)
	}
	ops.Gaps = func() []string { return []string{"changed fragment"} }
	if err := plan.Commit(cut, ops); err == nil || !slices.Equal(steps, []string{"intent", "notes", "manifest"}) {
		t.Fatal(err, steps)
	}
	cut.NotesExists = true
	cut.ManifestExists = true
	ops.Gaps = func() []string { return nil }
	plan, err := InspectInventory(fixtureFiles{}, read, base, archive, fragments, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := plan.Commit(cut, ops); err != nil || !slices.Equal(steps, []string{"intent", "notes", "manifest", "receipt"}) {
		t.Fatal(err, steps)
	}
	if err := os.WriteFile(filepath.Join(archive, "one"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectInventory(fixtureFiles{}, read, base, archive, fragments, true); err == nil {
		t.Fatal("changed archive accepted")
	}
}

func TestCheckReleaseInputs(t *testing.T) {
	t.Parallel()
	f := []ReleaseFragment{{Spec: "one"}}
	check := Check{PreparationGap: func() string { return "" }, TagState: func() ([]string, bool) { return nil, false }, Tagged: func() []string { return []string{"historical"} }, Prepared: func() []string { return []string{"current"} }, Pending: func() ([]ReleaseFragment, error) { return f, nil }, Journal: func() (string, []string, error) { return "tagged", nil, nil }}
	duplicate := "fragment exists in pending and released locations: one"
	if got := check.Gaps("v1", f); !slices.Equal(got, []string{"current", duplicate, "the events record tagged, and the tag v1 does not exist"}) {
		t.Fatal(got)
	}
	check.TagState = func() ([]string, bool) { return nil, true }
	if got := check.Gaps("v1", f); !slices.Equal(got, []string{"historical", duplicate}) {
		t.Fatal(got)
	}
}
