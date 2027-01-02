package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-instance-layout-switch R5: in a layout-2 instance, a manual that
// cites a layout-1 path names a barrier file; pose check reports it with the
// path the layout keeps it at.
func TestCheckFlagsALayoutOneReferenceInALayoutTwoManual(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	var out, errB bytes.Buffer
	if code := Main([]string{"install", repo, "--skip-mcp"}, &out, &errB); code != 0 {
		t.Fatalf("install exit=%d\n%s\n%s", code, out.String(), errB.String())
	}
	manual := filepath.Join(repo, "POSE.md")
	raw, err := os.ReadFile(manual)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manual, append(raw, []byte("\nOld notes in `.pose/specs/`.\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errB.Reset()
	code := 0
	code = invocationIn(repo).Main([]string{"check", "--strict"}, &out, &errB)
	text := out.String() + errB.String()
	if code == 0 || !strings.Contains(text, `".pose/specs" is at ".pose/project/specs"`) {
		t.Fatalf("check exit=%d did not flag the layout-1 reference:\n%s", code, text)
	}
}
