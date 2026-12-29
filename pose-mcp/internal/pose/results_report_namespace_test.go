package pose

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 27 of pose-instance-path-resolver, N2: in layout 1 a result
// read from another report spelling is another file, not the results file
// the policy names.
func TestLayoutOneComparesReportNamesExactly(t *testing.T) {
	root := t.TempDir()
	policy := filepath.Join(root, ".pose", "policy", "delivery.json")
	if err := os.MkdirAll(filepath.Dir(policy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(policy, []byte(`{"schema_version":1,"enabled":true,"results_path":".pose/results/delivery-validation.json","roots":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	other := ".pose/delivery/results/delivery-validation.json"
	if LayoutV1Path(other) != ".pose/results/delivery-validation.json" {
		t.Fatal("fixture: not the layout-2 spelling of the policy's file")
	}
	graph := DeliveryIntegrityGraph{ValidationResults: []DeliveryValidationResult{{Report: other}}}
	if reason := resultsFileDisagrees(root, FilesOrNative(nil), graph); reason != "" {
		t.Fatalf("N2: a result of another report was held against the policy's file: %s", reason)
	}
}
