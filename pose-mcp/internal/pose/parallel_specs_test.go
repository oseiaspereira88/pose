package pose

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writePlanSpec(t *testing.T, root, slug, front, artifacts string) {
	t.Helper()
	dir := filepath.Join(root, ".pose", "specs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nslug: " + slug + "\nstatus: draft\ncreated_at: 2026-12-02\n" + front + "---\n\n# Spec\n\n## 3. Technical Plan\n\n### Artifacts\n" + artifacts + "\n## 4. Tasks\n"
	if err := os.WriteFile(filepath.Join(dir, "2026-12-02-"+slug+".md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParallelSpecPlanKeepsOverlapsAndDependenciesApart(t *testing.T) {
	root := t.TempDir()
	writePlanSpec(t, root, "a", "priority: 1\ncomponents: core\n", "- modified: core/x.go\n")
	writePlanSpec(t, root, "b", "priority: 2\ncomponents: core\n", "- modified: core/y.go\n")
	writePlanSpec(t, root, "c", "priority: 3\ncomponents: core\n", "- modified: core/x.go\n")
	writePlanSpec(t, root, "d", "priority: 4\ncomponents: core\ndepends_on: b\n", "- created: docs/d.md\n")
	writePlanSpec(t, root, "e", "priority: 5\ncomponents: web\n", "")
	writePlanSpec(t, root, "f", "priority: 6\ncomponents: web\n", "")
	writePlanSpec(t, root, "g", "priority: 7\ncomponents: core\n", "- modified: core\n")
	plan, err := WorkFor(ProjectRead{Root: root}).ParallelSpecPlan(nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"a", "b", "e"}, {"c", "d", "f"}, {"g"}}
	if !reflect.DeepEqual(plan.Batches, want) {
		t.Fatalf("batches %v, want %v", plan.Batches, want)
	}
	// Overlap is never batched, whatever the maximum (R4).
	for _, max := range []int{1, 2, 10} {
		plan, _ := WorkFor(ProjectRead{Root: root}).ParallelSpecPlan(nil, max)
		where := map[string]int{}
		for i, batch := range plan.Batches {
			if len(batch) > max {
				t.Fatalf("max %d: batch %v", max, batch)
			}
			for _, slug := range batch {
				where[slug] = i
			}
		}
		for _, pair := range [][2]string{{"a", "c"}, {"a", "g"}, {"b", "g"}, {"e", "f"}} {
			if where[pair[0]] == where[pair[1]] {
				t.Fatalf("max %d: %s and %s share a batch: %v", max, pair[0], pair[1], plan.Batches)
			}
		}
		if where["d"] <= where["b"] {
			t.Fatalf("max %d: d runs before or with b, which it depends on: %v", max, plan.Batches)
		}
	}
}

func TestParallelSpecPlanEndsOnADependencyCycle(t *testing.T) {
	root := t.TempDir()
	writePlanSpec(t, root, "a", "components: x\ndepends_on: b\n", "- created: a.go\n")
	writePlanSpec(t, root, "b", "components: y\ndepends_on: a\n", "- created: b.go\n")
	plan, err := WorkFor(ProjectRead{Root: root}).ParallelSpecPlan([]string{"a", "b"}, 4)
	if err != nil || len(plan.Batches) != 2 {
		t.Fatalf("%v %v", plan.Batches, err)
	}
}

// Batch review F1, F2, F5, F12: typed dependencies link, a prerequisite
// outside the plan that is not done blocks, a repeated slug is planned once,
// and a cycle's member, not its dependent, is placed alone.
func TestParallelPlanReadsDependenciesAndCycles(t *testing.T) {
	root := t.TempDir()
	write := func(slug, status, deps string) {
		dir := filepath.Join(root, ".pose", "specs")
		os.MkdirAll(dir, 0o755)
		body := "---\nslug: " + slug + "\nstatus: " + status + "\ncreated_at: 2026-12-02\ncomponents: c-" + slug + "\ndepends_on: " + deps + "\n---\n\n# Spec\n"
		if err := os.WriteFile(filepath.Join(dir, "2026-12-02-"+slug+".md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a", "draft", "spec:b")
	write("b", "draft", "")
	write("pre", "in-progress", "")
	write("waits", "draft", "pre")
	store := ProjectRead{Root: root}
	plan, err := WorkFor(store).ParallelSpecPlan([]string{"a", "b", "a", "waits"}, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Footprints) != 3 {
		t.Fatalf("a repeated slug was planned twice: %+v", plan.Footprints)
	}
	if len(plan.Batches) != 2 || plan.Batches[0][0] != "b" || plan.Batches[1][0] != "a" {
		t.Fatalf("spec:b did not order a after b: %v", plan.Batches)
	}
	if deps := plan.Blocked["waits"]; len(deps) != 1 || deps[0] != "pre" {
		t.Fatalf("a prerequisite in progress outside the plan did not block: %v", plan.Blocked)
	}
	for _, batch := range plan.Batches {
		for _, slug := range batch {
			if slug == "waits" {
				t.Fatal("a blocked spec was scheduled")
			}
		}
	}
	// A depends on B; B and C depend on each other: B or C is placed first,
	// never A.
	write("x", "draft", "y")
	write("y", "draft", "z")
	write("z", "draft", "y")
	plan, err = WorkFor(store).ParallelSpecPlan([]string{"x", "y", "z"}, 4)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Batches[0][0] == "x" || len(plan.Cycles) == 0 {
		t.Fatalf("the cycle's dependent was placed first: %v %v", plan.Batches, plan.Cycles)
	}
}

// Batch review F3, F4: an unreadable footprint conflicts with every other;
// components compare without case, and a declared path inside a spec's
// component conflicts with it.
func TestFootprintsConflictWhereTheyMayOverlap(t *testing.T) {
	byComponent := SpecFootprint{Slug: "a", Components: []string{"Pose-MCP"}}
	if !footprintsConflict(byComponent, SpecFootprint{Slug: "b", Components: []string{"pose-mcp"}}) {
		t.Fatal("components differing only in case did not conflict")
	}
	if !footprintsConflict(byComponent, SpecFootprint{Slug: "c", Components: []string{"docs"}, Paths: []string{"pose-mcp/internal/x.go"}, ByArtifacts: true}) {
		t.Fatal("a declared path inside the component did not conflict")
	}
	if footprintsConflict(byComponent, SpecFootprint{Slug: "d", Components: []string{"docs"}, Paths: []string{"docs/x.md"}, ByArtifacts: true}) {
		t.Fatal("disjoint footprints conflicted")
	}
	if !footprintsConflict(SpecFootprint{Slug: "e", Paths: []string{"x"}, ByArtifacts: true, Unreadable: "bad line"}, SpecFootprint{Slug: "f", Paths: []string{"y"}, ByArtifacts: true}) {
		t.Fatal("an unreadable footprint did not conflict")
	}
}

// Batch review round 3 of pose-parallel-spec-execution: a prerequisite the
// planner cannot resolve blocks its spec (F1); two spellings of one instance
// file overlap (F2); an unreadable declaration is named, never echoed (F5);
// a finished spec is not planned (F7).
func TestParallelPlanResolvesWhatItCannotDropAndCanonicalizesPaths(t *testing.T) {
	root := t.TempDir()
	v2 := OtherLayoutSpelling(".pose/policy/review.json")
	if v2 == ".pose/policy/review.json" {
		t.Fatal("no layout-2 spelling to compare")
	}
	writePlanSpec(t, root, "a", "priority: 1\n", "- modified: .pose/policy/review.json\n")
	writePlanSpec(t, root, "b", "priority: 2\n", "- modified: "+v2+"\n")
	writePlanSpec(t, root, "c", "priority: 3\ndepends_on: roadmap:somewhere\n", "- created: docs/c.md\n")
	writePlanSpec(t, root, "d", "priority: 4\n", "- invented: secret-token-value docs/d.md\n")
	plan, err := WorkFor(ProjectRead{Root: root}).ParallelSpecPlan(nil, 4)
	if err != nil {
		t.Fatal(err)
	}
	for _, batch := range plan.Batches {
		if slicesContain(batch, "a") && slicesContain(batch, "b") {
			t.Fatalf("two spellings of one file share a batch: %v", plan.Batches)
		}
		if slicesContain(batch, "c") {
			t.Fatalf("a spec with an unresolved prerequisite was scheduled: %v", plan.Batches)
		}
	}
	if len(plan.Blocked["c"]) == 0 {
		t.Fatalf("the unresolved prerequisite is not reported: %+v", plan.Blocked)
	}
	for _, fp := range plan.Footprints {
		if fp.Slug == "d" && (fp.Unreadable == "" || strings.Contains(fp.Unreadable, "secret-token-value")) {
			t.Fatalf("unreadable declaration: %q", fp.Unreadable)
		}
	}
	done := filepath.Join(root, ".pose", "specs", "2026-12-02-a.md")
	raw, _ := os.ReadFile(done)
	os.WriteFile(done, []byte(strings.Replace(string(raw), "status: draft", "status: done", 1)), 0o644)
	if _, err := WorkFor(ProjectRead{Root: root}).ParallelSpecPlan([]string{"a"}, 2); err == nil {
		t.Fatal("a done spec was planned")
	}
}

// Batch review round 6: paths differing only in case overlap (F1), and a
// reference shown in the plan carries no control character (F11).
func TestParallelPlanCaseAliasesAndEscapedReferences(t *testing.T) {
	if !pathsOverlap("pose-mcp/README.md", "pose-mcp/readme.md") || !pathsOverlap("Docs", "docs/a.md") {
		t.Fatal("paths differing only in case were judged apart")
	}
	if got := boundedPlanText("spec:\x1b[2Jx\nline"); strings.ContainsAny(got, "\x1b\n") {
		t.Fatalf("a control character survived: %q", got)
	}
}

// Batch review round 7, N1: a slug two specs claim stops the plan.
func TestParallelPlanRefusesADuplicatedSlug(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".pose", "specs")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "2026-01-01-dup.md"), []byte("---\nslug: dup\nstatus: done\n---\n# A\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "2026-01-02-dup.md"), []byte("---\nslug: dup\nstatus: draft\n---\n# B\n"), 0o644)
	if _, err := specDependencyReaderFor((ProjectRead{Root: root})).specStatuses(); err == nil || !strings.Contains(err.Error(), "dup") {
		t.Fatalf("a duplicated slug was planned: %v", err)
	}
}
