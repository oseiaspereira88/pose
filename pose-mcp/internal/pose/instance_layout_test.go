package pose

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestInstancePathsFollowTheDeclaredLayout(t *testing.T) {
	v1 := t.TempDir()
	if got := InstanceRel(v1, "review-attestations/rva-x.json"); got != ".pose/review-attestations/rva-x.json" {
		t.Fatalf("layout 1: %s", got)
	}
	v2 := t.TempDir()
	os.MkdirAll(filepath.Join(v2, ".pose"), 0o755)
	os.WriteFile(filepath.Join(v2, ".pose", "project.json"), []byte(`{"layout_version":2}`), 0o644)
	for v1path, want := range map[string]string{
		"results/report.json":            ".pose/delivery/results/report.json",
		"review-attestations/rva-x.json": ".pose/evidence/review-attestations/rva-x.json",
		"specs":                          ".pose/project/specs",
		"indexes/validation-matrix.json": ".pose/governance/validation-matrix.json",
		"indexes/spec-graph.json":        ".pose/index/spec-graph.json",
		"indexes/generations/g1":         ".pose/index/generations/g1",
		".pose/policy/review.json":       ".pose/governance/policy/review.json",
		"project.json":                   ".pose/project.json",
		"schema-version":                 ".pose/schema-version",
	} {
		if got := InstanceRel(v2, v1path); got != want {
			t.Fatalf("layout 2 %s: %s, want %s", v1path, got, want)
		}
	}
	v9 := t.TempDir()
	os.MkdirAll(filepath.Join(v9, ".pose"), 0o755)
	os.WriteFile(filepath.Join(v9, ".pose", "project.json"), []byte(`{"layout_version":9}`), 0o644)
	if err := CheckInstanceLayoutVersion(v9); err == nil || !strings.Contains(err.Error(), "pose update") {
		t.Fatalf("an unknown layout was accepted: %v", err)
	}
	if err := CheckInstanceLayoutVersion(v2); err != nil {
		t.Fatal(err)
	}
}

// Spec pose-instance-path-resolver R1: paths under .pose/ are spelled in
// the resolver, not in callers. The count of literals per file may only
// shrink; UPDATE_POSE_PATH_BASELINE=1 records a smaller baseline.
func TestPosePathLiteralsOnlyShrink(t *testing.T) {
	moduleRoot, _ := filepath.Abs("../..")
	// Parsed string literals, interpreted or raw, whose value names .pose or
	// a path under it in any equivalent spelling; comments do not count
	// (batch review P7; round 3, literal-ratchet-misses-paths).
	counts := map[string]int{}
	for _, dir := range []string{"internal", "cmd"} {
		if err := filepath.WalkDir(filepath.Join(moduleRoot, dir), func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(moduleRoot, p)
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				if strings.Contains(rel, "scaffold/dist") || strings.HasSuffix(rel, "testdata") {
					return filepath.SkipDir
				}
				return nil
			}
			// Only the resolver itself spells the paths; every other file,
			// the migrator and the subject classes included, is counted and
			// may only shrink (batch round 23, Resolver6Ratchet).
			if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") || rel == "internal/pose/instance_layout.go" {
				return nil
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if n := posePathLiteralCount(t, rel, raw); n > 0 {
				counts[rel] = n
			}
			return nil
		}); err != nil {
			// An incomplete scan proves nothing (batch review P7).
			t.Fatal(err)
		}
	}
	// The demo's Python layout reader is a declared artifact of the
	// resolver spec: its literals are counted too (batch round 26,
	// Round9LiteralCoverage).
	pyReaders, err := filepath.Glob(filepath.Join(moduleRoot, "..", "examples", "demo", "*.py"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pyReaders {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		_ = raw
		if n := pythonPosePathLiteralCount(t, p); n > 0 {
			counts["../examples/demo/"+filepath.Base(p)] = n
		}
	}
	baselinePath := filepath.Join("testdata", "pose_path_literals.json")
	raw, err := os.ReadFile(baselinePath)
	if err != nil {
		t.Fatal(err)
	}
	baseline := map[string]int{}
	if err := json.Unmarshal(raw, &baseline); err != nil {
		t.Fatal(err)
	}
	// The baseline only shrinks: a growth fails whether or not the update is
	// asked, and a file that shrank must lower the baseline, so a deletion
	// leaves no headroom for a new literal (batch round 14,
	// literal-ratchet-can-increase).
	var grew, shrank []string
	total, baseTotal := 0, 0
	for file, n := range counts {
		total += n
		if n > baseline[file] {
			grew = append(grew, file)
		}
	}
	for file, n := range baseline {
		baseTotal += n
		if counts[file] < n {
			shrank = append(shrank, file)
		}
	}
	sort.Strings(grew)
	sort.Strings(shrank)
	if len(grew) > 0 {
		t.Fatalf("paths under .pose/ spelled outside the instance layout resolver grew in: %s; use InstanceRel or InstancePath", strings.Join(grew, ", "))
	}
	if len(shrank) > 0 {
		if os.Getenv("UPDATE_POSE_PATH_BASELINE") == "" {
			t.Fatalf("literals went down in %s; lower the baseline with UPDATE_POSE_PATH_BASELINE=1, so the freed count cannot be spent again", strings.Join(shrank, ", "))
		}
		raw, _ := json.MarshalIndent(counts, "", "  ")
		if err := os.WriteFile(baselinePath, append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%d literals left (baseline %d)", total, baseTotal)
}

// Spec pose-instance-cache-family R1: the cache directory keeps itself out of
// Git in any project.
func TestTheInstanceCacheIsUntracked(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	dir, err := EnsureInstanceCache(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "closeout-verdicts.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "-C", root, "status", "--porcelain", "--untracked-files=all").CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "" {
		t.Fatalf("the cache shows in git status: %q %v", out, err)
	}
	if _, err := EnsureInstanceCache(root); err != nil {
		t.Fatalf("a second call failed: %v", err)
	}
}

func TestLayoutV1PathMapsBack(t *testing.T) {
	for v2, v1 := range map[string]string{
		".pose/evidence/review-runs/rrn-1.json":   ".pose/review-runs/rrn-1.json",
		".pose/governance/validation-matrix.json": ".pose/indexes/validation-matrix.json",
		".pose/index/spec-graph.json":             ".pose/indexes/spec-graph.json",
		".pose/index/generations/g":               ".pose/indexes/generations/g",
		".pose/project/specs/a.md":                ".pose/specs/a.md",
		".pose/specs/a.md":                        ".pose/specs/a.md",
		"pose-mcp/x.go":                           "pose-mcp/x.go",
	} {
		if got := LayoutV1Path(v2); got != v1 {
			t.Fatalf("%s maps back to %s, want %s", v2, got, v1)
		}
		if ReviewSubjectPathClass(v2) != ReviewSubjectPathClass(v1) {
			t.Fatalf("%s and %s classify differently", v2, v1)
		}
	}
}

// The native I/O boundary lands either spelling on the canonical layout-2
// path, including a file appended to a resolved directory that the map sends
// to another family.
func TestLayoutPathLandsEitherSpellingOnTheCanonicalPath(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".pose"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte(`{"schema_version":1,"project_id":"p","layout_version":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	ForgetInstanceLayoutVersion(root)
	defer ForgetInstanceLayoutVersion(root)
	for in, want := range map[string]string{
		".pose/indexes/validation-matrix.json":               ".pose/governance/validation-matrix.json",
		".pose/index/validation-matrix.json":                 ".pose/governance/validation-matrix.json",
		".pose/index/module-metadata.json":                   ".pose/governance/module-metadata.json",
		".pose/index/spec-graph.json":                        ".pose/index/spec-graph.json",
		".pose/indexes/spec-graph.json":                      ".pose/index/spec-graph.json",
		".pose/policy/review.json":                           ".pose/governance/policy/review.json",
		".pose/governance/policy/review.json":                ".pose/governance/policy/review.json",
		".pose/knowledge/reports/r.md":                       ".pose/knowledge/reports/r.md",
		".pose/knowledge/handoff.md":                         ".pose/knowledge/handoff.md",
		".pose/project.json":                                 ".pose/project.json",
		".pose/cache/closeout-verdicts.json":                 ".pose/cache/closeout-verdicts.json",
		".pose/execution/transfers/.authority-transfer.lock": ".pose/execution/transfers/.authority-transfer.lock",
	} {
		got := layoutPath(filepath.Join(root, filepath.FromSlash(in)))
		if got != filepath.Join(root, filepath.FromSlash(want)) {
			t.Errorf("%s -> %s, want %s", in, got, want)
		}
	}
	// A layout-1 instance is left as it is.
	v1 := t.TempDir()
	if got := layoutPath(filepath.Join(v1, ".pose", "index", "validation-matrix.json")); got != filepath.Join(v1, ".pose", "index", "validation-matrix.json") {
		t.Errorf("a layout-1 path moved: %s", got)
	}
}

// Spec pose-instance-cache-family, batch review F1, F2: the cache is a real
// directory of the instance, and an empty or partial ignore rule is replaced
// by the whole one.
func TestTheInstanceCacheIsOwnedAndWhollyIgnored(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".pose"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, ".pose", "cache")); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureInstanceCache(root); err == nil {
		t.Fatal("a cache linked out of the instance was accepted")
	}
	if err := os.Remove(filepath.Join(root, ".pose", "cache")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".pose", "cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "cache", ".gitignore"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	dir, err := EnsureInstanceCache(root)
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, ".gitignore")); !cacheIgnoresEverything(raw) {
		t.Fatalf("an empty ignore rule was kept: %q", raw)
	}
}

// Batch review F4: the delivery results the index reads are never in the
// disposable cache, in either layout.
func TestDeliveryResultsAreNeverInTheCache(t *testing.T) {
	for _, layout := range []int{LayoutVersion1, LayoutVersion2} {
		root := t.TempDir()
		project := fmt.Sprintf(`{"schema_version":1,"project_id":"p","name":"p","layout_version":%d}`, layout)
		write := func(path, body string) {
			t.Helper()
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write(filepath.Join(root, ".pose", "project.json"), project)
		ForgetInstanceLayoutVersion(root)
		write(InstancePath(root, "policy/delivery.json"), `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-03","results_path":".pose/results/report.json"}`)
		want := ".pose/results/report.json"
		if layout == 2 {
			want = ".pose/delivery/results/report.json"
		}
		if got, err := LoadDeliveryPolicy(root); err != nil || got.ResultsPath != want {
			t.Fatalf("layout %d results: %s, %v", layout, got.ResultsPath, err)
		}
		write(InstancePath(root, "policy/delivery.json"), `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-03","results_path":".pose/cache/results.json"}`)
		if _, err := LoadDeliveryPolicy(root); err == nil || !strings.Contains(err.Error(), "instance cache") {
			t.Fatalf("layout %d: a results path in the cache was accepted: %v", layout, err)
		}
	}
}

// Batch review P2, P6, P9: an invalid declaration is refused, not taken for
// layout 1; a declaration another process changes is seen; a layout-1
// instance keeps explicit layout-2-shaped paths as written.
func TestLayoutDeclarationIsReadStrictlyAndFreshly(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, ".pose", "project.json")
	if err := os.MkdirAll(filepath.Dir(project), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`"two"`, `0`, `-3`, `99999999999999999999`, `2.5`} {
		if err := os.WriteFile(project, []byte(`{"schema_version":1,"layout_version":`+bad+`}`), 0o644); err != nil {
			t.Fatal(err)
		}
		ForgetInstanceLayoutVersion(root)
		if err := CheckInstanceLayoutVersion(root); err == nil {
			t.Fatalf("layout_version %s was accepted", bad)
		}
	}
	if err := os.WriteFile(project, []byte(`{"schema_version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	ForgetInstanceLayoutVersion(root)
	if InstanceLayoutVersion(root) != LayoutVersion1 {
		t.Fatal("an absent declaration is not layout 1")
	}
	if got := ResolveInstanceRef(root, ".pose/evidence/review-runs/x"); got != ".pose/evidence/review-runs/x" {
		t.Fatalf("a layout-1 instance rewrote an explicit path to %q", got)
	}
	// Another process migrates: the next read, past the check interval,
	// sees the new declaration.
	if err := os.WriteFile(project, []byte(`{"schema_version":1,"layout_version":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if InstanceLayoutVersion(root) != LayoutVersion2 {
		t.Fatal("a changed declaration was not seen")
	}
}

// Batch review P5: a historical tree holding both spellings of a path is
// ambiguous, never resolved by whichever the caller asked first.
func TestHistoricalLookupFollowsTheTreeDeclaration(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	for _, rel := range []string{".pose/specs/a.md", ".pose/project/specs/a.md"} {
		full := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, []byte(rel), 0o644)
	}
	git("add", "-A")
	git("commit", "-qm", "both")
	head := git("rev-parse", "HEAD")
	// The tree's own declaration picks the spelling, so a tree holding both
	// is not ambiguous: a layout-1 tree keeps its exact layout-1 lookups
	// (batch round 16, P2-N7). A layout-1 instance asking for the other
	// name gets that exact recorded file (batch round 23,
	// Resolver6TreeIdentity); a layout-2 instance gets the layout-1 file.
	read := func(rel string) string {
		_, _, object, found, err := gitTreeEntry(root, head, rel)
		if err != nil || !found {
			t.Fatalf("%s: %v %v", rel, found, err)
		}
		return git("cat-file", "blob", object)
	}
	for _, rel := range []string{".pose/specs/a.md", ".pose/project/specs/a.md"} {
		if got := read(rel); got != rel {
			t.Fatalf("Resolver6TreeIdentity: a layout-1 instance was served %s for %s", got, rel)
		}
	}
	layoutOneHead := head
	os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte(`{"layout_version":2}`), 0o644)
	git("add", "-A")
	git("commit", "-qm", "layout 2")
	head = git("rev-parse", "HEAD")
	if got := read(".pose/specs/a.md"); got != ".pose/project/specs/a.md" {
		t.Fatalf("P2-N7: a layout-2 tree served %s", got)
	}
	// The instance is layout 2 now: its pre-migration history answers a
	// layout-2 spelling with the layout-1 file (P2-N7).
	head, layoutTwoHead := layoutOneHead, head
	layoutVersions.Delete(filepath.Clean(root))
	if got := read(".pose/project/specs/a.md"); got != ".pose/specs/a.md" {
		t.Fatalf("P2-N7: a layout-2 instance read %s from a layout-1 tree", got)
	}
	head = layoutTwoHead
	os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte(`{"layout_version":"x"}`), 0o644)
	git("add", "-A")
	git("commit", "-qm", "invalid")
	head = git("rev-parse", "HEAD")
	if _, _, _, _, err := gitTreeEntry(root, head, ".pose/specs/a.md"); err == nil {
		t.Fatal("P2-N7: a tree with an invalid declaration was read")
	}
}

// Batch review P10: a preview reads and stages a layout-1 spelling at the
// same canonical path live I/O uses.
func TestPreviewFilesUseTheLayoutSpelling(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		full := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".pose/project.json", `{"schema_version":1,"project_id":"p","layout_version":2}`)
	ForgetInstanceLayoutVersion(root)
	write(".pose/project/specs/a.md", "live")
	preview := NewPreviewFiles(time.Now())
	raw, err := preview.ReadFile(filepath.Join(root, ".pose", "specs", "a.md"))
	if err != nil || string(raw) != "live" {
		t.Fatalf("a preview read the layout-1 spelling elsewhere: %q %v", raw, err)
	}
	if err := preview.WriteFile(filepath.Join(root, ".pose", "specs", "b.md"), []byte("staged"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !preview.Staged(filepath.Join(root, ".pose", "project", "specs", "b.md")) {
		t.Fatal("a preview staged a layout-1 spelling under another name than live I/O writes")
	}
}

// Batch review round 3 of pose-instance-path-resolver: only an absent file or
// field is layout 1; anything unreadable or not one positive integer is
// refused, a number past the engine's range asks for an update, and a
// replacement of the same size and time is seen.
func TestTheLayoutDeclarationFailsClosed(t *testing.T) {
	for body, want := range map[string]int{
		`{"schema_version":1}`:                    LayoutVersion1,
		`{"layout_version":2}`:                    2,
		`{"layout_version":2,"layout_version":1}`: layoutVersionInvalid,
		`null`:                   layoutVersionInvalid,
		`{"layout_version":"2"}`: layoutVersionInvalid,
		`{"layout_version":2.0}`: layoutVersionInvalid,
		`{"layout_version":0}`:   layoutVersionInvalid,
		`{"layout_version":-1}`:  layoutVersionInvalid,
		`{"layout_version":99999999999999999999999999999}`: layoutVersionUnsupported,
		`{"layout_version":`: layoutVersionInvalid,
	} {
		if got := parseLayoutVersion([]byte(body)); got != want {
			t.Errorf("%s: %d, want %d", body, got, want)
		}
	}
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose", "project.json"), 0o755)
	if InstanceLayoutVersion(root) != layoutVersionInvalid || CheckInstanceLayoutVersion(root) == nil {
		t.Fatal("an unreadable project file was taken for layout 1")
	}
	other := t.TempDir()
	path := filepath.Join(other, ".pose", "project.json")
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte(`{"layout_version":1}`), 0o644)
	stamp := time.Now().Add(-time.Hour)
	os.Chtimes(path, stamp, stamp)
	if InstanceLayoutVersion(other) != 1 {
		t.Fatal("layout 1 was not read")
	}
	os.WriteFile(path, []byte(`{"layout_version":2}`), 0o644)
	os.Chtimes(path, stamp, stamp)
	time.Sleep(300 * time.Millisecond)
	if InstanceLayoutVersion(other) != 2 {
		t.Fatal("a replacement of the same size and time was not seen")
	}
	if err := CheckInstanceLayoutVersion(t.TempDir()); err != nil {
		t.Fatalf("an instance without a project file was refused: %v", err)
	}
}

// posePathLiteralCount counts the string literals of a Go source whose value
// is .pose or a path under it.
func posePathLiteralCount(t *testing.T, name string, src []byte) int {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	n := 0
	ast.Inspect(file, func(node ast.Node) bool {
		lit, ok := node.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		value, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		clean := path.Clean(strings.ReplaceAll(value, "\\", "/"))
		if clean == ".pose" || strings.HasPrefix(clean, ".pose/") {
			n++
		}
		return true
	})
	return n
}

// The ratchet sees every equivalent spelling and no comment.
func TestPosePathLiteralCountSeesEquivalentSpellings(t *testing.T) {
	src := "package p\n// \".pose/specs\" in a comment\nvar a = []string{\".pose/specs\", \"./.pose/policy\", `.pose`, \"\\x2epose/x\", \".posex/y\", \"docs/.pose\"}\n"
	if got := posePathLiteralCount(t, "p.go", []byte(src)); got != 4 {
		t.Fatalf("counted %d literals, want 4", got)
	}
}

// Batch review round 3 of pose-instance-cache-family: an ignore rule that is
// not exactly the engine's is replaced, one that is not a regular file is
// refused, and a linked instance directory is not a place for the cache.
func TestTheInstanceCacheOwnsItsRootAndRule(t *testing.T) {
	root := t.TempDir()
	dir, err := EnsureInstanceCache(root)
	if err != nil {
		t.Fatal(err)
	}
	ignore := filepath.Join(dir, ".gitignore")
	os.WriteFile(ignore, []byte("*\n!kept.json\n"), 0o644)
	if _, err := EnsureInstanceCache(root); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(ignore); string(raw) != "*\n" {
		t.Fatalf("a rule with a negation was kept: %q", raw)
	}
	os.Remove(ignore)
	os.Mkdir(ignore, 0o755)
	if _, err := EnsureInstanceCache(root); err == nil {
		t.Fatal("an ignore rule that is a directory was accepted")
	}

	linked := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(linked, ".pose")); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureInstanceCache(linked); err == nil {
		t.Fatal("a cache was made through a linked instance directory")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("the cache was created outside the project: %v", entries)
	}
}

// Batch review round 3 of pose-instance-cache-family,
// delivery-results-in-cache: a results path that only reaches the cache
// through another spelling or a link is refused too.
func TestDeliveryResultsAreNeverInTheCacheWhateverTheSpelling(t *testing.T) {
	for name, results := range map[string]string{"dotted": "./.pose/cache/r.json", "climbing": ".pose/specs/../cache/r.json", "linked": ".pose/alias/r.json"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if _, err := EnsureInstanceCache(root); err != nil {
				t.Fatal(err)
			}
			os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755)
			os.Symlink("cache", filepath.Join(root, ".pose", "alias"))
			os.WriteFile(filepath.Join(root, ".pose", "policy", "delivery.json"), []byte(`{"schema_version":1,"results_path":"`+results+`"}`), 0o644)
			if _, err := LoadDeliveryPolicyIn(NativeFiles(), root); err == nil {
				t.Fatalf("%s was accepted as the delivery results path", results)
			}
		})
	}
}

// Batch round 14 of pose-instance-path-resolver: a project checked out below
// another instance's .pose/ is mapped by its own layout, not the outer one
// (native-layout-uses-outer-root).
func TestANestedCheckoutKeepsItsOwnLayout(t *testing.T) {
	outer := t.TempDir()
	inner := filepath.Join(outer, ".pose", "bin", "clone")
	for dir, version := range map[string]string{outer: "2", inner: "1"} {
		os.MkdirAll(filepath.Join(dir, ".pose"), 0o755)
		if err := os.WriteFile(filepath.Join(dir, ".pose", "project.json"), []byte(`{"layout_version":`+version+`}`), 0o644); err != nil {
			t.Fatal(err)
		}
		ForgetInstanceLayoutVersion(dir)
	}
	name := filepath.Join(inner, ".pose", "review-runs", "rrn-1.json")
	if got := layoutPath(name); got != name {
		t.Fatalf("the outer layout mapped the inner checkout's path: %s", got)
	}
	outerName := filepath.Join(outer, ".pose", "review-runs", "rrn-1.json")
	if got := layoutPath(outerName); got == outerName {
		t.Fatalf("the outer instance's own path was not mapped: %s", got)
	}
}

// Batch round 16 of pose-instance-path-resolver, P2-N1: admission reads the
// declaration fresh, even within the memo's window, and pins what it
// admitted until the next admission.
func TestAdmissionReadsFreshAndPinsTheLayout(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose"), 0o755)
	decl := filepath.Join(root, ".pose", "project.json")
	os.WriteFile(decl, []byte(`{"layout_version":1}`), 0o644)
	defer ForgetInstanceLayoutVersion(root)
	if InstanceLayoutVersion(root) != LayoutVersion1 {
		t.Fatal("fixture")
	}
	os.WriteFile(decl, []byte(`{"layout_version":999}`), 0o644)
	if err := CheckInstanceLayoutVersion(root); err == nil {
		t.Fatal("P2-N1: admission accepted a remembered declaration over a newly unsupported one")
	}
	os.WriteFile(decl, []byte(`{"layout_version":1}`), 0o644)
	if err := CheckInstanceLayoutVersion(root); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(decl, []byte(`{"layout_version":2}`), 0o644)
	time.Sleep(300 * time.Millisecond)
	if InstanceLayoutVersion(root) != LayoutVersion1 {
		t.Fatal("P2-N1: the admitted layout changed during the operation")
	}
}

// Batch round 16 of pose-instance-path-resolver, P2-N11: an instance at a
// drive's root is looked up at the volume's root, not the drive-relative
// bare volume.
func TestAnInstanceAtADriveRootUsesTheVolumeRoot(t *testing.T) {
	windows := func(p string) string {
		if len(p) >= 2 && p[1] == ':' {
			return p[:2]
		}
		return ""
	}
	for in, want := range map[string]string{"C:": "C:/", "C:/repo": "C:/repo", "": "/", "/srv/repo": "/srv/repo"} {
		if got := volumeAwareRoot(in, windows); got != want {
			t.Fatalf("P2-N11: %q -> %q, want %q", in, got, want)
		}
	}
}

// pythonPosePathLiteralCount counts the string values of a Python file that
// name .pose/ or a path under it, parsed by Python itself: every spelling of
// a literal counts by its value, and comments never do (batch round 27 of
// pose-instance-path-resolver, N1). Bytes literals are paths to Python's
// filesystem APIs too, and count alike (round 28, Resolver11PythonBytes).
func pythonPosePathLiteralCount(t *testing.T, path string) int {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatalf("the Python reader's literals are counted with python3, which is not on PATH: %v", err)
	}
	const script = `import ast, posixpath, sys
tree = ast.parse(open(sys.argv[1], encoding="utf-8").read())
n = 0
for node in ast.walk(tree):
    if isinstance(node, ast.Constant) and isinstance(node.value, (str, bytes)):
        value = node.value.decode("utf-8", "surrogateescape") if isinstance(node.value, bytes) else node.value
        v = posixpath.normpath(value.replace("\\", "/")) if value else ""
        if v == ".pose" or v.startswith(".pose/"):
            n += 1
print(n)`
	out, err := exec.Command(python, "-I", "-c", script, path).CombinedOutput()
	if err != nil {
		t.Fatalf("python3 could not count %s: %v %s", path, err, out)
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("python3 counted %q", out)
	}
	return n
}
