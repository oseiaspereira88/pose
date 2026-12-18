package pose

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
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
	locate(Store, fs.DirEntry) (specLocation, error)
}

type treeSpecLocations struct{}

func (treeSpecLocations) locate(s Store, e fs.DirEntry) (specLocation, error) {
	files := s.fsys()
	name := e.Name()
	path := filepath.Join(s.specsDir(), name)
	fail := func(reason string) (specLocation, error) {
		return specLocation{}, &specCatalogueLoss{name, reason}
	}
	isDir := e.IsDir()
	if e.Type()&os.ModeSymlink != 0 {
		if ok, err := artifactPathWithinObserved(files, s.Root, path); err != nil {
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
		if name == "archive" && InstanceLayoutVersion(s.Root) == 2 {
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

func (s Store) scanSpecLocations(provider SpecLocationResolver, limit int64, visit func(Spec)) ([32]byte, error) {
	return s.walkSpecLocations(provider, limit, visit, nil)
}

// Only descriptive callers can accept partial results, together with the
// coverage they must surface. Review and identity gates always stay strict.
func (s Store) discoverSpecs(coverage *SourceCoverage) ([]Spec, error) {
	var err error
	s, err = s.prepareReviewOperationRead()
	if err != nil {
		return nil, err
	}
	if s.reviewView != nil {
		return s.ListSpecs("", "")
	}
	if s.specs == nil {
		s = s.withSpecSnapshot()
	}
	c := s.snapshotCatalogue()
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

func (s Store) catalogueSourceLoss(loss *specCatalogueLoss) SourceLoss {
	kind := LossReadError
	if loss.reason == "unrecognized-layout" {
		kind = LossUnsupported
	}
	l := SourceLoss{Producer: "spec-catalogue", Artifact: filepath.ToSlash(filepath.Join(InstanceRel(s.Root, "specs"), loss.path)), Kind: kind, Detail: loss.Error()}
	if strings.HasSuffix(loss.path, ".md") && loss.reason == "unreadable" {
		l.Scope, l.AttributedBy = specSlugFromPath(loss.path), "path"
	}
	return l
}

func (s Store) walkSpecLocations(provider SpecLocationResolver, limit int64, visit func(Spec), lost func(*specCatalogueLoss)) ([32]byte, error) {
	var digest [32]byte
	specCatalogueListed(s.Root)
	files, dir := s.fsys(), s.specsDir()
	if provider == nil {
		return digest, &specCatalogueLoss{"specs", "unsupported-catalogue-contract"}
	}
	if ok, err := artifactPathWithinObserved(files, s.Root, dir); err != nil || !ok {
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
		sp, err := s.readSpecLocation(provider, reader, e)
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

func (s Store) readSpecLocation(provider SpecLocationResolver, reader *specCatalogueReader, e fs.DirEntry) (*Spec, error) {
	files, dir := s.fsys(), s.specsDir()
	loc, err := provider.locate(s, e)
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
			if len(loc.sections) > 0 && filepath.Dir(path) != expected || !artifactPathWithin(files, s.Root, path) {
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

func (s Store) captureSpecCatalogue(records, retained int, input int64) specCatalogue {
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
	c.digest, c.err = s.walkSpecLocations(treeSpecLocations{}, input, func(sp Spec) {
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
		l := s.catalogueSourceLoss(loss)
		if reserve(l) {
			c.coverage.Add(l)
		}
	})
	if !safe {
		c.coverage = SourceCoverage{}
	}
	if !c.fallback {
		sort.Slice(c.entries, func(i, j int) bool { return c.entries[i].Slug < c.entries[j].Slug })
		c.bySlug = make(map[string]int, len(c.entries))
		for i, sp := range c.entries {
			if _, seen := c.bySlug[sp.Slug]; seen {
				c.bySlug[sp.Slug] = -1
			} else {
				c.bySlug[sp.Slug] = i
			}
		}
	}
	return c
}

// Roots.StoreFor allocates a fresh carrier per call. Its immutable binding
// includes the view (pinned operation), producer and selected project.
func (s Store) catalogueReaderKey() (any, bool) {
	files := s.fsys()
	if carrier, ok := files.(*governanceReadViewFiles); ok {
		return *carrier, true
	}
	if !reflect.ValueOf(files).Comparable() {
		return nil, false
	}
	return files, true
}

func (s Store) snapshotCatalogue() *specCatalogue {
	reader, comparable := s.catalogueReaderKey()
	if !comparable {
		c := s.captureSpecCatalogue(catalogueRecords, catalogueMetadata, catalogueInput)
		return &c
	}
	s.specs.once.Do(func() {
		s.specs.root, s.specs.reader = filepath.Clean(s.Root), reader
		s.specs.catalogue = s.captureSpecCatalogue(catalogueRecords, catalogueMetadata, catalogueInput)
	})
	if s.specs.root != filepath.Clean(s.Root) || s.specs.reader != reader {
		return &specCatalogue{err: fmt.Errorf("pose: inputs-changed: catalogue binding: %w", ErrGovernanceReadViewChanged)}
	}
	return &s.specs.catalogue
}

func (s Store) lookupCatalogue(slug string, c *specCatalogue, source *string) (*Spec, error) {
	var match Spec
	count := 0
	if c != nil && c.bySlug[slug] < 0 {
		return nil, SpecIdentityConflictError{Slug: slug}
	}
	if c != nil && c.err != nil {
		return nil, c.err
	}
	if c == nil || c.fallback {
		digest, err := s.scanSpecLocations(treeSpecLocations{}, catalogueInput, func(sp Spec) {
			if sp.Slug == slug {
				match = sp
				count++
			}
		})
		if c != nil && c.digest != digest {
			return nil, fmt.Errorf("pose: inputs-changed: %w", ErrGovernanceReadViewChanged)
		}
		if count > 1 {
			return nil, SpecIdentityConflictError{Slug: slug}
		}
		if err != nil {
			return nil, err
		}
	} else if i, ok := c.bySlug[slug]; ok {
		match, count = cloneSpec(c.entries[i]), 1
	}
	if count == 0 {
		return nil, fmt.Errorf("pose: spec %q not found", slug)
	}
	full, err := s.readListedSpecSource(match, source)
	if err != nil {
		return nil, err
	}
	metadata := *full
	metadata.Body = ""
	if !reflect.DeepEqual(match, metadata) {
		return nil, fmt.Errorf("pose: inputs-changed: %s: %w", slug, ErrGovernanceReadViewChanged)
	}
	return full, nil
}

func hasSpecFrontmatterEnd(text string) bool {
	_, rest, _ := strings.Cut(text, "\n")
	for line := range strings.SplitSeq(rest, "\n") {
		if strings.TrimSpace(line) == "---" {
			return true
		}
	}
	return false
}
