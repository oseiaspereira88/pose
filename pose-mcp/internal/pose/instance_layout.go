package pose

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

const deliveryPolicyRecord = instancePrefix + "policy/delivery.json"

// The instance layout resolver gives every reader and writer the path of an
// instance artifact for the layout the instance declares (ADR
// instance-layout-by-purpose; spec pose-instance-path-resolver). Callers name
// the artifact by its layout-1 path under .pose/ ("specs",
// "review-attestations/rva-x.json", "indexes/validation-matrix.json"); the
// resolver returns where that artifact lives in the instance's layout.

// Layout versions the engine knows.
const (
	LayoutVersion1      = 1
	LayoutVersion2      = 2
	LatestLayoutVersion = LayoutVersion2
)

// layoutV2Map maps a layout-1 path under .pose/ (a directory or a file) to
// its layout-2 path. The longest matching prefix wins; a path that matches
// nothing stays where it is.
var layoutV2Map = map[string]string{
	"specs":                          "project/specs",
	"roadmaps":                       "project/roadmaps",
	"adr":                            "project/adr",
	"capabilities":                   "project/capabilities",
	"changelogs":                     "project/changelogs",
	"assessments":                    "project/assessments",
	"archive":                        "project/archive",
	"relocations":                    "project/relocations",
	"policy":                         "governance/policy",
	"rules":                          "governance/rules",
	"workflows":                      "governance/workflows",
	"templates":                      "governance/templates",
	"review-profiles":                "governance/review-profiles",
	"docs.json":                      "governance/docs.json",
	"audit-redaction.yaml":           "governance/audit-redaction.yaml",
	"indexes/validation-matrix.json": "governance/validation-matrix.json",
	"indexes/module-metadata.json":   "governance/module-metadata.json",
	"indexes/extensions.lock.json":   "governance/extensions.lock.json",
	"starts":                         "execution/starts",
	"actions":                        "execution/actions",
	"investigations":                 "execution/investigations",
	"transfers":                      "execution/transfers",
	"closeout-plans":                 "execution/closeout-plans",
	"review-attempts":                "execution/review-attempts",
	"review-continuations":           "execution/review-continuations",
	"delegate-runs":                  "execution/delegate-runs",
	"review-bundles":                 "evidence/review-bundles",
	"review-attestations":            "evidence/review-attestations",
	"review-conclusions":             "evidence/review-conclusions",
	"review-runs":                    "evidence/review-runs",
	"review-run-ledger":              "evidence/review-run-ledger",
	"review-run-proofs":              "evidence/review-run-proofs",
	"review-attribution-supplements": "evidence/review-attribution-supplements",
	"review-ledgers":                 "evidence/review-ledgers",
	"reviews":                        "evidence/reviews",
	"review-closeouts":               "evidence/review-closeouts",
	"review-triage":                  "evidence/review-triage",
	"adjudications":                  "evidence/adjudications",
	"events":                         "evidence/events",
	"parity":                         "evidence/parity",
	"docs-review.jsonl":              "evidence/docs-review.jsonl",
	"releases":                       "delivery/releases",
	"public":                         "delivery/public",
	"reports":                        "knowledge/reports",
	"feedback":                       "knowledge/feedback",
	"contributions":                  "knowledge/contributions",
	"state":                          "knowledge/state",
	"indexes":                        "index",
	"results":                        "delivery/results",
	"bin":                            "cache/bin",
	"cache":                          "cache",
}

var layoutVersions sync.Map // cleaned root -> layoutVersionMemo

// layoutVersionMemo is a root's declared version with the identity of the
// file it was read from: a migration in another process changes the file, and
// the next read sees it (batch review P6).
type layoutVersionMemo struct {
	version int
	digest  [32]byte
	exists  bool
	checked time.Time
	// pinned is a version an admission read fresh: it holds until the next
	// admission of the root, so an operation reads one path family
	// throughout (batch round 16 of pose-instance-path-resolver, P2-N1).
	pinned bool
	// readErr is why the declaration could not be read, kept for the
	// admission's diagnostic (batch round 28, Resolver11DeclarationReadReason).
	readErr error
}

// layoutVersionInvalid is a declaration that is not a positive integer the
// engine can hold: CheckInstanceLayoutVersion refuses it.
const layoutVersionInvalid = -1

// layoutVersionUnsupported stands for a declared version past what the engine
// can represent: still a version, newer than any this engine knows.
const layoutVersionUnsupported = 1 << 20

// InstanceLayoutVersion returns the layout version root declares in
// .pose/project.json: 1 when the file or the field is absent, the declared
// version otherwise, layoutVersionInvalid when the declaration cannot be read
// or is not a single positive integer (batch review P2; round 3,
// layout-declaration-fails-open). The remembered version is checked against
// the file's bytes, not its size and time, at most every 250 ms (round 3,
// layout-version-stale).
func InstanceLayoutVersion(root string) int {
	key := filepath.Clean(root)
	path := filepath.Join(root, ".pose", "project.json")
	if v, ok := layoutVersions.Load(key); ok {
		memo := v.(layoutVersionMemo)
		if memo.pinned || time.Since(memo.checked) < 250*time.Millisecond {
			return memo.version
		}
	}
	memo := layoutVersionMemo{version: LayoutVersion1, checked: engineEffects().Now()}
	raw, err := readLayoutDeclaration(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		memo.version, memo.exists = layoutVersionInvalid, true
	default:
		memo.exists, memo.digest = true, sha256.Sum256(raw)
		if v, ok := layoutVersions.Load(key); ok {
			if prior := v.(layoutVersionMemo); prior.exists && prior.digest == memo.digest {
				prior.checked = memo.checked
				return storeUnpinnedLayoutVersion(key, prior)
			}
		}
		memo.version = parseLayoutVersion(raw)
	}
	return storeUnpinnedLayoutVersion(key, memo)
}

// layoutVersionsMu orders the writes of the remembered versions: a refresh
// or a reference never replaces a pin an admission stored after it loaded
// the memo (batch round 30, Pin13).
var layoutVersionsMu sync.Mutex

// storeUnpinnedLayoutVersion remembers memo for key unless an admission
// pinned the root meanwhile, and returns the version now remembered.
func storeUnpinnedLayoutVersion(key string, memo layoutVersionMemo) int {
	layoutVersionsMu.Lock()
	defer layoutVersionsMu.Unlock()
	if v, ok := layoutVersions.Load(key); ok && v.(layoutVersionMemo).pinned {
		return v.(layoutVersionMemo).version
	}
	layoutVersions.Store(key, memo)
	return memo.version
}

// readLayoutDeclaration reads the project file, a regular file of bounded
// size.
func readLayoutDeclaration(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("pose: .pose/project.json is not a regular file")
	}
	return ReadRegularFileBounded(path, info, 1<<20)
}

// parseLayoutVersion reads layout_version from a project file: absent is 1,
// a positive integer is itself (a number past the engine's range is a newer
// version), anything else, including a document that is not one object or
// names a key twice, is invalid.
func parseLayoutVersion(raw []byte) int {
	if _, found := settingapi.FindDuplicateJSONKey(raw); found {
		return layoutVersionInvalid
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(raw, &doc) != nil || doc == nil {
		return layoutVersionInvalid
	}
	value, ok := doc["layout_version"]
	if !ok {
		return LayoutVersion1
	}
	text := strings.TrimSpace(string(value))
	if text == "" || strings.ContainsAny(text, ".eE+-\"") {
		return layoutVersionInvalid
	}
	n, err := strconv.ParseUint(text, 10, 64)
	if err != nil {
		if errors.Is(err, strconv.ErrRange) {
			return layoutVersionUnsupported
		}
		return layoutVersionInvalid
	}
	if n == 0 {
		return layoutVersionInvalid
	}
	if n > layoutVersionUnsupported {
		return layoutVersionUnsupported
	}
	return int(n)
}

// ForgetInstanceLayoutVersion drops the remembered version of root, for the
// migrator after it publishes a new one.
func ForgetInstanceLayoutVersion(root string) {
	layoutVersions.Delete(filepath.Clean(root))
}

// freshLayoutVersion reads root's declaration as it is now, without
// touching the remembered version.
func freshLayoutVersion(root string) layoutVersionMemo {
	memo := layoutVersionMemo{version: LayoutVersion1, checked: engineEffects().Now()}
	raw, err := readLayoutDeclaration(filepath.Join(root, ".pose", "project.json"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		memo.version, memo.exists, memo.readErr = layoutVersionInvalid, true, err
	default:
		memo.exists, memo.digest = true, sha256.Sum256(raw)
		memo.version = parseLayoutVersion(raw)
	}
	return memo
}

// CheckInstanceLayoutVersion refuses a layout this engine does not know.
func CheckInstanceLayoutVersion(root string) error {
	// Admission reads the declaration as it is now, never a remembered one,
	// and pins what it admitted for the operation (P2-N1). A refused
	// declaration replaces nothing: an operation already admitted keeps the
	// layout it was admitted with (batch round 26, Round9AdmissionLifetime).
	memo := freshLayoutVersion(root)
	if err := memo.supported(); err != nil {
		return err
	}
	memo.pinned = true
	layoutVersionsMu.Lock()
	layoutVersions.Store(filepath.Clean(root), memo)
	layoutVersionsMu.Unlock()
	return nil
}

// CheckReferencedInstanceLayoutVersion is the admission of a root an
// operation reads without selecting it, such as a federated reference: the
// declaration is read fresh and refused the same way, without pinning the
// root, which its own operations admit (batch round 16 of
// pose-instance-path-resolver, P2-N5).
func CheckReferencedInstanceLayoutVersion(root string) error {
	// Read fresh for this operation even where another admitted the root:
	// an earlier admission does not answer for this one (batch round 26,
	// Round9ReferencedAdmission). A pinned memo is left alone. An unpinned
	// one takes the fresh result, so the reads that follow the reference
	// resolve through the layout it admitted, not a cached one (round 28,
	// Resolver11FreshReferenceResult).
	memo := freshLayoutVersion(root)
	if err := memo.supported(); err != nil {
		return err
	}
	storeUnpinnedLayoutVersion(filepath.Clean(root), memo)
	return nil
}

// supported is layoutVersionSupported, with the read error of a declaration
// that could not be read in place of the invalid-integer message.
//
// The read error names no filesystem path: the refusal reaches MCP clients,
// which never see a root's absolute path (batch round 30, Root13).
func (m layoutVersionMemo) supported() error {
	if m.readErr != nil {
		cause := m.readErr
		var pathErr *fs.PathError
		if errors.As(cause, &pathErr) {
			cause = pathErr.Err
		}
		return fmt.Errorf("%w: .pose/project.json cannot be read to establish its layout version: %v", ErrInstanceLayoutInvalid, cause)
	}
	return layoutVersionSupported(m.version)
}

// The two kinds of layout refusal: a declaration this engine cannot read,
// which updating the engine does not repair, and a version newer than the
// engine knows, which it does (batch round 30, Advice13).
var (
	ErrInstanceLayoutInvalid = errors.New("pose: the instance's layout declaration is invalid")
	ErrInstanceLayoutNewer   = errors.New("pose: the instance's layout is newer than this engine")
)

func layoutVersionSupported(v int) error {
	if v == layoutVersionInvalid {
		return fmt.Errorf("%w: .pose/project.json declares a layout_version that is not a supported positive integer; correct the declaration", ErrInstanceLayoutInvalid)
	}
	if v >= layoutVersionUnsupported {
		return fmt.Errorf("%w: this instance declares a layout version past this engine's range, and this engine knows up to %d; update the engine (pose update)", ErrInstanceLayoutNewer, LatestLayoutVersion)
	}
	if v > LatestLayoutVersion {
		return fmt.Errorf("%w: this instance uses layout version %d and this engine knows up to %d; update the engine (pose update)", ErrInstanceLayoutNewer, v, LatestLayoutVersion)
	}
	return nil
}

// CitedPosePathRE finds a path under .pose/ that a document cites, at the
// start of a line or after a space, quote, backtick or bracket (spec
// pose-instance-layout-switch R5).
var CitedPosePathRE = regexp.MustCompile(`(?:^|[\s\x60"'(<])(\.pose/[A-Za-z0-9_./-]*)`)

// CitedPosePathInLayout judges a .pose/ path a document cites against
// root's layout (spec pose-instance-layout-switch R5). want is the spelling
// root's layout keeps it at; stale is true when the citation spells it in
// layout 1 in a layout-2 instance, where that path holds only a barrier
// file. A path outside .pose/, or any path of a layout-1 instance, is
// returned as cited.
func CitedPosePathInLayout(root, ref string) (want string, stale bool) {
	ref = strings.TrimRight(filepath.ToSlash(ref), "/")
	if !strings.HasPrefix(ref, ".pose/") || InstanceLayoutVersion(root) < LayoutVersion2 {
		return ref, false
	}
	want = SpellInLayout(ref, LayoutVersion2)
	return want, want != ref
}

// InstanceReadmeRel is the instance's README, at the root of .pose/ in
// every layout: it teaches the families and the common routes (spec
// pose-instance-layout-switch R4).
const InstanceReadmeRel = ".pose/README.md"

// InstanceRel returns the project-relative path of a layout-1 artifact path
// under .pose/ in root's layout, with forward slashes.
func InstanceRel(root, v1 string) string {
	// A trailing slash names a directory prefix and is kept.
	slash := ""
	if strings.HasSuffix(v1, "/") {
		slash = "/"
	}
	v1 = strings.TrimPrefix(path.Clean(filepath.ToSlash(v1)), ".pose/")
	if InstanceLayoutVersion(root) < LayoutVersion2 {
		return ".pose/" + v1 + slash
	}
	return ".pose/" + mapLayoutV2(v1) + slash
}

// instancePrefix and legacyInstancePath are for recorded names, not live
// filesystem access. A sealed record retains its original spelling.
const instancePrefix = ".pose/"

func legacyInstancePath(parts ...string) string { return instancePrefix + strings.Join(parts, "/") }

// KeyedEvidenceRoot is where layout 2 keeps review evidence keyed by scope
// and bundle (spec pose-evidence-ledgers-keyed-by-scope; ADR
// instance-layout-by-purpose, section 3).
const KeyedEvidenceRoot = ".pose/evidence"

// InstanceSpellings is every spelling a layout-1 path under .pose/ has had:
// its own and its layout-2 one, deduplicated.
func InstanceSpellings(v1 string) []string {
	v1 = strings.TrimPrefix(path.Clean(filepath.ToSlash(v1)), ".pose/")
	out := []string{legacyInstancePath(v1)}
	if v2 := ".pose/" + mapLayoutV2(v1); v2 != out[0] {
		out = append(out, v2)
	}
	return out
}

// InstancePath is InstanceRel joined to root.
func InstancePath(root, v1 string) string {
	return filepath.Join(root, filepath.FromSlash(InstanceRel(root, v1)))
}

// instanceRelsOfEveryLayout names where each layout keeps v1. A past revision
// can predate the migration of the instance, so the layout of today does not
// say where its files are.
func instanceRelsOfEveryLayout(v1 string) []string {
	return []string{".pose/" + v1, ".pose/" + mapLayoutV2(v1)}
}

func mapLayoutV2(v1 string) string {
	best := ""
	for from := range layoutV2Map {
		if (v1 == from || strings.HasPrefix(v1, from+"/")) && len(from) > len(best) {
			best = from
		}
	}
	if best == "" {
		return v1
	}
	return layoutV2Map[best] + strings.TrimPrefix(v1, best)
}

// EnsureInstanceCache creates the instance's cache directory, untracked by
// Git through its own ".gitignore" holding "*", and returns it. Nothing in it
// is authority: deleting it only costs recomputation (spec
// pose-instance-cache-family).
func EnsureInstanceCache(root string) (string, error) {
	dir, cache, err := OpenInstanceCache(root)
	if err != nil {
		return "", err
	}
	cache.Close()
	return dir, nil
}

// OpenInstanceCache prepares the instance cache as EnsureInstanceCache does
// and returns the handle its checks were made with, still open: a caller
// that writes in the cache uses the same directory its initialization
// checked (batch round 23, IO4Cache).
func OpenInstanceCache(root string) (dir string, handle *os.Root, err error) {
	dir = InstancePath(root, "cache")
	rel := InstanceRel(root, "cache")
	// The project root is the trust boundary, checked before anything is
	// created: no component of the cache's path, .pose itself included, may
	// be a link that leads elsewhere (batch review F2; round 3,
	// cache-root-ownership).
	instanceDir := filepath.Dir(InstancePath(root, "project.json"))
	if info, err := os.Lstat(instanceDir); err == nil && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
		return "", nil, fmt.Errorf("pose: the instance directory is not a directory of the project")
	}
	// Created and then used through the handle each component was checked
	// with, never by pathname (spec pose-instance-io-is-bound-to-the-checked-
	// object R1; batch round 20, IO-N1).
	cache, err := OpenInstanceDir(root, rel, true)
	if err != nil {
		return "", nil, fmt.Errorf("pose: the instance cache is not a directory of the project: %w", err)
	}
	defer func() {
		if err != nil {
			cache.Close()
			handle = nil
		}
	}()
	if err := ValidateArtifactPathIn(NativeFiles(), root, rel, true); err != nil {
		return "", nil, fmt.Errorf("pose: the instance cache is not inside the project: %w", err)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", nil, fmt.Errorf("pose: the instance cache %s is not a directory of the instance", dir)
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", nil, err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", nil, err
	}
	if r, err := filepath.Rel(realRoot, resolved); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", nil, fmt.Errorf("pose: the instance cache %s resolves outside the project", dir)
	}
	// The ignore rule is the engine's own file with the exact rule "*": any
	// other content, a negation or a literal pattern included, is replaced
	// whole; it is read only as a bounded regular file (batch review F1;
	// round 3, cache-ignore-incomplete, cache-ignore-unbounded-read).
	if afterInstanceCacheChecked != nil {
		afterInstanceCacheChecked(dir)
	}
	// An ignore rule does not untrack what Git already tracks: a cache with
	// tracked entries is refused with the way out, never used as if it were
	// outside Git (batch round 20, CacheTracked).
	// A project outside Git has nothing tracked; a Git project whose index
	// cannot be listed is refused, not taken as untracked (batch round 21,
	// Cache6TrackingError).
	if hasGitMetadata(root) {
		tracked, err := gitTracksAny(root, rel)
		if err != nil {
			return "", nil, fmt.Errorf("pose: whether Git tracks files in the instance cache %s cannot be established (git ls-files: %v); repair the repository's index, then run again", rel, err)
		}
		if tracked {
			return "", nil, fmt.Errorf("pose: Git tracks files in the instance cache %s; untrack them with git rm -r --cached -- %s", rel, rel)
		}
	}
	raw, existing, exists, err := ReadRegularIn(cache, ".gitignore", int64(len(cacheIgnoreRule)))
	expect := PublishExpectation{}
	switch {
	case exists && err == nil && string(raw) == cacheIgnoreRule:
		return dir, cache, nil
	case exists && errors.Is(err, ErrInstanceFileChanged):
		// A file that changed while it was opened is not other content to
		// replace (batch round 30, IO11Ignore).
		return "", nil, fmt.Errorf("pose: the instance cache's ignore rule changed while it was read; run again: %w", err)
	case exists && existing != nil && !existing.Mode().IsRegular():
		return "", nil, fmt.Errorf("pose: the instance cache's ignore rule is not a regular file")
	case exists && existing == nil && err != nil:
		return "", nil, fmt.Errorf("pose: the instance cache's ignore rule cannot be inspected: %w", err)
	case !exists:
		expect = ExpectBytes(nil, false)
	case err == nil:
		expect = ExpectBytes(raw, true)
	}
	if err := PublishInExpecting(cache, ".gitignore", []byte(cacheIgnoreRule), 0o644, expect); err != nil {
		return "", nil, err
	}
	return dir, cache, nil
}

// afterInstanceCacheChecked lets a test replace the cache directory after
// its checks and before its ignore rule is written.
var afterInstanceCacheChecked func(dir string)

// cacheIgnoreRule is the whole content of the cache's ignore file.
const cacheIgnoreRule = "*\n"

// cacheIgnoresEverything reports whether an ignore file is the engine's rule.
// gitTrackingProbeTimeout bounds the yes-or-no tracking probe.
const gitTrackingProbeTimeout = 30 * time.Second

// gitTracksAny reports whether Git tracks any file under rel. Only the first
// byte of the listing is read, and the probe is bounded in time: a large
// tracked cache is not buffered, and a stalled Git does not block the caller
// (batch round 28, Cache13TrackingBound).
func gitTracksAny(root, rel string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTrackingProbeTimeout)
	defer cancel()
	cmd := RawHistoryGitContext(ctx, root, "ls-files", "-z", "--", rel)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return false, err
	}
	if err := engineEffects().Start(cmd); err != nil {
		return false, err
	}
	var first [1]byte
	n, _ := io.ReadFull(stdout, first[:])
	if n > 0 {
		// Something is tracked: the rest of the listing is not wanted.
		cancel()
		_ = engineEffects().Wait(cmd)
		return true, nil
	}
	if err := engineEffects().Wait(cmd); err != nil {
		return false, err
	}
	return false, nil
}

func cacheIgnoresEverything(raw []byte) bool {
	return string(raw) == cacheIgnoreRule
}

// LayoutV1Path maps a project-relative layout-2 path back to the layout-1
// path it came from; any other path is returned as it is. Tables that name
// layout-1 paths (the review-subject classes) classify both layouts with it.
func LayoutV1Path(p string) string {
	if !strings.HasPrefix(p, ".pose/") {
		return p
	}
	rest := strings.TrimPrefix(p, ".pose/")
	bestFrom, bestTo := "", ""
	for from, to := range layoutV2Map {
		if from == to {
			continue
		}
		if (rest == to || strings.HasPrefix(rest, to+"/")) && len(to) > len(bestTo) {
			bestFrom, bestTo = from, to
		}
	}
	if bestTo == "" {
		return p
	}
	return ".pose/" + bestFrom + strings.TrimPrefix(rest, bestTo)
}

// ResolveInstanceRef resolves a project-relative path read from data (a
// spec's artifacts and delivery targets, the task map): a ".pose/" path is
// written in the layout-1 vocabulary and is resolved for root's layout;
// any other path is returned as it is.
func ResolveInstanceRef(root, rel string) string {
	clean := path.Clean(filepath.ToSlash(rel))
	if clean == ".pose" || !strings.HasPrefix(clean, ".pose/") {
		return rel
	}
	// A layout-1 instance keeps every explicit path as written (batch review
	// P9).
	if InstanceLayoutVersion(root) < LayoutVersion2 {
		return rel
	}
	return InstanceRel(root, LayoutV1Path(clean))
}

// layoutPath maps a filesystem path under an instance's .pose/ written in the
// layout-1 vocabulary to where the instance's layout keeps it. Native reads
// and writes go through it, so a reader that still spells a layout-1 path
// works on a layout-2 instance; on a layout-1 instance, and for any other
// path, it returns the path unchanged (spec pose-instance-path-resolver).
func layoutPath(name string) string {
	slash := filepath.ToSlash(name)
	root, rest := "", ""
	switch {
	case strings.HasPrefix(slash, ".pose/"):
		root, rest = ".", strings.TrimPrefix(slash, ".pose/")
	default:
		// The innermost instance governs the path: a checkout below another
		// instance's .pose/ keeps its own layout (batch round 14,
		// native-layout-uses-outer-root).
		i := strings.LastIndex(slash, "/.pose/")
		if i < 0 {
			return name
		}
		root, rest = volumeAwareRoot(slash[:i], filepath.VolumeName), slash[i+len("/.pose/"):]
	}
	if InstanceLayoutVersion(filepath.FromSlash(root)) < LayoutVersion2 {
		return name
	}
	// Either spelling lands on the canonical layout-2 path: a caller that
	// resolved a directory ("indexes" -> "index") and appended a file the map
	// sends elsewhere ("validation-matrix.json" -> governance/) is corrected
	// here too.
	mapped := mapLayoutV2(strings.TrimPrefix(LayoutV1Path(".pose/"+rest), ".pose/"))
	if mapped == rest {
		return name
	}
	return filepath.FromSlash(strings.TrimSuffix(root, "/") + "/.pose/" + mapped)
}

// volumeAwareRoot is the instance root left of "/.pose/": the filesystem
// root for an empty one, and a volume's root, not the drive-relative bare
// volume ("C:"), for an instance at a drive's root (batch round 16 of
// pose-instance-path-resolver, P2-N11).
func volumeAwareRoot(root string, volumeName func(string) string) string {
	if root == "" {
		return "/"
	}
	if vol := volumeName(filepath.FromSlash(root)); vol != "" && filepath.ToSlash(vol) == root {
		return root + "/"
	}
	return root
}

// layoutDeclarationRel is the project file that declares the layout; it
// stays at the root of .pose/ in every layout.
const layoutDeclarationRel = ".pose/project.json"

// SpellInLayout is a .pose/ path spelled in the given layout version, for a
// tree whose own declaration names that version (a historical commit);
// any other path is returned as it is.
func SpellInLayout(p string, version int) string {
	v1 := LayoutV1Path(filepath.ToSlash(p))
	if !strings.HasPrefix(v1, ".pose/") || version < LayoutVersion2 {
		return v1
	}
	return ".pose/" + mapLayoutV2(strings.TrimPrefix(v1, ".pose/"))
}

// OtherLayoutSpelling returns the path a .pose/ artifact has in the other
// layout: the layout-2 spelling of a layout-1 path, or the layout-1 spelling
// of a layout-2 path; any other path is returned as it is. Readers of a
// historical tree use it, since the tree keeps the layout it was committed in.
func OtherLayoutSpelling(p string) string {
	slash := filepath.ToSlash(p)
	if !strings.HasPrefix(slash, ".pose/") {
		return p
	}
	if v1 := LayoutV1Path(slash); v1 != slash {
		return v1
	}
	rest := strings.TrimPrefix(slash, ".pose/")
	if mapped := mapLayoutV2(rest); mapped != rest {
		return ".pose/" + mapped
	}
	return p
}

// LayoutV1Names lists the layout-1 entries under .pose/ that layout 2 keeps
// elsewhere, sorted: what a layout-2 instance never holds at its old path.
func LayoutV1Names() []string {
	names := make([]string, 0, len(layoutV2Map))
	for name, to := range layoutV2Map {
		// An entry both layouts keep at one path, the shared cache, is no
		// layout-1 leftover (batch round 28, Scaffold11SharedCache).
		if name == to {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// LayoutV1Name is LayoutV1Path without the instance prefix: the name a
// layout-1 instance gives the path inside .pose/.
func LayoutV1Name(p string) string {
	return strings.TrimPrefix(LayoutV1Path(p), ".pose/")
}
