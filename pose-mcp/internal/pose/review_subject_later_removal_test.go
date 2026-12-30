package pose

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// withRemoval rewrites the fixture's indexed graph with removal and returns
// the fixture's subject path removed from disk.
func withRemoval(t *testing.T, root string, removal *ArtifactRemoval) {
	t.Helper()
	// The deleting commit is real: a witness counts against current history.
	if removal != nil {
		reviewFixtureGit(t, root, "init", "-q")
		reviewFixtureGit(t, root, "add", "--all")
		reviewFixtureGit(t, root, "commit", "-qm", "the fixture", "--allow-empty")
	}
	if err := os.Remove(filepath.Join(root, "api", "server.go")); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if removal != nil {
		reviewFixtureGit(t, root, "add", "--all", "--", "api/server.go")
		reviewFixtureGit(t, root, "commit", "-qm", "delete", "--allow-empty")
		commit := reviewFixtureGit(t, root, "rev-parse", "HEAD")
		if removal.Commit != "" {
			removal.Commit = commit
		}
		for owner := range removal.Supersedes {
			removal.Supersedes[owner] = commit
		}
	}
	path := filepath.Join(root, ".pose", "indexes", "delivery-integrity.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var graph DeliveryIntegrityGraph
	if err := json.Unmarshal(raw, &graph); err != nil {
		t.Fatal(err)
	}
	graph.Removals = nil
	if removal != nil {
		graph.Removals = []ArtifactRemoval{*removal}
	}
	raw, err = json.MarshalIndent(graph, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
}

func reviewFixtureGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestReviewSubjectReadsALaterRemovalFromItsWitness(t *testing.T) {
	unreadable := func(bundle ReviewBundle) bool {
		for _, blocker := range bundle.Blockers {
			if strings.Contains(blocker, "api/server.go cannot be read") {
				return true
			}
		}
		return false
	}
	// R1: a removal the graph accepted for the spec is the path's identity.
	root, store := reviewBundleFixture(t)
	removal := &ArtifactRemoval{Spec: "later", Path: "api/server.go", Commit: "c1", Supersedes: map[string]string{"backend": "c1"}}
	withRemoval(t, root, removal)
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if unreadable(bundle) {
		t.Fatalf("an accepted later removal still refused the subject: %v", bundle.Blockers)
	}
	found := false
	for _, entry := range bundle.Payload.Subject.Entries {
		found = found || entry.Path == "api/server.go" && entry.Digest == digestBytes([]byte("removed-by later "+removal.Commit))
	}
	if !found {
		t.Fatalf("the subject entry is not the removal witness: %+v", bundle.Payload.Subject.Entries)
	}
	// R2: no witness, a witness for another spec or another path, or a
	// refused removal, keep the unreadable path.
	for name, removal := range map[string]*ArtifactRemoval{
		"no witness":    nil,
		"another spec":  {Spec: "later", Path: "api/server.go", Commit: "c1", Supersedes: map[string]string{"other": "c1"}},
		"another path":  {Spec: "later", Path: "api/other.go", Commit: "c1", Supersedes: map[string]string{"backend": "c1"}},
		"refused":       {Spec: "later", Path: "api/server.go", Commit: "c1", Refusals: map[string]string{"backend": "this spec's change to it does not precede the removal"}},
		"never deleted": {Spec: "later", Path: "api/server.go", Refusals: map[string]string{"backend": "its change set deletes nothing there"}},
		// SR-R1-01: another owner's acceptance never stands for the subject's
		// refusal, and a spec's own removal satisfies nothing.
		"peer accepted, subject refused": {Spec: "later", Path: "api/server.go", Commit: "c1", Supersedes: map[string]string{"peer": "c1"}, Refusals: map[string]string{"backend": "this spec's change to it does not precede the removal"}},
		"own removal":                    {Spec: "backend", Path: "api/server.go", Commit: "c1", Supersedes: map[string]string{"backend": "c1"}},
	} {
		root, store := reviewBundleFixture(t)
		withRemoval(t, root, removal)
		bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
		if err != nil {
			t.Fatal(err)
		}
		if !unreadable(bundle) {
			t.Fatalf("%s: an absent path without an accepted removal was not refused: %v", name, bundle.Blockers)
		}
	}
}

func TestMilestoneSealRetainsADoneChildsApprovedReview(t *testing.T) {
	childBlocker := func(bundle ReviewBundle) bool {
		for _, blocker := range bundle.Blockers {
			if strings.Contains(blocker, "child spec:backend has no sealed review bundle") {
				return true
			}
		}
		return false
	}
	setup := func(t *testing.T, decision string) (string, ProjectRead, ReviewBundle) {
		t.Helper()
		root, store, _, _ := federatedTestMilestoneConsumer(t)
		now := time.Date(2026, 9, 26, 18, 0, 0, 0, time.UTC)
		specBundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
		if err != nil {
			t.Fatalf("seal spec: %v; blockers=%v", err, specBundle.Blockers)
		}
		attestation := approvedBundleAttestation(specBundle, "agent:spec-review")
		attestation.AttestedAt = now.Add(time.Minute).Format(time.RFC3339)
		if _, err := Attestations(store).RecordReviewAttestation(attestation, now.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		if decision != "approved" {
			later := attestation
			later.Decision = decision
			later.AttestedAt = now.Add(2 * time.Minute).Format(time.RFC3339)
			if _, err := Attestations(store).RecordReviewAttestation(later, now.Add(2*time.Minute)); err != nil {
				t.Fatal(err)
			}
		}
		// A commit after the spec closed changes what is prepared for it.
		writeReviewFixture(t, root, "api/server.go", "package api\n\nfunc Ready() bool { return !false }\n")
		federatedTestGit(t, root, "add", "--all")
		federatedTestGit(t, root, "commit", "-q", "-m", "after closeout")
		if current, err := Bundles(store).CurrentReviewBundle("spec:backend"); err != nil || current != nil {
			t.Fatalf("the fixture did not change the child's preparation: %+v %v", current, err)
		}
		return root, store, specBundle
	}
	// R3: a done child's retained approved review is the child.
	_, store, specBundle := setup(t, "approved")
	milestone, err := Bundles(store).PrepareReviewBundle("milestone:program/core")
	if err != nil {
		t.Fatal(err)
	}
	if childBlocker(milestone) {
		t.Fatalf("a done child's approved review was not retained: %v", milestone.Blockers)
	}
	retained := false
	for _, child := range milestone.Payload.Children {
		retained = retained || child.Scope == "spec:backend" && child.BundleID == specBundle.BundleID
	}
	if !retained {
		t.Fatalf("the milestone did not record the retained child bundle: %+v", milestone.Payload.Children)
	}
	// A later negative review, or a child that is not done, still blocks.
	_, store, _ = setup(t, "changes-requested")
	if milestone, err := Bundles(store).PrepareReviewBundle("milestone:program/core"); err != nil || !childBlocker(milestone) {
		t.Fatalf("a child whose latest review requested changes was retained: %v %v", milestone.Blockers, err)
	}
	root, store, _ := setup(t, "approved")
	specPath := filepath.Join(root, ".pose", "specs", "backend", "spec.md")
	raw, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, root, ".pose/specs/backend/spec.md", strings.Replace(string(raw), "status: done", "status: in-progress", 1))
	federatedTestGit(t, root, "add", "--all")
	federatedTestGit(t, root, "commit", "-q", "-m", "reopened")
	if milestone, err := Bundles(store).PrepareReviewBundle("milestone:program/core"); err != nil || !childBlocker(milestone) {
		t.Fatalf("a child that is not done was retained: %v %v", milestone.Blockers, err)
	}
}

// SR-R1-02: an entry several selected specs observe is a removal only when
// the removal holds for each of them, whichever comes first.
func TestReviewSubjectRemovalHoldsForEveryObserver(t *testing.T) {
	graph := DeliveryIntegrityGraph{Removals: []ArtifactRemoval{{Spec: "later", Path: "x.go", Commit: "c1", Supersedes: map[string]string{"peer": "c1"}}}}
	for _, owners := range [][]string{{"backend", "peer"}, {"peer", "backend"}, {""}, nil} {
		if _, ok := reviewBundleRemovalWitness(graph, "x.go", owners); ok {
			t.Fatalf("a removal accepted for peer only stood for %v", owners)
		}
	}
	graph.Removals[0].Supersedes["backend"] = "c2"
	witness, ok := reviewBundleRemovalWitness(graph, "x.go", []string{"peer", "backend", "peer"})
	if !ok || witness != "removed-by later c1\nremoved-by later c2" {
		t.Fatalf("a removal accepted for every observer: %v %q", ok, witness)
	}
}

// SR-R1-03: a retained child is what its own verification retains, so a
// revoked federated authority refuses it.
func TestRetainedChildFollowsItsVerification(t *testing.T) {
	root, store, trust, _ := federatedTestMilestoneConsumer(t)
	now := time.Date(2026, 9, 26, 18, 0, 0, 0, time.UTC)
	attest := func(bundle ReviewBundle) {
		t.Helper()
		attestation := approvedBundleAttestation(bundle, "agent:review")
		attestation.AttestedAt = now.Add(time.Minute).Format(time.RFC3339)
		if _, err := Attestations(store).RecordReviewAttestation(attestation, now.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	specBundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatalf("seal spec: %v; blockers=%v", err, specBundle.Blockers)
	}
	attest(specBundle)
	milestone, err := Sealer(store).SealReviewBundle("milestone:program/core", now)
	if err != nil {
		t.Fatalf("seal milestone: %v; blockers=%v", err, milestone.Blockers)
	}
	attest(milestone)
	writeReviewFixture(t, root, "api/server.go", "package api\n\nfunc Ready() bool { return !false }\n")
	federatedTestGit(t, root, "add", "--all")
	federatedTestGit(t, root, "commit", "-q", "-m", "after closeout")
	if retained, why := verificationFor(store).retainedChildReviewBundle("milestone:program/core"); retained == nil || retained.BundleID != milestone.BundleID {
		t.Fatalf("a done milestone's approved review was not retained: %v %q", retained, why)
	}
	federatedTestTrust(t, root, map[string]FederatedProjectTrust{})
	if retained, _ := verificationFor(store).retainedChildReviewBundle("milestone:program/core"); retained != nil {
		t.Fatal("a child whose federated authority was revoked was retained")
	}
	federatedTestTrust(t, root, map[string]FederatedProjectTrust{"source": trust})
	if retained, _ := verificationFor(store).retainedChildReviewBundle("milestone:program/core"); retained == nil {
		t.Fatal("restored trust did not retain the child again")
	}
}

// SR-R1-02 through a milestone: two members observe the removed path, the
// one whose change set sorts first with the accepted removal.
func TestMilestoneSubjectRemovalHoldsForEveryMember(t *testing.T) {
	// SR-R2-01: also when the member's commits are contained in the peer's,
	// so that reduction keeps one set for both.
	// SR-R3-01: and whatever action the peer observed the path with.
	type variant struct {
		both     bool
		id       string
		subsumed bool
		action   string
		remover  bool
		// backendOnly: the removal holds for backend, not for peer.
		backendOnly bool
	}
	// The removing spec, a member too, observes the removal and owes none.
	variants := []variant{{true, "cs-a-peer", false, "modified", true, false}, {true, "cs-z-peer", true, "created", true, false}}
	for _, action := range []string{"modified", "created", "renamed"} {
		for _, both := range []bool{false, true} {
			for _, id := range []string{"cs-a-peer", "cs-z-peer"} {
				for _, subsumed := range []bool{false, true} {
					variants = append(variants, variant{both, id, subsumed, action, false, false})
					if !both {
						variants = append(variants, variant{false, id, subsumed, action, false, true})
					}
				}
			}
		}
	}
	// Build the common history once. Copy both repositories, including
	// their object stores, so no variant can write to another's fixture.
	seed, coordinator, _, _ := federatedTestMilestoneConsumer(t)
	source, err := coordinator.Federation.Resolver.Roots.StoreFor("source")
	if err != nil {
		t.Fatal(err)
	}
	// Each variant builds its own repository: they run as parallel
	// subtests, which run only among themselves, never beside another test
	// of the package (spec pose-validation-and-review-cost-less, R5).
	for _, c := range variants {
		c := c
		t.Run(fmt.Sprintf("%s-%s-both=%v-subsumed=%v-remover=%v-backendOnly=%v", c.action, c.id, c.both, c.subsumed, c.remover, c.backendOnly), func(t *testing.T) {
			t.Parallel()
			milestoneSubjectRemovalVariant(t, seed, source.Root, c.both, c.id, c.subsumed, c.action, c.remover, c.backendOnly)
		})
	}
}

func milestoneSubjectRemovalVariant(t *testing.T, seed, sourceSeed string, both bool, id string, subsumed bool, action string, remover, backendOnly bool) {
	c := struct {
		id          string
		subsumed    bool
		action      string
		remover     bool
		backendOnly bool
	}{id, subsumed, action, remover, backendOnly}
	{
		root, source := t.TempDir(), t.TempDir()
		if err := os.CopyFS(root, os.DirFS(seed)); err != nil {
			t.Fatal(err)
		}
		if err := os.CopyFS(source, os.DirFS(sourceSeed)); err != nil {
			t.Fatal(err)
		}
		resolver := federatedTestResolver("coordinator", "source", root, source)
		resolver.Authorize = func(id string) bool { return id == "coordinator" || id == "source" }
		store := ProjectRead{Root: root, Federation: ProjectBinding{ProjectID: "coordinator", Resolver: &resolver}}
		writeReviewFixture(t, root, ".pose/specs/peer/spec.md", "---\nslug: peer\nstatus: done\ncreated_at: 2026-08-13\ncomponents: api\n---\n\n# Spec: peer\n\n## 3. Technical Plan\n\n### Artifacts\n- modified: api/server.go\n")
		members := "backend, peer"
		if c.remover {
			members = "backend, peer, later"
			writeReviewFixture(t, root, ".pose/specs/later/spec.md", "---\nslug: later\nstatus: done\ncreated_at: 2026-08-13\ncomponents: api\n---\n\n# Spec: later\n\n## 3. Technical Plan\n\n### Artifacts\n- removed: api/server.go\n")
		}
		writeReviewFixture(t, root, ".pose/roadmaps/program.md", "---\nslug: program\nstatus: active\nconsumes: xref:source/roadmap:component\n---\n\n## Milestone: core\n- specs: "+members+"\n\n## Milestone: later\n- after: core\n- specs: pending\n")
		path := filepath.Join(root, ".pose", "indexes", "delivery-integrity.json")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var graph DeliveryIntegrityGraph
		if err := json.Unmarshal(raw, &graph); err != nil {
			t.Fatal(err)
		}
		peerSet := graph.ChangeSets[0]
		peerSet.ID, peerSet.Spec = c.id, "peer"
		switch c.action {
		case "created":
			peerSet.Paths = []ObservedPath{{Action: "created", Path: "api/server.go"}}
		case "renamed":
			peerSet.Paths = []ObservedPath{{Action: "renamed", OldPath: "api/old.go", NewPath: "api/server.go"}}
		}
		if c.subsumed {
			graph.ChangeSets[0].Commits = []string{"shared"}
			peerSet.Commits = []string{"shared", "extra"}
		}
		graph.ChangeSets = append([]ChangeSet{peerSet}, graph.ChangeSets...)
		if c.remover {
			graph.ChangeSets = append(graph.ChangeSets, ChangeSet{ID: "cs-later", Spec: "later", Selector: "range:a..b", ResolvedBase: "a", ResolvedHead: "b", Paths: []ObservedPath{{Action: "removed", Path: "api/server.go"}}, DiffDigest: peerSet.DiffDigest})
		}
		removal := ArtifactRemoval{Spec: "later", Path: "api/server.go", Commit: "c1", Supersedes: map[string]string{"peer": "c1"}}
		if c.backendOnly {
			removal.Supersedes = map[string]string{"backend": "c1"}
		}
		if both {
			removal.Supersedes["backend"] = "c1"
		}
		graph.Removals = []ArtifactRemoval{removal}
		raw, err = json.MarshalIndent(graph, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
		if err := os.Remove(filepath.Join(root, "api", "server.go")); err != nil {
			t.Fatal(err)
		}
		federatedTestGit(t, root, "add", "--all")
		federatedTestGit(t, root, "commit", "-q", "-m", "a later spec removes the file")
		bundle, err := Bundles(store).PrepareReviewBundle("milestone:program/core")
		if err != nil {
			t.Fatal(err)
		}
		unreadable := false
		for _, blocker := range bundle.Blockers {
			// The milestone's own subject, not a member's verification.
			unreadable = unreadable || strings.HasPrefix(blocker, "review subject path api/server.go cannot be read")
		}
		if unreadable == both {
			t.Fatalf("removal for every member %v (backend only %v), peer set %s, subsumed %v, peer %s: unreadable %v; blockers %v; change sets %v", both, c.backendOnly, c.id, c.subsumed, c.action, unreadable, bundle.Blockers, bundle.Payload.Subject.ChangeSets)
		}
	}
}
