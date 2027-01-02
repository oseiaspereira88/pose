package cli

import (
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-instance-layout-switch R10: a script reads where the instance's
// layout keeps a path through pose path, in either layout and from either
// spelling.
func TestPathPrintsWhereTheLayoutKeepsAPath(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		layout int
		want   []string
	}{
		{posemodel.LayoutVersion1, []string{".pose/specs", ".pose/policy/review.json", "docs/x.md"}},
		{posemodel.LayoutVersion2, []string{".pose/project/specs", ".pose/governance/policy/review.json", "docs/x.md"}},
	} {
		root := t.TempDir()
		if _, err := posemodel.DeclareNewInstanceLayoutIn(posemodel.NativeFiles(), root, "proj.p", "p", tc.layout); err != nil {
			t.Fatal(err)
		}
		posemodel.ForgetInstanceLayoutVersion(root)
		code, out := runPose(t, root, "path", ".pose/specs", ".pose/governance/policy/review.json", "docs/x.md")
		if code != 0 || strings.Fields(out)[0] != tc.want[0] || strings.Join(strings.Fields(out), " ") != strings.Join(tc.want, " ") {
			t.Fatalf("layout %d: pose path printed %d %q, want %v", tc.layout, code, out, tc.want)
		}
		code, out = runPose(t, root, "path", "--absolute", ".pose/specs")
		if code != 0 || strings.TrimSpace(out) != filepath.Join(root, filepath.FromSlash(tc.want[0])) {
			t.Fatalf("layout %d: --absolute printed %d %q", tc.layout, code, out)
		}
	}
	root := t.TempDir()
	if code, _ := runPose(t, root, "path"); code != 2 {
		t.Fatalf("pose path without a path exited %d", code)
	}
	if code, _ := runPose(t, root, "path", "--nope", ".pose/specs"); code != 2 {
		t.Fatalf("pose path with an unknown flag exited %d", code)
	}
	if code, _ := runPose(t, root, "path", filepath.Join(root, ".pose")); code != 2 {
		t.Fatalf("pose path with an absolute path exited %d", code)
	}
}
