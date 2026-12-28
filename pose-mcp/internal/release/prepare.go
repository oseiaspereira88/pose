package release

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
)

type ArchiveFiles interface {
	Lstat(string) (fs.FileInfo, error)
	ReadDir(string) ([]fs.DirEntry, error)
	MkdirAll(string, fs.FileMode) error
}
type move struct {
	from, to string
	pending  bool
	digest   string
}

type Inventory struct {
	archive string
	moves   []move
	Pending map[string]string
}

// InspectInventory requires exactly one verified copy per fragment, even on resume.
func InspectInventory(files ArchiveFiles, read func(string) ([]byte, error), base, archive string, fragments []ReleaseFragment, notesExist bool) (*Inventory, error) {
	if st, err := files.Lstat(archive); err == nil {
		if !st.IsDir() {
			return nil, fmt.Errorf("unsafe archive %s", archive)
		}
		entries, err := files.ReadDir(archive)
		if err != nil {
			return nil, err
		}
		known := map[string]bool{}
		for _, f := range fragments {
			known[f.Path] = true
		}
		for _, e := range entries {
			if !known[e.Name()] {
				return nil, fmt.Errorf("unexpected archive entry %s", e.Name())
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var moves []move
	pending := map[string]string{}
	for _, f := range fragments {
		if filepath.Base(f.Path) != f.Path {
			return nil, fmt.Errorf("invalid fragment path %s", f.Path)
		}
		from, to := filepath.Join(base, "unreleased", f.Path), filepath.Join(archive, f.Path)
		a, err := read(from)
		if err != nil {
			return nil, err
		}
		b, err := read(to)
		if err != nil {
			return nil, err
		}
		if (a == nil) == (b == nil) || a != nil && (notesExist || ReleaseDigest(string(a)) != f.Digest) || b != nil && ReleaseDigest(string(b)) != f.Digest {
			return nil, fmt.Errorf("fragment inventory conflict: %s / %s", from, to)
		}
		if a != nil {
			pending[f.Path] = f.Digest
		}
		moves = append(moves, move{from, to, a != nil, f.Digest})
	}

	return &Inventory{archive, moves, pending}, nil
}

type Artifact struct {
	Path string
	Data []byte
}
type Cut struct {
	Intent, Notes, Manifest, Receipt          Artifact
	IntentExists, NotesExists, ManifestExists bool
}
type Preparation struct {
	Files           ArchiveFiles
	Read            func(string) ([]byte, error)
	Begin           func()
	Step            func(string)
	Effect          func(string, string)
	Publish         func(string, string, []byte) error
	RenameNoReplace func(string, string) error
	Relocate        func(string, string) (bool, error)
	Recheck         func() error
	Gaps            func() []string
}

// Commit consumes a freshly inspected inventory. After an interruption inspect
// again from disk. The receipt is published only after checking the snapshot.
func (plan *Inventory) Commit(cut Cut, io Preparation) error {
	if !cut.IntentExists {
		io.Begin()
		if err := io.Publish("intent", cut.Intent.Path, cut.Intent.Data); err != nil {
			return err
		}
	}
	if err := io.Files.MkdirAll(plan.archive, 0755); err != nil {
		return err
	}
	for _, mv := range plan.moves {
		if mv.pending {
			io.Step("archive")
			data, err := io.Read(mv.from)
			if err != nil || ReleaseDigest(string(data)) != mv.digest {
				return fmt.Errorf("source changed %s: %v", mv.from, err)
			}
			if err := io.RenameNoReplace(mv.from, mv.to); err != nil {
				return fmt.Errorf("preserved inventory %s / %s: %w", mv.from, mv.to, err)
			}
			delete(plan.Pending, filepath.Base(mv.from))
			io.Effect("archived", mv.to)
		}
		data, err := io.Read(mv.to)
		if err != nil || ReleaseDigest(string(data)) != mv.digest {
			return fmt.Errorf("archive changed %s: %v", mv.to, err)
		}
		if io.Relocate != nil {
			io.Step("relocation")
			added, err := io.Relocate(mv.from, mv.to)
			if err != nil {
				return err
			}
			if added {
				io.Effect("recorded", mv.to)
			}
		}
	}
	if err := io.Recheck(); err != nil {
		return err
	}
	if !cut.NotesExists {
		if err := io.Publish("notes", cut.Notes.Path, cut.Notes.Data); err != nil {
			return err
		}
	}
	if !cut.ManifestExists {
		if err := io.Publish("manifest", cut.Manifest.Path, cut.Manifest.Data); err != nil {
			return err
		}
	}
	io.Step("snapshot")
	actual, err := io.Read(cut.Manifest.Path)
	if err != nil || !bytes.Equal(actual, cut.Manifest.Data) {
		return errors.New("immutable manifest changed")
	}
	if gaps := io.Gaps(); len(gaps) > 0 {
		return fmt.Errorf("incomplete snapshot: %v", gaps)
	}
	if err := io.Publish("receipt", cut.Receipt.Path, cut.Receipt.Data); err != nil {
		return err
	}
	return nil
}
