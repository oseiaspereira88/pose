package pose

import (
	"os"
	"path/filepath"
	"reflect"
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
	plan, err := Store{Root: root}.ParallelSpecPlan(nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"a", "b", "e"}, {"c", "d", "f"}, {"g"}}
	if !reflect.DeepEqual(plan.Batches, want) {
		t.Fatalf("batches %v, want %v", plan.Batches, want)
	}
	// Overlap is never batched, whatever the maximum (R4).
	for _, max := range []int{1, 2, 10} {
		plan, _ := Store{Root: root}.ParallelSpecPlan(nil, max)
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
	plan, err := Store{Root: root}.ParallelSpecPlan([]string{"a", "b"}, 4)
	if err != nil || len(plan.Batches) != 2 {
		t.Fatalf("%v %v", plan.Batches, err)
	}
}
