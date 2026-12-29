package pose

import (
	"os"
	"strings"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 31, N807: a run-backed attestation is written at schema 2 with
// the reviewer level its run's proof established, and verification refuses
// a stated level the proof does not establish.
func TestARunBackedAttestationStatesItsVerifiedReviewerLevel(t *testing.T) {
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
	if recorded.SchemaVersion != ReviewAttestationSchemaVersion || recorded.Run == nil || recorded.Run.ReviewerLevel == "" {
		t.Fatalf("N807: the attestation does not state its reviewer level: schema %d run %+v", recorded.SchemaVersion, recorded.Run)
	}
	assurance, err := Provenance(f.store).VerifyReviewRunProofForReading(recorded.Run.RunID, recorded.Run.ProofID)
	if err != nil || recorded.Run.ReviewerLevel != RunReviewerLevel(assurance) {
		t.Fatalf("N807: stated %q, the proof establishes %q (%v)", recorded.Run.ReviewerLevel, RunReviewerLevel(assurance), err)
	}
	if _, err := Provenance(f.store).verifyRunReviewReference(f.bundle, recorded); err != nil {
		t.Fatalf("the stated level does not verify: %v", err)
	}
	other := settingapi.ReviewerLevelVendor
	if recorded.Run.ReviewerLevel == other {
		other = settingapi.ReviewerLevelSession
	}
	tampered := recorded
	ref := *recorded.Run
	ref.ReviewerLevel = other
	tampered.Run = &ref
	if _, err := Provenance(f.store).verifyRunReviewReference(f.bundle, tampered); err == nil || !strings.Contains(err.Error(), "reviewer level") {
		t.Fatalf("N807: a stated level the proof does not establish verified: %v", err)
	}
	// Version 1 records state no level and are still read; a version 1
	// record that states one is malformed.
	legacy := recorded
	legacy.SchemaVersion = ReviewBundleSchemaVersion
	legacy.Run = &ReviewRunReference{RunID: recorded.Run.RunID, ProofID: recorded.Run.ProofID}
	if err := checkAttestationReviewerLevel(legacy); err != nil {
		t.Fatalf("a version 1 attestation is refused: %v", err)
	}
	legacy.Run.ReviewerLevel = recorded.Run.ReviewerLevel
	if err := checkAttestationReviewerLevel(legacy); err == nil {
		t.Fatal("N807: a version 1 attestation stating a level was accepted")
	}
	unstated := recorded
	unstated.Run = &ReviewRunReference{RunID: recorded.Run.RunID, ProofID: recorded.Run.ProofID}
	if err := checkAttestationReviewerLevel(unstated); err == nil {
		t.Fatal("N807: a version 2 run-backed attestation without a level was accepted")
	}
}
