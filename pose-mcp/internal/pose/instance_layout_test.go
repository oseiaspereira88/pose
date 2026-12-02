package pose

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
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
		"review-attestations/rva-x.json": ".pose/evidence/review-attestations/rva-x.json",
		"specs":                          ".pose/project/specs",
		"indexes/validation-matrix.json": ".pose/governance/validation-matrix.json",
		"indexes/spec-graph.json":        ".pose/index/spec-graph.json",
		"indexes/generations/g1":         ".pose/cache/index-generations/g1",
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
	pattern := regexp.MustCompile(`"\.pose/|"\.pose",`)
	counts := map[string]int{}
	for _, dir := range []string{"internal", "cmd"} {
		filepath.WalkDir(filepath.Join(moduleRoot, dir), func(p string, d os.DirEntry, err error) error {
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
			if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") || rel == "internal/pose/instance_layout.go" || rel == "internal/pose/layout_migration.go" {
				return nil
			}
			raw, _ := os.ReadFile(p)
			if n := len(pattern.FindAll(raw, -1)); n > 0 {
				counts[rel] = n
			}
			return nil
		})
	}
	baselinePath := filepath.Join("testdata", "pose_path_literals.json")
	if os.Getenv("UPDATE_POSE_PATH_BASELINE") != "" {
		raw, _ := json.MarshalIndent(counts, "", "  ")
		if err := os.WriteFile(baselinePath, append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(baselinePath)
	if err != nil {
		t.Fatal(err)
	}
	baseline := map[string]int{}
	if err := json.Unmarshal(raw, &baseline); err != nil {
		t.Fatal(err)
	}
	var grew []string
	total, baseTotal := 0, 0
	for file, n := range counts {
		total += n
		if n > baseline[file] {
			grew = append(grew, file)
		}
	}
	for _, n := range baseline {
		baseTotal += n
	}
	sort.Strings(grew)
	if len(grew) > 0 {
		t.Fatalf("paths under .pose/ spelled outside the instance layout resolver grew in: %s; use InstanceRel or InstancePath", strings.Join(grew, ", "))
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
