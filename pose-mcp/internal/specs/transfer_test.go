package specs

import "testing"

func TestTransferReferenceFields(t *testing.T) {
	t.Parallel()
	const before = "---\ndepends_on:\n  - old\nowner: old\nconsumes: old\n---\n## Milestone: m\n- specs: old\n- after: old, spec:old\n## Notes\n- specs: old\n"
	const spec = "---\ndepends_on:\n  - new\nowner: old\nconsumes: old\n---\n## Milestone: m\n- specs: old\n- after: old, spec:old\n## Notes\n- specs: old\n"
	const roadmap = "---\ndepends_on:\n  - new\nowner: old\nconsumes: new\n---\n## Milestone: m\n- specs: new\n- after: old, new\n## Notes\n- specs: old\n"
	for isRoadmap, want := range map[bool]string{false: spec, true: roadmap} {
		got := RewriteTransferReferences(before, []string{"spec:old", "old"}, "new", isRoadmap)
		if got != want {
			t.Fatalf("roadmap=%t: %q", isRoadmap, got)
		}
	}
}
