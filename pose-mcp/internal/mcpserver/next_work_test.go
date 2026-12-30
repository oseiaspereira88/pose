package mcpserver

import (
	"encoding/json"
	"github.com/harne8/pose-mcp/internal/pose"
	"net/http/httptest"
	"os"
	"testing"
)

func TestNextWorkParity(t *testing.T) {
	s := pose.Store{Root: t.TempDir()}
	if err := os.MkdirAll(s.Root+"/.pose/specs", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Root+"/.pose/specs/example.md", []byte("---\nslug: example\nstatus: in-progress\n---\n# Example\n"), 0600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(s.Root).Handler("", ""))
	defer srv.Close()
	_, out := post(t, srv, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pose_next","arguments":{"queue":"spec:example"}}}`)
	direct, err := pose.WorkFor(s).NextWork("spec:example")
	if err != nil {
		t.Fatal(err)
	}
	expected, _ := json.Marshal(direct)
	var obj map[string]any
	if err = json.Unmarshal(expected, &obj); err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(obj)
	b, _ := json.Marshal(out.Result["structuredContent"])
	if string(a) != string(b) {
		t.Fatalf("%s vs %s", a, b)
	}
}

func TestNextWorkClaimPreviewAndApply(t *testing.T) {
	s := pose.Store{Root: t.TempDir()}
	if err := os.MkdirAll(s.Root+"/.pose/specs", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Root+"/.pose/specs/example.md", []byte("---\nslug: example\nstatus: in-progress\n---\n## 4. Tasks\n- [x] done\n"), 0600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(s.Root).Handler("", ""))
	defer srv.Close()
	for _, apply := range []string{"false", "true"} {
		_, out := post(t, srv, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pose_next_claim","arguments":{"queue":"review","agent":"worker","apply":`+apply+`}}}`)
		got, _ := out.Result["structuredContent"].(map[string]any)
		_, hasClaim := got["review_claim"].(string)
		if hasClaim != (apply == "true") || got["claimed"] != (apply == "true") || got["scope"] != "spec:example" {
			t.Fatal(out.Result)
		}
	}
}
