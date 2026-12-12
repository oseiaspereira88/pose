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

// Batch review round 3 of pose-instance-path-resolver: every MCP tool that
// reads a project refuses a layout this engine does not know before any
// reader or request side effect.
func TestMCPToolsRefuseAnUnknownLayout(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte(`{"schema_version":1,"project_id":"p","layout_version":99}`), 0o644)
	server := New(pose.Store{Root: root})
	for _, tool := range []string{"pose_extension_list", "pose_validate_request", "pose_list_specs"} {
		_, err := server.dispatch(context.Background(), tool, json.RawMessage(`{}`))
		if err == nil || !strings.Contains(err.Error(), "layout version 99") {
			t.Errorf("%s ran on an unknown layout: %v", tool, err)
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(root, ".pose")); len(entries) != 1 {
		t.Fatalf("a refused tool wrote under .pose/: %d entries", len(entries))
	}
}

// Batch round 29, N2: pose_mcp_context does not read the policies of a
// selected project whose layout this engine does not know; it says to
// update the engine, and refuses a task context outright.
func TestMCPContextRefusesAnUnknownLayout(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte(`{"schema_version":1,"project_id":"p","layout_version":99}`), 0o644)
	server := NewWithRoots(pose.NewRoots(pose.RootsConfig{DefaultRoot: root, DefaultProjectID: "proj.p"}))
	out, err := server.dispatch(context.Background(), "pose_mcp_context", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("the diagnostic itself failed: %v", err)
	}
	raw, _ := json.Marshal(out)
	text := string(raw)
	if !strings.Contains(text, "update-engine") || !strings.Contains(text, "layout version 99") || strings.Contains(text, "context_revision") {
		t.Fatalf("N2: an unknown layout's context was read: %s", text)
	}
	if _, err := server.dispatch(context.Background(), "pose_mcp_context", json.RawMessage(`{"task_ref":"spec:x"}`)); err == nil || !strings.Contains(err.Error(), "layout version 99") {
		t.Fatalf("N2: a task context was resolved on an unknown layout: %v", err)
	}
}
