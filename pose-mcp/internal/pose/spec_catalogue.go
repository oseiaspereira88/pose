package pose

import (
	specapi "github.com/harne8/pose-mcp/internal/specs"

	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"

	"strings"
)

// catalogue/v1 is scoped to a Store's operation, never a repository-wide
// cache. Its owner supplies project, root and authorized read view.
const (
	catalogueRecords  = 10000
	catalogueInput    = 128 << 20
	catalogueMetadata = 8 << 20
)

type specCatalogueLoss struct {
	path, reason string
}

func (e *specCatalogueLoss) Error() string {
	return fmt.Sprintf("pose: catalogue-incomplete: %s (%s)", e.path, e.reason)
}

type specCatalogue struct {
	entries  []Spec
	bySlug   map[string]int
	fallback bool
	digest   [32]byte
	err      error
	coverage SourceCoverage
}

// A location is a candidate, never authority. The scanner validates every
// returned path before opening it. Only the tree provider is qualified.
type specLocation struct {
	path     string
	sections []string
}

// SpecLocationResolver locates an inventoried candidate inside one project.
type SpecLocationResolver interface {
	locate(string, Files, fs.DirEntry) (specLocation, error)
}

type treeSpecLocations struct{}

func (treeSpecLocations) locate(root string, files Files, e fs.DirEntry) (specLocation, error) {
	name := e.Name()
	path := filepath.Join(specsDir(root), name)
	fail := func(reason string) (specLocation, error) {
		return specLocation{}, &specCatalogueLoss{name, reason}
	}
	isDir := e.IsDir()
	if e.Type()&os.ModeSymlink != 0 {
		if ok, err := artifactPathWithinObserved(files, root, path); err != nil {
			return fail("unreadable")
		} else if !ok {
			return fail("path-escape")
		}
		info, err := files.Stat(path)
		if err != nil {
			return fail("unreadable")
		}
		isDir = info.IsDir()
		if !isDir && !info.Mode().IsRegular() {
			return fail("unsafe-type")
		}
	} else if !isDir && !e.Type().IsRegular() {
		return fail("unsafe-type")
	}
	if isDir {
		if name == "archive" && InstanceLayoutVersion(root) == 2 {
			items, err := files.ReadDir(path)
			if err != nil || len(items) != 0 {
				return fail("unsupported-catalogue-contract")
			}
			return specLocation{}, nil
		}
		main := filepath.Join(path, "spec.md")
		if _, err := files.Lstat(main); err == nil {
			return specLocation{path: main}, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fail("unreadable")
		}
		var sections []string
		for _, part := range splitSpecSectionFiles {
			candidate := filepath.Join(path, part)
			if _, err := files.Lstat(candidate); err == nil {
				sections = append(sections, candidate)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return fail("unreadable")
			}
		}
		if len(sections) == 0 {
			// Moving a folder spec to a flat file can leave an empty directory.
			items, err := files.ReadDir(path)
			if err != nil {
				return fail("unreadable")
			}
			if len(items) == 0 {
				return specLocation{}, nil
			}
			return fail("unrecognized-layout")
		}
		return specLocation{path, sections}, nil
	}
	switch {
	case strings.EqualFold(name, "README.md"), name == ".gitkeep", strings.HasSuffix(name, ".amendments.jsonl"):
		return specLocation{}, nil
	case strings.HasSuffix(name, ".md"):
		return specLocation{path: path}, nil
	default:
		return fail("unrecognized-layout")
	}
}

var errSpecInputBudget = errors.New("input-budget")

// specCatalogueReader charges the complete input separately from retained
// metadata. Its digest lets an overflow scan audit the entire universe
// without retaining every identity or every body.
type specCatalogueReader struct {
	Files
	remaining int64
	digest    hash.Hash
}

func (r *specCatalogueReader) ReadFile(path string) ([]byte, error) {
	var data []byte
	var err error
	if _, native := r.Files.(nativeFiles); native {
		info, statErr := r.Files.Stat(path)
		if statErr != nil || !info.Mode().IsRegular() {
			return nil, errors.New("unreadable input")
		}
		if info.Size() > r.remaining {
			return nil, errSpecInputBudget
		}
		// Preserve in-root aliases after containment checks, and refuse a
		// final link swap or a file that grew past the remaining allowance.
		physical := layoutPath(path)
		if link, statErr := r.Files.Lstat(path); statErr == nil && link.Mode()&os.ModeSymlink != 0 {
			physical, err = r.Files.EvalSymlinks(path)
			if err != nil {
				return nil, err
			}
		}
		data, err = ReadRegularFileBounded(physical, info, r.remaining)
	} else {
		data, err = r.Files.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > r.remaining {
		return nil, errSpecInputBudget
	}
	r.remaining -= int64(len(data))
	fmt.Fprintf(r.digest, "%q:%x\n", path, sha256.Sum256(data))
	return data, nil
}

func scanSpecLocations(projectRoot string, sourceFS Files, readLocation specLocationReader, provider SpecLocationResolver, limit int64, visit func(Spec)) ([32]byte, error) {
	return walkSpecLocations(projectRoot, sourceFS, readLocation, provider, limit, visit, nil)
}

// Only descriptive callers can accept partial results, together with the
// coverage they must surface. Review and identity gates always stay strict.
func (s SpecDiscoveryReader) discoverSpecs(coverage *SourceCoverage) ([]Spec, error) {
	var err error
	s, err = s.prepare()
	if err != nil {
		return nil, err
	}
	if s.reviewView != nil {
		return s.list("", "")
	}
	if s.specs == nil {
		s = s.snapshot()
	}
	c := snapshotCatalogue(s.root, s.files, s.specs, s.readSpecLocation)
	if c.err != nil {
		if c.fallback || c.coverage.Complete() {
			return nil, c.err
		}
		coverage.Merge(c.coverage)
	}
	if c.fallback {
		return s.listCapturedSpecs("", "", &c.digest)
	}
	specs := make([]Spec, len(c.entries))
	for i, sp := range c.entries {
		specs[i] = cloneSpec(sp)
	}
	return specs, nil
}

func (loss *specCatalogueLoss) sourceLoss(root string) SourceLoss {
	kind := LossReadError
	if loss.reason == "unrecognized-layout" {
		kind = LossUnsupported
	}
	l := SourceLoss{Producer: "spec-catalogue", Artifact: filepath.ToSlash(filepath.Join(InstanceRel(root, "specs"), loss.path)), Kind: kind, Detail: loss.Error()}
	if strings.HasSuffix(loss.path, ".md") && loss.reason == "unreadable" {
		l.Scope, l.AttributedBy = specSlugFromPath(loss.path), "path"
	}
	return l
}

type specLocationReader func(SpecLocationResolver, *specCatalogueReader, fs.DirEntry) (*Spec, error)

func walkSpecLocations(projectRoot string, sourceFS Files, readLocation specLocationReader, provider SpecLocationResolver, limit int64, visit func(Spec), lost func(*specCatalogueLoss)) ([32]byte, error) {
	var digest [32]byte
	specCatalogueListed(projectRoot)
	files, dir := sourceFS, specsDir(projectRoot)
	if provider == nil {
		return digest, &specCatalogueLoss{"specs", "unsupported-catalogue-contract"}
	}
	if ok, err := artifactPathWithinObserved(files, projectRoot, dir); err != nil || !ok {
		if errors.Is(err, fs.ErrNotExist) {
			return digest, fmt.Errorf("pose: reading specs dir: %w", err)
		}
		return digest, &specCatalogueLoss{"specs", "path-escape"}
	}
	entries, err := files.ReadDir(dir)
	if err != nil {
		return digest, fmt.Errorf("pose: reading specs dir: %w", err)
	}
	if limit <= 0 || limit > catalogueInput {
		limit = catalogueInput
	}
	reader := &specCatalogueReader{files, limit, sha256.New()}
	var first error
	for _, e := range entries {
		sp, err := readLocation(provider, reader, e)
		if err != nil {
			// Two readable matches prove a conflict even if another entry
			// is lost. Keep scanning but never certify a unique or absent match.
			var loss *specCatalogueLoss
			if !errors.As(err, &loss) {
				return digest, err
			}
			fmt.Fprintf(reader.digest, "loss:%q:%q\n", loss.path, loss.reason)
			if first == nil {
				first = err
			}
			if lost != nil {
				lost(loss)
			}
			continue
		}
		if sp != nil {
			visit(*sp)
		}
	}
	copy(digest[:], reader.digest.Sum(nil))
	return digest, first
}

func (s SpecDiscoveryReader) readSpecLocation(provider SpecLocationResolver, reader *specCatalogueReader, e fs.DirEntry) (*Spec, error) {
	files, dir := s.files, specsDir(s.root)
	loc, err := provider.locate(s.root, s.files, e)
	if err != nil {
		return nil, err
	}
	if loc.path == "" {
		return nil, nil
	}
	expected := filepath.Join(dir, e.Name())
	// A provider cannot confer a root or smuggle a second path through
	// a folder. Direct regular files are already inventoried by ReadDir.
	if loc.path != expected && loc.path != filepath.Join(expected, "spec.md") {
		return nil, &specCatalogueLoss{e.Name(), "path-escape"}
	}
	if e.IsDir() || e.Type()&os.ModeSymlink != 0 || loc.path != expected || len(loc.sections) > 0 {
		paths := loc.sections
		if len(paths) == 0 {
			paths = []string{loc.path}
		}
		for _, path := range paths {
			if len(loc.sections) > 0 && filepath.Dir(path) != expected || !artifactPathWithin(files, s.root, path) {
				return nil, &specCatalogueLoss{e.Name(), "path-escape"}
			}
			if fi, err := files.Stat(path); err != nil || !fi.Mode().IsRegular() {
				return nil, &specCatalogueLoss{e.Name(), "unsafe-type"}
			}
		}
	}
	var sp *Spec
	if len(loc.sections) > 0 {
		sp, err = parseSplitSpec(reader, loc.path, specFilenameSlug(e.Name()), loc.sections, false)
	} else {
		slug := e.Name()
		if loc.path == expected {
			slug = strings.TrimSuffix(slug, ".md")
		}
		sp, err = parseSpecFile(reader, loc.path, specFilenameSlug(slug), false)
	}
	if errors.Is(err, errSpecInputBudget) {
		return nil, &specCatalogueLoss{e.Name(), "input-budget"}
	}
	if err != nil {
		return nil, &specCatalogueLoss{e.Name(), "read-or-parse: " + err.Error()}
	}
	if ValidateSlug(sp.Slug) != nil {
		return nil, &specCatalogueLoss{e.Name(), "invalid-identity"}
	}
	return sp, nil
}

func captureSpecCatalogue(projectRoot string, sourceFS Files, readLocation specLocationReader, records, retained int, input int64) specCatalogue {
	c := specCatalogue{entries: []Spec{}}
	reserve := func(value any) bool {
		if c.fallback {
			return false
		}
		raw, _ := json.Marshal(value)
		if len(c.entries)+len(c.coverage.Losses) >= records || len(raw) > retained {
			c.entries, c.coverage, c.fallback = nil, SourceCoverage{}, true
			return false
		}
		retained -= len(raw)
		return true
	}
	safe := true
	c.digest, c.err = walkSpecLocations(projectRoot, sourceFS, readLocation, treeSpecLocations{}, input, func(sp Spec) {
		if reserve(sp) {
			c.entries = append(c.entries, sp)
		}
	}, func(loss *specCatalogueLoss) {
		// The follow-up reader also visits the tree. Do not send it through
		// links outside the root, special files or an unsupported provider.
		switch loss.reason {
		case "path-escape", "unsafe-type", "unsupported-catalogue-contract", "input-budget":
			safe = false
		}
		l := loss.sourceLoss(projectRoot)
		if reserve(l) {
			c.coverage.Add(l)
		}
	})
	if !safe {
		c.coverage = SourceCoverage{}
	}
	if !c.fallback {
		c.bySlug = specapi.BuildIndex(c.entries)

	}
	return c
}

// Roots.StoreFor allocates a fresh carrier per call. Its immutable binding
// includes the view (pinned operation), producer and selected project.
func catalogueReaderKey(files Files) (any, bool) {
	if carrier, ok := files.(*governanceReadViewFiles); ok {
		return *carrier, true
	}
	if !reflect.ValueOf(files).Comparable() {
		return nil, false
	}
	return files, true
}

func snapshotCatalogue(projectRoot string, sourceFS Files, snapshot *specSnapshot, readLocation specLocationReader) *specCatalogue {
	reader, comparable := catalogueReaderKey(sourceFS)
	if !comparable {
		c := captureSpecCatalogue(projectRoot, sourceFS, readLocation, catalogueRecords, catalogueMetadata, catalogueInput)
		return &c
	}
	snapshot.once.Do(func() {
		snapshot.root, snapshot.reader = filepath.Clean(projectRoot), reader
		snapshot.catalogue = captureSpecCatalogue(projectRoot, sourceFS, readLocation, catalogueRecords, catalogueMetadata, catalogueInput)
	})
	if snapshot.root != filepath.Clean(projectRoot) || snapshot.reader != reader {
		return &specCatalogue{err: fmt.Errorf("pose: inputs-changed: catalogue binding: %w", ErrGovernanceReadViewChanged)}
	}
	return &snapshot.catalogue
}

func (c *specCatalogue) snapshot() *specapi.Snapshot {
	if c == nil {
		return nil
	}
	return &specapi.Snapshot{Entries: c.entries, BySlug: c.bySlug, Fallback: c.fallback, Digest: c.digest, Err: c.err}
}

func hasSpecFrontmatterEnd(text string) bool { return specapi.HasFrontmatterEnd(text) }
