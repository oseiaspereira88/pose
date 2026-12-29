package index

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const PendingName = ".generation-pending"

type Reader struct {
	Files interface {
		ReadFile(string) ([]byte, error)
		Lstat(string) (os.FileInfo, error)
	}
	Dir             string
	AfterDescriptor func()
}

func (s Reader) Descriptor() (desc IndexGenerationDescriptor, raw []byte, exists bool, err error) {
	raw, readErr := s.Files.ReadFile(filepath.Join(s.Dir, DescriptorName))
	if errors.Is(readErr, os.ErrNotExist) {
		return IndexGenerationDescriptor{}, nil, false, nil
	}
	if readErr != nil {
		return IndexGenerationDescriptor{}, nil, true, fmt.Errorf("the generation descriptor cannot be read: %w", readErr)
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&desc); err != nil {
		return IndexGenerationDescriptor{}, raw, true, fmt.Errorf("the generation descriptor is not valid JSON of the expected shape: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return IndexGenerationDescriptor{}, raw, true, errors.New("the generation descriptor has data after its value")
	}
	if err := desc.Validate(); err != nil {
		return IndexGenerationDescriptor{}, raw, true, fmt.Errorf("the generation descriptor is invalid: %w", err)
	}
	return desc, raw, true, nil
}

// readGenerationFile returns the bytes of one file of the generation that match
// its digest: the immutable copy when it exists and matches, the legacy name
// when that matches. When neither matches it returns the bytes it found, so the
// caller can say what differed, and ok false.
func (s Reader) readGenerationFile(id, name, want string) (data []byte, ok bool, err error) {
	var lastErr error
	for _, path := range []string{filepath.Join(filepath.Join(s.Dir, GenerationsDir, id), name), filepath.Join(s.Dir, name)} {
		raw, readErr := s.Files.ReadFile(path)
		if readErr != nil {
			if lastErr == nil || !errors.Is(readErr, os.ErrNotExist) {
				lastErr = readErr
			}
			continue
		}
		if digest(raw) == want {
			return raw, true, nil
		}
		data, lastErr = raw, nil
	}
	return data, false, lastErr
}

// Published returns one file of the published generation, as
// its descriptor records it, whether or not the generation's inputs are still
// current: a reader that reuses what the last generation computed (the index
// keeping its patch digests) needs the published bytes, never an edited alias
// (spec pose-index-streamed-budget-follows-history, batch review F1). A
// missing descriptor or a file that differs from it is an error.
func (s Reader) Published(name string) ([]byte, error) {

	desc, _, exists, err := s.Descriptor()
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrIndexGenerationUnavailable
	}
	entry, ok := desc.File(name)
	if !ok {
		return nil, fmt.Errorf("pose: the generation does not publish %s", name)
	}
	raw, ok, err := s.readGenerationFile(desc.GenerationID, name, entry.SHA256)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("pose: %s differs from its published generation", name)
	}
	return raw, nil
}

// ReadIndexGeneration fixes the generation named by the descriptor and returns
// every file of it, each checked against the descriptor. It starts again if the
// descriptor is replaced while it reads, a bounded number of times.
func (s Reader) ReadIndexGeneration() IndexGenerationView {
	for attempt := 0; attempt < indexReadAttempts; attempt++ {
		desc, raw, exists, err := s.Descriptor()
		if err != nil {
			return IndexGenerationView{Status: IndexGenerationUnavailable, Reason: err.Error()}
		}
		if !exists {
			if s.Pending() {
				return IndexGenerationView{Status: IndexGenerationUnavailable, Reason: "a first index generation was being published and did not commit: the index files may mix two runs; run `pose index`"}
			}
			return IndexGenerationView{Status: IndexGenerationLegacy, Reason: "no generation descriptor: the indexes were not published as a set"}
		}
		if s.AfterDescriptor != nil {
			s.AfterDescriptor()
		}
		files := map[string][]byte{}
		diverged := []string{}
		var problem string
		for _, f := range desc.Files {
			data, matched, readErr := s.readGenerationFile(desc.GenerationID, f.Name, f.SHA256)
			if readErr != nil {
				problem = fmt.Sprintf("%s of generation %s cannot be read: %v", f.Name, desc.GenerationID, readErr)
				break
			}
			if !matched {
				problem = fmt.Sprintf("%s does not match generation %s (descriptor %s, file %s)", f.Name, desc.GenerationID, f.SHA256, digest(data))
				break
			}
			files[f.Name] = data
			if legacy, legacyErr := s.Files.ReadFile(filepath.Join(s.Dir, f.Name)); legacyErr != nil || digest(legacy) != f.SHA256 {
				diverged = append(diverged, f.Name)
			}
		}
		again, againRaw, _, againErr := s.Descriptor()
		if againErr == nil && again.GenerationID == desc.GenerationID && string(againRaw) == string(raw) {
			if problem != "" {
				return IndexGenerationView{Status: IndexGenerationUnavailable, Reason: problem, Descriptor: desc}
			}
			return IndexGenerationView{Status: IndexGenerationCurrent, Descriptor: desc, Files: files, Diverged: diverged, DescriptorBytes: raw}
		}
	}
	return IndexGenerationView{Status: IndexGenerationUnavailable, Reason: "the generation descriptor kept changing while it was read"}
}

// ReadIndex returns the bytes of one index and what may be concluded from them.
// For a published set the file is checked against the descriptor, so a file that
// belongs to another generation is an error that wraps ErrIndexGenerationUnavailable.
// For a repository that never published a set the file is returned as before,
// with status IndexGenerationLegacy and no claim of coherence. A missing file is
// os.ErrNotExist in both cases.
func (s Reader) ReadIndex(name string, pinned *IndexGenerationView, consumed func(IndexGenerationStatus, error, *IndexGenerationView)) ([]byte, IndexGenerationStatus, error) {
	known := false
	for _, n := range IndexGenerationFiles {
		known = known || n == name
	}
	if !known {
		return nil, "", fmt.Errorf("pose: %s is not an index of a generation", name)
	}
	if pin := pinned; pin != nil {
		switch pin.Status {
		case IndexGenerationCurrent:
			raw := pin.Files[name]
			consumed(IndexGenerationCurrent, nil, pin)
			return raw, IndexGenerationCurrent, nil
		case IndexGenerationUnavailable:
			return nil, IndexGenerationUnavailable, fmt.Errorf("pose: %w: %s", ErrIndexGenerationUnavailable, pin.Reason)
		}
		// A pin taken while the repository had no descriptor does not keep the
		// bytes: if a first publication has started since, the files may mix two
		// runs, and the operation is told so instead of reading them.
		if s.Pending() || s.descriptorExists() {
			return nil, IndexGenerationUnavailable, fmt.Errorf("pose: %w: the indexes were published as a set while this operation was reading them; run it again", ErrIndexGenerationUnavailable)
		}
		raw, readErr := s.Files.ReadFile(filepath.Join(s.Dir, name))
		if s.Pending() || s.descriptorExists() {
			return nil, IndexGenerationUnavailable, fmt.Errorf("pose: %w: the indexes were published as a set while %s was read; run the operation again", ErrIndexGenerationUnavailable, name)
		}
		consumed(IndexGenerationLegacy, readErr, pin)
		return raw, IndexGenerationLegacy, readErr
	}
	for attempt := 0; attempt < indexReadAttempts; attempt++ {
		desc, descRaw, exists, err := s.Descriptor()
		if err != nil {
			return nil, IndexGenerationUnavailable, fmt.Errorf("pose: %w: %s", ErrIndexGenerationUnavailable, err)
		}
		if !exists {
			if s.Pending() {
				return nil, IndexGenerationUnavailable, fmt.Errorf("pose: %w: a first index generation was being published and did not commit; run `pose index`", ErrIndexGenerationUnavailable)
			}
			raw, readErr := s.Files.ReadFile(filepath.Join(s.Dir, name))
			// The repository may have moved to a first publication (pending marker or
			// descriptor) while the file was read: the bytes then may belong to a run
			// that is not the one before it, so start again and judge the new state.
			if s.Pending() || s.descriptorExists() {
				continue
			}
			consumed(IndexGenerationLegacy, readErr, nil)
			return raw, IndexGenerationLegacy, readErr
		}
		f, _ := desc.File(name)
		if s.AfterDescriptor != nil {
			s.AfterDescriptor()
		}
		data, matched, readErr := s.readGenerationFile(desc.GenerationID, name, f.SHA256)
		again, againRaw, _, againErr := s.Descriptor()
		if againErr != nil || again.GenerationID != desc.GenerationID || string(againRaw) != string(descRaw) {
			continue
		}
		if readErr != nil {
			if errors.Is(readErr, os.ErrNotExist) {
				return nil, IndexGenerationUnavailable, fmt.Errorf("pose: %w: %s of generation %s is missing (%w)", ErrIndexGenerationUnavailable, name, desc.GenerationID, readErr)
			}
			return nil, IndexGenerationUnavailable, fmt.Errorf("pose: %w: %s: %v", ErrIndexGenerationUnavailable, name, readErr)
		}
		if !matched {
			return nil, IndexGenerationUnavailable, fmt.Errorf("pose: %w: %s does not match generation %s; run `pose index`", ErrIndexGenerationUnavailable, name, desc.GenerationID)
		}
		current := IndexGenerationView{Status: IndexGenerationCurrent, Descriptor: desc}
		consumed(IndexGenerationCurrent, nil, &current)
		return data, IndexGenerationCurrent, nil
	}
	return nil, IndexGenerationUnavailable, fmt.Errorf("pose: %w: the generation descriptor kept changing while %s was read", ErrIndexGenerationUnavailable, name)
}

func (s Reader) descriptorExists() bool {
	_, err := s.Files.Lstat(filepath.Join(s.Dir, DescriptorName))
	return err == nil
}

func (s Reader) Pending() bool {
	_, err := s.Files.Lstat(filepath.Join(s.Dir, PendingName))
	return err == nil
}
