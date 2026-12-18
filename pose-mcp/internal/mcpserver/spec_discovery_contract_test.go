package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/pose"
)

// Conductor reads the text result. Gantt and metrics use the spec lister,
// retrospective reads the same response into a date projection.
func TestSpecDiscoveryConductorLegacy(t *testing.T) {
	root := t.TempDir()
	writeCursorSpec(t, root, "current")
	path := filepath.Join(root, ".pose", "specs", "old.md")
	if err := os.WriteFile(path, []byte("---\nslug: old\nstatus: done\ncreated_at: 2024-02-01\ncompleted_at: 2024-02-20\n---\n\n# Old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	server := New(pose.Store{Root: root})
	query := func(args string, total int) {
		t.Helper()
		rpc := rpcRequest{JSONRPC: "2.0", ID: json.RawMessage("1"), Method: "tools/call", Params: json.RawMessage(`{"name":"pose_list_specs","arguments":` + args + `}`)}
		raw, err := json.Marshal(server.dispatchRPC(context.Background(), rpc))
		if err != nil {
			t.Fatal(err)
		}
		var wire struct {
			Result struct {
				IsError bool
				Content []struct{ Text string }
			}
		}
		if err := json.Unmarshal(raw, &wire); err != nil || len(wire.Result.Content) == 0 {
			t.Fatalf("invalid response: %s", raw)
		}
		text := wire.Result.Content[0].Text
		if total < 0 {
			if !wire.Result.IsError || !strings.Contains(text, "catalogue-incomplete") {
				t.Fatalf("unread artifact hidden: %s", text)
			}
			return
		}
		var list struct {
			Total, Count int
			Specs        []struct {
				Slug, Status string
				Created      string `json:"created_at"`
				Completed    string `json:"completed_at"`
			}
		}
		if wire.Result.IsError || json.Unmarshal([]byte(text), &list) != nil || list.Total != total || list.Count != total || len(list.Specs) != total || strings.Contains(text, "discovery_contract") {
			t.Fatalf("legacy listing: %s", text)
		}
		last := list.Specs[total-1]
		if last.Slug != "old" || last.Status != "done" || last.Created != "2024-02-01" || last.Completed != "2024-02-20" {
			t.Fatalf("lost completed spec: %+v", last)
		}
	}
	query("{}", 2)
	query(`{"status":"done"}`, 1)
	if err := os.WriteFile(path, []byte("---\nslug: old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	query("{}", -1)
	query(`{"status":"done"}`, -1)
}

func TestSpecDiscoveryNegotiation(t *testing.T) {
	root := t.TempDir()
	for _, slug := range []string{"a", "b", "c"} {
		writeCursorSpec(t, root, slug)
	}
	path := filepath.Join(root, ".pose", "specs", "old.md")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	old := "---\nslug: old\nstatus: done\ncreated_at: 2026-07-01\n---\n"
	write(old)
	s := New(pose.Store{Root: root})
	call := func(args string) map[string]any {
		t.Helper()
		data, err := s.dispatch(t.Context(), "pose_list_specs", json.RawMessage(args))
		if err != nil {
			t.Fatal(err)
		}
		return data.(map[string]any)
	}
	reject := func(args, reason string) {
		t.Helper()
		_, err := s.dispatch(t.Context(), "pose_list_specs", json.RawMessage(args))
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Fatalf("%s: expected %s, got %v", args, reason, err)
		}
	}
	const prefix = `{"discovery_contract":"spec-discovery/v2"`
	const legacy = `{"discovery_contract":"spec-discovery/v1"`
	if result := call(legacy + `}`); result["total"] != 4 || result["selection"] != nil {
		t.Fatal(result)
	}
	for _, input := range []string{`{"visibility":"active"}`, legacy + `,"storage":"any"}`} {
		reject(input, "discovery-contract-required")
	}
	for _, suffix := range []string{`,"visibility":null}`, `,"storage":false}`, `,"visibility":"unknown"}`, `,"visibility":"all","visibility":"active"}`, `,"status":"bad"}`, `,"storage":"tree","Storage":"any"}`, `,"discovery_contract":"spec-discovery/v1"}`} {
		reject(prefix+suffix, "pose_list_specs")
	}
	reject(prefix+`,"visibility":"active","status":"done"}`, "selection-conflict")
	first := call(prefix + `,"limit":1}`)
	if first["discovery_contract"] != pose.SpecDiscoveryV2 || first["excluded_terminal"] != 1 || first["total"] != 3 || first["count"] != 1 || first["count_basis"] != "exact" || first["next_cursor"] == "" {
		t.Fatal(first)
	}
	cursor := `,"limit":1,"cursor":"` + first["next_cursor"].(string) + `"}`
	call(prefix + `,"storage":"any","visibility":"active"` + cursor)
	for _, other := range []string{legacy, prefix + `,"visibility":"all"`, prefix + `,"storage":"tree"`, prefix + `,"sort":"slug"`} {
		reject(other+cursor, "cursor")
	}
	page := call(prefix + `,"status":"done,DRAFT","limit":1}`)
	if page["total"] != 4 {
		t.Fatal(page)
	}
	call(prefix + `,"status":"draft,done","limit":1,"cursor":"` + page["next_cursor"].(string) + `"}`)
	write(old + "edit outside active work")
	reject(prefix+cursor, "cursor")
	write("---\nslug: old\n")
	reject(prefix+`}`, "catalogue-incomplete")
}
