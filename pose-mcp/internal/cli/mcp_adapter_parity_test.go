package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/mcpserver"
	"github.com/harne8/pose-mcp/internal/pose"
)

func TestMCPBoundReadParity(t *testing.T) {
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	fixture := followupFixture(t)
	installed := followupFixture(t)
	mustWrite(t, extensionLockPath(installed), `{"schema_version":1,"extensions":{"z":{"version":"2","kind":"tool","files":{"z.md":"1","a.md":"2"}},"a":{"version":"1","kind":"skill","signature_verified":true,"files":{}}}}`)
	actions := actionCLIFixture(t)
	code, out := runBuilt(t, actions, append(append([]string{}, openArgs...), "--apply", "--json")...)
	var view pose.ActionRequestView
	if code != 0 || json.Unmarshal([]byte(out), &view) != nil || view.Request.ID == "" {
		t.Fatalf("fixture %d %.200s", code, out)
	}
	for _, tc := range []struct {
		root, tool string
		args       []string
		input      map[string]any
	}{
		{actions, "pose_action_requests", []string{"action", "list", "--json"}, map[string]any{}},
		{actions, "pose_action_requests", []string{"action", "list", "--state", "open", "--json"}, map[string]any{"state": "open"}},
		{actions, "pose_action_requests", []string{"action", "list", "--state", "resolved", "--json"}, map[string]any{"state": "resolved"}},
		{actions, "pose_action_requests", []string{"action", "show", view.Request.ID, "--json"}, map[string]any{"id": view.Request.ID}},
		{installed, "pose_extension_list", []string{"extension", "list", "--json"}, map[string]any{}},
		{fixture, "pose_extension_list", []string{"extension", "list", "--json"}, map[string]any{}},
		{fixture, "pose_governance_stats", []string{"stats", "governance", "--json"}, map[string]any{}},
		{fixture, "pose_insights", []string{"insights", "--json"}, map[string]any{}},
		{fixture, "pose_usage", []string{"usage", "--json"}, map[string]any{}},
		{fixture, "pose_skills_check", []string{"skills-check", "--tolerant"}, map[string]any{"strict": false}},
		{fixture, "pose_lint_spec", []string{"lint-spec", "alpha", "--tolerant"}, map[string]any{"slug": "alpha", "strict": false}},
		{repo, "pose_suggest", []string{"suggest", "feature", "--path", "pose-mcp", "--json"}, map[string]any{"task_type": "feature", "path": "pose-mcp"}},
		{fixture, "pose_get_followups", []string{"followups", "--open", "--json"}, map[string]any{"all": false}},
		{fixture, "pose_get_followups", []string{"followups", "--all", "--json"}, map[string]any{"all": true}},
		{fixture, "pose_next", []string{"next", "spec:alpha", "--json"}, map[string]any{"queue": "spec:alpha"}},
		{fixture, "pose_next", []string{"next", "implementation", "--json"}, map[string]any{"queue": "implementation"}},
		{fixture, "pose_next", []string{"next", "review", "--json"}, map[string]any{"queue": "review"}},
		{fixture, "pose_list_specs", []string{"specs", "--status", "done", "--json"}, map[string]any{"status": "done"}},
		{fixture, "pose_start_status", []string{"start", "spec:alpha", "--status", "--json"}, map[string]any{"slug": "alpha"}},
		{fixture, "pose_release_status", []string{"release", "status", "--json"}, map[string]any{}},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			var want any
			gate := tc.tool == "pose_skills_check" || tc.tool == "pose_lint_spec"
			if gate {
				binary := poseBinary(t)
				if tc.tool == "pose_lint_spec" {
					t.Setenv("POSE_EXECUTABLE", binary)
				}
				args := tc.args
				cmd := exec.Command(binary, args...)
				cmd.Dir = tc.root
				cmd.Env = append(os.Environ(), "POSE_USAGE_SUPPRESS_CLI=1")
				output, err := cmd.CombinedOutput()
				if err != nil && cmd.ProcessState == nil {
					t.Fatal(err)
				}
				exit := cmd.ProcessState.ExitCode()
				if exit < 0 || exit > 2 {
					t.Fatal(exit, string(output))
				}
				want = map[string]any{"command": "pose " + strings.Join(args, " "), "exit_code": float64(exit), "passed": exit == 0, "output": strings.TrimSpace(string(output))}
			} else {
				started := time.Now()
				code, out := runBuilt(t, tc.root, tc.args...)
				ended := time.Now()
				if code != 0 || json.Unmarshal([]byte(out), &want) != nil {
					t.Fatalf("CLI %d %.200s", code, out)
				}
				if tc.tool == "pose_usage" {
					checkUsageTime(t, "CLI", want, started, ended)
				}
			}
			h := mcpserver.New(tc.root).Handler("", "")
			raw, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tc.tool, "arguments": tc.input}})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(raw))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			before := pose.CLIInProcessRuns()
			started := time.Now()
			h.ServeHTTP(w, req)
			ended := time.Now()
			var rpc struct {
				Result struct {
					Structured any `json:"structuredContent"`
					IsError    bool
					Content    []struct{ Text string }
				}
				Error any
			}
			if err := json.Unmarshal(w.Body.Bytes(), &rpc); err != nil || rpc.Error != nil || rpc.Result.IsError || w.Code != 200 {
				t.Fatalf("MCP %v %.300s", err, w.Body.String())
			}
			bound := tc.tool == "pose_skills_check" || tc.tool == "pose_suggest" || tc.tool == "pose_get_followups"
			if !bound && pose.CLIInProcessRuns() != before {
				t.Fatal("domain read invoked CLI")
			}
			if bound && pose.CLIInProcessRuns() <= before {
				t.Fatal("read did not run in process")
			}
			got := rpc.Result.Structured
			if got == nil && len(rpc.Result.Content) == 1 {
				if err := json.Unmarshal([]byte(rpc.Result.Content[0].Text), &got); err != nil {
					t.Fatal(err)
				}
			}
			switch tc.tool {
			case "pose_usage":
				checkUsageTime(t, "MCP", got, started, ended)
			case "pose_action_requests":
				if tc.input["id"] == nil {
					m, ok := got.(map[string]any)
					rows, list := want.([]any)
					if !ok || !list || m["count"] != float64(len(rows)) {
						t.Fatal(got, want)
					}
					got = m["requests"]
				}
			case "pose_extension_list":
				var lock extensionLock
				if err := json.Unmarshal([]byte(mustParityJSON(want)), &lock); err != nil || lock.SchemaVersion != 1 {
					t.Fatal(err, want)
				}
				if tc.root == installed && len(lock.Extensions) != 2 {
					t.Fatal(want)
				}
				var ids []string
				for id := range lock.Extensions {
					ids = append(ids, id)
				}
				sort.Strings(ids)
				rows := []any{}
				for _, id := range ids {
					e := lock.Extensions[id]
					paths := []any{}
					for f := range e.Files {
						paths = append(paths, f)
					}
					sort.Slice(paths, func(i, j int) bool { return paths[i].(string) < paths[j].(string) })
					rows = append(rows, map[string]any{"id": id, "version": e.Version, "kind": e.Kind, "files": paths, "digest": e.Digest, "installed_at": e.InstalledAt, "signature_verified": e.SignatureVerified})
				}
				want = map[string]any{"count": float64(len(rows)), "extensions": rows}
			case "pose_list_specs":
				m, ok := got.(map[string]any)
				items, list := want.([]any)
				if !ok || !list || len(items) != 1 || m["count"] != float64(len(items)) || m["total"] != m["count"] {
					t.Fatalf("unexpected page %v %v", got, want)
				}
				got = m["specs"]
			case "pose_start_status":
				m, ok := got.(map[string]any)
				if !ok || m["preview"] == nil {
					t.Fatalf("missing preview %v", got)
				}
				got = m["status"]
			}
			if bound {
				for _, value := range []any{got, want} {
					if m, ok := value.(map[string]any); ok {
						delete(m, "generated_at")
					}
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("MCP %.240s differs from CLI %.240s", w.Body.String(), mustParityJSON(want))
			}
		})
	}
}

func mustParityJSON(value any) string { b, _ := json.Marshal(value); return string(b) }

// Usage timestamps have second precision. The two independent commands may
// straddle a second boundary, so verify each timestamp against its own call
// before comparing the rest of the reports.
func checkUsageTime(t *testing.T, adapter string, value any, start, end time.Time) {
	t.Helper()
	report, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%s usage report has type %T", adapter, value)
	}
	stamp, _ := report["generated_at"].(string)
	at, err := time.Parse(time.RFC3339, stamp)
	if err != nil || stamp != at.UTC().Format(time.RFC3339) || at.Before(start.Truncate(time.Second)) || at.After(end) {
		t.Fatalf("%s usage generated_at %q outside %v to %v or invalid", adapter, stamp, start, end)
	}
	delete(report, "generated_at")
}
