// Package pose provides read-only access to the POSE artifacts of a single
// project root (its .pose/ directory). It never writes: mutations to POSE
// files belong to the Harness + approval flow (ADR-003), not to this adapter.
package pose

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Spec is the parsed view of a POSE spec: the lifecycle frontmatter plus the
// markdown body. Body is only populated by GetSpec; listings stay light.
type Spec struct {
	Slug        string   `json:"slug"`
	Status      string   `json:"status"`
	CreatedAt   string   `json:"created_at,omitempty"`
	CompletedAt string   `json:"completed_at,omitempty"`
	Supersedes  string   `json:"supersedes,omitempty"`
	DependsOn   []string `json:"depends_on,omitempty"`
	Remediates  []string `json:"remediates,omitempty"`
	Priority    *int     `json:"priority,omitempty"`
	Components  []string `json:"components,omitempty"`
	Delivers    []string `json:"delivers,omitempty"`
	Title       string   `json:"title,omitempty"`
	Path        string   `json:"path"`
	Body        string   `json:"body,omitempty"`
}

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// ValidateSlug rejects anything that could escape .pose/specs (path
// traversal) or that does not look like a POSE slug.
func ValidateSlug(slug string) error {
	if slug == "" || strings.Contains(slug, "..") || !slugPattern.MatchString(slug) {
		return fmt.Errorf("pose: invalid spec slug %q", slug)
	}
	return nil
}

// Store reads POSE artifacts from one project root (ADR-013: project-scoped).
type Store struct {
	reviewView *reviewOperationView
	// inventory is the operation's one review inventory budget (spec
	// pose-inventory-reads-share-one-allowance); nil outside an operation.
	inventory          *reviewInventoryBudget
	reviewTime         *time.Time
	reviewReuse        *reviewReuseTraversal
	onReviewVerify     func(scope string)
	Root               string // project root containing .pose/
	FederatedProjectID string
	FederatedResolver  *ArtifactResolver
	doctorCloseoutMemo *doctorCloseoutMemo
	closeoutTrace      *doctorCloseoutTrace
	// closeoutChain is the chain of local aggregate scopes whose terminal
	// verification is asking for this one, through their dependency edges:
	// a scope already in it is a cycle and is not proven closed.
	closeoutChain []string
	// indexMaterial marks the store computing an index's federated input
	// material: an input of the index cannot depend on closeout state, which
	// is derived from the index it binds (spec
	// pose-index-material-does-not-ask-closeout).
	indexMaterial bool
	// specs, when set, is the spec listing of one operation, read once
	// (spec pose-attention-within-a-second). Nil outside such an operation.
	specs *specSnapshot
	// indexPin, when set, is the one index generation an operation reads from
	// (spec pose-index-generation-integrity); see PinIndexes.
	indexPin *IndexGenerationView
	// batchHead makes review dispatch plans check out at the batch head
	// (spec pose-batch-review-checks-out-the-batch-head); see WithBatchHead.
	batchHead *batchHeadSelection
	// keyedScan, when set, keeps the keyed evidence indexes and the
	// relocation journal for a scan that resolves many paths outside an
	// operation (spec pose-evidence-ledgers-keyed-by-scope); see
	// withKeyedScan.
	keyedScan *keyedScanCache
	// FS is the filesystem of the operation this store serves (spec
	// pose-update-dry-run-reports-the-whole-update D2): nil reads and writes
	// the disk, a preview reads its staged view. A store built from this one
	// carries it on.
	FS Files
	// planWithoutCloseoutGate builds a review plan without asking the
	// closeout review gate, for the gate's own question about the plan's
	// effective independence (spec pose-closeout-review-policy-by-cost-benefit).
	planWithoutCloseoutGate bool
}

// fsys is the store's filesystem.
func (s Store) fsys() Files { return FilesOrNative(s.FS) }

// specSnapshot holds one read of the specs directory. GetSpec lists every
// spec to find one, and the obligation producers call it per spec, so a
// projection read every spec file once per spec per producer.
type specSnapshot struct {
	once  sync.Once
	specs []Spec
	err   error
	// bundleScopes maps a review bundle file to the scope its payload names,
	// read once per operation; ListReviewBundles otherwise decodes every
	// bundle for every scoped call.
	bundleScopes sync.Map
	// transfers is the listing of the project's transfer plans, read once per operation
	// (spec pose-index-input-binding-reads-each-transfer-once).
	transfersOnce sync.Once
	transfers     transferListing
}

// bundleScope returns the scope ref of the bundle file name in dir, reading
// it on first use. An unreadable bundle has no scope and matches nothing.
func (snapshot *specSnapshot) bundleScope(dir, name string) string {
	if scope, ok := snapshot.bundleScopes.Load(name); ok {
		return scope.(string)
	}
	scope := ""
	if raw, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
		var header struct {
			Payload struct {
				Scope struct {
					Ref string `json:"ref"`
				} `json:"scope"`
			} `json:"payload"`
		}
		if json.Unmarshal(raw, &header) == nil {
			scope = header.Payload.Scope.Ref
		}
	}
	snapshot.bundleScopes.Store(name, scope)
	return scope
}

// withSpecSnapshot returns a store whose spec listing is read once and reused
// for the rest of the operation. Specs do not change during one read.
func (s Store) withSpecSnapshot() Store {
	s.specs = &specSnapshot{}
	return s
}

// cloneSpec copies the slices so no caller can change another's spec.
func cloneSpec(sp Spec) Spec {
	clone := func(values []string) []string {
		if values == nil {
			return nil
		}
		return append(make([]string, 0, len(values)), values...)
	}
	sp.DependsOn = clone(sp.DependsOn)
	sp.Remediates = clone(sp.Remediates)
	sp.Components = clone(sp.Components)
	sp.Delivers = clone(sp.Delivers)
	if sp.Priority != nil {
		priority := *sp.Priority
		sp.Priority = &priority
	}
	return sp
}

func (s Store) specsDir() string { return InstancePath(s.Root, "specs") }

// GetSpec returns a spec by slug, body included. The canonical layout is
// .pose/specs/<slug>/spec.md or date-prefixed .pose/specs/<YYYY-MM-DD>-<slug>/spec.md;
// flat legacy/dated files (.pose/specs/<slug>.md, .pose/specs/<YYYY-MM-DD>-<slug>.md)
// and section-split directories are also supported.
func (s Store) GetSpec(slug string) (*Spec, error) {
	if err := ValidateSlug(slug); err != nil {
		return nil, err
	}
	var err error
	s, err = s.prepareReviewOperationRead()
	if err != nil {
		return nil, err
	}
	if sp, handled, err := s.reviewViewSpec(slug); handled {
		return sp, err
	}
	specs, err := s.ListSpecs("", "")
	if err != nil {
		return nil, err
	}
	var match *Spec
	for i := range specs {
		if specs[i].Slug != slug {
			continue
		}
		if match != nil {
			return nil, SpecIdentityConflictError{Slug: slug}
		}
		match = &specs[i]
	}
	if match == nil {
		return nil, fmt.Errorf("pose: spec %q not found", slug)
	}
	return s.readListedSpec(*match)
}

// SpecLookup is GetSpec for many slugs of one operation: the catalogue is
// listed once, and each lookup reads only its spec, with the same identity
// and containment checks (spec pose-check-strict-remaining-cost-measured R2;
// batch round 14, N701).
func (s Store) SpecLookup() (func(slug string) (*Spec, error), error) {
	var err error
	s, err = s.prepareReviewOperationRead()
	if err != nil {
		return nil, err
	}
	specs, listErr := s.ListSpecs("", "")
	bySlug := map[string][]Spec{}
	for _, sp := range specs {
		bySlug[sp.Slug] = append(bySlug[sp.Slug], sp)
	}
	return func(slug string) (*Spec, error) {
		if err := ValidateSlug(slug); err != nil {
			return nil, err
		}
		if sp, handled, err := s.reviewViewSpec(slug); handled {
			return sp, err
		}
		if listErr != nil {
			return nil, listErr
		}
		matches := bySlug[slug]
		switch len(matches) {
		case 0:
			return nil, fmt.Errorf("pose: spec %q not found", slug)
		case 1:
			return s.readListedSpec(matches[0])
		default:
			return nil, SpecIdentityConflictError{Slug: slug}
		}
	}, nil
}

func (s Store) readListedSpec(match Spec) (*Spec, error) {
	if within, err := artifactPathWithinObserved(s.fsys(), s.Root, match.Path); err != nil {
		return nil, fmt.Errorf("pose: spec containment unavailable: %s: %w", match.Slug, err)
	} else if !within {
		return nil, fmt.Errorf("pose: spec path escapes project: %s", match.Slug)
	}
	var full *Spec
	var err error
	if info, statErr := s.fsys().Stat(match.Path); statErr == nil && info.IsDir() {
		paths := splitSpecFiles(s.fsys(), match.Path)
		for _, path := range paths {
			if within, err := artifactPathWithinObserved(s.fsys(), s.Root, path); err != nil {
				return nil, fmt.Errorf("pose: split spec containment unavailable: %s: %w", match.Slug, err)
			} else if !within {
				return nil, fmt.Errorf("pose: split spec path escapes project: %s", match.Slug)
			}
		}
		full, err = parseSplitSpec(s.fsys(), match.Path, match.Slug, paths, true)
	} else {
		full, err = parseSpecFile(s.fsys(), match.Path, match.Slug, true)
	}
	if err != nil {
		return nil, err
	}
	if err = s.observeReviewSpecBody(match, full); err != nil {
		return nil, err
	}
	return full, nil
}

// VisitSpecs reads full bodies without discovering the entire catalogue for
// each slug. The callback consumes one body at a time; bodies are not cached.
// The returned listing stays light. Duplicate identities and changed catalogue
// metadata fail the whole operation, never selecting an arbitrary match.
// This read is not an authorization snapshot: write gates must still revalidate.
func (s Store) VisitSpecs(visit func(Spec) error) ([]Spec, error) {
	var err error
	s, err = s.prepareReviewOperationRead()
	if err != nil {
		return nil, err
	}
	// A prior store snapshot is unsuitable for a new capture of current inputs.
	specs, err := s.listSpecs("", "")
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(specs))
	bodyDigests := make(map[string][32]byte, len(specs))
	for _, listed := range specs {
		if seen[listed.Slug] {
			return nil, SpecIdentityConflictError{Slug: listed.Slug}
		}
		seen[listed.Slug] = true
	}
	for _, listed := range specs {
		full, err := s.readListedSpec(listed)
		if err != nil {
			return nil, err
		}
		metadata := *full
		metadata.Body = ""
		if !reflect.DeepEqual(listed, metadata) {
			return nil, fmt.Errorf("pose: spec catalogue changed during read: %s", listed.Slug)
		}
		bodyDigests[listed.Slug] = sha256.Sum256([]byte(full.Body))
		if err := visit(*full); err != nil {
			return nil, err
		}
	}
	current, err := s.listSpecs("", "")
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(specs, current) {
		return nil, fmt.Errorf("pose: spec catalogue changed during read")
	}
	for _, listed := range current {
		full, err := s.readListedSpec(listed)
		if err != nil {
			return nil, err
		}
		if bodyDigests[listed.Slug] != sha256.Sum256([]byte(full.Body)) {
			return nil, fmt.Errorf("pose: spec catalogue changed during read: %s body", listed.Slug)
		}
		full.Body = ""
		if !reflect.DeepEqual(listed, *full) {
			return nil, fmt.Errorf("pose: spec catalogue changed during read: %s", listed.Slug)
		}
	}
	return specs, nil
}

// ListSpecs returns the frontmatter of every spec (no body), sorted by slug.
// status, when non-empty, filters case-insensitively on the lifecycle state;
// multiple states can be requested in one call as a comma-separated list
// (e.g. "draft,in-progress,blocked") so a caller wanting "everything open"
// does not need one round trip per status. components, when non-empty,
// filters case-insensitively on the spec's `components:` frontmatter tags
// (also comma-separated) with OR semantics: a spec is included when at
// least one of its tags matches at least one requested value — a
// cross-cutting spec tagged with several components stays visible from any
// one of them. Either filter left empty applies no filtering on that axis,
// preserving the pre-existing behavior for callers that only care about
// status.
func (s Store) ListSpecs(status, components string) ([]Spec, error) {
	var err error
	s, err = s.prepareReviewOperationRead()
	if err != nil {
		return nil, err
	}
	if specs, handled, err := s.reviewViewSpecs(status, components); handled {
		return specs, err
	}
	if s.specs == nil {
		return s.listSpecs(status, components)
	}
	s.specs.once.Do(func() { s.specs.specs, s.specs.err = s.listSpecs("", "") })
	if s.specs.err != nil {
		return nil, s.specs.err
	}
	specSnapshotServed(len(s.specs.specs))
	wantedStatus := splitStatusFilter(status)
	wantedComponents := splitCommaFilter(components)
	specs := []Spec{}
	for _, sp := range s.specs.specs {
		if len(wantedStatus) > 0 && !statusMatchesAny(sp.Status, wantedStatus) {
			continue
		}
		if len(wantedComponents) > 0 && !componentsMatchAny(sp.Components, wantedComponents) {
			continue
		}
		specs = append(specs, cloneSpec(sp))
	}
	return specs, nil
}

// specSnapshotServed observes each scan of a memoized listing; tests count
// the specs one operation copies.
var specSnapshotServed = func(n int) {}

// specCatalogueListed observes catalogue parsing; regression tests count CPU
// work separately from read-view byte capture and final audit I/O.
var specCatalogueListed = func(root string) {}

func (s Store) listSpecs(status, components string) ([]Spec, error) {
	specCatalogueListed(s.Root)
	wantedStatus := splitStatusFilter(status)
	wantedComponents := splitCommaFilter(components)
	entries, err := s.fsys().ReadDir(s.specsDir())
	if err != nil {
		return nil, fmt.Errorf("pose: reading specs dir: %w", err)
	}
	specs := []Spec{}
	if within, err := artifactPathWithinObserved(s.fsys(), s.Root, s.specsDir()); err != nil {
		return nil, fmt.Errorf("pose: specs directory containment unavailable: %w", err)
	} else if !within {
		return nil, fmt.Errorf("pose: specs directory escapes project")
	}
	for _, e := range entries {
		entryPath := filepath.Join(s.specsDir(), e.Name())
		if e.Type()&os.ModeSymlink != 0 && !artifactPathWithin(s.fsys(), s.Root, entryPath) {
			continue
		}
		var sp *Spec
		var err error
		switch {
		case e.IsDir():
			slug := specFilenameSlug(e.Name())
			dir := filepath.Join(s.specsDir(), e.Name())
			path := filepath.Join(dir, "spec.md")
			if _, statErr := s.fsys().Stat(path); statErr == nil {
				if info, err := s.fsys().Lstat(path); err != nil || (info.Mode()&os.ModeSymlink != 0 && !artifactPathWithin(s.fsys(), s.Root, path)) {
					continue
				}
				sp, err = parseSpecFile(s.fsys(), path, slug, false)
			} else if files := splitSpecFiles(s.fsys(), dir); len(files) > 0 {
				safe := true
				for _, file := range files {
					if info, err := s.fsys().Lstat(file); err != nil || (info.Mode()&os.ModeSymlink != 0 && !artifactPathWithin(s.fsys(), s.Root, file)) {
						safe = false
					}
				}
				if !safe {
					continue
				}
				sp, err = parseSplitSpec(s.fsys(), dir, slug, files, false)
			} else {
				continue // directory without a recognizable spec artifact
			}
		case strings.HasSuffix(e.Name(), ".md") && !strings.EqualFold(e.Name(), "README.md"):
			slug := specFilenameSlug(strings.TrimSuffix(e.Name(), ".md"))
			path := filepath.Join(s.specsDir(), e.Name())
			sp, err = parseSpecFile(s.fsys(), path, slug, false)
		default:
			continue
		}
		if err != nil {
			continue // one unparseable artifact must not break the listing
		}
		if len(wantedStatus) > 0 && !statusMatchesAny(sp.Status, wantedStatus) {
			continue
		}
		if len(wantedComponents) > 0 && !componentsMatchAny(sp.Components, wantedComponents) {
			continue
		}
		specs = append(specs, *sp)
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].Slug < specs[j].Slug })
	return specs, nil
}

// splitCommaFilter parses a comma-separated filter into its wanted values. A
// plain value ("draft") behaves exactly as a single-element list; a
// comma-separated value ("draft,in-progress") is split into multiple wanted
// values. Blank entries (from stray commas or surrounding whitespace) are
// dropped. An empty input returns nil, meaning "no filter".
func splitCommaFilter(value string) []string {
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	wanted := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			wanted = append(wanted, p)
		}
	}
	return wanted
}

// ParseSinceDate parses a relative duration (e.g. "14d", "30d") or ISO date ("2006-01-02").
// maxSinceDays bounds a "<days>d" window (about 270 years).
const maxSinceDays = 100000

func ParseSinceDate(val string) (time.Time, error) {
	val = strings.TrimSpace(val)
	if strings.HasSuffix(val, "d") {
		daysStr := strings.TrimSuffix(val, "d")
		// A day count is bounded so the date arithmetic cannot overflow
		// into an empty window.
		days, err := strconv.Atoi(daysStr)
		if err == nil && days >= 0 && days <= maxSinceDays {
			return time.Now().UTC().AddDate(0, 0, -days), nil
		}
	}
	if t, err := time.Parse("2006-01-02", val); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("invalid since format %q (want YYYY-MM-DD or <days>d)", val)
}

// splitStatusFilter parses a status filter into its wanted values (see
// splitCommaFilter).
func splitStatusFilter(status string) []string { return splitCommaFilter(status) }

// caseInsensitiveMatchesAny reports whether value case-insensitively equals
// any of the wanted values.
func caseInsensitiveMatchesAny(value string, wanted []string) bool {
	for _, w := range wanted {
		if strings.EqualFold(value, w) {
			return true
		}
	}
	return false
}

// statusMatchesAny reports whether specStatus case-insensitively equals any
// of the wanted values.
func statusMatchesAny(specStatus string, wanted []string) bool {
	return caseInsensitiveMatchesAny(specStatus, wanted)
}

// componentsMatchAny reports whether specComponents shares at least one tag,
// case-insensitively, with wanted (OR semantics).
func componentsMatchAny(specComponents []string, wanted []string) bool {
	for _, c := range specComponents {
		if caseInsensitiveMatchesAny(c, wanted) {
			return true
		}
	}
	return false
}

var splitSpecSectionFiles = []string{
	"intent.md",
	"requirements.md",
	"technical-plan.md",
	"tasks.md",
	"decisions.md",
	"validation.md",
	"final-report.md",
	"STATUS.md",
}

func splitSpecFiles(fsys Files, dir string) []string {
	var files []string
	for _, name := range splitSpecSectionFiles {
		path := filepath.Join(dir, name)
		if fi, err := fsys.Stat(path); err == nil && !fi.IsDir() {
			files = append(files, path)
		}
	}
	return files
}

func parseSplitSpec(fsys Files, dir, slug string, files []string, includeBody bool) (*Spec, error) {
	body, err := readSplitSpecBody(fsys, files)
	if err != nil {
		return nil, err
	}
	sp := &Spec{
		Slug:   slug,
		Status: splitSpecStatus(fsys, files),
		Title:  firstHeading(body),
		Path:   dir,
	}
	if includeBody {
		sp.Body = body
	}
	return sp, nil
}

func readSplitSpecBody(fsys Files, files []string) (string, error) {
	sections := make([]string, 0, len(files))
	for _, path := range files {
		raw, err := fsys.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("pose: reading split spec section: %w", err)
		}
		section := strings.TrimSpace(string(raw))
		if section != "" {
			sections = append(sections, section)
		}
	}
	return strings.Join(sections, "\n\n"), nil
}

func splitSpecStatus(fsys Files, files []string) string {
	for _, path := range files {
		if !strings.EqualFold(filepath.Base(path), "STATUS.md") {
			continue
		}
		raw, err := fsys.ReadFile(path)
		if err != nil {
			return ""
		}
		content := strings.ToLower(string(raw))
		for _, status := range []string{"done", "in-progress", "draft", "blocked"} {
			if strings.Contains(content, status) {
				return status
			}
		}
	}
	return ""
}

func parseSpecFile(files Files, path, slug string, includeBody bool) (*Spec, error) {
	raw, err := files.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("pose: reading spec: %w", err)
	}
	fm, body := SplitFrontmatter(string(raw))
	sp := &Spec{Slug: slug, Path: path}
	for key, value := range fm {
		switch key {
		case "slug":
			if value != "" {
				sp.Slug = value
			}
		case "status":
			sp.Status = value
		case "created_at":
			sp.CreatedAt = value
		case "completed_at":
			sp.CompletedAt = value
		case "supersedes":
			sp.Supersedes = value
		case "depends_on":
			sp.DependsOn = parseInlineList(value)
		case "remediates":
			sp.Remediates = RemediationValues(value)
		case "priority":
			if n, err := strconv.Atoi(value); err == nil && n >= 0 {
				sp.Priority = &n
			}
		case "components":
			sp.Components = parseInlineList(value)
		case "delivers":
			sp.Delivers = parseInlineList(value)
		}
	}
	sp.Title = firstHeading(body)
	if includeBody {
		sp.Body = body
	}
	return sp, nil
}

// splitFrontmatter separates the leading `--- … ---` block from the markdown
// body. POSE frontmatter is deliberately flat (key: value per line) — that is
// the whole contract — and template files carry trailing `# comments` on the
// value, which are stripped.
func SplitFrontmatter(content string) (map[string]string, string) {
	fm := map[string]string{}
	first, rest, _ := strings.Cut(content, "\n")
	if strings.TrimSpace(first) != "---" {
		return fm, content
	}
	for rest != "" {
		line, tail, _ := strings.Cut(rest, "\n")
		if strings.TrimSpace(line) == "---" {
			return fm, tail
		}
		if key, value, ok := strings.Cut(line, ":"); ok {
			fm[strings.TrimSpace(key)] = cleanValue(value)
		}
		rest = tail
	}
	return fm, "" // unterminated frontmatter: no body
}

// ReplaceFrontmatterValue sets a key of the leading frontmatter, adding it when it
// is absent.
func ReplaceFrontmatterValue(content, key, value string) string {
	end := strings.Index(content[4:], "\n---")
	if end < 0 {
		return content
	}
	end += 4
	head, tail := content[:end], content[end:]
	lines := strings.Split(head, "\n")
	found := false
	for i, line := range lines {
		if strings.HasPrefix(line, key+":") {
			lines[i] = key + ": " + value
			found = true
		}
	}
	if !found {
		lines = append(lines, key+": "+value)
	}
	return strings.Join(lines, "\n") + tail
}

// FrontmatterRepeats reports the keys among names that the frontmatter of content declares
// more than once. SplitFrontmatter keeps the last, so a reader that selects by one of them
// would otherwise read a record as the owner of its last line and ignore the first.
func FrontmatterRepeats(content string, names ...string) []string {
	first, rest, _ := strings.Cut(content, "\n")
	if strings.TrimSpace(first) != "---" {
		return nil
	}
	seen := map[string]int{}
	for rest != "" {
		line, tail, _ := strings.Cut(rest, "\n")
		if strings.TrimSpace(line) == "---" {
			break
		}
		if key, _, ok := strings.Cut(line, ":"); ok {
			seen[strings.ToLower(strings.TrimSpace(key))]++
		}
		rest = tail
	}
	var out []string
	for _, name := range names {
		if seen[strings.ToLower(name)] > 1 {
			out = append(out, name)
		}
	}
	return out
}

// CleanFrontmatterValue is a frontmatter value as the spec catalogue reads
// it: a value that is only a template comment is empty, and a trailing
// comment is dropped.
func CleanFrontmatterValue(v string) string { return cleanValue(v) }

func cleanValue(v string) string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "#") {
		return "" // value is only a template comment
	}
	if i := strings.Index(v, " #"); i >= 0 {
		v = v[:i] // strip trailing template comment
	}
	return strings.TrimSpace(v)
}

// parseInlineList parses a flat inline list value ("a, b" or "[a, b]") into
// its trimmed, non-empty items. Used for both `depends_on` (refs keep their
// typed prefixes, e.g. milestone:/roadmap:, verbatim — resolution semantics
// live in SpecReadiness, not in parsing) and `components` (free-form tags).
func parseInlineList(value string) []string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		value = value[1 : len(value)-1]
	}
	var refs []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			refs = append(refs, item)
		}
	}
	return refs
}

func firstHeading(body string) string {
	for body != "" {
		line, rest, _ := strings.Cut(body, "\n")
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
		body = rest
	}
	return ""
}

// SpecIdentityConflictError prevents arbitrary first-file wins inside one owner.
type SpecIdentityConflictError struct{ Slug string }

func (e SpecIdentityConflictError) Error() string {
	return fmt.Sprintf("conflicting artifact identity: spec:%s", e.Slug)
}

var datedSpecName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}[-_]`)

func specFilenameSlug(name string) string { return datedSpecName.ReplaceAllString(name, "") }

// SpecSlugForPath is the slug the index gives the spec at path when its
// frontmatter names none: the file name of a flat spec, the directory name of
// a directory spec, without the date either way.
func SpecSlugForPath(path string) string {
	dir := filepath.Dir(path)
	// A spec.md directly under the specs directory is a flat spec named
	// spec, as the catalogue lists it (batch review round 10, F1); a folder
	// spec named specs, .pose/specs/specs/spec.md, is still a folder spec
	// (round 11, N13).
	if filepath.Base(dir) != "specs" || filepath.Base(filepath.Dir(dir)) == "specs" {
		// A file of a directory spec: the directory names it.
		return specFilenameSlug(filepath.Base(dir))
	}
	return specFilenameSlug(strings.TrimSuffix(filepath.Base(path), ".md"))
}

// SplitSpecSectionFiles are the section files of the split spec at dir, in
// reading order (spec pose-operator-scripts-become-verbs R2: pose commit edits
// them, not the directory).
func SplitSpecSectionFiles(dir string) []string {
	return splitSpecFiles(NativeFiles(), dir)
}
