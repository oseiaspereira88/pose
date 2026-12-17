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
		if !artifactPathWithin(files, s.Root, path) {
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
		if statErr != nil || !info.Mode().IsRegular() || info.Size() > r.remaining {
			return nil, errors.New("unreadable or oversized input")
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
		return nil, errors.New("input-budget")
	}
	r.remaining -= int64(len(data))
	fmt.Fprintf(r.digest, "%q:%x\n", path, sha256.Sum256(data))
	return data, nil
}

func (s Store) scanSpecLocations(provider SpecLocationResolver, limit int64, visit func(Spec)) ([32]byte, error) {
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
	for _, e := range entries {
		loc, err := provider.locate(s, e)
		if err != nil {
			return digest, err
		}
		if loc.path == "" {
			continue
		}
		expected := filepath.Join(dir, e.Name())
		// A provider cannot confer a root or smuggle a second path through
		// a folder. Direct regular files are already inventoried by ReadDir.
		if loc.path != expected && loc.path != filepath.Join(expected, "spec.md") {
			return digest, &specCatalogueLoss{e.Name(), "path-escape"}
		}
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 || loc.path != expected || len(loc.sections) > 0 {
			paths := loc.sections
			if len(paths) == 0 {
				paths = []string{loc.path}
			}
			for _, path := range paths {
				if len(loc.sections) > 0 && filepath.Dir(path) != expected || !artifactPathWithin(files, s.Root, path) {
					return digest, &specCatalogueLoss{e.Name(), "path-escape"}
				}
				if fi, err := files.Stat(path); err != nil || !fi.Mode().IsRegular() {
					return digest, &specCatalogueLoss{e.Name(), "unsafe-type"}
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
		if err != nil {
			return digest, &specCatalogueLoss{e.Name(), "read-or-parse: " + err.Error()}
		}
		if ValidateSlug(sp.Slug) != nil {
			return digest, &specCatalogueLoss{e.Name(), "invalid-identity"}
		}
		visit(*sp)
	}
	copy(digest[:], reader.digest.Sum(nil))
	return digest, nil
}

func (s Store) captureSpecCatalogue(records, retained int, input int64) specCatalogue {
	c := specCatalogue{entries: []Spec{}}
	c.digest, c.err = s.scanSpecLocations(treeSpecLocations{}, input, func(sp Spec) {
		if c.fallback {
			return
		}
		raw, _ := json.Marshal(sp)
		if len(c.entries) >= records || len(raw) > retained {
			c.entries = nil
			c.fallback = true
			return
		}
		retained -= len(raw)
		c.entries = append(c.entries, sp)
	})
	if c.err != nil {
		return specCatalogue{err: c.err}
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
		if err != nil {
			return nil, err
		}
		if c != nil && c.digest != digest {
			return nil, fmt.Errorf("pose: inputs-changed: %w", ErrGovernanceReadViewChanged)
		}
	} else if i, ok := c.bySlug[slug]; ok {
		if i < 0 {
			return nil, SpecIdentityConflictError{Slug: slug}
		}
		match, count = cloneSpec(c.entries[i]), 1
	}
	if count == 0 {
		return nil, fmt.Errorf("pose: spec %q not found", slug)
	}
	if count != 1 {
		return nil, SpecIdentityConflictError{Slug: slug}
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
