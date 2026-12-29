package pose

import (
	"os"
	"testing"
	"time"
)

// Batch round 33, N1001: the shared proof reader derives the level against
// the seal, as verification does, so an unlabeled run reference labeled
// from it verifies, as review attest --run --sign builds one. The fixture
// is vendor-level, where both derivations agree; the same-model case needs
// a recorded reviewer session this fixture does not produce.
func TestAnUnlabeledRunReferenceTakesTheLevelVerificationDerives(t *testing.T) {
	// A same-model review in another session: the seal records the
	// implementing execution, the reviewer has the implementer's vendor and
	// model.
	f, draftPath := conclusionFixture(t)
	att := approvedBundleAttestation(f.bundle, "agent:reviewer")
	if err := os.WriteFile(draftPath, []byte(draftFrom(t, att, nil)), 0o600); err != nil {
		t.Fatal(err)
	}
	run := dispatchConclusion(t, f, "the typed conclusion")
	conclusion, err := Conclusions(f.store).ConcludeReviewRun(run.RunID, f.key.Name, true, time.Now())
	if err != nil || conclusion.Attestation == "" {
		t.Fatalf("conclusion: %+v %v", conclusion, err)
	}
	recorded, err := Evidence(f.store).LoadReviewAttestation(conclusion.Attestation)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := ReviewRuns(f.store).LoadProvenanceReviewRun(recorded.Run.RunID)
	if err != nil {
		t.Fatal(err)
	}
	assurance, err := Provenance(f.store).VerifyReviewRunProofForReading(recorded.Run.RunID, recorded.Run.ProofID)
	if err != nil {
		t.Fatal(err)
	}
	if want := runLevelAgainstSeal(f.bundle, loaded, ReviewRunAssurance{VendorDifference: assurance.VendorDifference, ModelDifference: assurance.ModelDifference}); RunReviewerLevel(assurance) != RunReviewerLevel(ReviewRunAssurance{ReviewerLevel: want}) {
		t.Fatalf("N1001: the reader states %q, verification derives %q", RunReviewerLevel(assurance), want)
	}
	unlabeled := recorded
	ref := *recorded.Run
	ref.ReviewerLevel = ""
	unlabeled.Run = &ref
	unlabeled.SchemaVersion = ReviewAttestationSchemaVersion
	labeled := withRunReviewerLevel(Provenance(f.store).VerifyReviewRunProofForReading, unlabeled)
	if _, err := Provenance(f.store).verifyRunReviewReference(f.bundle, labeled); err != nil {
		t.Fatalf("N1001: a reference labeled by the shared reader does not verify: %v", err)
	}
}
