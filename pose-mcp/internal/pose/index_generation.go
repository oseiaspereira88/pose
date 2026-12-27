package pose

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// An index set is published and read as one generation (spec
// pose-index-generation-integrity, ADR 2026-10-17 "Index sets are published as
// verified generations").
//
// `pose index` writes seven derived files. Each file is published whole by
// PublishFile, but the seven are separate names, so a failure or a crash
// between two of them used to leave a mixture that every reader accepted: the
// repository map of one run next to the delivery graph of another.
//
// A generation is the seven files plus a descriptor, .pose/indexes/generation.json,
// that names each file by SHA-256 and binds the inputs it was computed from.
// The descriptor is published last, over the one the writer read, so the
// generation is committed exactly when it is complete; a reader that finds
// the descriptor reads each file, checks it against the descriptor and either
// has a whole, identified set or says why it has none.
//
// The bytes of a generation also live under .pose/indexes/generations/<id>/,
// immutable once written. A reader prefers that copy to the legacy name, so a
// publication in progress, which rewrites the legacy names before it commits,
// never changes what a reader that already fixed the generation sees. The
// legacy names stay current for tools that read them directly; they are what
// a clone without the (git-ignored) generations directory verifies against
// the descriptor.
const IndexGenerationSchemaVersion = 1

const (
	indexDescriptorName   = "generation.json"
	indexGenerationsDir   = "generations"
	indexGenerationPrefix = "gen-"
	// A reader that finds the descriptor replaced while it reads starts again,
	// this many times at most, then reports the set as changing.
	indexReadAttempts = 3
)

// Retention: the current generation and the newest others up to this many stay,
// and nothing younger than the grace period is removed, so a reader that is still
// copying a generation it fixed finds its files. Variables so tests can set them.
var (
	indexGenerationKeep  = 3
	indexGenerationGrace = 10 * time.Minute
)

// IndexGenerationFiles are the files of a generation, in the order `pose index`
// has always listed them.
var IndexGenerationFiles = []string{
	"repo-map.json", "services.json", "packages.json", "spec-graph.json",
	"roadmaps.json", "delivery-integrity.json", "releases.json",
}

// IndexGenerationStatus says what a reader may conclude from the indexes.
type IndexGenerationStatus string

const (
	// IndexGenerationCurrent: the descriptor is valid and every file read
	// matches it. The set is whole and identified.
	IndexGenerationCurrent IndexGenerationStatus = "current"
	// IndexGenerationLegacy: no descriptor exists. The files are whatever
	// they are; nothing here claims they belong together.
	IndexGenerationLegacy IndexGenerationStatus = "legacy-unversioned"
	// IndexGenerationUnavailable: a descriptor exists and the files do not
	// match it, or it cannot be read. Reasons are in IndexGenerationView.Reason.
	IndexGenerationUnavailable IndexGenerationStatus = "unavailable"
)

// ErrIndexGenerationUnavailable is wrapped by every error a reader returns for
// an unavailable set, so a caller can tell it from a missing file.
var ErrIndexGenerationUnavailable = errors.New("index-generation-unavailable")

// ErrIndexGenerationBusy is wrapped by the error of a publication refused because
// another one holds the generation lock.
var ErrIndexGenerationBusy = errors.New("index-generation-busy")

// IndexGenerationBusyError says who holds the lock and what is known of them.
type IndexGenerationBusyError struct {
	Path   string
	State  string
	Reason string
	Owner  *StartLockOwner
	Cause  error
}

func (e *IndexGenerationBusyError) Error() string {
	return fmt.Sprintf("pose: %s: another index publication holds %s (%s: %s)", ErrIndexGenerationBusy, e.Path, e.State, e.Reason)
}
func (e *IndexGenerationBusyError) Unwrap() []error {
	if e.Cause != nil {
		return []error{ErrIndexGenerationBusy, e.Cause}
	}
	return []error{ErrIndexGenerationBusy}
}

func indexGenerationGuardError(root string, err error) error {
	if !errors.Is(err, ErrGovernanceWriteGuardBusy) {
		return err
	}
	return &IndexGenerationBusyError{
		Path:  filepath.ToSlash(InstancePath(root, "transfers/.authority-transfer.lock")),
		State: "in-progress", Reason: "another governance writer holds the project root lease", Cause: err,
	}
}

// ErrIndexGenerationLegacy is returned by ReplaceIndex when there is no
// generation to replace a file in; the caller may keep writing the legacy file.
var ErrIndexGenerationLegacy = errors.New("index-generation-legacy")

// IndexGenerationFile names one file of a generation.
type IndexGenerationFile struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}

// IndexGenerationDescriptor is the commit record of a generation.
type IndexGenerationDescriptor struct {
	SchemaVersion int                   `json:"schema_version"`
	GenerationID  string                `json:"generation_id"`
	Files         []IndexGenerationFile `json:"files"`
	// Inputs binds the generation to what it was computed from: name to
	// "sha256:<hex>". Bindings are compared by IndexGenerationView.StaleInputs;
	// a different input does not make the set unavailable, it makes it stale.
	Inputs map[string]string `json:"inputs"`
}

// IndexGenerationView is what a reader got: the status, the descriptor it
// fixed and, for a current set, the bytes it read.
type IndexGenerationView struct {
	Status     IndexGenerationStatus
	Reason     string
	Descriptor IndexGenerationDescriptor
	Files      map[string][]byte
	// DescriptorBytes are the exact bytes of the descriptor this view was built
	// from; a replacement commits over them, not over whatever it reads later.
	DescriptorBytes []byte
	// Diverged lists the legacy names (.pose/indexes/<file>) whose bytes are not
	// those of the generation although the generation is whole: the file was
	// edited by hand, or a publication is running and has not committed yet.
	// Engine readers read the generation, so they do not see the difference;
	// `pose index --verify` does, and fails on it.
	Diverged []string
}

// IndexGenerationReceipt is the outcome of one publication.
type IndexGenerationReceipt struct {
	GenerationID string
	Previous     string
	// Committed: the descriptor now names GenerationID, even when the call
	// returned an error (a commit whose durability could not be confirmed).
	Committed bool
	// Unchanged: the descriptor already named this generation and every file,
	// under its legacy name too, matched it, so nothing was written. A legacy
	// name that diverged (edited by hand, a publication that stopped before the
	// commit) is written again.
	Unchanged bool
	// CleanupError is the retention step failing after the generation was
	// committed; it never makes the publication a failure.
	CleanupError error
}

// IndexPublishFault and IndexPublishPhase let tests stop a publication between
// phases. They are unset in production.
var IndexPublishFault func(phase string) error

// IndexReadFault lets tests run something between a reader's read of the
// descriptor and its read of the files. It is unset in production.
var IndexReadFault func(phase string)

func indexFault(phase string) error {
	if IndexPublishFault != nil {
		return IndexPublishFault(phase)
	}
	return nil
}

func indexDir(root string) string { return InstancePath(root, "indexes") }

// indexPendingName marks a first publication in progress: written before the
// legacy names change in a repository that has no descriptor yet, removed once
// the descriptor is committed. While it exists without a descriptor the legacy
// files may be a mixture of two runs, and readers say so.
const indexPendingName = ".generation-pending"

func indexLockPath(root string) string { return filepath.Join(indexDir(root), ".generation.lock") }

func indexGenerationDir(root, id string) string {
	return filepath.Join(indexDir(root), indexGenerationsDir, id)
}

var indexGenerationIDRE = regexp.MustCompile(`^gen-[0-9a-f]{16}$`)

func sha256Prefixed(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// NewIndexGenerationDescriptor builds the descriptor for these outputs. The
// identity is a digest of the file digests and the bindings, so two runs over
// the same inputs name the same generation and a retry converges on it.
func NewIndexGenerationDescriptor(outputs map[string][]byte, inputs map[string]string) (IndexGenerationDescriptor, error) {
	if len(outputs) != len(IndexGenerationFiles) {
		return IndexGenerationDescriptor{}, fmt.Errorf("pose: an index generation has exactly %d files, got %d", len(IndexGenerationFiles), len(outputs))
	}
	files := make([]IndexGenerationFile, 0, len(IndexGenerationFiles))
	for _, name := range IndexGenerationFiles {
		raw, ok := outputs[name]
		if !ok {
			return IndexGenerationDescriptor{}, fmt.Errorf("pose: index generation is missing %s", name)
		}
		files = append(files, IndexGenerationFile{Name: name, SHA256: sha256Prefixed(raw), Bytes: len(raw)})
	}
	bound := map[string]string{}
	for key, value := range inputs {
		bound[key] = value
	}
	identity, err := json.Marshal(struct {
		Files  []IndexGenerationFile `json:"files"`
		Inputs map[string]string     `json:"inputs"`
	}{files, bound})
	if err != nil {
		return IndexGenerationDescriptor{}, err
	}
	sum := sha256.Sum256(identity)
	return IndexGenerationDescriptor{
		SchemaVersion: IndexGenerationSchemaVersion,
		GenerationID:  indexGenerationPrefix + hex.EncodeToString(sum[:8]),
		Files:         files,
		Inputs:        bound,
	}, nil
}

func (d IndexGenerationDescriptor) bytes() ([]byte, error) {
	raw, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func (d IndexGenerationDescriptor) file(name string) (IndexGenerationFile, bool) {
	for _, f := range d.Files {
		if f.Name == name {
			return f, true
		}
	}
	return IndexGenerationFile{}, false
}

// validate refuses a descriptor that is not the one this engine writes: another
// schema, another file set, a digest that is not a SHA-256, an id that is not
// the digest of the content.
func (d IndexGenerationDescriptor) validate() error {
	if d.SchemaVersion != IndexGenerationSchemaVersion {
		return fmt.Errorf("schema_version %d is not supported (this engine reads %d)", d.SchemaVersion, IndexGenerationSchemaVersion)
	}
	if len(d.Files) != len(IndexGenerationFiles) {
		return fmt.Errorf("the descriptor lists %d files, a generation has %d", len(d.Files), len(IndexGenerationFiles))
	}
	for i, name := range IndexGenerationFiles {
		f := d.Files[i]
		if f.Name != name {
			return fmt.Errorf("file %d is %q, expected %q", i, f.Name, name)
		}
		if !strings.HasPrefix(f.SHA256, "sha256:") || len(f.SHA256) != len("sha256:")+64 {
			return fmt.Errorf("%s has no SHA-256 digest", name)
		}
	}
	if !indexGenerationIDRE.MatchString(d.GenerationID) {
		return fmt.Errorf("generation_id %q is malformed", d.GenerationID)
	}
	identity, err := json.Marshal(struct {
		Files  []IndexGenerationFile `json:"files"`
		Inputs map[string]string     `json:"inputs"`
	}{d.Files, nilToEmpty(d.Inputs)})
	if err != nil {
		return err
	}
	sum := sha256.Sum256(identity)
	if want := indexGenerationPrefix + hex.EncodeToString(sum[:8]); want != d.GenerationID {
		return fmt.Errorf("generation_id %s does not match the descriptor content (%s)", d.GenerationID, want)
	}
	return nil
}

func nilToEmpty(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

// readDescriptor reads the commit record. exists is false when there is none.
func readIndexDescriptor(files Files, root string) (desc IndexGenerationDescriptor, raw []byte, exists bool, err error) {
	raw, readErr := files.ReadFile(filepath.Join(indexDir(root), indexDescriptorName))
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
	if err := desc.validate(); err != nil {
		return IndexGenerationDescriptor{}, raw, true, fmt.Errorf("the generation descriptor is invalid: %w", err)
	}
	return desc, raw, true, nil
}

// readGenerationFile returns the bytes of one file of the generation that match
// its digest: the immutable copy when it exists and matches, the legacy name
// when that matches. When neither matches it returns the bytes it found, so the
// caller can say what differed, and ok false.
func readGenerationFile(files Files, root, id, name, want string) (data []byte, ok bool, err error) {
	var lastErr error
	for _, path := range []string{filepath.Join(indexGenerationDir(root, id), name), filepath.Join(indexDir(root), name)} {
		raw, readErr := files.ReadFile(path)
		if readErr != nil {
			if lastErr == nil || !errors.Is(readErr, os.ErrNotExist) {
				lastErr = readErr
			}
			continue
		}
		if sha256Prefixed(raw) == want {
			return raw, true, nil
		}
		data, lastErr = raw, nil
	}
	return data, false, lastErr
}

// ReadPublishedIndexFileIn returns one file of the published generation, as
// its descriptor records it, whether or not the generation's inputs are still
// current: a reader that reuses what the last generation computed (the index
// keeping its patch digests) needs the published bytes, never an edited alias
// (spec pose-index-streamed-budget-follows-history, batch review F1). A
// missing descriptor or a file that differs from it is an error.
func ReadPublishedIndexFileIn(files Files, root, name string) ([]byte, error) {
	files = FilesOrNative(files)
	desc, _, exists, err := readIndexDescriptor(files, root)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrIndexGenerationUnavailable
	}
	entry, ok := desc.file(name)
	if !ok {
		return nil, fmt.Errorf("pose: the generation does not publish %s", name)
	}
	raw, ok, err := readGenerationFile(files, root, desc.GenerationID, name, entry.SHA256)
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
func (s Store) ReadIndexGeneration() IndexGenerationView {
	for attempt := 0; attempt < indexReadAttempts; attempt++ {
		desc, raw, exists, err := readIndexDescriptor(s.fsys(), s.Root)
		if err != nil {
			return IndexGenerationView{Status: IndexGenerationUnavailable, Reason: err.Error()}
		}
		if !exists {
			if indexPendingIn(s.fsys(), s.Root) {
				return IndexGenerationView{Status: IndexGenerationUnavailable, Reason: "a first index generation was being published and did not commit: the index files may mix two runs; run `pose index`"}
			}
			return IndexGenerationView{Status: IndexGenerationLegacy, Reason: "no generation descriptor: the indexes were not published as a set"}
		}
		if IndexReadFault != nil {
			IndexReadFault("after-descriptor")
		}
		files := map[string][]byte{}
		diverged := []string{}
		var problem string
		for _, f := range desc.Files {
			data, matched, readErr := readGenerationFile(s.fsys(), s.Root, desc.GenerationID, f.Name, f.SHA256)
			if readErr != nil {
				problem = fmt.Sprintf("%s of generation %s cannot be read: %v", f.Name, desc.GenerationID, readErr)
				break
			}
			if !matched {
				problem = fmt.Sprintf("%s does not match generation %s (descriptor %s, file %s)", f.Name, desc.GenerationID, f.SHA256, sha256Prefixed(data))
				break
			}
			files[f.Name] = data
			if legacy, legacyErr := s.fsys().ReadFile(filepath.Join(indexDir(s.Root), f.Name)); legacyErr != nil || sha256Prefixed(legacy) != f.SHA256 {
				diverged = append(diverged, f.Name)
			}
		}
		again, againRaw, _, againErr := readIndexDescriptor(s.fsys(), s.Root)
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
func (s Store) ReadIndex(name string) ([]byte, IndexGenerationStatus, error) {
	known := false
	for _, n := range IndexGenerationFiles {
		known = known || n == name
	}
	if !known {
		return nil, "", fmt.Errorf("pose: %s is not an index of a generation", name)
	}
	if pin := s.indexPin; pin != nil {
		switch pin.Status {
		case IndexGenerationCurrent:
			raw := pin.Files[name]
			s.governanceIndexConsumed(IndexGenerationCurrent, nil, pin)
			return raw, IndexGenerationCurrent, nil
		case IndexGenerationUnavailable:
			return nil, IndexGenerationUnavailable, fmt.Errorf("pose: %w: %s", ErrIndexGenerationUnavailable, pin.Reason)
		}
		// A pin taken while the repository had no descriptor does not keep the
		// bytes: if a first publication has started since, the files may mix two
		// runs, and the operation is told so instead of reading them.
		if indexPendingIn(s.fsys(), s.Root) || indexDescriptorExists(s.fsys(), s.Root) {
			return nil, IndexGenerationUnavailable, fmt.Errorf("pose: %w: the indexes were published as a set while this operation was reading them; run it again", ErrIndexGenerationUnavailable)
		}
		raw, readErr := s.fsys().ReadFile(filepath.Join(indexDir(s.Root), name))
		if indexPendingIn(s.fsys(), s.Root) || indexDescriptorExists(s.fsys(), s.Root) {
			return nil, IndexGenerationUnavailable, fmt.Errorf("pose: %w: the indexes were published as a set while %s was read; run the operation again", ErrIndexGenerationUnavailable, name)
		}
		s.governanceIndexConsumed(IndexGenerationLegacy, readErr, pin)
		return raw, IndexGenerationLegacy, readErr
	}
	for attempt := 0; attempt < indexReadAttempts; attempt++ {
		desc, descRaw, exists, err := readIndexDescriptor(s.fsys(), s.Root)
		if err != nil {
			return nil, IndexGenerationUnavailable, fmt.Errorf("pose: %w: %s", ErrIndexGenerationUnavailable, err)
		}
		if !exists {
			if indexPendingIn(s.fsys(), s.Root) {
				return nil, IndexGenerationUnavailable, fmt.Errorf("pose: %w: a first index generation was being published and did not commit; run `pose index`", ErrIndexGenerationUnavailable)
			}
			raw, readErr := s.fsys().ReadFile(filepath.Join(indexDir(s.Root), name))
			// The repository may have moved to a first publication (pending marker or
			// descriptor) while the file was read: the bytes then may belong to a run
			// that is not the one before it, so start again and judge the new state.
			if indexPendingIn(s.fsys(), s.Root) || indexDescriptorExists(s.fsys(), s.Root) {
				continue
			}
			s.governanceIndexConsumed(IndexGenerationLegacy, readErr, nil)
			return raw, IndexGenerationLegacy, readErr
		}
		f, _ := desc.file(name)
		if IndexReadFault != nil {
			IndexReadFault("after-descriptor")
		}
		data, matched, readErr := readGenerationFile(s.fsys(), s.Root, desc.GenerationID, name, f.SHA256)
		again, againRaw, _, againErr := readIndexDescriptor(s.fsys(), s.Root)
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
		s.governanceIndexConsumed(IndexGenerationCurrent, nil, &current)
		return data, IndexGenerationCurrent, nil
	}
	return nil, IndexGenerationUnavailable, fmt.Errorf("pose: %w: the generation descriptor kept changing while %s was read", ErrIndexGenerationUnavailable, name)
}

// PublishIndexGeneration publishes the seven supplied outputs and input
// bindings as one generation. It holds the
// generation lock from the read of the current descriptor to the end of retention,
// so two publishers never accept the same predecessor and retention never runs
// against a generation another publisher has since made live; a lock another call
// holds is a refusal (ErrIndexGenerationBusy), never a wait. Phases:
//
// This lower-level publisher does not certify that outputs were derived from
// inputs or that either is current. Callers must build outputs through a
// captured read view while holding the exact project-root leases for their
// material, audit that view, and pass bindings computed from that same view.
//  0. in a repository that has no descriptor yet, a pending marker is written
//     before any legacy name changes, so an interrupted first publication reads
//     as unavailable instead of as a mixture of two runs;
//  1. the files are written under generations/<id>/, each exclusively, and read
//     back against the descriptor;
//  2. the legacy names are published from the same bytes;
//  3. the descriptor is published over the one the writer read: this is the commit.
//
// A failure before step 3 leaves the previous descriptor, and so the previous
// generation, in force; the legacy names may already differ from it, which a
// reader that falls back to them reports as unavailable instead of mixing.
// Retention runs after the commit and cannot fail it.
func (s Store) PublishIndexGeneration(outputs map[string][]byte, inputs map[string]string) (IndexGenerationReceipt, error) {
	return s.PublishIndexGenerationChecked(outputs, inputs, nil)
}

// PublishIndexGenerationChecked revalidates operation-specific inputs under
// the publication lock before exposing the new descriptor.
func (s Store) PublishIndexGenerationChecked(outputs map[string][]byte, inputs map[string]string, verify func() error) (IndexGenerationReceipt, error) {
	var receipt IndexGenerationReceipt
	err := s.withGovernanceWriteGuard("index.publish", func(guarded Store) error {
		var err error
		receipt, err = guarded.publishIndexGeneration(outputs, inputs, verify)
		return err
	})
	return receipt, indexGenerationGuardError(s.Root, err)
}

func (s Store) publishIndexGeneration(outputs map[string][]byte, inputs map[string]string, verify func() error) (IndexGenerationReceipt, error) {
	desc, err := NewIndexGenerationDescriptor(outputs, inputs)
	if err != nil {
		return IndexGenerationReceipt{}, err
	}
	unlock, err := s.lockIndexes("index.publish")
	if err != nil {
		return IndexGenerationReceipt{}, err
	}
	defer unlock()
	return s.publishGenerationLocked(desc, outputs, nil, verify)
}

// publishGenerationLocked publishes under the generation lock. basedOn, when set,
// is the exact descriptor the outputs were built from (a replacement): the
// publication is refused before anything is written, and the commit is a
// compare-and-swap over those bytes, if the descriptor is anything else now.
func (s Store) publishGenerationLocked(desc IndexGenerationDescriptor, outputs map[string][]byte, basedOn []byte, checks ...func() error) (IndexGenerationReceipt, error) {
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
	descBytes, err := desc.bytes()
	if err != nil {
		return IndexGenerationReceipt{}, err
	}
	prev, prevRaw, prevExists, prevErr := readIndexDescriptor(s.fsys(), s.Root)
	receipt := IndexGenerationReceipt{GenerationID: desc.GenerationID}
	if prevExists && prevErr == nil {
		receipt.Previous = prev.GenerationID
	}
	// A descriptor that cannot be read is replaced like any other record the
	// engine owns, over the bytes that were found.
	expect := ExpectBytes(prevRaw, prevExists)
	if basedOn != nil {
		if !prevExists || !bytes.Equal(prevRaw, basedOn) {
			return receipt, &PublishConflictError{Path: filepath.ToSlash(filepath.Join(".pose", "indexes", indexDescriptorName)), Expected: digestHex(basedOn), Found: digestHex(prevRaw)}
		}
		expect = ExpectBytes(basedOn, true)
	}

	if prevExists && prevErr == nil && prev.GenerationID == desc.GenerationID {
		// Judged on one view of the descriptor this call read, under the lock.
		if view := s.ReadIndexGeneration(); view.Status == IndexGenerationCurrent && view.Descriptor.GenerationID == desc.GenerationID && len(view.Diverged) == 0 {
			if err := verify(); err != nil {
				return receipt, err
			}
			receipt.Unchanged = true
			receipt.CleanupError = s.pruneIndexGenerations(desc.GenerationID)
			return receipt, nil
		}
	}

	if err := indexFault("before-generation"); err != nil {
		return receipt, err
	}
	if !prevExists {
		if err := s.fsys().Publish(filepath.Join(indexDir(s.Root), indexPendingName), []byte(desc.GenerationID+"\n"), 0o644, PublishDerived, PublishExpectation{Mode: ExpectAny}); err != nil {
			return receipt, fmt.Errorf("pose: marking the first index generation as pending: %w", err)
		}
	}
	dir := indexGenerationDir(s.Root, desc.GenerationID)
	if err := ensureOwnedGenerationsDir(s.fsys(), s.Root); err != nil {
		return receipt, err
	}
	for _, f := range desc.Files {
		if err := s.fsys().Publish(filepath.Join(dir, f.Name), outputs[f.Name], 0o644, PublishDerived, PublishExpectation{Mode: ExpectAbsent}); err != nil {
			return receipt, fmt.Errorf("pose: publishing %s of generation %s: %w", f.Name, desc.GenerationID, err)
		}
		if err := indexFault("after-generation-file:" + f.Name); err != nil {
			return receipt, err
		}
	}
	for _, f := range desc.Files {
		back, err := s.fsys().ReadFile(filepath.Join(dir, f.Name))
		if err != nil || sha256Prefixed(back) != f.SHA256 {
			return receipt, fmt.Errorf("pose: %s of generation %s does not read back as published", f.Name, desc.GenerationID)
		}
	}
	if err := indexFault("before-legacy"); err != nil {
		return receipt, err
	}
	// Only reuse tracked projections that belong to both descriptors. A
	// divergent, missing or untrusted projection is published as before.
	var reused []IndexGenerationFile
	for _, f := range desc.Files {
		path := filepath.Join(indexDir(s.Root), f.Name)
		old, ok := prev.file(f.Name)
		if prevExists && prevErr == nil && ok && old == f && reusableIndexProjection(s.fsys(), path, f) {
			reused = append(reused, f)
		} else if err := s.fsys().Publish(path, outputs[f.Name], 0o644, PublishDerived, PublishExpectation{Mode: ExpectAny}); err != nil {
			return receipt, fmt.Errorf("pose: publishing %s: %w", f.Name, err)
		}
		if err := indexFault("after-legacy-file:" + f.Name); err != nil {
			return receipt, err
		}
	}
	if err := indexFault("before-commit"); err != nil {
		return receipt, err
	}
	// A writer outside the lock may have changed a skipped file. Refuse
	// the commit so a retry can repair it under the previous descriptor.
	for _, f := range reused {
		if !reusableIndexProjection(s.fsys(), filepath.Join(indexDir(s.Root), f.Name), f) {
			return receipt, &PublishConflictError{Path: f.Name, Expected: f.SHA256, Found: "projection changed or unavailable"}
		}
	}
	if err := verify(); err != nil {
		return receipt, err
	}
	commitErr := s.fsys().Publish(filepath.Join(indexDir(s.Root), indexDescriptorName), descBytes, 0o644, PublishAuthoritative, expect)
	if commitErr != nil {
		if errors.Is(commitErr, ErrPublishUnsynced) {
			// The descriptor was renamed into place: the generation is committed,
			// only its durability is unconfirmed. Say so; retention does not run.
			receipt.Committed = true
		}
		return receipt, fmt.Errorf("pose: committing generation %s: %w", desc.GenerationID, commitErr)
	}
	receipt.Committed = true
	_ = s.fsys().Remove(filepath.Join(indexDir(s.Root), indexPendingName))
	receipt.CleanupError = s.pruneIndexGenerations(desc.GenerationID)
	return receipt, nil
}

// ReplaceIndex publishes a new generation in which one file is replaced and the
// others are those of the current generation, all verified. The current
// generation is read under the generation lock and the new one is committed over
// that same descriptor, so a generation another call published in between is
// never silently reverted. It refuses to build on a set that is not current.
// When there is no generation yet it returns ErrIndexGenerationLegacy and writes
// nothing, so the caller may keep writing the file as it did before sets existed.
func (s Store) ReplaceIndex(name string, data []byte) (IndexGenerationReceipt, error) {
	var receipt IndexGenerationReceipt
	err := s.withGovernanceWriteGuard("index.replace", func(guarded Store) error {
		var err error
		receipt, err = guarded.replaceIndex(name, data)
		return err
	})
	return receipt, indexGenerationGuardError(s.Root, err)
}

func (s Store) replaceIndex(name string, data []byte) (IndexGenerationReceipt, error) {
	unlock, err := s.lockIndexes("index.replace")
	if err != nil {
		return IndexGenerationReceipt{}, err
	}
	defer unlock()
	view := s.ReadIndexGeneration()
	if view.Status == IndexGenerationLegacy {
		return IndexGenerationReceipt{}, ErrIndexGenerationLegacy
	}
	return s.replaceUnderLock(view, name, data)
}

func (s Store) replaceUnderLock(view IndexGenerationView, name string, data []byte) (IndexGenerationReceipt, error) {
	if view.Status == IndexGenerationUnavailable {
		return IndexGenerationReceipt{}, fmt.Errorf("pose: %w: %s", ErrIndexGenerationUnavailable, view.Reason)
	}
	if _, ok := view.Files[name]; !ok {
		return IndexGenerationReceipt{}, fmt.Errorf("pose: %s is not an index of a generation", name)
	}
	if err := indexFault("replace-after-read"); err != nil {
		return IndexGenerationReceipt{}, err
	}
	outputs := map[string][]byte{}
	for key, value := range view.Files {
		outputs[key] = value
	}
	outputs[name] = data
	desc, err := NewIndexGenerationDescriptor(outputs, view.Descriptor.Inputs)
	if err != nil {
		return IndexGenerationReceipt{}, err
	}
	return s.publishGenerationLocked(desc, outputs, view.DescriptorBytes)
}

// ReplaceIndexOrLegacy is ReplaceIndex for a caller that, before any generation
// exists, writes the file itself: the decision and that write happen under the same
// lock, so a generation published meanwhile is never overwritten by the old way.
// legacy reports that the file was written without a generation.
func (s Store) ReplaceIndexOrLegacy(name string, data []byte) (receipt IndexGenerationReceipt, legacy bool, err error) {
	err = s.withGovernanceWriteGuard("index.replace", func(guarded Store) error {
		receipt, legacy, err = guarded.replaceIndexOrLegacy(name, data)
		return err
	})
	return receipt, legacy, indexGenerationGuardError(s.Root, err)
}

func (s Store) replaceIndexOrLegacy(name string, data []byte) (receipt IndexGenerationReceipt, legacy bool, err error) {
	unlock, err := s.lockIndexes("index.replace")
	if err != nil {
		return IndexGenerationReceipt{}, false, err
	}
	defer unlock()
	view := s.ReadIndexGeneration()
	if view.Status == IndexGenerationLegacy {
		if err := indexFault("replace-legacy-before-write"); err != nil {
			return IndexGenerationReceipt{}, true, err
		}
		if err := s.fsys().Publish(filepath.Join(indexDir(s.Root), name), data, 0o644, PublishDerived, PublishExpectation{Mode: ExpectAny}); err != nil {
			return IndexGenerationReceipt{}, true, err
		}
		return IndexGenerationReceipt{}, true, nil
	}
	receipt, err = s.replaceUnderLock(view, name, data)
	return receipt, false, err
}

// PinIndexes returns a Store whose index reads all come from the one generation
// current now: an operation that reads several indexes (a review plan) takes it
// once, so it never combines the files of two generations. When the set is not
// current the pin is kept and says so, and reads fail with the reason.
func (s Store) PinIndexes() Store {
	view := s.ReadIndexGeneration()
	s.indexPin = &view
	if readView, ok := s.fsys().(interface{ GovernanceReadView() *governanceReadView }); ok {
		if operation := readView.GovernanceReadView().operation; operation != nil {
			operation.recordIndexPin(s.Root, &view)
		}
	}
	return s
}

func indexDescriptorExists(files Files, root string) bool {
	_, err := files.Lstat(filepath.Join(indexDir(root), indexDescriptorName))
	return err == nil
}

func indexPendingIn(files Files, root string) bool {
	_, err := files.Lstat(filepath.Join(indexDir(root), indexPendingName))
	return err == nil
}

// indexPending reads the filesystem directly; indexPendingIn reads the operation's files.
func indexPending(root string) bool {
	return indexPendingIn(NativeFiles(), root)
}

// ensureOwnedGenerationsDir refuses a generations directory that is a link, so
// neither publication nor retention acts outside the project's own tree.
func ensureOwnedGenerationsDir(files Files, root string) error {
	base := filepath.Join(indexDir(root), indexGenerationsDir)
	info, err := files.Lstat(base)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("pose: %s is not a directory of this project (a link or a file); it is left alone", filepath.ToSlash(filepath.Join(".pose", "indexes", indexGenerationsDir)))
	}
	return nil
}

// lockIndexes takes the generation lock for the store's operation. A preview
// takes none — it writes nothing a lock would guard — but observes it: a
// publication another call holds now is the refusal the operation would get,
// and a lock whose owner is proven dead is one it would recover.
func (s Store) lockIndexes(operation string) (func(), error) {
	if s.fsys().Preview() == nil {
		return lockIndexGeneration(s.Root, operation)
	}
	if _, err := os.Lstat(indexLockPath(s.Root)); err == nil {
		if busy := inspectIndexLock(s.Root); busy.State != string(LockOwnerDead) {
			return nil, busy
		}
	}
	return func() {}, nil
}

// lockIndexGeneration takes the exclusive generation lock, recording its owner.
// It never waits and never breaks a lock by age. A lock whose owner is proven
// dead (same host, process gone) is removed under an exclusive lock of the indexes
// directory and taken again: the publication it guarded is idempotent and its
// outputs are derived, so nothing is lost.
func lockIndexGeneration(root, operation string) (func(), error) {
	dir := indexDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := indexLockPath(root)
	owner := currentStartLockOwner(root, "indexes", operation)
	raw, err := json.Marshal(owner)
	if err != nil {
		return nil, err
	}
	raw = append(raw, '\n')
	for attempt := 0; ; attempt++ {
		err := publishStartLock(dir, path, raw)
		if err == nil {
			return func() {
				if current, readErr := os.ReadFile(path); readErr == nil && bytes.Equal(current, raw) {
					os.Remove(path)
				}
			}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		busy := inspectIndexLock(root)
		if busy.State != string(LockOwnerDead) || attempt > 0 {
			return nil, busy
		}
		if recovered, recErr := recoverDeadIndexLock(root, busy); recErr != nil || !recovered {
			return nil, busy
		}
	}
}

func inspectIndexLock(root string) *IndexGenerationBusyError {
	path := indexLockPath(root)
	e := &IndexGenerationBusyError{Path: filepath.ToSlash(filepath.Join(".pose", "indexes", ".generation.lock")), State: string(LockOwnerUnknown)}
	raw, err := os.ReadFile(path)
	if err != nil {
		e.Reason = "the lock cannot be read: " + err.Error()
		return e
	}
	var owner StartLockOwner
	if len(bytes.TrimSpace(raw)) == 0 || strictJSONBytes(raw, &owner) != nil || owner.SchemaVersion != StartLockOwnerSchemaVersion {
		e.Reason = "the lock records no owner this engine can read"
		return e
	}
	e.Owner = &owner
	state, reason := probeStartLockOwner(owner)
	e.State, e.Reason = string(state), reason
	return e
}

func recoverDeadIndexLock(root string, seen *IndexGenerationBusyError) (bool, error) {
	dirFile, err := os.Open(indexDir(root))
	if err != nil {
		return false, err
	}
	defer dirFile.Close()
	unlock, err := lockSpecTransferFile(dirFile)
	if err != nil {
		return false, err
	}
	defer unlock()
	again := inspectIndexLock(root)
	if again.State != string(LockOwnerDead) || again.Owner == nil || seen.Owner == nil || *again.Owner != *seen.Owner {
		return false, nil
	}
	return true, os.Remove(indexLockPath(root))
}

// StaleInputs lists the bindings of the generation whose current value differs
// from the one it was computed from, and the bindings it cannot recompute. The
// list is empty for a set computed from the inputs as they are. Compute maps a
// binding name to its current digest.
func (v IndexGenerationView) StaleInputs(compute func(name string) (string, bool)) []string {
	stale := []string{}
	names := make([]string, 0, len(v.Descriptor.Inputs))
	for name := range v.Descriptor.Inputs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		now, ok := compute(name)
		if !ok || now != v.Descriptor.Inputs[name] {
			stale = append(stale, name)
		}
	}
	return stale
}

// pruneIndexGenerations removes generations beyond the retention window. It
// touches only directories of the form gen-<16 hex> directly under the
// generations directory, never follows a link, never removes the current
// generation, and leaves anything younger than the grace period.
func (s Store) pruneIndexGenerations(current string) error {
	if err := ensureOwnedGenerationsDir(s.fsys(), s.Root); err != nil {
		return err
	}
	base := filepath.Join(indexDir(s.Root), indexGenerationsDir)
	entries, err := s.fsys().ReadDir(base)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	// The generation the descriptor names now is live whatever this call was
	// told: another publisher may have committed since.
	live := map[string]bool{current: true}
	if desc, _, exists, readErr := readIndexDescriptor(s.fsys(), s.Root); readErr == nil && exists {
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
		info, err := s.fsys().Lstat(filepath.Join(base, e.Name()))
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		others = append(others, generation{e.Name(), info.ModTime()})
	}
	sort.Slice(others, func(i, j int) bool { return others[i].mod.After(others[j].mod) })
	var firstErr error
	for i, g := range others {
		if i < indexGenerationKeep-1 || s.fsys().Now().Sub(g.mod) < indexGenerationGrace {
			continue
		}
		if err := s.fsys().RemoveAll(filepath.Join(base, g.name)); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// IndexInputNames are the bounded input bindings of a generation. Git history
// remains a runtime input for consumers that need it, since binding HEAD here
// would stale every generation on every commit.
var IndexInputNames = []string{
	"specs", "roadmaps", "policy", "module-metadata", "validation-matrix",
	"recorded-change-sets", "module-discovery", "validation-results",
	"smoke-results", "release-status", "federated-material", "relocations",
}

// IndexInputBinding returns the current digest of one binding. A directory is
// digested by the paths and bytes of the regular files under it, in path order;
// a missing input has the digest of absence, so its appearance is a change.
func IndexInputBindingIn(files Files, root, name string) (string, bool) {
	switch name {
	case "specs":
		return treeDigest(files, root, InstanceRel(root, "specs"))
	case "roadmaps":
		return treeDigest(files, root, InstanceRel(root, "roadmaps"))
	case "relocations":
		return treeDigest(files, root, InstanceRel(root, "relocations"))
	case "policy":
		return treeDigest(files, root, InstanceRel(root, "policy"))
	case "module-metadata":
		return fileDigest(files, root, InstanceRel(root, "indexes/module-metadata.json"))
	case "validation-matrix":
		return fileDigest(files, root, InstanceRel(root, "indexes/validation-matrix.json"))
	case "recorded-change-sets":
		return recordedChangeSetsDigest(files, root), true
	case "module-discovery":
		return ModuleDiscoveryBindingIn(files, root)
	case "validation-results":
		return validationResultsBindingIn(files, root)
	case "smoke-results":
		return smokeResultsBindingIn(files, root)
	case "release-status":
		return releaseStatusBindingIn(files, root)
	case "federated-material":
		resolver, project, err := EnvironmentArtifactResolverIn(files, root, "")
		if err != nil {
			return "", false
		}
		material, err := BuildIndexFederatedMaterialIn(Store{
			Root: root, FS: FilesOrNative(files), FederatedProjectID: project, FederatedResolver: &resolver,
		})
		if err != nil {
			return "", false
		}
		return IndexFederatedMaterialDigest(material.Projection)
	}
	return "", false
}

// IndexInputBindingForStoreIn uses the operation's existing authorization and
// filesystem bindings for semantic federation inputs. Other bindings are
// rooted in the same Files carried by the Store.
func IndexInputBindingForStoreIn(store Store, name string) (string, bool) {
	if name == "federated-material" {
		return keptIndexMaterialDigest(store)
	}
	return IndexInputBindingIn(store.fsys(), store.Root, name)
}

// IndexInputBindingsForStoreIn computes all required bindings from a Store's
// existing resolver and Files. It returns input names that could not be
// proven and whether the operation depends on a primary Git revision.
func IndexInputBindingsForStoreIn(store Store) (map[string]string, []string, bool) {
	material, err := BuildIndexFederatedMaterialIn(store)
	if err != nil {
		bindings, unknown := indexInputBindingsWithoutFederatedMaterial(store.fsys(), store.Root)
		unknown = append(unknown, "federated-material")
		sort.Strings(unknown)
		return bindings, uniqueSorted(unknown), false
	}
	bindings, unknown := IndexInputBindingsForFederatedMaterialIn(store.fsys(), store.Root, material.Projection)
	return bindings, unknown, material.RequiresPrimaryRevision
}

// IndexInputBindingsForFederatedMaterialIn returns every descriptor binding
// together with names whose input could not be proven. The caller supplies the
// exact semantic projection consumed to build outputs, so a generation cannot
// label outputs from one read with a later federated-material digest.
func IndexInputBindingsForFederatedMaterialIn(files Files, root string, material IndexFederatedMaterialProjection) (map[string]string, []string) {
	files = FilesOrNative(files)
	bindings := make(map[string]string, len(IndexInputNames))
	unknown := []string{}
	for _, name := range IndexInputNames {
		var value string
		var known bool
		if name == "federated-material" {
			value, known = IndexFederatedMaterialDigest(material)
		} else {
			value, known = IndexInputBindingIn(files, root, name)
		}
		if !known || strings.TrimSpace(value) == "" {
			unknown = append(unknown, name)
			continue
		}
		bindings[name] = value
	}
	sort.Strings(unknown)
	return bindings, unknown
}

// IndexInputBinding reads and writes the filesystem directly; IndexInputBindingIn takes the
// operation's files.
func IndexInputBinding(root, name string) (string, bool) {
	return IndexInputBindingIn(NativeFiles(), root, name)
}

// IndexInputBindings returns every binding a generation carries.
func IndexInputBindingsIn(files Files, root string) map[string]string {
	resolver, project, err := EnvironmentArtifactResolverIn(files, root, "")
	if err != nil {
		bindings, _ := indexInputBindingsWithoutFederatedMaterial(files, root)
		bindings["federated-material"] = ""
		return bindings
	}
	bindings, _, _ := IndexInputBindingsForStoreIn(Store{
		Root: root, FS: FilesOrNative(files), FederatedProjectID: project, FederatedResolver: &resolver,
	})
	return bindings
}

func indexInputBindingsWithoutFederatedMaterial(files Files, root string) (map[string]string, []string) {
	files = FilesOrNative(files)
	bindings := make(map[string]string, len(IndexInputNames)-1)
	unknown := []string{}
	for _, name := range IndexInputNames {
		if name == "federated-material" {
			continue
		}
		value, known := IndexInputBindingIn(files, root, name)
		if !known || strings.TrimSpace(value) == "" {
			unknown = append(unknown, name)
			continue
		}
		bindings[name] = value
	}
	sort.Strings(unknown)
	return bindings, unknown
}

// IndexInputBindings reads and writes the filesystem directly; IndexInputBindingsIn takes the
// operation's files.
func IndexInputBindings(root string) map[string]string {
	return IndexInputBindingsIn(NativeFiles(), root)
}

func fileDigest(files Files, root, rel string) (string, bool) {
	files = FilesOrNative(files)
	path := filepath.Join(root, filepath.FromSlash(rel))
	raw, err := files.ReadFile(path)
	if err == nil {
		return sha256Prefixed(raw), true
	}
	if errors.Is(err, os.ErrNotExist) {
		absent, proofErr := ProvenAbsentIn(files, path)
		if proofErr == nil && absent {
			return "absent", true
		}
	}
	return "", false
}

func treeDigest(files Files, root, rel string) (string, bool) {
	files = FilesOrNative(files)
	base := filepath.Join(root, filepath.FromSlash(rel))
	paths := []string{}
	visited, traversalBytes, inputBytes := 0, 0, int64(0)
	walkErr := WalkDirIn(files, base, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		visited++
		traversalBytes += len(filepath.ToSlash(path)) + len(d.Name())*2 + 128
		if visited > governanceReadViewMaxRecords || traversalBytes > governanceReadViewMaxMetadata {
			return errGovernanceReadViewBudget
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			// Bind the bytes of an in-root regular target. A dangling, escaping
			// or directory link is unknown, never a silently omitted input.
			if !artifactPathWithin(files, root, path) {
				return fmt.Errorf("pose: %s contains an unbound link", rel)
			}
			info, err := files.Stat(path)
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("pose: %s contains a non-regular link target", rel)
			}
		} else if !d.Type().IsRegular() {
			return fmt.Errorf("pose: %s contains a non-regular input", rel)
		}
		if !IsPublisherStaging(path) {
			paths = append(paths, path)
		}
		return nil
	})
	if walkErr != nil {
		if errors.Is(walkErr, os.ErrNotExist) {
			absent, proofErr := ProvenAbsentIn(files, base)
			if proofErr == nil && absent {
				return "absent", true
			}
		}
		return "", false
	}
	sort.Strings(paths)
	h := sha256.New()
	for _, path := range paths {
		raw, err := files.ReadFile(path)
		if err != nil {
			return "", false
		}
		inputBytes += int64(len(raw))
		if inputBytes > governanceReadViewMaxInputBytes {
			return "", false
		}
		relPath, _ := filepath.Rel(base, path)
		h.Write([]byte(filepath.ToSlash(relPath)))
		h.Write([]byte{0})
		h.Write(raw)
		h.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), true
}

// IndexGeneratedPath reports whether a project-relative path is a file the
// index writer produces in root's layout: the descriptor, a flat index, or a
// file of a generation directory. The validation matrix and every other file
// beside them are not (spec pose-review-batch-finish-regenerates-indexes D1).
// PublishedIndexInventory is the set of paths, relative to root, that make
// up the generation the descriptor names, verified against it: the
// descriptor, the generation's files whose bytes match their recorded
// digests, and each alias whose bytes match its file. A path the index
// directory holds outside it (an older generation, an edited alias) is not
// in it (batch round 24 of pose-close-orders-the-batch-records, N506).
// PublishedIndexGeneration is the generation the descriptor in root names,
// or "" when none reads.
func PublishedIndexGeneration(root string) string {
	desc, _, exists, err := readIndexDescriptor(NativeFiles(), root)
	if err != nil || !exists {
		return ""
	}
	return desc.GenerationID
}

func PublishedIndexInventory(root string) map[string]bool {
	out := map[string]bool{}
	for p := range PublishedIndexDigests(root) {
		out[p] = true
	}
	return out
}

// PublishedIndexDigests maps each file of the published index generation,
// and the alias that matches it, to the digest the descriptor records for
// it; the descriptor maps to the digest of its own bytes. A commit of the
// index binds its staged blobs to these digests (batch round 35, operator
// Blob8).
func PublishedIndexDigests(root string) map[string]string {
	out, _ := PublishedIndexDigestsVerified(root)
	if out == nil {
		out = map[string]string{}
	}
	return out
}

// PublishedIndexDigestsVerified is PublishedIndexDigests that tells a
// descriptor it could not read from one it read; none published is
// ErrNoIndexGeneration: a commit of the index requires the generation it
// verifies (batch round 36, operator Digest9).
func PublishedIndexDigestsVerified(root string) (map[string]string, error) {
	out := map[string]string{}
	desc, _, exists, err := readIndexDescriptor(NativeFiles(), root)
	if err != nil {
		return nil, fmt.Errorf("the index generation's descriptor cannot be read: %w", err)
	}
	if !exists {
		return nil, ErrNoIndexGeneration
	}
	rel := func(abs string) string {
		r, err := filepath.Rel(root, abs)
		if err != nil {
			return ""
		}
		return filepath.ToSlash(r)
	}
	descPath := filepath.Join(indexDir(root), indexDescriptorName)
	if raw, err := os.ReadFile(descPath); err == nil {
		sum := sha256.Sum256(raw)
		out[rel(descPath)] = "sha256:" + hex.EncodeToString(sum[:])
	}
	matches := func(path, digest string) bool {
		raw, err := os.ReadFile(path)
		if err != nil {
			return false
		}
		sum := sha256.Sum256(raw)
		return strings.TrimPrefix(digest, "sha256:") == hex.EncodeToString(sum[:])
	}
	for _, f := range desc.Files {
		copyPath := filepath.Join(indexGenerationDir(root, desc.GenerationID), f.Name)
		if !matches(copyPath, f.SHA256) {
			continue
		}
		digest := "sha256:" + strings.TrimPrefix(f.SHA256, "sha256:")
		out[rel(copyPath)] = digest
		if alias := filepath.Join(indexDir(root), f.Name); matches(alias, f.SHA256) {
			out[rel(alias)] = digest
		}
	}
	return out, nil
}

// ErrNoIndexGeneration is an index with no generation published.
var ErrNoIndexGeneration = errors.New("no index generation is published")

func IndexGeneratedPath(root, path string) bool {
	return indexGeneratedPathIn(func(rel string) string { return InstanceRel(root, rel) }, path)
}

// indexGeneratedPathIn is IndexGeneratedPath with the index directory
// spelled by at.
func indexGeneratedPathIn(at func(rel string) string, path string) bool {
	for _, name := range append(append([]string{}, IndexGenerationFiles...), indexDescriptorName) {
		if path == at("indexes/"+name) {
			return true
		}
	}
	rest, ok := strings.CutPrefix(path, at("indexes/"+indexGenerationsDir+"/"))
	if !ok {
		return false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "gen-") {
		return false
	}
	id := strings.TrimPrefix(parts[0], "gen-")
	if len(id) != 16 || strings.Trim(id, "0123456789abcdef") != "" {
		return false
	}
	for _, name := range IndexGenerationFiles {
		if parts[1] == name {
			return true
		}
	}
	return false
}
