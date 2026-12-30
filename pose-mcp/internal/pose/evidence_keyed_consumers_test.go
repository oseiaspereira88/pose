package pose

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Spec pose-evidence-ledgers-keyed-by-scope R1: a path names its review
// record in either ledger layout, and nothing else does.
func TestEvidenceRecordOfNamesEveryRecordAndNothingElse(t *testing.T) {
	b := "rvb-0123456789abcdef"
	run := "rrn-0123456789abcdef"
	proof := "rrp-" + strings.Repeat("ab", 32)
	dir := ".pose/evidence/spec/backend/" + b
	cases := map[string]EvidenceRecord{
		dir + "/bundle.json":                                           {Kind: EvidenceBundle, ID: b, Keyed: true, Bundle: b},
		dir + "/attestations/rva-0123456789abcdef.json":                {Kind: EvidenceAttestation, ID: "rva-0123456789abcdef", Keyed: true, Bundle: b},
		dir + "/conclusions/" + run + ".json":                          {Kind: EvidenceConclusion, ID: run, Keyed: true, Bundle: b},
		dir + "/runs/" + run + "/record.json":                          {Kind: EvidenceRunRecord, ID: run, Keyed: true, Bundle: b},
		dir + "/runs/" + run + "/transcript":                           {Kind: EvidenceTranscript, ID: run, Keyed: true, Bundle: b},
		dir + "/runs/" + run + "/events.ndjson":                        {Kind: EvidenceEvents, ID: run, Keyed: true, Bundle: b},
		dir + "/runs/" + run + "/witness.json":                         {Kind: EvidenceWitness, ID: run, Keyed: true, Bundle: b},
		dir + "/runs/" + run + "/proofs/" + proof + ".json":            {Kind: EvidenceProof, ID: proof, Keyed: true, Bundle: b},
		".pose/evidence/milestone/rm/m1/" + b + "/bundle.json":         {Kind: EvidenceBundle, ID: b, Keyed: true, Bundle: b},
		".pose/review-bundles/" + b + ".json":                          {Kind: EvidenceBundle, ID: b},
		".pose/evidence/review-attestations/rva-0123456789abcdef.json": {Kind: EvidenceAttestation, ID: "rva-0123456789abcdef"},
		".pose/review-runs/" + run + ".transcript":                     {Kind: EvidenceTranscript, ID: run},
		".pose/review-run-proofs/" + run + "/" + proof + ".json":       {Kind: EvidenceProof, ID: proof},
	}
	for rel, want := range cases {
		if got, ok := EvidenceRecordOf(rel); !ok || got != want {
			t.Errorf("%s: %+v %v, want %+v", rel, got, ok, want)
		}
	}
	for _, rel := range []string{
		dir + "/other.json",
		dir + "/runs/" + run + "/notes",
		".pose/evidence/spec/backend/not-a-bundle/bundle.json",
		".pose/evidence/spec/Bad_Slug/" + b + "/bundle.json",
		".pose/evidence/spec/" + b + "/bundle.json",
		".pose/evidence/unknown/backend/" + b + "/bundle.json",
		".pose/review-bundles/" + b + ".yaml",
		".pose/specs/backend.md",
	} {
		if got, ok := EvidenceRecordOf(rel); ok {
			t.Errorf("%s named %+v", rel, got)
		}
	}
}

// R1: what reads every bundle and attestation — the governance stats, the
// replay, the roadmap's latest bundles, a reuse reservation, the record
// paths a close writes down — reads those kept by scope too.
func TestTheReadersOfEveryRecordReadThoseKeptByScope(t *testing.T) {
	withKeyedEvidence(t)
	f, draftPath := conclusionFixture(t)
	if err := os.WriteFile(draftPath, []byte(draftFrom(t, approvedBundleAttestation(f.bundle, "agent:reviewer"), nil)), 0o600); err != nil {
		t.Fatal(err)
	}
	run := dispatchConclusion(t, f, "the typed conclusion")
	conclusion, err := Conclusions(f.store).ConcludeReviewRun(run.RunID, f.key.Name, true, time.Now())
	if err != nil || conclusion.Attestation == "" {
		t.Fatalf("conclusion: %+v %v", conclusion, err)
	}
	s := f.store
	bundleDir := path.Join(".pose/evidence/spec/backend", f.bundle.BundleID)
	bundles, invalid, err := readGovernanceBundles(Evidence(s))
	if err != nil || invalid != 0 || len(bundles) != 1 || bundles[0].BundleID != f.bundle.BundleID {
		t.Fatalf("governance bundles: %d %d %v", len(bundles), invalid, err)
	}
	atts, invalid, err := readGovernanceAttestations(Evidence(s))
	if err != nil || invalid != 0 || len(atts) != 1 || atts[0].AttestationID != conclusion.Attestation {
		t.Fatalf("governance attestations: %d %d %v", len(atts), invalid, err)
	}
	replay, err := GovernanceFor(s).GovernanceReplay(100)
	if err != nil || replay.ArtifactsScanned != 2 || replay.Attestations != 1 || replay.ArtifactsInvalid != 0 {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	latest, err := reviewHistoryReaderFor(s).latestBundlesOf([]string{"spec:backend"})
	if err != nil || len(latest["spec:backend"]) != 1 || latest["spec:backend"][0] != f.bundle.BundleID {
		t.Fatalf("latest: %v %v", latest, err)
	}
	if other, err := reviewHistoryReaderFor(s).latestBundlesOf([]string{"spec:other"}); err != nil || len(other) != 0 {
		t.Fatalf("another scope's latest: %v %v", other, err)
	}
	// Another scope's damaged bundle is not this scope's: its directory says
	// whose it is, so it is not read.
	damaged := filepath.Join(s.Root, ".pose/evidence/spec/other/rvb-00000000000000aa/bundle.json")
	if err := os.MkdirAll(filepath.Dir(damaged), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(damaged, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if latest, err := reviewHistoryReaderFor(s).latestBundlesOf([]string{"spec:backend"}); err != nil || len(latest["spec:backend"]) != 1 {
		t.Fatalf("another scope's damaged bundle: %v %v", latest, err)
	}
	if err := os.RemoveAll(filepath.Dir(damaged)); err != nil {
		t.Fatal(err)
	}
	reuse := s
	walk := proofWalk{reuse: newReviewReuseTraversal()}
	if _, err := reuseInWalk(reuse, walk).loadReuseBundle(f.bundle.BundleID); err != nil {
		t.Fatalf("reuse bundle: %v", err)
	}
	if _, err := reuseInWalk(reuse, walk).loadReuseAttestation(conclusion.Attestation); err != nil {
		t.Fatalf("reuse attestation: %v", err)
	}
	if rel, err := Evidence(s).ReviewBundleRecordRel(f.bundle.BundleID); err != nil || rel != bundleDir+"/bundle.json" {
		t.Fatalf("bundle rel: %s %v", rel, err)
	}
	if rel, err := Evidence(s).ReviewAttestationRecordRel(conclusion.Attestation); err != nil || rel != bundleDir+"/attestations/"+conclusion.Attestation+".json" {
		t.Fatalf("attestation rel: %s %v", rel, err)
	}
	if got := KeyedEvidenceGlob(s.Root, "attestations/*.json"); len(got) != 1 || !strings.HasSuffix(got[0], conclusion.Attestation+".json") {
		t.Fatalf("glob: %v", got)
	}
	// A new keyed bundle or attestation is a close's own output; a run kept
	// beside them is not.
	for rel, want := range map[string]bool{
		bundleDir + "/bundle.json":                                      true,
		bundleDir + "/attestations/" + conclusion.Attestation + ".json": true,
		bundleDir + "/runs/" + run.RunID + "/record.json":               false,
	} {
		if got := closeoutProducedPath(rel, "backend", "", false); got != want {
			t.Errorf("produced %s: %v", rel, got)
		}
		if got := closeoutProducedPath(rel, "backend", "", true); got {
			t.Errorf("a tracked change of %s counted as produced", rel)
		}
	}
	// An attestation kept elsewhere than its bundle's directory is never
	// found by the index under another id.
	if place, err := Evidence(s).findKeyedAttestation("rva-ffffffffffffffff"); err != nil || place != nil {
		t.Fatalf("an unknown attestation: %+v %v", place, err)
	}
	if _, err := os.Stat(filepath.Join(s.Root, bundleDir)); err != nil {
		t.Fatal(err)
	}
}
