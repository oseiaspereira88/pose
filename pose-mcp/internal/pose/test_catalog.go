package pose

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// TestCatalog is the set of test names a requirement trace's `test:` refs can
// resolve to (spec pose-trace-test-refs-resolve).
//
// lint-spec used to count trace refs without resolving them, so an invented
// test name passed the gate: pose-abm-design-basis cited
// TestABMDesignBasisDigestStable, which never existed. The catalog reads the
// tracked files, submodules and nested module repositories included, and records what each ecosystem names a
// test: Go test, benchmark, fuzz and example functions and t.Run subtests;
// JavaScript and TypeScript it/test/describe titles; Python test_ functions;
// Rust #[test] functions. A ref that names a tracked file also resolves, and so does a `go test -run`
// pattern that selects at least one Go test.
type TestCatalog struct {
	goTests []string
	names   map[string]bool
	slugs   map[string]bool
	files   map[string]bool
}

var (
	goTestFuncRE  = regexp.MustCompile(`(?m)^func (Test\w*|Benchmark\w+|Fuzz\w+|Example\w*)\(`)
	goSubtestRE   = regexp.MustCompile(`\bt\.Run\(\s*"([^"]+)"`)
	jsTestTitleRE = regexp.MustCompile("\\b(?:it|test|describe)(?:\\.(?:only|skip|each\\([^)]*\\)))?\\(\\s*['\"`]([^'\"`]+)['\"`]")
	pyTestFuncRE  = regexp.MustCompile(`(?m)^\s*(?:async\s+)?def (test_\w+)`)
	rustTestFnRE  = regexp.MustCompile(`#\[(?:tokio::)?test\]\s*(?:#\[[^\]]*\]\s*)*(?:pub\s+)?(?:async\s+)?fn (\w+)`)
	slugSepRE     = regexp.MustCompile(`[^a-z0-9]+`)

	// testCatalogCache is bounded in bytes and metered per root, and an entry is
	// keyed by the root and the digest of the validation matrix and lives for
	// testCatalogTTL: the catalog reads the working tree, so a long-lived server must
	// not serve one built before the tests changed (spec
	// pose-bounded-isolated-graph-caches R3/R6). A short-lived CLI builds it once.
	testCatalogCache = newBoundedCache(32<<20, 16<<20, testCatalogTTL, func(c *TestCatalog) *TestCatalog { return c })
)

const testCatalogTTL = 30 * time.Second

const testCatalogMaxFileBytes = 2 << 20

func testRefSlug(value string) string {
	return strings.Trim(slugSepRE.ReplaceAllString(strings.ToLower(value), "-"), "-")
}

// LoadTestCatalogChecked builds the catalog for root once per process. It returns
// (nil, nil) when Git cannot list the tree, so callers skip resolution rather than
// report every ref as unresolved, and a non-nil error when the cache is overloaded
// or the build was interrupted: the validation is then incomplete, and a gate must
// say so instead of passing every ref. An overloaded cache is retried for a while.
func LoadTestCatalogChecked(root string) (*TestCatalog, error) {
	return loadTestCatalogChecked(root, false)
}

// LoadWorktreeTestCatalogChecked is LoadTestCatalogChecked over the worktree:
// files Git tracks and files it would track (untracked, not ignored), so a
// spec that cites a test written but not yet added resolves while it is
// edited. Gates that judge committed history keep the tracked catalog.
func LoadWorktreeTestCatalogChecked(root string) (*TestCatalog, error) {
	return loadTestCatalogChecked(root, true)
}

func loadTestCatalogChecked(root string, worktree bool) (*TestCatalog, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, nil
	}
	matrix, _ := os.ReadFile(InstancePath(abs, "indexes/validation-matrix.json"))
	sum := sha256.Sum256(matrix)
	key := fmt.Sprintf("%s|%s|%x|%t", engineVersion, abs, sum[:8], worktree)
	// The worktree's untracked files come and go within a process: their
	// names, sizes and times are part of the key, so a test written after a
	// first lint is read by the next.
	if worktree {
		// The nested module repositories' untracked files are in the key
		// too: the builder reads them (batch round 20, lint-reads F1). A
		// listing that failed is no catalog, never an empty listing (F3).
		h := sha256.New()
		dirs := []string{""}
		for _, repo := range nestedModuleRepositories(abs) {
			dirs = append(dirs, repo+"/")
		}
		for _, prefix := range dirs {
			untracked, ok := gitUntrackedFiles(filepath.Join(abs, filepath.FromSlash(prefix)))
			if !ok {
				// In a Git project the worktree catalog a gate reads cannot
				// be skipped: a listing that failed is said (batch round 22,
				// LR3-Unavailable).
				if hasGitMetadata(abs) {
					return nil, fmt.Errorf("pose: the worktree's files could not be listed under %q, so test references were not verified", prefix)
				}
				return nil, nil
			}
			// Tracked membership is in the key too: a test staged after a
			// first read changes the catalog even when the untracked
			// inventory returns to what it was (batch round 23, N41).
			tracked, ok := gitTrackedFiles(filepath.Join(abs, filepath.FromSlash(prefix)))
			if !ok {
				if hasGitMetadata(abs) {
					return nil, fmt.Errorf("pose: the worktree's tracked files could not be listed under %q, so test references were not verified", prefix)
				}
				return nil, nil
			}
			// Their state too: a test added to a tracked file after the
			// first read changes what the builder reads (batch round 24,
			// N501).
			for _, rel := range tracked {
				h.Write([]byte("t\x00" + prefix + rel + "\x00"))
				if info, err := os.Lstat(filepath.Join(abs, filepath.FromSlash(prefix+rel))); err == nil {
					h.Write([]byte(strconv.FormatInt(info.Size(), 10) + "\x00" + strconv.FormatInt(info.ModTime().UnixNano(), 10) + "\x00"))
				}
			}
			for _, rel := range untracked {
				if info, err := os.Lstat(filepath.Join(abs, filepath.FromSlash(prefix+rel))); err == nil {
					h.Write([]byte(prefix + rel))
					h.Write([]byte{0})
					h.Write([]byte(strconv.FormatInt(info.Size(), 10) + "\x00" + strconv.FormatInt(info.ModTime().UnixNano(), 10) + "\x00"))
				}
			}
		}
		key += fmt.Sprintf("|%x", h.Sum(nil)[:8])
	}
	deadline := engineEffects().Now().Add(testCatalogBusyWait)
	var catalog *TestCatalog
	for {
		catalog, err = testCatalogCache.Get(context.Background(), abs, key, 4<<20, func() (*TestCatalog, int64, error) {
			built := buildTestCatalog(abs, worktree)
			if built == nil {
				// Git could not list the tree: that is not an empty catalog, and it is not remembered.
				return nil, 0, errNoTestCatalog
			}
			return built, built.retainedBytes(), nil
		})
		if errors.Is(err, ErrCacheBusy) && engineEffects().Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		break
	}
	if errors.Is(err, errNoTestCatalog) {
		if worktree && hasGitMetadata(abs) {
			return nil, errors.New("pose: the worktree's files could not be listed, so test references were not verified")
		}
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("pose: the test catalog is unavailable, so test references were not verified: %w", err)
	}
	return catalog, nil
}

// LoadTestCatalog is LoadTestCatalogChecked for callers that skip resolution when no
// catalog exists. An overloaded cache is not "no catalog": use the checked form
// wherever a missing catalog would let a ref pass unverified.
func LoadTestCatalog(root string) *TestCatalog {
	catalog, _ := LoadTestCatalogChecked(root)
	return catalog
}

// testCatalogBusyWait is how long a caller waits for room in an overloaded catalog cache.
var testCatalogBusyWait = 30 * time.Second

var errNoTestCatalog = errors.New("pose: the test catalog could not be built")

// retainedBytes estimates the heap the catalog holds. The catalog is immutable once
// built, so the cache hands the same value to every caller.
func (c *TestCatalog) retainedBytes() int64 {
	n := int64(64)
	for _, t := range c.goTests {
		n += int64(len(t)) + 16
	}
	for _, m := range []map[string]bool{c.names, c.slugs, c.files} {
		for k := range m {
			n += int64(len(k)) + 64
		}
	}
	return n
}

func gitTrackedFiles(dir string) ([]string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := RawHistoryGitContext(ctx, dir, "ls-files", "-z", "--recurse-submodules")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := engineEffects().Run(cmd); err != nil {
		return nil, false
	}
	files := []string{}
	for _, rel := range strings.Split(out.String(), "\x00") {
		if rel != "" {
			files = append(files, rel)
		}
	}
	return files, true
}

// gitUntrackedFiles lists the files of dir Git does not track and does not
// ignore. Git refuses --others with --recurse-submodules, so a submodule's
// untracked files are not listed. A failure is reported, never an empty
// list (batch round 20, lint-reads F3).
func gitUntrackedFiles(dir string) ([]string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := RawHistoryGitContext(ctx, dir, "ls-files", "-z", "--others", "--exclude-standard")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := engineEffects().Run(cmd); err != nil {
		return nil, false
	}
	files := []string{}
	for _, rel := range strings.Split(out.String(), "\x00") {
		if rel != "" {
			files = append(files, rel)
		}
	}
	return files, true
}

// nestedModuleRepositories returns, relative to root, the top level of every
// Git repository nested inside root that the validation matrix registers as a
// module. Such a repository is neither tracked nor a submodule of root (Harne8
// keeps graphforge this way), yet its tests are the ones root's checks run.
func nestedModuleRepositories(root string) []string {
	raw, err := os.ReadFile(InstancePath(root, "indexes/validation-matrix.json"))
	if err != nil {
		return nil
	}
	var matrix struct {
		ModuleOverrides map[string]json.RawMessage `json:"moduleOverrides"`
	}
	if json.Unmarshal(raw, &matrix) != nil {
		return nil
	}
	seen := map[string]bool{}
	nested := []string{}
	for module := range matrix.ModuleOverrides {
		dir := filepath.Join(root, filepath.FromSlash(module))
		out, err := engineEffects().Output(RawHistoryGit(dir, "rev-parse", "--show-toplevel"))
		if err != nil {
			continue
		}
		top := strings.TrimSpace(string(out))
		rel, err := filepath.Rel(root, top)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || seen[rel] {
			continue
		}
		seen[rel] = true
		nested = append(nested, filepath.ToSlash(rel))
	}
	sort.Strings(nested)
	return nested
}

func buildTestCatalog(root string, worktree bool) *TestCatalog {
	files, ok := gitTrackedFiles(root)
	if !ok {
		return nil
	}
	if worktree {
		untracked, ok := gitUntrackedFiles(root)
		if !ok {
			return nil
		}
		files = append(files, untracked...)
	}
	for _, repo := range nestedModuleRepositories(root) {
		inner, ok := gitTrackedFiles(filepath.Join(root, filepath.FromSlash(repo)))
		if !ok {
			// The worktree catalog is whole or none: a registered nested
			// repository whose files cannot be listed is no partial result
			// (batch round 23, N42).
			if worktree {
				return nil
			}
			continue
		}
		if worktree {
			untracked, ok := gitUntrackedFiles(filepath.Join(root, filepath.FromSlash(repo)))
			if !ok {
				return nil
			}
			inner = append(inner, untracked...)
		}
		for _, rel := range inner {
			files = append(files, repo+"/"+rel)
		}
	}
	catalog := &TestCatalog{names: map[string]bool{}, slugs: map[string]bool{}, files: map[string]bool{}}
	for _, rel := range files {
		catalog.files[rel] = true
		pattern := testFilePattern(rel)
		if pattern == nil {
			continue
		}
		path := filepath.Join(root, filepath.FromSlash(rel))
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > testCatalogMaxFileBytes {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		text := string(raw)
		for _, re := range pattern {
			for _, match := range re.FindAllStringSubmatch(text, -1) {
				// A name is a substring of the file text: cloned, it does not keep
				// the whole file alive in the cache.
				name := strings.Clone(match[1])
				catalog.add(name)
				if re == goTestFuncRE {
					catalog.goTests = append(catalog.goTests, name)
				}
			}
		}
	}
	return catalog
}

// testFilePattern returns the expressions that name tests in rel, or nil when
// rel is not a test file.
func testFilePattern(rel string) []*regexp.Regexp {
	base := strings.ToLower(filepath.Base(rel))
	switch {
	case strings.HasSuffix(base, "_test.go"):
		return []*regexp.Regexp{goTestFuncRE, goSubtestRE}
	case strings.HasSuffix(base, ".rs"):
		return []*regexp.Regexp{rustTestFnRE}
	case strings.HasSuffix(base, ".py") && (strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py")):
		return []*regexp.Regexp{pyTestFuncRE}
	}
	for _, ext := range []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts"} {
		if !strings.HasSuffix(base, ext) {
			continue
		}
		stem := strings.TrimSuffix(base, ext)
		if strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec") || strings.Contains("/"+rel, "/test/") || strings.Contains("/"+rel, "/tests/") || strings.Contains("/"+rel, "/e2e/") {
			return []*regexp.Regexp{jsTestTitleRE}
		}
	}
	return nil
}

func (c *TestCatalog) add(name string) {
	// Cloned after trimming: a trimmed title is a substring of its padded original.
	name = strings.Clone(strings.TrimSpace(name))
	if name == "" {
		return
	}
	c.names[name] = true
	if slug := testRefSlug(name); slug != "" {
		c.slugs[slug] = true
	}
}

// Resolves reports whether ref, the part after `test:`, names a known test or
// a tracked file. A Go subtest path resolves through its top-level test, and a
// JavaScript title may be cited in slug form.
func (c *TestCatalog) Resolves(ref string) bool {
	ref = strings.TrimRight(strings.TrimSpace(ref), ".`'\"")
	if ref == "" {
		return false
	}
	if c.names[ref] || c.files[strings.TrimPrefix(ref, "./")] {
		return true
	}
	if head, _, ok := strings.Cut(ref, "/"); ok && c.names[head] && strings.HasPrefix(head, "Test") {
		return true
	}
	if c.slugs[testRefSlug(ref)] {
		return true
	}
	// A trace often cites the -run pattern its check uses. It resolves when
	// `go test -run <ref>` would select a test, the way the check itself runs.
	if pattern, err := regexp.Compile(strings.SplitN(ref, "/", 2)[0]); err == nil {
		for _, name := range c.goTests {
			if pattern.MatchString(name) {
				return true
			}
		}
	}
	return false
}

// UnresolvedTestRefs returns, in trace order, the `test:` refs of trace that
// resolve to nothing in catalog.
func UnresolvedTestRefs(trace RequirementTrace, catalog *TestCatalog) []string {
	if catalog == nil {
		return nil
	}
	unresolved := []string{}
	seen := map[string]bool{}
	for _, requirement := range trace.Requirements {
		if requirement.Entry == nil {
			continue
		}
		for _, ref := range requirement.Entry.Refs {
			name, ok := strings.CutPrefix(ref, "test:")
			if !ok || seen[name] || catalog.Resolves(name) {
				continue
			}
			seen[name] = true
			unresolved = append(unresolved, requirement.ID+" test:"+name)
		}
	}
	return unresolved
}
