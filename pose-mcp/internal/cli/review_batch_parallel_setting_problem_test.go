package cli

import (
	"os"
	"path/filepath"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 26, F07: an invalid parallelism setting is reported with its
// fallback to one group.
func TestAnInvalidParallelismSettingIsReported(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := posemodel.SettingsPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"schema_version":1,"values":{"review.batch_parallel_groups":"zero"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	n, problem, err := batchParallelismOf(root, 4, 0)
	if err != nil || n != 1 || problem == "" {
		t.Fatalf("an invalid setting was not reported: %d %q %v", n, problem, err)
	}
}
