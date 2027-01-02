package cli

import (
	"fmt"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 26, close-orders N704: the validation results a policy puts
// outside the default results directory are a close output, that exact path
// and nothing beside it.
func TestThePolicyResultsPathIsACloseOutput(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", fmt.Sprintf(`{"schema_version":%d,"results_path":"evidence/delivery-validation.json"}`, posemodel.DeliveryIntegritySchemaVersion))
	if policy, err := posemodel.LoadDeliveryPolicy(root); err != nil || policy.ResultsPath != "evidence/delivery-validation.json" {
		t.Fatalf("the fixture policy was not read: %+v %v", policy, err)
	}
	outputs := closeoutOutputs(root)
	if !closeoutOutput(outputs, "evidence/delivery-validation.json") {
		t.Fatalf("N704: the policy results path is not a close output: %v", outputs)
	}
	if closeoutOutput(outputs, "evidence/other.json") || closeoutOutput(outputs, "evidence/delivery-validation.json.bak") {
		t.Fatal("N704: a path beside the results path counted as a close output")
	}
	if !closeoutOutput(outputs, ".pose/specs/alpha/spec.md") {
		t.Fatal("a directory output stopped holding what is under it")
	}
}
