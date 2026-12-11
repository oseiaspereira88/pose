package cli

import (
	"strings"
	"testing"
)

// Spec pose-engine-diagnoses-operating-pitfalls R6: changing a setting while
// a review batch is open says what it costs the batch.
func TestASettingChangeWarnsAboutAnOpenBatch(t *testing.T) {
	root, _ := suggestChangesRepo(t)
	code, out := runPose(t, root, "settings", "set", "work.max_parallel_specs", "2", "--apply")
	if code != 0 || strings.Contains(out, "is open") {
		t.Fatalf("no batch: %d %s", code, out)
	}
	if err := saveBatch(root, &reviewBatch{Schema: reviewBatchSchema, ID: "b1", State: "open"}); err != nil {
		t.Fatal(err)
	}
	code, out = runPose(t, root, "settings", "set", "work.max_parallel_specs", "3", "--apply")
	if code != 0 || !strings.Contains(out, "review batch b1 is open") {
		t.Fatalf("open batch: %d %s", code, out)
	}
	code, out = runPose(t, root, "settings", "unset", "work.max_parallel_specs", "--apply", "--json")
	if code != 0 || !strings.Contains(out, `"warning"`) {
		t.Fatalf("open batch, json: %d %s", code, out)
	}
}
