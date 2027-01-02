package release

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func testCut(t *testing.T) (ReleasePolicy, ReleaseManifest) {
	t.Helper()
	policy := ReleasePolicy{SchemaVersion: 1, Provider: "forge", Repository: "r"}
	fragments := []ReleaseFragment{{Spec: "one", Category: "fixed", Body: "b", Path: "one.md", Digest: ReleaseDigest("raw")}}
	return policy, NewReleaseManifest("v0.2.0", "v0.1.0", "2027-01-01T00:00:00Z", fragments, policy, "notes", map[string]string{"source": "VERSION", "kind": "text", "value": "v0.2.0"})
}

func TestManifestHoldsItsOwnDigest(t *testing.T) {
	t.Parallel()
	_, manifest := testCut(t)
	raw := CanonicalJSON(manifest)
	if got, issues := ValidateReleaseManifestBytes(raw, "v0.2.0"); len(issues) != 0 || got.NotesDigest != ReleaseDigest("notes") {
		t.Fatalf("R1: a prepared manifest: %v", issues)
	}
	for name, tc := range map[string][3]string{
		"field":   {`"breaking": false`, `"breaking": true`, "breaking:"},
		"digest":  {`"previous_version": "v0.1.0"`, `"previous_version": "v0.1.1"`, "release_input_digest:"},
		"unknown": {`"prepared_at"`, `"Prepared_at"`, "Prepared_at:"},
		"tail":    {"\n}\n", "\n}{}\n", "manifest:"},
	} {
		_, issues := ValidateReleaseManifestBytes([]byte(strings.Replace(string(raw), tc[0], tc[1], 1)), "v0.2.0")
		if !slices.ContainsFunc(issues, func(i ReleaseManifestIssue) bool { return strings.HasPrefix(i.String(), tc[2]) }) {
			t.Errorf("R1 %s: issues %v", name, issues)
		}
	}
}

func TestCandidateGaps(t *testing.T) {
	t.Parallel()
	policy, manifest := testCut(t)
	files := map[string]string{"one.md": "raw"}
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/one.md", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	candidate := Candidate{
		Archive: Archive{
			Notes:    func() ([]byte, error) { return []byte("notes"), nil },
			Fragment: func(name string) ([]byte, error) { return []byte(files[name]), nil },
			List:     func() ([]fs.DirEntry, error) { return os.ReadDir(dir) },
		},
		Policy:    func() (ReleasePolicy, error) { return policy, nil },
		Changelog: func() (ChangelogPolicy, error) { return ChangelogPolicy{}, nil },
		Fragments: func(ChangelogPolicy) ([]ReleaseFragment, error) { return manifest.Fragments, nil },
		Render:    func([]ReleaseFragment, ChangelogPolicy) string { return "notes" },
		Version:   func(ReleasePolicy) (map[string]string, error) { return manifest.VersionEvidence, nil },
	}
	if gaps, limits := candidate.Gaps(&manifest); len(gaps)+len(limits) != 0 {
		t.Fatalf("R1: a sound candidate: %v %v", gaps, limits)
	}
	candidate.Render = func([]ReleaseFragment, ChangelogPolicy) string { return "others" }
	candidate.Version = func(ReleasePolicy) (map[string]string, error) { return nil, errors.New("lost") }
	files["one.md"] = "edited"
	if err := os.WriteFile(dir+"/stray.md", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	policy.Repository = "moved"
	want := []string{
		"policy digest differs from prepared manifest",
		"the canonical notes are not the rendering of the fragments the manifest froze",
		"release input digest mismatch",
		"version evidence could not be read: lost",
		"fragment digest mismatch: one",
		"the working tree archives fragment stray.md that the manifest does not freeze",
	}
	if gaps, _ := candidate.Gaps(&manifest); !slices.Equal(gaps, want) {
		t.Fatalf("R1: gaps %q", gaps)
	}
	head := "# v0.2.0\n\n"
	block := registryCompatibilityHeading + "x.\n\n"
	if ok, limit := SameNotes(head+"## Fixed\n", head+block+"## Fixed\n"); !ok || limit == "" {
		t.Fatalf("R1: the registry block is a limit: %v %q", ok, limit)
	}
}

func TestReplayHoldsRolesToTheirKeys(t *testing.T) {
	t.Parallel()
	policy, manifest := testCut(t)
	policy.EvidenceContract, policy.PublisherKey, policy.VerifierKey, policy.VerifierProvider = 2, "P", "V", "judge"
	// A signature in this test is the name of the key that made it.
	keys := Keys{
		Fingerprint: func(key string) (string, error) { return key, nil },
		Signer:      func(signature, _ string, _ []byte) (string, error) { return signature, nil },
	}
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	commit := strings.Repeat("a", 40)
	assets := map[string]string{"bin": ReleaseDigest("bin")}
	evidence := ReleaseEvidence{SchemaVersion: 1, Provider: "forge", Repository: "r", Version: "v0.2.0", Tag: "v0.2.0", Commit: commit}
	tagged := NewReleaseEvent("v0.2.0", "tagged", evidence, at)
	evidence.URL, evidence.PublishedAt, evidence.Assets, evidence.Signature = "https://forge.example/r", "2027-01-01T00:00:00Z", assets, "P"
	published := NewReleaseEvent("v0.2.0", "published", evidence, at)
	evidence.Provider, evidence.WorkflowRun, evidence.Publication, evidence.Signature = "judge", "run", published.EvidenceDigest, "V"
	verified := NewReleaseEvent("v0.2.0", "verified", evidence, at)
	got := keys.Replay(&manifest, []ReleaseEvent{tagged, published, verified}, policy, commit)
	if got.State != "verified" || len(got.Gaps) != 0 || got.Assurance.Trust != "publisher-and-verifier-signatures" {
		t.Fatalf("R1: %s %v %s", got.State, got.Gaps, got.Assurance.Trust)
	}
	evidence.Signature = "P"
	forged := NewReleaseEvent("v0.2.0", "verified", evidence, at)
	got = keys.Replay(&manifest, []ReleaseEvent{tagged, published, forged}, policy, commit)
	if got.State != "published" || !slices.Equal(got.Gaps, []string{"event 3: untrusted verified signature"}) {
		t.Fatalf("R1: a verifier signed by the publisher: %s %v", got.State, got.Gaps)
	}
	policy.VerifierKey = "P"
	if keys.ValidatePolicy(policy) == nil {
		t.Fatal("R1: one key for both roles was accepted")
	}
}
