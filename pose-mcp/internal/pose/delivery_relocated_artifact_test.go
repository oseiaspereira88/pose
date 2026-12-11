package pose

import "testing"

// Spec pose-instance-relocation-journal R4: a declared artifact the engine
// moved (a knowledge archive) exists where the journal says it went; an
// unrecorded or ambiguous move is still a missing artifact.
func TestADeclaredArtifactTheEngineMovedExistsWhereTheJournalSays(t *testing.T) {
	from, to := ".pose/knowledge/2026-10-20-handoff.md", ".pose/knowledge/archive/2026-10-20-handoff.md"
	claims := []ArtifactClaim{{Spec: "alpha", Action: "created", Path: from}}
	specs := []Spec{{Slug: "alpha", Status: "done"}}
	tracked := []string{to, ".pose/knowledge/other.md", ".pose/specs/alpha.md"}
	existence := func(relocations []RelocationEntry) int {
		graph := BuildDeliveryIntegrityWithJournalIn(nil, specs, claims, nil, tracked, ArtifactPolicy{}, nil, nil, relocations)
		n := 0
		for _, f := range graph.Findings {
			if f.Code == "existence" {
				n++
			}
		}
		return n
	}
	moved := RelocationEntry{From: from, To: to, Operation: "knowledge-archive"}
	if n := existence([]RelocationEntry{moved}); n != 0 {
		t.Fatalf("an archived artifact the journal records was reported missing (%d)", n)
	}
	if n := existence(nil); n != 1 {
		t.Fatalf("an unrecorded move was not reported (%d)", n)
	}
	elsewhere := RelocationEntry{From: from, To: ".pose/knowledge/other.md", Operation: "knowledge-archive"}
	if n := existence([]RelocationEntry{moved, elsewhere}); n != 1 {
		t.Fatalf("an ambiguous move was resolved (%d)", n)
	}
}
