package cli

import (
	"bytes"
	"encoding/json"
	"github.com/harne8/pose-mcp/internal/mcpserver"
	"github.com/harne8/pose-mcp/internal/pose"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
)

func TestMCPBoundReadParity(t *testing.T) {
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	fixture := followupFixture(t)
	for _, tc := range []struct {
		root, tool string
		args       []string
		input      map[string]any
	}{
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
			code, out := runBuilt(t, tc.root, tc.args...)
			var want any
			if code != 0 || json.Unmarshal([]byte(out), &want) != nil {
				t.Fatalf("CLI %d %.200s", code, out)
			}
			h := mcpserver.New(pose.Store{Root: tc.root}).Handler("", "")
			raw, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tc.tool, "arguments": tc.input}})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(raw))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			before := pose.CLIInProcessRuns()
			h.ServeHTTP(w, req)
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
			bound := tc.tool == "pose_suggest" || tc.tool == "pose_get_followups"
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
				t.Fatalf("MCP %.240s differs from CLI %.240s", w.Body.String(), out)
			}
		})
	}
}
