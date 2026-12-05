package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch review round 3 of pose-instance-path-resolver, skills-link-false-pass:
// a link whose file exists only at the other layout's spelling is broken for
// a Markdown reader, and the finding says where the file is.
func TestASkillLinkIsCheckedWhereTheReaderOpensIt(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte(`{"schema_version":1,"project_id":"p","layout_version":2}`), 0o644)
	posemodel.ForgetInstanceLayoutVersion(root)
	mapped := posemodel.ResolveInstanceRef(root, ".pose/specs/x.md")
	if mapped == ".pose/specs/x.md" {
		t.Skip("layout 2 does not map specs in this build")
	}
	os.MkdirAll(filepath.Join(root, filepath.Dir(filepath.FromSlash(mapped))), 0o755)
	os.WriteFile(filepath.Join(root, filepath.FromSlash(mapped)), []byte("x"), 0o644)
	skillDir := filepath.Join(root, ".agents", "skills", "s")
	os.MkdirAll(skillDir, 0o755)
	issues := checkSkillLinks(root, "s", skillDir, "see [x](../../../.pose/specs/x.md)")
	if len(issues) != 1 || !strings.Contains(issues[0].Message, mapped) {
		t.Fatalf("a link to the other layout's spelling: %+v", issues)
	}
}
