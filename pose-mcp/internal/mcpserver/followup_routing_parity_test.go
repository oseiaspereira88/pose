package mcpserver

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

func followupParityServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "pose")
	build := exec.Command("go", "build", "-buildvcs=false", "-o", binary, "../../cmd/pose")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the native binary: %v\n%s", err, out)
	}
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".pose/project.json", `{"schema_version":1,"project_id":"proj.parity"}`)
	write(".pose/policy/review.json", `{"schema_version":2,"enabled":false}`)
	write(".pose/specs/2026-10-01-origin.md", body)
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=f", "-c", "user.email=f@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "fixture"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	t.Setenv("POSE_EXECUTABLE", binary)
	t.Setenv("POSE_USAGE_DISABLED", "1")
	t.Setenv("POSE_FOLLOWUP_TODAY", "2026-10-12")

	ts := httptest.NewServer(New(posemodel.Store{Root: root}).Handler("", ""))
	t.Cleanup(ts.Close)
	return ts
}

func TestFollowupRoutingMCP(t *testing.T) {
	ts := followupParityServer(t, "---\nslug: origin\nstatus: done\n---\n## 7. Final Report\n### Follow-ups\n- [covered: missing] @id(cache) Cache\n- [open] Other (owner:@a crit:low review:2026-02-29)\n")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":201,"method":"tools/call","params":{"name":"pose_get_followups","arguments":{}}}`)
	if out.Error != nil || out.Result["isError"] != false {
		t.Fatalf("pose_get_followups: error=%+v result=%v", out.Error, out.Result)
	}
	fromMCP := out.Result["structuredContent"].(map[string]any)

	if fromMCP["open"] != float64(1) || len(fromMCP["routing_candidates"].([]any)) != 1 {
		t.Fatal(fromMCP)
	}
	_, att := post(t, ts, `{"jsonrpc":"2.0","id":202,"method":"tools/call","params":{"name":"pose_obligations","arguments":{}}}`)
	if att.Error != nil || att.Result["isError"] != false {
		t.Fatalf("pose_obligations: error=%+v result=%v", att.Error, att.Result)
	}
	report := att.Result["structuredContent"].(map[string]any)

	for _, doc := range []map[string]any{fromMCP, report} {
		data, _ := json.Marshal(doc)
		for _, term := range []string{"spec:origin#cache", "missing or unreadable", "invalid review date"} {
			if !strings.Contains(string(data), term) {
				t.Fatalf("missing %s: %s", term, data)
			}
		}
	}
	if len(report["attention"].(map[string]any)["residual"].([]any)) != 2 {
		t.Fatal(report)
	}
}
