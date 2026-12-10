package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Spec pose-review-batch-retries-an-unengaged-run R1, R2: a member whose
// reviewer answers without a tool call is dispatched again, at most twice,
// then fails; a reviewer that ran a tool and still gave no draft is not
// dispatched again.
func TestAnUnengagedRunIsDispatchedAgain(t *testing.T) {
	for _, tc := range []struct {
		name    string
		tool    bool
		retries int
	}{{"no tool call", false, batchUnengagedRetries}, {"a tool call", true, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			root := batchInstance(t, "")
			counter := filepath.Join(t.TempDir(), "count")
			lines := []string{`{"type":"thread.started","thread_id":"refusing-sess"}`, `{"type":"turn.started"}`}
			if tc.tool {
				lines = append(lines, `{"type":"item.started","item":{"id":"i1","type":"command_execution","command":"ls","status":"in_progress"}}`, `{"type":"item.completed","item":{"id":"i1","type":"command_execution","command":"ls","aggregated_output":"","exit_code":0,"status":"completed"}}`)
			}
			lines = append(lines, `{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"I cannot complete this review."}}`, `{"type":"turn.completed","usage":{"input_tokens":1,"cached_input_tokens":0,"output_tokens":1,"reasoning_output_tokens":0}}`)
			script := `n=$(cat '` + counter + `' 2>/dev/null || echo 0); echo $((n+1)) > '` + counter + `'; cat >/dev/null; printf '%s\n' '` + strings.Join(lines, `' '`) + `'`
			argv, _ := json.Marshal([]string{"sh", "-c", script, "x"})
			refuser := `"refuser": {"vendor": "anthropic", "model": "review-model", "executor": "agent:reviewer", "timeout": "30s", "events": "codex-jsonl", "commands": {"read": ` + string(argv) + `}}`
			writeDelegation(t, root, strings.Replace(delegationPolicy(approvingBatchAgent("approver", "")+",\n"+refuser), `"purposes"`, `"provenance": {"trust": "executor-attested"}, "conclusions": {"issuer": "fixture-executor"}, "purposes"`, 1))
			groupGit(t, root, "add", "-A")
			groupGit(t, root, "commit", "-q", "-m", "refusing agent", "-m", "POSE-Spec: batchspec")
			if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
				t.Fatalf("prepare: %s", out)
			}
			_, doc, out := runBatch(t, root, "run", "--agent", "refuser")
			s := doc.Batch.scope("beta")
			if s == nil || s.State != batchFailed || len(s.Unengaged) != tc.retries {
				t.Fatalf("R1: state %+v after %s", s, out)
			}
			raw, _ := os.ReadFile(counter)
			if want := strconv.Itoa(tc.retries + 1); strings.TrimSpace(string(raw)) != want {
				t.Fatalf("R2: the reviewer was called %s times, want %s", raw, want)
			}
		})
	}
}

// Batch round 23, F1: a run the batch did not save, that sent its member
// back, leaves the member to dispatch in the same batch run.
func TestARecoveredUnengagedRunIsDispatchedAgain(t *testing.T) {
	root := batchInstance(t, "")
	counter := filepath.Join(t.TempDir(), "count")
	lines := []string{`{"type":"thread.started","thread_id":"refusing-sess"}`, `{"type":"turn.started"}`, `{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"I cannot complete this review."}}`, `{"type":"turn.completed","usage":{"input_tokens":1,"cached_input_tokens":0,"output_tokens":1,"reasoning_output_tokens":0}}`}
	script := `n=$(cat '` + counter + `' 2>/dev/null || echo 0); echo $((n+1)) > '` + counter + `'; cat >/dev/null; printf '%s\n' '` + strings.Join(lines, `' '`) + `'`
	argv, _ := json.Marshal([]string{"sh", "-c", script, "x"})
	refuser := `"refuser": {"vendor": "anthropic", "model": "review-model", "executor": "agent:reviewer", "timeout": "30s", "events": "codex-jsonl", "commands": {"read": ` + string(argv) + `}}`
	writeDelegation(t, root, strings.Replace(delegationPolicy(approvingBatchAgent("approver", "")+",\n"+refuser), `"purposes"`, `"provenance": {"trust": "executor-attested"}, "conclusions": {"issuer": "fixture-executor"}, "purposes"`, 1))
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "refusing agent", "-m", "POSE-Spec: batchspec")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	b, err := loadOpenBatch(root)
	if err != nil || b == nil || b.scope("beta") == nil {
		t.Fatal(b, err)
	}
	// The run the batch would have started, not saved in its record.
	runPoseSplit(t, b.Worktree, "delegate", "review", "--group", b.scope("beta").Group, "--batch-head", "--agent", "refuser", "--reason", "recovered", "--json", "spec:beta")
	_, doc, out := runBatch(t, root, "run", "--agent", "refuser")
	s := doc.Batch.scope("beta")
	if s == nil || s.State != batchFailed || len(s.Unengaged) != batchUnengagedRetries {
		t.Fatalf("F1: state %+v after %s", s, out[max(0, len(out)-1200):])
	}
	// The recovered run is dispatched again: at least the retries after it,
	// and at most one more when the recovery did not count it (it may be
	// read before or after the batch takes the member back).
	raw, _ := os.ReadFile(counter)
	if n, _ := strconv.Atoi(strings.TrimSpace(string(raw))); n < batchUnengagedRetries+1 || n > batchUnengagedRetries+2 {
		t.Fatalf("F1: the reviewer was called %d times; state %+v", n, s)
	}
}
