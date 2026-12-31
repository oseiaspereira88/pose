package pose

import (
	"strings"
	"testing"
)

// Batch round 28, N6MarkerContext: a wait phrase inside the description is
// no reason; only a clause attached to the follow-up is.
func TestAWaitPhraseInTheDescriptionIsNoReason(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Test whether the worker waits for a lease before it starts\n" +
		"- [open] Bound the read. It waits because the reader is bounded upstream\n" +
		"- [open] Cache the listing (owner:lead): waits for the cache spec\n"
	got := ParseJudgedFollowUps(body)
	if len(got) != 2 || strings.Contains(got[0].Text, "worker") {
		t.Fatalf("N6MarkerContext: %+v", got)
	}
}

// Batch round 28, N6ReasonBoundary: the head is normalized before the reason
// is measured, so a reason that fits beside the item's real words is listed.
func TestARunOfSpacesDoesNotCostTheReason(t *testing.T) {
	reason := "waits because " + strings.Repeat("r", 1165-len("waits because "))
	body := "## 7. Final Report\n\n### Follow-ups\n- [open] Repair cache:" + strings.Repeat(" ", 35) + reason + "\n"
	got := ParseJudgedFollowUps(body)
	if len(got) != 1 || !strings.HasSuffix(got[0].Text, reason) || len(got[0].Text) > judgedFollowUpMaxText {
		t.Fatalf("N6ReasonBoundary: the reason was dropped: %+v", got)
	}
}

// Batch round 28, N6CanonicalIDs: a roadmap that names one spec bare and
// typed lists it once.
func TestARoadmapMemberNamedTwoWaysIsOneSpec(t *testing.T) {
	root := t.TempDir()
	federatedTestWrite(t, root, ".pose/specs/cache/spec.md", "---\nslug: cache\nstatus: in-progress\ncreated_at: 2026-12-12\n---\n\n# Spec: cache\n\n## 7. Final Report\n\n### Follow-ups\n- [open] Repair: waits because it is upstream\n")
	federatedTestWrite(t, root, ".pose/roadmaps/r.md", "---\nslug: r\nstatus: active\n---\n\n## Milestone: one\n- specs: cache\n\n**Exit gate:** one.\n\n## Milestone: two\n- specs: spec:cache\n\n**Exit gate:** two.\n")
	got, err := judgedFollowUpsOf(closeoutMembersFor(ProjectRead{Root: root}).reviewScopeSpecs, ScopeRef{Kind: "roadmap", Slug: "r"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "J1" {
		t.Fatalf("N6CanonicalIDs: %+v", got)
	}
}
