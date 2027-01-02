package cli

import (
	"bytes"
	"github.com/harne8/pose-mcp/internal/pose"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContextFutureSelection(t *testing.T) {
	self, other, _ := setupTwoProjectPortfolio(t)
	t.Setenv("POSE_PROJECT_ROOTS", "")
	if err := os.WriteFile(filepath.Join(other, ".pose/project.json"), []byte(`{"project_id":"other-project","layout_version":999}`), 0644); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := cmdProjectContext(self, []string{"--project-id", "other-project", "--json"}, &out, &stderr); code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), "pose update") {
		t.Fatalf("%d %s %s", code, out.String(), stderr.String())
	}
}
func TestContextFutureText(t *testing.T) {
	self, other, _ := setupTwoProjectPortfolio(t)
	t.Setenv("POSE_PROJECT_ROOTS", "")
	if err := os.WriteFile(filepath.Join(other, ".pose/project.json"), []byte(`{"project_id":"other-project","layout_version":999}`), 0644); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := cmdProjectContext(self, []string{"--task", "xref:other-project/spec:upstream"}, &out, &stderr); code != 0 || !strings.Contains(out.String(), "pose update") || !strings.Contains(out.String(), "unavailable-project") {
		t.Fatalf("%d %s %s", code, out.String(), stderr.String())
	}
}
func TestProfileCollisionAfterLayoutMapping(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, dir := range []string{".pose/specs", ".pose/project/specs"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".pose/project.json"), []byte(`{"layout_version":2}`), 0644); err != nil {
		t.Fatal(err)
	}
	legacy := ".pose/specs/report.json"
	target := filepath.Join(root, pose.ResolveInstanceRef(root, legacy))
	var out bytes.Buffer
	if code := cmdCheck(root, []string{"--cpu-profile", target, "--json-out", legacy}, &out, &out); code != 2 || !strings.Contains(out.String(), "--cpu-profile") {
		t.Fatalf("%d %s", code, out.String())
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
