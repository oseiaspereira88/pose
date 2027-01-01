package pose

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// Read below the decoder. The caller owns the checked descriptor and any
// closer, lease, audit trail or operation-specific Files implementation.
func readEvidencePayload(r io.Reader, limit int64, oversize error) ([]byte, error) {
	if limit < 0 || limit > 1<<40 {
		return nil, oversize
	}
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, oversize
	}
	return raw, nil
}

var (
	ErrEvidenceAbsent      = errors.New("evidence absent")
	ErrEvidenceDenied      = errors.New("evidence access denied")
	ErrEvidenceUnavailable = errors.New("evidence unavailable")
	ErrEvidenceSchema      = errors.New("unsupported evidence schema")
	ErrEvidenceCorrupt     = errors.New("corrupt evidence")
)

const (
	evidenceInventoryLimit = 4 << 20
	evidenceObjectLimit    = 256 << 20
	evidenceClosureLimit   = 512 << 20
)

type PortableObject struct {
	Path     string   `json:"path"`
	Size     int64    `json:"size"`
	Digest   string   `json:"digest"`
	Requires []string `json:"requires,omitempty"`
}
type PortableInventory struct {
	Schema   int              `json:"schema_version"`
	Project  string           `json:"project"`
	Revision string           `json:"revision"`
	Root     string           `json:"root"`
	Objects  []PortableObject `json:"objects"`
}

// Validate the entire transfer before writing. The digest of this inventory
// comes from the authorized caller, never from the transport itself.
func (m PortableInventory) validate() (raw []byte, err error) {
	if m.Schema != 1 {
		return nil, ErrEvidenceSchema
	}
	if len(m.Root) > 1024 || !validGovernanceProjectID(m.Project) || len(m.Revision) != 40 && len(m.Revision) != 64 || !isLowerHex(m.Revision) || len(m.Objects) == 0 || len(m.Objects) > 4096 {
		return nil, ErrEvidenceCorrupt
	}
	entries := make(map[string][]string, len(m.Objects))
	remaining := int64(evidenceClosureLimit)
	edgeBudget := 16384
	names := evidenceInventoryLimit
	previous := ""
	for _, o := range m.Objects {
		if len(o.Path) > 1024 || o.Path <= previous || strings.Contains(o.Path, "\\") || path.Clean(o.Path) != o.Path {
			return nil, ErrEvidenceCorrupt
		}
		if _, ok := EvidenceRecordOf(o.Path); !ok {
			return nil, ErrEvidenceDenied
		}
		if !isSHA256(o.Digest) || strings.ToLower(o.Digest) != o.Digest || o.Size < 0 || o.Size > evidenceObjectLimit || o.Size > remaining {
			return nil, ErrEvidenceCorrupt
		}
		previous = o.Path
		remaining -= o.Size
		edgeBudget -= len(o.Requires)
		if edgeBudget < 0 {
			return nil, ErrEvidenceCorrupt
		}
		names -= len(o.Path)
		for _, ref := range o.Requires {
			if len(ref) > 1024 {
				return nil, ErrEvidenceCorrupt
			}
			names -= len(ref)
		}
		if names < 0 {
			return nil, ErrEvidenceCorrupt
		}
		entries[o.Path] = o.Requires
	}
	reachable := map[string]bool{}
	todo := []string{m.Root}
	for len(todo) > 0 {
		k := todo[0]
		todo = todo[1:]
		if reachable[k] {
			continue
		}
		refs, ok := entries[k]
		if !ok {
			return nil, ErrEvidenceCorrupt
		}
		reachable[k] = true
		todo = append(todo, refs...)
	}
	if len(reachable) != len(entries) {
		return nil, ErrEvidenceCorrupt
	}
	raw, err = json.Marshal(m)
	if err != nil || len(raw) > evidenceInventoryLimit {
		return nil, ErrEvidenceCorrupt
	}
	return raw, nil
}

// EvidenceDirectory is explicitly supplied by the host, never selected by
// project data. Each directory is dedicated to one authorized project.
// Permission covers a particular inventory (including every byte digest).
// No URL resolution, automatic fallback or replacement of loose records.
type EvidenceDirectory struct {
	root     string
	project  string
	identity os.FileInfo
	allow    func(project, inventory string, write bool) bool
}

func OpenEvidenceDirectory(root, project string, allow func(string, string, bool) bool) (EvidenceDirectory, error) {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root || !validGovernanceProjectID(project) || allow == nil {
		return EvidenceDirectory{}, ErrEvidenceDenied
	}
	info, err := os.Lstat(root)
	if err != nil {
		return EvidenceDirectory{}, providerError(err)
	}
	if !info.IsDir() {
		return EvidenceDirectory{}, ErrEvidenceDenied
	}
	return EvidenceDirectory{root, project, info, allow}, nil
}
func providerError(err error) error {
	if errors.Is(err, fs.ErrPermission) {
		return ErrEvidenceDenied
	}
	return ErrEvidenceUnavailable
}
func (d EvidenceDirectory) open(project, id string, write bool) (*os.Root, error) {
	if d.allow == nil || project != d.project || !d.allow(project, id, write) {
		return nil, ErrEvidenceDenied
	}
	named, err := os.Lstat(d.root)
	if err != nil {
		return nil, providerError(err)
	}
	if !named.IsDir() || !os.SameFile(d.identity, named) {
		return nil, ErrEvidenceUnavailable
	}
	dir, err := os.OpenRoot(d.root)
	if err != nil {
		return nil, providerError(err)
	}
	if held, e := dir.Stat("."); e != nil || !os.SameFile(d.identity, held) {
		dir.Close()
		return nil, ErrEvidenceUnavailable
	}
	return dir, nil
}

func (d EvidenceDirectory) transfer(project, id, name string, size int64, digest string, write bool, data []byte) ([]byte, error) {
	dir, err := d.open(project, id, write)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	if write {
		if int64(len(data)) != size || sha256Prefixed(data) != digest {
			return nil, ErrEvidenceCorrupt
		}
		if err := PublishInExpecting(dir, name, data, 0600, PublishExpectation{Mode: ExpectAbsent}); err != nil {
			var conflict *PublishConflictError
			if !errors.As(err, &conflict) {
				return nil, providerError(err)
			}
		}
	}
	raw, info, present, err := ReadRegularIn(dir, name, size)
	if err != nil {
		if info != nil && (!info.Mode().IsRegular() || info.Size() > size) {
			return nil, ErrEvidenceCorrupt
		}
		return nil, providerError(err)
	}
	if !present {
		return nil, ErrEvidenceAbsent
	}
	if int64(len(raw)) != size || sha256Prefixed(raw) != digest {
		return nil, ErrEvidenceCorrupt
	}
	check, err := d.open(project, id, write)
	if err != nil {
		return nil, err
	}
	defer check.Close()
	if current, e := check.Lstat(name); e != nil || !os.SameFile(info, current) {
		return nil, ErrEvidenceUnavailable
	}
	return raw, nil
}

func portableName(project, digest string) string {
	return digestHex([]byte(project)) + "-" + strings.TrimPrefix(digest, "sha256:")
}

// CopyEvidence publishes the manifest last. A failed transfer leaves only
// immutable objects, never a new partially populated inventory. The source
// remains authoritative even after an independent copy has been verified.
func (d EvidenceDirectory) CopyEvidence(m PortableInventory, source func(PortableObject) ([]byte, error)) (string, error) {
	raw, err := m.validate()
	if err != nil {
		return "", err
	}
	id := sha256Prefixed(raw)
	// Pin slices before calling host-supplied authorizers or readers.
	m = PortableInventory{}
	if json.Unmarshal(raw, &m) != nil {
		return "", ErrEvidenceCorrupt
	}
	if source == nil {
		return "", ErrEvidenceUnavailable
	}
	access, err := d.open(m.Project, id, true)
	if err != nil {
		return "", err
	}
	access.Close()
	for _, o := range m.Objects {
		o.Requires = nil
		data, err := source(o)
		if err != nil {
			return "", err
		}
		if _, err = d.transfer(m.Project, id, portableName(m.Project, o.Digest), o.Size, o.Digest, true, data); err != nil {
			return "", err
		}
	}
	_, err = d.transfer(m.Project, id, portableName(m.Project, id)+".json", int64(len(raw)), id, true, raw)
	if err != nil {
		return "", err
	}
	return id, nil
}

func (d EvidenceDirectory) verifyInventory(m PortableInventory) (string, error) {
	raw, err := m.validate()
	if err != nil {
		return "", err
	}
	id := sha256Prefixed(raw)
	got, err := d.transfer(m.Project, id, portableName(m.Project, id)+".json", int64(len(raw)), id, false, nil)
	if err != nil {
		return "", err
	}
	if !bytes.Equal(raw, got) {
		return "", ErrEvidenceCorrupt
	}
	return id, nil
}

// Different directories can still contain hard links to the same file.
// Check the manifest and every addressed object before publishing, then
// again after reading back the destination.
func (d EvidenceDirectory) independentFiles(m PortableInventory, id string, dst EvidenceDirectory, before bool) error {
	srcDir, err := d.open(m.Project, id, false)
	if err != nil {
		return err
	}
	defer srcDir.Close()
	dstDir, err := dst.open(m.Project, id, before)
	if err != nil {
		return err
	}
	defer dstDir.Close()
	check := func(name string) error {
		target, err := dstDir.Lstat(name)
		if before && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return providerError(err)
		}
		source, err := srcDir.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			return ErrEvidenceAbsent
		}
		if err != nil {
			return providerError(err)
		}
		if !source.Mode().IsRegular() || !target.Mode().IsRegular() || os.SameFile(source, target) {
			return ErrEvidenceDenied
		}
		return nil
	}
	if err := check(portableName(m.Project, id) + ".json"); err != nil {
		return err
	}
	for _, obj := range m.Objects {
		if err := check(portableName(m.Project, obj.Digest)); err != nil {
			return err
		}
	}
	return nil
}

// RestoreEvidence copies an externally pinned inventory to a separate
// directory. It cannot activate the copy, change trust or remove originals.
func (d EvidenceDirectory) RestoreEvidence(m PortableInventory, dst EvidenceDirectory) error {
	if d.identity == nil || dst.identity == nil || os.SameFile(d.identity, dst.identity) {
		return ErrEvidenceDenied
	}
	// Callbacks must not change which files the independence checks cover.
	raw, err := m.validate()
	if err != nil {
		return err
	}
	m = PortableInventory{}
	if json.Unmarshal(raw, &m) != nil {
		return ErrEvidenceCorrupt
	}
	id, err := d.verifyInventory(m)
	if err != nil {
		return err
	}
	if err := d.independentFiles(m, id, dst, true); err != nil {
		return err
	}
	read := func(o PortableObject) ([]byte, error) {
		return d.transfer(m.Project, id, portableName(m.Project, o.Digest), o.Size, o.Digest, false, nil)
	}
	if _, err = dst.CopyEvidence(m, read); err != nil {
		return err
	}
	if _, err = dst.verifyInventory(m); err != nil {
		return err
	}
	for _, o := range m.Objects {
		if _, err := dst.transfer(m.Project, id, portableName(m.Project, o.Digest), o.Size, o.Digest, false, nil); err != nil {
			return fmt.Errorf("restore: %w", err)
		}
	}
	if _, err = d.verifyInventory(m); err != nil {
		return err
	}
	return d.independentFiles(m, id, dst, false)
}

// CopyLooseEvidence keeps legacy lookup precedence. Never let an object
// select a provider or authorize another project. The caller supplies the
// complete inventory from the domain and an independent permission grant.
func (s EvidenceLedger) CopyLooseEvidence(m PortableInventory, dst EvidenceDirectory) (string, error) {
	binding := func() error {
		project, declared, err := ReadProjectFileIn(s.files, s.root)
		if err != nil || !declared || project != m.Project {
			return ErrEvidenceDenied
		}
		head, err := captureGovernanceSourceRevision(s.files, s.root, "evidence-export")
		if err != nil || head != m.Revision {
			return ErrEvidenceUnavailable
		}
		return nil
	}
	if err := binding(); err != nil {
		return "", err
	}
	return dst.CopyEvidence(m, func(o PortableObject) ([]byte, error) {
		if err := binding(); err != nil {
			return nil, err
		}
		rel, err := s.ResolveRelocatedPath(o.Path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil, ErrEvidenceAbsent
			}
			return nil, providerError(err)
		}
		expected, _ := EvidenceRecordOf(o.Path)
		got, ok := EvidenceRecordOf(rel)
		if !ok || expected.ID != got.ID || expected.Kind != got.Kind || privateReviewPath(InstanceLayoutVersion(s.root), rel) {
			return nil, ErrEvidenceDenied
		}
		full := filepath.Join(s.root, filepath.FromSlash(rel))
		if within, err := artifactPathWithinObserved(s.files, s.root, full); err != nil || !within {
			return nil, ErrEvidenceDenied
		}
		raw, err := readRelocationEntryBounded(s.files, full, evidenceObjectLimit)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrEvidenceAbsent
		}
		if err != nil {
			return nil, providerError(err)
		}
		if err := binding(); err != nil {
			return nil, err
		}
		return raw, nil
	})
}

// RunWitnessInventory derives the three objects directly bound by one v1
// witness. It confers no transport permission or verdict, and never follows
// a path supplied in the record. Other evidence (including event streams)
// needs its own verified closure before it can be exported as a whole scope.
func RunWitnessInventory(project, revision string, witness, record, transcript []byte) (PortableInventory, error) {
	var zero PortableInventory
	if len(witness) > reviewLedgerMaxBytes || len(record) > reviewLedgerMaxBytes || len(transcript) > reviewTranscriptMaxBytes {
		return zero, ErrEvidenceCorrupt
	}
	var w reviewRunWitness
	if rejectDuplicateJSONKeys(witness, false, true) != nil || strictJSONBytes(witness, &w) != nil {
		return zero, ErrEvidenceCorrupt
	}
	if w.SchemaVersion != 1 {
		return zero, ErrEvidenceSchema
	}
	if !validReviewRunID(w.RunID) || digestBytes(record) != w.RecordDigest || digestBytes(transcript) != w.TranscriptDigest ||
		rejectDuplicateJSONKeys(record, false, true) != nil {
		return zero, ErrEvidenceCorrupt
	}
	decoded := decodeReviewRunRecord(w.RunID+".json", record, w.RecordDigest)
	run, err := decoded.strictRun(record)
	if err != nil || decoded.validateErr != nil || run.RunID != w.RunID || run.LedgerVersion != 1 ||
		run.TranscriptDigest != w.TranscriptDigest || run.BundleID != w.BundleID || run.Scope != w.Scope {
		return zero, ErrEvidenceCorrupt
	}
	if run.Events != "" || run.EventsDigest != "" || run.SessionDigest != "" || run.ResumesSession || run.Purpose == "task" {
		return zero, ErrEvidenceDenied
	}
	place := legacyReviewRunPlace(w.RunID)
	if run.TranscriptPath != place.Transcript {
		bundle, err := EvidenceBundleRel(w.Scope, w.BundleID)
		if err != nil {
			return zero, ErrEvidenceCorrupt
		}
		place = keyedReviewRunPlace(bundle, w.RunID)
		if run.TranscriptPath != place.Transcript {
			return zero, ErrEvidenceCorrupt
		}
	}
	m := PortableInventory{Schema: 1, Project: project, Revision: revision, Root: place.Witness, Objects: []PortableObject{
		{Path: place.Witness, Digest: digestBytes(witness), Size: int64(len(witness)), Requires: []string{place.Record, place.Transcript}},
		{Path: place.Record, Digest: w.RecordDigest, Size: int64(len(record))},
		{Path: place.Transcript, Digest: w.TranscriptDigest, Size: int64(len(transcript))},
	}}
	slices.SortFunc(m.Objects, func(a, b PortableObject) int { return strings.Compare(a.Path, b.Path) })
	if _, err := m.validate(); err != nil {
		return zero, err
	}
	return m, nil
}

// SealedBundleInventory covers the exact local seal records reachable
// through Children. This does not attest the verdict or export subjects,
// external dependencies, transcripts or files named inside a payload.
// The transport grant must cover the digest of the entire inventory.
func SealedBundleInventory(project, revision, root string, records map[string][]byte) (PortableInventory, error) {
	var zero PortableInventory
	if len(records) == 0 || len(records) > 4096 {
		return zero, ErrEvidenceCorrupt
	}
	m := PortableInventory{Schema: 1, Project: project, Revision: revision, Root: root}
	type seal struct {
		path, scope, digest string
		children            []ReviewBundleChild
	}
	byID := map[string]seal{}
	remaining, edges := evidenceClosureLimit, 16384
	for name, raw := range records {
		record, ok := EvidenceRecordOf(name)
		if !ok || record.Kind != EvidenceBundle || len(name) > 1024 {
			return zero, ErrEvidenceDenied
		}
		if len(raw) > maxReviewBundleBytes || len(raw) > evidenceObjectLimit || len(raw) > remaining {
			return zero, ErrEvidenceCorrupt
		}
		remaining -= len(raw)
		var b ReviewBundle
		if rejectDuplicateJSONKeysAndControls(raw) != nil || strictJSONBytes(raw, &b) != nil {
			return zero, ErrEvidenceCorrupt
		}
		if b.SchemaVersion != ReviewBundleSchemaVersion {
			return zero, ErrEvidenceSchema
		}
		if b.Payload.FederatedManifest != nil {
			return zero, ErrEvidenceDenied
		}
		if _, ok := reviewInstant(b.SealedAt); !ok || b.State != "sealed" || b.BundleID != record.ID || !validReviewBundleID(b.BundleID) || len(b.Payload.Children) > edges {
			return zero, ErrEvidenceCorrupt
		}
		if impl := b.Payload.Implementation; impl != nil && delegation.ValidateBundleImplementation(*impl) != nil {
			return zero, ErrEvidenceCorrupt
		}
		edges -= len(b.Payload.Children)
		digest, err := reviewBundlePayloadDigest(b.Payload)
		if err != nil || digest != b.BundleDigest || b.BundleID != "rvb-"+strings.TrimPrefix(digest, "sha256:")[:16] {
			return zero, ErrEvidenceCorrupt
		}
		dir, err := EvidenceBundleRel(b.Payload.Scope.Ref, b.BundleID)
		if err != nil || record.Keyed && name != path.Join(dir, keyedBundleFile) {
			return zero, ErrEvidenceCorrupt
		}
		if _, seen := byID[b.BundleID]; seen {
			return zero, ErrEvidenceCorrupt
		}
		byID[b.BundleID] = seal{name, b.Payload.Scope.Ref, digest, b.Payload.Children}
		m.Objects = append(m.Objects, PortableObject{Path: name, Digest: digestBytes(raw), Size: int64(len(raw))})
	}
	for i, o := range m.Objects {
		rec, _ := EvidenceRecordOf(o.Path)
		for _, child := range byID[rec.ID].children {
			linked, ok := byID[child.BundleID]
			if !ok {
				return zero, ErrEvidenceAbsent
			}
			if linked.digest != child.BundleDigest || linked.scope != child.Scope || linked.path == o.Path {
				return zero, ErrEvidenceCorrupt
			}
			m.Objects[i].Requires = append(m.Objects[i].Requires, linked.path)
		}
		slices.Sort(m.Objects[i].Requires)
	}
	slices.SortFunc(m.Objects, func(a, b PortableObject) int { return strings.Compare(a.Path, b.Path) })
	if _, err := m.validate(); err != nil {
		return zero, err
	}
	return m, nil
}

// SealedRunInventory binds one non-session witness to its local seal tree.
// The host must authorize the combined inventory. It does not attest a verdict.
func SealedRunInventory(project, revision, root string, seals map[string][]byte, witness, record, transcript []byte) (PortableInventory, error) {
	var zero PortableInventory
	m, err := RunWitnessInventory(project, revision, witness, record, transcript)
	if err != nil {
		return zero, err
	}
	tree, err := SealedBundleInventory(project, revision, root, seals)
	if err != nil {
		return zero, err
	}
	var run ReviewRun
	var seal ReviewBundle
	if strictJSONBytes(record, &run) != nil || strictJSONBytes(seals[root], &seal) != nil ||
		run.BundleID != seal.BundleID || run.BundleDigest != seal.BundleDigest || run.Scope != seal.Payload.Scope.Ref {
		return zero, ErrEvidenceCorrupt
	}
	for i, o := range m.Objects {
		if o.Path == m.Root {
			m.Objects[i].Requires = append(o.Requires, root)
			slices.Sort(m.Objects[i].Requires)
		}
	}
	m.Objects = append(m.Objects, tree.Objects...)
	slices.SortFunc(m.Objects, func(a, b PortableObject) int { return strings.Compare(a.Path, b.Path) })
	if _, err = m.validate(); err != nil {
		return zero, err
	}
	return m, nil
}

// ReadInventory recovers an authorized manifest without a retained source
// checkout. Its identity must come from the host. A manifest alone does
// not prove its objects are present: RestoreEvidence verifies those bytes.
func (d EvidenceDirectory) ReadInventory(id string) (PortableInventory, error) {
	var zero PortableInventory
	if !isSHA256(id) || strings.ToLower(id) != id {
		return zero, ErrEvidenceCorrupt
	}
	dir, err := d.open(d.project, id, false)
	if err != nil {
		return zero, err
	}
	name := portableName(d.project, id) + ".json"
	info, err := dir.Lstat(name)
	dir.Close()
	if errors.Is(err, fs.ErrNotExist) {
		return zero, ErrEvidenceAbsent
	}
	if err != nil {
		return zero, providerError(err)
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > evidenceInventoryLimit {
		return zero, ErrEvidenceCorrupt
	}
	raw, err := d.transfer(d.project, id, name, info.Size(), id, false, nil)
	if err != nil {
		return zero, err
	}
	var m PortableInventory
	if rejectDuplicateJSONKeys(raw, false, true) != nil || json.Unmarshal(raw, &m) != nil {
		return zero, ErrEvidenceCorrupt
	}
	if m.Project != d.project {
		return zero, ErrEvidenceDenied
	}
	canonical, err := m.validate()
	if err != nil {
		return zero, err
	}
	if !bytes.Equal(canonical, raw) {
		return zero, ErrEvidenceCorrupt
	}
	return m, nil
}
