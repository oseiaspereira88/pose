package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// groupInstance is dispatchInstance with a second in-progress spec, beta,
// implemented in a later commit of its own: each bundle's checkout is its own
// change set's head, and both are sealed from one validation run (review
// round 2, N3).
func groupInstance(t *testing.T) string {
	t.Helper()
	root := dispatchInstanceWith(t, func(root string, git func(args ...string) string) {
		writeCloseoutCLIFile(t, root, ".pose/specs/beta/spec.md", "---\nslug: beta\nstatus: in-progress\ncreated_at: 2026-08-02\ncompleted_at:\n---\n\n# Spec: beta\n\n## 2. Requirements\n- R1: works\n\n## 6. Validation\n\n### Requirement trace\n- R1 [satisfied] test:TestFixture\n")
		git("add", "-A")
	})
	writeCloseoutCLIFile(t, root, "pose-mcp/beta.go", "package posemcp\n")
	groupGit(t, root, "add", "pose-mcp/beta.go")
	groupGit(t, root, "commit", "-q", "-m", "beta", "-m", "POSE-Spec: beta")
	sealBetaOnHead(t, root)
	return root
}

func groupGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// sealBetaOnHead gives beta a change set ending at the current head and seals
// both bundles from one validation result at that head; alpha's change set
// keeps its own, earlier head.
func sealBetaOnHead(t *testing.T, root string) {
	t.Helper()
	head := groupGit(t, root, "rev-parse", "HEAD")
	graphPath := filepath.Join(root, ".pose", "indexes", "delivery-integrity.json")
	var graph posemodel.DeliveryIntegrityGraph
	raw, _ := os.ReadFile(graphPath)
	if err := json.Unmarshal(raw, &graph); err != nil {
		t.Fatal(err)
	}
	sets := []posemodel.ChangeSet{}
	for _, cs := range graph.ChangeSets {
		if cs.Spec != "beta" {
			sets = append(sets, cs)
		}
	}
	graph.ChangeSets = append(sets, posemodel.ChangeSet{ID: "cs-beta", Spec: "beta", Selector: "trailers:beta", Base: head + "^", Head: head, ResolvedBase: groupGit(t, root, "rev-parse", head+"^"), ResolvedHead: head, Commits: []string{head},
		Paths: []posemodel.ObservedPath{{Action: "created", Path: "pose-mcp/beta.go"}}, DiffDigest: "sha256:3333333333333333333333333333333333333333333333333333333333333333"})
	graph.Reverse["pose-mcp/beta.go"] = []string{"beta"}
	for i := range graph.ValidationResults {
		graph.ValidationResults[i].GitHead = head
	}
	raw, _ = json.Marshal(graph)
	writeCloseoutCLIFile(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	for _, scope := range []string{"spec:alpha", "spec:beta"} {
		if code, out := runPose(t, root, "review", "bundle", scope, "--seal"); code != 0 {
			t.Fatalf("seal %s: %s", scope, out)
		}
	}
}

func groupRun(t *testing.T, root, scope, group string) posemodel.ReviewRun {
	t.Helper()
	code, out, errOut := runPoseSplit(t, root, "delegate", "review", scope, "--agent", "rounder", "--group", group, "--json", "--reason", "group review")
	var doc map[string]any
	if json.Unmarshal([]byte(out), &doc) != nil || doc["status"] != "completed" {
		t.Fatalf("group run %s: %d %s %s", scope, code, out, errOut)
	}
	return runRecord(t, root, doc["run"].(string))
}

// Spec pose-review-groups-share-a-session R3: the first member of a group
// opens a session; the next member's first round continues it, told that it
// reviews another scope on its own evidence; a later round of a member follows
// its own scope's thread.
func TestReviewGroupMembersContinueOneSession(t *testing.T) {
	root := groupInstance(t)
	agent := strings.Replace(roundsAgent("rounder", "other", false), `in=$(cat); echo \"session: rounds-sess-01\";`, `in=$(cat); echo \"session: rounds-sess-01\"; printf '%s' \"$in\" | grep -q '## Review group' \u0026\u0026 echo GROUP-SECTION;`, -1)
	if !strings.Contains(agent, "GROUP-SECTION") {
		t.Fatal("the group agent was not built")
	}
	writeDelegation(t, root, delegationPolicy(agent))

	// The dry run shows the session the member would use.
	first := groupRun(t, root, "spec:alpha", "g1")
	if code, out, _ := runPoseSplit(t, root, "delegate", "review", "spec:beta", "--agent", "rounder", "--group", "g1", "--dry-run", "--json"); code != 0 || !strings.Contains(out, `"mode": "continued"`) || !strings.Contains(out, "{session}") {
		t.Fatalf("the dry run hides the continuation: %d %s", code, out)
	}
	if first.Group != "g1" || first.Thread != nil || strings.Contains(first.Output, "RESUMED-") {
		t.Fatalf("the first member: group=%q thread=%+v output=%q", first.Group, first.Thread, first.Output)
	}
	second := groupRun(t, root, "spec:beta", "g1")
	if first.SealedCommit == second.SealedCommit {
		t.Fatalf("the members share a checkout commit %s; the fixture must give each its own", first.SealedCommit)
	}
	if second.Group != "g1" || second.Round != 1 || second.Thread == nil || second.Thread.Mode != posemodel.ReviewThreadContinued || second.Thread.From != first.RunID || !strings.Contains(second.Output, "RESUMED-") {
		t.Fatalf("the second member did not continue the session: group=%q round=%d thread=%+v output=%q", second.Group, second.Round, second.Thread, second.Output)
	}
	// The group section is engine-authored brief text, not an implementer
	// note (review round 1, group-note-authority): the agent read it on stdin.
	if strings.Contains(second.BriefNotes, "Review group") || !strings.Contains(second.Output, "GROUP-SECTION") || strings.Contains(first.Output, "GROUP-SECTION") {
		t.Fatalf("the group section: notes=%q first=%q second=%q", second.BriefNotes, first.Output, second.Output)
	}
	if code, out := runPose(t, root, "review", "verify", "spec:beta"); !strings.Contains(out, "continued session from "+first.RunID) {
		t.Fatalf("verify does not show the group lineage: %d %s", code, out)
	}

	// Another commit: the checkout the session read is not this bundle's.
	out, err := exec.Command("git", "-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "later").CombinedOutput()
	if err != nil {
		t.Fatalf("commit: %v %s", err, out)
	}
	sealBetaOnHead(t, root)
	// beta's new bundle is its scope's round 2: the scope's own thread
	// decides, as without a group.
	// The group's latest run is then alpha's second round; beta's second round
	// still follows its own scope's thread (review round 7,
	// later-round-uses-group-head).
	alphaAgain := groupRun(t, root, "spec:alpha", "g1")
	if alphaAgain.Round != 2 || alphaAgain.Thread == nil || alphaAgain.Thread.From != first.RunID {
		t.Fatalf("alpha's second round: round=%d thread=%+v", alphaAgain.Round, alphaAgain.Thread)
	}
	third := groupRun(t, root, "spec:beta", "g1")
	if third.Round != 2 || third.Thread == nil || third.Thread.Mode != posemodel.ReviewThreadContinued || third.Thread.From != second.RunID {
		t.Fatalf("a later round of a member did not follow its own scope's thread: round=%d thread=%+v", third.Round, third.Thread)
	}
	// A group name that is not a slug, or an empty one, is refused before
	// anything runs (review round 1, group-empty-name).
	for _, name := range []string{"Not A Slug", ""} {
		if code, out, errOut := runPoseSplit(t, root, "delegate", "review", "spec:alpha", "--agent", "rounder", "--group="+name, "--json"); code == 0 || !strings.Contains(out+errOut, "--group takes a slug") {
			t.Fatalf("group %q ran: %d %s %s", name, code, out, errOut)
		}
	}
}

// R1: pose review groups proposes the in-progress specs' groups with the
// command that runs each member.
func TestReviewGroupsProposesTheCommands(t *testing.T) {
	root := groupInstance(t)
	code, out := runPose(t, root, "review", "groups")
	if code != 0 || !strings.Contains(out, "pose delegate review spec:alpha --group review-") || !strings.Contains(out, "pose delegate review spec:beta --group review-") {
		t.Fatalf("groups: %d %s", code, out)
	}
	code, out = runPose(t, root, "review", "groups", "--json")
	if code != 0 || !strings.Contains(out, `"schema": "pose.review.groups/v1"`) || !strings.Contains(out, `"commands"`) {
		t.Fatalf("groups --json: %d %s", code, out)
	}
}

// Review round 2, N11: a failure that stops the proposal is a JSON document
// under --json.
func TestReviewGroupsReportsFailuresAsJSON(t *testing.T) {
	root := groupInstance(t)
	writeCloseoutCLIFile(t, root, ".pose/policy/artifacts.json", "{")
	code, out := runPose(t, root, "review", "groups", "--json")
	if code == 0 || !strings.Contains(out, `"schema": "pose.review.groups/v1"`) || !strings.Contains(out, `"error"`) {
		t.Fatalf("a failure without its document: %d %s", code, out)
	}
}

// Review round 4, group-stale-dispatch: a member planned against the group's
// last run starts a new session when another member completes before it is
// dispatched.
func TestReviewGroupMemberDispatchedAfterAnotherCompletesStartsFresh(t *testing.T) {
	root := groupInstance(t)
	writeDelegation(t, root, delegationPolicy(roundsAgent("rounder", "other", false)))
	first := groupRun(t, root, "spec:alpha", "g1")
	store := posemodel.Store{Root: root}
	member, err := store.ReviewGroupMemberOf("g1")
	if err != nil || member.Prior == nil || member.Prior.RunID != first.RunID {
		t.Fatalf("member: %+v %v", member, err)
	}
	plan, err := store.PlanReviewDispatchInGroup("spec:beta", "review", "", "rounder", member, "group review")
	if err != nil || plan.Thread() == nil || plan.Thread().Mode != posemodel.ReviewThreadContinued {
		t.Fatalf("plan: %+v %v", plan.Thread(), err)
	}
	// Another member of the group completes meanwhile.
	again := groupRun(t, root, "spec:alpha", "g1")
	if again.RunID == first.RunID {
		t.Fatal("no new run")
	}
	run, err := store.RunReviewDispatch(plan, time.Now)
	if err != nil || run.Thread == nil || run.Thread.Mode != posemodel.ReviewThreadNew || !strings.Contains(run.Thread.Reason, "changed after this run was planned") || strings.Contains(run.Output, "RESUMED-") {
		t.Fatalf("a stale predecessor was resumed: %v %+v %q", err, run.Thread, run.Output)
	}
	if code, out := runPose(t, root, "review", "verify", "spec:beta"); strings.Contains(out, "transmitted bytes differ") || strings.Contains(out, "command template differs") {
		t.Fatalf("the new session's provenance does not verify: %d %s", code, out)
	}
}

// Review round 8, group-r7-resume-publication-gap: the resume of an
// interrupted member that continued the group's session claims that session,
// and a session another run holds refuses the resume.
func TestReviewGroupResumeClaimsTheSession(t *testing.T) {
	root := groupInstance(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	marker := filepath.Join(t.TempDir(), "stopped")
	agent := strings.Replace(roundsAgent("rounder", "other", false), `"session": {`, `"limit": {"exit_codes": [75]}, "session": {`, 1)
	agent = strings.ReplaceAll(agent, `[ -n \"$1\" ] \u0026\u0026 echo RESUMED-$1;`, `[ -n \"$1\" ] \u0026\u0026 [ ! -e `+marker+` ] \u0026\u0026 touch `+marker+` \u0026\u0026 echo partial \u0026\u0026 exit 75;`)
	if !strings.Contains(agent, marker) {
		t.Fatal("the limited agent was not built")
	}
	writeDelegation(t, root, delegationPolicy(agent))
	first := groupRun(t, root, "spec:alpha", "g1")
	code, out, errOut := runPoseSplit(t, root, "delegate", "review", "spec:beta", "--agent", "rounder", "--group", "g1", "--json", "--reason", "group review")
	var stopped map[string]any
	if json.Unmarshal([]byte(out), &stopped) != nil || stopped["status"] != "interrupted" {
		t.Fatalf("the member did not stop: %d %s %s", code, out, errOut)
	}
	// Another run holds the group's session.
	claim := filepath.Join(tmp, "pose-review-session-"+strings.TrimPrefix(first.SessionDigest, "sha256:")[:32]+".claim")
	if err := os.WriteFile(claim, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runPoseSplit(t, root, "delegate", "resume", stopped["run"].(string), "--json")
	if code == 0 || !strings.Contains(out+errOut, "held by another run of the group") {
		t.Fatalf("a resume ran on a held session: %d %s %s", code, out, errOut)
	}
	// The refusal reserved nothing: once the claim is gone the member resumes
	// (review round 9, group-r8-resume-consumes-retry).
	if err := os.Remove(claim); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runPoseSplit(t, root, "delegate", "resume", stopped["run"].(string), "--json")
	var resumed map[string]any
	if json.Unmarshal([]byte(out), &resumed) != nil || resumed["status"] != "completed" {
		t.Fatalf("the member could not resume after the claim was released: %d %s %s", code, out, errOut)
	}
}

// Review round 10: a later round of a scope does not resume a session a group
// member saw refused (group-r9-own-round-retries-refused-session), and a member
// of a group whose earlier runs never completed says why it starts a new
// session (group-r9-no-completed-member-reason).
func TestReviewGroupRefusalsAndUncompletedGroups(t *testing.T) {
	root := groupInstance(t)
	marker := filepath.Join(t.TempDir(), "refused")
	agent := strings.ReplaceAll(roundsAgent("rounder", "other", false), `[ -n \"$1\" ] \u0026\u0026 echo RESUMED-$1;`, `[ -n \"$1\" ] \u0026\u0026 [ ! -e `+marker+` ] \u0026\u0026 touch `+marker+` \u0026\u0026 exit 1; [ -n \"$1\" ] \u0026\u0026 echo RESUMED-$1;`)
	if !strings.Contains(agent, marker) {
		t.Fatal("the refusing agent was not built")
	}
	writeDelegation(t, root, delegationPolicy(agent))
	first := groupRun(t, root, "spec:alpha", "g1")
	code, out, errOut := runPoseSplit(t, root, "delegate", "review", "spec:beta", "--agent", "rounder", "--group", "g1", "--json", "--reason", "group review")
	var refused map[string]any
	if json.Unmarshal([]byte(out), &refused) != nil || refused["status"] != "failed" {
		t.Fatalf("the continued member was not refused: %d %s %s", code, out, errOut)
	}
	groupGit(t, root, "commit", "-q", "--allow-empty", "-m", "later")
	sealBetaOnHead(t, root)
	second := groupRun(t, root, "spec:alpha", "g1")
	if second.Round != 2 || second.Thread == nil || second.Thread.Mode != posemodel.ReviewThreadNew || !strings.Contains(second.Thread.Reason, refused["run"].(string)) || strings.Contains(second.Output, "RESUMED-") {
		t.Fatalf("alpha's next round resumed a refused session: round=%d thread=%+v output=%q (first %s)", second.Round, second.Thread, second.Output, first.RunID)
	}

	// A group whose only run failed: the next member says why it is cold.
	root = groupInstance(t)
	failing := strings.Replace(roundsAgent("failer", "other", false), `in=$(cat);`, `in=$(cat); exit 1;`, -1)
	writeDelegation(t, root, delegationPolicy(failing, roundsAgent("rounder", "other", false)))
	if code, out, errOut := runPoseSplit(t, root, "delegate", "review", "spec:alpha", "--agent", "failer", "--group", "g3", "--json", "--reason", "group review"); code == 0 {
		t.Fatalf("the failing member passed: %s %s", out, errOut)
	}
	next := groupRun(t, root, "spec:beta", "g3")
	if next.Thread == nil || next.Thread.Mode != posemodel.ReviewThreadNew || !strings.Contains(next.Thread.Reason, "none of the group's") {
		t.Fatalf("a member after an uncompleted group gave no reason: %+v", next.Thread)
	}
}
