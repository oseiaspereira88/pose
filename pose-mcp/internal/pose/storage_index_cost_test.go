package pose

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func projectionStore(t *testing.T) ProjectRead {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("single-link metadata unavailable")
	}
	s := newIndexStore(t)
	publishTag(t, s, "a")
	return s
}

func TestStorageIndexOnlyReplacesChangedProjections(t *testing.T) {
	s := projectionStore(t)
	dir := indexDir(s.Root)
	writes := map[string]int{}
	defer func() { PublishFault = nil }()
	PublishFault = func(path string) error {
		if filepath.Dir(path) == dir {
			writes[filepath.Base(path)]++
		}
		return nil
	}
	out := outputsFor("a")
	name := "delivery-integrity.json"
	out[name] = outputsFor("b")[name]
	inputs := map[string]string{"specs": "sha256:b"}
	got, err := IndexWrites(s).PublishIndexGeneration(out, inputs)
	if err != nil || !got.Committed || len(writes) != 2 || writes[name] != 1 || writes[indexDescriptorName] != 1 {
		t.Fatalf("changed projection: %+v, writes %v: %v", got, writes, err)
	}
	clear(writes)
	again, err := IndexWrites(s).PublishIndexGeneration(out, inputs)
	if err != nil || !again.Unchanged || got.GenerationID != again.GenerationID || len(writes) != 0 {
		t.Fatalf("identical: %+v, writes %v: %v", again, writes, err)
	}
	inputs["specs"] = "sha256:c"
	bound, err := IndexWrites(s).PublishIndexGeneration(out, inputs)
	if err != nil || !bound.Committed || got.GenerationID == bound.GenerationID || len(writes) != 1 || writes[indexDescriptorName] != 1 {
		t.Fatalf("new inputs: %+v, writes %v: %v", bound, writes, err)
	}
	for name, want := range out {
		path := filepath.Join(indexGenerationDir(s.Root, bound.GenerationID), name)
		raw, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(raw, want) {
			t.Fatalf("immutable copy of %s: %v", name, err)
		}
	}
}

func TestStorageIndexRepairsUnsafeOrDivergedProjections(t *testing.T) {
	for _, kind := range []string{"symlink", "hardlink", "mode", "corrupt", "missing"} {
		t.Run(kind, func(t *testing.T) {
			s := projectionStore(t)
			name := IndexGenerationFiles[0]
			path := filepath.Join(indexDir(s.Root), name)
			other := filepath.Join(s.Root, "other")
			if err := os.Rename(path, other); err != nil {
				t.Fatal(err)
			}
			want := outputsFor("a")[name]
			var err error
			switch kind {
			case "symlink":
				err = os.Symlink(other, path)
			case "hardlink":
				err = os.Link(other, path)
			case "mode":
				err = os.WriteFile(path, want, 0o600)
			case "corrupt":
				err = os.WriteFile(path, bytes.Repeat([]byte("!"), len(want)), 0o644)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := IndexWrites(s).PublishIndexGeneration(outputsFor("a"), map[string]string{"specs": "sha256:b"}); err != nil {
				t.Fatal(err)
			}
			view := IndexReads(s).ReadIndexGeneration()
			assertWholeSet(t, view, "a")
			entry, ok := view.Descriptor.File(name)
			if !ok || len(view.Diverged) != 0 || !reusableIndexProjection(FilesOrNative(s.FS), path, entry) {
				t.Fatal("projection was not independently restored")
			}
			if raw, err := os.ReadFile(other); err != nil || !bytes.Equal(raw, want) {
				t.Fatal("unrelated target changed")
			}
		})
	}
}

func TestStorageIndexRefusesLateChangeBeforeDescriptorCommit(t *testing.T) {
	s := projectionStore(t)
	old := IndexReads(s).ReadIndexGeneration()
	path := filepath.Join(indexDir(s.Root), IndexGenerationFiles[0])
	defer func() { IndexPublishFault = nil }()
	IndexPublishFault = func(phase string) error {
		if phase == "before-commit" {
			return os.WriteFile(path, []byte("changed"), 0o644)
		}
		return nil
	}
	inputs := map[string]string{"specs": "sha256:b"}
	got, err := IndexWrites(s).PublishIndexGeneration(outputsFor("a"), inputs)
	IndexPublishFault = nil
	if !errors.Is(err, ErrPublishConflict) || got.Committed {
		t.Fatalf("late change: %+v, %v", got, err)
	}
	if view := IndexReads(s).ReadIndexGeneration(); !bytes.Equal(view.DescriptorBytes, old.DescriptorBytes) || len(view.Diverged) != 1 {
		t.Fatal("lost the old descriptor or hid the divergence")
	}
	if _, err := IndexWrites(s).PublishIndexGeneration(outputsFor("a"), inputs); err != nil || len(IndexReads(s).ReadIndexGeneration().Diverged) != 0 {
		t.Fatalf("retry: %v", err)
	}
}
