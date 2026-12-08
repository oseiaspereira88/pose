package pose

import "testing"

// Batch round 14, N16: a link whose target is named "missing" is not a
// missing link.
func TestALinkToMissingIsNotAMissingLink(t *testing.T) {
	item, ok := readClosureObservation(&governanceReadObservation{method: "readlink", path: "a", value: "missing"})
	if !ok || item.Digest == "missing" {
		t.Fatalf("a link to \"missing\" encodes as absence: %+v", item)
	}
}
