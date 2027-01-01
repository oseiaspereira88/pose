package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

func TestSpecPhasesTimeline(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	event := func(kind string, i int) ActivityEvent {
		return ActivityEvent{Kind: kind, OccurredAt: at.Add(time.Duration(i) * time.Hour).Format(time.RFC3339), Payload: map[string]string{"run": "r1", "decision": "approved", "status": ReviewRunCompleted}}
	}
	events := []ActivityEvent{event(settingapi.ActivitySpecClosed, 5), event(settingapi.ActivityRunConcluded, 3), event(settingapi.ActivityReviewDecided, 4), event(settingapi.ActivityRunConcluded, 3), event(settingapi.ActivitySpecStarted, 0)}
	sp := Spec{Slug: "example", Body: "## 4. Tasks\n- [x] implement"}
	ready := PhasePoint{Phase: "ready", At: at.Add(2 * time.Hour)}
	row := phaseRow(sp, events, ready)
	if row.Partial || row.Rounds != 1 || row.Seconds["implementation"] != 7200 || row.Seconds["review"] != 7200 || row.Seconds["closeout"] != 3600 || row.Events[2].Run != "r1" {
		t.Fatal(row)
	}
	sp.Body += "\n- [ ] test"
	if row := phaseRow(sp, events, ready); !row.Partial || len(row.Seconds) != 1 {
		t.Fatal(row)
	}
	if row := phaseRow(sp, nil, ready); !row.Partial || len(row.Seconds) != 0 {
		t.Fatal(row)
	}
}

func TestSpecPhasesOverride(t *testing.T) {
	root := activityRepo(t, "tester")
	s := Store{Root: root}
	dir := filepath.Join(root, ".pose", "specs")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "example.md"), []byte("---\nslug: example\nstatus: done\n---\n# Spec: Example\n## 4. Tasks\n- [x] shipped\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", root, "commit", "--allow-empty", "-m", "work", "-m", "POSE-Spec: example").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	got, err := Phases(s).SpecPhases("project")
	if err != nil || got.Partial != 1 || len(got.Specs) != 1 || len(got.Specs[0].Events) != 1 || got.Specs[0].Events[0].Source != activityGit(root, "rev-parse", "HEAD") {
		t.Fatal(got, err)
	}
	stamp := time.Now().Add(-time.Hour).UTC()
	if err := PhaseWrites(s).MarkImplementationReady("example", stamp); err != nil {
		t.Fatal(err)
	}
	got, err = Phases(s).SpecPhases("spec:example")
	if err != nil || len(got.Specs) != 1 || len(got.Specs[0].Events) != 1 || !got.Specs[0].Events[0].At.Equal(stamp) {
		t.Fatal(got, err)
	}
}

func TestSpecPhasesReservations(t *testing.T) {
	events := []ActivityEvent{
		{Kind: settingapi.ActivityRunConcluded, OccurredAt: "2026-12-02T13:00:00Z", Payload: map[string]string{"run": "r1", "status": ReviewRunCompleted}},
		{Kind: settingapi.ActivityReviewDecided, OccurredAt: "2026-12-02T14:00:00Z", Payload: map[string]string{"run": "r1", "decision": "approved-with-reservations"}},
	}
	row := phaseRow(Spec{Slug: "alpha", Body: "## 4. Tasks\n- [x] implemented"}, events, PhasePoint{Phase: "ready", At: time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)})
	if row.Rounds != 1 || row.Seconds["review"] != 7200 || !row.Partial {
		t.Fatal(row)
	}
}

func TestSpecPhasesHistoricalParticipants(t *testing.T) {
	run := ReviewRun{Scope: "roadmap:pilot", BundleID: "b", BundleDigest: "d", RunID: "r", Status: ReviewRunCompleted}
	b := ReviewBundle{BundleID: "b", BundleDigest: "d", Payload: ReviewBundlePayload{Scope: ReviewBundleScope{Ref: run.Scope}, Basis: map[string]string{"alpha": "a", "beta": "b"}}}
	load := func(string) (ReviewBundle, error) { return b, nil }
	owners, partial := phaseParticipants("root", []ReviewRun{run}, load)
	if partial || len(owners[phaseRunKey{"b", "d", "r"}]) != 2 {
		t.Fatal(owners, partial)
	}
	events := map[string][]ActivityEvent{"alpha": {{Kind: settingapi.ActivityReviewDecided, Payload: map[string]string{"bundle": "b", "run": "r", "decision": "approved-with-reservations"}}}}
	a := ReviewAttestation{Run: &ReviewRunReference{RunID: "r"}, BundleID: "b", BundleDigest: "d", Decision: "approved-with-reservations", AttestedAt: "2026-12-02T13:00:00Z"}
	wrong := a
	wrong.BundleDigest = "other"
	addRecordedDecisions(events, owners, []ReviewAttestation{wrong})
	if len(events["beta"]) != 0 {
		t.Fatal("unrelated decision")
	}
	addRecordedDecisions(events, owners, []ReviewAttestation{a, a})
	if len(events["alpha"]) != 1 || len(events["beta"]) != 1 {
		t.Fatal(events)
	}
	b.Payload.Basis = nil
	if got, partial := phaseParticipants("root", []ReviewRun{run}, load); !partial || len(got) > 0 {
		t.Fatal("invented membership")
	}
}

func TestSpecPhasesSealedChildren(t *testing.T) {
	run := ReviewRun{Scope: "roadmap:pilot", BundleID: "parent", BundleDigest: "d", RunID: "r", Status: ReviewRunCompleted}
	bundles := map[string]ReviewBundle{}
	add := func(id, scope string, children ...ReviewBundleChild) ReviewBundleChild {
		bundles[id] = ReviewBundle{BundleID: id, BundleDigest: "d", Payload: ReviewBundlePayload{Scope: ReviewBundleScope{Ref: scope}, Children: children}}
		return ReviewBundleChild{Scope: scope, BundleID: id, BundleDigest: "d"}
	}
	local := add("local", "spec:alpha")
	group := add("group", "milestone:pilot/first", local)
	add("parent", run.Scope, group)
	load := func(id string) (ReviewBundle, error) { return bundles[id], nil }
	for _, federated := range []bool{false, true} {
		if federated {
			b := bundles["parent"]
			b.Payload.FederatedManifest = &FederatedRoadmapManifest{Digest: "foreign"}
			b.Payload.Basis = map[string]string{"foreign": "external"}
			bundles["parent"] = b
		}
		owners, partial := phaseParticipants("root", []ReviewRun{run}, load)
		got := owners[phaseRunKey{"parent", "d", "r"}]
		if !partial || len(got) != 1 || got[0] != "alpha" {
			t.Fatal(owners, partial)
		}
	}
	local.BundleDigest = "changed"
	add("group", group.Scope, local)
	if got, partial := phaseParticipants("root", []ReviewRun{run}, load); !partial || len(got) > 0 {
		t.Fatal("accepted changed child", got)
	}
	group = add("group", "milestone:other/first", add("local", "spec:alpha"))
	add("parent", run.Scope, group)
	if got, partial := phaseParticipants("root", []ReviewRun{run}, load); !partial || len(got) > 0 {
		t.Fatal("accepted another roadmap", got)
	}
}

func TestSpecPhasesExternalMembership(t *testing.T) {
	m := FederatedRoadmapManifest{SchemaVersion: 1, Ready: true, Coordinator: ArtifactRef{Project: "root", Kind: "roadmap", Slug: "pilot"}}
	for _, rel := range []string{"ownership", "prerequisite"} {
		id := ArtifactRef{Project: "child", Kind: "spec", Slug: rel}
		m.Dependencies = append(m.Dependencies, FederatedDependency{Identity: id, Ref: id.String(), Relationship: rel, SourceRevision: strings.Repeat("a", 40), SourceDigest: "sha256:" + strings.Repeat("b", 64)})
	}
	m.Digest = canonicalFederatedDigest(m)
	b := ReviewBundle{BundleID: "b", BundleDigest: "d", Payload: ReviewBundlePayload{Scope: ReviewBundleScope{Ref: "roadmap:pilot"}, FederatedManifest: &m}}
	members := sealedExternalParticipants("root", b)
	if len(members) != 1 || members[0].Member != "xref:child/spec:ownership" {
		t.Fatal(members)
	}
	run := ReviewRun{BundleID: "b", BundleDigest: "d", Scope: "roadmap:pilot", RunID: "r", Status: ReviewRunCompleted}
	stale := run
	stale.BundleDigest = "stale"
	got := externalPhaseRuns([]ReviewRun{run, run, stale}, map[string][]ExternalParticipation{"b@d": members})
	if len(got) != 1 || got[0].Run != "r" {
		t.Fatal(got)
	}
	m.Dependencies[0].Identity.Project = "other"
	if len(sealedExternalParticipants("root", b)) != 0 {
		t.Fatal("changed manifest accepted")
	}
}

func TestSpecPhasesNestedBasis(t *testing.T) {
	milestone := ReviewBundle{BundleID: "group", BundleDigest: "digest", Payload: ReviewBundlePayload{Scope: ReviewBundleScope{Ref: "milestone:pilot/first"}, Basis: map[string]string{"alpha": "a", "beta": "b"}}}
	parent := ReviewBundle{Payload: ReviewBundlePayload{Scope: ReviewBundleScope{Ref: "roadmap:pilot"}, Children: []ReviewBundleChild{{Scope: milestone.Payload.Scope.Ref, BundleID: "group", BundleDigest: "digest"}}}}
	check := func(budget int) string {
		return strings.Join(sealedPhaseChildren(parent, func(string) (ReviewBundle, error) { return milestone, nil }, &budget), ",")
	}
	if check(3) != "alpha,beta" || check(2) != "" {
		t.Fatal("incorrect nested census")
	}
	milestone.Payload.FederatedManifest = &FederatedRoadmapManifest{}
	if check(3) != "" {
		t.Fatal("accepted unqualified federated basis")
	}
	milestone.Payload.FederatedManifest = nil
	milestone.Payload.Children = []ReviewBundleChild{{Scope: "spec:alpha"}}
	if check(3) != "" {
		t.Fatal("ignored incomplete child")
	}
	milestone.Payload.Children = nil
	milestone.Payload.Basis["beta"] = ""
	if check(3) != "" {
		t.Fatal("accepted incomplete basis")
	}
}

func TestSpecPhasesSealedLocalOwnership(t *testing.T) {
	t.Parallel()
	m := FederatedRoadmapManifest{SchemaVersion: 1, Ready: true, Coordinator: ArtifactRef{Project: "root", Kind: "roadmap", Slug: "pilot"}}
	for _, project := range []string{"root", "foreign"} {
		id := ArtifactRef{Project: project, Kind: "spec", Slug: project}
		m.Dependencies = append(m.Dependencies, FederatedDependency{Identity: id, Ref: id.String(), Relationship: "ownership", SourceRevision: strings.Repeat("a", 40), SourceDigest: "sha256:" + strings.Repeat("b", 64)})
	}
	m.Digest = canonicalFederatedDigest(m)
	run := ReviewRun{Scope: "roadmap:pilot", BundleID: "b", BundleDigest: "d", RunID: "r", Status: ReviewRunCompleted}
	b := ReviewBundle{BundleID: "b", BundleDigest: "d", Payload: ReviewBundlePayload{Scope: ReviewBundleScope{Ref: run.Scope}, FederatedManifest: &m}}
	read := func() string {
		owners, partial := phaseParticipants("root", []ReviewRun{run}, func(string) (ReviewBundle, error) { return b, nil })
		if !partial {
			t.Fatal("inferred complete history")
		}
		return strings.Join(owners[phaseRunKey{"b", "d", "r"}], ",")
	}
	if read() != "root" {
		t.Fatal("local membership lost")
	}
	budget := 1
	if len(sealedLocalOwnership("root", b, &budget)) != 0 {
		t.Fatal("over budget")
	}
	b.Payload.Children = []ReviewBundleChild{{Scope: "milestone:pilot/first"}}
	if read() != "" {
		t.Fatal("broken child chain bypassed")
	}
	b.Payload.Children = nil
	m.Dependencies[0].Relationship = "prerequisite"
	m.Digest = ""
	m.Digest = canonicalFederatedDigest(m)
	if read() != "" {
		t.Fatal("prerequisite counted")
	}
}

// Commits after the first review round correct findings or close the spec, so
// they date neither the implementation nor an interval before the review.
func TestSpecPhasesInferredFromCommits(t *testing.T) {
	day := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	commit := func(hour int, sha string) PhasePoint {
		at := day.Add(time.Duration(hour) * time.Hour)
		return PhasePoint{At: at, Source: sha, Inferred: true, day: at.Format(time.DateOnly)}
	}
	event := func(kind string, hour int) ActivityEvent {
		return ActivityEvent{Kind: kind, OccurredAt: day.Add(time.Duration(hour) * time.Hour).Format(time.RFC3339), Payload: map[string]string{"run": "r1", "decision": "approved", "status": ReviewRunCompleted}}
	}
	sp := Spec{Slug: "work", Status: "done", CompletedAt: "2026-12-03", Body: "## 4. Tasks\n- [x] done\n"}
	commits := []PhasePoint{commit(1, "first"), commit(5, "ready"), commit(12, "fix"), commit(26, "close"), commit(50, "later")}
	events := []ActivityEvent{event(settingapi.ActivitySpecStarted, 0), event(settingapi.ActivityRunConcluded, 10), event(settingapi.ActivityReviewDecided, 20)}
	row := phaseRow(sp, events, commits...)
	if row.Partial || row.Seconds["implementation"] != 5*3600 || row.Seconds["review"] != 15*3600 || row.Seconds["closeout"] != 6*3600 {
		t.Fatal(row)
	}
	for _, e := range row.Events {
		if e.Inferred != (e.Phase == "ready" || e.Phase == "closed") {
			t.Fatal("inference is not told from observation", e)
		}
	}
	recorded := phaseRow(sp, append(events, event(settingapi.ActivitySpecClosed, 22)), commits...)
	if recorded.Seconds["closeout"] != 2*3600 {
		t.Fatal("a commit replaced the recorded close", recorded)
	}
	// No commit on the declared day, one before the acceptance, or an open spec
	// leave the close unknown.
	for _, c := range []struct {
		sp      Spec
		commits []PhasePoint
	}{
		{Spec{Status: "done", CompletedAt: "2026-12-09", Body: sp.Body}, commits},
		{Spec{Status: "done", CompletedAt: "2026-12-02", Body: sp.Body}, commits[:3]},
		{Spec{Status: "in-progress", CompletedAt: "2026-12-03", Body: sp.Body}, commits},
	} {
		if row := phaseRow(c.sp, events, c.commits...); !row.Partial || row.Seconds["closeout"] != 0 {
			t.Fatal(row)
		}
	}
	// Every commit follows the review: the order stays wrong and no interval is made up.
	if row := phaseRow(sp, events, commits[3:]...); !row.Partial || row.Seconds["review"] != 0 {
		t.Fatal(row)
	}
}

// A milestone of one member is sealed as that member. A parent whose resolved
// members cover its sealed basis leaves nothing partial.
func TestSpecPhasesMilestoneOfOneMember(t *testing.T) {
	run := ReviewRun{Scope: "roadmap:pilot", BundleID: "parent", BundleDigest: "d", RunID: "r", Status: ReviewRunCompleted}
	seal := func(id, scope string) ReviewBundle {
		return ReviewBundle{BundleID: id, BundleDigest: "d", Payload: ReviewBundlePayload{Scope: ReviewBundleScope{Ref: scope}}}
	}
	bundles := map[string]ReviewBundle{"one": seal("one", "spec:alpha")}
	parent := seal("parent", run.Scope)
	parent.Payload.FederatedManifest = &FederatedRoadmapManifest{SchemaVersion: 1}
	parent.Payload.Children = []ReviewBundleChild{{Scope: "milestone:pilot/one", BundleID: "one", BundleDigest: "d"}}
	check := func(basis map[string]string) ([]string, bool) {
		parent.Payload.Basis = basis
		bundles["parent"] = parent
		owners, partial := phaseParticipants("root", []ReviewRun{run}, func(id string) (ReviewBundle, error) { return bundles[id], nil })
		return owners[phaseRunKey{"parent", "d", "r"}], partial
	}
	if got, partial := check(map[string]string{"alpha": "a"}); strings.Join(got, ",") != "alpha" || partial {
		t.Fatal(got, partial)
	}
	if got, partial := check(map[string]string{"alpha": "a", "exempt": "b"}); strings.Join(got, ",") != "alpha" || !partial {
		t.Fatal("a member with no sealed child was taken for covered", got, partial)
	}
	if got, partial := check(map[string]string{"other": "a"}); len(got) != 0 || !partial {
		t.Fatal("a member the parent did not seal was accepted", got, partial)
	}
}
