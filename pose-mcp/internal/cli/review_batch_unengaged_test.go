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
	t.Parallel()
	for _, tc := range []struct {
		name     string
		tool     bool
		broken   bool
		retries  int
		noIssuer bool
		plain    bool
		bare     bool
		text     bool
		claude   bool
	}{{"no tool call", false, false, batchUnengagedRetries, false, false, false, false, false}, {"a tool call", true, false, 0, false, false, false, false, false}, {"an unreadable event", false, true, 0, false, false, false, false, false},
		// Batch round 30, N804: a conclude that fails for want of an
		// issuer recorded no refusal, and is not retried.
		{"no conclusion issuer", false, false, 0, true, false, false, false, false},
		// Batch round 30, N803: a plain adapter's stream records no tool
		// calls, so it shows nothing about them, and is not retried.
		{"a plain stream", false, false, 0, false, true, false, false, false},
		// Batch round 31, N903: a structured adapter whose stream holds
		// only a readable agent_message, no turn events, is still read
		// as structured: its format records tool calls.
		{"a bare structured answer", false, false, batchUnengagedRetries, false, false, true, false, false},
		// Batch round 32, Stream10: a structured adapter that printed only
		// plain text decoded no event, and is not read as tool-free.
		{"plain text from a structured adapter", false, false, 0, false, false, false, true, false},
		// Batch round 33, Claude11: a Claude adapter whose stream holds
		// only a successful result decoded that result: it is read as a
		// structured answer without tools and dispatched again.
		{"a Claude result alone", false, false, batchUnengagedRetries, false, false, false, false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			root := batchInstance(t, "")
			counter := filepath.Join(t.TempDir(), "count")
			lines := []string{`{"type":"thread.started","thread_id":"refusing-sess"}`, `{"type":"turn.started"}`}
			// Batch round 28, N607: an event that does not decode is no
			// evidence that no tool ran, so the batch consumer does not
			// dispatch the member again.
			if tc.broken {
				lines = append(lines, `{"type":"item.completed","item":{"id":"i1","type":"command_exec`)
			}
			if tc.tool {
				lines = append(lines, `{"type":"item.started","item":{"id":"i1","type":"command_execution","command":"ls","status":"in_progress"}}`, `{"type":"item.completed","item":{"id":"i1","type":"command_execution","command":"ls","aggregated_output":"","exit_code":0,"status":"completed"}}`)
			}
			lines = append(lines, `{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"I cannot complete this review."}}`, `{"type":"turn.completed","usage":{"input_tokens":1,"cached_input_tokens":0,"output_tokens":1,"reasoning_output_tokens":0}}`)
			if tc.bare {
				lines = []string{`{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"I cannot complete this review."}}`}
			}
			if tc.text {
				lines = []string{"I cannot complete this review."}
			}
			if tc.claude {
				lines = []string{`{"type":"result","subtype":"success","is_error":false,"result":"I cannot complete this review."}`}
			}
			script := `n=$(cat '` + counter + `' 2>/dev/null || echo 0); echo $((n+1)) > '` + counter + `'; cat >/dev/null; printf '%s\n' '` + strings.Join(lines, `' '`) + `'`
			argv, _ := json.Marshal([]string{"sh", "-c", script, "x"})
			events := "codex-jsonl"
			if tc.plain {
				events = "plain"
			}
			if tc.claude {
				events = "claude-stream-json"
			}
			refuser := `"refuser": {"vendor": "anthropic", "model": "review-model", "executor": "agent:reviewer", "timeout": "30s", "events": "` + events + `", "commands": {"read": ` + string(argv) + `}}`
			conclusions := `"conclusions": {"issuer": "fixture-executor"}, `
			if tc.noIssuer {
				conclusions = ""
			}
			writeDelegation(t, root, strings.Replace(delegationPolicy(approvingBatchAgent("approver", "")+",\n"+refuser), `"purposes"`, `"provenance": {"trust": "executor-attested"}, `+conclusions+`"purposes"`, 1))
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
	t.Parallel()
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
	_, recoveredOut, _ := runPoseSplit(t, b.Worktree, "delegate", "review", "--group", b.scope("beta").Group, "--batch-head", "--agent", "refuser", "--reason", "recovered", "--json", "spec:beta")
	var recovered struct {
		Members []struct {
			Result struct {
				Run string `json:"run"`
			} `json:"result"`
		} `json:"members"`
		Run string `json:"run"`
	}
	_ = json.Unmarshal([]byte(recoveredOut), &recovered)
	recoveredRun := recovered.Run
	if recoveredRun == "" && len(recovered.Members) > 0 {
		recoveredRun = recovered.Members[0].Result.Run
	}
	if recoveredRun == "" {
		t.Fatalf("the recovered run is not in its document: %s", recoveredOut)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "refuser")
	s := doc.Batch.scope("beta")
	if s == nil || s.State != batchFailed || len(s.Unengaged) != batchUnengagedRetries {
		t.Fatalf("F1: state %+v after %s", s, out[max(0, len(out)-1200):])
	}
	// Batch round 28, N606: the recovered refusal took the first retry slot.
	if !strings.Contains(s.Unengaged[0], recoveredRun) {
		t.Fatalf("N606: the first retry slot is %q, not the recovered run %s", s.Unengaged[0], recoveredRun)
	}
	// The recovered run took the first slot (N606), so the reviewer is
	// launched once for it and once per retry after it: no fourth launch
	// (batch round 32, Count10).
	raw, _ := os.ReadFile(counter)
	if n, _ := strconv.Atoi(strings.TrimSpace(string(raw))); n != batchUnengagedRetries+1 {
		t.Fatalf("F1: the reviewer was called %d times; state %+v", n, s)
	}
}
