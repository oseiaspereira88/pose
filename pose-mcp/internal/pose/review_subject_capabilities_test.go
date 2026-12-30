package pose

import (
	"encoding/json"
	"strings"
	"testing"
)

// The capability assessment is written by POSE itself (pose capability) and
// its bullets are the authority on each mechanism's state; the history beside
// it is the append-only record of snapshots taken from it. A change set that
// touched either could not be sealed: both fell through every classification
// rule and blocked as "unclassified review subject path".
func TestReviewSubjectClassifiesTheCapabilityAssessment(t *testing.T) {
	root, store := reviewBundleFixture(t)
	writeReviewFixture(t, root, ".pose/capabilities/assessment.md", "---\nschema_version: 1\n---\n")
	writeReviewFixture(t, root, ".pose/capabilities/history.jsonl", "{}\n")
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths,
		ObservedPath{Action: "modified", Path: ".pose/capabilities/assessment.md"},
		ObservedPath{Action: "modified", Path: ".pose/capabilities/history.jsonl"},
	)
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if blockers := strings.Join(bundle.Blockers, " "); strings.Contains(blockers, ".pose/capabilities/") {
		t.Fatalf("capability paths blocked the bundle: %s", blockers)
	}
	classes := map[string]string{}
	for _, entry := range bundle.Payload.Subject.Entries {
		classes[entry.Path] = entry.Class
	}
	// The assessment is authored state a reviewer must see change, so it is
	// in the subject; the history is derived from it and is recorded as an
	// excluded input instead.
	if got := classes[".pose/capabilities/assessment.md"]; got != "governance" {
		t.Errorf("assessment class = %q, want governance", got)
	}
	if _, ok := classes[".pose/capabilities/history.jsonl"]; ok {
		t.Error("capability history is in the review subject")
	}
	excluded := false
	for _, input := range bundle.ExcludedInputs {
		if input.Path == ".pose/capabilities/history.jsonl" && input.Kind == "derived-evidence" {
			excluded = true
		}
	}
	if !excluded {
		t.Errorf("capability history is not an excluded derived-evidence input: %+v", bundle.ExcludedInputs)
	}
}

// Spec pose-review-attribution-roles: supplements are review records, read
// like attestations, never a review subject of their own.
func TestAttributionSupplementsAreDerivedReviewEvidence(t *testing.T) {
	if class, include := reviewBundlePathClass(2, ".pose/review-attribution-supplements/ras-0000000000000000.json", ScopeRef{Kind: "spec", Slug: "x"}, nil); class != "derived-evidence" || include {
		t.Fatalf("supplement classified as %q include=%v", class, include)
	}
}

// Spec pose-action-requests: an action request journal is a governance record
// a reviewer reads with the change.
func TestActionRequestJournalsAreGovernanceSubjects(t *testing.T) {
	if class, include := reviewBundlePathClass(2, ".pose/actions/act-0000000000000000.jsonl", ScopeRef{Kind: "spec", Slug: "x"}, nil); class != "governance" || !include {
		t.Fatalf("journal classified as %q include=%v", class, include)
	}
}

// Spec pose-recoverable-closeout-plan: a closeout checkpoint is runtime
// progress, not something to review.
func TestCloseoutCheckpointsAreDerivedEvidence(t *testing.T) {
	if class, include := reviewBundlePathClass(2, ".pose/closeout-plans/spec-x.json", ScopeRef{Kind: "spec", Slug: "x"}, nil); class != "derived-evidence" || include {
		t.Fatalf("checkpoint classified as %q include=%v", class, include)
	}
}

// Spec pose-delegation-parity-gate R1 (review round 2, PG-R2-04): the parity
// matrix is authored governance a reviewer must see change: it is in the
// subject, with a digest that follows its content, and never blocks the
// bundle as an unclassified path.
func TestReviewSubjectClassifiesTheParityMatrix(t *testing.T) {
	root, store := reviewBundleFixture(t)
	const matrix = ".pose/parity/delegation-launchers.json"
	writeReviewFixture(t, root, matrix, `{"schema_version": 1, "rows": []}`+"\n")
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths, ObservedPath{Action: "created", Path: matrix})
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	digestOf := func() string {
		t.Helper()
		bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
		if err != nil {
			t.Fatal(err)
		}
		if blockers := strings.Join(bundle.Blockers, " "); strings.Contains(blockers, ".pose/parity/") {
			t.Fatalf("the parity matrix blocked the bundle: %s", blockers)
		}
		for _, entry := range bundle.Payload.Subject.Entries {
			if entry.Path == matrix {
				if entry.Class != "governance" || entry.Digest == "" {
					t.Fatalf("the parity matrix in the subject: %+v", entry)
				}
				return entry.Digest
			}
		}
		t.Fatal("the parity matrix is not in the review subject")
		return ""
	}
	before := digestOf()
	writeReviewFixture(t, root, matrix, `{"schema_version": 1, "rows": [{"id": "SA-01"}]}`+"\n")
	if after := digestOf(); after == before {
		t.Fatal("an edit of the parity matrix did not change its subject digest")
	}
}
