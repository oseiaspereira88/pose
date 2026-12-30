package pose

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func federatedTestGit(t *testing.T, root string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func federatedTestWrite(t *testing.T, root, path, body string) {
	t.Helper()
	if strings.HasPrefix(path, ".pose/") {
		path = strings.TrimPrefix(path, ".pose/")
	}
	qualifiedFile(t, root, path, body)
}

func federatedTestProject(t *testing.T, root, projectID string) FederatedProjectTrust {
	t.Helper()
	federatedTestWrite(t, root, ".pose/schema-version", "1\n")
	federatedTestWrite(t, root, ".pose/indexes/validation-matrix.json", `{"defaults":{"mode":"strict"},"deliveryProfiles":{"release-governance":{"kind":"governance","requiredEvidenceClasses":["integration"]}},"stacks":{}}`)
	federatedTestWrite(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":false,"governed_roots":[]}`)
	federatedTestWrite(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":false,"roots":[]}`)
	federatedTestWrite(t, root, ".pose/policy/review.json", `{"schema_version":1,"enabled":false}`)
	federatedTestGit(t, root, "init", "-q")
	federatedTestGit(t, root, "config", "user.name", "POSE fixture")
	federatedTestGit(t, root, "config", "user.email", "pose@example.invalid")
	federatedTestGit(t, root, "add", "--all")
	federatedTestGit(t, root, "commit", "-q", "-m", "federated fixture")
	trust, err := FederatedProjectTrustFor(root, projectID)
	if err != nil {
		t.Fatal(err)
	}
	return trust
}

func federatedTestResolver(parentID, sourceID, parent, source string) ArtifactResolver {
	return ArtifactResolver{Roots: NewRoots(RootsConfig{
		DefaultRoot: parent, DefaultProjectID: parentID,
		Explicit: map[string]string{sourceID: source},
	})}
}

func federatedTestComposedRoadmapSource(t *testing.T, projectID string) (string, FederatedProjectTrust) {
	return federatedTestComposedRoadmapSourceWithEvidence(t, projectID, "observed")
}

func federatedTestComposedRoadmapSourceWithEvidence(t *testing.T, projectID, observation string) (string, FederatedProjectTrust) {
	t.Helper()
	root, store := reviewBundleFixture(t)
	federatedTestWrite(t, root, ".pose/schema-version", "1\n")
	federatedTestWrite(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":false,"governed_roots":[]}`)
	federatedTestWrite(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":false,"roots":[]}`)
	federatedTestWrite(t, root, ".pose/indexes/validation-matrix.json", `{"defaults":{"mode":"strict"},"deliveryProfiles":{"api-contract":{"kind":"contract","requiredEvidenceClasses":["integration","unit"]}},"stacks":{}}`)
	federatedTestWrite(t, root, ".pose/review-profiles/milestone-integration.json", `{"schema_version":1,"id":"milestone-integration","version":1,"scope":"milestone","criteria":[{"id":"integration","description":"The milestone is integrated.","kind":"judgment","evidence_classes":["integration"]}]}`)
	federatedTestWrite(t, root, ".pose/review-profiles/roadmap-outcome.json", `{"schema_version":1,"id":"roadmap-outcome","version":1,"scope":"roadmap","criteria":[{"id":"outcome","description":"The roadmap outcome is verified.","kind":"judgment","evidence_classes":["integration"]}]}`)
	policyPath := filepath.Join(root, ".pose", "policy", "review.json")
	policyBytes, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	var policy map[string]any
	if err := json.Unmarshal(policyBytes, &policy); err != nil {
		t.Fatal(err)
	}
	profiles := policy["profiles"].(map[string]any)
	profiles["milestone"], profiles["roadmap"] = "milestone-integration@1", "roadmap-outcome@1"
	policy["review_bundles"], policy["review_bundles_adopted_at"] = true, "2026-09-24"
	policyBytes, _ = json.Marshal(policy)
	federatedTestWrite(t, root, ".pose/policy/review.json", string(policyBytes))
	writeReviewFixture(t, root, ".pose/roadmaps/component.md", "---\nslug: component\nstatus: done\n---\n\n## Milestone: core\n- specs: backend\n\n## Outcome\nVerified source roadmap.\n")
	specPath := filepath.Join(root, ".pose", "specs", "backend", "spec.md")
	specBytes, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, []byte(strings.Replace(string(specBytes), "status: in-progress", "status: done", 1)), 0644); err != nil {
		t.Fatal(err)
	}
	federatedTestGit(t, root, "init", "-q")
	federatedTestGit(t, root, "config", "user.name", "POSE fixture")
	federatedTestGit(t, root, "config", "user.email", "pose@example.invalid")
	federatedTestGit(t, root, "config", "gc.auto", "0")
	federatedTestGit(t, root, "add", "--all")
	federatedTestGit(t, root, "commit", "-q", "-m", "source roadmap base")
	baseRaw, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSpace(string(baseRaw))
	if err := os.WriteFile(filepath.Join(root, "api", "server.go"), []byte("package api\n\nfunc Ready() bool { return false }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	federatedTestGit(t, root, "add", "api/server.go")
	federatedTestGit(t, root, "commit", "-q", "-m", "source implementation change")
	headRaw, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(string(headRaw))
	evidenceHead := head
	if observation == "later" {
		federatedTestWrite(t, root, ".pose/results/post-subject-observation.json", "{}\n")
		federatedTestGit(t, root, "add", "--all")
		federatedTestGit(t, root, "commit", "-q", "-m", "record post-subject validation")
		laterRaw, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
		if err != nil {
			t.Fatal(err)
		}
		evidenceHead = strings.TrimSpace(string(laterRaw))
	} else if observation == "earlier" {
		evidenceHead = base
	} else if observation == "unknown" {
		evidenceHead = ""
	} else if observation == "outside" {
		evidenceHead = strings.Repeat("f", 40)
	}
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.ChangeSets) != 1 {
		t.Fatalf("fixture change sets = %d, want 1", len(graph.ChangeSets))
	}
	graph.ChangeSets[0].Base, graph.ChangeSets[0].ResolvedBase = base, base
	graph.ChangeSets[0].Head, graph.ChangeSets[0].ResolvedHead = head, head
	graph.ChangeSets[0].Commits = []string{head}
	for i := range graph.ValidationResults {
		graph.ValidationResults[i].GitHead = evidenceHead
		graph.ValidationResults[i].ProvenanceDigest = graph.ProvenanceDigest
	}
	graphBytes, err := json.Marshal(graph)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "indexes", "delivery-integrity.json"), graphBytes, 0644); err != nil {
		t.Fatal(err)
	}
	sourceResolver := ArtifactResolver{Roots: NewRoots(RootsConfig{DefaultRoot: root, DefaultProjectID: projectID})}
	store.Federation.ProjectID, store.Federation.Resolver = projectID, &sourceResolver
	now := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	for _, scope := range []string{"spec:backend", "milestone:component/core", "roadmap:component"} {
		bundle, err := Sealer(store).SealReviewBundle(scope, now)
		if err != nil {
			t.Fatalf("seal %s bundle: %v; blockers=%v", scope, err, bundle.Blockers)
		}
		attestation, pending, err := reviewPreparationFor(store).prepareReviewAttestation(bundle.BundleID, "agent:fixture-review", now.Add(time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range pending {
			attestation.Criteria = append(attestation.Criteria, ReviewCriterion{ID: item.Criterion, Disposition: "passed", Evidence: "integration:validate-backend", Rationale: "the fixture reviewer inspected the sealed outcome"})
		}
		attestation.Decision = "approved"
		if _, err := Attestations(store).RecordReviewAttestation(attestation, now.Add(time.Minute)); err != nil {
			t.Fatalf("record %s attestation: %v", scope, err)
		}
	}
	trust, err := FederatedProjectTrustFor(root, projectID)
	if err != nil {
		t.Fatal(err)
	}
	return root, trust
}

func TestFederatedAcceptanceNegativeStatusOnlySpecCannotClose(t *testing.T) {
	parent, source := t.TempDir(), t.TempDir()
	federatedTestWrite(t, source, ".pose/specs/engine.md", `---
slug: engine
status: done
delivers: governance:engine-delivery
---

# Spec: engine

### Delivery targets
- governance:engine-delivery module:engine profile:release-governance entrypoint:engine/main.go
`)
	federatedTestWrite(t, source, "engine/main.go", "package engine\n")
	trust := federatedTestProject(t, source, "source")
	federatedTestWrite(t, parent, ".pose/roadmaps/program.md", `---
slug: program
status: active
---

## Milestone: implementation
- specs: xref:source/spec:engine
`)
	policy := FederatedRoadmapPolicy{SchemaVersion: FederatedRoadmapPolicySchemaVersion, Enabled: true, AdoptedAt: "2026-09-24", TrustedProjects: map[string]FederatedProjectTrust{"source": trust}}
	raw, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	federatedTestWrite(t, parent, ".pose/policy/federation.json", string(raw))
	resolver := federatedTestResolver("coordinator", "source", parent, source)
	report, err := AcceptanceFor(ProjectRead{Root: parent}).FederatedRoadmapAcceptance("coordinator", "program", resolver)
	if err != nil {
		t.Fatal(err)
	}
	if report.Ready || !strings.Contains(strings.Join(report.Blockers, " "), "source-review-not-approved") {
		t.Fatalf("done status without a fresh approved source bundle was accepted: %+v", report)
	}
}

func TestFederatedLocalArtifactRevisionsSurviveEvidenceCommit(t *testing.T) {
	root := t.TempDir()
	federatedTestWrite(t, root, ".pose/roadmaps/program.md", "---\nslug: program\nstatus: done\n---\n\n## Milestone: core\n- specs: engine\n")
	federatedTestWrite(t, root, ".pose/specs/engine.md", "---\nslug: engine\nstatus: done\n---\n")
	federatedTestProject(t, root, "coordinator")
	resolver := ArtifactResolver{Roots: NewRoots(RootsConfig{DefaultRoot: root, DefaultProjectID: "coordinator"})}
	store := ProjectRead{Root: root}
	before, err := AcceptanceFor(store).FederatedRoadmapAcceptance("coordinator", "program", resolver)
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Manifest.Dependencies) == 0 {
		t.Fatal("fixture needs a local dependency")
	}
	federatedTestWrite(t, root, ".pose/results/evidence.json", "{}\n")
	federatedTestGit(t, root, "add", "--all")
	federatedTestGit(t, root, "commit", "-q", "-m", "record unrelated evidence")
	after, err := AcceptanceFor(store).FederatedRoadmapAcceptance("coordinator", "program", resolver)
	if err != nil {
		t.Fatal(err)
	}
	if before.Manifest.CoordinatorRevision != after.Manifest.CoordinatorRevision ||
		before.Manifest.Dependencies[0].SourceRevision != after.Manifest.Dependencies[0].SourceRevision ||
		before.Manifest.Digest != after.Manifest.Digest {
		t.Fatalf("unrelated evidence commit changed local federation identity: before=%+v after=%+v", before.Manifest, after.Manifest)
	}
}

func TestFederatedAcceptanceCarriedForwardProof(t *testing.T) {
	for _, tc := range []struct {
		name        string
		observation string
		wantReady   bool
	}{
		{name: "post-subject", observation: "later", wantReady: true},
		{name: "pre-subject", observation: "earlier"},
		{name: "missing-commit", observation: "unknown"},
		{name: "outside-pin", observation: "outside"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent := t.TempDir()
			source, trust := federatedTestComposedRoadmapSourceWithEvidence(t, "source", tc.observation)
			federatedTestWrite(t, parent, ".pose/roadmaps/program.md", "---\nslug: program\nstatus: active\nconsumes: xref:source/roadmap:component\n---\n")
			policy := FederatedRoadmapPolicy{SchemaVersion: FederatedRoadmapPolicySchemaVersion, Enabled: true, AdoptedAt: "2026-09-26", TrustedProjects: map[string]FederatedProjectTrust{"source": trust}}
			raw, err := json.Marshal(policy)
			if err != nil {
				t.Fatal(err)
			}
			federatedTestWrite(t, parent, ".pose/policy/federation.json", string(raw))
			resolver := federatedTestResolver("coordinator", "source", parent, source)
			report, err := AcceptanceFor(ProjectRead{Root: parent}).FederatedRoadmapAcceptance("coordinator", "program", resolver)
			if err != nil {
				t.Fatal(err)
			}
			if report.Ready != tc.wantReady {
				t.Fatalf("ready=%v want %v; blockers=%v", report.Ready, tc.wantReady, report.Blockers)
			}
			if tc.wantReady {
				found := false
				for _, dependency := range report.Manifest.Dependencies {
					if dependency.Identity.Kind == "spec" && dependency.Identity.Slug == "backend" {
						for _, evidence := range dependency.Evidence {
							found = found || evidence.EvidenceClass == "integration" && evidence.SubjectObservation == "carried-forward"
						}
					}
				}
				if !found {
					t.Fatalf("manifest omitted post-subject carried evidence: %+v", report.Manifest)
				}
				verification, err := Verification(ProjectRead{Root: source}).VerifyReviewBundle("spec:backend")
				if err != nil || verification.Bundle == nil {
					t.Fatalf("source bundle unavailable: %v", err)
				}
				eligible := federatedSourceEvidenceEligibility(source, trust.Revision, verification.Bundle.Payload.Subject.Head)
				for _, item := range verification.Bundle.Payload.Evidence {
					if item.SubjectObservation != "carried-forward" || item.EvidenceClass != "integration" {
						continue
					}
					item.SubjectDigest = "sha256:" + strings.Repeat("0", 64)
					if eligible(item) {
						t.Fatal("carried evidence for another semantic subject was accepted")
					}
					item.SubjectDigest = ""
					item.ProvenanceDigest = ""
					if eligible(item) {
						t.Fatal("carried evidence without provenance was accepted")
					}
					item.ProvenanceDigest = "sha256:" + strings.Repeat("1", 64)
					item.Outcome = "fail"
					if eligible(item) {
						t.Fatal("failed carried evidence was accepted")
					}
					break
				}
			} else if !strings.Contains(strings.Join(report.Blockers, " "), "source-delivery-evidence-missing") {
				t.Fatalf("invalid evidence did not block source delivery: %v", report.Blockers)
			}
		})
	}
}

func TestFederatedAcceptanceComposesReviewedSiblingRoadmapAndStalesOnSourceRevision(t *testing.T) {
	parent := t.TempDir()
	source, trust := federatedTestComposedRoadmapSource(t, "source")
	federatedTestWrite(t, parent, ".pose/roadmaps/program.md", "---\nslug: program\nstatus: active\nconsumes: xref:source/roadmap:component\n---\n")
	policy := FederatedRoadmapPolicy{SchemaVersion: FederatedRoadmapPolicySchemaVersion, Enabled: true, AdoptedAt: "2026-09-24", TrustedProjects: map[string]FederatedProjectTrust{"source": trust}}
	raw, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	federatedTestWrite(t, parent, ".pose/policy/federation.json", string(raw))
	resolver := federatedTestResolver("coordinator", "source", parent, source)
	store := ProjectRead{Root: parent}
	report, err := AcceptanceFor(store).FederatedRoadmapAcceptance("coordinator", "program", resolver)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Ready || len(report.Manifest.Dependencies) != 3 {
		t.Fatalf("valid reviewed source roadmap did not compose: %+v", report)
	}
	closeout, err := Closeouts(store).GetCloseoutStateWithFederatedAcceptance("roadmap:program", "coordinator", resolver)
	if err != nil || closeout.FederatedAcceptance == nil || !closeout.FederatedAcceptance.Ready {
		t.Fatalf("closeout did not expose the same current federated composition: state=%+v err=%v", closeout, err)
	}
	roadmapFound := false
	for _, dependency := range report.Manifest.Dependencies {
		if dependency.SourceRevision != trust.Revision || dependency.ReviewBundleID == "" || dependency.ReviewBundleDigest == "" {
			t.Fatalf("manifest omitted a pinned reviewed dependency: %+v", dependency)
		}
		roadmapFound = roadmapFound || dependency.Identity.Kind == "roadmap" && dependency.Identity.Slug == "component"
	}
	if !roadmapFound {
		t.Fatalf("manifest omitted the consumed source roadmap: %+v", report.Manifest.Dependencies)
	}
	federatedTestWrite(t, source, ".pose/roadmaps/component.md", "---\nslug: component\nstatus: done\n---\n\n## Outcome\nChanged after consumer adoption.\n")
	federatedTestGit(t, source, "add", "--all")
	federatedTestGit(t, source, "commit", "-q", "-m", "change selected source revision")
	report, err = AcceptanceFor(store).FederatedRoadmapAcceptance("coordinator", "program", resolver)
	if err != nil {
		t.Fatal(err)
	}
	if report.Ready || !strings.Contains(strings.Join(report.Blockers, " "), "consumer-trust-stale") {
		t.Fatalf("changed source revision did not stale consumer trust: %+v", report)
	}
}

func TestFederatedManifestIsSealedAndInvalidatesCoordinatorReview(t *testing.T) {
	source, trust := federatedTestComposedRoadmapSource(t, "source")
	root, store := reviewBundleFixture(t)
	policyPath := filepath.Join(root, ".pose", "policy", "review.json")
	policyBytes, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	var reviewPolicy map[string]any
	if err := json.Unmarshal(policyBytes, &reviewPolicy); err != nil {
		t.Fatal(err)
	}
	profiles := reviewPolicy["profiles"].(map[string]any)
	profiles["milestone"], profiles["roadmap"] = "milestone-integration@1", "roadmap-outcome@1"
	reviewPolicy["review_bundles"], reviewPolicy["review_bundles_adopted_at"] = true, "2026-09-24"
	policyBytes, _ = json.Marshal(reviewPolicy)
	federatedTestWrite(t, root, ".pose/policy/review.json", string(policyBytes))
	federatedTestWrite(t, root, ".pose/review-profiles/milestone-integration.json", `{"schema_version":1,"id":"milestone-integration","version":1,"scope":"milestone","criteria":[{"id":"integration","description":"The milestone is integrated.","kind":"judgment","evidence_classes":["integration"]}]}`)
	federatedTestWrite(t, root, ".pose/review-profiles/roadmap-outcome.json", `{"schema_version":1,"id":"roadmap-outcome","version":1,"scope":"roadmap","criteria":[{"id":"outcome","description":"The roadmap outcome is verified.","kind":"judgment","evidence_classes":["integration"]}]}`)
	federatedTestWrite(t, root, ".pose/roadmaps/program.md", "---\nslug: program\nstatus: active\nconsumes: xref:source/roadmap:component\n---\n\n## Milestone: core\n- specs: backend\n")
	federationPolicy := FederatedRoadmapPolicy{SchemaVersion: FederatedRoadmapPolicySchemaVersion, Enabled: true, AdoptedAt: "2026-09-24", TrustedProjects: map[string]FederatedProjectTrust{"source": trust}}
	federationRaw, err := json.Marshal(federationPolicy)
	if err != nil {
		t.Fatal(err)
	}
	federatedTestWrite(t, root, ".pose/policy/federation.json", string(federationRaw))
	resolver := federatedTestResolver("coordinator", "source", root, source)
	sourceAuthorized := true
	resolver.Authorize = func(projectID string) bool {
		return projectID == "coordinator" || projectID == "source" && sourceAuthorized
	}
	store.Federation.ProjectID, store.Federation.Resolver = "coordinator", &resolver
	now := time.Date(2026, 9, 24, 13, 0, 0, 0, time.UTC)
	for _, scope := range []string{"spec:backend", "milestone:program/core", "roadmap:program"} {
		bundle, err := Sealer(store).SealReviewBundle(scope, now)
		if err != nil {
			t.Fatalf("seal coordinator %s bundle: %v; blockers=%v", scope, err, bundle.Blockers)
		}
		attestation := approvedBundleAttestation(bundle, "agent:coordinator-review")
		attestation.AttestedAt = now.Add(time.Minute).Format(time.RFC3339)
		if _, err := Attestations(store).RecordReviewAttestation(attestation, now.Add(time.Minute)); err != nil {
			t.Fatalf("attest coordinator %s bundle: %v", scope, err)
		}
	}
	first, err := Verification(store).VerifyReviewBundle("roadmap:program")
	if err != nil || !first.Fresh || !first.Approved || first.Bundle == nil || first.Bundle.Payload.FederatedManifest == nil {
		t.Fatalf("coordinator bundle did not seal current federated snapshot: verification=%+v err=%v", first, err)
	}
	firstManifestDigest := first.Bundle.Payload.FederatedManifest.Digest
	sourceAuthorized = false
	revoked, err := Verification(store).VerifyReviewBundle("roadmap:program")
	if err != nil || revoked.Fresh || revoked.Approved {
		t.Fatalf("authorization revocation did not invalidate coordinator review: verification=%+v err=%v", revoked, err)
	}
	sourceAuthorized = true
	restored, err := Verification(store).VerifyReviewBundle("roadmap:program")
	if err != nil || !restored.Fresh || !restored.Approved {
		t.Fatalf("restored authorization did not restore the unchanged sealed snapshot: verification=%+v err=%v", restored, err)
	}
	federatedTestWrite(t, source, ".pose/roadmaps/component.md", "---\nslug: component\nstatus: done\n---\n\n## Milestone: core\n- specs: backend\n\n## Outcome\nThe selected source outcome changed.\n")
	federatedTestGit(t, source, "add", "--all")
	federatedTestGit(t, source, "commit", "-q", "-m", "change reviewed source outcome")
	second, err := Bundles(store).PrepareReviewBundle("roadmap:program")
	if err != nil {
		t.Fatal(err)
	}
	stale, err := Verification(store).VerifyReviewBundle("roadmap:program")
	if err != nil {
		t.Fatal(err)
	}
	if stale.Fresh || stale.Approved || second.Payload.FederatedManifest == nil || second.Payload.FederatedManifest.Digest == firstManifestDigest {
		t.Fatalf("source change did not stale coordinator review: %+v", stale)
	}
}

func TestLoadFederatedPolicyRejectsTrailingContent(t *testing.T) {
	root := t.TempDir()
	federatedTestWrite(t, root, ".pose/policy/federation.json", `{"schema_version":1} {"enabled":true}`)
	if _, _, err := LoadFederatedRoadmapPolicy(root); err == nil || !strings.Contains(err.Error(), "unsupported-federation-contract") {
		t.Fatalf("trailing JSON content was accepted: %v", err)
	}
}

func TestLoadFederatedPolicyBoundsInputSize(t *testing.T) {
	root := t.TempDir()
	federatedTestWrite(t, root, ".pose/policy/federation.json", strings.Repeat(" ", maxFederatedPolicyBytes+1))
	if _, _, err := LoadFederatedRoadmapPolicy(root); err == nil || !strings.Contains(err.Error(), "federation-policy-too-large") {
		t.Fatalf("oversized federation policy was accepted: %v", err)
	}
}

func TestFederatedRoadmapRejectsMixedProjectCycles(t *testing.T) {
	parent, source := t.TempDir(), t.TempDir()
	federatedTestWrite(t, parent, ".pose/roadmaps/program.md", "---\nslug: program\nstatus: active\nconsumes: xref:source/roadmap:component\n---\n")
	federatedTestWrite(t, source, ".pose/roadmaps/component.md", "---\nslug: component\nstatus: active\nconsumes: xref:coordinator/roadmap:program\n---\n")
	resolver := federatedTestResolver("coordinator", "source", parent, source)
	report, err := AcceptanceFor(ProjectRead{Root: parent}).FederatedRoadmapAcceptance("coordinator", "program", resolver)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(report.Blockers, " "), "dependency-cycle") {
		t.Fatalf("mixed project roadmap cycle was not rejected: %+v", report)
	}
}

func TestFederatedRoadmapRejectsSelfReferenceThroughProjectAlias(t *testing.T) {
	root := t.TempDir()
	federatedTestWrite(t, root, ".pose/roadmaps/program.md", "---\nslug: program\nstatus: active\nconsumes: xref:alias/roadmap:program\n---\n")
	resolver := ArtifactResolver{Roots: NewRoots(RootsConfig{
		DefaultRoot: root, DefaultProjectID: "coordinator",
		Explicit: map[string]string{"alias": root},
	})}
	report, err := AcceptanceFor(ProjectRead{Root: root}).FederatedRoadmapAcceptance("coordinator", "program", resolver)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(report.Blockers, " "), "dependency-cycle") {
		t.Fatalf("self-reference through a project-root alias was not rejected: %+v", report)
	}
}

func TestFederatedRoadmapRejectsDuplicateActiveOwnership(t *testing.T) {
	parent, source := t.TempDir(), t.TempDir()
	federatedTestWrite(t, parent, ".pose/roadmaps/program.md", "---\nslug: program\nstatus: active\n---\n## Milestone: current\n- specs: xref:source/spec:engine\n")
	federatedTestWrite(t, source, ".pose/specs/engine.md", "---\nslug: engine\nstatus: done\n---\n")
	federatedTestWrite(t, source, ".pose/roadmaps/component.md", "---\nslug: component\nstatus: active\n---\n## Milestone: current\n- specs: engine\n")
	resolver := federatedTestResolver("coordinator", "source", parent, source)
	report, err := AcceptanceFor(ProjectRead{Root: parent}).FederatedRoadmapAcceptance("coordinator", "program", resolver)
	if err != nil {
		t.Fatal(err)
	}
	wanted := "conflicting-roadmap-ownership:xref:source/spec:engine"
	if !strings.Contains(strings.Join(report.Blockers, " "), wanted) {
		t.Fatalf("duplicate active owners were not rejected: %+v", report)
	}
}

func TestFederatedGitlinkPinChecksNestedRevisionAndAllowsSiblingProjects(t *testing.T) {
	parent, child := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(parent, "vendor"), 0755); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(parent, "vendor", "dep")
	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatal(err)
	}
	federatedTestGit(t, child, "init", "-q")
	federatedTestGit(t, child, "config", "user.name", "POSE fixture")
	federatedTestGit(t, child, "config", "user.email", "pose@example.invalid")
	if err := os.WriteFile(filepath.Join(child, "README.md"), []byte("source\n"), 0644); err != nil {
		t.Fatal(err)
	}
	federatedTestGit(t, child, "add", "--all")
	federatedTestGit(t, child, "commit", "-q", "-m", "child revision")
	childHeadRaw, err := exec.Command("git", "-C", child, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	childHead := strings.TrimSpace(string(childHeadRaw))
	federatedTestGit(t, nested, "init", "-q")
	federatedTestGit(t, nested, "config", "user.name", "POSE fixture")
	federatedTestGit(t, nested, "config", "user.email", "pose@example.invalid")
	if err := os.WriteFile(filepath.Join(nested, "README.md"), []byte("source\n"), 0644); err != nil {
		t.Fatal(err)
	}
	federatedTestGit(t, nested, "add", "--all")
	federatedTestGit(t, nested, "commit", "-q", "-m", "nested child revision")
	nestedHeadRaw, err := exec.Command("git", "-C", nested, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	nestedHead := strings.TrimSpace(string(nestedHeadRaw))
	federatedTestGit(t, parent, "init", "-q")
	federatedTestGit(t, parent, "config", "user.name", "POSE fixture")
	federatedTestGit(t, parent, "config", "user.email", "pose@example.invalid")
	if err := os.WriteFile(filepath.Join(parent, "README.md"), []byte("parent\n"), 0644); err != nil {
		t.Fatal(err)
	}
	federatedTestGit(t, parent, "add", "README.md")
	federatedTestGit(t, parent, "commit", "-q", "-m", "parent base")
	federatedTestGit(t, parent, "update-index", "--add", "--cacheinfo", "160000,"+nestedHead+",vendor/dep")
	federatedTestGit(t, parent, "commit", "-q", "-m", "pin child gitlink")
	if !federatedGitlinkMatches(parent, nested, nestedHead) {
		t.Fatal("nested submodule matching its selected revision was rejected")
	}
	wrongHead := strings.Repeat("0", len(nestedHead))
	if federatedGitlinkMatches(parent, nested, wrongHead) {
		t.Fatal("nested submodule accepted a revision different from its gitlink")
	}
	if !federatedGitlinkMatches(parent, child, childHead) {
		t.Fatal("explicitly selected sibling project was incorrectly required to have a gitlink")
	}
}

func TestFederatedProjectTrustRejectsMissingContractInputs(t *testing.T) {
	root := t.TempDir()
	federatedTestWrite(t, root, ".pose/schema-version", "1\n")
	federatedTestGit(t, root, "init", "-q")
	federatedTestGit(t, root, "config", "user.name", "POSE fixture")
	federatedTestGit(t, root, "config", "user.email", "pose@example.invalid")
	federatedTestGit(t, root, "add", "--all")
	federatedTestGit(t, root, "commit", "-q", "-m", "incomplete trust fixture")
	if _, err := FederatedProjectTrustFor(root, "source"); err == nil || !strings.Contains(err.Error(), "missing-federated-governance-input") {
		t.Fatalf("incomplete contract inputs accepted: %v", err)
	}
}

func TestFederatedProjectTrustRejectsUncommittedContractInputs(t *testing.T) {
	root := t.TempDir()
	federatedTestProject(t, root, "source")
	federatedTestWrite(t, root, ".pose/policy/review.json", `{"schema_version":1,"enabled":true}`)
	if _, err := FederatedProjectTrustFor(root, "source"); err == nil || !strings.Contains(err.Error(), "federated-governance-input-not-committed") {
		t.Fatalf("uncommitted governance input was accepted: %v", err)
	}
}

func TestLegacyReviewBundlePayloadOmitsFederatedManifest(t *testing.T) {
	_, store := reviewBundleFixture(t)
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Payload.FederatedManifest != nil {
		t.Fatalf("legacy non-roadmap bundle gained a federated manifest: %+v", bundle.Payload.FederatedManifest)
	}
	raw, err := json.Marshal(bundle.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"federated_manifest"`) {
		t.Fatalf("nil federated manifest changed the historic payload shape: %s", raw)
	}
}

func TestFederatedProjectTrustPathsStayWithinRepository(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "validation-matrix.json")
	if err := os.WriteFile(outside, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	federatedTestWrite(t, root, ".pose/schema-version", "1\n")
	if err := os.MkdirAll(filepath.Join(root, ".pose", "indexes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, ".pose", "indexes", "validation-matrix.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := FederatedProjectTrustFor(root, "source"); err == nil {
		t.Fatal("external governance input was accepted")
	}
}

// federatedTestSpecConsumer makes the fixture's `backend` spec depend on a
// reviewed spec owned by another project, trusted at its current pin.
func federatedTestSpecConsumer(t *testing.T) (string, string, ProjectRead, FederatedProjectTrust) {
	t.Helper()
	source, trust := federatedTestComposedRoadmapSource(t, "source")
	root, store := reviewBundleFixture(t)
	specPath := filepath.Join(root, ".pose", "specs", "backend", "spec.md")
	specBytes, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	withDependency := strings.Replace(string(specBytes), "status: in-progress\n", "status: in-progress\ndepends_on: xref:source/spec:backend\n", 1)
	if err := os.WriteFile(specPath, []byte(withDependency), 0644); err != nil {
		t.Fatal(err)
	}
	federatedTestTrust(t, root, map[string]FederatedProjectTrust{"source": trust})
	return root, source, store, trust
}

func federatedTestTrust(t *testing.T, root string, trusted map[string]FederatedProjectTrust) {
	t.Helper()
	policy := FederatedRoadmapPolicy{SchemaVersion: FederatedRoadmapPolicySchemaVersion, Enabled: true, AdoptedAt: "2026-09-26", TrustedProjects: trusted}
	raw, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	federatedTestWrite(t, root, ".pose/policy/federation.json", string(raw))
}

func TestFederatedSpecAcceptanceBlocksRevokedTrustAndStalesReview(t *testing.T) {
	root, source, store, trust := federatedTestSpecConsumer(t)
	resolver := federatedTestResolver("coordinator", "source", root, source)
	sourceAuthorized := true
	resolver.Authorize = func(projectID string) bool {
		return projectID == "coordinator" || projectID == "source" && sourceAuthorized
	}
	store.Federation.ProjectID, store.Federation.Resolver = "coordinator", &resolver

	report, applies, err := AcceptanceFor(store).FederatedSpecAcceptance("coordinator", "backend", resolver)
	if err != nil || !applies || !report.Ready {
		t.Fatalf("trusted external dependency did not compose: applies=%v report=%+v err=%v", applies, report, err)
	}
	if report.Manifest.Coordinator.Kind != "spec" || len(report.Manifest.Dependencies) != 1 || report.Manifest.Dependencies[0].Ref != "xref:source/spec:backend" || report.Manifest.Dependencies[0].ReviewBundleID == "" {
		t.Fatalf("spec manifest does not name exactly the reviewed external dependency: %+v", report.Manifest)
	}

	now := time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatalf("seal consumer spec: %v; blockers=%v", err, bundle.Blockers)
	}
	if bundle.Payload.FederatedManifest == nil {
		t.Fatal("consumer spec bundle did not seal its federated dependency")
	}
	attestation := approvedBundleAttestation(bundle, "agent:consumer-review")
	attestation.AttestedAt = now.Add(time.Minute).Format(time.RFC3339)
	if _, err := Attestations(store).RecordReviewAttestation(attestation, now.Add(time.Minute)); err != nil {
		t.Fatalf("attest consumer spec: %v", err)
	}
	if verification, err := Verification(store).VerifyReviewBundle("spec:backend"); err != nil || !verification.Fresh || !verification.Approved {
		t.Fatalf("approved consumer review is not fresh: %+v err=%v", verification, err)
	}
	closeout, err := Closeouts(store).GetCloseoutStateWithFederatedAcceptance("spec:backend", "coordinator", resolver)
	if err != nil || closeout.FederatedAcceptance == nil || !closeout.FederatedAcceptance.Ready {
		t.Fatalf("trusted closeout did not expose ready federation: %+v err=%v", closeout, err)
	}

	federatedTestTrust(t, root, map[string]FederatedProjectTrust{})
	closeout, err = Closeouts(store).GetCloseoutStateWithFederatedAcceptance("spec:backend", "coordinator", resolver)
	if err != nil || closeout.Terminal || !strings.Contains(strings.Join(closeout.Blockers, " "), "xref:source/spec:backend:consumer-trust-not-adopted") {
		t.Fatalf("revoked trust did not block spec closeout: %+v err=%v", closeout, err)
	}
	if verification, err := Verification(store).VerifyReviewBundle("spec:backend"); err != nil || verification.Fresh || verification.Approved {
		t.Fatalf("revoked trust did not stale the approved spec review: %+v err=%v", verification, err)
	}

	federatedTestTrust(t, root, map[string]FederatedProjectTrust{"source": trust})
	if verification, err := Verification(store).VerifyReviewBundle("spec:backend"); err != nil || !verification.Fresh || !verification.Approved {
		t.Fatalf("restored trust did not restore the sealed review: %+v err=%v", verification, err)
	}

	sourceAuthorized = false
	closeout, err = Closeouts(store).GetCloseoutStateWithFederatedAcceptance("spec:backend", "coordinator", resolver)
	if err != nil || !strings.Contains(strings.Join(closeout.Blockers, " "), "unauthorized-project") {
		t.Fatalf("unauthorized source did not block spec closeout: %+v err=%v", closeout, err)
	}
}

func TestFederatedSpecAcceptanceWithoutRootsBlocksInsteadOfFailing(t *testing.T) {
	root, _, store, _ := federatedTestSpecConsumer(t)
	_ = root
	empty := ArtifactResolver{}
	store.Federation.ProjectID, store.Federation.Resolver = "coordinator", &empty
	closeout, err := Closeouts(store).GetCloseoutState("spec:backend")
	if err != nil {
		t.Fatalf("missing roots failed the command instead of blocking: %v", err)
	}
	if closeout.Terminal || !strings.Contains(strings.Join(closeout.Blockers, " "), "project-roots-unavailable") {
		t.Fatalf("missing roots did not block spec closeout: %+v", closeout)
	}
	if _, err := Bundles(store).PrepareReviewBundle("spec:backend"); err != nil {
		t.Fatalf("missing roots failed bundle preparation: %v", err)
	}
}

func TestFederatedSpecAcceptanceIgnoresSpecsWithoutExternalEdges(t *testing.T) {
	root, store := reviewBundleFixture(t)
	resolver := ArtifactResolver{Roots: NewRoots(RootsConfig{DefaultRoot: root, DefaultProjectID: "coordinator"})}
	plain, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	store.Federation.ProjectID, store.Federation.Resolver = "coordinator", &resolver
	if _, applies, err := AcceptanceFor(store).FederatedSpecAcceptance("coordinator", "backend", resolver); err != nil || applies {
		t.Fatalf("spec without external edges was federated: applies=%v err=%v", applies, err)
	}
	withResolver, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if withResolver.Payload.FederatedManifest != nil || withResolver.BundleDigest != plain.BundleDigest {
		t.Fatalf("resolver changed a spec bundle without external edges: before=%s after=%s", plain.BundleDigest, withResolver.BundleDigest)
	}
	closeout, err := Closeouts(store).GetCloseoutState("spec:backend")
	if err != nil || closeout.FederatedAcceptance != nil {
		t.Fatalf("closeout federated a spec without external edges: %+v err=%v", closeout, err)
	}
}

func TestFederatedSpecAcceptanceSurvivesUnrelatedCoordinatorCommit(t *testing.T) {
	source, trust := federatedTestComposedRoadmapSource(t, "source")
	root := t.TempDir()
	federatedTestWrite(t, root, ".pose/specs/consumer.md", "---\nslug: consumer\nstatus: in-progress\ndepends_on: xref:source/spec:backend\n---\n")
	federatedTestTrust(t, root, map[string]FederatedProjectTrust{"source": trust})
	federatedTestProject(t, root, "coordinator")
	resolver := federatedTestResolver("coordinator", "source", root, source)
	store := ProjectRead{Root: root}
	before, applies, err := AcceptanceFor(store).FederatedSpecAcceptance("coordinator", "consumer", resolver)
	if err != nil || !applies || !before.Ready || before.Manifest.CoordinatorRevision == "" {
		t.Fatalf("committed consumer spec did not compose: applies=%v %+v err=%v", applies, before, err)
	}
	federatedTestWrite(t, root, ".pose/results/evidence.json", "{}\n")
	federatedTestGit(t, root, "add", "--all")
	federatedTestGit(t, root, "commit", "-q", "-m", "record unrelated evidence")
	after, _, err := AcceptanceFor(store).FederatedSpecAcceptance("coordinator", "consumer", resolver)
	if err != nil {
		t.Fatal(err)
	}
	if before.Manifest.CoordinatorRevision != after.Manifest.CoordinatorRevision || before.Manifest.Digest != after.Manifest.Digest {
		t.Fatalf("unrelated commit changed the spec manifest: before=%+v after=%+v", before.Manifest, after.Manifest)
	}
}

// federatedTestMilestoneConsumer builds a coordinator roadmap whose first
// milestone owns the done `backend` spec and whose second milestone owns a spec
// that is still open, with the roadmap consuming a trusted external outcome.
func federatedTestMilestoneConsumer(t *testing.T) (string, ProjectRead, FederatedProjectTrust, *bool) {
	t.Helper()
	source, trust := federatedTestComposedRoadmapSource(t, "source")
	root, store := reviewBundleFixture(t)
	policyPath := filepath.Join(root, ".pose", "policy", "review.json")
	policyBytes, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	var reviewPolicy map[string]any
	if err := json.Unmarshal(policyBytes, &reviewPolicy); err != nil {
		t.Fatal(err)
	}
	profiles := reviewPolicy["profiles"].(map[string]any)
	profiles["milestone"], profiles["roadmap"] = "milestone-integration@1", "roadmap-outcome@1"
	reviewPolicy["review_bundles"], reviewPolicy["review_bundles_adopted_at"] = true, "2026-09-24"
	policyBytes, _ = json.Marshal(reviewPolicy)
	federatedTestWrite(t, root, ".pose/policy/review.json", string(policyBytes))
	federatedTestWrite(t, root, ".pose/review-profiles/milestone-integration.json", `{"schema_version":1,"id":"milestone-integration","version":1,"scope":"milestone","criteria":[{"id":"integration","description":"The milestone is integrated.","kind":"judgment","evidence_classes":["integration"]}]}`)
	federatedTestWrite(t, root, ".pose/review-profiles/roadmap-outcome.json", `{"schema_version":1,"id":"roadmap-outcome","version":1,"scope":"roadmap","criteria":[{"id":"outcome","description":"The roadmap outcome is verified.","kind":"judgment","evidence_classes":["integration"]}]}`)
	specPath := filepath.Join(root, ".pose", "specs", "backend", "spec.md")
	specBytes, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, []byte(strings.Replace(string(specBytes), "status: in-progress", "status: done", 1)), 0644); err != nil {
		t.Fatal(err)
	}
	federatedTestWrite(t, root, ".pose/specs/pending.md", "---\nslug: pending\nstatus: draft\ncreated_at: 2026-09-26\n---\n\n# Spec: pending\n")
	federatedTestWrite(t, root, ".pose/roadmaps/program.md", "---\nslug: program\nstatus: active\nconsumes: xref:source/roadmap:component\n---\n\n## Milestone: core\n- specs: backend, xref:source/spec:backend\n\n## Milestone: later\n- after: core\n- specs: pending\n")
	federatedTestTrust(t, root, map[string]FederatedProjectTrust{"source": trust})
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		federatedTestGit(t, root, "init", "-q")
		federatedTestGit(t, root, "config", "user.name", "POSE fixture")
		federatedTestGit(t, root, "config", "user.email", "pose@example.invalid")
	}
	federatedTestGit(t, root, "add", "--all")
	federatedTestGit(t, root, "commit", "-q", "-m", "coordinator milestones")
	resolver := federatedTestResolver("coordinator", "source", root, source)
	sourceAuthorized := true
	resolver.Authorize = func(projectID string) bool {
		return projectID == "coordinator" || projectID == "source" && sourceAuthorized
	}
	store.Federation.ProjectID, store.Federation.Resolver = "coordinator", &resolver
	return root, store, trust, &sourceAuthorized
}

func federatedTestHasBlocker(blockers []string, fragment string) bool {
	return strings.Contains(strings.Join(blockers, " "), fragment)
}

func TestFederatedRoadmapMilestoneAcceptanceIgnoresLaterMilestones(t *testing.T) {
	root, store, trust, _ := federatedTestMilestoneConsumer(t)
	resolver := *store.Federation.Resolver

	whole, err := AcceptanceFor(store).FederatedRoadmapAcceptance("coordinator", "program", resolver)
	if err != nil || whole.Ready || !federatedTestHasBlocker(whole.Blockers, "xref:coordinator/spec:pending:not-done") {
		t.Fatalf("roadmap acceptance did not report the open later member: %+v err=%v", whole, err)
	}
	core, err := AcceptanceFor(store).FederatedMilestoneAcceptance("coordinator", "program", "core", resolver)
	if err != nil || !core.Ready {
		t.Fatalf("earlier milestone was gated by a later member: %+v err=%v", core, err)
	}
	if core.Manifest.Coordinator.String() != "xref:coordinator/milestone:program/core" {
		t.Fatalf("milestone manifest coordinator = %s", core.Manifest.Coordinator.String())
	}
	refs := []string{}
	for _, dep := range core.Manifest.Dependencies {
		refs = append(refs, dep.Ref)
	}
	joined := strings.Join(refs, " ")
	if strings.Contains(joined, "spec:pending") || !strings.Contains(joined, "xref:source/roadmap:component") || !strings.Contains(joined, "xref:coordinator/spec:backend") {
		t.Fatalf("milestone manifest must hold its own members and the roadmap's consumed outcome only: %v", refs)
	}
	if _, err := AcceptanceFor(store).FederatedMilestoneAcceptance("coordinator", "program", "missing", resolver); err == nil {
		t.Fatal("unknown milestone composed instead of failing")
	}

	closeout, err := Closeouts(store).GetCloseoutStateWithFederatedAcceptance("milestone:program/core", "coordinator", resolver)
	if err != nil || closeout.FederatedAcceptance == nil || !closeout.FederatedAcceptance.Ready || federatedTestHasBlocker(closeout.Blockers, "spec:pending") {
		t.Fatalf("earlier milestone closeout carries a later member blocker: %+v err=%v", closeout, err)
	}
	later, err := Closeouts(store).GetCloseoutStateWithFederatedAcceptance("milestone:program/later", "coordinator", resolver)
	if err != nil || later.Terminal || !federatedTestHasBlocker(later.Blockers, "xref:coordinator/spec:pending:not-done") {
		t.Fatalf("later milestone closeout lost its own open member: %+v err=%v", later, err)
	}
	roadmap, err := Closeouts(store).GetCloseoutStateWithFederatedAcceptance("roadmap:program", "coordinator", resolver)
	if err != nil || roadmap.Terminal || !federatedTestHasBlocker(roadmap.Blockers, "xref:coordinator/spec:pending:not-done") {
		t.Fatalf("roadmap closeout stopped requiring every member: %+v err=%v", roadmap, err)
	}

	federatedTestTrust(t, root, map[string]FederatedProjectTrust{})
	revoked, err := Closeouts(store).GetCloseoutStateWithFederatedAcceptance("milestone:program/core", "coordinator", resolver)
	if err != nil || revoked.Terminal || !federatedTestHasBlocker(revoked.Blockers, "xref:source/roadmap:component:consumer-trust-not-adopted") {
		t.Fatalf("revoked trust in the roadmap's consumed outcome did not block the milestone: %+v err=%v", revoked, err)
	}
	federatedTestTrust(t, root, map[string]FederatedProjectTrust{"source": trust})
}

func TestGovernanceWriteGuardFederatedReviewSealRequiresSourceLease(t *testing.T) {
	root, store, _, _ := federatedTestMilestoneConsumer(t)
	now := time.Date(2026, 11, 4, 13, 0, 0, 0, time.UTC)
	if _, err := Bundles(store).PrepareReviewBundle("milestone:program/core"); err != nil {
		t.Fatalf("fixture review bundle is not readable: %v", err)
	}
	sourceRoot, err := store.Federation.Resolver.Roots.StoreFor("source")
	if err != nil {
		t.Fatal(err)
	}
	sourceRoot.Federation.ProjectID = "source"
	err = WithGovernanceWriteGuard("test.hold-federated-review-source", []ProjectRead{sourceRoot}, func([]ProjectRead) error {
		if _, err := Sealer(store).SealReviewBundleLead("milestone:program/core", "", time.Now()); !errors.Is(err, ErrGovernanceWriteGuardBusy) {
			return fmt.Errorf("federated seal while source root is held = %v, want root busy", err)
		}
		entries, err := os.ReadDir(filepath.Join(root, ".pose", "review-bundles"))
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if len(entries) != 0 {
			return fmt.Errorf("review bundle was published while source root was held: %v", entries)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	specBundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatalf("seal child review bundle: %v; blockers=%v", err, specBundle.Blockers)
	}
	if _, err := Attestations(store).RecordReviewAttestation(approvedBundleAttestation(specBundle, "agent:child-review"), now.Add(time.Minute)); err != nil {
		t.Fatalf("attest child review bundle: %v", err)
	}
	milestone, err := Sealer(store).SealReviewBundle("milestone:program/core", now.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("seal federated milestone after child approval: %v; blockers=%v", err, milestone.Blockers)
	}
	att := approvedBundleAttestation(milestone, "agent:milestone-review")
	completed, err := completeReviewAttestation(milestone, att, now.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	err = WithGovernanceWriteGuard("test.hold-federated-approval-source", []ProjectRead{sourceRoot}, func([]ProjectRead) error {
		if _, err := Attestations(store).RecordReviewAttestation(att, now.Add(3*time.Minute)); !errors.Is(err, ErrGovernanceWriteGuardBusy) {
			return fmt.Errorf("federated approval while source root is held = %v, want root busy", err)
		}
		attestationPath := filepath.Join(root, ".pose", "review-attestations", completed.AttestationID+".json")
		if _, err := os.Lstat(attestationPath); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("federated attestation was published while source root was held: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGovernanceWriteGuardFederatedCloseoutUsesOnlyItsMaterialRoots(t *testing.T) {
	_, store, _, _ := federatedTestMilestoneConsumer(t)
	projects, err := reviewWritesFor(store).closeoutWriteProjectSet("milestone:program/core")
	if err != nil {
		t.Fatalf("discover closeout material roots: %v", err)
	}
	if len(projects) != 2 || !projects["coordinator"] || !projects["source"] {
		t.Fatalf("milestone closeout roots = %v, want only coordinator and source", projects)
	}
	localProjects, err := reviewWritesFor(store).closeoutWriteProjectSet("spec:backend")
	if err != nil {
		t.Fatalf("discover local spec closeout roots: %v", err)
	}
	if len(localProjects) != 1 || !localProjects["coordinator"] {
		t.Fatalf("local spec closeout over-locked unrelated roots: %v", localProjects)
	}

	source, err := store.Federation.Resolver.Roots.StoreFor("source")
	if err != nil {
		t.Fatal(err)
	}
	source.Federation.ProjectID = "source"
	callbackRan := false
	err = WithGovernanceWriteGuard("test.hold-closeout-source", []ProjectRead{source}, func([]ProjectRead) error {
		return WithCloseoutWriteGuard(store, "test.closeout", "milestone:program/core", func(ProjectRead) error {
			callbackRan = true
			return nil
		})
	})
	if !errors.Is(err, ErrGovernanceWriteGuardBusy) {
		t.Fatalf("federated closeout while source root is held = %v, want root busy", err)
	}
	if callbackRan {
		t.Fatal("closeout callback ran without every material root lease")
	}

	leaseErr := WithCloseoutWriteGuard(store, "test.closeout", "milestone:program/core", func(guarded ProjectRead) error {
		lease, ok := ActiveGovernanceLease(guarded)
		if !ok || lease == nil || !lease.Covers(guarded.Root, guarded.Federation.ProjectID) || !lease.Active() {
			return fmt.Errorf("closeout did not receive its active lease: lease=%v ok=%v", lease, ok)
		}
		if len(lease.roots) != 2 {
			return fmt.Errorf("closeout lease roots = %d, want exact two-root vector", len(lease.roots))
		}
		return nil
	})
	if leaseErr != nil {
		t.Fatalf("scoped federated closeout: %v", leaseErr)
	}
}

func TestFederatedRoadmapMilestoneBundleSealsOwnManifestAndKeepsLegacySeals(t *testing.T) {
	root, store, trust, sourceAuthorized := federatedTestMilestoneConsumer(t)
	now := time.Date(2026, 9, 26, 18, 0, 0, 0, time.UTC)
	attest := func(bundle ReviewBundle) {
		t.Helper()
		attestation := approvedBundleAttestation(bundle, "agent:milestone-review")
		attestation.AttestedAt = now.Add(time.Minute).Format(time.RFC3339)
		if _, err := Attestations(store).RecordReviewAttestation(attestation, now.Add(time.Minute)); err != nil {
			t.Fatalf("attest %s: %v", bundle.Payload.Scope.Ref, err)
		}
	}
	specBundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatalf("seal spec: %v; blockers=%v", err, specBundle.Blockers)
	}
	attest(specBundle)

	// A bundle sealed by the previous engine carried the roadmap-wide manifest.
	legacy, err := prepareReviewBundle(bundleInputsFor(store).currentReviewInputs, "milestone:program/core", true)
	if err != nil {
		t.Fatal(err)
	}
	if legacy.Payload.FederatedManifest == nil || legacy.Payload.FederatedManifest.Coordinator.Kind != "roadmap" {
		t.Fatalf("legacy preparation did not reproduce the roadmap-wide manifest: %+v", legacy.Payload.FederatedManifest)
	}
	legacy.State, legacy.SealedAt = "sealed", now.Format(time.RFC3339)
	legacy.Path = filepath.ToSlash(filepath.Join(".pose", "review-bundles", legacy.BundleID+".json"))
	raw, err := json.MarshalIndent(legacy, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	dir, err := ensureReviewArtifactDir(root, ".pose/review-bundles", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeImmutableJSON(filepath.Join(dir, legacy.BundleID+".json"), append(raw, '\n')); err != nil {
		t.Fatal(err)
	}
	attest(legacy)

	fresh, err := Verification(store).VerifyReviewBundle("milestone:program/core")
	if err != nil || !fresh.Fresh || !fresh.Approved || fresh.Bundle == nil || fresh.Bundle.BundleID != legacy.BundleID {
		t.Fatalf("legacy milestone seal lost freshness under the new engine: %+v err=%v", fresh, err)
	}
	if current, err := Bundles(store).CurrentReviewBundle("milestone:program/core"); err != nil || current == nil || current.BundleID != legacy.BundleID {
		t.Fatalf("current bundle did not resolve the legacy seal: %+v err=%v", current, err)
	}
	*sourceAuthorized = false
	if revoked, err := Verification(store).VerifyReviewBundle("milestone:program/core"); err != nil || revoked.Fresh || revoked.Approved {
		t.Fatalf("revocation did not stale the legacy milestone seal: %+v err=%v", revoked, err)
	}
	*sourceAuthorized = true
	federatedTestTrust(t, root, map[string]FederatedProjectTrust{"source": trust})

	sealed, err := Sealer(store).SealReviewBundle("milestone:program/core", now)
	if err != nil {
		t.Fatalf("seal milestone: %v; blockers=%v", err, sealed.Blockers)
	}
	if sealed.Payload.FederatedManifest == nil || sealed.Payload.FederatedManifest.Coordinator.Kind != "milestone" || sealed.BundleID == legacy.BundleID {
		t.Fatalf("new milestone seal did not carry its own manifest: %+v", sealed.Payload.FederatedManifest)
	}
	attest(sealed)
	renewed, err := Verification(store).VerifyReviewBundle("milestone:program/core")
	if err != nil || !renewed.Fresh || !renewed.Approved || renewed.Bundle.BundleID != sealed.BundleID {
		t.Fatalf("new milestone seal is not the fresh approved bundle: %+v err=%v", renewed, err)
	}
	federatedTestTrust(t, root, map[string]FederatedProjectTrust{})
	if revoked, err := Verification(store).VerifyReviewBundle("milestone:program/core"); err != nil || revoked.Fresh || revoked.Approved {
		t.Fatalf("revoked trust did not stale the new milestone seal: %+v err=%v", revoked, err)
	}
}

func TestFederatedRoadmapMilestoneWithExternalMemberClosesThroughFederation(t *testing.T) {
	root, store, _, _ := federatedTestMilestoneConsumer(t)
	resolver := *store.Federation.Resolver
	store.Federation.ProjectID, store.Federation.Resolver = "", nil
	federatedTestWrite(t, root, ".pose/roadmaps/program.md", "---\nslug: program\nstatus: active\n---\n\n## Milestone: core\n- specs: xref:source/spec:backend\n")
	federatedTestGit(t, root, "add", "--all")
	federatedTestGit(t, root, "commit", "-q", "-m", "milestone owns an external member")

	plain, err := Closeouts(store).GetCloseoutState("milestone:program/core")
	if err != nil {
		t.Fatalf("external member broke closeout without a resolver: %v", err)
	}
	if plain.Terminal || !federatedTestHasBlocker(plain.Blockers, "external member xref:source/spec:backend needs federated acceptance") {
		t.Fatalf("closeout without a resolver did not fail closed: %+v", plain)
	}
	if reason := scopeLifecycleFor(store).milestoneWaitingReason("program/core"); !strings.Contains(reason, "xref:source/spec:backend (external") {
		t.Fatalf("readiness treated an unresolved external member as done: %q", reason)
	}

	federated, err := Closeouts(store).GetCloseoutStateWithFederatedAcceptance("milestone:program/core", "coordinator", resolver)
	if err != nil {
		t.Fatalf("external member broke federated closeout: %v", err)
	}
	if !federated.LifecycleDone || federated.FederatedAcceptance == nil || !federated.FederatedAcceptance.Ready || len(federated.Children) != 0 {
		t.Fatalf("external member was not judged by federation alone: %+v", federated)
	}
	store.Federation.ProjectID, store.Federation.Resolver = "coordinator", &resolver
	bundle, err := Bundles(store).PrepareReviewBundle("milestone:program/core")
	if err != nil || len(bundle.Blockers) != 0 || len(bundle.Payload.Children) != 0 || bundle.Payload.FederatedManifest == nil {
		t.Fatalf("milestone bundle with an external member: blockers=%v children=%v manifest=%v err=%v", bundle.Blockers, bundle.Payload.Children, bundle.Payload.FederatedManifest != nil, err)
	}
	if reason := scopeLifecycleFor(store).milestoneWaitingReason("program/core"); reason != "" {
		t.Fatalf("resolved done external member still pending: %q", reason)
	}

	federatedTestTrust(t, root, map[string]FederatedProjectTrust{})
	revoked, err := Closeouts(store).GetCloseoutStateWithFederatedAcceptance("milestone:program/core", "coordinator", resolver)
	if err != nil || revoked.Terminal || !federatedTestHasBlocker(revoked.Blockers, "consumer-trust-not-adopted") {
		t.Fatalf("revoked trust did not block the milestone of an external member: %+v err=%v", revoked, err)
	}
}

func TestFederatedAcceptanceUniqueNodeBudgetAfterDedup(t *testing.T) {
	for _, scenario := range []string{"256-with-duplicates", "257-unique", "unknown", "cycle"} {
		t.Run(scenario, func(t *testing.T) {
			count := 256
			if scenario == "257-unique" {
				count++
			}
			graph, names := artifactGraphChain(count-1, func(int) string { return "a" })
			graph[names[0]] = names[1:]
			for _, name := range names[1:] {
				graph[name] = nil
				if name != names[len(names)-1] {
					graph[name] = []string{names[len(names)-1]}
				}
			}
			if scenario == "cycle" {
				graph[names[len(names)-1]] = []string{names[1]}
			}
			resolver := artifactGraphFixture(t, graph)
			store, err := resolver.Roots.StoreFor("a")
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "unknown" {
				if err := os.Remove(filepath.Join(store.Root, ".pose/specs/n255.md")); err != nil {
					t.Fatal(err)
				}
			}
			federatedTestWrite(t, store.Root, ".pose/roadmaps/budget.md", "---\nslug: budget\nstatus: active\nconsumes: spec:n0, "+names[len(names)-1]+"\n---\n")
			federatedTestProject(t, store.Root, "a")
			report, err := AcceptanceFor(store).FederatedRoadmapAcceptance("a", "budget", resolver)
			if err != nil {
				t.Fatal(err)
			}
			blockers := strings.Join(report.Blockers, "\n")
			if len(report.Manifest.Dependencies) != 256 {
				t.Fatalf("dependencies = %d, want 256", len(report.Manifest.Dependencies))
			}
			switch scenario {
			case "256-with-duplicates":
				if !report.Ready || !report.Manifest.Ready || len(report.Blockers) != 0 {
					t.Fatalf("256 unique nodes with duplicate queue tail refused: %v", report.Blockers)
				}
				for _, dep := range report.Manifest.Dependencies {
					if dep.Identity.Slug == "n255" && strings.Join(dep.Relationships, ",") != "outcome-consumption,prerequisite" {
						t.Fatalf("duplicate dependency relationship = %+v", dep)
					}
				}
			case "257-unique":
				if report.Ready || !strings.Contains(blockers, "resolution-limit") {
					t.Fatalf("257 unique nodes did not fail closed: %+v", report)
				}
			case "unknown", "cycle":
				want := "unknown-spec"
				if scenario == "cycle" {
					want = "dependency-cycle"
				}
				if report.Ready || report.Manifest.Ready || !strings.Contains(blockers, want) || strings.Contains(blockers, "resolution-limit") {
					t.Fatalf("expected %s without spurious node overflow: %v", want, report.Blockers)
				}
			}
		})
	}
}

func TestFederatedOwnershipUnavailableProjects(t *testing.T) {
	fail := func() ([]Roadmap, error) { return nil, errors.New("unavailable") }
	projects := map[string]ownershipSource{
		"peer":        {list: fail},
		"coordinator": {list: fail},
		"empty":       {list: func() ([]Roadmap, error) { return nil, nil }},
	}
	got := federatedOwnershipConflicts(projects, ArtifactResolver{})
	if len(got) != 2 || got[0] != "federated-ownership-unavailable:coordinator" || got[1] != "federated-ownership-unavailable:peer" {
		t.Fatalf("blockers = %v", got)
	}
}
