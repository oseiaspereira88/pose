package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/mcpserver"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// delegateMCP serves root over MCP with the delegate tools running the built
// pose binary, as `pose serve` runs itself.
func delegateMCP(t *testing.T, root string) func(tool string, args map[string]any) map[string]any {
	t.Helper()
	binary := poseBinary(t)
	server := mcpserver.New(root).WithDelegateRunner(func(ctx context.Context, dir string, args []string) ([]byte, int, error) {
		cmd := exec.CommandContext(ctx, binary, append([]string{"delegate"}, args...)...)
		cmd.Dir, cmd.Env = dir, mcpserver.DelegateEnv(dir)
		out, err := cmd.Output()
		if ownErr := ownDetachedFixtureOutput(dir, out); ownErr != nil {
			return out, 0, ownErr
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return out, exit.ExitCode(), nil
		}
		return out, 0, err
	})
	ts := httptest.NewServer(server.Handler("", ""))
	t.Cleanup(ts.Close)
	return func(tool string, args map[string]any) map[string]any {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}})
		response, err := http.Post(ts.URL+"/mcp", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var rpc struct {
			Result map[string]any `json:"result"`
			Error  map[string]any `json:"error"`
		}
		if err := json.NewDecoder(response.Body).Decode(&rpc); err != nil {
			t.Fatal(err)
		}
		if rpc.Error != nil {
			return map[string]any{"rpc_error": rpc.Error}
		}
		if structured, ok := rpc.Result["structuredContent"].(map[string]any); ok {
			return structured
		}
		content, _ := rpc.Result["content"].([]any)
		if len(content) == 1 {
			text, _ := content[0].(map[string]any)["text"].(string)
			var doc map[string]any
			if json.Unmarshal([]byte(text), &doc) == nil {
				return doc
			}
			return map[string]any{"text": text}
		}
		return rpc.Result
	}
}

// R1–R5, R7: over MCP a run is previewed, started detached, read without
// blocking and waited for within a bound; a rerun on an unchanged bundle
// without a reason is refused with the CLI's reason code; no result carries a
// transcript, a session or an environment value.
func TestDelegateToolsOverMCPMatchTheCLI(t *testing.T) {
	t.Parallel()
	root := dispatchInstance(t)
	hold, release := testGate(t)
	slow := `"slow": {"vendor": "test", "model": "slow-1", "timeout": "30s",
      "commands": {"read": ["sh", "-c", ` + strconv.Quote("cat >/dev/null; "+hold+"; echo decision: approved") + `]}}`
	writeDelegation(t, root, delegationPolicy(approvingAgent, slow))
	call := delegateMCP(t, root)
	preview := call("pose_delegate_start", map[string]any{"purpose": "review", "target": "spec:alpha", "agent": "ok"})
	if preview["agent"] != "ok" || preview["apply"] == nil || preview["independence"] == nil {
		t.Fatalf("preview: %v", preview)
	}
	started := call("pose_delegate_start", map[string]any{"purpose": "review", "target": "spec:alpha", "agent": "ok", "apply": true})
	attempt, _ := started["attempt"].(string)
	if attempt == "" || started["agent"] != "ok" {
		t.Fatalf("start: %v", started)
	}
	waited := call("pose_delegate_wait", map[string]any{"run": attempt, "timeout_seconds": 60})
	if waited["decision"] != "approved" || waited["state"] != "completed" {
		t.Fatalf("wait: %v", waited)
	}
	status := call("pose_delegate_status", map[string]any{"run": attempt})
	if status["state"] != "completed" || status["decision"] != "approved" {
		t.Fatalf("status: %v", status)
	}
	raw, _ := json.Marshal([]any{preview, started, waited, status})
	for _, leak := range []string{`"output"`, `"transcript`, `"session`, `"final"`, `"env_removed"`, `"argv"`, `"log"`} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("a tool result carries %s: %s", leak, raw)
		}
	}
	refused := call("pose_delegate_start", map[string]any{"purpose": "review", "target": "spec:alpha", "agent": "ok", "apply": true})
	_, cliOut, _ := runPoseSplit(t, root, "delegate", "review", "spec:alpha", "--agent", "ok", "--json")
	if refused["reason_code"] != posemodel.DelegationReasonRerunWithoutReason || !strings.Contains(cliOut, `"reason_code": "`+posemodel.DelegationReasonRerunWithoutReason+`"`) {
		t.Fatalf("a rerun without a reason: mcp %v cli %s", refused, cliOut)
	}
	running := call("pose_delegate_start", map[string]any{"purpose": "review", "target": "spec:alpha", "agent": "slow", "reason": "a slower agent", "apply": true})
	slowAttempt, _ := running["attempt"].(string)
	if slowAttempt == "" {
		t.Fatalf("slow start: %v", running)
	}
	if still := call("pose_delegate_wait", map[string]any{"run": slowAttempt, "timeout_seconds": 1}); still["state"] != "still-running" {
		t.Fatalf("a bounded wait did not return: %v", still)
	}
	if live := call("pose_delegate_status", map[string]any{"run": slowAttempt}); live["state"] != "running" {
		t.Fatalf("status of a running run: %v", live)
	}
	release()
	if done := call("pose_delegate_wait", map[string]any{"run": slowAttempt, "timeout_seconds": 60}); done["state"] != "completed" {
		t.Fatalf("the slow run: %v", done)
	}
	if task := call("pose_delegate_start", map[string]any{"purpose": "task", "target": "x"}); !strings.Contains(string(mustJSON(task)), "a task is not started over MCP") || !strings.Contains(string(mustJSON(task)), "pose delegate task --detach") || strings.Contains(string(mustJSON(task)), "does not run detached") {
		t.Fatalf("a task started over MCP: %v", task)
	}
}

// testGate is a file a fixture agent waits for, so a test holds a run open
// exactly as long as it observes it, instead of a fixed sleep (spec
// pose-cli-test-wall-time R1). wait is the shell loop the agent runs; open
// releases it.
func testGate(t *testing.T) (wait string, open func()) {
	t.Helper()
	g := newGate(t)
	return g.wait, g.open
}

// gate is a test gate that can also be closed again, for a test that holds
// several runs of the same agent in turn.
type gate struct {
	t    *testing.T
	path string
	wait string
}

func newGate(t *testing.T) *gate {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "gate")
	// The loop also ends when the test's directory is gone, so a fixture
	// held by a failed or finished test does not outlive it (review rounds
	// 1–2, F02).
	g := &gate{t: t, path: path, wait: "while [ ! -e " + shellQuote(path) + " ] && [ -d " + shellQuote(dir) + " ]; do sleep 0.02; done"}
	t.Cleanup(g.open)
	return g
}

func (g *gate) open() {
	g.t.Helper()
	if err := os.WriteFile(g.path, nil, 0o600); err != nil {
		g.t.Fatal(err)
	}
}

func (g *gate) close() {
	g.t.Helper()
	if err := os.Remove(g.path); err != nil && !os.IsNotExist(err) {
		g.t.Fatal(err)
	}
}

// waitForProcessGone waits until the process whose pid is in pidFile has
// exited, within a bound.
func waitForProcessGone(t *testing.T, pidFile string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(pidFile)
		if err == nil {
			pid, perr := strconv.Atoi(strings.TrimSpace(string(raw)))
			if perr != nil {
				t.Fatalf("pid file: %v", perr)
			}
			if !testProcessAlive(pid) {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the process in %s did not exit", pidFile)
}

func mustJSON(v any) []byte {
	raw, _ := json.Marshal(v)
	return raw
}

// R4: over MCP a stopped run is resumed, or handed off to another agent,
// detached, as the CLI does.
func TestDelegateToolsOverMCPContinueStoppedRuns(t *testing.T) {
	t.Parallel()
	root := dispatchInstance(t)
	writeDelegation(t, root, delegationPolicy(limitingAgent, continuingAgent))
	call := delegateMCP(t, root)
	stopped := func(label string) string {
		t.Helper()
		started := call("pose_delegate_start", map[string]any{"purpose": "review", "target": "spec:alpha", "agent": "stopper", "label": label, "reason": label, "apply": true})
		attempt, _ := started["attempt"].(string)
		if waited := call("pose_delegate_wait", map[string]any{"run": attempt, "timeout_seconds": 60}); waited["state"] != "interrupted" {
			t.Fatalf("%s did not stop: %v %v", label, started, waited)
		}
		return attempt
	}
	first := stopped("to-hand-off")
	if preview := call("pose_delegate_handoff", map[string]any{"run": first, "to": "continuer"}); preview["apply"] == nil || preview["error"] != nil {
		t.Fatalf("handoff preview: %v", preview)
	}
	handed := call("pose_delegate_handoff", map[string]any{"run": first, "to": "continuer", "apply": true})
	if handed["attempt"] != first {
		t.Fatalf("handoff: %v", handed)
	}
	if done := call("pose_delegate_wait", map[string]any{"run": first, "timeout_seconds": 60}); done["state"] != "completed" {
		t.Fatalf("the handoff run: %v", done)
	}
	second := stopped("to-resume")
	resumed := call("pose_delegate_resume", map[string]any{"run": second, "apply": true})
	if resumed["attempt"] != second {
		t.Fatalf("resume: %v", resumed)
	}
	if done := call("pose_delegate_wait", map[string]any{"run": second, "timeout_seconds": 60}); done["state"] != "completed" || done["decision"] != "approved" {
		t.Fatalf("the resumed run: %v", done)
	}
}

// Review round 1 of pose-delegation-mcp: the subprocess stays in the
// authorized root (B01); no result carries the run's messages or a log
// (B02); a detached continuation refused by its budget, and a project with
// no agent, keep their reason codes (B03, B04); timeout_seconds is bounded
// (F04).
func TestDelegateToolsOverMCPHoldAgainstTheFirstReview(t *testing.T) {
	t.Parallel()
	root := dispatchInstance(t)
	hold, release := testGate(t)
	chatty := `"chatty": {"vendor": "test", "model": "chatty-1", "timeout": "30s", "events": "codex-jsonl",
      "commands": {"read": ["sh", "-c", ` + strconv.Quote(`cat >/dev/null; printf '%s\n' '{"type":"item.completed","item":{"type":"agent_message","text":"SYNTHETIC_PRIVATE_PROMPT /private/x.log"}}'; `+hold+`; echo decision: approved`) + `]}}`
	writeDelegation(t, root, delegationPolicy(chatty, limitingAgent, strings.Replace(strings.Replace(limitingAgent, `"stopper"`, `"stopper-b"`, 1), `"vendor": "test"`, `"vendor": "other"`, 1), continuingAgent))
	call := delegateMCP(t, root)
	started := call("pose_delegate_start", map[string]any{"purpose": "review", "target": "spec:alpha", "agent": "chatty", "apply": true})
	attempt, _ := started["attempt"].(string)
	if attempt == "" {
		t.Fatalf("start: %v", started)
	}
	// The run is held open after its message: wait until the message is in
	// its live events on the host (review round 1, B01), then read the
	// status while it runs, then let it finish.
	livePath := filepath.Join(root, ".pose", "review-private", "live", attempt+".ndjson")
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if raw, _ := os.ReadFile(livePath); strings.Contains(string(raw), "SYNTHETIC_PRIVATE") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the held run's message never reached its live events")
		}
	}
	seen := 0
	for deadline := time.Now().Add(10 * time.Second); seen < 3 && time.Now().Before(deadline); {
		status := call("pose_delegate_status", map[string]any{"run": attempt})
		if strings.Contains(string(mustJSON(status)), "SYNTHETIC_PRIVATE") {
			t.Fatalf("a status carries the run's message: %v", status)
		}
		if status["state"] == "running" {
			seen++
		}
		time.Sleep(20 * time.Millisecond)
	}
	if seen < 3 {
		t.Fatal("the held run was never read running")
	}
	release()
	call("pose_delegate_wait", map[string]any{"run": attempt, "timeout_seconds": 60})
	if bad := call("pose_delegate_wait", map[string]any{"run": attempt, "timeout_seconds": 99999}); !strings.Contains(string(mustJSON(bad)), "timeout_seconds") {
		t.Fatalf("an unbounded wait was accepted: %v", bad)
	}
	stopped := call("pose_delegate_start", map[string]any{"purpose": "review", "target": "spec:alpha", "agent": "stopper", "reason": "budget", "apply": true})
	first, _ := stopped["attempt"].(string)
	call("pose_delegate_wait", map[string]any{"run": first, "timeout_seconds": 60})
	call("pose_delegate_handoff", map[string]any{"run": first, "to": "stopper-b", "apply": true})
	call("pose_delegate_wait", map[string]any{"run": first, "timeout_seconds": 60})
	call("pose_delegate_handoff", map[string]any{"run": first, "to": "stopper", "apply": true})
	call("pose_delegate_wait", map[string]any{"run": first, "timeout_seconds": 60})
	refused := call("pose_delegate_handoff", map[string]any{"run": first, "to": "continuer", "apply": true})
	if refused["reason_code"] != posemodel.DelegationReasonBudgetExhausted || strings.Contains(string(mustJSON(refused)), "supervisors") {
		t.Fatalf("a detached refusal lost its code or carried a log: %v", refused)
	}
	empty := dispatchInstance(t)
	if r := delegateMCP(t, empty)("pose_delegate_start", map[string]any{"purpose": "review", "target": "spec:alpha", "apply": true}); r["reason_code"] != posemodel.DelegationReasonNoAgent || strings.Contains(string(mustJSON(r)), "commands") {
		t.Fatalf("no agent: %v", r)
	}
	// A server rooted at a nested instance runs there, never in the parent.
	child := filepath.Join(root, "child")
	if err := os.MkdirAll(filepath.Join(child, ".pose", "policy"), 0o755); err != nil {
		t.Fatal(err)
	}
	before, _, _ := posemodel.Delegations(posemodel.Store{Root: root}).ListDelegationAttempts()
	r := delegateMCP(t, child)("pose_delegate_start", map[string]any{"purpose": "review", "target": "spec:alpha", "agent": "chatty", "reason": "nested", "apply": true})
	after, _, _ := posemodel.Delegations(posemodel.Store{Root: root}).ListDelegationAttempts()
	if len(after) != len(before) || r["attempt"] != nil {
		t.Fatalf("a nested server ran in the parent: %v (%d → %d)", r, len(before), len(after))
	}
}

// Review round 2, B03: a detached handoff refused by routing — an error
// document with nested objects — keeps its reason code over MCP, and
// carries no log.
func TestDelegateToolsOverMCPKeepADetachedRoutingRefusal(t *testing.T) {
	t.Parallel()
	root := dispatchInstance(t)
	writeDelegation(t, root, delegationPolicy(limitingAgent))
	call := delegateMCP(t, root)
	started := call("pose_delegate_start", map[string]any{"purpose": "review", "target": "spec:alpha", "agent": "stopper", "apply": true})
	attempt, _ := started["attempt"].(string)
	if waited := call("pose_delegate_wait", map[string]any{"run": attempt, "timeout_seconds": 60}); waited["state"] != "interrupted" {
		t.Fatalf("the run did not stop: %v %v", started, waited)
	}
	writeDelegation(t, root, delegationPolicy(limitingAgent, `"absent": {"vendor": "other", "model": "a-1", "commands": {"read": ["/nonexistent-SYNTHETIC_PRIVATE_PROMPT/cli"]}}`))
	preview := call("pose_delegate_handoff", map[string]any{"run": attempt, "to": "auto"})
	refused := call("pose_delegate_handoff", map[string]any{"run": attempt, "to": "auto", "apply": true})
	out := string(mustJSON(refused))
	if refused["refused"] != true || refused["reason_code"] != preview["reason_code"] || refused["reason_code"] == nil || strings.Contains(out, "supervisors") || strings.Contains(out, "SYNTHETIC") {
		t.Fatalf("preview %v, applied %s", preview, out)
	}
}

// Review round 3, B06: repeating a resume or a handoff of a predecessor
// whose continuation exists returns that continuation detached, over MCP,
// as the foreground CLI does, and runs no agent again.
func TestDelegateToolsOverMCPReturnAnExistingContinuation(t *testing.T) {
	t.Parallel()
	root := dispatchInstance(t)
	writeDelegation(t, root, delegationPolicy(limitingAgent, continuingAgent))
	call := delegateMCP(t, root)
	for _, op := range []string{"resume", "handoff"} {
		started := call("pose_delegate_start", map[string]any{"purpose": "review", "target": "spec:alpha", "agent": "stopper", "label": op, "reason": op, "apply": true})
		attempt, _ := started["attempt"].(string)
		waited := call("pose_delegate_wait", map[string]any{"run": attempt, "timeout_seconds": 60})
		predecessor, _ := waited["run"].(string)
		if waited["state"] != "interrupted" || predecessor == "" {
			t.Fatalf("%s: the run did not stop: %v", op, waited)
		}
		args := map[string]any{"run": predecessor, "apply": true}
		if op == "handoff" {
			args["to"] = "continuer"
		}
		first := call("pose_delegate_"+op, args)
		done := call("pose_delegate_wait", map[string]any{"run": attempt, "timeout_seconds": 60})
		if first["attempt"] != attempt || done["state"] != "completed" {
			t.Fatalf("%s: %v then %v", op, first, done)
		}
		before, _, _ := posemodel.Delegations(posemodel.Store{Root: root}).ListDelegationAttempts()
		again := call("pose_delegate_"+op, args)
		after, _, _ := posemodel.Delegations(posemodel.Store{Root: root}).ListDelegationAttempts()
		if again["attempt"] != attempt || again["refused"] != nil || len(after) != len(before) {
			t.Fatalf("%s repeated: %v", op, again)
		}
		if replay := call("pose_delegate_wait", map[string]any{"run": attempt, "timeout_seconds": 60}); replay["run"] != done["run"] {
			t.Fatalf("%s repeated ran again: %v, first %v", op, replay, done)
		}
	}
}

// Review round 4, B07: a task's existing continuation, too, is returned
// detached and over MCP as the foreground CLI returns it, with and without
// --record, and no agent runs again.
func TestDelegateToolsOverMCPReturnAnExistingTaskContinuation(t *testing.T) {
	for _, record := range []bool{true, false} {
		for _, op := range []string{"resume", "handoff"} {
			t.Run(fmt.Sprintf("%s/record=%t", op, record), func(t *testing.T) {
				root, _, prompt := taskInstance(t)
				initial := []string{"delegate", "task", prompt, "--agent", "limited", "--json"}
				if record {
					initial = append(initial, "--record")
				}
				runPoseSplit(t, root, initial...)
				runs, lost := (posemodel.DelegationTasks{Root: root}).ReadDelegationTaskRuns()
				if len(runs) != 1 || len(lost) > 0 {
					t.Fatalf("runs %d, lost %v", len(runs), lost)
				}
				predecessor := runs[0].RunID
				call := delegateMCP(t, root)
				args := map[string]any{"run": predecessor, "apply": true}
				cli := []string{"delegate", op, predecessor, "--json"}
				if op == "handoff" {
					args["to"] = "worker"
					cli = append(cli, "--to", "worker")
				}
				first := call("pose_delegate_"+op, args)
				attempt, _ := first["attempt"].(string)
				done := call("pose_delegate_wait", map[string]any{"run": attempt, "timeout_seconds": 30})
				if attempt == "" || done["state"] != "completed" {
					t.Fatalf("first %v, then %v", first, done)
				}
				again := call("pose_delegate_"+op, args)
				code, out := runBuilt(t, root, append(cli, "--detach")...)
				if again["attempt"] != attempt || again["refused"] != nil || code != 0 || !strings.Contains(out, attempt) {
					t.Fatalf("repeated: MCP %v, --detach %d %s", again, code, out)
				}
				after, _ := (posemodel.DelegationTasks{Root: root}).ReadDelegationTaskRuns()
				if len(after) != 2 {
					t.Fatalf("a repeat ran an agent: %d runs", len(after))
				}
			})
		}
	}
}

// Review round 4, F08: a run that started hands its attempt back once; the
// file the caller consumed is not written again when the run ends.
func TestDetachedRunHandsBackOnce(t *testing.T) {
	t.Parallel()
	root := dispatchInstance(t)
	writeDelegation(t, root, delegationPolicy(`"slow": {"vendor": "test", "model": "s-1", "commands": {"read": ["sh", "-c", "cat >/dev/null; sleep 1; echo decision: approved"]}}`))
	call := delegateMCP(t, root)
	started := call("pose_delegate_start", map[string]any{"purpose": "review", "target": "spec:alpha", "agent": "slow", "apply": true})
	call("pose_delegate_wait", map[string]any{"run": started["attempt"], "timeout_seconds": 30})
	time.Sleep(500 * time.Millisecond)
	if left, _ := filepath.Glob(filepath.Join(root, ".pose", "review-private", "supervisors", "*.handback*")); len(left) != 0 {
		t.Fatalf("hand-backs left: %v", left)
	}
}
