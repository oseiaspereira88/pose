package mcpserver

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/harne8/pose-mcp/internal/pose"
)

func TestResidualTriageMCP(t *testing.T) {
	root := t.TempDir()
	for path, body := range map[string]string{
		".pose/project.json":               `{"schema_version":1,"project_id":"proj.triage"}`,
		".pose/results/f05.json":           `{"schema_version":1,"baseline_commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","inventory":{"open":1},"triage":[{"snapshot_number":1,"spec":"origin","source_ref":"spec:origin","text":"same","raw_disposition":"open"}]}`,
		".pose/specs/2026-10-01-origin.md": "---\nslug: origin\nstatus: done\n---\n## 7. Final Report\n### Follow-ups\n- [open] same\n",
	} {
		file := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	s := pose.Store{Root: root}
	want, err := pose.TriageFor(s).PreviewResidualTriage("f05.json")
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(New(s.Root).Handler("", ""))
	defer ts.Close()
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pose_get_followups","arguments":{"triage":"f05.json"}}}`)
	if out.Error != nil || out.Result["isError"] != false {
		t.Fatal(out)
	}
	got := out.Result["structuredContent"].(map[string]any)
	if got["preview_digest"] != want.Digest || got["current_open"] != float64(1) || got["matches"].(map[string]any)["text-candidate"] != float64(1) {
		t.Fatal(got)
	}
}
