package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// groupInstance is dispatchInstance with a second in-progress spec, beta,
// whose bundle is sealed on the same commit as alpha's.
func groupInstance(t *testing.T) string {
	t.Helper()
	root := dispatchInstanceWith(t, func(root string, git func(args ...string) string) {
		writeCloseoutCLIFile(t, root, ".pose/specs/beta/spec.md", "---\nslug: beta\nstatus: in-progress\ncreated_at: 2026-08-02\ncompleted_at:\n---\n\n# Spec: beta\n\n## 2. Requirements\n- R1: works\n\n## 6. Validation\n\n### Requirement trace\n- R1 [satisfied] test:TestFixture\n")
		git("add", "-A")
	})
	sealBetaOnHead(t, root)
	return root
}

// sealBetaOnHead gives beta a change set on the current head and seals it.
func sealBetaOnHead(t *testing.T, root string) {
	t.Helper()
	out, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(string(out))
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
	graph.ChangeSets = append(sets, posemodel.ChangeSet{ID: "cs-beta", Spec: "beta", Selector: "range:" + head + ".." + head, Base: head, Head: head, ResolvedBase: head, ResolvedHead: head,
		Paths: []posemodel.ObservedPath{{Action: "modified", Path: "pose-mcp/lib.go"}}, DiffDigest: "sha256:3333333333333333333333333333333333333333333333333333333333333333"})
	graph.Reverse["pose-mcp/lib.go"] = []string{"alpha", "beta"}
	for i := range graph.ValidationResults {
		graph.ValidationResults[i].GitHead = head
	}
	raw, _ = json.Marshal(graph)
	writeCloseoutCLIFile(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	if code, out := runPose(t, root, "review", "bundle", "spec:beta", "--seal"); code != 0 {
		t.Fatalf("seal beta: %s", out)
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

	first := groupRun(t, root, "spec:alpha", "g1")
	if first.Group != "g1" || first.Thread != nil || strings.Contains(first.Output, "RESUMED-") {
		t.Fatalf("the first member: group=%q thread=%+v output=%q", first.Group, first.Thread, first.Output)
	}
	second := groupRun(t, root, "spec:beta", "g1")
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
	third := groupRun(t, root, "spec:beta", "g2")
	if third.Round != 2 || third.Thread == nil || third.Thread.From != second.RunID {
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
