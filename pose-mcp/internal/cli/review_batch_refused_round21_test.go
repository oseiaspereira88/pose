package cli

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

// Round 21: a member whose conclusion is refused leaves its records
// committed; a refused conclusion left in the worktree stopped the next
// close as a change no batch step produced.
func TestARefusedConclusionIsCommitted(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	script := `cat >/dev/null; echo "session: refusing-sess"; echo "I cannot complete this review."`
	argv, _ := json.Marshal([]string{"sh", "-c", script})
	refuser := `"refuser": {"vendor": "anthropic", "model": "review-model", "executor": "agent:reviewer", "timeout": "30s", "commands": {"read": ` + string(argv) + `}, "session": {"pattern": "session: (\\S+)"}}`
	writeDelegation(t, root, strings.Replace(delegationPolicy(approvingBatchAgent("approver", "")+",\n"+refuser), `"purposes"`, `"provenance": {"trust": "executor-attested"}, "conclusions": {"issuer": "fixture-executor"}, "purposes"`, 1))
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "refusing agent", "-m", "POSE-Spec: batchspec")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "refuser")
	b := doc.Batch
	if b.scope("beta") == nil || b.scope("beta").State != batchFailed {
		t.Fatalf("the refused member did not fail: %s", out)
	}
	if len(b.Groups) == 0 || b.Groups[0].Done || strings.Contains(batchNextAction(&b), "batch finish") {
		t.Fatalf("refusal marked complete: %+v %s", b.Groups, batchNextAction(&b))
	}
	status, err := exec.Command("git", "-C", b.Worktree, "status", "--porcelain").Output()
	if err != nil || strings.TrimSpace(string(status)) != "" {
		t.Fatalf("round 21: the refused conclusion was left uncommitted: %q %v", status, err)
	}
}
