package pose

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	idx "github.com/harne8/pose-mcp/internal/index"
	"os"
	"path/filepath"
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
const IndexGenerationSchemaVersion = idx.IndexGenerationSchemaVersion
const indexDescriptorName = idx.DescriptorName
const indexGenerationsDir = idx.GenerationsDir

// Retention: the current generation and the newest others up to this many stay,
// and nothing younger than the grace period is removed, so a reader that is still
// copying a generation it fixed finds its files. Variables so tests can set them.
var (
	indexGenerationKeep  = 3
	indexGenerationGrace = 10 * time.Minute
)

var IndexGenerationFiles = idx.IndexGenerationFiles

type IndexGenerationStatus = idx.IndexGenerationStatus

const IndexGenerationCurrent = idx.IndexGenerationCurrent
const IndexGenerationLegacy = idx.IndexGenerationLegacy
const IndexGenerationUnavailable = idx.IndexGenerationUnavailable

var ErrIndexGenerationUnavailable = idx.ErrIndexGenerationUnavailable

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

type IndexGenerationFile = idx.IndexGenerationFile
type IndexGenerationDescriptor = idx.IndexGenerationDescriptor
type IndexGenerationView = idx.IndexGenerationView
type IndexGenerationReceipt = idx.IndexGenerationReceipt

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
const indexPendingName = idx.PendingName

func indexLockPath(root string) string { return filepath.Join(indexDir(root), ".generation.lock") }

func indexGenerationDir(root, id string) string {
	return filepath.Join(indexDir(root), indexGenerationsDir, id)
}

func sha256Prefixed(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func NewIndexGenerationDescriptor(outputs map[string][]byte, inputs map[string]string) (IndexGenerationDescriptor, error) {
	return idx.NewIndexGenerationDescriptor(outputs, inputs)
}
func indexReader(files Files, root string) idx.Reader {
	return idx.Reader{Files: files, Dir: indexDir(root), AfterDescriptor: func() {
		if IndexReadFault != nil {
			IndexReadFault("after-descriptor")
		}
	}}
}
func readIndexDescriptor(files Files, root string) (IndexGenerationDescriptor, []byte, bool, error) {
	return indexReader(files, root).Descriptor()
}
func ReadPublishedIndexFileIn(files Files, root, name string) ([]byte, error) {
	return indexReader(FilesOrNative(files), root).Published(name)
}
func (s IndexReader) ReadIndexGeneration() IndexGenerationView {
	return indexReader(s.files, s.root).ReadIndexGeneration()
}

type indexFileReader func(string) ([]byte, IndexGenerationStatus, error)

func (s IndexReader) ReadIndex(name string) ([]byte, IndexGenerationStatus, error) {
	return indexReader(s.files, s.root).ReadIndex(name, s.indexPin, s.governanceIndexConsumed)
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
func (s IndexWriter) PublishIndexGeneration(outputs map[string][]byte, inputs map[string]string) (IndexGenerationReceipt, error) {
	return s.PublishIndexGenerationChecked(outputs, inputs, nil)
}

// PublishIndexGenerationChecked revalidates operation-specific inputs under
// the publication lock before exposing the new descriptor.
func (s IndexWriter) PublishIndexGenerationChecked(outputs map[string][]byte, inputs map[string]string, verify func() error) (IndexGenerationReceipt, error) {
	var receipt IndexGenerationReceipt
	err := s.guard("index.publish", func(guarded IndexReader) error {
		var err error
		receipt, err = publishIndexGeneration(guarded.root, guarded.files, outputs, inputs, verify)
		return err
	})
	return receipt, indexGenerationGuardError(s.root, err)
}

func publishIndexGeneration(projectRoot string, sourceFS Files, outputs map[string][]byte, inputs map[string]string, verify func() error) (IndexGenerationReceipt, error) {
	desc, err := NewIndexGenerationDescriptor(outputs, inputs)
	if err != nil {
		return IndexGenerationReceipt{}, err
	}
	unlock, err := lockIndexes(projectRoot, sourceFS, "index.publish")
	if err != nil {
		return IndexGenerationReceipt{}, err
	}
	defer unlock()
	return indexPublisher(projectRoot, sourceFS).PublishLocked(desc, outputs, nil, verify)
}

func indexPublisher(projectRoot string, sourceFS Files) idx.Publisher {
	files := sourceFS
	return idx.Publisher{
		Reader: indexReader(files, projectRoot), Keep: indexGenerationKeep, Grace: indexGenerationGrace, Fault: indexFault,
		EnsureOwned: func() error { return ensureOwnedGenerationsDir(files, projectRoot) },
		Reusable:    func(path string, want IndexGenerationFile) bool { return reusableIndexProjection(files, path, want) },
		Write: func(path string, data []byte, exclusive bool) error {
			mode := ExpectAny
			if exclusive {
				mode = ExpectAbsent
			}
			return files.Publish(path, data, 0o644, PublishDerived, PublishExpectation{Mode: mode})
		},
		Commit: func(path string, data, previous []byte, exists bool) error {
			return files.Publish(path, data, 0o644, PublishAuthoritative, ExpectBytes(previous, exists))
		},
		Unsynced: ErrPublishUnsynced,
		Conflict: func(path, want, found string) error {
			return &PublishConflictError{Path: path, Expected: want, Found: found}
		},
		Storage: files,
	}
}

// ReplaceIndex publishes a new generation in which one file is replaced and the
// others are those of the current generation, all verified. The current
// generation is read under the generation lock and the new one is committed over
// that same descriptor, so a generation another call published in between is
// never silently reverted. It refuses to build on a set that is not current.
// When there is no generation yet it returns ErrIndexGenerationLegacy and writes
// nothing, so the caller may keep writing the file as it did before sets existed.
func (s IndexWriter) ReplaceIndex(name string, data []byte) (IndexGenerationReceipt, error) {
	var receipt IndexGenerationReceipt
	err := s.guard("index.replace", func(guarded IndexReader) error {
		var err error
		receipt, _, err = replaceIndex(guarded.root, guarded.files, guarded.ReadIndexGeneration, name, data, false)
		return err
	})
	return receipt, indexGenerationGuardError(s.root, err)
}

func replaceUnderLock(projectRoot string, sourceFS Files, view IndexGenerationView, name string, data []byte) (IndexGenerationReceipt, error) {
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
	return indexPublisher(projectRoot, sourceFS).PublishLocked(desc, outputs, view.DescriptorBytes)
}

// ReplaceIndexOrLegacy is ReplaceIndex for a caller that, before any generation
// exists, writes the file itself: the decision and that write happen under the same
// lock, so a generation published meanwhile is never overwritten by the old way.
// legacy reports that the file was written without a generation.
func (s IndexWriter) ReplaceIndexOrLegacy(name string, data []byte) (receipt IndexGenerationReceipt, legacy bool, err error) {
	err = s.guard("index.replace", func(guarded IndexReader) error {
		receipt, legacy, err = replaceIndex(guarded.root, guarded.files, guarded.ReadIndexGeneration, name, data, true)
		return err
	})
	return receipt, legacy, indexGenerationGuardError(s.root, err)
}

// Both entry points read the generation only after acquiring the index lock.
// Only ReplaceIndexOrLegacy permits a write outside a generation.
func replaceIndex(projectRoot string, sourceFS Files, readGeneration func() IndexGenerationView, name string, data []byte, allowLegacy bool) (receipt IndexGenerationReceipt, legacy bool, err error) {
	unlock, err := lockIndexes(projectRoot, sourceFS, "index.replace")
	if err != nil {
		return IndexGenerationReceipt{}, false, err
	}
	defer unlock()
	view := readGeneration()
	if view.Status == IndexGenerationLegacy {
		if !allowLegacy {
			return IndexGenerationReceipt{}, false, ErrIndexGenerationLegacy
		}
		if err := indexFault("replace-legacy-before-write"); err != nil {
			return IndexGenerationReceipt{}, true, err
		}
		if err := sourceFS.Publish(filepath.Join(indexDir(projectRoot), name), data, 0o644, PublishDerived, PublishExpectation{Mode: ExpectAny}); err != nil {
			return IndexGenerationReceipt{}, true, err
		}
		return IndexGenerationReceipt{}, true, nil
	}
	receipt, err = replaceUnderLock(projectRoot, sourceFS, view, name, data)
	return receipt, false, err
}

// PinIndexes returns a Store whose index reads all come from the one generation
// current now: an operation that reads several indexes (a review plan) takes it
// once, so it never combines the files of two generations. When the set is not
// current the pin is kept and says so, and reads fail with the reason.
func PinIndexes[S readInput](input S) ProjectRead {
	s := projectRead(input)
	view := IndexReads(s).ReadIndexGeneration()
	s.capture.snapshots.index = &view
	if readView, ok := FilesOrNative(s.FS).(interface{ GovernanceReadView() *governanceReadView }); ok {
		if operation := readView.GovernanceReadView().operation; operation != nil {
			operation.recordIndexPin(s.Root, &view)
		}
	}
	return s
}

func indexPendingIn(files Files, root string) bool { return indexReader(files, root).Pending() }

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
func lockIndexes(projectRoot string, sourceFS Files, operation string) (func(), error) {
	if sourceFS.Preview() == nil {
		return lockIndexGeneration(projectRoot, operation)
	}
	if _, err := os.Lstat(indexLockPath(projectRoot)); err == nil {
		if busy := inspectIndexLock(projectRoot); busy.State != string(LockOwnerDead) {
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
		material, err := BuildIndexFederatedMaterialIn(ProjectRead{
			Root: root, FS: FilesOrNative(files), Federation: ProjectBinding{ProjectID: project, Resolver: &resolver},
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
func IndexInputBindingForStoreIn[S readInput](input S, name string) (string, bool) {
	store := projectRead(input)
	if name == "federated-material" {
		return keptIndexMaterialDigest(materialSourceFor(store), store.Federation)
	}
	return IndexInputBindingIn(FilesOrNative(store.FS), store.Root, name)
}

// IndexInputBindingsForStoreIn computes all required bindings from a Store's
// existing resolver and Files. It returns input names that could not be
// proven and whether the operation depends on a primary Git revision.
func IndexInputBindingsForStoreIn[S readInput](input S) (map[string]string, []string, bool) {
	store := projectRead(input)
	material, err := BuildIndexFederatedMaterialIn(store)
	if err != nil {
		bindings, unknown := indexInputBindingsWithoutFederatedMaterial(FilesOrNative(store.FS), store.Root)
		unknown = append(unknown, "federated-material")
		sort.Strings(unknown)
		return bindings, uniqueSorted(unknown), false
	}
	bindings, unknown := IndexInputBindingsForFederatedMaterialIn(FilesOrNative(store.FS), store.Root, material.Projection)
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
	bindings, _, _ := IndexInputBindingsForStoreIn(ProjectRead{
		Root: root, FS: FilesOrNative(files), Federation: ProjectBinding{ProjectID: project, Resolver: &resolver},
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
