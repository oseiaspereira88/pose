package pose

import (
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-review-groups-share-a-session R3: a group member's first round
// continues the previous member's session only under the conditions of a
// continued round; otherwise it opens a new session and records why.
func TestReviewGroupThreadContinuesOnlyAContinuableSession(t *testing.T) {
	s := Store{Root: t.TempDir()}
	prior := ReviewRun{RunID: "rrn-prior", BundleID: "rvb-a", Scope: "spec:a", Status: ReviewRunCompleted, Vendor: "openai", Adapter: "sol", SealedCommit: "c1", SessionDigest: ""}
	base := func() DispatchPlan {
		p := DispatchPlan{Adapter: "sol", Config: ReviewerAdapter{Vendor: "openai"}, SealedCommit: "c1", Bundle: ReviewBundle{BundleID: "rvb-b"}, Brief: ReviewBrief{Scope: "spec:b"}, round: 1}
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
	got, _ := ProposeReviewGroups(specs, claims, "group")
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
	got, _ := ProposeReviewGroups(specs, claims, "review-20261202")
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

// Review round 2: a group whose last run cannot be continued starts a new
// session with the reason (N4); the previous member of the same scope is never
// continued as a group member (N6).
func TestReviewGroupThreadUnusableAndSameScope(t *testing.T) {
	s := Store{Root: t.TempDir()}
	plan := DispatchPlan{Adapter: "sol", Config: ReviewerAdapter{Vendor: "openai"}, Bundle: ReviewBundle{BundleID: "rvb-b"}, Brief: ReviewBrief{Scope: "spec:x"}, round: 1,
		group: &ReviewGroupMember{Group: "g1", Unusable: "the group's last run rrn-a cannot be continued: transcript missing"}}
	if err := s.planGroupThread(&plan); err != nil || plan.thread == nil || plan.thread.Mode != ReviewThreadNew || !strings.Contains(plan.thread.Reason, "transcript missing") {
		t.Fatalf("unusable group: %v %+v", err, plan.thread)
	}
	prior := ReviewRun{RunID: "rrn-a", BundleID: "rvb-a", Scope: "spec:x", Status: ReviewRunCompleted, Vendor: "openai", Adapter: "sol"}
	plan.group = &ReviewGroupMember{Group: "g1", Prior: &prior}
	if err := s.planGroupThread(&plan); err != nil || plan.thread.Mode != ReviewThreadNew || !strings.Contains(plan.thread.Reason, "same scope") {
		t.Fatalf("same scope: %v %+v", err, plan.thread)
	}
}

// Review round 2: an invalid slug never reaches a command (N1); a group made
// by a split lists only the links between its own members (N12).
func TestProposeReviewGroupsRejectsSlugsAndFiltersLinks(t *testing.T) {
	specs := []Spec{{Slug: "ok", Status: "in-progress"}, {Slug: "bad; rm -rf /", Status: "in-progress"}}
	groups, invalid := ProposeReviewGroups(specs, nil, "p")
	if len(invalid) != 1 || len(groups) != 1 || groups[0].Members[0] != "ok" {
		t.Fatalf("invalid slug: %+v %v", groups, invalid)
	}
	specs = []Spec{{Slug: "s1", Status: "in-progress"}}
	for _, n := range []string{"s2", "s3", "s4", "s5", "s6", "s7"} {
		specs = append(specs, Spec{Slug: n, Status: "in-progress", DependsOn: []string{"s1"}})
	}
	groups, _ = ProposeReviewGroups(specs, nil, "p")
	for _, g := range groups {
		in := map[string]bool{}
		for _, m := range g.Members {
			in[m] = true
		}
		for _, l := range g.Links {
			fields := strings.Fields(l)
			if len(fields) >= 4 && fields[1] == "depends" && (!in[fields[0]] || !in[fields[3]]) {
				t.Fatalf("group %s lists a link to another group: %q (%+v)", g.Name, l, groups)
			}
		}
	}
}

// Review round 4: the review group stays out of the run's identity, so an
// engine that drops the field derives the same id (group-run-schema-rollback);
// without provenance a run counts as launched, the safe side (accepted limit
// L3); with provenance, "not-started" is not a launch.
func TestReviewGroupIdentityAndLaunch(t *testing.T) {
	run := ReviewRun{SchemaVersion: 1, Scope: "spec:x", BundleID: "rvb-x", Status: ReviewRunCompleted, ExitCode: 0, Group: "g1"}
	with, _ := identifiedReviewRun(run, []byte("t"))
	run.Group = ""
	without, _ := identifiedReviewRun(run, []byte("t"))
	if with.RunID != without.RunID || with.Group != "g1" {
		t.Fatalf("the group changed the run id: %s %s", with.RunID, without.RunID)
	}
	if !reviewRunLaunched(ReviewRun{ExitCode: -1}) || !reviewRunLaunched(ReviewRun{ExitCode: 1}) || reviewRunLaunched(ReviewRun{ExitCode: 0, Provenance: &ReviewRunProvenance{ExecutionState: "not-started"}}) {
		t.Fatal("launch classification")
	}
}

// Review round 6: a component larger than a group is split along its links,
// so no part is a set of specs with no link between them (N2); the same
// members on the same day get the same name, other members another (N3).
func TestProposeReviewGroupsSplitsAlongLinksAndNamesByMembers(t *testing.T) {
	specs := []Spec{{Slug: "zebra", Status: "in-progress"}}
	for _, n := range []string{"a1", "a2", "a3", "a4", "a5", "a6"} {
		specs = append(specs, Spec{Slug: n, Status: "in-progress", DependsOn: []string{"zebra"}})
	}
	groups, _ := ProposeReviewGroups(specs, nil, "d")
	for _, g := range groups {
		if len(g.Members) > 1 && len(g.Links) == 0 {
			t.Fatalf("a group with no link between its members: %+v", groups)
		}
	}
	same, _ := ProposeReviewGroups(specs, nil, "d")
	if groups[0].Name != same[0].Name {
		t.Fatalf("the same members got another name: %s %s", groups[0].Name, same[0].Name)
	}
	other, _ := ProposeReviewGroups(specs[:3], nil, "d")
	if other[0].Name == groups[0].Name {
		t.Fatalf("other members got the same name %s", other[0].Name)
	}
}

// Review round 6, N1: the session a run continues is claimed exclusively
// until its record is published.
func TestReviewSessionClaimIsExclusive(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	release, held, err := claimReviewSession("sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if held || err != nil {
		t.Fatal("a free session was not claimed")
	}
	if _, again, _ := claimReviewSession("sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"); !again {
		t.Fatal("a claimed session was taken twice")
	}
	release()
	release2, held, err := claimReviewSession("sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if held || err != nil {
		t.Fatal("a released session stayed held")
	}
	release2()
	if _, _, err := claimReviewSession("not-a-digest"); err == nil {
		t.Fatal("an invalid run id was claimed")
	}
	// A claim that cannot be created is not a claim (review round 7).
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	if _, held, err := claimReviewSession("sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"); held || err == nil {
		t.Fatal("a failed claim was taken for a claim")
	}
}

// Review round 7: with seven leaves of one centre, no group is a set of
// unlinked leaves, and the name depends on the members, not their order.
func TestProposeReviewGroupsGrowThroughOwnLinks(t *testing.T) {
	specs := []Spec{{Slug: "zz", Status: "in-progress"}}
	for _, n := range []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7"} {
		specs = append(specs, Spec{Slug: n, Status: "in-progress", DependsOn: []string{"zz"}})
	}
	groups, _ := ProposeReviewGroups(specs, nil, "d")
	for _, g := range groups {
		if len(g.Members) > 1 && len(g.Links) == 0 {
			t.Fatalf("a group of unlinked members: %+v", groups)
		}
	}
	star := []Spec{{Slug: "aa", Status: "in-progress"}}
	chain := []Spec{{Slug: "aa", Status: "in-progress"}}
	prev := "aa"
	for _, n := range []string{"bb", "cc", "dd", "ee", "ff"} {
		star = append(star, Spec{Slug: n, Status: "in-progress", DependsOn: []string{"aa"}})
		chain = append(chain, Spec{Slug: n, Status: "in-progress", DependsOn: []string{prev}})
		prev = n
	}
	a, _ := ProposeReviewGroups(star, nil, "d")
	b, _ := ProposeReviewGroups(chain, nil, "d")
	if len(a) != 1 || len(b) != 1 || a[0].Name != b[0].Name {
		t.Fatalf("the same members got different names: %+v %+v", a, b)
	}
}
