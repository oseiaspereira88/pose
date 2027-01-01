package mcpserver_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/cli"
	"github.com/harne8/pose-mcp/internal/mcpserver"
	"github.com/harne8/pose-mcp/internal/pose"
)

// Every read of the queue answers the same through the CLI and MCP, in the
// default project and in another one of the same server, whose specs differ.
func TestNextWorkParityAcrossProjects(t *testing.T) {
	ready := "## 2. Requirements\n- R1: x\n## 4. Tasks\n- [x] done\n- [ ] Review\n## 6. Validation\n### Execution log\nRan.\n### Requirement trace\n- R1 [satisfied] test:X\n## 7. Final Report\nDone.\n"
	project := func(id string, specs map[string]string) string {
		root := t.TempDir()
		write := func(rel, body string) {
			path := filepath.Join(root, rel)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write(".pose/project.json", `{"schema_version":1,"project_id":"`+id+`"}`)
		write(".pose/policy/review.json", `{"schema_version":2,"enabled":false,"profiles":{"spec":"spec-closeout@1"}}`)
		for slug, body := range specs {
			write(".pose/specs/2026-10-01-"+slug+".md", "---\nslug: "+slug+"\n"+body)
		}
		for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=F", "-c", "user.email=f@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "fixture"}} {
			if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
		}
		return root
	}
	first := project("proj.first", map[string]string{
		"build": "status: in-progress\n---\n# Spec: build\n## 2. Requirements\n- R1: x\n## 4. Tasks\n- [ ] do\n",
		"done":  "status: in-progress\n---\n# Spec: done\n" + ready,
	})
	second := project("proj.second", map[string]string{
		"draft": "status: draft\n---\n# Spec: draft\n## 2. Requirements\n- R1: x\n",
		// Blocked on the other project: only a federated reader sees it.
		"wait": "status: in-progress\ndepends_on: xref:proj.first/spec:build\n---\n# Spec: wait\n" + ready,
	})
	roots := map[string]string{"proj.first": first, "proj.second": second}
	raw, _ := json.Marshal(roots)
	t.Setenv("POSE_PROJECT_ROOTS", string(raw))
	t.Setenv("HARNE8_PROJECTS_DIR", "")
	srv := httptest.NewServer(mcpserver.NewWithRoots(pose.NewRoots(pose.RootsConfig{DefaultRoot: first, DefaultProjectID: "proj.first", Explicit: roots})).Handler("", ""))
	defer srv.Close()
	actions := map[string]bool{}
	for id, root := range roots {
		t.Setenv("POSE_DEFAULT_PROJECT_ID", id)
		t.Setenv("POSE_PROJECT_ROOT", root)
		t.Chdir(root)
		queues := []string{"implementation", "review", "spec:build", "spec:done", "review:spec:done"}
		if id == "proj.second" {
			queues = []string{"implementation", "review", "spec:draft", "spec:wait", "review:spec:wait"}
		}
		for _, queue := range queues {
			var stdout, stderr bytes.Buffer
			if code := cli.Main([]string{"next", queue, "--json"}, &stdout, &stderr); code != 0 {
				t.Fatal(id, queue, code, stderr.String())
			}
			var fromCLI, fromMCP map[string]any
			if err := json.Unmarshal(stdout.Bytes(), &fromCLI); err != nil {
				t.Fatal(err)
			}
			resp, err := http.Post(srv.URL+"/mcp", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pose_next","arguments":{"project_id":"`+id+`","queue":"`+queue+`"}}}`))
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			var out governanceReadViewJSONRPCResponse
			if err := json.Unmarshal(body, &out); err != nil || json.Unmarshal(out.Result.StructuredContent, &fromMCP) != nil {
				t.Fatal(id, queue, string(body))
			}
			if !reflect.DeepEqual(fromCLI, fromMCP) {
				t.Errorf("%s %s:\ncli %v\nmcp %v", id, queue, fromCLI, fromMCP)
			}
			if strings.HasSuffix(queue, "spec:wait") && fromCLI["blocking"] == nil {
				t.Errorf("%s hides the dependency on the other project: %v", queue, fromCLI)
			}
			actions[fromCLI["action"].(string)] = true
		}
	}
	for _, want := range []string{"implement", "review", "close", "start"} {
		if !actions[want] {
			t.Errorf("no query answered %s: %v", want, actions)
		}
	}
}
