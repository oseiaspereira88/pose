package pose

import "testing"

// Batch round 26, N9ReportIdentity: a layout-1 instance records the report
// under the name it read, even a layout-2-shaped one.
func TestALayoutOneReportKeepsItsName(t *testing.T) {
	raw := []byte(`{"schema_version":1,"generated_at":"2026-12-11T00:00:00Z","checks":[{"id":"m:test","module":"m","name":"test","severity":"required","evidence_class":"unit","outcome":"pass"}]}`)
	shaped := ".pose/project/assessments/delivery-validation.json"
	if LayoutV1Path(shaped) == shaped {
		t.Skip("the shaped path maps to itself")
	}
	results, err := ParseDeliveryValidationRunAt(t.TempDir(), raw, shaped)
	if err != nil || len(results) != 1 {
		t.Fatalf("%v %v", results, err)
	}
	if results[0].Report != shaped {
		t.Fatalf("N9ReportIdentity: a layout-1 instance recorded %q for the report it read at %q", results[0].Report, shaped)
	}
}
