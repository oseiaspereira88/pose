package pose

import (
	"strings"
	"testing"
)

// Spec pose-review-groups-share-a-session R3: a group member's first round
// continues the previous member's session only under the conditions of a
// continued round and on the same sealed commit; otherwise it opens a new
// session and records why.
func TestReviewGroupThreadContinuesOnlyAContinuableSession(t *testing.T) {
	s := Store{Root: t.TempDir()}
	prior := ReviewRun{RunID: "rrn-prior", BundleID: "rvb-a", Status: ReviewRunCompleted, Vendor: "openai", Adapter: "sol", SealedCommit: "c1", SessionDigest: ""}
	base := func() DispatchPlan {
		p := DispatchPlan{Adapter: "sol", Config: ReviewerAdapter{Vendor: "openai"}, SealedCommit: "c1", Bundle: ReviewBundle{BundleID: "rvb-b"}, round: 1}
		pr := prior
		p.group = &ReviewGroupMember{Group: "g1", Prior: &pr}
		return p
	}
	for name, tc := range map[string]struct {
		edit   func(*DispatchPlan)
		reason string
	}{
		"not completed": {func(p *DispatchPlan) { p.group.Prior.Status = ReviewRunFailed }, "did not complete"},
		"same bundle":   {func(p *DispatchPlan) { p.Bundle.BundleID = "rvb-a" }, "is this bundle"},
		"other vendor":  {func(p *DispatchPlan) { p.Config.Vendor = "anthropic" }, "vendor changed"},
		"other agent":   {func(p *DispatchPlan) { p.Adapter = "other" }, "agent changed"},
		"no session":    {func(p *DispatchPlan) {}, "cannot be resumed"},
	} {
		plan := base()
		tc.edit(&plan)
		if err := s.planGroupThread(&plan); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if plan.thread == nil || plan.thread.Mode != ReviewThreadNew || plan.session != "" || !strings.Contains(plan.thread.Reason, tc.reason) || !strings.HasPrefix(plan.thread.Reason, "review group g1") {
			t.Errorf("%s: thread=%+v session=%q", name, plan.thread, plan.session)
		}
	}
	if _, err := s.PlanReviewDispatchInGroup("spec:x", ReviewBriefKindReview, "", "sol", &ReviewGroupMember{Group: "Not A Slug"}); err == nil || !strings.Contains(err.Error(), "not a slug") {
		t.Fatalf("a bad group name was planned: %v", err)
	}
}

// R1: specs linked by depends_on or by the artifacts they share are grouped;
// a path most specs declare links nothing, a spec left alone joins the group
// it has most affinity with; done specs are left out.
func TestProposeReviewGroupsByCorrelation(t *testing.T) {
	specs := []Spec{
		{Slug: "a", Status: "in-progress"}, {Slug: "b", Status: "in-progress"}, {Slug: "c", Status: "in-progress", DependsOn: []string{"d"}},
		{Slug: "d", Status: "in-progress"}, {Slug: "e", Status: "in-progress"}, {Slug: "f", Status: "done"}, {Slug: "zulu-alone", Status: "in-progress"},
	}
	claims := []ArtifactClaim{
		{Spec: "a", Path: "x.go"}, {Spec: "a", Path: "y.go"}, {Spec: "b", Path: "x.go"}, {Spec: "b", Path: "y.go"},
		{Spec: "a", Path: "common.go"}, {Spec: "c", Path: "common.go"}, {Spec: "e", Path: "common.go"}, {Spec: "d", Path: "common.go"},
		{Spec: "f", Path: "x.go"},
	}
	got := ProposeReviewGroups(specs, claims, "group")
	members := []string{}
	for _, g := range got {
		members = append(members, strings.Join(g.Members, "+"))
	}
	// e shares only a common path: it is not linked, but joins the group it
	// has most affinity with; zulu-alone has none and stays alone.
	if strings.Join(members, " ") != "a+b+e c+d zulu-alone" {
		t.Fatalf("groups: %v (%+v)", members, got)
	}
	if !strings.Contains(strings.Join(got[1].Links, ";"), "c depends on d") || !strings.Contains(strings.Join(got[0].Links, ";"), "share 2 of 2") {
		t.Fatalf("links: %+v", got)
	}
}

// Review round 1: with a handful of open specs, a path more than a third of
// them declare links nothing (group-small-batch-cutoff); each proposal carries
// the command of each member (group-json-commands).
func TestProposeReviewGroupsSmallBatchAndCommands(t *testing.T) {
	specs := []Spec{{Slug: "a", Status: "in-progress"}, {Slug: "b", Status: "in-progress"}, {Slug: "c", Status: "in-progress"}}
	claims := []ArtifactClaim{{Spec: "a", Path: "shared.go"}, {Spec: "b", Path: "shared.go"}, {Spec: "a", Path: "a.go"}, {Spec: "b", Path: "b.go"}}
	got := ProposeReviewGroups(specs, claims, "review-20261202")
	for _, g := range got {
		for _, l := range g.Links {
			if strings.Contains(l, "share") {
				t.Fatalf("a path two of three specs declare linked them: %+v", got)
			}
		}
		if len(g.Commands) != len(g.Members) || !strings.HasPrefix(g.Name, "review-20261202-") || !strings.Contains(g.Commands[0], "--group "+g.Name) {
			t.Fatalf("proposal without its commands or name: %+v", g)
		}
	}
}

// Review round 1: a handoff of a group member that continued the session
// opens a new session (group-handoff); the brief section exists only for a
// first round that continues the group's session (group-note-authority).
func TestReviewGroupHandoffAndSection(t *testing.T) {
	prior := ReviewRun{RunID: "rrn-b", Group: "g1", Round: 1, Thread: &ReviewThread{Round: 1, Mode: ReviewThreadContinued, From: "rrn-a"}}
	plan := DispatchPlan{Adapter: "other", Brief: ReviewBrief{Text: "brief"}}
	continuationRound(&plan, prior, true)
	if plan.thread == nil || plan.thread.Mode != ReviewThreadNew || plan.groupSection != "" || plan.Brief.Text != "brief" {
		t.Fatalf("a handoff kept the group session: %+v %q", plan.thread, plan.Brief.Text)
	}
	resumed := DispatchPlan{Adapter: "sol", Brief: ReviewBrief{Text: "brief"}}
	continuationRound(&resumed, prior, false)
	if !resumed.thread.continued() || !strings.HasSuffix(resumed.Brief.Text, reviewGroupSection("g1", prior.Thread, 1)) {
		t.Fatalf("a resumed member lost its group section: %q", resumed.Brief.Text)
	}
	if reviewGroupSection("g1", &ReviewThread{Mode: ReviewThreadNew}, 1) != "" || reviewGroupSection("g1", prior.Thread, 2) != "" || reviewGroupSection("", prior.Thread, 1) != "" {
		t.Fatal("a section was written for a cold start, a later round or no group")
	}
}
