package pose

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStorageProofReviewBarrier(t *testing.T) {
	for _, step := range []string{"transcript", "events", "sync", "after-install"} {
		t.Run(step, func(t *testing.T) {
			s := ProjectRead{Root: t.TempDir()}
			original := []byte("review transcript")
			run := ReviewRun{SchemaVersion: 1, Scope: "spec:alpha", BundleID: "rvb-ledger", Status: ReviewRunCompleted, Events: "events", eventsBytes: []byte("{}\n")}
			named, _ := identifiedReviewRun(run, original)
			place := legacyReviewRunPlace(named.RunID)
			local := func(rel string) string { return filepath.Join(s.Root, filepath.FromSlash(rel)) }
			input := local(place.Transcript)
			if step == "events" {
				input = local(place.Events)
			}
			reached := false
			change := func() {
				reached = true
				if err := os.Rename(input, input+".original"); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(input, []byte("unrelated"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			PublishFault = func(target string) error {
				if target == local(place.Record) && (step == "transcript" || step == "events") {
					change()
				}
				return nil
			}
			PublishSyncHook = func(kind, target string) error {
				if kind == "dir" {
					if step == "sync" && target == input {
						reached = true
						return errors.New("unsynced")
					}
					if step == "after-install" && target == local(place.Record) {
						change()
					}
				}
				return nil
			}
			defer func() { PublishFault = nil; PublishSyncHook = nil }()
			if _, err := RunWrites(s).recordReviewRun(run, original); err == nil || !reached {
				t.Fatal(reached, err)
			}
			if _, err := os.Stat(local(place.Record)); !os.IsNotExist(err) {
				t.Fatal("record visible", err)
			}
			if _, err := os.Stat(local(place.Witness)); err != nil {
				t.Fatal("missing recovery witness", err)
			}
			if step != "sync" {
				if err := os.Rename(input+".original", input); err != nil {
					t.Fatal(err)
				}
			}
			PublishFault = nil
			PublishSyncHook = nil
			if got, err := RunWrites(s).recordReviewRun(run, original); err != nil || got.RunID != named.RunID {
				t.Fatal(got.RunID, err)
			}
		})
	}
}

func TestStorageProofSealedClone(t *testing.T) {
	root, s := reviewBundleFixture(t)
	now := time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC)
	bundle, err := Sealer(s).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(root, filepath.FromSlash(bundle.Path))
	att := approvedBundleAttestation(bundle, "agent:proof")
	att.Decision = "changes-requested"
	var target string
	PublishFault = func(file string) error {
		if strings.Contains(filepath.ToSlash(file), "/review-attestations/") {
			target = file
			return os.Rename(name, name+".original")
		}
		return nil
	}
	defer func() { PublishFault = nil }()
	if _, err := Attestations(s).RecordReviewAttestation(att, now); err == nil || target == "" {
		t.Fatal(target, err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("broken attestation", err)
	}
	PublishFault = nil
	if err := os.Rename(name+".original", name); err != nil {
		t.Fatal(err)
	}
	stored, err := Attestations(s).RecordReviewAttestation(att, now)
	if err != nil {
		t.Fatal(err)
	}
	runStateTestGit(t, root, "init", "-q")
	runStateTestGit(t, root, "add", "-f", bundle.Path, stored.Path)
	runStateTestGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "sealed proof")
	dest := t.TempDir()
	runStateTestGit(t, root, "clone", "--no-local", "-q", root, dest)
	clone := Evidence(ProjectRead{Root: dest})
	record, err := clone.LoadReviewAttestation(stored.AttestationID)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := clone.LoadReviewBundle(record.BundleID)
	if err != nil || proof.BundleDigest != record.BundleDigest || proof.BundleDigest != bundle.BundleDigest {
		t.Fatal(err)
	}
}

func TestStorageProofValidationSeal(t *testing.T) {
	root, store := reviewBundleFixture(t)
	graphPath := InstancePath(root, "indexes/delivery-integrity.json")
	raw, err := os.ReadFile(graphPath)
	if err != nil {
		t.Fatal(err)
	}
	var graph DeliveryIntegrityGraph
	if err := json.Unmarshal(raw, &graph); err != nil {
		t.Fatal(err)
	}
	report := InstanceRel(root, "results/validation.json")
	for i := range graph.ValidationResults {
		graph.ValidationResults[i].Report = report
	}
	if err := os.WriteFile(graphPath, CanonicalJSON(graph), 0644); err != nil {
		t.Fatal(err)
	}
	raw = []byte(`{"schema_version":1,"git_head":"head-resolved","provenance_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","checks":[{"id":"validate-backend","module":"api","name":"go-test","evidence_class":"integration","outcome":"pass"},{"id":"unit-backend","module":"api","name":"go-unit","evidence_class":"unit","outcome":"pass"}]}`)
	file := storageFixture(t, root, "results/validation.json", string(raw))
	var seal string
	PublishFault = func(target string) error {
		if strings.Contains(filepath.ToSlash(target), "/review-bundles/") {
			seal = target
			return os.WriteFile(file, []byte("{}"), 0644)
		}
		return nil
	}
	defer func() { PublishFault = nil }()
	if _, err := Sealer(store).SealReviewBundle("spec:backend", time.Now()); err == nil || seal == "" {
		t.Fatal(seal, err)
	}
	if _, err := os.Stat(seal); !os.IsNotExist(err) {
		t.Fatal("seal without validation", err)
	}
	PublishFault = nil
	if _, err := Sealer(store).SealReviewBundle("spec:backend", time.Now()); err == nil {
		t.Fatal("accepted incompatible report")
	}
	if err := os.WriteFile(file, raw, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Sealer(store).SealReviewBundle("spec:backend", time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestStorageProofReleaseBarrier(t *testing.T) {
	for _, rel := range []string{"releases/.prepare-v1.0.0.json", "releases/v1.0.0/manifest.json", "changelogs/v1.0.0.md", "changelogs/v1.0.0/alpha.md"} {
		t.Run(rel, func(t *testing.T) {
			s := recoveryStore(t)
			name := InstancePath(s.Root, rel)
			var receipt string
			PublishFault = func(target string) error {
				if strings.HasSuffix(target, ".receipt") {
					receipt = target
					return os.Rename(name, name+".saved")
				}
				return nil
			}
			defer func() { PublishFault = nil }()
			if r := ReleaseWrites(s).PrepareRelease("v1.0.0", false, ""); r.Error == nil || receipt == "" {
				t.Fatal(r.Error)
			}
			if _, err := os.Stat(receipt); !os.IsNotExist(err) {
				t.Fatal("receipt without proof", err)
			}
			PublishFault = nil
			if err := os.Rename(name+".saved", name); err != nil {
				t.Fatal(err)
			}
			if r := ReleaseWrites(s).PrepareRelease("v1.0.0", false, ""); r.Error != nil {
				t.Fatal(r.Error)
			}
		})
	}
}

func TestStorageProofSignedClaim(t *testing.T) {
	f := provenanceRunFixture(t, "openai", "review-model")
	transcript := filepath.Join(f.store.Root, filepath.FromSlash(f.run.TranscriptPath))
	var target string
	PublishFault = func(name string) error {
		if strings.Contains(filepath.ToSlash(name), "/"+f.run.RunID+"/rrp-") {
			target = name
			return os.Rename(transcript, transcript+".saved")
		}
		return nil
	}
	defer func() { PublishFault = nil }()
	now := time.Now()
	if _, err := Provenance(f.store).SignReviewRunProof(f.run.RunID, f.key, time.Hour, now, true); err == nil || target == "" {
		t.Fatal(target, err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("signed claim without transcript", err)
	}
	PublishFault = nil
	if err := os.Rename(transcript+".saved", transcript); err != nil {
		t.Fatal(err)
	}
	proof, err := Provenance(f.store).SignReviewRunProof(f.run.RunID, f.key, time.Hour, now, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Provenance(f.store).VerifyReviewRunProofRecord(f.run.RunID, proof.ProofID); err != nil {
		t.Fatal(err)
	}
}

func TestStorageProofSignedReference(t *testing.T) {
	f := provenanceFixture(t, "openai", "review-model")
	att := f.attestation(t)
	envelope := att.Envelope
	att.Path, att.Envelope = "", nil
	signed := ReviewAttestationEnvelope{SchemaVersion: 1, Issuer: envelope.Issuer, Subject: envelope.Subject, Algorithm: envelope.Algorithm, PublicKey: envelope.PublicKey, Signature: envelope.Signature, Attestation: att}
	rel, err := runProofPath(f.run, f.proof.ProofID)
	if err != nil {
		t.Fatal(err)
	}
	proof := filepath.Join(f.store.Root, filepath.FromSlash(rel))
	var target string
	PublishFault = func(name string) error {
		if strings.Contains(filepath.ToSlash(name), "/review-attestations/") {
			target = name
			return os.Rename(proof, proof+".saved")
		}
		return nil
	}
	defer func() { PublishFault = nil }()
	if _, err := Attestations(f.store).RecordReviewAttestationEnvelope(signed, true); err == nil || target == "" {
		t.Fatal(target, err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("attestation without signed proof", err)
	}
	PublishFault = nil
	if err := os.Rename(proof+".saved", proof); err != nil {
		t.Fatal(err)
	}
	if _, err := Attestations(f.store).RecordReviewAttestationEnvelope(signed, true); err != nil {
		t.Fatal(err)
	}
}

func TestStorageProofInputSync(t *testing.T) {
	for _, kind := range []string{"file", "dir"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			name := filepath.Join(root, "source")
			data := []byte("proof")
			if err := os.WriteFile(name, data, 0600); err != nil {
				t.Fatal(err)
			}
			PublishSyncHook = func(at, path string) error {
				if at == kind && path == name {
					return errors.New("barrier refused")
				}
				return nil
			}
			defer func() { PublishSyncHook = nil }()
			var inputs proofInputs
			if err := inputs.pin(NativeFiles(), name, data); err == nil || len(inputs) > 0 {
				t.Fatal("unsynced input admitted", err)
			}
			if got, err := os.ReadFile(name); err != nil || string(got) != "proof" {
				t.Fatal(string(got), err)
			}
		})
	}
}
