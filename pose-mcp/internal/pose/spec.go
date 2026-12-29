// Package pose provides read-only access to the POSE artifacts of a single
// project root (its .pose/ directory). It never writes: mutations to POSE
// files belong to the Harness + approval flow (ADR-003), not to this adapter.
package pose

import (
	specapi "github.com/harne8/pose-mcp/internal/specs"

	"encoding/json"
	"fmt"
	"github.com/harne8/pose-mcp/internal/core"
	"os"
	"path/filepath"

	"regexp"

	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Spec = specapi.Spec

var slugPattern = regexp.MustCompile(core.SlugPattern)

func ValidateSlug(slug string) error { return core.ValidateSlug(slug) }

// Store reads POSE artifacts from one project root (ADR-013: project-scoped).
type Store struct {
	// MemoHits is shared by the views of one hosted command, never by the resident memo.
	MemoHits   *atomic.Int64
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
	once      sync.Once
	catalogue specCatalogue
	root      string
	reader    any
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
func cloneSpec(sp Spec) Spec { return specapi.Clone(sp) }

func specsDir(projectRoot string) string { return InstancePath(projectRoot, "specs") }

// Specs binds each operation to its current authorized view. A saved
// method value must recheck the binding even after a shared view retires.
func Specs(store Store) specapi.Catalogue {
	return specapi.Catalogue{Open: func() (specapi.View, error) {
		s, err := store.prepareReviewOperationRead()
		if err != nil {
			return specapi.View{}, err
		}
		return specView(s), nil
	}}
}

func specView(s Store) specapi.View {
	reader := reviewReaderFor(s)
	return specapi.View{
		Reader: listedReader(s.fsys(), s.Root, reader.observeReviewSpecBody),
		Scan:   specScan(s), Changed: ErrGovernanceReadViewChanged,
		ReviewSpec: reader.reviewViewSpec, ReviewList: reader.reviewViewSpecs,
		Snapshot: func() *specapi.Snapshot {
			if s.specs == nil {
				return nil
			}
			return snapshotCatalogue(s.Root, s.fsys(), s.specs, SpecDiscoveryFor(s).readSpecLocation).snapshot()
		},
		Served: specSnapshotServed,
	}
}

// The fallback scan must match the catalogue digest captured by this view.
func (r reviewReader) lookupFallback(slug string, source *string, digest [32]byte) (*Spec, error) {
	view := specapi.View{
		Reader:  listedReader(r.files, r.root, r.observeReviewSpecBody),
		Scan:    catalogueScan(r.root, r.files, r.readLocation),
		Changed: ErrGovernanceReadViewChanged,
	}
	return view.Lookup(slug, source, (&specCatalogue{fallback: true, digest: digest}).snapshot())
}

func specScan(s Store) specapi.Scan {
	return catalogueScan(s.Root, s.fsys(), SpecDiscoveryFor(s).readSpecLocation)
}

func catalogueScan(root string, files Files, read specLocationReader) specapi.Scan {
	return func(visit func(Spec)) ([32]byte, error) {
		return scanSpecLocations(root, files, read, treeSpecLocations{}, catalogueInput, visit)
	}
}

// SpecLookup is GetSpec for many slugs of one operation: the catalogue is
// listed once, and each lookup reads only its spec, with the same identity
// and containment checks (spec pose-check-strict-remaining-cost-measured R2;
// batch round 14, N701).
func (s SpecDiscoveryReader) SpecLookup() (func(slug string) (*Spec, error), error) {
	var err error
	s, err = s.prepare()
	if err != nil {
		return nil, err
	}
	if s.reviewView == nil && s.specs == nil {
		s = s.snapshot()
	}
	if s.specs != nil && s.reviewView == nil {
		snapshotCatalogue(s.root, s.files, s.specs, s.readSpecLocation)
	}
	return s.spec, nil
}

func listedReader(files Files, root string, observe func(Spec, *Spec) error) specapi.ListedReader {
	return specapi.ListedReader{
		Files:    files,
		Within:   func(path string) (bool, error) { return artifactPathWithinObserved(files, root, path) },
		Sections: func(dir string) []string { return splitSpecFiles(files, dir) },
		Flat: func(path, slug string, source *string) (*Spec, error) {
			return parseSpecFileSource(files, path, slug, true, source)
		},
		Observe: observe,
	}
}

// specSnapshotServed observes each scan of a memoized listing; tests count
// the specs one operation copies.
var specSnapshotServed = func(n int) {}

// specCatalogueListed observes catalogue parsing; regression tests count CPU
// work separately from read-view byte capture and final audit I/O.
var specCatalogueListed = func(root string) {}

func (s SpecDiscoveryReader) listCapturedSpecs(status, components string, expected *[32]byte) ([]Spec, error) {
	return specapi.ScanList(catalogueScan(s.root, s.files, s.readSpecLocation), status, components, expected, ErrGovernanceReadViewChanged)
}

// splitCommaFilter parses a comma-separated filter into its wanted values. A
// plain value ("draft") behaves exactly as a single-element list; a
// comma-separated value ("draft,in-progress") is split into multiple wanted
// values. Blank entries (from stray commas or surrounding whitespace) are
// dropped. An empty input returns nil, meaning "no filter".
func splitCommaFilter(value string) []string { return specapi.SplitCommaFilter(value) }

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
			return engineEffects().Now().UTC().AddDate(0, 0, -days), nil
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
	return specapi.CaseInsensitiveMatchesAny(value, wanted)
}

// statusMatchesAny reports whether specStatus case-insensitively equals any
// of the wanted values.
func statusMatchesAny(specStatus string, wanted []string) bool {
	return specapi.StatusMatchesAny(specStatus, wanted)
}

// componentsMatchAny reports whether specComponents shares at least one tag,
// case-insensitively, with wanted (OR semantics).
func componentsMatchAny(specComponents []string, wanted []string) bool {
	return specapi.ComponentsMatchAny(specComponents, wanted)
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
	return specapi.ParseSplit(fsys, dir, slug, files, includeBody)
}

func readSplitSpecBody(fsys Files, files []string) (string, error) {
	return specapi.ReadSplitBody(fsys, files)
}

func splitSpecStatus(fsys Files, files []string) string {
	return specapi.SplitStatus(fsys, files)
}

func parseSpecFile(files Files, path, slug string, includeBody bool) (*Spec, error) {
	return parseSpecFileSource(files, path, slug, includeBody, nil)
}

func parseSpecFileSource(files Files, path, slug string, includeBody bool, source *string) (*Spec, error) {
	raw, err := files.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("pose: reading spec: %w", err)
	}
	text := string(raw)
	if source != nil {
		*source = text
	}
	_, checking := files.(*specCatalogueReader)
	return specapi.Parse(text, path, slug, includeBody, checking)
}

func SplitFrontmatter(content string) (map[string]string, string) {
	return specapi.SplitFrontmatter(content)
}
func ReplaceFrontmatterValue(content, key, value string) string {
	return specapi.ReplaceFrontmatterValue(content, key, value)
}
func FrontmatterRepeats(content string, names ...string) []string {
	return specapi.FrontmatterRepeats(content, names...)
}
func CleanFrontmatterValue(v string) string { return specapi.CleanFrontmatterValue(v) }
func cleanValue(v string) string            { return specapi.CleanFrontmatterValue(v) }
func parseInlineList(value string) []string { return specapi.ParseInlineList(value) }
func firstHeading(body string) string       { return specapi.FirstHeading(body) }

type SpecIdentityConflictError = specapi.SpecIdentityConflictError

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
