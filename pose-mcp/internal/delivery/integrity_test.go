package delivery

import (
	"strings"
	"testing"
)

// Spec pose-delivery-later-removal R3: a spec's own removal does not satisfy
// its own claim on the path, and the note says so.
func TestLaterRemovalOfAPathBySpecItselfSatisfiesNothing(t *testing.T) {
	removals := []ArtifactRemoval{{Spec: "a", Path: "p", Commit: "c", Supersedes: map[string]string{"a": "c"}}}
	if _, note, ok := laterRemoval(removals, ArtifactClaim{Spec: "a", Action: "created", Path: "p"}); ok || !strings.Contains(note, "spec a removes the path it declares current") {
		t.Fatalf("a spec's own removal: %v %q", ok, note)
	}
}
