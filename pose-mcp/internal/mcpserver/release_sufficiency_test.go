package mcpserver

import (
	"github.com/harne8/pose-mcp/internal/pose"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func releaseServer(t *testing.T) (string, *httptest.Server) {
	root := t.TempDir()
	for rel, body := range map[string]string{
		".pose/release-policy.json":            `{"schema_version":1,"adopted_at":"2026-08-03","provider":"github","repository":"owner/repo","version_source":{"kind":"text","path":"VERSION"}}`,
		"VERSION":                              "1.0.0\n",
		".pose/specs/alpha/spec.md":            "---\nslug: alpha\nstatus: draft\n---\n",
		".pose/changelogs/unreleased/alpha.md": "---\nspec: alpha\ncategory: added\nbreaking: false\n---\n\nAdds alpha.\n",
	} {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0755)
		if e := os.WriteFile(p, []byte(body), 0644); e != nil {
			t.Fatal(e)
		}
	}
	ts := httptest.NewServer(New(pose.Store{Root: root}).Handler("", ""))
	t.Cleanup(ts.Close)
	return root, ts
}
func TestReleaseSufficiencyMCP(t *testing.T) {
	_, ts := releaseServer(t)
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pose_release_status","arguments":{"version":"v1.0.0","plan":true}}}`)
	data, ok := out.Result["structuredContent"].(map[string]any)
	if !ok || data["dry_run"] != true || len(data["blockers"].([]any)) == 0 {
		t.Fatal(out)
	}
}

func TestReleaseSelectionMCP(t *testing.T) {
	root, ts := releaseServer(t)
	if err := os.WriteFile(filepath.Join(root, ".pose/specs/alpha/spec.md"), []byte("---\nslug: alpha\nstatus: done\n---\n"), 0644); err != nil {
		t.Fatal(err)
	}
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pose_release_status","arguments":{"version":"v1.0.0","plan":true,"scope":"spec:alpha"}}}`)
	data, ok := out.Result["structuredContent"].(map[string]any)
	if !ok || data["scope"] != "spec:alpha" || len(data["blockers"].([]any)) != 0 {
		t.Fatal(out)
	}
	if _, err := os.Stat(filepath.Join(root, ".pose/releases")); !os.IsNotExist(err) {
		t.Fatal("mutated preview")
	}
}
