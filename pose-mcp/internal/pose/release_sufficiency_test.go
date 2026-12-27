package pose

import (
	"strings"
	"testing"
)

func TestReleaseSufficiencyCriteria(t *testing.T) {
	for _, body := range []string{"## Release cut criteria\n- C1: check:foo", "## Cut criteria\nC1 check:foo", "## Cut criteria\n", "## Cut criteria\n- C1: check:x\n- C1: check:y"} {
		if _, e := ParseRoadmapCriteria(Roadmap{Body: body}); len(e) == 0 {
			t.Fatal(body)
		}
	}
	r := Roadmap{Slug: "r", Body: "## Cut criteria\n- C1: evidence:e2e\n- C2: surface:page\n- C3: check:ok\n- C4: manual-review:docs/a.md"}
	g := BuildDeliverySurface(DeliveryIntegrityGraph{ProvenanceDigest: "bound"}, nil, []DeliveryTarget{{Ref: "surface:page", Kind: "surface", Spec: "alpha"}}, []DeliveryValidationResult{{Check: "ok", Severity: "required", Outcome: "pass", ProvenanceDigest: "bound"}}, []Roadmap{r}, nil, DeliveryPolicy{})
	cs := g.RoadmapCriteria
	if len(cs) != 4 || cs[0].Passed || cs[1].Passed || !cs[2].Passed || !strings.Contains(cs[3].ManualAssurance, "reference-only") {
		t.Fatal(cs)
	}
}
