package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Spec pose-review-resumes-an-unengaged-session R1, R2: a run whose reviewer
// answers without a tool call is resumed in its session with the nudge; a
// resume that engages settles the member, and one that does not sends it to
// a new session, a bounded number of times.
func TestAnUnengagedSessionIsResumedWithANudge(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		engage  bool
		calls   int
		retries int
		reason  string
	}{
		{"engages after the nudge", true, 2, 0, "conclusion not recorded"},
		{"never engages", false, 2 * (batchUnengagedRetries + 1), batchUnengagedRetries, "did not complete: run rrn-"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := batchInstance(t, "")
			dir := t.TempDir()
			counter := filepath.Join(dir, "count")
			refuse := []string{`{"type":"thread.started","thread_id":"sess-$n"}`, `{"type":"turn.started"}`, `{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"I cannot complete this review."}}`, `{"type":"turn.completed","usage":{"input_tokens":1,"cached_input_tokens":0,"output_tokens":1,"reasoning_output_tokens":0}}`}
			engage := []string{`{"type":"thread.started","thread_id":"$1"}`, `{"type":"turn.started"}`, `{"type":"item.started","item":{"id":"i1","type":"command_execution","command":"ls","status":"in_progress"}}`, `{"type":"item.completed","item":{"id":"i1","type":"command_execution","command":"ls","aggregated_output":"","exit_code":0,"status":"completed"}}`, `{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"Reviewed, no draft."}}`, `{"type":"turn.completed","usage":{"input_tokens":1,"cached_input_tokens":0,"output_tokens":1,"reasoning_output_tokens":0}}`}
			lines := func(l []string) string { return `printf '%s\n' '` + strings.Join(l, `' '`) + `'` }
			head := `n=$(cat '` + counter + `' 2>/dev/null || echo 0); n=$((n+1)); echo $n > '` + counter + `'; cat > '` + dir + `'/stdin-$n; `
			read := head + `eval "$(printf '%s' "` + strings.ReplaceAll(lines(refuse), `"`, `\"`) + `")"`
			second := lines(refuse)
			if tc.engage {
				second = lines(engage)
			}
			second = strings.ReplaceAll(strings.ReplaceAll(second, `sess-$n`, `$1`), `"$1"`, `"$1"`)
			resume := head + `s1="$1"; eval "$(printf '%s' "` + strings.ReplaceAll(strings.ReplaceAll(second, `"`, `\"`), `$1`, `$s1`) + `")"`
			argv, _ := json.Marshal([]string{"sh", "-c", read, "x"})
			rargv, _ := json.Marshal([]string{"sh", "-c", resume, "x", "{session}"})
			agent := `"nudged": {"vendor": "anthropic", "model": "review-model", "executor": "agent:reviewer", "timeout": "30s", "events": "codex-jsonl",
      "commands": {"read": ` + string(argv) + `},
      "session": {"pattern": "\"thread_id\"\\s*:\\s*\"([^\"]+)\""},
      "resume": {"command": ` + string(rargv) + `}}`
			writeDelegation(t, root, strings.Replace(delegationPolicy(approvingBatchAgent("approver", "")+",\n"+agent), `"purposes"`, `"provenance": {"trust": "executor-attested"}, "conclusions": {"issuer": "fixture-executor"}, "purposes"`, 1))
			groupGit(t, root, "add", "-A")
			groupGit(t, root, "commit", "-q", "-m", "nudged agent", "-m", "POSE-Spec: batchspec")
			if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
				t.Fatalf("prepare: %s", out)
			}
			_, doc, out := runBatch(t, root, "run", "--agent", "nudged")
			s := doc.Batch.scope("beta")
			if s == nil || s.State != batchFailed || len(s.Unengaged) != tc.retries || !strings.Contains(s.Reason, tc.reason) {
				t.Fatalf("R2: state %+v after %s", s, out[max(0, len(out)-1500):])
			}
			raw, _ := os.ReadFile(counter)
			if got := strings.TrimSpace(string(raw)); got != strconv.Itoa(tc.calls) {
				t.Fatalf("R2: the reviewer was called %s times, want %d", got, tc.calls)
			}
			nudged, _ := os.ReadFile(filepath.Join(dir, "stdin-2"))
			if !strings.HasPrefix(string(nudged), "# Continue the review") {
				t.Fatalf("R1: the resume did not open with the nudge: %.80q", nudged)
			}
			// Batch round 25, N2: the session the nudge did not engage is
			// not resumed by hand either.
			if !tc.engage {
				code, rout, rerr := runPoseSplit(t, doc.Batch.Worktree, "delegate", "resume", s.Run, "--json")
				after, _ := os.ReadFile(counter)
				if code == 0 || !strings.Contains(rout+rerr, "nudged") || strings.TrimSpace(string(after)) != strconv.Itoa(tc.calls) {
					t.Fatalf("D2: a nudged session that did not engage was resumed: %d %s %s", code, rout, rerr)
				}
			}
		})
	}
}

// Batch round 23, no-final: a reviewer that ran tools and ended its turn
// without a final message is resumed in its session, asked for the message.
func TestANoFinalSessionIsAskedForItsFinalMessage(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		engage  bool
		calls   int
		retries int
		reason  string
	}{
		{"answers after the nudge", true, 2, 0, "conclusion not recorded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := batchInstance(t, "")
			dir := t.TempDir()
			counter := filepath.Join(dir, "count")
			refuse := []string{`{"type":"thread.started","thread_id":"sess-$n"}`, `{"type":"turn.started"}`, `{"type":"item.started","item":{"id":"i1","type":"command_execution","command":"printf draft","status":"in_progress"}}`, `{"type":"item.completed","item":{"id":"i1","type":"command_execution","command":"printf draft","aggregated_output":"decision: approved","exit_code":0,"status":"completed"}}`, `{"type":"turn.completed","usage":{"input_tokens":1,"cached_input_tokens":0,"output_tokens":1,"reasoning_output_tokens":0}}`}
			engage := []string{`{"type":"thread.started","thread_id":"$1"}`, `{"type":"turn.started"}`, `{"type":"item.started","item":{"id":"i1","type":"command_execution","command":"ls","status":"in_progress"}}`, `{"type":"item.completed","item":{"id":"i1","type":"command_execution","command":"ls","aggregated_output":"","exit_code":0,"status":"completed"}}`, `{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"Reviewed, no draft."}}`, `{"type":"turn.completed","usage":{"input_tokens":1,"cached_input_tokens":0,"output_tokens":1,"reasoning_output_tokens":0}}`}
			lines := func(l []string) string { return `printf '%s\n' '` + strings.Join(l, `' '`) + `'` }
			head := `n=$(cat '` + counter + `' 2>/dev/null || echo 0); n=$((n+1)); echo $n > '` + counter + `'; cat > '` + dir + `'/stdin-$n; `
			read := head + `eval "$(printf '%s' "` + strings.ReplaceAll(lines(refuse), `"`, `\"`) + `")"`
			second := lines(refuse)
			if tc.engage {
				second = lines(engage)
			}
			second = strings.ReplaceAll(strings.ReplaceAll(second, `sess-$n`, `$1`), `"$1"`, `"$1"`)
			resume := head + `s1="$1"; eval "$(printf '%s' "` + strings.ReplaceAll(strings.ReplaceAll(second, `"`, `\"`), `$1`, `$s1`) + `")"`
			argv, _ := json.Marshal([]string{"sh", "-c", read, "x"})
			rargv, _ := json.Marshal([]string{"sh", "-c", resume, "x", "{session}"})
			agent := `"nudged": {"vendor": "anthropic", "model": "review-model", "executor": "agent:reviewer", "timeout": "30s", "events": "codex-jsonl",
      "commands": {"read": ` + string(argv) + `},
      "session": {"pattern": "\"thread_id\"\\s*:\\s*\"([^\"]+)\""},
      "resume": {"command": ` + string(rargv) + `}}`
			writeDelegation(t, root, strings.Replace(delegationPolicy(approvingBatchAgent("approver", "")+",\n"+agent), `"purposes"`, `"provenance": {"trust": "executor-attested"}, "conclusions": {"issuer": "fixture-executor"}, "purposes"`, 1))
			groupGit(t, root, "add", "-A")
			groupGit(t, root, "commit", "-q", "-m", "nudged agent", "-m", "POSE-Spec: batchspec")
			if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
				t.Fatalf("prepare: %s", out)
			}
			_, doc, out := runBatch(t, root, "run", "--agent", "nudged")
			s := doc.Batch.scope("beta")
			if s == nil || s.State != batchFailed || len(s.Unengaged) != tc.retries || !strings.Contains(s.Reason, tc.reason) {
				t.Fatalf("no-final: state %+v after %s", s, out[max(0, len(out)-1500):])
			}
			raw, _ := os.ReadFile(counter)
			if got := strings.TrimSpace(string(raw)); got != strconv.Itoa(tc.calls) {
				t.Fatalf("no-final: the reviewer was called %s times, want %d", got, tc.calls)
			}
			nudged, _ := os.ReadFile(filepath.Join(dir, "stdin-2"))
			if !strings.HasPrefix(string(nudged), "# Send the final message") {
				t.Fatalf("no-final: the resume did not ask for the final message: %.80q", nudged)
			}
		})
	}
}
