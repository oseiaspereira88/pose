package mcpserver_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"github.com/harne8/pose-mcp/internal/cli"
	"github.com/harne8/pose-mcp/internal/mcpserver"
	"github.com/harne8/pose-mcp/internal/pose"
)

// A cursor may split the result, but concatenating pages must reproduce
// the complete CLI selection, including its order and dependency fields.
func TestCommonReadsHTTPCLI(t *testing.T) {
	root := governanceReadViewParityFixture(t)
	governanceReadViewParitySelectCLIProject(t, root)
	server := httptest.NewServer(mcpserver.New(pose.Store{Root: root}).Handler("", ""))
	defer server.Close()
	var out, stderr bytes.Buffer
	inv := cli.Invocation{Dir: root, Getenv: os.Getenv, Environ: os.Environ}
	if code := inv.Main([]string{"specs", "--status", "draft", "--json"}, &out, &stderr); code != 0 {
		t.Fatalf("CLI %d %s", code, &stderr)
	}
	var want, got []any
	if err := json.Unmarshal(out.Bytes(), &want); err != nil || len(want) != 2 {
		t.Fatal(err, out.String())
	}
	args := map[string]any{"status": "draft", "limit": 1}
	for i := range want {
		body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": i + 1, "method": "tools/call", "params": map[string]any{"name": "pose_list_specs", "arguments": args}})
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.Post(server.URL+"/mcp", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		var rpc governanceReadViewJSONRPCResponse
		err = json.NewDecoder(resp.Body).Decode(&rpc)
		resp.Body.Close()
		if err != nil || resp.StatusCode != 200 || rpc.Error != nil || rpc.Result.IsError {
			t.Fatalf("HTTP %v %+v", err, rpc)
		}
		var page struct {
			Specs        []any
			Count, Total int
			Next         string `json:"next_cursor"`
		}
		if err := json.Unmarshal(rpc.Result.StructuredContent, &page); err != nil {
			t.Fatal(err)
		}
		if page.Total != len(want) || page.Count != 1 || len(page.Specs) != 1 || (page.Next == "") != (i == len(want)-1) {
			t.Fatalf("page %d: %+v", i, page)
		}
		got = append(got, page.Specs...)
		args["cursor"] = page.Next
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("HTTP %v CLI %v", got, want)
	}
}
