package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

func setHistoryBaseline(t *testing.T, root, baseline, approval string) {
	t.Helper()
	policy := map[string]any{"schema_version": 1, "enabled": true, "adopted_at": "2026-08-03", "governed_roots": []string{"internal"}, "severities": map[string]string{"action-mismatch": "error", "undeclared": "error", "orphan": "warning"}}
	if baseline != "" {
		policy["history_baseline"] = baseline
	}
	if approval != "" {
		policy["history_baseline_approval"] = approval
	}
	raw, _ := json.Marshal(policy)
	writeArtifactTestFile(t, root, ".pose/policy/artifacts.json", string(raw))
}

// Spec pose-history-attribution-baseline R1, R4: a path a trailer commit at
// or before the baseline changed is not judged; one changed after it is; a
// commit without a trailer is attributed to no spec.
func TestHistoryBaselineJudgesOnlyLaterChanges(t *testing.T) {
	t.Parallel()
	root, _, _ := artifactGitFixture(t)
	writeArtifactTestFile(t, root, "internal/stray.go", "package internal\n")
	artifactGit(t, root, "add", "--", "internal/stray.go")
	artifactGit(t, root, "commit", "-q", "-m", "old squash", "-m", "POSE-Spec: alpha")
	baseline := artifactGit(t, root, "rev-parse", "HEAD")
	setHistoryBaseline(t, root, baseline, "")
	artifactGit(t, root, "add", "--", ".pose/policy/artifacts.json")
	artifactGit(t, root, "commit", "-q", "-m", "record the history baseline")
	writeArtifactTestFile(t, root, "internal/late.go", "package internal\n")
	artifactGit(t, root, "add", "--", "internal/late.go")
	artifactGit(t, root, "commit", "-q", "-m", "late", "-m", "POSE-Spec: alpha")
	writeArtifactTestFile(t, root, "internal/free.go", "package internal\n")
	artifactGit(t, root, "add", "--", "internal/free.go")
	artifactGit(t, root, "commit", "-q", "-m", "a commit made outside POSE")

	var out, errOut bytes.Buffer
	cmdArtifactCheck(root, []string{"--spec", "alpha", "--strict", "--json"}, &out, &errOut)
	var graph posemodel.DeliveryIntegrityGraph
	if err := json.Unmarshal(out.Bytes(), &graph); err != nil {
		t.Fatalf("artifact-check --json: %v\n%s%s", err, out.String(), errOut.String())
	}
	undeclared := map[string]bool{}
	for _, f := range graph.Findings {
		if f.Code == "undeclared" {
			undeclared[f.Path] = true
		}
	}
	if !undeclared["internal/late.go"] {
		t.Fatalf("a change after the baseline was not judged: %+v", graph.Findings)
	}
	if undeclared["internal/stray.go"] || graph.PreBaseline == 0 {
		t.Fatalf("a change before the baseline was judged (pre-baseline %d): %+v", graph.PreBaseline, graph.Findings)
	}
	if undeclared["internal/free.go"] {
		t.Fatalf("a commit without a trailer was attributed: %+v", graph.Findings)
	}
}

// Spec pose-history-attribution-baseline R3: the baseline is an ancestor of
// HEAD and moves forward only with an answered action request; moving it back
// is allowed.
func TestHistoryBaselineMovesForwardOnlyWithAnAnswer(t *testing.T) {
	t.Parallel()
	root, base, head := artifactGitFixture(t)
	setHistoryBaseline(t, root, base, "")
	artifactGit(t, root, "add", "--", ".pose/policy/artifacts.json")
	artifactGit(t, root, "commit", "-q", "-m", "baseline at adoption")
	policy := func() posemodel.ArtifactPolicy {
		p, err := posemodel.LoadArtifactPolicyIn(posemodel.NativeFiles(), root)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if problems := historyBaselineProblems(posemodel.NativeFiles(), root, policy()); len(problems) != 0 {
		t.Fatalf("a baseline recorded once was refused: %v", problems)
	}
	setHistoryBaseline(t, root, head, "")
	if problems := historyBaselineProblems(posemodel.NativeFiles(), root, policy()); len(problems) == 0 {
		t.Fatal("a baseline moved forward without an answer was accepted")
	}
	setHistoryBaseline(t, root, head, "act-0000000000000000")
	if problems := historyBaselineProblems(posemodel.NativeFiles(), root, policy()); len(problems) == 0 {
		t.Fatal("a baseline moved forward naming an unanswered request was accepted")
	}
	setHistoryBaseline(t, root, base, "")
	if problems := historyBaselineProblems(posemodel.NativeFiles(), root, policy()); len(problems) != 0 {
		t.Fatalf("keeping the baseline was refused: %v", problems)
	}
	setHistoryBaseline(t, root, strings.Repeat("a", 40), "")
	if problems := historyBaselineProblems(posemodel.NativeFiles(), root, policy()); len(problems) == 0 {
		t.Fatal("a baseline outside the history was accepted")
	}
}

// Spec pose-history-attribution-baseline R2: installing into a repository
// with history records its HEAD as the history baseline; an empty repository
// records none.
func TestInstallRecordsTheHistoryBaseline(t *testing.T) {
	t.Parallel()
	root := newGitRepo(t)
	writeArtifactTestFile(t, root, "README.md", "existing project\n")
	artifactGit(t, root, "add", "README.md")
	artifactGit(t, root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "history before POSE")
	head := artifactGit(t, root, "rev-parse", "HEAD")
	var out, errOut bytes.Buffer
	Main([]string{"install", root, "--skip-mcp"}, &out, &errOut)
	policy, err := posemodel.LoadArtifactPolicyIn(posemodel.NativeFiles(), root)
	if err != nil || policy.HistoryBaseline != head {
		t.Fatalf("history baseline %q, want %s (%v)\n%s%s", policy.HistoryBaseline, head, err, out.String(), errOut.String())
	}

	empty := newGitRepo(t)
	Main([]string{"install", empty, "--skip-mcp"}, &out, &errOut)
	if policy, _ := posemodel.LoadArtifactPolicyIn(posemodel.NativeFiles(), empty); policy.HistoryBaseline != "" {
		t.Fatalf("an empty repository recorded a baseline: %s", policy.HistoryBaseline)
	}
}

func TestUpdateOffersHistoryBaseline(t *testing.T) {
	root := olderInstance(t)
	artifactGit(t, root, "add", "-A")
	artifactGit(t, root, "commit", "--allow-empty", "-qm", "initial")
	head := artifactGit(t, root, "rev-parse", "HEAD")
	path := instPath(root, "policy/artifacts.json")
	raw := []byte(`{"schema_version":1,"enabled":true,"adopted_at":"2026-08-03","governed_roots":["internal"],"severities":{"undeclared":"error"}}`)
	if err := os.WriteFile(path, raw, 0644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"update", "--dry-run"}, {"update", "--dry-run", "--force"}, {"update", "--no-self", "--force"}} {
		code, out := runPose(t, root, args...)
		if code != 0 || !strings.Contains(out, "history_baseline") || !strings.Contains(out, head) {
			t.Fatalf("%v %d %s", args, code, out)
		}
		if current, err := os.ReadFile(path); err != nil || !bytes.Equal(current, raw) {
			t.Fatal("update adopted a baseline", err, string(current))
		}
	}
	if _, ok := recordHistoryBaseline(posemodel.NativeFiles(), root); !ok {
		t.Fatal("first adoption")
	}
	var b bytes.Buffer
	(instanceUpdate{root: root}).offerHistoryBaseline(posemodel.NativeFiles(), &b)
	if b.Len() != 0 {
		t.Fatal(b.String())
	}
}

func TestHistoryBaselineDistAdoption(t *testing.T) {
	t.Parallel()
	root := "../../.."
	policy, err := posemodel.LoadArtifactPolicyIn(posemodel.NativeFiles(), root)
	if err != nil || policy.HistoryBaseline == "" {
		t.Fatal("dist baseline", err)
	}
	for _, suffix := range []string{"", ".sig"} {
		if _, err := os.Lstat(posemodel.InstancePath(root, "policy/artifact-attributions.json"+suffix)); !os.IsNotExist(err) {
			t.Fatal("retired manifest", err)
		}
	}
}
