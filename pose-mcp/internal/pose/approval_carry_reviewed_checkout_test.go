package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestACarryIsAnchoredAtTheCheckoutTheRunReviewed covers spec
// pose-approval-outlives-other-specs-changes R6: a run that reviewed the
// batch head, where another spec had changed a shared file after the
// scope's own commit, carries its approval: the content is checked at the
// checkout it reviewed, not at the change set's head, which never held it.
// Without that bound checkout the change set's head is still the anchor.
func TestACarryIsAnchoredAtTheCheckoutTheRunReviewed(t *testing.T) {
	root, git := specNeedRepo(t)
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	spec := func(slug string) {
		write(".pose/specs/"+slug+".md", "---\nslug: "+slug+"\nstatus: in-progress\ncreated_at: 2026-12-01\ncompleted_at:\n---\n\n# Spec: "+slug+"\n")
	}
	spec("alpha")
	spec("beta")
	write("lib/shared.go", "package lib\n\n// alpha\n")
	git("add", "-A")
	git("commit", "-q", "-m", "alpha", "-m", "POSE-Spec: alpha")
	own := git("rev-parse", "HEAD")
	reviewedBody := "package lib\n\n// alpha\n// beta\n"
	write("lib/shared.go", reviewedBody)
	git("add", "-A")
	git("commit", "-q", "-m", "beta shares the file", "-m", "POSE-Spec: beta")
	batchHead := git("rev-parse", "HEAD")
	sum := sha256.Sum256([]byte(reviewedBody))
	bundle := ReviewBundle{BundleID: "rvb-00000000000000a6", Payload: ReviewBundlePayload{
		Scope: ReviewBundleScope{Ref: "spec:alpha"},
		Subject: ReviewBundleSubject{Head: own, Attribution: []ReviewBundlePathAttribution{{Path: "lib/shared.go"}},
			Entries: []ReviewBundleSubjectEntry{{Path: "lib/shared.go", Action: "modified", Class: "implementation", Digest: "sha256:" + hex.EncodeToString(sum[:])}}},
	}}
	dir := filepath.Join(root, filepath.FromSlash(InstanceRel(root, "review-bundles")))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write(filepath.ToSlash(InstanceRel(root, "review-bundles"))+"/"+bundle.BundleID+".json", "{}\n")
	git("add", "-A")
	git("commit", "-q", "-m", "seal", "-m", "POSE-Spec: batchspec")
	store := ProjectRead{Root: root}
	if ok, why := approvalEvidenceFor(store).approvalCarriesHereWhy(bundle, bundle, batchHead); !ok {
		t.Fatalf("R6: a run bound to the batch head did not carry: %q", why)
	}
	// The bound checkout must hold what the bundle reviewed.
	other := bundle
	other.Payload.Subject.Entries = []ReviewBundleSubjectEntry{{Path: "lib/shared.go", Action: "modified", Class: "implementation", Digest: "sha256:" + strings.Repeat("0", 64)}}
	if ok, why := approvalEvidenceFor(store).approvalCarriesHereWhy(other, other, batchHead); ok || !strings.Contains(why, "reviewed checkout does not hold") {
		t.Fatalf("R6: a bound checkout that does not hold the reviewed content carried: %v %q", ok, why)
	}
	if ok, why := approvalEvidenceFor(store).approvalCarriesHereWhy(bundle, bundle, ""); ok || !strings.Contains(why, "does not hold the content") {
		t.Fatalf("R6: without a bound checkout the change set's head stopped being the anchor: %v %q", ok, why)
	}
	// An advisory checkout at beta's commit, with no run bound, does not
	// vouch for content the change set's head never held (batch round 46,
	// N3).
	advisory := bundle
	advisory.Payload.Subject.CheckoutHead = batchHead
	if ok, why := approvalEvidenceFor(store).approvalCarriesHereWhy(advisory, advisory, ""); ok || !strings.Contains(why, "not carried without a run bound") {
		t.Fatalf("N3: an unbound checkout anchor carried over a change set's head that lacks the reviewed bytes: %v %q", ok, why)
	}
	// Subject.Head moved onto beta's commit too, outside the digest, does
	// not make it the change set's head (batch round 47, Anchor3).
	forged := advisory
	forged.Payload.Subject.Head = batchHead
	if ok, why := approvalEvidenceFor(store).approvalCarriesHereWhy(forged, forged, ""); ok {
		t.Fatalf("Anchor3: a head set to another spec's commit carried: %q", why)
	}
	// A run bound to the checkout the bundle names carries though that
	// checkout is the walk's own start (batch round 48, Bound4).
	if ok, why := approvalEvidenceFor(store).approvalCarriesHereWhy(advisory, advisory, batchHead); !ok {
		t.Fatalf("Bound4: a run bound to the checkout it reviewed did not carry: %q", why)
	}
	// The change set's head is the commit of the approved change sets
	// every other one precedes, read from the graph and checked in Git.
	gitIn := func(args ...string) ([]byte, error) {
		return RawHistoryGit(root, args...).Output()
	}
	if got, why := approvedChangeSetHead(gitIn, map[string]bool{own: true, batchHead: true}); got != batchHead || why != "" {
		t.Fatalf("Anchor3: the head of two commits in a line is %q (%s)", got, why)
	}
	if got, why := approvedChangeSetHead(gitIn, map[string]bool{own: true}); got != own || why != "" {
		t.Fatalf("Anchor3: the head of one commit is %q (%s)", got, why)
	}
	if _, why := approvedChangeSetHead(gitIn, nil); why == "" {
		t.Fatal("Anchor3: no change-set commit gave a head")
	}
}
