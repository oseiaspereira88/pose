package mcpserver_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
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

// Exercise publication through independent roots so neither channel can
// satisfy the other by replaying its journal. A refused write leaves no event.
func TestActionOpenHTTPCLI(t *testing.T) {
	for _, kind := range []string{"input", "unknown"} {
		t.Run(kind, func(t *testing.T) {
			var requests []pose.ActionRequest
			for _, channel := range []string{"http", "cli"} {
				root := governanceReadViewParityFixture(t)
				governanceReadViewParitySelectCLIProject(t, root)
				store := pose.Store{Root: root}
				const question = "Which input?"
				var refused bool
				if channel == "cli" {
					var out, stderr bytes.Buffer
					inv := cli.Invocation{Dir: root, Getenv: os.Getenv, Environ: os.Environ}
					code := inv.Main([]string{"action", "open", "--origin", "spec:base", "--kind", kind, "--question", question, "--requested-by", "agent:impl", "--target", "self", "--effect", "review:advisory", "--apply", "--json"}, &out, &stderr)
					refused = code != 0
					if refused && !strings.Contains(stderr.String(), "unknown kind") {
						t.Fatal(code, out.String(), stderr.String())
					}
				} else {
					server := httptest.NewServer(mcpserver.New(store).Handler("", ""))
					defer server.Close()
					args := map[string]any{"origin": "spec:base", "kind": kind, "question": question, "requested_by": "agent:impl", "targets": []string{"self"}, "effects": []string{"review:advisory"}, "apply": true}
					body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "pose_action_open", "arguments": args}})
					if err != nil {
						t.Fatal(err)
					}
					resp, err := http.Post(server.URL+"/mcp", "application/json", bytes.NewReader(body))
					if err != nil {
						t.Fatal(err)
					}
					defer resp.Body.Close()
					var rpc struct {
						Result struct {
							IsError bool
							Content []struct{ Text string }
						}
						Error any
					}
					if err := json.NewDecoder(resp.Body).Decode(&rpc); err != nil || resp.StatusCode != 200 || rpc.Error != nil {
						t.Fatalf("HTTP %v %+v", err, rpc)
					}
					refused = rpc.Result.IsError
					if refused && (len(rpc.Result.Content) == 0 || !strings.Contains(rpc.Result.Content[0].Text, "unknown kind")) {
						t.Fatal(rpc.Result.Content)
					}
				}
				if refused != (kind == "unknown") {
					t.Fatalf("%s refused=%v", channel, refused)
				}
				views, err := pose.ActionHistoryFor(store).ListActionRequests()
				if err != nil || (refused && len(views) != 0) || (!refused && len(views) != 1) {
					t.Fatalf("%s: %v %v", channel, views, err)
				}
				if !refused {
					requests = append(requests, views[0].Request)
				}
			}
			if len(requests) == 2 {
				a, b := requests[1], requests[0]
				if a.Question != b.Question || a.Kind != b.Kind || a.RequestedBy != b.RequestedBy || !reflect.DeepEqual(a.Targets, b.Targets) || !reflect.DeepEqual(a.Effects, b.Effects) {
					t.Fatalf("CLI %+v HTTP %+v", a, b)
				}
			}
		})
	}
}
