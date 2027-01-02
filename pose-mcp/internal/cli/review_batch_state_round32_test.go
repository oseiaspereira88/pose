package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 32, N406: a batch record whose state is missing or unknown is
// not taken for a finished batch: the lookup says it cannot tell.
func TestABatchRecordWithAnUnknownStateIsNotClosed(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	dir, err := batchGitDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, state := range map[string]string{"a.json": `"finished"`, "b.json": `"half\nopen"`} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(`{"schema":"`+reviewBatchSchema+`","id":"x","state":`+state+`}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := loadOpenBatch(root)
	if b != nil || err == nil || !strings.Contains(err.Error(), "unknown state") || strings.Contains(err.Error(), "\n") {
		t.Fatalf("N406: an unknown state read as closed: %v %v", b, err)
	}
	if err := os.Remove(filepath.Join(dir, "b.json")); err != nil {
		t.Fatal(err)
	}
	if b, err := loadOpenBatch(root); b != nil || err != nil {
		t.Fatalf("a finished record is closed: %v %v", b, err)
	}
	// Batch round 32, N408: the warning escapes what the record says.
	if w := policyChangeOpenBatchWarning(root, "x"); w != "" {
		t.Fatalf("no open batch, no warning: %q", w)
	}
	if err := os.WriteFile(filepath.Join(dir, "c.json"), []byte(`{"schema":"`+reviewBatchSchema+`","id":"evil\nforged line","state":"open"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if w := policyChangeOpenBatchWarning(root, "x"); strings.Contains(w, "\n") || !strings.Contains(w, `evil\nforged`) {
		t.Fatalf("N408: the batch id was not escaped: %q", w)
	}
}
