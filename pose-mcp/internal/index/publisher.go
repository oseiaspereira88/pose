package index

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

type Publisher struct {
	Reader
	Storage interface {
		Remove(string) error
		RemoveAll(string) error
		ReadDir(string) ([]os.DirEntry, error)
		Now() time.Time
	}
	Keep        int
	Grace       time.Duration
	Fault       func(string) error
	EnsureOwned func() error
	Reusable    func(string, IndexGenerationFile) bool
	Write       func(path string, data []byte, exclusive bool) error
	Commit      func(path string, data, previous []byte, exists bool) error
	Unsynced    error
	Conflict    func(path, want, found string) error
}

// PublishLocked publishes under the generation lock. basedOn, when set,
// is the exact descriptor the outputs were built from (a replacement): the
// publication is refused before anything is written, and the commit is a
// compare-and-swap over those bytes, if the descriptor is anything else now.
func (s Publisher) PublishLocked(desc IndexGenerationDescriptor, outputs map[string][]byte, basedOn []byte, checks ...func() error) (IndexGenerationReceipt, error) {
	verify := func() error {
		for _, fn := range checks {
			if fn != nil {
				if err := fn(); err != nil {
					return err
				}
			}
		}
		return nil
	}
	descBytes, err := desc.Bytes()
	if err != nil {
		return IndexGenerationReceipt{}, err
	}
	prev, prevRaw, prevExists, prevErr := s.Descriptor()
	receipt := IndexGenerationReceipt{GenerationID: desc.GenerationID}
	if prevExists && prevErr == nil {
		receipt.Previous = prev.GenerationID
	}
	// A descriptor that cannot be read is replaced like any other record the
	// engine owns, over the bytes that were found.

	if basedOn != nil {
		if !prevExists || !bytes.Equal(prevRaw, basedOn) {
			return receipt, s.Conflict(filepath.ToSlash(filepath.Join(core.InstanceDirectory, "indexes", DescriptorName)), core.DigestHex(basedOn), core.DigestHex(prevRaw))
		}
		prevRaw = basedOn
	}

	if prevExists && prevErr == nil && prev.GenerationID == desc.GenerationID {
		// Judged on one view of the descriptor this call read, under the lock.
		if view := s.ReadIndexGeneration(); view.Status == IndexGenerationCurrent && view.Descriptor.GenerationID == desc.GenerationID && len(view.Diverged) == 0 {
			if err := verify(); err != nil {
				return receipt, err
			}
			receipt.Unchanged = true
			receipt.CleanupError = s.Prune(desc.GenerationID)
			return receipt, nil
		}
	}

	if err := s.Fault("before-generation"); err != nil {
		return receipt, err
	}
	if !prevExists {
		if err := s.Write(filepath.Join(s.Dir, PendingName), []byte(desc.GenerationID+"\n"), false); err != nil {
			return receipt, fmt.Errorf("pose: marking the first index generation as pending: %w", err)
		}
	}
	dir := filepath.Join(s.Dir, GenerationsDir, desc.GenerationID)
	if err := s.EnsureOwned(); err != nil {
		return receipt, err
	}
	for _, f := range desc.Files {
		if err := s.Write(filepath.Join(dir, f.Name), outputs[f.Name], true); err != nil {
			return receipt, fmt.Errorf("pose: publishing %s of generation %s: %w", f.Name, desc.GenerationID, err)
		}
		if err := s.Fault("after-generation-file:" + f.Name); err != nil {
			return receipt, err
		}
	}
	for _, f := range desc.Files {
		back, err := s.Files.ReadFile(filepath.Join(dir, f.Name))
		if err != nil || digest(back) != f.SHA256 {
			return receipt, fmt.Errorf("pose: %s of generation %s does not read back as published", f.Name, desc.GenerationID)
		}
	}
	if err := s.Fault("before-legacy"); err != nil {
		return receipt, err
	}
	// Only reuse tracked projections that belong to both descriptors. A
	// divergent, missing or untrusted projection is published as before.
	var reused []IndexGenerationFile
	for _, f := range desc.Files {
		path := filepath.Join(s.Dir, f.Name)
		old, ok := prev.File(f.Name)
		if prevExists && prevErr == nil && ok && old == f && s.Reusable(path, f) {
			reused = append(reused, f)
		} else if err := s.Write(path, outputs[f.Name], false); err != nil {
			return receipt, fmt.Errorf("pose: publishing %s: %w", f.Name, err)
		}
		if err := s.Fault("after-legacy-file:" + f.Name); err != nil {
			return receipt, err
		}
	}
	if err := s.Fault("before-commit"); err != nil {
		return receipt, err
	}
	// A writer outside the lock may have changed a skipped file. Refuse
	// the commit so a retry can repair it under the previous descriptor.
	for _, f := range reused {
		if !s.Reusable(filepath.Join(s.Dir, f.Name), f) {
			return receipt, s.Conflict(f.Name, f.SHA256, "projection changed or unavailable")
		}
	}
	if err := verify(); err != nil {
		return receipt, err
	}
	commitErr := s.Commit(filepath.Join(s.Dir, DescriptorName), descBytes, prevRaw, prevExists)
	if commitErr != nil {
		if errors.Is(commitErr, s.Unsynced) {
			// The descriptor was renamed into place: the generation is committed,
			// only its durability is unconfirmed. Say so; retention does not run.
			receipt.Committed = true
		}
		return receipt, fmt.Errorf("pose: committing generation %s: %w", desc.GenerationID, commitErr)
	}
	receipt.Committed = true
	_ = s.Storage.Remove(filepath.Join(s.Dir, PendingName))
	receipt.CleanupError = s.Prune(desc.GenerationID)
	return receipt, nil
}

// Prune removes generations beyond the retention window. It
// touches only directories of the form gen-<16 hex> directly under the
// generations directory, never follows a link, never removes the current
// generation, and leaves anything younger than the grace period.
func (s Publisher) Prune(current string) error {
	if err := s.EnsureOwned(); err != nil {
		return err
	}
	base := filepath.Join(s.Dir, GenerationsDir)
	entries, err := s.Storage.ReadDir(base)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	// The generation the descriptor names now is live whatever this call was
	// told: another publisher may have committed since.
	live := map[string]bool{current: true}
	if desc, _, exists, readErr := s.Descriptor(); readErr == nil && exists {
		live[desc.GenerationID] = true
	}
	type generation struct {
		name string
		mod  time.Time
	}
	others := []generation{}
	for _, e := range entries {
		if !indexGenerationIDRE.MatchString(e.Name()) || live[e.Name()] {
			continue
		}
		info, err := s.Files.Lstat(filepath.Join(base, e.Name()))
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		others = append(others, generation{e.Name(), info.ModTime()})
	}
	sort.Slice(others, func(i, j int) bool { return others[i].mod.After(others[j].mod) })
	var firstErr error
	for i, g := range others {
		if i < s.Keep-1 || s.Storage.Now().Sub(g.mod) < s.Grace {
			continue
		}
		if err := s.Storage.RemoveAll(filepath.Join(base, g.name)); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
