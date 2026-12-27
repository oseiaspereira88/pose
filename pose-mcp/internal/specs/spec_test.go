package specs

import "testing"

func TestCatalogueProjection(t *testing.T) {
	raw := "---\nslug: one\nstatus: in-progress\ncomponents: [x, y]\npriority: 2\nremediates: [a,,b]\n---\n# Heading\n"
	sp, err := Parse(raw, "path", "fallback", false, true)
	if err != nil || sp.Slug != "one" || sp.Status != "in-progress" || sp.Body != "" || sp.Priority == nil || len(sp.Remediates) != 3 || sp.Remediates[1] != "" {
		t.Fatal(sp, err)
	}
	copy := Clone(*sp)
	*copy.Priority = 4
	copy.Components[0] = "z"
	if *sp.Priority != 2 || sp.Components[0] != "x" {
		t.Fatal(sp)
	}
	entries := []Spec{{Slug: "two"}, *sp, copy}
	index := BuildIndex(entries)
	if index["one"] != -1 || index["two"] != 2 {
		t.Fatal(index)
	}
	if _, err := Parse("---\nslug: x", "path", "fallback", false, true); err == nil {
		t.Fatal("unfinished frontmatter")
	}
}
func TestRoadmapGateProjection(t *testing.T) {
	r, err := ParseRoadmap([]byte("## Milestone: a\n- specs: [one, two]\n**Exit gate:** first\n second\n## Other\n- specs: [unexpected]"), "file", "slug", true)
	if err != nil || len(r.Milestones) != 1 || len(r.Milestones[0].Specs) != 2 || r.Milestones[0].ExitGate != "first second" {
		t.Fatal(r, err)
	}
}
