package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// signedGroupInstance is groupInstance with run provenance and the issuer
// fixture-executor pinned, so group runs can be signed and replayed.
func signedGroupInstance(t *testing.T) string {
	t.Helper()
	t.Setenv("POSE_ISSUER_HOME", filepath.Join(t.TempDir(), "issuers"))
	key, err := posemodel.CreateIssuerKey("", "fixture-executor", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	root := dispatchInstanceWith(t, func(root string, git func(args ...string) string) {
		policy := map[string]any{"schema_version": 2, "enabled": true, "adopted_at": "2026-08-02", "profiles": map[string]string{"spec": "spec-closeout@1"}, "review_bundles": true, "review_bundles_adopted_at": "2026-08-14", "authority_project": "proj.fixture", "authority_audience": "fixture-audience", "trusted_attestation_issuers": []string{key.Pin()}}
		raw, _ := json.Marshal(policy)
		writeCloseoutCLIFile(t, root, ".pose/policy/review.json", string(raw))
		writeCloseoutCLIFile(t, root, ".pose/specs/beta/spec.md", "---\nslug: beta\nstatus: in-progress\ncreated_at: 2026-08-02\ncompleted_at:\n---\n\n# Spec: beta\n\n## 2. Requirements\n- R1: works\n\n## 6. Validation\n\n### Requirement trace\n- R1 [satisfied] test:TestFixture\n")
		git("add", "-A")
	})
	writeCloseoutCLIFile(t, root, "pose-mcp/beta.go", "package posemcp\n")
	groupGit(t, root, "add", "pose-mcp/beta.go")
	groupGit(t, root, "commit", "-q", "-m", "beta", "-m", "POSE-Spec: beta")
	sealSignedOnHead(t, root)
	return root
}

// sealSignedOnHead is sealBetaOnHead with the implementation declared, as
// executor-attested provenance requires; seal instants have a resolution of
// a second, so the declared bundles wait for the next one.
func sealSignedOnHead(t *testing.T, root string) {
	t.Helper()
	sealBetaOnHead(t, root)
	t.Setenv("CODEX_THREAD_ID", "implementation-fixture")
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
	for _, scope := range []string{"spec:alpha", "spec:beta"} {
		if code, out := runPose(t, root, "review", "bundle", scope, "--seal", "--lead", "openai/implementation-model"); code != 0 {
			t.Fatalf("declared seal %s: %s", scope, out)
		}
	}
}

func signRun(t *testing.T, root string, run posemodel.ReviewRun) posemodel.ReviewRunProof {
	t.Helper()
	code, out := runPose(t, root, "review", "run-sign", run.RunID, "--issuer", "fixture-executor", "--apply", "--json")
	var proof posemodel.ReviewRunProof
	if code != 0 || json.Unmarshal([]byte(out), &proof) != nil {
		t.Fatalf("run-sign %s: %d %s", run.RunID, code, out)
	}
	return proof
}

// Batch round 27, G44LaterRound and G44ProofFixture, together: across a later
// group invocation, the signed proof of the scope's earlier run still replays
// and the later member's signed proof replays across the loss of an unrelated
// run's transcript; a member of a still later invocation interrupted while
// continuing another scope's session is refused a standalone resume.
func TestSignedGroupRoundsReplayAndRefuseCrossScopeResume(t *testing.T) {
	root := signedGroupInstance(t)
	writeDelegation(t, root, signedDelegationPolicy(roundsAgent("rounder", "other", false)))
	before, _ := runGroup(t, root, "rounder", "r1", "spec:alpha", "spec:beta")
	early := signRun(t, root, before["spec:beta"])
	groupGit(t, root, "commit", "-q", "--allow-empty", "-m", "next round")
	sealSignedOnHead(t, root)
	after, code := runGroup(t, root, "rounder", "r2", "spec:alpha", "spec:beta")
	beta := after["spec:beta"]
	if code != 0 || beta.Round != 2 || beta.Thread == nil || beta.Thread.From != after["spec:alpha"].RunID {
		t.Fatalf("the later invocation: %d %+v", code, beta.Thread)
	}
	// G44LaterRound: the same scope's historical signed proof replays after
	// the later round.
	if code, out := runPose(t, root, "review", "run-proof", before["spec:beta"].RunID, early.ProofID, "--json"); code != 0 || !strings.Contains(out, "machine-attested") {
		t.Fatalf("G44LaterRound: the earlier signed proof does not replay: %d %s", code, out)
	}
	// G44ProofFixture: the later member's signed proof replays across the
	// loss of an unrelated run's transcript. The transcript comes back
	// before the next round, whose alpha needs its own history whole.
	lost := filepath.Join(root, filepath.FromSlash(before["spec:alpha"].TranscriptPath))
	saved, err := os.ReadFile(lost)
	if before["spec:alpha"].TranscriptPath == "" || err != nil {
		t.Fatalf("the earlier alpha run recorded no transcript: %v", err)
	}
	if err := os.Remove(lost); err != nil {
		t.Fatal(err)
	}
	// G45-ProofIssuance: the proof is also issued across the loss (D30), not
	// only replayed.
	late := signRun(t, root, beta)
	if code, out := runPose(t, root, "review", "run-proof", beta.RunID, late.ProofID, "--json"); code != 0 || !strings.Contains(out, "machine-attested") {
		t.Fatalf("G44ProofFixture: a foreign transcript loss broke the signed proof: %d %s", code, out)
	}
	if err := os.WriteFile(lost, saved, 0o644); err != nil {
		t.Fatal(err)
	}
	// G44LaterRound: in a still later invocation, the member stopped while
	// continuing alpha's session is not resumed on its own.
	groupGit(t, root, "commit", "-q", "--allow-empty", "-m", "third round")
	sealSignedOnHead(t, root)
	marker := filepath.Join(t.TempDir(), "stopped")
	limited := strings.Replace(roundsAgent("rounder", "other", false), `"session": {`, `"limit": {"exit_codes": [75]}, "session": {`, 1)
	limited = strings.ReplaceAll(limited, `[ -n \"$1\" ] \u0026\u0026 echo RESUMED-$1;`, `[ -n \"$1\" ] \u0026\u0026 [ ! -e `+marker+` ] \u0026\u0026 touch `+marker+` \u0026\u0026 echo partial \u0026\u0026 exit 75;`)
	if !strings.Contains(limited, "exit 75") {
		t.Fatal("the limited agent was not built")
	}
	writeDelegation(t, root, signedDelegationPolicy(limited))
	third, _ := runGroup(t, root, "rounder", "r3", "spec:alpha", "spec:beta")
	stopped := third["spec:beta"]
	if stopped.Status != posemodel.ReviewRunInterrupted || stopped.Round < 3 {
		t.Fatalf("the later continued member did not stop: %s round=%d thread=%+v failure=%q out=%q", stopped.Status, stopped.Round, stopped.Thread, stopped.Failure, stopped.Output)
	}
	if code, out, errOut := runPoseSplit(t, root, "delegate", "resume", stopped.RunID, "--json"); code == 0 || !strings.Contains(out+errOut, "only the process running the group continues") {
		t.Fatalf("G44LaterRound: a later continued member was resumed on its own: %d %s %s", code, out, errOut)
	}
	if _, err := posemodel.DispatchPlans(posemodel.Store{Root: root}).PlanReviewResume(stopped.RunID); !errors.Is(err, posemodel.ErrCrossScopeContinuation) {
		t.Fatalf("G44LaterRound: the refusal is not classified: %v", err)
	}
}

// signedDelegationPolicy is delegationPolicy with executor-attested run
// provenance, so the runs it dispatches can be signed.
func signedDelegationPolicy(agents ...string) string {
	for i := range agents {
		agents[i] = strings.Replace(agents[i], `"vendor": "other"`, `"executor": "agent:reviewer", "vendor": "anthropic"`, 1)
	}
	return `{"schema_version": 2, "agents": {` + strings.Join(agents, ",") + `}, "purposes": {"review": {"max_runs_per_bundle": 5}}, "provenance": {"trust": "executor-attested", "implementation": {"principal": "agent:implementer", "execution": "implementation-fixture", "vendor": "openai", "model": "implementation-model"}}}`
}
