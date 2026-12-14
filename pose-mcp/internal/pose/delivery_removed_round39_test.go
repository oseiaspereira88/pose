package pose

import "testing"

// Batch round 39, relocation-journal seal: a spec that created a file and
// later deleted it, after another spec changed it, nets to nothing in its
// change sets; its declared removal stands on its attributed deleting commit,
// and only on that.
func TestADeclaredRemovalStandsOnItsAttributedDeletion(t *testing.T) {
	claims := []ArtifactClaim{{Spec: "a", Action: "modified", Path: "p"}, {Spec: "b", Action: "removed", Path: "p"}}
	sets := []ChangeSet{{ID: "cs-a", Spec: "a", Paths: []ObservedPath{{Action: "modified", Path: "p"}}}, {ID: "cs-b", Spec: "b", Paths: []ObservedPath{{Action: "created", Path: "q"}}}}
	mismatch := func(removals []ArtifactRemoval) bool {
		graph := BuildDeliveryIntegrityWithHistoryIn(NativeFiles(), nil, claims, sets, []string{"q"}, ArtifactPolicy{}, nil, removals)
		for _, f := range graph.Findings {
			if f.Code == "action-mismatch" && f.Spec == "b" && f.Path == "p" {
				return true
			}
		}
		return false
	}
	if mismatch([]ArtifactRemoval{{Spec: "b", Path: "p", Commit: "c", Supersedes: map[string]string{"a": "c"}}}) {
		t.Fatal("an attributed deletion still reads as a missing action")
	}
	// Batch round 40, knowledge Scope10: a deletion that superseded no
	// other spec's change is no proof.
	if !mismatch([]ArtifactRemoval{{Spec: "b", Path: "p", Commit: "c"}}) {
		t.Fatal("a deletion that superseded nothing stands")
	}
	if !mismatch([]ArtifactRemoval{{Spec: "b", Path: "p", Commit: "c", Supersedes: map[string]string{"a": ""}}}) {
		t.Fatal("a refused supersession stands")
	}
	if !mismatch([]ArtifactRemoval{{Spec: "b", Path: "p", Commit: "c", Supersedes: map[string]string{"b": "c"}}}) {
		t.Fatal("a supersession of the spec's own change stands")
	}
	if !mismatch([]ArtifactRemoval{{Spec: "b", Path: "p"}}) {
		t.Fatal("a removal with no deleting commit stands")
	}
	if !mismatch([]ArtifactRemoval{{Spec: "z", Path: "p", Commit: "c"}}) {
		t.Fatal("another spec's deletion stands for this one")
	}
	if !mismatch([]ArtifactRemoval{{Spec: "b", Path: "other", Commit: "c"}}) {
		t.Fatal("a deletion of another path stands for this one")
	}
	claims[1].Action = "modified"
	if !mismatch([]ArtifactRemoval{{Spec: "b", Path: "p", Commit: "c"}}) {
		t.Fatal("a deletion stands for a declared change that is not a removal")
	}
}
