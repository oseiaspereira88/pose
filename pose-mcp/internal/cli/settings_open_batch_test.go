package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-engine-diagnoses-operating-pitfalls R6: changing a setting while
// a review batch is open says what it costs the batch.
func TestASettingChangeWarnsAboutAnOpenBatch(t *testing.T) {
	t.Parallel()
	root := settingsBatchFixture(t)
	code, out := invokeBatchSettings(t, root, "set", "work.max_parallel_specs", "2", "--apply")
	if code != 0 || strings.Contains(out, "is open") {
		t.Fatalf("no batch: %d %s", code, out)
	}
	if err := saveBatch(root, &reviewBatch{Schema: reviewBatchSchema, ID: "b1", State: "open"}); err != nil {
		t.Fatal(err)
	}
	code, out = invokeBatchSettings(t, root, "set", "work.max_parallel_specs", "3", "--apply")
	if code != 0 || !strings.Contains(out, "review batch b1 is open") {
		t.Fatalf("open batch: %d %s", code, out)
	}
	code, out = invokeBatchSettings(t, root, "unset", "work.max_parallel_specs", "--apply", "--json")
	if code != 0 || !strings.Contains(out, `"warning"`) {
		t.Fatalf("open batch, json: %d %s", code, out)
	}
}

func settingsBatchFixture(t *testing.T) string {
	t.Helper()
	root := newGitRepo(t)
	dir := filepath.Join(root, ".pose", "policy")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"schema_version":1,"values":{"work.contract_surfaces":["api/**"]}}`), 0644); err != nil {
		t.Fatal(err)
	}
	return root
}

func invokeBatchSettings(t *testing.T, root string, args ...string) (int, string) {
	t.Helper()
	var out, stderr bytes.Buffer
	code := fixtureInvocation(root).Main(append([]string{"settings"}, args...), &out, &stderr)
	return code, out.String() + stderr.String()
}
