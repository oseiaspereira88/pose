package cli

import (
	"os"
	"path/filepath"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// TestDoctorExpectsTheSchemaOfTheLayout covers spec
// pose-instance-layout-switch R7: doctor compares an instance's
// schema-version with the schema its layout carries, so a layout-2 instance
// at schema 2 is current and one at layout 1 expects 1.
func TestDoctorExpectsTheSchemaOfTheLayout(t *testing.T) {
	t.Parallel()
	for layout, want := range map[string]int{"": 1, `,"layout_version":2`: 2} {
		root := t.TempDir()
		os.MkdirAll(filepath.Join(root, ".pose"), 0o755)
		os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte(`{"schema_version":1,"project_id":"p"`+layout+`}`), 0o644)
		posemodel.ForgetInstanceLayoutVersion(root)
		if got := engineSchemaVersion(root); got != want {
			t.Errorf("R7: layout %q expects schema %d, doctor says %d", layout, want, got)
		}
	}
}
