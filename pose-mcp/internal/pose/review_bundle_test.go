package pose

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func reviewBundleFixture(t *testing.T) (string, ProjectRead) {
	t.Helper()
	root, store := componentReviewFixture(t)
	writeReviewFixture(t, root, "api/server.go", "package api\n\nfunc Ready() bool { return true }\n")
	writeReviewFixture(t, root, ".pose/specs/backend/spec.md", `---
slug: backend
status: in-progress
created_at: 2026-08-13
components: api
delivers: contract:backend-api
---

# Spec: backend

## 1. Intent

### Goal
Ship a stable backend contract.

## 2. Requirements

- R1: The backend shall remain compatible.

## 3. Technical Plan

### Artifacts
- modified: api/server.go

### Delivery targets
- contract:backend-api module:api profile:api-contract entrypoint:api/server.go

### Technical risks
No additional runtime dependency.

## 4. Tasks
- [ ] Implement incrementally.

## 5. Decisions
Use typed errors.

## 6. Validation
### Execution log
Not run yet.

## 7. Final Report
Pending.
`)
	graph := DeliveryIntegrityGraph{
		SchemaVersion:    1,
		ProvenanceDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		ChangeSets: []ChangeSet{{
			ID: "cs-backend", Spec: "backend", Selector: "range:base..head",
			Base: "base", Head: "head", ResolvedBase: "base-resolved", ResolvedHead: "head-resolved",
			Paths:      []ObservedPath{{Action: "modified", Path: "api/server.go"}},
			DiffDigest: "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		}},
		Deliveries: []DeliveryTarget{{Spec: "backend", Ref: "contract:backend-api", Kind: "contract", ID: "backend-api", Module: "api", Profile: "api-contract", Entrypoint: "api/server.go"}},
		ValidationResults: []DeliveryValidationResult{
			{ID: "validate-backend", Module: "api", Check: "go-test", EvidenceClass: "integration", Severity: "required", Outcome: "pass", GitHead: "head-resolved", ProvenanceDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			// The plan's `backend-observability` and `correctness` criteria ask
			// for class `test`. Without a result that emits it the fixture is a
			// repository whose own plan cannot be satisfied, and every
			// attestation built on it can only cite evidence that is not there.
			{ID: "unit-backend", Module: "api", Check: "go-unit", EvidenceClass: "unit", Severity: "required", Outcome: "pass", GitHead: "head-resolved", ProvenanceDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		},
		Reverse: map[string][]string{"api/server.go": {"backend"}}, Nodes: []DeliveryIntegrityNode{}, Edges: []DeliveryIntegrityEdge{}, Claims: []ArtifactClaim{}, Findings: []DeliveryIntegrityFinding{},
	}
	raw, err := json.MarshalIndent(graph, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	return root, store
}

// approvedBundleAttestation builds the attestation a reviewer who did the work
// would record: every criterion cites evidence the bundle actually seals, of a
// class the criterion asks for. It used to cite a fixed `integration:bundle-test`
// that appeared in no bundle, so the whole suite proved only that a signature
// was well-formed — never that it was supported.
func approvedBundleAttestation(bundle ReviewBundle, reviewer string) ReviewAttestation {
	sealed := []string{}
	byClass := map[string][]string{}
	for _, ev := range bundle.Payload.Evidence {
		ref := ev.EvidenceClass + ":" + ev.ID
		sealed = append(sealed, ref)
		byClass[ev.EvidenceClass] = append(byClass[ev.EvidenceClass], ref)
	}
	pick := func(classes []string) string {
		for _, class := range classes {
			if refs := byClass[class]; len(refs) > 0 {
				return refs[0]
			}
		}
		if len(classes) == 0 && len(sealed) > 0 {
			return sealed[0]
		}
		return ""
	}
	criteria := []ReviewCriterion{}
	for _, criterion := range bundle.Payload.Plan.Criteria {
		if !criterion.Required {
			continue
		}
		if evidence := pick(criterion.EvidenceClasses); evidence != "" {
			disposition := ReviewCriterion{ID: criterion.ID, Disposition: "passed", Evidence: evidence}
			// A judged criterion passes on a conclusion. The fixture states one
			// so that every test using this helper exercises a complete
			// attestation under the explicit-judgment contract, rather than the
			// shape the contract exists to refuse.
			if ReviewCriterionKind(criterion) == ReviewCriterionKindJudgment {
				disposition.Rationale = "the fixture reviewer examined the sealed subject and found nothing to raise"
			}
			criteria = append(criteria, disposition)
			continue
		}
		criteria = append(criteria, ReviewCriterion{ID: criterion.ID, Disposition: "not-applicable", Rationale: "the fixture seals no evidence of a class this criterion asks for"})
	}
	tools := []ReviewToolDisposition{}
	for _, tool := range bundle.Payload.Plan.Tools {
		disposition := ReviewToolDisposition{ID: tool.ID, Component: tool.Component}
		if containsFold(tool.Preconditions, "review-complete") {
			disposition.Disposition, disposition.Rationale = "deferred", "post-review gate"
		} else if tool.Requiredness == "recommended" {
			disposition.Disposition, disposition.Rationale = "not-used", "not needed for fixture"
		} else if ev := pick(tool.EvidenceClasses); ev != "" {
			disposition.Disposition, disposition.Evidence = "passed", ev
		} else if len(tool.EvidenceClasses) == 0 {
			// A tool that declares no class is supported by having run, which
			// naming it records. This used to cite `integration:bundle-test`,
			// which appeared in no bundle — the same fabrication the criteria
			// half of this helper carried.
			disposition.Disposition, disposition.Evidence = "passed", "check:"+tool.ID
		} else {
			disposition.Disposition, disposition.Rationale = "not-used", "the fixture seals no evidence of a class this tool reports"
		}
		tools = append(tools, disposition)
	}
	return ReviewAttestation{BundleID: bundle.BundleID, Reviewer: reviewer, Decision: "approved", Criteria: criteria, Tools: tools, EvidenceRefs: sealed, Findings: []ReviewFinding{}}
}

func TestReviewBundleCanonicalAndDigestStable(t *testing.T) {
	_, store := reviewBundleFixture(t)
	first, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	second, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(first.Payload)
	b, _ := json.Marshal(second.Payload)
	if string(a) != string(b) || first.BundleDigest != second.BundleDigest || first.BundleID != second.BundleID {
		t.Fatalf("bundle is not stable:\n%s\n%s", a, b)
	}
	if len(first.Blockers) != 0 {
		t.Fatalf("unexpected blockers: %v", first.Blockers)
	}
}

func TestReviewBundleVerifiesSyntheticMergeByPatchAndTree(t *testing.T) {
	_, store := reviewBundleFixture(t)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Payload.Subject.Head != "head-resolved" {
		t.Fatalf("advisory head = %q, want deliberately non-fetchable fixture ref", bundle.Payload.Subject.Head)
	}
	if bundle.Payload.Subject.PatchDigest == "" || bundle.Payload.Subject.TreeDigest == "" {
		t.Fatalf("synthetic subject lacks stable identities: %+v", bundle.Payload.Subject)
	}
	loaded, err := Evidence(store).LoadReviewBundle(bundle.BundleID)
	if err != nil {
		t.Fatalf("sealed synthetic subject did not verify without provider ref: %v", err)
	}
	if loaded.BundleDigest != bundle.BundleDigest || loaded.Payload.Subject.PatchDigest != bundle.Payload.Subject.PatchDigest || loaded.Payload.Subject.TreeDigest != bundle.Payload.Subject.TreeDigest {
		t.Fatalf("synthetic subject identities changed after verification: sealed=%+v loaded=%+v", bundle.Payload.Subject, loaded.Payload.Subject)
	}
}

func TestReviewBundleSemanticProjectionAndDerivedChangesDoNotStale(t *testing.T) {
	root, store := reviewBundleFixture(t)
	before, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".pose/specs/backend/spec.md")
	raw, _ := os.ReadFile(path)
	derived := strings.Replace(string(raw), "Not run yet.", "Tests passed at 12:00.", 1)
	derived = strings.Replace(derived, "Pending.", "Delivered.", 1)
	derived = strings.Replace(derived, "status: in-progress", "status: done", 1)
	if err := os.WriteFile(path, []byte(derived), 0o644); err != nil {
		t.Fatal(err)
	}
	afterDerived, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if before.BundleDigest != afterDerived.BundleDigest {
		t.Fatalf("derived closeout content changed bundle: %s != %s", before.BundleDigest, afterDerived.BundleDigest)
	}
	semantic := strings.Replace(derived, "remain compatible", "return typed stable errors", 1)
	if err := os.WriteFile(path, []byte(semantic), 0o644); err != nil {
		t.Fatal(err)
	}
	afterSemantic, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if before.BundleDigest == afterSemantic.BundleDigest {
		t.Fatal("semantic requirement change did not supersede bundle")
	}
}

func TestReviewBundleDerivedOnlyChangeSetDoesNotStale(t *testing.T) {
	root, store := reviewBundleFixture(t)
	before, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	graph.ChangeSets[0].ID = "cs-backend-with-closeout"
	graph.ChangeSets[0].ResolvedHead = "head-after-closeout"
	graph.ChangeSets[0].DiffDigest = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths,
		ObservedPath{Action: "created", Path: ".pose/review-attestations/rva-derived.json"},
		ObservedPath{Action: "modified", Path: ".pose/specs/backend/spec.md"},
		ObservedPath{Action: "modified", Path: ".pose/state/project-state.md"},
	)
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	after, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if before.BundleDigest != after.BundleDigest {
		t.Fatalf("derived-only change-set update changed bundle: %s != %s", before.BundleDigest, after.BundleDigest)
	}
	if len(after.ExcludedInputs) < len(before.ExcludedInputs)+2 {
		t.Fatalf("derived paths were not explained: %+v", after.ExcludedInputs)
	}
}

func TestReviewBundleSealIsAtomicIdempotentAndDetectsSubjectChange(t *testing.T) {
	root, store := reviewBundleFixture(t)
	now := time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC)
	first, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Sealer(store).SealReviewBundle("spec:backend", now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if first.BundleID != second.BundleID || first.SealedAt != second.SealedAt {
		t.Fatalf("seal replay created a different artifact: first=%+v second=%+v", first, second)
	}
	if err := os.WriteFile(filepath.Join(root, "api/server.go"), []byte("package api\n\nfunc Ready() bool { return false }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if changed.BundleID == first.BundleID {
		t.Fatal("implementation content change did not create a new bundle identity")
	}
	verification, err := Verification(store).VerifyReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if verification.State != "superseded" || verification.Delta == nil || len(verification.Delta.ChangedPaths) == 0 {
		t.Fatalf("missing supersession delta: %+v", verification)
	}
}

func TestReviewAttestationDoesNotMutateBundleAndConverges(t *testing.T) {
	root, store := reviewBundleFixture(t)
	federatedTestGit(t, root, "init", "-q")
	federatedTestGit(t, root, "add", "-A")
	federatedTestGit(t, root, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "review subject")
	policyPath := filepath.Join(root, ".pose/policy/review.json")
	policyRaw, _ := os.ReadFile(policyPath)
	policy := strings.Replace(string(policyRaw), `"component_aware": true,`, `"component_aware": true,
  "review_bundles": true,
  "review_bundles_adopted_at": "2026-08-13",`, 1)
	if err := os.WriteFile(policyPath, []byte(policy), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.Root, filepath.FromSlash(bundle.Path))
	before, _ := os.ReadFile(path)
	att, err := Attestations(store).RecordReviewAttestation(approvedBundleAttestation(bundle, "agent:test-review"), now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if att.BundleDigest != bundle.BundleDigest {
		t.Fatal("attestation did not bind exact bundle")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("recording attestation mutated sealed bundle bytes")
	}
	verification, err := Verification(store).VerifyReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if !verification.Fresh || !verification.Approved || verification.State != "ready-to-close" || len(verification.Blockers) != 0 {
		t.Fatalf("bundle did not converge: %+v", verification)
	}
	bindCurrentReviewFixture(t, store)
	evaluation, err := ReviewChecks(store).ReviewCheck("spec:backend")
	if err != nil || !evaluation.Fresh || !evaluation.Approved || evaluation.BundleID != bundle.BundleID || evaluation.AttestationID != att.AttestationID {
		var readView any
		if evaluation.ReadView != nil {
			readView = *evaluation.ReadView
		}
		t.Fatalf("review check did not consume bundle attestation: eval=%+v read_view=%+v err=%v", evaluation, readView, err)
	}
}

type mutateReviewPolicyAfterReadFiles struct {
	Files
	path        string
	replacement []byte
	mutated     bool
}

func (f *mutateReviewPolicyAfterReadFiles) Open(path string) (fs.File, error) {
	file, err := f.Files.Open(path)
	if err != nil || filepath.Clean(path) != f.path || f.mutated {
		return file, err
	}
	return mutateReviewPolicyOnEOF{File: file, owner: f, path: path}, nil
}

type mutateReviewPolicyOnEOF struct {
	fs.File
	owner *mutateReviewPolicyAfterReadFiles
	path  string
}

func (f mutateReviewPolicyOnEOF) Read(data []byte) (int, error) {
	n, err := f.File.Read(data)
	if errors.Is(err, io.EOF) && !f.owner.mutated {
		f.owner.mutated = true
		if writeErr := os.WriteFile(f.path, f.owner.replacement, 0o644); writeErr != nil {
			return n, writeErr
		}
	}
	return n, err
}

func TestReviewCheckWithholdsFreshApprovalWhenReadViewChanges(t *testing.T) {
	root, _ := reviewBundleFixture(t)
	policyPath := filepath.Join(root, ".pose", "policy", "review.json")
	policyRaw, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	changedPolicy := strings.Replace(string(policyRaw), `"enabled": true`, `"enabled": false`, 1)
	files := &mutateReviewPolicyAfterReadFiles{Files: NativeFiles(), path: filepath.Clean(policyPath), replacement: []byte(changedPolicy)}
	eval, err := ReviewChecks(ProjectRead{Root: root, FS: files}).ReviewCheck("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if !files.mutated || eval.PolicyEnabled || eval.Required || eval.ReadView == nil || eval.ReadView.Freshness != ReadViewFreshnessUnknown || eval.Fresh || eval.Approved {
		t.Fatalf("a policy change during review evaluation kept a fresh approval: mutated=%t eval=%+v", files.mutated, eval)
	}
	if !strings.Contains(strings.Join(append(eval.Blockers, eval.Warnings...), " "), "governance read view is unknown") {
		t.Fatalf("review did not disclose the unknown input closure: blockers=%+v warnings=%+v", eval.Blockers, eval.Warnings)
	}
}

func TestGovernanceWriteGuardReviewAttestationReturnsCommittedUnsyncedRecord(t *testing.T) {
	root, store := reviewBundleFixture(t)
	policyPath := filepath.Join(root, ".pose", "policy", "review.json")
	policyRaw, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	policy := strings.Replace(string(policyRaw), `"component_aware": true,`, `"component_aware": true,
  "review_bundles": true,
  "review_bundles_adopted_at": "2026-08-13",`, 1)
	if err := os.WriteFile(policyPath, []byte(policy), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	att := approvedBundleAttestation(bundle, "agent:unsynced-review")
	att.Decision = "changes-requested"
	candidate, err := completeReviewAttestation(bundle, att, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".pose", "review-attestations", candidate.AttestationID+".json")
	poseSyncFailure := errors.New("injected directory sync failure")
	PublishSyncHook = func(kind, publishedPath string) error {
		if kind == "dir" && publishedPath == path {
			return poseSyncFailure
		}
		return nil
	}
	t.Cleanup(func() { PublishSyncHook = nil })
	recorded, err := Attestations(store).RecordReviewAttestation(att, now.Add(time.Minute))
	var durability *PublishDurabilityError
	if !errors.As(err, &durability) || !errors.Is(err, ErrPublishUnsynced) || durability.Path != path {
		t.Fatalf("attestation publication error = %v, want committed unsynced record", err)
	}
	if recorded.AttestationID != candidate.AttestationID {
		t.Fatalf("committed attestation identity was discarded: got %+v want %s", recorded, candidate.AttestationID)
	}
	loaded, err := Evidence(store).LoadReviewAttestation(recorded.AttestationID)
	if err != nil || loaded.BundleDigest != bundle.BundleDigest {
		t.Fatalf("published attestation is not readable after durability error: %+v %v", loaded, err)
	}
}

func TestReviewAttestationCriterionReuseRequiresExactUnchangedContract(t *testing.T) {
	root, store := reviewBundleFixture(t)
	policyPath := filepath.Join(root, ".pose/policy/review.json")
	policyRaw, _ := os.ReadFile(policyPath)
	policy := strings.Replace(string(policyRaw), `"component_aware": true,`, `"component_aware": true,
  "allow_criterion_reuse": true,`, 1)
	if err := os.WriteFile(policyPath, []byte(policy), 0o644); err != nil {
		t.Fatal(err)
	}
	profilePath := filepath.Join(root, ".pose/review-profiles/spec-closeout.json")
	profileRaw, _ := os.ReadFile(profilePath)
	profile := strings.Replace(string(profileRaw), `"criteria":[`, `"criteria":[{"id":"documentation","description":"Docs stay aligned.","rules":["documentation-style"]},`, 1)
	if err := os.WriteFile(profilePath, []byte(profile), 0o644); err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, root, ".pose/rules/documentation-style.md", "# Documentation Style\n")
	now := time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC)
	first, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	prior, err := Attestations(store).RecordReviewAttestation(approvedBundleAttestation(first, "agent:first-review"), now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "api/server.go"), []byte("package api\n\nfunc Ready() bool { return false }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := Sealer(store).SealReviewBundle("spec:backend", now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	criterion := second.Payload.Plan.Criteria[0]
	priorCriterion := first.Payload.Plan.Criteria[0]
	for i, candidate := range second.Payload.Plan.Criteria {
		if !reviewCriterionSubjectSensitive(candidate) {
			criterion = candidate
			priorCriterion = first.Payload.Plan.Criteria[i]
			break
		}
	}
	if reviewCriterionSubjectSensitive(criterion) {
		t.Fatalf("fixture has no reusable criterion: %+v", second.Payload.Plan.Criteria)
	}
	attestation := approvedBundleAttestation(second, "agent:targeted-review")
	attestation.BundleDigest = second.BundleDigest
	attestation.AttestedAt = now.Add(3 * time.Minute).Format(time.RFC3339)
	if reviewCriterionInputDigest(first, priorCriterion) != reviewCriterionInputDigest(second, criterion) {
		t.Fatalf("criterion %s slice unexpectedly changed: first=%s second=%s", criterion.ID, reviewCriterionInputDigest(first, priorCriterion), reviewCriterionInputDigest(second, criterion))
	}
	attestation.ReusedFrom = []ReviewAttestationReuse{{Criterion: criterion.ID, FromAttestation: prior.AttestationID, InputDigest: reviewCriterionInputDigest(second, criterion)}}
	if blockers := validateBundleAttestation(attestationChecksFor(store).validateBundleAttestationWith, second, attestation); len(blockers) != 0 {
		t.Fatalf("exact unchanged criterion reuse rejected: %v", blockers)
	}
	attestation.ReusedFrom[0].InputDigest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if blockers := validateBundleAttestation(attestationChecksFor(store).validateBundleAttestationWith, second, attestation); !strings.Contains(strings.Join(blockers, " "), "input digest changed") {
		t.Fatalf("changed criterion reuse accepted: %v", blockers)
	}
}

func TestReviewAttestationCriterionReuseRejectsChangedSubjectSlice(t *testing.T) {
	_, store := reviewBundleFixture(t)
	root := store.Root
	policyPath := filepath.Join(root, ".pose/policy/review.json")
	policyRaw, _ := os.ReadFile(policyPath)
	policy := strings.Replace(string(policyRaw), `"component_aware": true,`, `"component_aware": true,
  "allow_criterion_reuse": true,`, 1)
	if err := os.WriteFile(policyPath, []byte(policy), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC)
	first, _ := Sealer(store).SealReviewBundle("spec:backend", now)
	prior, _ := Attestations(store).RecordReviewAttestation(approvedBundleAttestation(first, "agent:first-review"), now.Add(time.Minute))
	if err := os.WriteFile(filepath.Join(root, "api/server.go"), []byte("package api\n\nfunc Ready() bool { return false }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, _ := Sealer(store).SealReviewBundle("spec:backend", now.Add(2*time.Minute))
	criterion := second.Payload.Plan.Criteria[0]
	priorCriterion := first.Payload.Plan.Criteria[0]
	for i, candidate := range second.Payload.Plan.Criteria {
		if candidate.ID == "backend-concurrency" {
			criterion = candidate
			priorCriterion = first.Payload.Plan.Criteria[i]
			break
		}
	}
	att := approvedBundleAttestation(second, "agent:targeted-review")
	att.AttestedAt = now.Add(3 * time.Minute).Format(time.RFC3339)
	att.ReusedFrom = []ReviewAttestationReuse{{Criterion: criterion.ID, FromAttestation: prior.AttestationID, InputDigest: reviewCriterionInputDigest(first, priorCriterion)}}
	if blockers := validateBundleAttestation(attestationChecksFor(store).validateBundleAttestationWith, second, att); !strings.Contains(strings.Join(blockers, " "), "input digest changed") {
		t.Fatalf("changed subject slice was reused: %v", blockers)
	}
}

func TestReviewAttestationSealIsIdempotentAndRejectsIdentityCollision(t *testing.T) {
	_, store := reviewBundleFixture(t)
	now := time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	first, err := Attestations(store).RecordReviewAttestation(approvedBundleAttestation(bundle, "agent:review"), now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	replay := approvedBundleAttestation(bundle, "agent:review")
	replay.AttestedAt = first.AttestedAt
	second, err := Attestations(store).RecordReviewAttestation(replay, now.Add(2*time.Minute))
	if err != nil || second.AttestationID != first.AttestationID {
		t.Fatalf("identical replay did not reuse attestation: att=%+v err=%v", second, err)
	}
	conflict := replay
	conflict.AttestationID = first.AttestationID
	conflict.EvidenceRefs = []string{"integration:different"}
	if _, err := Attestations(store).RecordReviewAttestation(conflict, now.Add(2*time.Minute)); err == nil || (!strings.Contains(err.Error(), "identity collision") && !strings.Contains(err.Error(), "content digest")) {
		t.Fatalf("conflicting immutable replay was accepted: %v", err)
	}
}

func TestReviewBundleRejectsUnclassifiedSubjectPath(t *testing.T) {
	root, store := reviewBundleFixture(t)
	writeReviewFixture(t, root, "mystery.data", "opaque")
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths, ObservedPath{Action: "created", Path: "mystery.data"})
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(bundle.Blockers, " "), "unclassified review subject path mystery.data") {
		t.Fatalf("unknown path did not fail closed: %+v", bundle.Blockers)
	}
	if _, err := Sealer(store).SealReviewBundle("spec:backend", time.Now()); err == nil {
		t.Fatal("unclassified subject was sealable")
	}
}

func TestReviewBundleSealsRootEnvExampleAsGovernance(t *testing.T) {
	root, store := reviewBundleFixture(t)
	content := []byte("SERVICE_URL=https://example.test\nAPI_KEY=replace-me\n")
	writeReviewFixture(t, root, ".env.example", string(content))
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths, ObservedPath{Action: "modified", Path: ".env.example"})
	raw, err := json.Marshal(graph)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("root .env.example blocked sealing: %v", err)
	}
	for _, entry := range bundle.Payload.Subject.Entries {
		if entry.Path == ".env.example" {
			if entry.Class != "governance" || entry.Digest != digestBytes(content) {
				t.Fatalf("root .env.example was not sealed with its bytes: %+v", entry)
			}
			return
		}
	}
	t.Fatal("root .env.example missing from sealed subject")
}

func TestReviewBundleSealsRootGitleaksConfigBytes(t *testing.T) {
	for _, path := range []string{".gitleaks.toml", ".gitleaksignore"} {
		t.Run(path, func(t *testing.T) {
			root, store := reviewBundleFixture(t)
			content := []byte("[extend]\nuseDefault = true\n")
			writeReviewFixture(t, root, path, string(content))
			graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
			if err != nil {
				t.Fatal(err)
			}
			graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths, ObservedPath{Action: "modified", Path: path})
			raw, _ := json.Marshal(graph)
			writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
			bundle, err := Sealer(store).SealReviewBundle("spec:backend", time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC))
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range bundle.Payload.Subject.Entries {
				if entry.Path == path && entry.Class == "governance" && entry.Digest == digestBytes(content) {
					return
				}
			}
			t.Fatal("security config bytes missing from sealed subject")
		})
	}
}

func TestReviewBundleDoesNotGeneralizeGitleaksClassification(t *testing.T) {
	for _, path := range []string{"nested/.gitleaks.toml", "nested/.gitleaksignore", ".unknownignore", "unknown.toml", ".env"} {
		if class, include := reviewBundlePathClass(2, path, ScopeRef{Kind: "spec", Slug: "backend"}, nil); class != "" || include {
			t.Errorf("unexpected classification for %s: %s", path, class)
		}
	}
}

func TestReviewBundleDoesNotGeneralizeEnvExampleClassification(t *testing.T) {
	for _, path := range []string{".env", "nested/.env.example"} {
		if class, include := reviewBundlePathClass(2, path, ScopeRef{Kind: "spec", Slug: "backend"}, nil); class != "" || include {
			t.Errorf("%s classified as %q, include=%v", path, class, include)
		}
	}
}

func TestReviewBundleClassifiesSubmodulePath(t *testing.T) {
	root, store := reviewBundleFixture(t)
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "fixture@example.test"},
		{"config", "user.name", "fixture"},
		// `git commit` can spawn `gc --auto`, which keeps writing into
		// .git/objects after the test returns and races t.TempDir's cleanup:
		// `unlinkat .git/objects: directory not empty`, intermittently and only
		// under load. The assertions had already passed.
		{"config", "gc.auto", "0"},
		{"add", "-A"},
		{"commit", "-q", "-m", "fixture"},
		// A gitlink without a checked-out submodule: enough for the index to
		// record mode 160000, and no network.
		{"update-index", "--add", "--cacheinfo", "160000,0000000000000000000000000000000000000001,vendor/dep"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths, ObservedPath{Action: "modified", Path: "vendor/dep"})
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(bundle.Blockers, " "), "unclassified review subject path vendor/dep") {
		t.Fatalf("submodule was treated as unclassified: %+v", bundle.Blockers)
	}
	var entry ReviewBundleSubjectEntry
	for _, candidate := range bundle.Payload.Subject.Entries {
		if candidate.Path == "vendor/dep" {
			entry = candidate
		}
	}
	if entry.Class != "submodule" {
		t.Fatalf("submodule class = %q, want submodule", entry.Class)
	}
	if entry.Digest == "" {
		t.Fatal("submodule entry carries no digest")
	}
	if !strings.Contains(entry.Reason, "0000000000000000000000000000000000000001") {
		t.Fatalf("reason does not name the pinned commit: %q", entry.Reason)
	}
}

func TestReviewBundleClassifiesSubmoduleUnderAMappedComponent(t *testing.T) {
	root, store := reviewBundleFixture(t)
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "fixture@example.test"},
		{"config", "user.name", "fixture"},
		// `git commit` can spawn `gc --auto`, which keeps writing into
		// .git/objects after the test returns and races t.TempDir's cleanup:
		// `unlinkat .git/objects: directory not empty`, intermittently and only
		// under load. The assertions had already passed.
		{"config", "gc.auto", "0"},
		{"add", "-A"},
		{"commit", "-q", "-m", "fixture"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	// A real nested repository, so the gitlink is genuine and the working tree
	// is clean — `update-index --cacheinfo` alone leaves the path added in the
	// index and absent on disk, which is not what a checked-out submodule looks
	// like. It sits under the mapped component `api`, so the path-shape rules
	// classify it before anything asks Git whether it is a gitlink.
	writeReviewFixture(t, root, "api/dep/README.md", "# dep\n")
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "fixture@example.test"},
		{"config", "user.name", "fixture"},
		// `git commit` can spawn `gc --auto`, which keeps writing into
		// .git/objects after the test returns and races t.TempDir's cleanup:
		// `unlinkat .git/objects: directory not empty`, intermittently and only
		// under load. The assertions had already passed.
		{"config", "gc.auto", "0"},
		{"add", "-A"},
		{"commit", "-q", "-m", "dep"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", filepath.Join(root, "api", "dep")}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git dep %v: %v: %s", args, err, out)
		}
	}
	for _, args := range [][]string{{"add", "api/dep"}, {"commit", "-q", "-m", "vendor dep"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths, ObservedPath{Action: "modified", Path: "api/dep"})
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if joined := strings.Join(bundle.Blockers, " "); strings.Contains(joined, "api/dep") {
		t.Fatalf("submodule under a mapped component blocked the bundle: %s", joined)
	}
	var entry ReviewBundleSubjectEntry
	for _, candidate := range bundle.Payload.Subject.Entries {
		if candidate.Path == "api/dep" {
			entry = candidate
		}
	}
	if entry.Class != "submodule" {
		t.Fatalf("class = %q, want submodule: a gitlink is a gitlink wherever it sits", entry.Class)
	}
	if entry.Digest == "" {
		t.Fatal("submodule entry carries no digest")
	}
}

func TestReviewBundleDoesNotBlockOnAnUnclassifiedRemoval(t *testing.T) {
	root, store := reviewBundleFixture(t)
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	// A root-level dotfile the shape rules do not recognise. As a creation it
	// blocks, and should; as a removal there is nothing left to read and the
	// deletion is the reviewable fact.
	graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths, ObservedPath{Action: "removed", Path: ".agent-sync-cache.json"})
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if joined := strings.Join(bundle.Blockers, " "); strings.Contains(joined, ".agent-sync-cache.json") {
		t.Fatalf("an unclassified removal blocked the bundle: %s", joined)
	}
	var entry ReviewBundleSubjectEntry
	for _, candidate := range bundle.Payload.Subject.Entries {
		if candidate.Path == ".agent-sync-cache.json" {
			entry = candidate
		}
	}
	if entry.Class != "removed" {
		t.Fatalf("class = %q, want removed", entry.Class)
	}
	if entry.Digest != "" {
		t.Fatalf("a removal carries a digest: %q", entry.Digest)
	}
}

func TestReviewBundleStillBlocksOnAnUnclassifiedCreation(t *testing.T) {
	root, store := reviewBundleFixture(t)
	writeReviewFixture(t, root, ".agent-sync-cache.json", "{}")
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths, ObservedPath{Action: "created", Path: ".agent-sync-cache.json"})
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(bundle.Blockers, " "), "unclassified review subject path .agent-sync-cache.json") {
		t.Fatalf("an unclassified creation stopped failing closed: %+v", bundle.Blockers)
	}
}

func TestReviewBundleClassifiesRootReleaseFiles(t *testing.T) {
	root, store := reviewBundleFixture(t)
	writeReviewFixture(t, root, "README.md", "# root readme\n")
	writeReviewFixture(t, root, "compatibility.json", `{"engine_version":"1.2.1"}`)
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths,
		ObservedPath{Action: "modified", Path: "README.md"},
		ObservedPath{Action: "modified", Path: "compatibility.json"},
	)
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(bundle.Blockers, " "), "unclassified review subject path") {
		t.Fatalf("known root release files were treated as unclassified: %+v", bundle.Blockers)
	}
	classes := map[string]string{}
	for _, entry := range bundle.Payload.Subject.Entries {
		classes[entry.Path] = entry.Class
	}
	if classes["README.md"] != "documentation" {
		t.Fatalf("README.md classified as %q, want documentation", classes["README.md"])
	}
	if classes["compatibility.json"] != "governance" {
		t.Fatalf("compatibility.json classified as %q, want governance", classes["compatibility.json"])
	}
}

func TestReviewBundleClassifiesRootManifestsAndProjectFiles(t *testing.T) {
	root, store := reviewBundleFixture(t)
	writeReviewFixture(t, root, "go.mod", "module example.com/test\n\ngo 1.22\n")
	writeReviewFixture(t, root, ".mcp.json", `{"mcpServers":{}}`)
	writeReviewFixture(t, root, "PROJECT.md", "# Project Overview\n")
	writeReviewFixture(t, root, "package.json", `{"name": "test"}`)
	writeReviewFixture(t, root, "Cargo.toml", `[package]
name = "test"
version = "0.1.0"
`)
	writeReviewFixture(t, root, ".gitignore", "*.o\n")
	writeReviewFixture(t, root, "cmd/main.go", "package main\nfunc main() {}\n")

	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths,
		ObservedPath{Action: "modified", Path: "go.mod"},
		ObservedPath{Action: "created", Path: ".mcp.json"},
		ObservedPath{Action: "created", Path: "PROJECT.md"},
		ObservedPath{Action: "created", Path: "package.json"},
		ObservedPath{Action: "created", Path: "Cargo.toml"},
		ObservedPath{Action: "created", Path: ".gitignore"},
		ObservedPath{Action: "created", Path: "cmd/main.go"},
	)
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(bundle.Blockers, " "), "unclassified review subject path") {
		t.Fatalf("root manifests and project files were treated as unclassified: %+v", bundle.Blockers)
	}
	classes := map[string]string{}
	for _, entry := range bundle.Payload.Subject.Entries {
		classes[entry.Path] = entry.Class
	}
	if classes["go.mod"] != "governance" {
		t.Fatalf("go.mod classified as %q, want governance", classes["go.mod"])
	}
	if classes[".mcp.json"] != "governance" {
		t.Fatalf(".mcp.json classified as %q, want governance", classes[".mcp.json"])
	}
	if classes["PROJECT.md"] != "documentation" {
		t.Fatalf("PROJECT.md classified as %q, want documentation", classes["PROJECT.md"])
	}
	if classes["package.json"] != "governance" {
		t.Fatalf("package.json classified as %q, want governance", classes["package.json"])
	}
	if classes["Cargo.toml"] != "governance" {
		t.Fatalf("Cargo.toml classified as %q, want governance", classes["Cargo.toml"])
	}
	if classes[".gitignore"] != "governance" {
		t.Fatalf(".gitignore classified as %q, want governance", classes[".gitignore"])
	}
	if classes["cmd/main.go"] != "implementation" {
		t.Fatalf("cmd/main.go classified as %q, want implementation", classes["cmd/main.go"])
	}
}

func TestReviewValidationPreconditionForComponentWithoutTarget(t *testing.T) {
	_, store := componentReviewFixture(t)
	scope, err := ParseScopeRef("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := ReviewPlans(store).ReviewPlan("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if !reviewScopeRequiresValidationEvidence(scope, ReviewBundlePlan{Components: plan.Components}, DeliveryIntegrityGraph{}) {
		t.Fatal("implementation component must still require validation evidence")
	}
	bundle := ReviewBundle{
		BundleID: "rvb-test", BundleDigest: "sha256:test",
		Payload: ReviewBundlePayload{
			Scope: ReviewBundleScope{Ref: "spec:backend", Kind: "spec", Slug: "backend", Components: []string{"api"}},
			Plan:  ReviewBundlePlan{Components: plan.Components, Tools: []ReviewPlanTool{{ID: "validate", Requiredness: "required", Preconditions: []string{"delivery-target-declared"}}}},
		},
	}
	att := ReviewAttestation{
		BundleID: bundle.BundleID, BundleDigest: bundle.BundleDigest,
		Reviewer: "agent:test", Decision: "approved", AttestedAt: "2026-09-25T12:00:00Z",
		Tools: []ReviewToolDisposition{{ID: "validate", Disposition: "deferred", Rationale: "no declared delivery target"}},
	}
	blockers := attestationChecksFor(store).validateBundleAttestationWith(bundle, att, true)
	if strings.Contains(strings.Join(blockers, " "), "review tool validate") {
		t.Fatalf("component without target was treated as delivery: %+v", blockers)
	}
	bundle.Payload.Scope.Deliveries = []string{"contract:backend"}
	blockers = attestationChecksFor(store).validateBundleAttestationWith(bundle, att, true)
	if !strings.Contains(strings.Join(blockers, " "), "review tool validate has invalid deferred disposition") {
		t.Fatalf("declared target allowed deferred validation: %+v", blockers)
	}
}

func TestReviewBundleMatchesRootModuleValidationEvidenceForSubdirectoryTargets(t *testing.T) {
	root, store := reviewBundleFixture(t)
	writeReviewFixture(t, root, "internal/mypkg/lib.go", "package mypkg\n")
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}

	// Change set for target spec
	graph.ChangeSets = []ChangeSet{{
		ID: "cs-sub", Spec: "backend", Selector: "range:base..head", Base: "base", Head: "head", ResolvedBase: "base", ResolvedHead: "head",
		Paths: []ObservedPath{{Action: "modified", Path: "internal/mypkg/lib.go"}},
	}}
	// Delivery target declared with subdirectory module: internal/mypkg
	graph.Deliveries = []DeliveryTarget{{
		Spec: "backend", Ref: "contract:my-contract", Kind: "contract", ID: "my-contract",
		Module: "internal/mypkg", Profile: "api-contract", Entrypoint: "internal/mypkg/lib.go",
	}}
	// Validation result emitted at root module "."
	graph.ValidationResults = []DeliveryValidationResult{{
		ID: "val-root", Module: ".", Check: "go-test", EvidenceClass: "unit", Severity: "required", Outcome: "pass",
		GitHead: "head", ProvenanceDigest: graph.ProvenanceDigest,
	}}
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))

	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Blockers) > 0 {
		t.Fatalf("expected no blockers, got: %+v", bundle.Blockers)
	}
	if len(bundle.Payload.Evidence) == 0 {
		t.Fatalf("expected root validation evidence to be attributed to spec:backend, got 0")
	}
	foundRoot := false
	for _, evidence := range bundle.Payload.Evidence {
		if evidence.ID == "val-root" {
			foundRoot = true
			break
		}
	}
	if !foundRoot {
		t.Fatalf("expected evidence val-root, got: %+v", bundle.Payload.Evidence)
	}
}

func TestListReviewBundlesScopeIsolationFromUnrelatedCorruptedBundle(t *testing.T) {
	root, store := reviewBundleFixture(t)

	// Bundle A for spec:backend (valid)
	sealedA, err := Sealer(store).SealReviewBundle("spec:backend", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	// Corrupted Bundle B for spec:unrelated (simulate hand-edit / corruption)
	corruptedJSON := `{
  "schema_version": 2,
  "bundle_id": "rvb-0000000000000000",
  "bundle_digest": "sha256:0000000000000000000000000000000000000000000000000000000000000000",
  "sealed_at": "2026-08-22T00:00:00Z",
  "payload": {
    "scope": {"ref": "spec:unrelated", "kind": "spec", "slug": "unrelated"}
  }
}`
	writeReviewFixture(t, root, ".pose/review-bundles/rvb-0000000000000000.json", corruptedJSON)

	// Listing bundles for spec:backend must succeed and return sealedA despite corrupted rvb-0000000000000000.json
	bundles, err := ReviewArchiveFor(store).ListReviewBundles("spec:backend")
	if err != nil {
		t.Fatalf("expected ListReviewBundles(spec:backend) to succeed, got: %v", err)
	}
	if len(bundles) != 1 || bundles[0].BundleID != sealedA.BundleID {
		t.Fatalf("expected 1 bundle with ID %s, got: %+v", sealedA.BundleID, bundles)
	}

	// CurrentReviewBundle for spec:backend must also succeed
	curr, err := Bundles(store).CurrentReviewBundle("spec:backend")
	if err != nil || curr == nil || curr.BundleID != sealedA.BundleID {
		t.Fatalf("expected CurrentReviewBundle to return sealedA, got: %+v, err=%v", curr, err)
	}

	// But listing for spec:unrelated must surface the corruption error
	_, errUnrelated := ReviewArchiveFor(store).ListReviewBundles("spec:unrelated")
	if errUnrelated == nil {
		t.Fatal("expected ListReviewBundles(spec:unrelated) to return error for corrupted bundle")
	}
}

// TestReviewBundleClassifiesExtensionsDirectory guards spec
// pose-domain-rule-extension-migration: extensions/ predates review-bundle
// path classification (pose-rule-kubernetes shipped 2026-08-07, before
// component_aware/review_bundles were adopted on 2026-08-13/14), so no spec
// touching it had ever exercised this path — discovered when migrating
// backend-go.md/frontend-react.md into extensions/pose-rule-*.
func TestReviewBundleClassifiesExtensionsDirectory(t *testing.T) {
	root, store := reviewBundleFixture(t)
	writeReviewFixture(t, root, "extensions/pose-rule-backend-go/extension.json", `{"id":"pose-rule-backend-go"}`)
	writeReviewFixture(t, root, "extensions/pose-rule-backend-go/files/.pose/rules/backend-go.md", "# Rule: Backend Go\n")
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths,
		ObservedPath{Action: "created", Path: "extensions/pose-rule-backend-go/extension.json"},
		ObservedPath{Action: "created", Path: "extensions/pose-rule-backend-go/files/.pose/rules/backend-go.md"},
	)
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(bundle.Blockers, " "), "unclassified review subject path") {
		t.Fatalf("extensions/ paths were treated as unclassified: %+v", bundle.Blockers)
	}
	classes := map[string]string{}
	for _, entry := range bundle.Payload.Subject.Entries {
		classes[entry.Path] = entry.Class
	}
	if classes["extensions/pose-rule-backend-go/extension.json"] != "governance" {
		t.Fatalf("extension.json classified as %q, want governance", classes["extensions/pose-rule-backend-go/extension.json"])
	}
	if classes["extensions/pose-rule-backend-go/files/.pose/rules/backend-go.md"] != "governance" {
		t.Fatalf("extension file classified as %q, want governance", classes["extensions/pose-rule-backend-go/files/.pose/rules/backend-go.md"])
	}
}

func TestReviewBundleSubjectUsesCurrentRenameAndClassifiesReleaseMetadata(t *testing.T) {
	root, store := reviewBundleFixture(t)
	writeReviewFixture(t, root, ".pose/changelogs/v1.1.0/backend.md", "released fragment\n")
	writeReviewFixture(t, root, ".pose/releases/v1.1.0/manifest.json", "{}\n")
	writeReviewFixture(t, root, ".pose/specs/sibling/spec.md", "---\nslug: sibling\nstatus: done\n---\n")
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths,
		ObservedPath{Action: "created", Path: ".pose/changelogs/unreleased/backend.md"},
	)
	graph.ChangeSets = append(graph.ChangeSets, ChangeSet{
		ID: "cs-release", Spec: "backend", ResolvedBase: "head-resolved", ResolvedHead: "release-head",
		Paths: []ObservedPath{
			{Action: "renamed", OldPath: ".pose/changelogs/unreleased/backend.md", NewPath: ".pose/changelogs/v1.1.0/backend.md"},
			{Action: "created", Path: ".pose/releases/v1.1.0/manifest.json"},
			{Action: "modified", Path: ".pose/specs/sibling/spec.md"},
		},
	})
	scope, err := ParseScopeRef("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	subject, excluded, blockers, err := bundleViewFor(store).reviewBundleSubject(scope, []ReviewPlanComponent{{Path: "api"}}, graph, nil)
	if err != nil || len(blockers) != 0 {
		t.Fatalf("release rename subject blockers=%v err=%v", blockers, err)
	}
	if len(subject.Entries) != 3 {
		t.Fatalf("subject entries=%+v, want implementation, archived fragment and manifest", subject.Entries)
	}
	excludedText := ""
	for _, input := range excluded {
		excludedText += input.Kind + ":" + input.Path + "\n"
	}
	if !strings.Contains(excludedText, "superseded-path:.pose/changelogs/unreleased/backend.md") ||
		!strings.Contains(excludedText, "semantic-scope:.pose/specs/sibling/spec.md") {
		t.Fatalf("release exclusions=%s", excludedText)
	}
}

func TestReviewBundleRejectsWorkingTreeOnlySubjectContent(t *testing.T) {
	root, store := reviewBundleFixture(t)
	runStateTestGit(t, root, "init")
	runStateTestGit(t, root, "config", "user.name", "POSE Test")
	runStateTestGit(t, root, "config", "user.email", "pose@example.invalid")
	runStateTestGit(t, root, "add", ".")
	runStateTestGit(t, root, "commit", "-m", "test: seed review fixture")
	if err := os.WriteFile(filepath.Join(root, "api/server.go"), []byte("package api\n\nfunc Ready() bool { return false }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(bundle.Blockers, " "), "working-tree-only content") {
		t.Fatalf("working-tree-only subject was sealable: blockers=%v", bundle.Blockers)
	}
}

func TestReviewBundleMilestoneSubjectIsConfinedAndChildOrderIsDeclared(t *testing.T) {
	root, store := reviewBundleFixture(t)
	writeReviewFixture(t, root, "api/unrelated.go", "package api\n")
	writeReviewFixture(t, root, ".pose/roadmaps/delivery.md", `---
slug: delivery
status: active
---

# Roadmap

## Milestone: core
- specs: backend, zeta

## Milestone: later
- specs: alpha
`)
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	graph.ChangeSets = append(graph.ChangeSets, ChangeSet{ID: "cs-unrelated", Spec: "unrelated", ResolvedBase: "base", ResolvedHead: "head", Paths: []ObservedPath{{Action: "created", Path: "api/unrelated.go"}}})
	subject, _, blockers, err := bundleViewFor(store).reviewBundleSubject(ScopeRef{Kind: "milestone", Roadmap: "delivery", Milestone: "core"}, []ReviewPlanComponent{{ID: "api", Path: "api"}}, graph, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(blockers) != 0 || len(subject.ChangeSets) != 1 || subject.ChangeSets[0] != "cs-backend" {
		t.Fatalf("milestone subject escaped declared specs: subject=%+v blockers=%v", subject, blockers)
	}
	refs, err := closeoutMembersFor(store).reviewBundleChildRefs(ScopeRef{Kind: "milestone", Roadmap: "delivery", Milestone: "core"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(refs, ",") != "spec:backend,spec:zeta" {
		t.Fatalf("child order = %v, want declaration order", refs)
	}
	refs, err = closeoutMembersFor(store).reviewBundleChildRefs(ScopeRef{Kind: "roadmap", Slug: "delivery"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(refs, ",") != "milestone:delivery/core,milestone:delivery/later" {
		t.Fatalf("milestone order = %v, want declaration order", refs)
	}
}

func TestReviewBundleDeltaIncludesChangedComponentsAndEvidenceClasses(t *testing.T) {
	_, store := reviewBundleFixture(t)
	from, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	to := from
	to.BundleID = "rvb-ffffffffffffffff"
	to.Payload.Plan.Components = append([]ReviewPlanComponent{}, from.Payload.Plan.Components...)
	to.Payload.Plan.Components[0].Owner = "@new-owner"
	to.Payload.Evidence = append([]ReviewBundleEvidence{}, from.Payload.Evidence...)
	replaced := from.Payload.Evidence[0].EvidenceClass
	to.Payload.Evidence[0].EvidenceClass = "e2e"
	delta := ReviewBundleDiff(from, to)
	wantClasses := "e2e," + replaced
	if strings.Join(delta.ChangedComponents, ",") != from.Payload.Plan.Components[0].ID {
		t.Fatalf("changed components = %v", delta.ChangedComponents)
	}
	if strings.Join(delta.ChangedEvidence, ",") != from.Payload.Evidence[0].ID || strings.Join(delta.ChangedEvidenceClasses, ",") != wantClasses {
		t.Fatalf("changed evidence = %v classes=%v, want %s", delta.ChangedEvidence, delta.ChangedEvidenceClasses, wantClasses)
	}
}

func TestReviewBundleDropsSubsumedChangeSets(t *testing.T) {
	sets := []ChangeSet{
		{ID: "cs-narrow", Commits: []string{"a"}, ResolvedHead: "a"},
		{ID: "cs-wide", Commits: []string{"a", "b"}, ResolvedHead: "b"},
		{ID: "cs-disjoint", Commits: []string{"c"}, ResolvedHead: "c"},
	}
	reduced := reduceReviewBundleChangeSets(sets)
	if len(reduced) != 2 || reduced[0].ID != "cs-wide" || reduced[1].ID != "cs-disjoint" {
		t.Fatalf("reduced change sets = %+v", reduced)
	}
}

func TestReviewBundleRejectsManagedDirectorySymlinkEscape(t *testing.T) {
	root, store := reviewBundleFixture(t)
	outside := t.TempDir()
	link := filepath.Join(root, ".pose", "review-bundles")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := Sealer(store).SealReviewBundle("spec:backend", time.Now()); err == nil || !strings.Contains(err.Error(), "refusing to follow review artifact symlink") {
		t.Fatalf("review bundle followed managed-directory symlink: %v", err)
	}
}

func TestReviewAttestationEnvelopeTrustPolicy(t *testing.T) {
	root, store := reviewBundleFixture(t)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i + 1)
	}
	privateKey := ed25519.NewKeyFromSeed(seed)
	publicKey := privateKey.Public().(ed25519.PublicKey)
	issuer := "conductor:test"
	policyPath := filepath.Join(root, ".pose/policy/review.json")
	policyRaw, _ := os.ReadFile(policyPath)
	policy := strings.Replace(string(policyRaw), `"overlay_profiles": ["frontend-review@1", "backend-review@1"]`, `"overlay_profiles": ["frontend-review@1", "backend-review@1"],
  "require_signed_attestations": true,
  "trusted_attestation_issuers": ["`+issuer+`#`+digestBytes(publicKey)+`"]`, 1)
	if err := os.WriteFile(policyPath, []byte(policy), 0o644); err != nil {
		t.Fatal(err)
	}
	attestation := ReviewAttestation{SchemaVersion: 1, BundleID: bundle.BundleID, BundleDigest: bundle.BundleDigest, Reviewer: "agent:independent-envelope", Decision: "approved", Criteria: []ReviewCriterion{}, Findings: []ReviewFinding{}, AttestedAt: "2026-08-13T12:01:00Z"}
	attestation.AttestationID = reviewAttestationID(attestation)
	raw, _ := json.Marshal(attestation)
	envelope := ReviewAttestationEnvelope{SchemaVersion: 1, Issuer: issuer, Subject: bundle.BundleID, Algorithm: "ed25519", PublicKey: base64.StdEncoding.EncodeToString(publicKey), Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, raw)), Attestation: attestation}
	verified, err := Attestations(store).VerifyReviewAttestationEnvelope(envelope)
	if err != nil || verified.BundleID != bundle.BundleID {
		t.Fatalf("valid envelope rejected: att=%+v err=%v", verified, err)
	}
	if _, err := Attestations(store).RecordReviewAttestation(attestation, time.Now()); err == nil || !strings.Contains(err.Error(), "requires a trusted signed") {
		t.Fatalf("unsigned local attestation bypassed signed policy: %v", err)
	}
	envelopeRaw, _ := json.Marshal(envelope)
	writeReviewFixture(t, root, "signed-attestation.json", string(envelopeRaw))
	// The signature is trusted, but this deliberately sparse approval is not
	// admissible: the import verifies it without apply and refuses to write it
	// (spec pose-review-approval-domain-preflight R6).
	imported, err := Attestations(store).ImportReviewAttestationEnvelope("signed-attestation.json", false)
	if err != nil || imported.AttestationID != attestation.AttestationID || imported.Envelope == nil {
		t.Fatalf("trusted signed import failed: att=%+v err=%v", imported, err)
	}
	before := poseTreeSnapshot(t, root)
	_, err = Attestations(store).ImportReviewAttestationEnvelope("signed-attestation.json", true)
	if blockers := requireApprovalRefusal(t, root, before, err); !containsSubstring(blockers, "missing required review tool disposition") {
		t.Fatalf("a sparse signed approval was admitted: %v", blockers)
	}
	persistHistoricalAttestation(t, store, imported, time.Now())
	loaded, err := Evidence(store).LoadReviewAttestation(imported.AttestationID)
	if err != nil || loaded.Envelope == nil {
		t.Fatalf("signed proof was not retained: att=%+v err=%v", loaded, err)
	}
	if blockers := validateBundleAttestation(attestationChecksFor(store).validateBundleAttestationWith, bundle, loaded); strings.Contains(strings.Join(blockers, " "), "signature") || strings.Contains(strings.Join(blockers, " "), "untrusted") {
		// Signature revalidation must not be the blocker; this deliberately sparse
		// fixture still lacks the full review criteria.
		t.Fatalf("stored signed attestation was not revalidated as expected: %v", blockers)
	}
	envelope.Signature = base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))
	if _, err := Attestations(store).VerifyReviewAttestationEnvelope(envelope); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("invalid signature accepted: %v", err)
	}
	envelope.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, raw))
	envelope.Issuer = "conductor:untrusted"
	if _, err := Attestations(store).VerifyReviewAttestationEnvelope(envelope); err == nil || !strings.Contains(err.Error(), "untrusted") {
		t.Fatalf("untrusted issuer accepted: %v", err)
	}
}

func TestReviewBundleRejectsTraversal(t *testing.T) {
	_, store := reviewBundleFixture(t)
	if _, err := Attestations(store).ImportReviewAttestationEnvelope("../outside.json", false); err == nil || !strings.Contains(err.Error(), "invalid attestation envelope path") {
		t.Fatalf("traversal was not rejected: %v", err)
	}
}

func TestReviewBundleRejectsSymlinkEscape(t *testing.T) {
	root, store := reviewBundleFixture(t)
	outside := filepath.Join(t.TempDir(), "envelope.json")
	if err := os.WriteFile(outside, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "envelope-link.json")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := Attestations(store).ImportReviewAttestationEnvelope("envelope-link.json", false); err == nil || !strings.Contains(err.Error(), "invalid attestation envelope path") {
		t.Fatalf("symlink escape was not rejected: %v", err)
	}
}

func TestReviewBundleRejectsMalformedInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bundle.json")
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"duplicate", `{"schema_version":1,"schema_version":1}`, "duplicate JSON field"},
		{"unknown", `{"schema_version":1,"unexpected":true}`, "unknown field"},
		{"trailing", `{"schema_version":1} {}`, "trailing JSON content"},
		{"control", `{"schema_version":1,"bundle_id":"rvb-0123456789ab\u000a"}`, "control character"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.raw), 0o600); err != nil {
				t.Fatal(err)
			}
			var bundle ReviewBundle
			if err := strictJSONFile(path, &bundle); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("malformed input result = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestReviewAttestationRejectsMalformedInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "attestation.json")
	raw := []byte(`{"schema_version":1,"attestation_id":"rva-0123456789abcdef","attestation_id":"rva-fedcba9876543210"}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	var attestation ReviewAttestation
	if err := strictJSONFile(path, &attestation); err == nil || !strings.Contains(err.Error(), "duplicate JSON field") {
		t.Fatalf("duplicate attestation identity was accepted: %v", err)
	}
	oversized := make([]byte, maxReviewBundleBytes+1)
	if err := os.WriteFile(path, oversized, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := strictJSONFile(path, &attestation); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversized attestation was accepted: %v", err)
	}
}

func TestAutoAttestReviewBundle(t *testing.T) {
	_, store := reviewBundleFixture(t)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", time.Date(2026, 8, 14, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	att, err := Attestations(store).AutoAttestReviewBundle(bundle.BundleID, "agent:test-subagent", true, time.Date(2026, 8, 14, 10, 5, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("AutoAttestReviewBundle failed: %v", err)
	}
	if att.Reviewer != "agent:test-subagent" || att.Decision != "approved" {
		t.Fatalf("unexpected attestation: %+v", att)
	}
	if len(att.Criteria) == 0 {
		t.Fatalf("no criteria in auto-attestation: %+v", att.Criteria)
	}
	for _, c := range att.Criteria {
		if c.Disposition != "passed" {
			t.Fatalf("criterion %s not passed: %+v", c.ID, c)
		}
	}
	verification, err := Verification(store).VerifyReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if !verification.Approved || !verification.Fresh {
		t.Fatalf("auto-attested bundle did not verify: %+v", verification)
	}
}

func TestReviewBundleComponentDiscoveryAndGovernancePaths(t *testing.T) {
	root, store := componentReviewFixture(t)

	// Create directories matching custom component roots without repo-map.json
	writeReviewFixture(t, root, "agent/runner.go", "package agent\n")
	writeReviewFixture(t, root, "conductor/orchestrator.go", "package conductor\n")
	writeReviewFixture(t, root, "docs/decisions/ADR-001-custom.md", "# ADR 001\n")
	writeReviewFixture(t, root, ".pose/roadmaps/vision.md", "---\nslug: vision\nstatus: active\n---\n# Roadmap\n")
	writeReviewFixture(t, root, ".pose/docs.json", "{\"schema_version\": 1}\n")

	writeReviewFixture(t, root, ".pose/specs/agent-feature/spec.md", `---
slug: agent-feature
status: in-progress
created_at: 2026-08-22
components: conductor, agent
delivers: capability:agent-runner
---

# Spec: agent-feature

## 1. Intent
### Goal
Enhance agent.

## 2. Requirements
- R1: Agent runner shall work.

## 3. Technical Plan
### Artifacts
- modified: agent/runner.go
- modified: conductor/orchestrator.go
- modified: docs/decisions/ADR-001-custom.md
- modified: .pose/roadmaps/vision.md
- modified: .pose/docs.json

### Delivery targets
- capability:agent-runner module:agent profile:composed-capability entrypoint:agent/runner.go

### Technical risks
None.

## 4. Tasks
- [x] Done.

## 5. Validation
### Automated
- go test ./...

### Requirement trace
- R1 [satisfied] capability:agent-runner check:delivery-integration test:TestAgent evidence:integration

## 6. Delivery Evidence
### Artifact claims
- capability:agent-runner -> agent/runner.go

## 7. Final Report
Delivered.
`)

	graph := DeliveryIntegrityGraph{
		SchemaVersion:    1,
		ProvenanceDigest: "sha256:1111111111111111111111111111111111111111111111111111111111111111",
		ChangeSets: []ChangeSet{{
			ID: "cs-agent-feature", Spec: "agent-feature", Selector: "range:base..head",
			Base: "base", Head: "head", ResolvedBase: "base-resolved", ResolvedHead: "head-resolved",
			Paths: []ObservedPath{
				{Action: "modified", Path: "agent/runner.go"},
				{Action: "modified", Path: "conductor/orchestrator.go"},
				{Action: "modified", Path: "docs/decisions/ADR-001-custom.md"},
				{Action: "modified", Path: ".pose/roadmaps/vision.md"},
				{Action: "modified", Path: ".pose/docs.json"},
			},
			DiffDigest: "sha256:2222222222222222222222222222222222222222222222222222222222222222",
		}},
		Deliveries: []DeliveryTarget{{Spec: "agent-feature", Ref: "capability:agent-runner", Kind: "capability", ID: "agent-runner", Module: "agent", Profile: "composed-capability", Entrypoint: "agent/runner.go"}},
		ValidationResults: []DeliveryValidationResult{{
			ID: "val-1", Module: "agent", Check: "delivery-integration", EvidenceClass: "integration", Severity: "required", Outcome: "pass", GitHead: "head-resolved", ProvenanceDigest: "sha256:1111111111111111111111111111111111111111111111111111111111111111",
		}},
		Reverse: map[string][]string{
			"agent/runner.go":                  {"agent-feature"},
			"conductor/orchestrator.go":        {"agent-feature"},
			"docs/decisions/ADR-001-custom.md": {"agent-feature"},
			".pose/roadmaps/vision.md":         {"agent-feature"},
			".pose/docs.json":                  {"agent-feature"},
		},
	}
	raw, err := json.MarshalIndent(graph, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))

	// Verify plan resolves the components
	plan, err := ReviewPlans(store).ReviewPlan("spec:agent-feature")
	if err != nil {
		t.Fatalf("ReviewPlan failed: %v", err)
	}
	if len(plan.Components) != 2 {
		t.Fatalf("expected 2 components resolved, got %d: %+v", len(plan.Components), plan.Components)
	}

	// Verify review bundle prepares and seals cleanly without unclassified paths
	bundle, err := Bundles(store).PrepareReviewBundle("spec:agent-feature")
	if err != nil {
		t.Fatalf("PrepareReviewBundle failed: %v", err)
	}
	if len(bundle.Blockers) > 0 {
		t.Fatalf("unexpected blockers: %+v", bundle.Blockers)
	}

	sealed, err := Sealer(store).SealReviewBundle("spec:agent-feature", time.Now().UTC())
	if err != nil {
		t.Fatalf("SealReviewBundle failed: %v", err)
	}
	if sealed.State != "sealed" {
		t.Fatalf("expected bundle state sealed, got %s", sealed.State)
	}
}

// An attestation is a claim that criteria were judged against a subject. Until
// now nothing tied the claim to the subject: `passed` could cite evidence the
// bundle never sealed, evidence of a class the criterion did not ask for, or
// nothing at all, and the attestation verified. Three closeouts in an adopting
// repository were approved that way — one against a bundle carrying zero
// evidence — and the gate reported them clean.
func TestAttestationCriterionMustCiteEvidenceTheBundleSeals(t *testing.T) {
	_, store := reviewBundleFixture(t)
	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Payload.Evidence) == 0 {
		t.Fatal("the fixture must seal evidence for this test to mean anything")
	}

	supported := approvedBundleAttestation(bundle, "agent:did-the-work")
	supported.BundleDigest = bundle.BundleDigest
	supported.AttestedAt = now.Add(time.Minute).Format(time.RFC3339)
	if blockers := validateBundleAttestation(attestationChecksFor(store).validateBundleAttestationWith, bundle, supported); len(blockers) != 0 {
		t.Fatalf("a supported attestation was rejected: %v", blockers)
	}

	for _, tc := range []struct {
		name     string
		evidence string
		want     string
	}{
		{"absent from the bundle", "integration:never-ran", "absent from the sealed bundle"},
		{"nothing at all", "", "passed with no evidence"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			att := approvedBundleAttestation(bundle, "agent:stamped")
			att.BundleDigest = bundle.BundleDigest
			att.AttestedAt = now.Add(time.Minute).Format(time.RFC3339)
			att.Criteria[0].Disposition = "passed"
			att.Criteria[0].Evidence = tc.evidence
			blockers := strings.Join(validateBundleAttestation(attestationChecksFor(store).validateBundleAttestationWith, bundle, att), " ")
			if !strings.Contains(blockers, tc.want) {
				t.Fatalf("blockers = %q, want one mentioning %q", blockers, tc.want)
			}
		})
	}
}

func TestAttestationCriterionMustCiteEvidenceOfARequiredClass(t *testing.T) {
	// The failure that let `backend-integration-impact` pass on a `go vet`
	// result: the reference was real and in the bundle, but of a class the
	// criterion did not ask for.
	_, store := reviewBundleFixture(t)
	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	var classed ReviewPlanCriterion
	for _, criterion := range bundle.Payload.Plan.Criteria {
		if criterion.Required && len(criterion.EvidenceClasses) > 0 {
			classed = criterion
			break
		}
	}
	if classed.ID == "" {
		t.Fatal("the fixture plan has no criterion demanding a class")
	}
	wrong := ""
	for _, ev := range bundle.Payload.Evidence {
		if !containsFold(classed.EvidenceClasses, ev.EvidenceClass) {
			wrong = ev.EvidenceClass + ":" + ev.ID
			break
		}
	}
	if wrong == "" {
		t.Fatalf("the fixture seals no evidence of a class %s does not ask for", classed.ID)
	}

	att := approvedBundleAttestation(bundle, "agent:wrong-class")
	att.BundleDigest = bundle.BundleDigest
	att.AttestedAt = now.Add(time.Minute).Format(time.RFC3339)
	for i := range att.Criteria {
		if att.Criteria[i].ID == classed.ID {
			att.Criteria[i].Disposition, att.Criteria[i].Evidence = "passed", wrong
		}
	}
	blockers := strings.Join(validateBundleAttestation(attestationChecksFor(store).validateBundleAttestationWith, bundle, att), " ")
	if !strings.Contains(blockers, "requires evidence class") || !strings.Contains(blockers, classed.ID) {
		t.Fatalf("blockers = %q, want one naming %s and the required class", blockers, classed.ID)
	}
}

func TestAutoAttestRefusesRatherThanInventingAReference(t *testing.T) {
	// Auto-attest used to fabricate `<class>:auto-attest` whenever the bundle
	// sealed nothing of a required class. Nothing downstream checked the
	// reference, so the command produced a passed criterion supported by a
	// string. It must refuse instead, and name what is missing.
	root, store := reviewBundleFixture(t)
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	kept := []DeliveryValidationResult{}
	for _, result := range graph.ValidationResults {
		if result.EvidenceClass != "integration" {
			kept = append(kept, result)
		}
	}
	if len(kept) == len(graph.ValidationResults) {
		t.Fatal("the fixture seals no integration evidence to remove")
	}
	graph.ValidationResults = kept
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))

	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	sealed, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Attestations(store).AutoAttestReviewBundle(sealed.BundleID, "", false, now.Add(time.Minute))
	if err == nil {
		t.Fatal("auto-attest invented a reference for a class the bundle does not seal")
	}
	if !strings.Contains(err.Error(), "integration") || !strings.Contains(err.Error(), "not-applicable") {
		t.Fatalf("error = %q, want it to name the missing class and the way out", err)
	}
}

func TestReviewCriterionReuseIsInvalidatedByAnUnclassifiedRemoval(t *testing.T) {
	// A criterion that is not subject-sensitive sees only the documentation and
	// governance slice of the subject, so an unrelated implementation edit
	// legitimately leaves its digest alone and its prior verdict reusable. A
	// `removed` entry cannot be dismissed that way: the path carries no governed
	// classification and no content survives to prove it belonged to neither
	// category. It must reach every criterion, or the deletion is reviewed by
	// reusing a verdict issued before it existed.
	root, store := reviewBundleFixture(t)
	policyPath := filepath.Join(root, ".pose/policy/review.json")
	policyRaw, _ := os.ReadFile(policyPath)
	policy := strings.Replace(string(policyRaw), `"component_aware": true,`, `"component_aware": true,
  "allow_criterion_reuse": true,`, 1)
	if err := os.WriteFile(policyPath, []byte(policy), 0o644); err != nil {
		t.Fatal(err)
	}
	profilePath := filepath.Join(root, ".pose/review-profiles/spec-closeout.json")
	profileRaw, _ := os.ReadFile(profilePath)
	profile := strings.Replace(string(profileRaw), `"criteria":[`, `"criteria":[{"id":"documentation","description":"Docs stay aligned.","rules":["documentation-style"]},`, 1)
	if err := os.WriteFile(profilePath, []byte(profile), 0o644); err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, root, ".pose/rules/documentation-style.md", "# Documentation Style\n")
	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	first, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	prior, err := Attestations(store).RecordReviewAttestation(approvedBundleAttestation(first, "agent:first-review"), now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	graph.ChangeSets[0].Paths = append(graph.ChangeSets[0].Paths, ObservedPath{Action: "removed", Path: ".agent-sync-cache.json"})
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	second, err := Sealer(store).SealReviewBundle("spec:backend", now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	criterion := second.Payload.Plan.Criteria[0]
	priorCriterion := first.Payload.Plan.Criteria[0]
	found := false
	for i, candidate := range second.Payload.Plan.Criteria {
		if !reviewCriterionSubjectSensitive(candidate) {
			criterion, priorCriterion, found = candidate, first.Payload.Plan.Criteria[i], true
			break
		}
	}
	if !found {
		t.Fatalf("fixture has no reusable criterion: %+v", second.Payload.Plan.Criteria)
	}
	if reviewCriterionInputDigest(first, priorCriterion) == reviewCriterionInputDigest(second, criterion) {
		t.Fatalf("criterion %s digest survived an unclassified removal", criterion.ID)
	}

	attestation := approvedBundleAttestation(second, "agent:targeted-review")
	attestation.BundleDigest = second.BundleDigest
	attestation.AttestedAt = now.Add(3 * time.Minute).Format(time.RFC3339)
	attestation.ReusedFrom = []ReviewAttestationReuse{{Criterion: criterion.ID, FromAttestation: prior.AttestationID, InputDigest: reviewCriterionInputDigest(first, priorCriterion)}}
	if blockers := validateBundleAttestation(attestationChecksFor(store).validateBundleAttestationWith, second, attestation); !strings.Contains(strings.Join(blockers, " "), "input digest changed") {
		t.Fatalf("a verdict issued before the deletion was reused over it: %v", blockers)
	}
}

func TestEvidenceSupportIsWaivedOnlyForApprovalsPredatingTheRule(t *testing.T) {
	// The exemption that lets 52 completed closeouts survive this engine change
	// must not become a way in. It is dated: an attestation recorded after the
	// reconciliation gets no waiver, and one recorded before gets it only while
	// the scope is done.
	_, store := reviewBundleFixture(t)
	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	att := approvedBundleAttestation(bundle, "agent:unsupported")
	att.BundleDigest = bundle.BundleDigest
	att.AttestedAt = now.Format(time.RFC3339)
	att.Criteria[0].Disposition, att.Criteria[0].Evidence = "passed", "integration:never-ran"

	if blockers := attestationChecksFor(store).validateBundleAttestationWith(bundle, att, false); len(blockers) == 0 {
		t.Fatal("an unsupported criterion passed without the waiver")
	}
	waived := attestationChecksFor(store).validateBundleAttestationWith(bundle, att, true)
	for _, blocker := range waived {
		if strings.Contains(blocker, "absent from the sealed bundle") || strings.Contains(blocker, "requires evidence class") {
			t.Fatalf("the waiver did not cover the evidence-support blocker: %v", waived)
		}
	}

	// It waives only that. A malformed attestation is still rejected.
	broken := att
	broken.Criteria = append([]ReviewCriterion{}, att.Criteria...)
	broken.Criteria[0].Disposition = "definitely-fine"
	if blockers := attestationChecksFor(store).validateBundleAttestationWith(bundle, broken, true); len(blockers) == 0 {
		t.Fatal("the waiver suppressed unrelated validation")
	}
}

func TestToolDispositionMustCiteEvidenceTheBundleSeals(t *testing.T) {
	// The criteria half of this was fixed one spec ago; the tool half kept the
	// same hole. A disposition could name a class the tool asks for and an id
	// that appears nowhere, and the attestation verified.
	root, store := reviewBundleFixture(t)
	// The shipped profile's `validate` declares evidence classes; the fixture's
	// does not, and the presence check only applies to a tool that demands one.
	// Seeding it here is what makes this test exercise the rule rather than the
	// absence of a demand.
	profilePath := filepath.Join(root, ".pose/review-profiles/spec-closeout.json")
	profileRaw, _ := os.ReadFile(profilePath)
	profile := strings.Replace(string(profileRaw), `"tools":[`, `"tools":[{"id":"validate","requiredness":"required","evidence_classes":["integration"],"criteria":["correctness"]},`, 1)
	if err := os.WriteFile(profilePath, []byte(profile), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	var classed ReviewPlanTool
	for _, tool := range bundle.Payload.Plan.Tools {
		if tool.Requiredness == "required" && len(tool.EvidenceClasses) > 0 {
			classed = tool
			break
		}
	}
	if classed.ID == "" {
		t.Fatal("the fixture plan has no tool demanding a class")
	}

	att := approvedBundleAttestation(bundle, "agent:did-the-work")
	att.BundleDigest = bundle.BundleDigest
	att.AttestedAt = now.Add(time.Minute).Format(time.RFC3339)
	if blockers := validateBundleAttestation(attestationChecksFor(store).validateBundleAttestationWith, bundle, att); len(blockers) != 0 {
		t.Fatalf("a supported attestation was rejected: %v", blockers)
	}

	for i := range att.Tools {
		if att.Tools[i].ID == classed.ID && att.Tools[i].Component == classed.Component {
			// Right class, and an id the bundle does not carry.
			att.Tools[i].Disposition = "passed"
			att.Tools[i].Evidence = classed.EvidenceClasses[0] + ":never-ran"
		}
	}
	blockers := strings.Join(validateBundleAttestation(attestationChecksFor(store).validateBundleAttestationWith, bundle, att), " ")
	if !strings.Contains(blockers, "absent from the sealed bundle") {
		t.Fatalf("blockers = %q, want one naming the absent tool evidence", blockers)
	}
}

func TestAutoAttestDoesNotInventToolEvidence(t *testing.T) {
	// `validation:auto-attest`, `<class>:auto-attest`, `docs:auto-attest`: the
	// same invention the criteria path stopped doing, on the other half of the
	// attestation.
	//
	// The demand is `reachability`, which no criterion in this fixture asks for
	// and the bundle does not seal — so the refusal can only come from the tool
	// half. Asserting it on a class a criterion also demands would pass whether
	// or not the tool path was fixed.
	root, store := reviewBundleFixture(t)
	profilePath := filepath.Join(root, ".pose/review-profiles/spec-closeout.json")
	profileRaw, _ := os.ReadFile(profilePath)
	profile := strings.Replace(string(profileRaw), `"tools":[`, `"tools":[{"id":"validate","requiredness":"required","evidence_classes":["reachability"],"criteria":["correctness"]},`, 1)
	if err := os.WriteFile(profilePath, []byte(profile), 0o644); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	sealed, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range sealed.Payload.Evidence {
		if ev.EvidenceClass == "reachability" {
			t.Fatal("the fixture seals reachability, so this test cannot show a refusal")
		}
	}
	_, err = Attestations(store).AutoAttestReviewBundle(sealed.BundleID, "", false, now.Add(time.Minute))
	if err == nil {
		t.Fatal("auto-attest invented tool evidence for a class the bundle does not seal")
	}
	if !strings.Contains(err.Error(), "review tool") || !strings.Contains(err.Error(), "reachability") {
		t.Fatalf("error = %q, want it to name the tool and the missing class", err)
	}
}

// Evidence was matched by reference and class alone, so a criterion scoped to
// one component could be satisfied by a sibling's result: real, of a demanded
// class, and saying nothing about the thing the criterion is about. The bundle
// could not decide otherwise — it sealed no mapping from a criterion's profiles
// to the components they were selected for.
// seedMultiComponentEvidence gives the fixture a second delivery target and a
// result from that module, which is the only shape where component scoping can
// decide anything: with one target the bundle already filters to one module.
func seedMultiComponentEvidence(t *testing.T, root string, store ProjectRead) {
	t.Helper()
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	graph.Deliveries = append(graph.Deliveries, DeliveryTarget{
		Spec: "backend", Ref: "surface:web-app", Kind: "surface", ID: "web-app",
		Module: "web", Profile: "web-ui", Entrypoint: "web/index.html",
	})
	graph.ValidationResults = append(graph.ValidationResults, DeliveryValidationResult{
		// The id sorts before the api result on purpose: with the component
		// ignored, the first of the class is this one, so the assertion fails
		// against the defect instead of passing by alphabetical luck.
		ID: "a-web-integration", Module: "web", Check: "node-test", EvidenceClass: "integration",
		Severity: "required", Outcome: "pass", GitHead: "head-resolved",
		ProvenanceDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	})
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
}

func multiComponentFixtureBundle(t *testing.T) ReviewBundle {
	t.Helper()
	root, store := reviewBundleFixture(t)
	seedMultiComponentEvidence(t, root, store)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return bundle
}

func TestCriterionRejectsEvidenceFromAnotherComponent(t *testing.T) {
	root, store := reviewBundleFixture(t)

	// Seed a result from a module the scoped criterion does not answer for, of
	// a class it demands. Hoping the fixture already had one made this test
	// skip, and a skipping test asserts nothing.
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	// The bundle filters evidence by the spec's delivery targets, so a second
	// target is what makes a bundle carry two components at once — the shape
	// where per-criterion scoping is the only thing left to tell them apart.
	graph.Deliveries = append(graph.Deliveries, DeliveryTarget{
		Spec: "backend", Ref: "surface:web-app", Kind: "surface", ID: "web-app",
		Module: "web", Profile: "web-ui", Entrypoint: "web/index.html",
	})
	graph.ValidationResults = append(graph.ValidationResults, DeliveryValidationResult{
		ID: "a-web-integration", Module: "web", Check: "node-test", EvidenceClass: "integration",
		Severity: "required", Outcome: "pass", GitHead: "head-resolved",
		ProvenanceDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	})
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))

	now := time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Payload.Plan.SelectedProfiles) == 0 {
		t.Fatal("the sealed plan records no profile selection, so nothing can be scoped")
	}
	foreign := "integration:a-web-integration"
	sealed := false
	for _, ev := range bundle.Payload.Evidence {
		if ev.EvidenceClass+":"+ev.ID == foreign {
			sealed = true
		}
	}
	if !sealed {
		t.Fatalf("the seeded evidence was not sealed, so the assertion would measure nothing: %+v", bundle.Payload.Evidence)
	}

	var scoped ReviewPlanCriterion
	var components []string
	for _, criterion := range bundle.Payload.Plan.Criteria {
		c := reviewCriterionComponents(bundle.Payload.Plan, criterion)
		if criterion.Required && len(c) > 0 && containsFold(criterion.EvidenceClasses, "integration") {
			scoped, components = criterion, c
			break
		}
	}
	if scoped.ID == "" {
		t.Fatal("the fixture has no required criterion scoped to a component and demanding integration")
	}
	for _, component := range components {
		if moduleMatchesTarget("web", component) {
			t.Fatalf("the seeded module matches %s, so it is not foreign to this criterion", component)
		}
	}

	att := approvedBundleAttestation(bundle, "agent:wrong-component")
	att.BundleDigest = bundle.BundleDigest
	att.AttestedAt = now.Add(time.Minute).Format(time.RFC3339)
	for i := range att.Criteria {
		if att.Criteria[i].ID == scoped.ID {
			att.Criteria[i].Disposition, att.Criteria[i].Evidence = "passed", foreign
		}
	}
	blockers := strings.Join(validateBundleAttestation(attestationChecksFor(store).validateBundleAttestationWith, bundle, att), " ")
	if !strings.Contains(blockers, "is scoped to") || !strings.Contains(blockers, scoped.ID) {
		t.Fatalf("blockers = %q, want one naming %s and its components", blockers, scoped.ID)
	}
}

// A criterion governed by a base profile answers for every component, so it must
// not be narrowed. Getting this backwards would fail every closeout whose
// criteria come from the shipped spec-closeout profile.
func TestCriterionFromABaseProfileIsNotScoped(t *testing.T) {
	_, store := reviewBundleFixture(t)
	now := time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	base := ""
	for _, profile := range bundle.Payload.Plan.SelectedProfiles {
		if len(profile.Components) == 0 {
			base = profile.Ref
			break
		}
	}
	if base == "" {
		t.Fatal("the fixture selects no base profile, so this asserts nothing")
	}
	for _, criterion := range bundle.Payload.Plan.Criteria {
		if containsFold(criterion.Profiles, base) {
			if got := reviewCriterionComponents(bundle.Payload.Plan, criterion); got != nil {
				t.Errorf("criterion %s from base profile %s was scoped to %v", criterion.ID, base, got)
			}
		}
	}
}

// The spec's non-goals said a criterion demanding no class is not scoped, and
// the first implementation scoped it anyway. Without a demanded class the plan
// made no claim about what the evidence shows, so narrowing it by module
// invents a constraint the plan never stated — and auto-attest deliberately
// takes any sealed evidence for such a criterion, so the engine would have been
// rejecting its own output.
func TestCriterionWithNoDemandedClassIsNotScoped(t *testing.T) {
	bundle := multiComponentFixtureBundle(t)

	// Take a criterion the plan really scopes, and strip its classes. Searching
	// the fixture for one that happens to be classless made this skip, and a
	// skipping test asserts nothing — the second time in this spec.
	var scoped ReviewPlanCriterion
	for _, criterion := range bundle.Payload.Plan.Criteria {
		if criterion.Required && len(reviewCriterionComponents(bundle.Payload.Plan, criterion)) > 0 {
			scoped = criterion
			break
		}
	}
	if scoped.ID == "" {
		t.Fatal("the fixture has no criterion scoped to a component, so this asserts nothing")
	}
	classless := scoped
	classless.EvidenceClasses = nil

	checked := 0
	for _, ev := range bundle.Payload.Evidence {
		ref := ev.EvidenceClass + ":" + ev.ID
		if blockers := reviewCriterionEvidenceBlockers(bundle, classless,
			ReviewCriterion{ID: classless.ID, Disposition: "passed", Evidence: ref}); len(blockers) != 0 {
			t.Fatalf("a criterion demanding no class was scoped away from %s: %v", ref, blockers)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("the bundle sealed no evidence, so nothing was checked")
	}

	// And the same criterion, with its classes restored, is still scoped —
	// otherwise this would pass by the scope check being dead.
	foreign := ""
	components := reviewCriterionComponents(bundle.Payload.Plan, scoped)
	for _, ev := range bundle.Payload.Evidence {
		matches := false
		for _, component := range components {
			if moduleMatchesTarget(ev.Module, component) {
				matches = true
			}
		}
		if !matches && containsFold(scoped.EvidenceClasses, ev.EvidenceClass) {
			foreign = ev.EvidenceClass + ":" + ev.ID
		}
	}
	if foreign == "" {
		t.Fatal("the bundle seals no foreign evidence of a demanded class, so the contrast measures nothing")
	}
	if blockers := reviewCriterionEvidenceBlockers(bundle, scoped,
		ReviewCriterion{ID: scoped.ID, Disposition: "passed", Evidence: foreign}); len(blockers) == 0 {
		t.Error("the scope check is dead: the same criterion with its classes accepted foreign evidence")
	}
}

// auto-attest picked the first evidence of a demanded class, ignoring the
// module. With the validator now comparing modules that produces an immutable
// attestation the engine rejects — and `--apply` reports success before
// verification runs, so the invalid record is written first and refused later.
func TestAutoAttestPicksEvidenceFromTheRightComponent(t *testing.T) {
	root, store := reviewBundleFixture(t)
	seedMultiComponentEvidence(t, root, store)
	now := time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC)
	sealed, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	att, err := Attestations(store).AutoAttestReviewBundle(sealed.BundleID, "", false, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	att.BundleDigest = sealed.BundleDigest
	att.AttestedAt = now.Add(time.Minute).Format(time.RFC3339)
	if blockers := validateBundleAttestation(attestationChecksFor(store).validateBundleAttestationWith, sealed, att); len(blockers) != 0 {
		t.Fatalf("auto-attest produced an attestation the engine rejects: %v", blockers)
	}
}

// `deliveryEvidenceCurrent` accepts a result whose provenance matches the graph
// or whose scope is closed, which is right — re-running every check to re-seal a
// finished spec would be theatre. What it does not do is say so, and a reviewer
// reading a sealed bundle cannot tell a result produced against this subject
// from one carried forward. That distinction is the question an attestation
// answers.
func TestSealWarnsWhenEvidenceRanAgainstAnotherCommit(t *testing.T) {
	root, store := reviewBundleFixture(t)
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	for i := range graph.ValidationResults {
		if graph.ValidationResults[i].ID == "validate-backend" {
			graph.ValidationResults[i].GitHead = "head-from-an-earlier-run"
		}
	}
	raw, _ := json.Marshal(graph)
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))

	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Payload.Subject.Head == "" {
		t.Fatal("the subject records no head, so nothing can be compared")
	}
	joined := strings.Join(bundle.Warnings, " ")
	if !strings.Contains(joined, "integration:validate-backend") {
		t.Fatalf("warnings = %v, want one naming the evidence that ran elsewhere", bundle.Warnings)
	}
	// It is a warning, not a blocker: the engine already decided this evidence
	// is current, and this says how it is current.
	if joined := strings.Join(bundle.Blockers, " "); strings.Contains(joined, "validate-backend") {
		t.Errorf("stale-by-commit evidence blocked the bundle: %v", bundle.Blockers)
	}
}

func TestSealIsSilentWhenEvidenceObservedTheSubject(t *testing.T) {
	_, store := reviewBundleFixture(t)
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Payload.Evidence) == 0 {
		t.Fatal("the fixture seals no evidence, so silence proves nothing")
	}
	for _, ev := range bundle.Payload.Evidence {
		if ev.SubjectDigest != "" {
			if ev.SubjectDigest != bundle.Payload.Subject.ImplementationDigest || ev.SubjectObservation != "observed" {
				t.Fatalf("the fixture's derived %s did not observe the semantic subject, evidence=%+v subject=%+v", ev.ID, ev, bundle.Payload.Subject)
			}
			continue
		}
		if ev.GitHead != bundle.Payload.Subject.Head {
			t.Fatalf("the fixture's %s did not observe the subject head, so this asserts nothing", ev.ID)
		}
	}
	if joined := strings.Join(bundle.Warnings, " "); strings.Contains(joined, "ran against a commit other than") {
		t.Errorf("evidence that observed the subject was reported as carried forward: %v", bundle.Warnings)
	}
}

// A per-component validate tool answers for its module. When the spec's
// delivery targets live in another module, the bundle still has to seal that
// module's current evidence, or the plan demands a disposition no sealed
// evidence can support.
func TestReviewBundleSealsEvidenceForPlannedComponentModules(t *testing.T) {
	_, store := reviewBundleFixture(t)
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	digest := graph.ProvenanceDigest
	graph.ValidationResults = append(graph.ValidationResults,
		DeliveryValidationResult{ID: "unit-web", Module: "web", Check: "npm-test", EvidenceClass: "unit", Severity: "required", Outcome: "pass", GitHead: "head-resolved", ProvenanceDigest: digest},
		DeliveryValidationResult{ID: "unit-docs", Module: "docs", Check: "docs-build", EvidenceClass: "build", Severity: "required", Outcome: "pass", GitHead: "head-resolved", ProvenanceDigest: digest},
	)
	scope, _ := ParseScopeRef("spec:backend")
	sealed := func(plan ReviewBundlePlan) map[string]bool {
		out := map[string]bool{}
		for _, ev := range scopeEvidenceFor(store).reviewBundleEvidence(scope, graph, ReviewBundleSubject{}, plan) {
			out[ev.ID] = true
		}
		return out
	}
	without := sealed(ReviewBundlePlan{})
	if !without["unit-backend"] || without["unit-web"] || without["unit-docs"] {
		t.Fatalf("baseline sealing = %v, want only the target module", without)
	}
	with := sealed(ReviewBundlePlan{Tools: []ReviewPlanTool{
		{ID: "validate", Component: "web", Requiredness: "required"},
		{ID: "suggest-review", Component: "docs"},
	}})
	if !with["unit-backend"] || !with["unit-web"] {
		t.Fatalf("sealing = %v, want the target module and the planned validate component", with)
	}
	if with["unit-docs"] {
		t.Fatal("a module no validate tool answers for was sealed")
	}
}

func TestReviewBundleExcludedLifecyclePathIsPortable(t *testing.T) {
	_, store := reviewBundleFixture(t)
	bundle, err := Bundles(store).PrepareReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range bundle.ExcludedInputs {
		if input.Kind == "lifecycle" {
			if filepath.IsAbs(input.Path) || strings.Contains(input.Path, "..") || !strings.HasPrefix(input.Path, ".pose/specs/") {
				t.Fatalf("lifecycle path is not repository-relative: %q", input.Path)
			}
			if _, err := os.Stat(filepath.Join(store.Root, filepath.FromSlash(input.Path))); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatal("lifecycle exclusion missing")
}

func TestRetainedVerifyReportsSelectedEvidenceObservation(t *testing.T) {
	root, store := reviewBundleFixture(t)
	policyPath := filepath.Join(root, ".pose/policy/review.json")
	raw, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	var policy map[string]any
	if err := json.Unmarshal(raw, &policy); err != nil {
		t.Fatal(err)
	}
	policy["review_bundles"] = true
	policy["review_bundles_adopted_at"] = "2026-08-13"
	raw, err = json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, root, ".pose/policy/review.json", string(raw))
	graph, err := DeliveryFor(store).GetDeliveryIntegrity("")
	if err != nil {
		t.Fatal(err)
	}
	for i := range graph.ValidationResults {
		graph.ValidationResults[i].GitHead = "earlier-evidence-head"
	}
	raw, err = json.Marshal(graph)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	now := time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Attestations(store).RecordReviewAttestation(approvedBundleAttestation(bundle, "agent:test-review"), now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	closeBackendSpec(t, store)
	for i := range graph.ValidationResults {
		graph.ValidationResults[i].GitHead = bundle.Payload.Subject.Head
	}
	raw, err = json.Marshal(graph)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	addMatrixCheck(t, store)
	verification, err := Verification(store).VerifyReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if verification.State != "closed" || !verification.Approved || !strings.Contains(strings.Join(verification.Warnings, " "), "earlier-evidence-head") && !strings.Contains(strings.Join(verification.Warnings, " "), "integration:validate-backend") {
		t.Fatalf("selected evidence warning lost: %+v", verification)
	}
}

func TestSealedVerificationUsesCurrentInputs(t *testing.T) {
	root, s := reviewBundleFixture(t)
	const ref = "spec:backend"
	sealed, err := Sealer(s).SealReviewBundle(ref, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []bool{false, true} {
		if change {
			writeReviewFixture(t, root, "api/server.go", "package api\nfunc Ready() bool{return false}\n")
		}
		in, err := bundleInputsFor(s).currentReviewInputs(ref, false)
		if err != nil {
			t.Fatal(err)
		}
		got, err := matchReviewInputs(s.Federation.Resolver, bundleInputsFor(s).currentReviewInputs, ref, in.Payload, in.digest, []ReviewBundle{sealed})
		if err != nil || (got == nil) != change {
			t.Fatalf("changed %v: match=%v err=%v", change, got != nil, err)
		}
		prepared, err := Bundles(s).PrepareReviewBundle(ref)
		if err != nil || prepared.BundleDigest != in.digest {
			t.Fatalf("digest mismatch: %v", err)
		}
	}
}

func TestReviewTreeSnapshotRejectsDrift(t *testing.T) {
	root := snapshotRepo(t, map[string]string{"file": "initial"})
	s := ProjectRead{Root: root}
	err := WithReviewOperationView(s, func(query ProjectRead) {
		first := reviewReaderFor(query.Root, query.FS, query.capture.view, query.Federation).reviewTreeSnapshot()
		if !first.ok || reviewReaderFor(query.Root, query.FS, query.capture.view, query.Federation).reviewTreeSnapshot() != first {
			t.Fatal("status not shared")
		}
		writeReviewFixture(t, root, "file", "changed")
	})
	if err == nil || !strings.Contains(err.Error(), "working tree status") {
		t.Fatal(err)
	}
}
