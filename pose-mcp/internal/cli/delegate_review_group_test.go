package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/delegation"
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

// ordinaryRun reviews a scope without a group, as rounds of a scope run.
func ordinaryRun(t *testing.T, root, scope string) posemodel.ReviewRun {
	t.Helper()
	code, out, errOut := runPoseSplit(t, root, "delegate", "review", scope, "--agent", "rounder", "--json", "--reason", "next round")
	var doc map[string]any
	if json.Unmarshal([]byte(out), &doc) != nil || doc["status"] != "completed" {
		t.Fatalf("run %s: %d %s %s", scope, code, out, errOut)
	}
	return runRecord(t, root, doc["run"].(string))
}

// runGroup runs a review group's members in order in one process and returns
// each member's last run, by scope.
func runGroup(t *testing.T, root, agent, group string, scopes ...string) (map[string]posemodel.ReviewRun, int) {
	t.Helper()
	args := append([]string{"delegate", "review", "--agent", agent, "--group", group, "--reason", "group review", "--json"}, scopes...)
	code, _, _ := runPoseSplit(t, root, args...)
	runs, _ := posemodel.ReviewRuns(posemodel.Store{Root: root}).ListReviewRuns("")
	out := map[string]posemodel.ReviewRun{}
	for _, r := range runs {
		if r.Group == group && (out[r.Scope].RunID == "" || r.StartedAt > out[r.Scope].StartedAt) {
			out[r.Scope] = r
		}
	}
	return out, code
}

func groupSectionAgent(t *testing.T) string {
	t.Helper()
	agent := strings.Replace(roundsAgent("rounder", "other", false), `in=$(cat); echo \"session: rounds-sess-01\";`, `in=$(cat); echo \"session: rounds-sess-01\"; printf '%s' \"$in\" | grep -q '## Review group' \u0026\u0026 echo GROUP-SECTION;`, -1)
	if !strings.Contains(agent, "GROUP-SECTION") {
		t.Fatal("the group agent was not built")
	}
	return agent
}

// Spec pose-review-groups-share-a-session R3, D16: one process runs a group's
// members in order; the first opens a session, the next continues it and is
// told, as engine text, that it reviews another scope; a member run on its own
// records its group and opens its own session; a later round of a member
// follows its own scope's thread.
func TestReviewGroupMembersContinueOneSession(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	writeDelegation(t, root, delegationPolicy(groupSectionAgent(t)))

	runs, code := runGroup(t, root, "rounder", "g1", "spec:alpha", "spec:beta")
	first, second := runs["spec:alpha"], runs["spec:beta"]
	if code != 0 || first.Status != posemodel.ReviewRunCompleted || second.Status != posemodel.ReviewRunCompleted {
		t.Fatalf("the group run: %d %+v %+v", code, first, second)
	}
	if first.Group != "g1" || first.Thread != nil || strings.Contains(first.Output, "RESUMED-") || strings.Contains(first.Output, "GROUP-SECTION") {
		t.Fatalf("the first member: group=%q thread=%+v output=%q", first.Group, first.Thread, first.Output)
	}
	if first.SealedCommit == second.SealedCommit {
		t.Fatalf("the members share a checkout commit %s; the fixture must give each its own", first.SealedCommit)
	}
	if second.Group != "g1" || second.Round != 1 || second.Thread == nil || second.Thread.Mode != posemodel.ReviewThreadContinued || second.Thread.From != first.RunID || !strings.Contains(second.Output, "RESUMED-") {
		t.Fatalf("the second member did not continue the session: group=%q round=%d thread=%+v output=%q", second.Group, second.Round, second.Thread, second.Output)
	}
	if strings.Contains(second.BriefNotes, "Review group") || !strings.Contains(second.Output, "GROUP-SECTION") {
		t.Fatalf("the group section: notes=%q output=%q", second.BriefNotes, second.Output)
	}
	if code, out := runPose(t, root, "review", "verify", "spec:beta"); !strings.Contains(out, "continued session from "+first.RunID) {
		t.Fatalf("verify does not show the group lineage: %d %s", code, out)
	}

	// A member run on its own records its group and never continues the
	// group's session (D16).
	alone := groupRun(t, root, "spec:beta", "g1")
	if alone.Group != "g1" || alone.Thread != nil || strings.Contains(alone.Output, "RESUMED-") {
		t.Fatalf("a member run on its own continued a session: %+v %q", alone.Thread, alone.Output)
	}

	// A later round of a member follows its own scope's thread, but beta
	// advanced alpha's session in the group: alpha's next round opens a new
	// session and says why (review round 15).
	groupGit(t, root, "commit", "-q", "--allow-empty", "-m", "later")
	sealBetaOnHead(t, root)
	again := ordinaryRun(t, root, "spec:alpha")
	if again.Round != 2 || again.Thread == nil || again.Thread.Mode != posemodel.ReviewThreadNew || !strings.Contains(again.Thread.Reason, second.RunID) || strings.Contains(again.Output, "RESUMED-") {
		t.Fatalf("alpha's second round resumed a session beta advanced: round=%d thread=%+v", again.Round, again.Thread)
	}
	// A member run on its own with --group opens its own session in a later
	// round too (review round 22).
	groupGit(t, root, "commit", "-q", "--allow-empty", "-m", "later still")
	sealBetaOnHead(t, root)
	if alone := groupRun(t, root, "spec:beta", "g1"); alone.Thread == nil || alone.Thread.Mode != posemodel.ReviewThreadNew || !strings.Contains(alone.Thread.Reason, "on its own") || strings.Contains(alone.Output, "RESUMED-") {
		t.Fatalf("a member run on its own resumed a session: %+v %q", alone.Thread, alone.Output)
	}

	// A group name that is not a slug, or an empty one, is refused before
	// anything runs.
	for _, name := range []string{"Not A Slug", ""} {
		if code, out, errOut := runPoseSplit(t, root, "delegate", "review", "spec:alpha", "--agent", "rounder", "--group="+name, "--json"); code == 0 || !strings.Contains(out+errOut, "--group takes a slug") {
			t.Fatalf("group %q ran: %d %s %s", name, code, out, errOut)
		}
	}
}

// R1: pose review groups proposes the in-progress specs' groups with the
// command that runs each group.
func TestReviewGroupsProposesTheCommands(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	code, out := runPose(t, root, "review", "groups")
	if code != 0 || !strings.Contains(out, "pose delegate review --group review-") || !strings.Contains(out, "spec:alpha") || !strings.Contains(out, "spec:beta") {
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
	t.Parallel()
	root := groupInstance(t)
	writeCloseoutCLIFile(t, root, ".pose/policy/artifacts.json", "{")
	code, out := runPose(t, root, "review", "groups", "--json")
	if code == 0 || !strings.Contains(out, `"schema": "pose.review.groups/v1"`) || !strings.Contains(out, `"error"`) {
		t.Fatalf("a failure without its document: %d %s", code, out)
	}
	// A malformed project identity is reported, never a silent proposal
	// without this project's qualified dependencies (review round 21).
	root = groupInstance(t)
	writeCloseoutCLIFile(t, root, ".pose/project.json", "{")
	code, out = runPose(t, root, "review", "groups", "--json")
	// Since admission reads the declaration fresh (batch round 16 of
	// pose-instance-path-resolver, P2-N1), the malformed file is refused
	// there first.
	if code == 0 || (!strings.Contains(out, "project identity cannot be resolved") && !strings.Contains(out, "declares a layout_version that is not a supported")) {
		t.Fatalf("a malformed identity passed: %d %s", code, out)
	}
}

// A later round of a scope does not resume a session a group member saw
// refused (review round 10), and a member after one that did not complete
// says why it starts a new session.
func TestReviewGroupRefusalsAndUncompletedMembers(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	marker := filepath.Join(t.TempDir(), "refused")
	agent := strings.ReplaceAll(roundsAgent("rounder", "other", false), `[ -n \"$1\" ] \u0026\u0026 echo RESUMED-$1;`, `[ -n \"$1\" ] \u0026\u0026 [ ! -e `+marker+` ] \u0026\u0026 touch `+marker+` \u0026\u0026 exit 1; [ -n \"$1\" ] \u0026\u0026 echo RESUMED-$1;`)
	if !strings.Contains(agent, marker) {
		t.Fatal("the refusing agent was not built")
	}
	writeDelegation(t, root, delegationPolicy(agent))
	runs, _ := runGroup(t, root, "rounder", "g1", "spec:alpha", "spec:beta")
	// R3 (batch review round 6): the refused continuation stays recorded and
	// the member is reviewed again in a new session.
	all, _ := posemodel.ReviewRuns(posemodel.Store{Root: root}).ListReviewRuns("")
	var refused posemodel.ReviewRun
	for _, r := range all {
		if r.Scope == "spec:beta" && r.Status == posemodel.ReviewRunFailed && r.Thread != nil && r.Thread.Mode == posemodel.ReviewThreadContinued {
			refused = r
		}
	}
	if refused.RunID == "" {
		t.Fatalf("the refused continuation was not recorded: %+v", all)
	}
	fresh := runs["spec:beta"]
	if fresh.RunID == refused.RunID || fresh.Status == posemodel.ReviewRunFailed || fresh.Thread == nil || fresh.Thread.Mode != posemodel.ReviewThreadNew || !strings.Contains(fresh.Thread.Reason, refused.RunID) {
		t.Fatalf("the refused member was not reviewed in a new session: %+v", fresh)
	}
	groupGit(t, root, "commit", "-q", "--allow-empty", "-m", "later")
	sealBetaOnHead(t, root)
	second := ordinaryRun(t, root, "spec:alpha")
	if second.Round != 2 || second.Thread == nil || second.Thread.Mode != posemodel.ReviewThreadNew || !strings.Contains(second.Thread.Reason, refused.RunID) || strings.Contains(second.Output, "RESUMED-") {
		t.Fatalf("alpha's next round resumed a refused session: round=%d thread=%+v output=%q", second.Round, second.Thread, second.Output)
	}

	// The first member fails: the next one says why it starts a new session.
	root = groupInstance(t)
	failing := strings.Replace(roundsAgent("rounder", "other", false), `in=$(cat);`, `in=$(cat); printf '%s' \"$in\" | grep -q 'review of spec:alpha' \u0026\u0026 exit 1;`, -1)
	writeDelegation(t, root, delegationPolicy(failing))
	runs, _ = runGroup(t, root, "rounder", "g3", "spec:alpha", "spec:beta")
	if runs["spec:alpha"].Status != posemodel.ReviewRunFailed {
		t.Fatalf("the first member did not fail: %+v", runs["spec:alpha"])
	}
	next := runs["spec:beta"]
	if next.Thread == nil || next.Thread.Mode != posemodel.ReviewThreadNew || !strings.Contains(next.Thread.Reason, "did not complete") {
		t.Fatalf("a member after a failed one gave no reason: %+v", next.Thread)
	}
}

// Review round 13: one JSON document reports a group; a group dry run is
// refused; a member whose predecessor produced no run says so; a member does
// not continue a session another run continued since; a member that continued
// the group's session is not resumed from another process.
func TestReviewGroupProcessContract(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	writeDelegation(t, root, delegationPolicy(roundsAgent("rounder", "other", false)))
	code, out, errOut := runPoseSplit(t, root, "delegate", "review", "--agent", "rounder", "--group", "g5", "--reason", "group review", "--json", "spec:missing", "spec:beta")
	var doc struct {
		Schema  string           `json:"schema"`
		Members []map[string]any `json:"members"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || doc.Schema != "pose.delegate.group/v1" || len(doc.Members) != 2 || code == 0 {
		t.Fatalf("the group document: %v %d %s %s", err, code, out, errOut)
	}
	runs, _ := posemodel.ReviewRuns(posemodel.Store{Root: root}).ListReviewRuns("")
	var beta posemodel.ReviewRun
	for _, r := range runs {
		if r.Group == "g5" && r.Scope == "spec:beta" {
			beta = r
		}
	}
	if beta.Thread == nil || !strings.Contains(beta.Thread.Reason, "produced no run") {
		t.Fatalf("a member after one with no run gave no reason: %+v", beta.Thread)
	}
	if code, out, errOut := runPoseSplit(t, root, "delegate", "review", "--agent", "rounder", "--group", "g5", "--dry-run", "spec:alpha", "spec:beta"); code == 0 || !strings.Contains(out+errOut, "previews one member") {
		t.Fatalf("a group dry run ran: %d %s %s", code, out, errOut)
	}

	// Another run continued alpha's session since: beta does not continue it.
	root = groupInstance(t)
	writeDelegation(t, root, delegationPolicy(roundsAgent("rounder", "other", false)))
	alpha := groupRun(t, root, "spec:alpha", "g6")
	groupGit(t, root, "commit", "-q", "--allow-empty", "-m", "later")
	sealBetaOnHead(t, root)
	if next := ordinaryRun(t, root, "spec:alpha"); next.Thread == nil || next.Thread.From != alpha.RunID {
		t.Fatalf("alpha's own round: %+v", next.Thread)
	}
	plan, err := posemodel.DispatchPlans(posemodel.Store{Root: root}).PlanReviewDispatchInGroup("spec:beta", "review", "", "rounder", &posemodel.ReviewGroupMember{Group: "g6", Prior: &alpha}, "group review")
	if err != nil || plan.Thread() == nil || plan.Thread().Mode != posemodel.ReviewThreadNew || !strings.Contains(plan.Thread().Reason, "was continued since") {
		t.Fatalf("a member continued a session another run had moved on: %v %+v", err, plan.Thread())
	}

	// A member that continued the group's session is not resumed elsewhere.
	root = groupInstance(t)
	marker := filepath.Join(t.TempDir(), "stopped")
	limited := strings.Replace(roundsAgent("rounder", "other", false), `"session": {`, `"limit": {"exit_codes": [75]}, "session": {`, 1)
	limited = strings.ReplaceAll(limited, `[ -n \"$1\" ] \u0026\u0026 echo RESUMED-$1;`, `[ -n \"$1\" ] \u0026\u0026 [ ! -e `+marker+` ] \u0026\u0026 touch `+marker+` \u0026\u0026 echo partial \u0026\u0026 exit 75;`)
	writeDelegation(t, root, delegationPolicy(limited))
	members, _ := runGroup(t, root, "rounder", "g7", "spec:alpha", "spec:beta")
	stopped := members["spec:beta"]
	if stopped.Status != posemodel.ReviewRunInterrupted {
		t.Fatalf("the continued member did not stop: %+v", stopped)
	}
	if code, out, errOut := runPoseSplit(t, root, "delegate", "resume", stopped.RunID, "--json"); code == 0 || !strings.Contains(out+errOut, "only the process running the group continues") {
		t.Fatalf("a continued member was resumed from another process: %d %s %s", code, out, errOut)
	}
	// The refusal is classified, so a batch seals the member again in a
	// group of its own (batch round 23, R6BatchRecovery).
	if _, perr := posemodel.DispatchPlans(posemodel.Store{Root: root}).PlanReviewResume(stopped.RunID); !errors.Is(perr, posemodel.ErrCrossScopeContinuation) {
		t.Fatalf("R6BatchRecovery: the refusal is not classified: %v", perr)
	}
	// The interrupted beta had already added its review to alpha's session:
	// alpha's next round opens a new one (review round 16).
	groupGit(t, root, "commit", "-q", "--allow-empty", "-m", "later")
	sealBetaOnHead(t, root)
	next := ordinaryRun(t, root, "spec:alpha")
	if next.Thread == nil || next.Thread.Mode != posemodel.ReviewThreadNew || !strings.Contains(next.Thread.Reason, stopped.RunID) {
		t.Fatalf("alpha resumed a session an interrupted member had used: %+v", next.Thread)
	}

	// A cancelled escalation publishes nothing (review round 16).
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if id, err := posemodel.DelegationFor(posemodel.Store{Root: root}).EscalateUnavailableDelegationContext(ctx, "spec:alpha", "review", "no agent", time.Now()); id != "" || !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled escalation published %q: %v", id, err)
	}
}

// Review round 23: in a new group invocation whose members are in a later
// round, the first opens its own session and the next continues that one,
// never a session of an earlier invocation.
func TestReviewGroupLaterRoundsStayInTheirInvocation(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	writeDelegation(t, root, delegationPolicy(roundsAgent("rounder", "other", false)))
	before, _ := runGroup(t, root, "rounder", "r1", "spec:alpha", "spec:beta")
	groupGit(t, root, "commit", "-q", "--allow-empty", "-m", "next round")
	sealBetaOnHead(t, root)
	after, code := runGroup(t, root, "rounder", "r2", "spec:alpha", "spec:beta")
	alpha, beta := after["spec:alpha"], after["spec:beta"]
	if code != 0 || alpha.Round != 2 || beta.Round != 2 {
		t.Fatalf("second invocation: %d %+v %+v", code, alpha, beta)
	}
	if alpha.Thread == nil || alpha.Thread.Mode != posemodel.ReviewThreadNew || strings.Contains(alpha.Output, "RESUMED-") {
		t.Fatalf("the first member resumed an earlier invocation's session: %+v", alpha.Thread)
	}
	if beta.Thread == nil || beta.Thread.Mode != posemodel.ReviewThreadContinued || beta.Thread.From != alpha.RunID || beta.Thread.From == before["spec:beta"].RunID {
		t.Fatalf("the next member did not continue this invocation's session: %+v", beta.Thread)
	}
	// The later-round member's proof replays with the group section it was
	// sent (review round 24).
	if code, out := runPose(t, root, "review", "verify", "spec:beta"); !strings.Contains(out, "continued session from "+alpha.RunID) || strings.Contains(out, "differ") {
		t.Fatalf("the later-round member does not verify: %d %s", code, out)
	}
	// A transcript lost from an unrelated run of the continued scope does not
	// invalidate the member's proof (review round 25).
	if lostT := before["spec:alpha"].TranscriptPath; lostT != "" {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(lostT))); err != nil {
			t.Fatal(err)
		}
		if code, out := runPose(t, root, "review", "verify", "spec:beta"); !strings.Contains(out, "continued session from "+alpha.RunID) || strings.Contains(out, "differ") || strings.Contains(out, "cannot be read") {
			t.Fatalf("a foreign transcript loss invalidated the member: %d %s", code, out)
		}
	} else {
		t.Fatal("the earlier alpha run recorded no transcript")
	}
	// An ordinary next round of the last member does not resume the group's
	// session (review round 24).
	groupGit(t, root, "commit", "-q", "--allow-empty", "-m", "third round")
	sealBetaOnHead(t, root)
	if next := ordinaryRun(t, root, "spec:beta"); next.Thread == nil || next.Thread.Mode != posemodel.ReviewThreadNew || !strings.Contains(next.Thread.Reason, "another scope in review group r2") || strings.Contains(next.Output, "RESUMED-") {
		t.Fatalf("an ordinary round resumed the group's session: %+v", next.Thread)
	}
}

// Batch review round 7, N29-A: only a continuation the agent refused is
// retried in a new session; setup, capture, interruption, containment and a
// run that drafted are not.
func TestOnlyARefusedContinuationIsRetried(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store := posemodel.Store{Root: root}
	// withEvents records the run's normalized events, as the dispatch does.
	withEvents := func(run posemodel.ReviewRun, events ...posemodel.DelegationEvent) posemodel.ReviewRun {
		for i := range events {
			events[i].Version, events[i].Seq = posemodel.DelegationEventSchemaVersion, i+1
		}
		raw := delegation.EncodeDelegationEvents(events)
		path := filepath.Join(root, ".pose", "review-runs", run.RunID+".events.ndjson")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		run.EventsDigest = "sha256:" + hex.EncodeToString(sum[:])
		return run
	}
	refused := withEvents(posemodel.ReviewRun{RunID: "r", Status: posemodel.ReviewRunFailed, ExitCode: 1, Thread: &posemodel.ReviewThread{Mode: posemodel.ReviewThreadContinued}},
		posemodel.DelegationEvent{Kind: posemodel.DelegationEventMessage, Text: "I will not continue this session."})
	if !continuationRefused(store.Root, refused) {
		t.Fatal("a refused continuation was not retried")
	}
	// Batch round 27, G44Refusal: a refusal is shown by an answer, never
	// inferred from a failure with none or with a provider error.
	silent := withEvents(posemodel.ReviewRun{RunID: "s", Status: posemodel.ReviewRunFailed, ExitCode: 1, Thread: &posemodel.ReviewThread{Mode: posemodel.ReviewThreadContinued}})
	providerError := withEvents(posemodel.ReviewRun{RunID: "p", Status: posemodel.ReviewRunFailed, ExitCode: 1, Thread: &posemodel.ReviewThread{Mode: posemodel.ReviewThreadContinued}},
		posemodel.DelegationEvent{Kind: posemodel.DelegationEventMessage, Text: "partial"}, posemodel.DelegationEvent{Kind: posemodel.DelegationEventError, Text: "upstream 500"})
	// Batch round 28, G45-TypedExpiry: the provider's structured error that
	// the resumed session is gone qualifies for a fresh session.
	for i, text := range []string{"Session expired: start a new one", "No conversation found with session ID 1234", "thread 019a not found"} {
		expired := withEvents(posemodel.ReviewRun{RunID: fmt.Sprintf("e%d", i), Status: posemodel.ReviewRunFailed, ExitCode: 1, Thread: &posemodel.ReviewThread{Mode: posemodel.ReviewThreadContinued}},
			posemodel.DelegationEvent{Kind: posemodel.DelegationEventError, Text: text})
		if !continuationRefused(store.Root, expired) {
			t.Errorf("G45-TypedExpiry: %q got no fresh retry", text)
		}
	}
	// Batch round 30, X47 and Y47: the session must be what expired, in
	// either order, and an expiry beside another error is a failure.
	for i, tc := range []struct {
		events []posemodel.DelegationEvent
		retry  bool
	}{
		{[]posemodel.DelegationEvent{{Kind: posemodel.DelegationEventError, Text: "Unknown session"}}, true},
		{[]posemodel.DelegationEvent{{Kind: posemodel.DelegationEventError, Text: "session id abc-123 has expired"}}, true},
		{[]posemodel.DelegationEvent{{Kind: posemodel.DelegationEventError, Text: "Session setup failed: model not found"}}, false},
		{[]posemodel.DelegationEvent{{Kind: posemodel.DelegationEventError, Text: "Session expired"}, {Kind: posemodel.DelegationEventError, Text: "authentication failed"}}, false},
	} {
		run := withEvents(posemodel.ReviewRun{RunID: fmt.Sprintf("x%d", i), Status: posemodel.ReviewRunFailed, ExitCode: 1, Thread: &posemodel.ReviewThread{Mode: posemodel.ReviewThreadContinued}}, tc.events...)
		if got := continuationRefused(store.Root, run); got != tc.retry {
			t.Errorf("X47/Y47: %+v retried=%v, want %v", tc.events, got, tc.retry)
		}
	}
	noEvents := refused
	noEvents.EventsDigest = ""
	for name, run := range map[string]posemodel.ReviewRun{"no answer": silent, "provider error": providerError, "no events": noEvents} {
		if continuationRefused(store.Root, run) {
			t.Errorf("G44Refusal: %s was retried as a refused continuation", name)
		}
	}
	notStarted := refused
	notStarted.Provenance = &posemodel.ReviewRunProvenance{ExecutionState: "not-started"}
	interrupted := refused
	interrupted.Interruption = &posemodel.ReviewInterruption{Cause: "usage-limit"}
	captureLimit := refused
	captureLimit.Safety = &posemodel.ReviewExecutionSafety{ExecutionCause: "capture-incomplete"}
	setup := refused
	setup.ExitCode = -1
	newSession := refused
	newSession.Thread = &posemodel.ReviewThread{Mode: posemodel.ReviewThreadNew}
	drafted := refused
	drafted.Output = "```pose-draft\n{}\n```\n"
	// Batch round 15, RetryUnconfirmedCleanup: a run whose cleanup is not
	// confirmed is never respawned beside.
	uncertain := refused
	uncertain.Safety = &posemodel.ReviewExecutionSafety{}
	uncertain.Safety.Operation.Outcome = posemodel.OutcomeCompleted
	uncertain.Safety.Operation.Unconfirmed = []posemodel.OperationUncertain{{Step: "cleanup", Reason: "the process group could not be confirmed gone"}}
	for name, run := range map[string]posemodel.ReviewRun{"not started": notStarted, "interrupted": interrupted, "capture limit": captureLimit, "setup": setup, "new session": newSession, "drafted": drafted, "unconfirmed cleanup": uncertain} {
		if continuationRefused(store.Root, run) {
			t.Errorf("%s was retried as a refused continuation", name)
		}
	}
}

// Spec pose-review-group-stops-at-the-usage-limit R1: after a member reaches
// the agent's usage limit, the members after it are reported not started and
// are not dispatched.
func TestAReviewGroupStopsAtTheUsageLimit(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	agent := strings.Replace(roundsAgent("rounder", "other", false), `in=$(cat);`, `in=$(cat); printf '%s' \"$in\" | grep -q 'review of spec:alpha' && echo 'usage limit reached' && exit 75;`, 1)
	agent = strings.Replace(agent, `"session": {"pattern"`, `"limit": {"exit_codes": [75]}, "session": {"pattern"`, 1)
	if !strings.Contains(agent, "exit 75") || !strings.Contains(agent, `"limit"`) {
		t.Fatal("the limited agent was not built")
	}
	writeDelegation(t, root, delegationPolicy(agent))
	code, out, errOut := runPoseSplit(t, root, "delegate", "review", "--agent", "rounder", "--group", "g-limit", "--reason", "limit", "--json", "spec:alpha", "spec:beta")
	var doc struct {
		Members []map[string]any `json:"members"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || len(doc.Members) != 2 {
		t.Fatalf("group document: %v %d %s %s", err, code, out, errOut)
	}
	if doc.Members[1]["status"] != "not-started" || !strings.Contains(fmt.Sprint(doc.Members[1]["reason"]), "usage limit") {
		t.Fatalf("the member after the limit was not held back: %v", doc.Members[1])
	}
	// Batch round 24, R7Hint: the limiting run stopped before any session,
	// so no resume is prescribed.
	if reason := fmt.Sprint(doc.Members[1]["reason"]); strings.Contains(reason, "resume run") || !strings.Contains(reason, "dispatch it again") {
		t.Fatalf("R7Hint: a resume was prescribed for a run without a session: %s", reason)
	}
	runs, _ := posemodel.ReviewRuns(posemodel.Store{Root: root}).ListReviewRuns("")
	for _, r := range runs {
		if r.Scope == "spec:beta" && r.Group == "g-limit" {
			t.Fatalf("beta was dispatched after the limit: %+v", r)
		}
	}
}
