package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

func writeCloseoutCLIFile(t *testing.T, root, rel, body string) {
	t.Helper()
	path := instRef(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func closeoutCLIFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","profiles":{"spec":"spec-closeout@1"},"continuous_closeout":true}`)
	writeCloseoutCLIFile(t, root, ".pose/review-profiles/spec-closeout.json", `{"schema_version":1,"id":"spec-closeout","version":1,"scope":"spec","criteria":[{"id":"correctness","description":"reviewed"}]}`)
	writeCloseoutCLIFile(t, root, ".pose/specs/alpha/spec.md", "---\nslug: alpha\nstatus: in-progress\ncreated_at: 2026-08-02\ncompleted_at:\n---\n\n# Spec: alpha\n\n## 2. Requirements\n- R1: works\n\n## 6. Validation\n\n### Requirement trace\n- R1 [satisfied] test:TestFixture\n")
	writeCloseoutCLIFile(t, root, "z_fixture_test.go", "package fixture\nimport \"testing\"\nfunc TestFixture(t *testing.T) {}\n")
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "add", "-A")
	artifactGit(t, root, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "fixture")
	return root
}

// Publish the controlled indexes used by these review fixtures with the actual
// source bindings. Preserve their deliberately synthetic evidence; legacy
// indexes alone cannot authorize a current closeout under the read-view contract.
func publishReviewCLIIndexFixture(t *testing.T, root string) {
	t.Helper()
	// These fixtures control their evidence rather than exercising pose index's
	// delivery graph builder. Supply schema-valid empty outputs only where absent.
	empty := map[string]string{
		"repo-map.json":           `{"root":".","apps":[],"services":[],"packages":[]}`,
		"services.json":           `[]`,
		"packages.json":           `[]`,
		"spec-graph.json":         `{"schemaVersion":1,"specs":{},"edges":[]}`,
		"roadmaps.json":           `{"schemaVersion":1,"roadmaps":{}}`,
		"delivery-integrity.json": `{"schema_version":1,"input_digest":"","nodes":[],"edges":[],"claims":[],"change_sets":[],"reverse":{},"findings":[]}`,
		"releases.json":           `{"pending":[],"releases":[]}`,
	}
	outputs := make(map[string][]byte, len(posemodel.IndexGenerationFiles))
	for _, name := range posemodel.IndexGenerationFiles {
		raw, readErr := os.ReadFile(filepath.Join(instPath(root, "indexes"), name))
		if os.IsNotExist(readErr) {
			body, ok := empty[name]
			if !ok {
				t.Fatalf("no empty fixture output for index %s", name)
			}
			raw = []byte(body + "\n")
		} else if readErr != nil {
			t.Fatal(readErr)
		}
		outputs[name] = raw
	}
	store := cliGovernedStore(root)
	inputs, unknown, _ := posemodel.IndexInputBindingsForStoreIn(store)
	if len(unknown) != 0 {
		t.Fatalf("review fixture has unknown index inputs: %v", unknown)
	}
	for _, name := range posemodel.IndexInputNames {
		if strings.TrimSpace(inputs[name]) == "" {
			t.Fatalf("review fixture has no binding for index input %s", name)
		}
	}
	if _, err := posemodel.IndexWrites(store).PublishIndexGeneration(outputs, inputs); err != nil {
		t.Fatal(err)
	}
}

func TestReviewRecordIsDryRunByDefaultAndCloseIsReviewGated(t *testing.T) {
	t.Parallel()
	root := closeoutCLIFixture(t)
	var out, errOut bytes.Buffer
	args := []string{"spec:alpha", "--reviewer", "agent:review-pass", "--decision", "approved", "--evidence", "check:unit"}
	if code := cmdReviewRecord(root, args, &out, &errOut); code != 0 {
		t.Fatalf("dry run code=%d err=%s", code, errOut.String())
	}
	if entries, _ := os.ReadDir(instPath(root, "reviews")); len(entries) != 0 {
		t.Fatalf("dry run wrote reviews: %v", entries)
	}
	out.Reset()
	args = append(args, "--apply")
	if code := cmdReviewRecord(root, args, &out, &errOut); code != 0 {
		t.Fatalf("apply code=%d err=%s", code, errOut.String())
	}
	state, err := posemodel.Closeouts(posemodel.Store{Root: root}).GetCloseoutState("spec:alpha")
	if err != nil || !state.Review.Approved || state.Terminal {
		t.Fatalf("unexpected pre-close state=%+v err=%v", state, err)
	}
	out.Reset()
	if code := cmdClose(root, []string{"spec:alpha"}, &out, &errOut); code != 0 {
		t.Fatalf("close code=%d err=%s", code, errOut.String())
	}
	state, err = posemodel.Closeouts(posemodel.Store{Root: root}).GetCloseoutState("spec:alpha")
	if err != nil || !state.Terminal {
		t.Fatalf("unexpected terminal state=%+v err=%v", state, err)
	}
}

func TestCloseoutCheckJSONUsesTheSameProjection(t *testing.T) {
	t.Parallel()
	root := closeoutCLIFixture(t)
	var out, errOut bytes.Buffer
	if code := cmdCloseoutCheck(root, []string{"spec:alpha", "--json"}, &out, &errOut); code != 1 {
		t.Fatalf("expected blocked code, got %d", code)
	}
	var state posemodel.CloseoutState
	if err := json.Unmarshal(out.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.Scope != "spec:alpha" || state.Terminal || !strings.Contains(state.NextAction, "review") {
		t.Fatalf("unexpected JSON projection: %+v", state)
	}
}

func TestContinuousCloseoutPersistsTerminalScopeAndRefusesEarlyCompletion(t *testing.T) {
	t.Parallel()
	root := closeoutCLIFixture(t)
	var out, errOut bytes.Buffer
	if code := cmdContinuousCloseout(root, []string{"start", "spec:alpha", "--apply"}, &out, &errOut); code != 0 {
		t.Fatalf("start code=%d err=%s", code, errOut.String())
	}
	out.Reset()
	if code := cmdContinuousCloseout(root, []string{"status"}, &out, &errOut); code != 1 || !strings.Contains(out.String(), "continuous.next_action=record or remediate") {
		t.Fatalf("status code/output mismatch: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	if code := cmdContinuousCloseout(root, []string{"complete", "--apply"}, &out, &errOut); code != 1 {
		t.Fatalf("early complete code=%d", code)
	}
	if _, err := os.Stat(instPath(root, "continuous-closeout.json")); err != nil {
		t.Fatalf("early completion removed selection: %v", err)
	}
}

func TestReviewPlanCLIProjectsJSONAndPinsReviewRecord(t *testing.T) {
	t.Parallel()
	root := closeoutCLIFixture(t)
	var out, errOut bytes.Buffer
	if code := cmdReviewPlan(root, []string{"spec:alpha", "--json", "--explain"}, &out, &errOut); code != 0 {
		t.Fatalf("review-plan code=%d err=%s", code, errOut.String())
	}
	var plan posemodel.ReviewPlan
	if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.Scope != "spec:alpha" || plan.PlanDigest == "" || len(plan.Criteria) != 1 || !strings.Contains(strings.Join(plan.Tools[0].Args, " "), "pose") {
		t.Fatalf("unexpected review plan: %+v", plan)
	}
	out.Reset()
	args := []string{"spec:alpha", "--reviewer", "agent:review-pass", "--decision", "approved", "--evidence", "check:unit", "--plan-digest", "sha256:stale"}
	if code := cmdReviewRecord(root, args, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "current is "+plan.PlanDigest) {
		t.Fatalf("stale plan pin was accepted: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	errOut.Reset()
	args[len(args)-1] = plan.PlanDigest
	if code := cmdReviewRecord(root, args, &out, &errOut); code != 0 || !strings.Contains(out.String(), "review.plan_digest="+plan.PlanDigest) {
		t.Fatalf("current plan pin failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
}

func TestReviewRecordRequiresRequiredToolDispositions(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{"schema_version":2,"enabled":true,"adopted_at":"2026-08-02","profiles":{"spec":"spec-closeout@2"},"reviewer_independence":{"spec":"same-actor-separate-execution"},"component_aware":true,"component_aware_adopted_at":"2026-08-13","unmapped_component_behavior":"warning"}`)
	writeCloseoutCLIFile(t, root, ".pose/review-profiles/spec-closeout.json", `{"schema_version":2,"id":"spec-closeout","version":2,"scope":"spec","criteria":[{"id":"correctness","description":"reviewed","evidence_classes":["unit"]}]}`)
	writeCloseoutCLIFile(t, root, ".pose/indexes/repo-map.json", `{"apps":[],"services":[],"packages":[{"name":"module","path":"module space","language":"go","owner":"@team","domain":"backend","criticality":"high","validationProfile":"baseline","metadataStatus":{"source":"declared","isComplete":true,"missingFields":[]}}]}`)
	writeCloseoutCLIFile(t, root, ".pose/indexes/delivery-integrity.json", `{"reverse":{}}`)
	writeCloseoutCLIFile(t, root, ".pose/specs/alpha/spec.md", "---\nslug: alpha\nstatus: in-progress\ncreated_at: 2026-08-13\ncomponents: module\n---\n\n# Spec: alpha\n\n### Artifacts\n- modified: module space/main.go\n")
	writeCloseoutCLIFile(t, root, "module space/main.go", "package module\n")
	artifactGit(t, root, "init", "-q")
	commitSnapshotFixture(t, root)
	publishReviewCLIIndexFixture(t, root)

	baseArgs := []string{"spec:alpha", "--reviewer", "agent:review-pass", "--decision", "approved", "--evidence", "unit:unit"}
	var out, errOut bytes.Buffer
	if code := cmdReviewRecord(root, baseArgs, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "required review tool") {
		t.Fatalf("missing required tools were accepted: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	errOut.Reset()
	out.Reset()
	failedArgs := append([]string{}, baseArgs...)
	failedArgs[4] = "changes-requested"
	failedArgs = append(failedArgs,
		"--tool", "artifact-check|-|failed|check:artifact-failure|",
		"--tool", "validate|module+space|passed|validation:module|",
	)
	if code := cmdReviewRecord(root, failedArgs, &out, &errOut); code != 0 {
		t.Fatalf("failed required tool could not be recorded for remediation: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	errOut.Reset()
	out.Reset()
	args := append([]string{}, baseArgs...)
	args = append(args,
		"--tool", "artifact-check|-|passed|check:artifact|",
		"--tool", "validate|module+space|passed|validation:module|",
		"--apply",
	)
	if code := cmdReviewRecord(root, args, &out, &errOut); code != 0 {
		t.Fatalf("explicit required tools were rejected: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	eval, err := posemodel.ReviewChecks(posemodel.Store{Root: root}).ReviewCheck("spec:alpha")
	if err != nil || !eval.Approved || eval.Current == nil || len(eval.Current.Tools) != len(mustReviewPlan(t, root).Tools) {
		t.Fatalf("recorded tool coverage did not approve: eval=%+v err=%v", eval, err)
	}
}

func TestRequiredDeliveryToolMayBeDeferredWithoutDeliveryTarget(t *testing.T) {
	t.Parallel()
	tool := posemodel.ReviewPlanTool{
		ID:              "validate",
		Requiredness:    "required",
		EvidenceClasses: []string{"build", "unit"},
		Preconditions:   []string{"delivery-target-declared"},
	}
	disposition := posemodel.ReviewToolDisposition{
		ID: "validate", Disposition: "deferred", Rationale: "scope has no delivery target",
	}
	if err := validateCLIReviewToolDisposition(tool, disposition); err != nil {
		t.Fatalf("delivery-gated tool should be deferrable before scope evaluation: %v", err)
	}
}

func reviewBundleCLIFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	// A closed spec owes its changelog fragment (spec
	// pose-check-warnings-are-real R1).
	writeCloseoutCLIFile(t, root, ".pose/policy/changelog.json", `{"schema_version":1,"adopted_at":"2026-08-13","categories":["added","changed","fixed","removed","deprecated","security"]}`+"\n")
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{
  "schema_version":2,"enabled":true,"adopted_at":"2026-08-13",
  "profiles":{"spec":"spec-closeout@2"},
  "reviewer_independence":{"spec":"same-actor-separate-execution"},
  "component_aware":true,"component_aware_adopted_at":"2026-08-13",
  "unmapped_component_behavior":"warning",
  "review_bundles":true,"review_bundles_adopted_at":"2026-08-13"
}`)
	writeCloseoutCLIFile(t, root, ".pose/review-profiles/spec-closeout.json", `{
  "schema_version":2,"id":"spec-closeout","version":2,"scope":"spec",
  "criteria":[{"id":"correctness","description":"reviewed","evidence_classes":["unit"]}]
}`)
	writeCloseoutCLIFile(t, root, ".pose/indexes/repo-map.json", `{
  "apps":[],"services":[],
  "packages":[{"name":"pose-mcp","path":"pose-mcp","language":"go","owner":"@team","domain":"backend","criticality":"high","validationProfile":"baseline","metadataStatus":{"source":"declared","isComplete":true,"missingFields":[]}}]
}`)
	writeCloseoutCLIFile(t, root, "pose-mcp/main.go", "package main\n")
	writeCloseoutCLIFile(t, root, ".pose/specs/bundle/spec.md", `---
slug: bundle
status: in-progress
created_at: 2026-08-13
components: pose-mcp
delivers: contract:bundle
---

# Spec: bundle

## 1. Intent
Ship review bundles.

## 2. Requirements
- R1: The bundle shall converge.

## 3. Technical Plan
### Artifacts
- modified: pose-mcp/main.go
### Delivery targets
- contract:bundle module:pose-mcp profile:api-contract entrypoint:pose-mcp/main.go
### Risks
Keep compatibility.

## 4. Tasks
- [ ] Implement.

## 5. Decisions
Use immutable JSON.

## 6. Validation

### Requirement trace
- R1 [satisfied] test:TestFixture
Pending.

## 7. Final Report
Pending.
`)
	writeCloseoutCLIFile(t, root, ".pose/indexes/delivery-integrity.json", `{
  "schema_version":1,"provenance_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "nodes":[],"edges":[],"claims":[],"reverse":{"pose-mcp/main.go":["bundle"]},"findings":[],
  "change_sets":[{"id":"cs-bundle","spec":"bundle","selector":"range:a..b","base":"a","head":"b","resolved_base":"a","resolved_head":"b","paths":[{"action":"modified","path":"pose-mcp/main.go"}],"diff_digest":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}],
  "deliveries":[{"spec":"bundle","ref":"contract:bundle","kind":"contract","id":"bundle","module":"pose-mcp","profile":"api-contract","entrypoint":"pose-mcp/main.go"}],
  "validation_results":[{"id":"bundle-test","module":"pose-mcp","check":"test","evidence_class":"unit","severity":"required","outcome":"pass","provenance_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}]
}`)
	writeCloseoutCLIFile(t, root, "pose-mcp/z_fixture_test.go", "package main\nimport \"testing\"\nfunc TestFixture(t *testing.T) {}\n")
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "add", "-A")
	artifactGit(t, root, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "fixture")
	publishReviewCLIIndexFixture(t, root)
	return root
}

func TestReviewBundleCLISealsAttestsAndVerifies(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	var out, errOut bytes.Buffer
	if code := cmdReview(root, []string{"bundle", "spec:bundle", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("prepare code=%d err=%s", code, errOut.String())
	}
	var prepared posemodel.ReviewBundle
	if err := json.Unmarshal(out.Bytes(), &prepared); err != nil {
		t.Fatal(err)
	}
	if prepared.State != "prepared" || prepared.BundleID == "" || len(prepared.Blockers) != 0 {
		t.Fatalf("unexpected prepared bundle: %+v", prepared)
	}
	out.Reset()
	errOut.Reset()
	if code := cmdReview(root, []string{"bundle", "spec:bundle", "--explain"}, &out, &errOut); code != 0 {
		t.Fatalf("explain code=%d err=%s", code, errOut.String())
	}
	if text := out.String(); !strings.Contains(text, "include.subject=") || !strings.Contains(text, " class:implementation digest:sha256:") || !strings.Contains(text, " reason:attributed implementation path") {
		t.Fatalf("subject classification missing from explain output:\n%s", text)
	}
	out.Reset()
	errOut.Reset()
	if code := cmdReview(root, []string{"bundle", "spec:bundle", "--seal", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("seal code=%d err=%s", code, errOut.String())
	}
	var sealed posemodel.ReviewBundle
	if err := json.Unmarshal(out.Bytes(), &sealed); err != nil {
		t.Fatal(err)
	}
	if sealed.State != "sealed" || sealed.Path == "" {
		t.Fatalf("bundle was not sealed: %+v", sealed)
	}
	out.Reset()
	errOut.Reset()
	// Cite what the bundle actually seals. This used to pass a fixed
	// `test:bundle` that appeared in no bundle, so the test proved the command
	// accepted an evidence flag — not that the attestation it wrote was
	// supported by the subject it approves.
	if len(sealed.Payload.Evidence) == 0 {
		t.Fatalf("the fixture seals no evidence, so this test cannot show an attestation is supported: %+v", sealed.Payload)
	}
	sealedEvidence := sealed.Payload.Evidence[0].EvidenceClass + ":" + sealed.Payload.Evidence[0].ID
	attest := []string{"attest", sealed.BundleID, "--reviewer", "agent:bundle-review", "--decision", "approved", "--evidence", sealedEvidence, "--tool", "artifact-check|-|passed|check:artifact|", "--tool", "validate|pose-mcp|passed|validation:module|", "--apply"}
	if code := cmdReview(root, attest, &out, &errOut); code != 0 {
		t.Fatalf("attest code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := cmdReview(root, []string{"verify", "spec:bundle", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("verify code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	var verification posemodel.ReviewBundleVerification
	if err := json.Unmarshal(out.Bytes(), &verification); err != nil {
		t.Fatal(err)
	}
	if !verification.Approved || !verification.Fresh || verification.State != "ready-to-close" {
		t.Fatalf("unexpected verification: %+v", verification)
	}
}

func TestReviewRecordDelegatesToBundleAttestationWhenAdopted(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	var out, errOut bytes.Buffer
	if code := cmdReview(root, []string{"bundle", "spec:bundle", "--seal", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("seal code=%d err=%s", code, errOut.String())
	}
	var sealed posemodel.ReviewBundle
	if err := json.Unmarshal(out.Bytes(), &sealed); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	// Cite evidence the bundle seals: an approval citing anything else is
	// refused before it is written (spec pose-attest-refuses-what-verify-rejects).
	sealedEvidence := sealed.Payload.Evidence[0].EvidenceClass + ":" + sealed.Payload.Evidence[0].ID
	args := []string{"record", "spec:bundle", "--reviewer", "agent:bundle-review", "--decision", "approved", "--evidence", sealedEvidence, "--tool", "artifact-check|-|passed|check:artifact|", "--tool", "validate|pose-mcp|passed|validation:module|", "--apply"}
	if code := cmdReview(root, args, &out, &errOut); code != 0 {
		t.Fatalf("record adapter code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	entries, err := os.ReadDir(instPath(root, "review-attestations"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("record did not write one bundle attestation: entries=%v err=%v", entries, err)
	}
}

func TestReviewAttestationWontFixCannotApproveThroughCLI(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	var out, errOut bytes.Buffer
	if code := cmdReview(root, []string{"bundle", "spec:bundle", "--seal", "--json"}, &out, &errOut); code != 0 {
		t.Fatal(errOut.String())
	}
	var bundle posemodel.ReviewBundle
	if err := json.Unmarshal(out.Bytes(), &bundle); err != nil {
		t.Fatal(err)
	}
	ref := bundle.Payload.Evidence[0].EvidenceClass + ":" + bundle.Payload.Evidence[0].ID
	out.Reset()
	errOut.Reset()
	args := []string{"attest", bundle.BundleID, "--reviewer", "agent:risk-cli", "--decision", "approved", "--evidence", ref, "--tool", "artifact-check|-|passed|check:artifact|", "--tool", "validate|pose-mcp|passed|validation:module|", "--finding", "f1|critical|wont-fix|leave unresolved|" + ref, "--apply"}
	// The verifier's refusal now comes from attest itself, and nothing is
	// written (spec pose-attest-refuses-what-verify-rejects).
	if code := cmdReview(root, args, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "unapproved or incomplete accepted risk") {
		t.Fatalf("CLI approved risk: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	if entries, _ := os.ReadDir(instPath(root, "review-attestations")); len(entries) != 0 {
		t.Fatalf("a refused approval was written: %v", entries)
	}
}

func TestReviewPlanGroupsRepeatedWarningsAndPresentsActionableToolPhases(t *testing.T) {
	t.Parallel()
	warnings := groupedReviewPlanWarnings([]string{
		"unmapped review component path:a", "unmapped review component path:b",
		"unmapped review component path:c", "unmapped review component path:d", "another warning",
	})
	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, "unmapped-review-component count=4") || strings.Contains(joined, "path:d") || !strings.Contains(joined, "another warning") {
		t.Fatalf("warnings were not grouped: %v", warnings)
	}
	tools := []posemodel.ReviewPlanTool{
		{ID: "validate", Requiredness: "required", Args: []string{"pose", "validate"}},
		{ID: "validate-duplicate", Requiredness: "required", Args: []string{"pose", "validate"}},
		{ID: "suggest", Requiredness: "recommended", Args: []string{"pose", "suggest"}},
		{ID: "review-check", Requiredness: "required", Args: []string{"pose", "review-check"}, Preconditions: []string{"review-complete"}},
	}
	actionable := actionableReviewPlanTools(tools)
	if len(actionable) != 3 || actionable[0].Phase != "required" || actionable[1].Phase != "recommended" || actionable[2].Phase != "completion-deferred" {
		t.Fatalf("unexpected actionable phases: %+v", actionable)
	}
}

func mustReviewPlan(t *testing.T, root string) posemodel.ReviewPlan {
	t.Helper()
	plan, err := posemodel.ReviewPlans(posemodel.Store{Root: root}).ReviewPlan("spec:alpha")
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestReviewAutoAttestCLI(t *testing.T) {
	t.Parallel()
	root := judgmentReviewCLIFixture(t)
	var out, errOut bytes.Buffer
	// `correctness` declares no evidence class, so no registered check reports
	// on it and auto-attest may not answer it. Before the explicit-judgment
	// contract this recorded an approved attestation citing whichever result
	// was first in the bundle (spec pose-abm-review-soundness).
	if code := cmdReviewAutoAttest(root, []string{"spec:alpha", "--apply"}, &out, &errOut); code != 1 {
		t.Fatalf("auto-attest must refuse to answer a judgment criterion: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(errOut.String(), "correctness") || !strings.Contains(errOut.String(), "awaiting a reviewer's judgment") {
		t.Fatalf("refusal must name the unanswered criterion and why: %s", errOut.String())
	}
	if atts, err := posemodel.ReviewArchiveFor(posemodel.Store{Root: root}).ListReviewAttestations(""); err != nil || len(atts) != 0 {
		t.Fatalf("a refused preparation must record nothing: attestations=%d err=%v", len(atts), err)
	}

	// The preview reports the same pendency without failing, so automation can
	// see what is owed before anyone tries to apply it.
	out.Reset()
	errOut.Reset()
	if code := cmdReviewAutoAttest(root, []string{"spec:alpha"}, &out, &errOut); code != 0 {
		t.Fatalf("auto-attest preview failed: code=%d err=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "review_attestation.complete=false") || !strings.Contains(out.String(), "review_attestation.pending=correctness|judgment|") {
		t.Fatalf("preview must report the pendency: %s", out.String())
	}

	// The reviewer answers it, and only then does the scope verify.
	out.Reset()
	errOut.Reset()
	if code := cmdReviewAttest(root, []string{"spec:alpha", "--reviewer", "agent:reviewer", "--decision", "approved",
		"--evidence", "integration:val-alpha",
		"--criterion", "correctness|passed|integration:val-alpha|negative paths were exercised against the sealed subject", "--apply"}, &out, &errOut); code != 0 {
		t.Fatalf("explicit attestation failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := cmdReviewVerify(root, []string{"spec:alpha"}, &out, &errOut); code != 0 {
		t.Fatalf("review verify failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
}

// judgmentReviewCLIFixture seals spec:alpha, whose one required criterion
// declares no evidence class and so is answerable only by a reviewer's
// judgment.
func judgmentReviewCLIFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{"schema_version":2,"enabled":true,"adopted_at":"2026-08-02","profiles":{"spec":"spec-closeout@1"},"review_bundles":true,"review_bundles_adopted_at":"2026-08-14"}`)
	writeCloseoutCLIFile(t, root, ".pose/review-profiles/spec-closeout.json", `{"schema_version":1,"id":"spec-closeout","version":1,"scope":"spec","criteria":[{"id":"correctness","description":"reviewed"}]}`)
	writeCloseoutCLIFile(t, root, ".pose/specs/alpha/spec.md", "---\nslug: alpha\nstatus: in-progress\ncreated_at: 2026-08-02\ncompleted_at:\n---\n\n# Spec: alpha\n\n## 2. Requirements\n- R1: works\n\n## 6. Validation\n\n### Requirement trace\n- R1 [satisfied] test:TestFixture\n")
	writeCloseoutCLIFile(t, root, "pose-mcp/lib.go", "package posemcp\n")
	graph := posemodel.DeliveryIntegrityGraph{
		SchemaVersion:    1,
		ProvenanceDigest: "sha256:1111111111111111111111111111111111111111111111111111111111111111",
		ChangeSets: []posemodel.ChangeSet{{
			ID: "cs-alpha", Spec: "alpha", Selector: "range:base..head",
			Base: "base", Head: "head", ResolvedBase: "base-resolved", ResolvedHead: "head-resolved",
			Paths:      []posemodel.ObservedPath{{Action: "modified", Path: "pose-mcp/lib.go"}},
			DiffDigest: "sha256:2222222222222222222222222222222222222222222222222222222222222222",
		}},
		Deliveries:        []posemodel.DeliveryTarget{{Spec: "alpha", Ref: "contract:alpha-api", Kind: "contract", ID: "alpha-api", Module: "pose-mcp", Profile: "api-contract", Entrypoint: "pose-mcp/lib.go"}},
		ValidationResults: []posemodel.DeliveryValidationResult{{ID: "val-alpha", Module: "pose-mcp", Check: "go-test", EvidenceClass: "integration", Severity: "required", Outcome: "pass", GitHead: "head-resolved", ProvenanceDigest: "sha256:1111111111111111111111111111111111111111111111111111111111111111"}},
		Reverse:           map[string][]string{"pose-mcp/lib.go": {"alpha"}},
	}
	rawGraph, _ := json.Marshal(graph)
	writeCloseoutCLIFile(t, root, ".pose/indexes/delivery-integrity.json", string(rawGraph))

	var out, errOut bytes.Buffer
	if code := cmdReviewBundle(root, []string{"spec:alpha", "--seal"}, &out, &errOut); code != 0 {
		t.Fatalf("bundle seal failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	return root
}

// TestReviewCriterionDispositionsRefuseJudgmentByOmission covers the other half
// of the same hole: this builder defaulted every criterion the reviewer did not
// mention to `passed`, so omitting a judgment criterion approved it
// (spec pose-abm-review-soundness).
func TestReviewCriterionDispositionsRefuseJudgmentByOmission(t *testing.T) {
	t.Parallel()
	plan := posemodel.ReviewPlan{Criteria: []posemodel.ReviewPlanCriterion{
		{ID: "correctness", Required: true, EvidenceClasses: []string{"integration"}},
		{ID: "operability", Required: true},
	}}
	// Omitted, it stays unanswered: the domain names it missing for an
	// approval, and a negative decision does not owe it (spec
	// pose-review-approval-domain-preflight R4, R7).
	omitted, err := reviewCriterionDispositions(plan, []string{"integration:val-alpha"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, criterion := range omitted {
		if criterion.ID == "operability" {
			t.Fatalf("omitting a judgment criterion must not default it to passed: %+v", criterion)
		}
	}
	// The mechanical one still defaults, which is the shortcut worth keeping: a
	// check answers it, and the reference it cites is a real sealed result.
	criteria, err := reviewCriterionDispositions(plan, []string{"integration:val-alpha"},
		[]string{"operability|passed|integration:val-alpha|error paths return actionable diagnostics"})
	if err != nil {
		t.Fatalf("explicit judgment must be accepted: %v", err)
	}
	if len(criteria) != 2 {
		t.Fatalf("expected both criteria, got %d", len(criteria))
	}
}

func TestPoseCloseWithLiveGitTrailerNoReport(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, "pose-mcp/z_fixture_test.go", "package main\nimport \"testing\"\nfunc TestFixture(t *testing.T) {}\n")
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	// The trace cites test:TestFixture, and a traced test must exist (spec pose-trace-test-refs-resolve).
	writeCloseoutCLIFile(t, root, "fixture_test.go", "package fixture\n\nfunc TestFixture(t *testing.T) {}\n")
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","profiles":{"spec":"spec-closeout@1"}}`)
	writeCloseoutCLIFile(t, root, ".pose/review-profiles/spec-closeout.json", `{"schema_version":1,"id":"spec-closeout","version":1,"scope":"spec","criteria":[{"id":"correctness","description":"reviewed"}]}`)
	writeCloseoutCLIFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","governed_roots":["internal"],"severities":{"action-mismatch":"error","undeclared":"error"}}`)
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","results_path":".pose/results/current.json"}`)
	writeCloseoutCLIFile(t, root, ".pose/specs/alpha/spec.md", "---\nslug: alpha\nstatus: in-progress\ncreated_at: 2026-08-03\ncompleted_at:\n---\n\n# Spec: alpha\n\n## 2. Requirements\n- R1: works\n\n## 3. Technical Plan\n\n### Artifacts\n- created: internal/feature.go\n\n## 4. Tasks\nwork\n\n## 6. Validation\n\n### Requirement trace\n- R1 [satisfied] test:TestFixture\n")
	writeCloseoutCLIFile(t, root, "README.md", "baseline\n")
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "baseline")

	writeCloseoutCLIFile(t, root, "internal/feature.go", "package internal\n")
	artifactGit(t, root, "add", "--", "internal/feature.go")
	artifactGit(t, root, "commit", "-q", "-m", "implement feature", "-m", "POSE-Spec: alpha")

	var out, errOut bytes.Buffer
	if code := cmdReviewRecord(root, []string{"spec:alpha", "--reviewer", "agent:test", "--decision", "approved", "--evidence", "check:unit", "--apply"}, &out, &errOut); code != 0 {
		t.Fatalf("review record failed: code=%d err=%s", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := cmdReviewVerify(root, []string{"spec:alpha"}, &out, &errOut); code != 0 {
		t.Fatalf("pose review verify should honor recorded review on v1 policy: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := cmdClose(root, []string{"spec:alpha"}, &out, &errOut); code != 0 {
		t.Fatalf("pose close should succeed with live git trailer without prior report history: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	state, err := posemodel.Closeouts(posemodel.Store{Root: root}).GetCloseoutState("spec:alpha")
	if err != nil || !state.Terminal {
		t.Fatalf("expected terminal closeout, got state=%+v err=%v", state, err)
	}
}

func TestUpdateMigratesReviewPolicySchemaV1ToV2(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, "pose-mcp/z_fixture_test.go", "package main\nimport \"testing\"\nfunc TestFixture(t *testing.T) {}\n")
	artifactGit(t, root, "init", "-q")
	// The fixture is in the layout this engine installs, so the update's
	// own steps, not a layout migration, are what the preview shows (spec
	// pose-instance-layout-switch R1).
	if posemodel.NewInstanceLayoutVersion() >= posemodel.LayoutVersion2 {
		writeCloseoutCLIFile(t, root, ".pose/project.json", `{"schema_version":2,"layout_version":2}`)
	}
	writeCloseoutCLIFile(t, root, ".pose/schema-version", "1\n")
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","profiles":{"spec":"spec-closeout@1"}}`)
	writeCloseoutCLIFile(t, root, ".pose/review-profiles/spec-closeout.json", `{"schema_version":1,"id":"spec-closeout","version":1,"scope":"spec","criteria":[{"id":"correctness","description":"reviewed"}]}`)

	var out, errOut bytes.Buffer
	// Dry run should announce migration
	if code := cmdUpdate(root, []string{"--dry-run", "--no-self"}, &out, &errOut); code != 0 {
		t.Fatalf("update dry-run failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "[DRY-RUN] [INFO] policy (migrated): .pose/policy/review.json (v1 -> v2)") {
		t.Fatalf("expected dry-run to announce review policy migration, got: %s", out.String())
	}

	// Real update should migrate to schema v2
	out.Reset()
	errOut.Reset()
	if code := cmdUpdate(root, []string{"--no-self"}, &out, &errOut); code != 0 {
		t.Fatalf("update failed: code=%d err=%s", code, errOut.String())
	}

	store := posemodel.Store{Root: root}
	policy, err := posemodel.ReviewSettingsFor(store.Root, store.FS).GetReviewPolicy()
	if err != nil {
		t.Fatalf("GetReviewPolicy failed: %v", err)
	}
	if policy.SchemaVersion != 2 || !policy.ComponentAware || !policy.ReviewBundles {
		t.Fatalf("review policy not upgraded to schema v2 with component_aware and review_bundles: %+v", policy)
	}
}

func TestReviewBundleSealAndCloseoutForDocOnlySpecWithNoDeliveryTargets(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, "pose-mcp/z_fixture_test.go", "package main\nimport \"testing\"\nfunc TestFixture(t *testing.T) {}\n")
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	// The trace cites test:TestFixture, and a traced test must exist (spec pose-trace-test-refs-resolve).
	writeCloseoutCLIFile(t, root, "fixture_test.go", "package fixture\n\nfunc TestFixture(t *testing.T) {}\n")

	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{
  "schema_version": 2,
  "enabled": true,
  "adopted_at": "2026-08-02",
  "profiles": {"spec": "spec-closeout@2"},
  "reviewer_independence": {"spec": "same-actor-separate-execution"},
  "component_aware": true,
  "component_aware_adopted_at": "2026-08-13",
  "review_bundles": true,
  "review_bundles_adopted_at": "2026-08-13",
  "unmapped_component_behavior": "warning",
  "overlay_profiles": ["frontend-review@1", "backend-review@1"]
}`)
	writeCloseoutCLIFile(t, root, ".pose/review-profiles/spec-closeout.json", `{
  "schema_version": 2,
  "id": "spec-closeout",
  "version": 2,
  "scope": "spec",
  "criteria": [
    {"id": "correctness", "description": "reviewed", "evidence_classes": ["unit"]},
    {"id": "delivery-verification", "description": "verified", "evidence_classes": ["build", "unit", "integration", "e2e"]}
  ],
  "tools": [
    {"id": "review-check", "requiredness": "required", "criteria": ["correctness", "delivery-verification"]},
    {"id": "validate", "requiredness": "required", "evidence_classes": ["build", "unit", "integration", "e2e"], "criteria": ["delivery-verification"], "preconditions": ["delivery-target-declared"]}
  ]
}`)
	writeCloseoutCLIFile(t, root, ".pose/review-profiles/backend-review.json", `{"schema_version":2,"id":"backend-review","version":1,"scope":"spec","selectors":{"languages":["go"]},"criteria":[{"id":"backend-contracts","description":"contracts","rules":["backend-go"],"evidence_classes":["integration"]}],"tools":[{"id":"assess-integrate","requiredness":"recommended","criteria":["backend-contracts"]}]}`)
	writeCloseoutCLIFile(t, root, ".pose/review-profiles/frontend-review.json", `{"schema_version":2,"id":"frontend-review","version":1,"scope":"spec","selectors":{"languages":["javascript"]},"criteria":[{"id":"frontend-user-visible-behavior","description":"ui","rules":["frontend-react"],"evidence_classes":["unit"]}],"tools":[{"id":"surface-check","requiredness":"recommended","evidence_classes":["reachability"],"criteria":["frontend-user-visible-behavior"],"preconditions":["delivery-target-declared"]}]}`)
	writeCloseoutCLIFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","governed_roots":[".pose/adr"],"severities":{"action-mismatch":"error","undeclared":"error"}}`)
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","results_path":".pose/results/current.json"}`)
	writeCloseoutCLIFile(t, root, ".pose/rules/security.md", "# Security\n")
	writeCloseoutCLIFile(t, root, ".pose/rules/documentation-style.md", "# Docs\n")

	// Doc-only / ADR spec with Delivery targets: none
	writeCloseoutCLIFile(t, root, ".pose/specs/adr-doc/spec.md", `---
slug: adr-doc
status: in-progress
created_at: 2026-08-22
completed_at:
---

# Spec: ADR Doc

## 2. Requirements
- R1: Architecture documented in ADR.

## 3. Technical Plan

### Artifacts
- created: .pose/adr/0001-architecture-baseline.md

### Delivery targets
Nenhum

## 4. Tasks
- [x] Document ADR.

## 6. Validation

### Requirement trace
- R1 [satisfied] test:TestFixture
`)
	writeCloseoutCLIFile(t, root, "README.md", "baseline\n")
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "baseline")

	// Create ADR artifact and commit with POSE-Spec trailer
	writeCloseoutCLIFile(t, root, ".pose/adr/0001-architecture-baseline.md", "# ADR 0001: Baseline\n")
	artifactGit(t, root, "add", "--", ".pose/adr/0001-architecture-baseline.md")
	artifactGit(t, root, "commit", "-q", "-m", "docs(adr): document baseline architecture", "-m", "POSE-Spec: adr-doc")

	var out, errOut bytes.Buffer
	// Step 1: artifact-check
	if code := cmdArtifactCheck(root, []string{"--spec", "adr-doc", "--strict"}, &out, &errOut); code != 0 {
		t.Fatalf("artifact-check failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	// Establish the current generation before the review baseline is sealed.
	publishReviewCLIIndexFixture(t, root)

	// Step 2: review bundle seal
	out.Reset()
	errOut.Reset()
	if code := cmdReviewBundle(root, []string{"spec:adr-doc", "--seal"}, &out, &errOut); code != 0 {
		t.Fatalf("review bundle seal failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}

	// Step 3: auto-attest
	out.Reset()
	errOut.Reset()
	if code := cmdReviewAutoAttest(root, []string{"spec:adr-doc", "--apply"}, &out, &errOut); code != 0 {
		t.Fatalf("auto-attest failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}

	// Step 4: review verify
	out.Reset()
	errOut.Reset()
	if code := cmdReviewVerify(root, []string{"spec:adr-doc"}, &out, &errOut); code != 0 {
		t.Fatalf("review verify failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}

	// Step 5: pose close
	out.Reset()
	errOut.Reset()
	if code := cmdClose(root, []string{"spec:adr-doc"}, &out, &errOut); code != 0 {
		t.Fatalf("pose close failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	state, err := posemodel.Closeouts(posemodel.Store{Root: root}).GetCloseoutState("spec:adr-doc")
	if err != nil || !state.Terminal {
		t.Fatalf("expected terminal closeout for doc-only spec, got: %+v err=%v", state, err)
	}
}

func TestReviewBundleSealSingleModuleRootFilesAndManifests(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, "pose-mcp/z_fixture_test.go", "package main\nimport \"testing\"\nfunc TestFixture(t *testing.T) {}\n")
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	// The trace cites test:TestFixture, and a traced test must exist (spec pose-trace-test-refs-resolve).
	writeCloseoutCLIFile(t, root, "fixture_test.go", "package fixture\n\nfunc TestFixture(t *testing.T) {}\n")

	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{
  "schema_version": 2,
  "enabled": true,
  "adopted_at": "2026-08-02",
  "profiles": {"spec": "spec-closeout@2"},
  "reviewer_independence": {"spec": "same-actor-separate-execution"},
  "component_aware": true,
  "component_aware_adopted_at": "2026-08-13",
  "review_bundles": true,
  "review_bundles_adopted_at": "2026-08-13",
  "unmapped_component_behavior": "warning"
}`)
	writeCloseoutCLIFile(t, root, ".pose/review-profiles/spec-closeout.json", `{
  "schema_version": 2,
  "id": "spec-closeout",
  "version": 2,
  "scope": "spec",
  "criteria": [
    {"id": "correctness", "description": "reviewed", "evidence_classes": ["unit"]},
    {"id": "delivery-verification", "description": "verified", "evidence_classes": ["build", "unit", "integration", "e2e"]}
  ],
  "tools": [
    {"id": "review-check", "requiredness": "required", "criteria": ["correctness", "delivery-verification"]}
  ]
}`)
	writeCloseoutCLIFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","governed_roots":["cmd","internal"],"severities":{"action-mismatch":"error","undeclared":"error"}}`)
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","results_path":".pose/results/current.json"}`)
	writeCloseoutCLIFile(t, root, ".pose/rules/security.md", "# Security\n")
	writeCloseoutCLIFile(t, root, ".pose/rules/documentation-style.md", "# Docs\n")

	// Single module Go repo with go.mod, PROJECT.md, package.json, and .gitignore at root
	writeCloseoutCLIFile(t, root, "go.mod", "module example.com/mycli\n\ngo 1.22\n")
	writeCloseoutCLIFile(t, root, "README.md", "baseline\n")
	writeCloseoutCLIFile(t, root, ".pose/specs/my-feature.md", `---
slug: my-feature
status: in-progress
created_at: 2026-08-22
completed_at:
---

# Spec: My Feature

## 2. Requirements
- R1: Root CLI configuration and project overview.

## 3. Technical Plan

### Artifacts
- modified: go.mod
- created: PROJECT.md
- created: package.json
- created: .gitignore

### Delivery targets
Nenhum

## 4. Tasks
- [x] Configure root manifests.

## 6. Validation

### Requirement trace
- R1 [satisfied] test:TestFixture
`)
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "baseline")

	// Modify go.mod, create PROJECT.md, package.json, and .gitignore
	writeCloseoutCLIFile(t, root, "go.mod", "module example.com/mycli\n\ngo 1.22\n\nrequire github.com/spf13/cobra v1.8.0\n")
	writeCloseoutCLIFile(t, root, "PROJECT.md", "# My CLI\n")
	writeCloseoutCLIFile(t, root, "package.json", `{"name":"mycli"}`)
	writeCloseoutCLIFile(t, root, ".gitignore", "*.o\n")

	artifactGit(t, root, "add", "--", "go.mod", "PROJECT.md", "package.json", ".gitignore")
	artifactGit(t, root, "commit", "-q", "-m", "feat: add root files and manifests", "-m", "POSE-Spec: my-feature")

	var out, errOut bytes.Buffer
	// Step 1: artifact-check
	if code := cmdArtifactCheck(root, []string{"--spec", "my-feature", "--strict"}, &out, &errOut); code != 0 {
		t.Fatalf("artifact-check failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	// Establish the current generation before the review baseline is sealed.
	publishReviewCLIIndexFixture(t, root)

	// Step 2: review bundle seal
	out.Reset()
	errOut.Reset()
	if code := cmdReviewBundle(root, []string{"spec:my-feature", "--seal"}, &out, &errOut); code != 0 {
		t.Fatalf("review bundle seal failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}

	// Step 3: auto-attest
	out.Reset()
	errOut.Reset()
	if code := cmdReviewAutoAttest(root, []string{"spec:my-feature", "--apply"}, &out, &errOut); code != 0 {
		t.Fatalf("auto-attest failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}

	// Step 4: review verify
	out.Reset()
	errOut.Reset()
	if code := cmdReviewVerify(root, []string{"spec:my-feature"}, &out, &errOut); code != 0 {
		t.Fatalf("review verify failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}

	// Step 5: pose close
	out.Reset()
	errOut.Reset()
	if code := cmdClose(root, []string{"spec:my-feature"}, &out, &errOut); code != 0 {
		t.Fatalf("pose close failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	state, err := posemodel.Closeouts(posemodel.Store{Root: root}).GetCloseoutState("spec:my-feature")
	if err != nil || !state.Terminal {
		t.Fatalf("expected terminal closeout for single-module spec with root files, got: %+v err=%v", state, err)
	}
}

func TestReviewBundleSealSingleModuleSubdirectoryDeliveryTarget(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, "pose-mcp/z_fixture_test.go", "package main\nimport \"testing\"\nfunc TestFixture(t *testing.T) {}\n")
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	// The trace cites test:TestFixture, and a traced test must exist (spec pose-trace-test-refs-resolve).
	writeCloseoutCLIFile(t, root, "fixture_test.go", "package fixture\n\nfunc TestFixture(t *testing.T) {}\n")

	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{
  "schema_version": 2,
  "enabled": true,
  "adopted_at": "2026-08-02",
  "profiles": {"spec": "spec-closeout@2"},
  "reviewer_independence": {"spec": "same-actor-separate-execution"},
  "component_aware": true,
  "component_aware_adopted_at": "2026-08-13",
  "review_bundles": true,
  "review_bundles_adopted_at": "2026-08-13",
  "unmapped_component_behavior": "warning"
}`)
	writeCloseoutCLIFile(t, root, ".pose/review-profiles/spec-closeout.json", `{
  "schema_version": 2,
  "id": "spec-closeout",
  "version": 2,
  "scope": "spec",
  "criteria": [
    {"id": "correctness", "description": "reviewed", "evidence_classes": ["unit"]},
    {"id": "delivery-verification", "description": "verified", "evidence_classes": ["build", "unit", "integration", "e2e"]}
  ],
  "tools": [
    {"id": "review-check", "requiredness": "required", "criteria": ["correctness", "delivery-verification"]}
  ]
}`)
	writeCloseoutCLIFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","governed_roots":["cmd","internal"],"severities":{"action-mismatch":"error","undeclared":"error"}}`)
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","results_path":".pose/results/current.json"}`)
	writeCloseoutCLIFile(t, root, ".pose/indexes/validation-matrix.json", `{
  "schema_version": 2,
  "deliveryProfiles": {
    "api-contract": {
      "kind": "contract",
      "required_evidence_classes": ["integration"]
    }
  }
}`)
	writeCloseoutCLIFile(t, root, ".pose/rules/security.md", "# Security\n")
	writeCloseoutCLIFile(t, root, ".pose/rules/documentation-style.md", "# Docs\n")

	// Single module Go repo with go.mod at root
	writeCloseoutCLIFile(t, root, "go.mod", "module example.com/mycli\n\ngo 1.22\n")
	writeCloseoutCLIFile(t, root, "README.md", "baseline\n")
	writeCloseoutCLIFile(t, root, ".pose/specs/my-contract-spec.md", `---
slug: my-contract-spec
status: in-progress
created_at: 2026-08-22
completed_at:
delivers: contract:my-contract
---

# Spec: My Contract Spec

## 2. Requirements
- R1: Root CLI works.

## 3. Technical Plan

### Artifacts
- created: internal/mypkg/lib.go
- created: cmd/myapp/main.go

### Delivery targets
- contract:my-contract module:internal/mypkg profile:api-contract entrypoint:cmd/myapp/main.go

## 4. Tasks
- [x] Implement contract and entrypoint.

## 6. Validation

### Requirement trace
- R1 [satisfied] test:TestFixture
`)
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "baseline")

	// Implement artifacts
	writeCloseoutCLIFile(t, root, "internal/mypkg/lib.go", "package mypkg\nfunc Do() {}\n")
	writeCloseoutCLIFile(t, root, "cmd/myapp/main.go", "package main\nfunc main() {}\n")

	artifactGit(t, root, "add", "--", "internal/mypkg/lib.go", "cmd/myapp/main.go")
	artifactGit(t, root, "commit", "-q", "-m", "feat: add mypkg and myapp", "-m", "POSE-Spec: my-contract-spec")

	headRaw, _ := delivery.DirectOutput(root, 1024, "rev-parse", "HEAD")
	headSha := strings.TrimSpace(string(headRaw))

	// Single-module pose validate records checks under module "."
	writeCloseoutCLIFile(t, root, ".pose/results/current.json", fmt.Sprintf(`{
  "schema_version": 1,
  "git_head": %q,
  "generated_at": "2026-08-22T00:00:00Z",
  "provenance_digest": "sha256:1111111111111111111111111111111111111111111111111111111111111111",
  "checks": [
    {"id": "test-root", "module": ".", "name": "go-test", "evidence_class": "integration", "severity": "required", "outcome": "pass"},
    {"id": "unit-root", "module": ".", "name": "go-unit", "evidence_class": "unit", "severity": "required", "outcome": "pass"}
  ]
}`, headSha))

	var out, errOut bytes.Buffer
	// Step 1: artifact-check
	if code := cmdArtifactCheck(root, []string{"--spec", "my-contract-spec", "--strict"}, &out, &errOut); code != 0 {
		t.Fatalf("artifact-check failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	// Establish the current generation before the review baseline is sealed.
	publishReviewCLIIndexFixture(t, root)

	// Step 2: review bundle seal
	out.Reset()
	errOut.Reset()
	if code := cmdReviewBundle(root, []string{"spec:my-contract-spec", "--seal"}, &out, &errOut); code != 0 {
		t.Fatalf("review bundle seal failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}

	// Step 3: auto-attest
	out.Reset()
	errOut.Reset()
	if code := cmdReviewAutoAttest(root, []string{"spec:my-contract-spec", "--apply"}, &out, &errOut); code != 0 {
		t.Fatalf("auto-attest failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}

	// Step 4: review verify
	out.Reset()
	errOut.Reset()
	if code := cmdReviewVerify(root, []string{"spec:my-contract-spec"}, &out, &errOut); code != 0 {
		t.Fatalf("review verify failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}

	// Step 5: pose close
	out.Reset()
	errOut.Reset()
	if code := cmdClose(root, []string{"spec:my-contract-spec"}, &out, &errOut); code != 0 {
		t.Fatalf("pose close failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	state, err := posemodel.Closeouts(posemodel.Store{Root: root}).GetCloseoutState("spec:my-contract-spec")
	if err != nil || !state.Terminal {
		t.Fatalf("expected terminal closeout for single-module spec with subdirectory target, got: %+v err=%v", state, err)
	}
}

// Spec pose-validate-carry-report-and-closeout-coverage R3: a canonical
// record whose check was carried from an earlier head is sealed, verified and
// closed, its carried evidence judged at the head it ran at.
func TestACarriedRecordIsSealedVerifiedAndClosed(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, "pose-mcp/z_fixture_test.go", "package main\nimport \"testing\"\nfunc TestFixture(t *testing.T) {}\n")
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	// The trace cites test:TestFixture, and a traced test must exist (spec pose-trace-test-refs-resolve).
	writeCloseoutCLIFile(t, root, "fixture_test.go", "package fixture\n\nfunc TestFixture(t *testing.T) {}\n")

	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{
  "schema_version": 2,
  "enabled": true,
  "adopted_at": "2026-08-02",
  "profiles": {"spec": "spec-closeout@2"},
  "reviewer_independence": {"spec": "same-actor-separate-execution"},
  "component_aware": true,
  "component_aware_adopted_at": "2026-08-13",
  "review_bundles": true,
  "review_bundles_adopted_at": "2026-08-13",
  "unmapped_component_behavior": "warning"
}`)
	writeCloseoutCLIFile(t, root, ".pose/review-profiles/spec-closeout.json", `{
  "schema_version": 2,
  "id": "spec-closeout",
  "version": 2,
  "scope": "spec",
  "criteria": [
    {"id": "correctness", "description": "reviewed", "evidence_classes": ["unit"]},
    {"id": "delivery-verification", "description": "verified", "evidence_classes": ["build", "unit", "integration", "e2e"]}
  ],
  "tools": [
    {"id": "review-check", "requiredness": "required", "criteria": ["correctness", "delivery-verification"]}
  ]
}`)
	writeCloseoutCLIFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","governed_roots":["cmd","internal"],"severities":{"action-mismatch":"error","undeclared":"error"}}`)
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","results_path":".pose/results/current.json"}`)
	writeCloseoutCLIFile(t, root, ".pose/indexes/validation-matrix.json", `{
  "schema_version": 2,
  "deliveryProfiles": {
    "api-contract": {
      "kind": "contract",
      "required_evidence_classes": ["integration"]
    }
  }
}`)
	writeCloseoutCLIFile(t, root, ".pose/rules/security.md", "# Security\n")
	writeCloseoutCLIFile(t, root, ".pose/rules/documentation-style.md", "# Docs\n")

	// Single module Go repo with go.mod at root
	writeCloseoutCLIFile(t, root, "go.mod", "module example.com/mycli\n\ngo 1.22\n")
	writeCloseoutCLIFile(t, root, "README.md", "baseline\n")
	writeCloseoutCLIFile(t, root, ".pose/specs/my-contract-spec.md", `---
slug: my-contract-spec
status: in-progress
created_at: 2026-08-22
completed_at:
delivers: contract:my-contract
---

# Spec: My Contract Spec

## 2. Requirements
- R1: Root CLI works.

## 3. Technical Plan

### Artifacts
- created: internal/mypkg/lib.go
- created: cmd/myapp/main.go

### Delivery targets
- contract:my-contract module:internal/mypkg profile:api-contract entrypoint:cmd/myapp/main.go

## 4. Tasks
- [x] Implement contract and entrypoint.

## 6. Validation

### Requirement trace
- R1 [satisfied] test:TestFixture
`)
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "baseline")

	// Implement artifacts
	writeCloseoutCLIFile(t, root, "internal/mypkg/lib.go", "package mypkg\nfunc Do() {}\n")
	writeCloseoutCLIFile(t, root, "cmd/myapp/main.go", "package main\nfunc main() {}\n")

	artifactGit(t, root, "add", "--", "internal/mypkg/lib.go", "cmd/myapp/main.go")
	artifactGit(t, root, "commit", "-q", "-m", "feat: add mypkg and myapp", "-m", "POSE-Spec: my-contract-spec")

	// The unit check ran at the feature commit; a later commit of the spec
	// recorded the result and carried it, as validate --carry does.
	baseRaw, _ := delivery.DirectOutput(root, 1024, "rev-parse", "HEAD")
	baseSha := strings.TrimSpace(string(baseRaw))
	artifactGit(t, root, "commit", "-q", "--allow-empty", "-m", "chore: record the matrix", "-m", "POSE-Spec: my-contract-spec")
	headRaw, _ := delivery.DirectOutput(root, 1024, "rev-parse", "HEAD")
	headSha := strings.TrimSpace(string(headRaw))

	// Single-module pose validate records checks under module "."
	writeCloseoutCLIFile(t, root, ".pose/results/current.json", fmt.Sprintf(`{
  "schema_version": 1,
  "git_head": %q,
  "generated_at": "2026-08-22T00:00:00Z",
  "provenance_digest": "sha256:1111111111111111111111111111111111111111111111111111111111111111",
  "checks": [
    {"id": "test-root", "module": ".", "name": "go-test", "evidence_class": "integration", "severity": "required", "outcome": "pass"},
    {"id": "unit-root", "module": ".", "name": "go-unit", "evidence_class": "unit", "severity": "required", "outcome": "pass", "carried_from": %q, "carried_generated_at": "2026-08-21T00:00:00Z"}
  ]
}`, headSha, baseSha))

	var out, errOut bytes.Buffer
	// Step 1: artifact-check
	if code := cmdArtifactCheck(root, []string{"--spec", "my-contract-spec", "--strict"}, &out, &errOut); code != 0 {
		t.Fatalf("artifact-check failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	// Establish the current generation before the review baseline is sealed.
	publishReviewCLIIndexFixture(t, root)

	// Step 2: review bundle seal
	out.Reset()
	errOut.Reset()
	if code := cmdReviewBundle(root, []string{"spec:my-contract-spec", "--seal"}, &out, &errOut); code != 0 {
		t.Fatalf("review bundle seal failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}

	// The carried check is sealed at the head it ran at, not the record's.
	bundle, err := posemodel.Bundles(posemodel.Store{Root: root}).CurrentReviewBundle("spec:my-contract-spec")
	if err != nil || bundle == nil {
		t.Fatalf("no sealed bundle: %v", err)
	}
	found := false
	for _, ev := range bundle.Payload.Evidence {
		if ev.Check == "go-unit" {
			found = true
			if ev.GitHead != baseSha || posemodel.ReviewEvidenceObservationForSubject(bundle.Payload.Subject, ev) != "carried-forward" {
				t.Fatalf("the carried evidence is judged at %s (%s), not at %s", ev.GitHead, posemodel.ReviewEvidenceObservationForSubject(bundle.Payload.Subject, ev), baseSha)
			}
		}
	}
	if !found {
		raw, _ := json.Marshal(bundle.Payload.Evidence)
		t.Fatalf("the carried check was not sealed: %s", raw)
	}
	// Step 3: auto-attest
	out.Reset()
	errOut.Reset()
	if code := cmdReviewAutoAttest(root, []string{"spec:my-contract-spec", "--apply"}, &out, &errOut); code != 0 {
		t.Fatalf("auto-attest failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}

	// Step 4: review verify
	out.Reset()
	errOut.Reset()
	if code := cmdReviewVerify(root, []string{"spec:my-contract-spec"}, &out, &errOut); code != 0 {
		t.Fatalf("review verify failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}

	// Step 5: pose close
	out.Reset()
	errOut.Reset()
	if code := cmdClose(root, []string{"spec:my-contract-spec"}, &out, &errOut); code != 0 {
		t.Fatalf("pose close failed: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	// closeout-check itself judges the closed scope (review round 1, N2).
	out.Reset()
	errOut.Reset()
	if code := cmdCloseoutCheck(root, []string{"spec:my-contract-spec"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "closeout.terminal=true") {
		t.Fatalf("closeout-check over a carried record: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	state, err := posemodel.Closeouts(posemodel.Store{Root: root}).GetCloseoutState("spec:my-contract-spec")
	if err != nil || !state.Terminal {
		t.Fatalf("expected terminal closeout over a carried record, got: %+v err=%v", state, err)
	}
}

// Spec pose-review-subject-includes-its-index R1, R2, R4: a record committed
// with the trailer and an index committed after it without one seal a subject
// whose checkout head is the index commit, and the sealed checkout attributes
// the record's evidence; R3: a material change after the subject keeps
// today's head.
func TestTheSealedCheckoutIncludesTheIndexAfterTheRecord(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, "pose-mcp/z_fixture_test.go", "package main\nimport \"testing\"\nfunc TestFixture(t *testing.T) {}\n")
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	// The trace cites test:TestFixture, and a traced test must exist (spec pose-trace-test-refs-resolve).
	writeCloseoutCLIFile(t, root, "fixture_test.go", "package fixture\n\nfunc TestFixture(t *testing.T) {}\n")

	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{
  "schema_version": 2,
  "enabled": true,
  "adopted_at": "2026-08-02",
  "profiles": {"spec": "spec-closeout@2"},
  "reviewer_independence": {"spec": "same-actor-separate-execution"},
  "component_aware": true,
  "component_aware_adopted_at": "2026-08-13",
  "review_bundles": true,
  "review_bundles_adopted_at": "2026-08-13",
  "unmapped_component_behavior": "warning"
}`)
	writeCloseoutCLIFile(t, root, ".pose/review-profiles/spec-closeout.json", `{
  "schema_version": 2,
  "id": "spec-closeout",
  "version": 2,
  "scope": "spec",
  "criteria": [
    {"id": "correctness", "description": "reviewed", "evidence_classes": ["unit"]},
    {"id": "delivery-verification", "description": "verified", "evidence_classes": ["build", "unit", "integration", "e2e"]}
  ],
  "tools": [
    {"id": "review-check", "requiredness": "required", "criteria": ["correctness", "delivery-verification"]}
  ]
}`)
	writeCloseoutCLIFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","governed_roots":["cmd","internal"],"severities":{"action-mismatch":"error","undeclared":"error"}}`)
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","results_path":".pose/results/current.json"}`)
	writeCloseoutCLIFile(t, root, ".pose/indexes/validation-matrix.json", `{
  "schema_version": 2,
  "deliveryProfiles": {
    "api-contract": {
      "kind": "contract",
      "required_evidence_classes": ["integration"]
    }
  }
}`)
	writeCloseoutCLIFile(t, root, ".pose/rules/security.md", "# Security\n")
	writeCloseoutCLIFile(t, root, ".pose/rules/documentation-style.md", "# Docs\n")

	// Single module Go repo with go.mod at root
	writeCloseoutCLIFile(t, root, "go.mod", "module example.com/mycli\n\ngo 1.22\n")
	writeCloseoutCLIFile(t, root, "README.md", "baseline\n")
	writeCloseoutCLIFile(t, root, ".pose/specs/my-contract-spec.md", `---
slug: my-contract-spec
status: in-progress
created_at: 2026-08-22
completed_at:
delivers: contract:my-contract
---

# Spec: My Contract Spec

## 2. Requirements
- R1: Root CLI works.

## 3. Technical Plan

### Artifacts
- created: internal/mypkg/lib.go
- created: cmd/myapp/main.go

### Delivery targets
- contract:my-contract module:internal/mypkg profile:api-contract entrypoint:cmd/myapp/main.go

## 4. Tasks
- [x] Implement contract and entrypoint.

## 6. Validation

### Requirement trace
- R1 [satisfied] test:TestFixture
`)
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "baseline")

	// Implement artifacts
	writeCloseoutCLIFile(t, root, "internal/mypkg/lib.go", "package mypkg\nfunc Do() {}\n")
	writeCloseoutCLIFile(t, root, "cmd/myapp/main.go", "package main\nfunc main() {}\n")

	artifactGit(t, root, "add", "--", "internal/mypkg/lib.go", "cmd/myapp/main.go")
	artifactGit(t, root, "commit", "-q", "-m", "feat: add mypkg and myapp", "-m", "POSE-Spec: my-contract-spec")

	headRaw, _ := delivery.DirectOutput(root, 1024, "rev-parse", "HEAD")
	featureSha := strings.TrimSpace(string(headRaw))
	// The component map is governance, so it is committed before the record:
	// only derived records may follow the subject head.
	publishReviewCLIIndexFixture(t, root)
	artifactGit(t, root, "add", "-A", "--", ".pose/indexes")
	artifactGit(t, root, "commit", "-q", "--allow-empty", "-m", "chore: index the components")
	writeCloseoutCLIFile(t, root, ".pose/results/current.json", fmt.Sprintf(`{
  "schema_version": 1,
  "git_head": %q,
  "generated_at": "2026-08-22T00:00:00Z",
  "provenance_digest": "sha256:1111111111111111111111111111111111111111111111111111111111111111",
  "checks": [
    {"id": "unit-root", "module": ".", "name": "go-unit", "evidence_class": "unit", "severity": "required", "outcome": "pass"}
  ]
}`, featureSha))
	artifactGit(t, root, "add", "--", ".pose/results/current.json")
	artifactGit(t, root, "commit", "-q", "-m", "chore: record the matrix", "-m", "POSE-Spec: my-contract-spec")
	recordRaw, _ := delivery.DirectOutput(root, 1024, "rev-parse", "HEAD")
	recordSha := strings.TrimSpace(string(recordRaw))
	var acOut, acErr bytes.Buffer
	if code := cmdArtifactCheck(root, []string{"--spec", "my-contract-spec", "--strict"}, &acOut, &acErr); code != 0 {
		t.Fatalf("artifact-check: code=%d out=%s err=%s", code, acOut.String(), acErr.String())
	}
	publishReviewCLIIndexFixture(t, root)
	// The index commit also rewrites the attributed record, a derived record
	// the materialization check must leave out at the checkout head.
	if raw, err := os.ReadFile(instPath(root, "results/current.json")); err == nil {
		writeCloseoutCLIFile(t, root, ".pose/results/current.json", string(raw)+"\n")
	}
	artifactGit(t, root, "add", "-A", "--", ".pose/indexes", ".pose/results")
	artifactGit(t, root, "commit", "-q", "--allow-empty", "-m", "chore: index the matrix")
	indexRaw, _ := delivery.DirectOutput(root, 1024, "rev-parse", "HEAD")
	indexSha := strings.TrimSpace(string(indexRaw))
	var out, errOut bytes.Buffer
	if code := cmdReviewBundle(root, []string{"spec:my-contract-spec", "--seal"}, &out, &errOut); code != 0 {
		t.Fatalf("seal: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	bundle, err := posemodel.Bundles(posemodel.Store{Root: root}).CurrentReviewBundle("spec:my-contract-spec")
	if err != nil || bundle == nil {
		t.Fatalf("no sealed bundle: %v", err)
	}
	if bundle.Payload.Subject.Head != recordSha || bundle.Payload.Subject.CheckoutHead != indexSha || bundle.CheckoutCommit() != indexSha {
		t.Fatalf("subject head %s checkout head %s, want %s and %s", bundle.Payload.Subject.Head, bundle.Payload.Subject.CheckoutHead, recordSha, indexSha)
	}
	// Committing the sealed bundle moves the checkout head, and the bundle
	// still represents the scope's semantic inputs: the checkout head is in no
	// digest the match compares (closeout of round 3).
	artifactGit(t, root, "add", "-A", "--", ".pose/review-bundles")
	artifactGit(t, root, "commit", "-q", "-m", "chore: record the bundle")
	if v, err := posemodel.Verification(posemodel.Store{Root: root}).VerifyReviewBundle("spec:my-contract-spec"); err != nil || v.Bundle == nil || v.Bundle.BundleID != bundle.BundleID {
		t.Fatalf("a committed record superseded the sealed bundle: %v %+v", err, v.Blockers)
	}
	artifactGit(t, root, "reset", "-q", "--soft", "HEAD~1")
	artifactGit(t, root, "reset", "-q")
	// The dispatch makes its sealed checkout at that commit (R2).
	// A run of it is made, interrupted and resumed at that commit, and its
	// records still govern (review round 1, N4).
	writeReviewers(t, root, map[string]posemodel.ReviewerAdapter{"fake": {
		Command: []string{"sh", "-c", "pwd > \"$1\"; printf 'session: fixture-private-session\\n'; exit 75", "sh", filepath.Join(t.TempDir(), "pwd")},
		Vendor:  "fixture", Model: "fixture",
		Limit:   &posemodel.ReviewerLimit{ExitCodes: []int{75}},
		Session: &posemodel.ReviewerSession{Pattern: `session: (\S+)`},
		Resume:  &posemodel.ReviewerResume{Command: []string{"sh", "-c", "printf 'decision: approved\\n'", "sh", "{session}"}},
	}})
	store := posemodel.Store{Root: root}
	plan, err := posemodel.DispatchPlans(store).PlanReviewDispatch(bundle.BundleID, "review", "", "fake", "check the checkout commit")
	if err != nil || plan.SealedCommit != indexSha {
		t.Fatalf("the dispatch's sealed commit is %q (%v), want %s", plan.SealedCommit, err, indexSha)
	}
	first, _ := posemodel.DispatchRuns(store).RunReviewDispatch(plan, time.Now)
	if first.Status != posemodel.ReviewRunInterrupted || first.SealedCommit != indexSha {
		t.Fatalf("the first run: status=%s sealed=%s failure=%s", first.Status, first.SealedCommit, first.Failure)
	}
	resume, err := posemodel.DispatchPlans(store).PlanReviewResume(first.RunID)
	if err != nil {
		t.Fatalf("a run of a bundle with a checkout head cannot be resumed: %v", err)
	}
	second, err := posemodel.DispatchRuns(store).RunReviewDispatch(resume, time.Now)
	if err != nil || second.Status != posemodel.ReviewRunCompleted || second.SealedCommit != indexSha {
		t.Fatalf("the resumed run: %v status=%s sealed=%s failure=%s", err, second.Status, second.SealedCommit, second.Failure)
	}
	recorded, err := posemodel.ReviewRuns(store).LoadProvenanceReviewRun(second.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if why := posemodel.Provenance(store).ReviewRunStillGoverns(recorded); why != "" {
		t.Fatalf("the resumed run no longer governs: %s", why)
	}
	// An edited checkout head off the subject's line is refused where it is
	// used (review round 1, N6).
	artifactGit(t, root, "checkout", "-q", "-b", "edited", recordSha)
	writeCloseoutCLIFile(t, root, "internal/mypkg/extra.go", "package mypkg\n")
	artifactGit(t, root, "add", "--", "internal/mypkg/extra.go")
	artifactGit(t, root, "commit", "-q", "-m", "an extra source file")
	editedRaw, _ := delivery.DirectOutput(root, 1024, "rev-parse", "HEAD")
	edited := strings.TrimSpace(string(editedRaw))
	artifactGit(t, root, "checkout", "-q", "-")
	bundlePath := filepath.Join(instPath(root, "review-bundles"), bundle.BundleID+".json")
	raw, err := os.ReadFile(bundlePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bundlePath, []byte(strings.Replace(string(raw), indexSha, edited, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := posemodel.DispatchPlans(store).PlanReviewDispatch(bundle.BundleID, "review", "", "fake", "an edited checkout head"); err == nil || !strings.Contains(err.Error(), "checkout head") {
		t.Fatalf("an edited checkout head was used: %v", err)
	}
	// The checkout made at that commit attributes the record's evidence.
	wt := filepath.Join(t.TempDir(), "sealed")
	artifactGit(t, root, "worktree", "add", "-q", "--detach", wt, bundle.CheckoutCommit())
	prepared, err := posemodel.Bundles(posemodel.Store{Root: wt}).PrepareReviewBundle("spec:my-contract-spec")
	if err != nil {
		t.Fatal(err)
	}
	if blockers := strings.Join(prepared.Blockers, ";"); strings.Contains(blockers, "no passed structured validation evidence") {
		t.Fatalf("the sealed checkout does not attribute the record: %s", blockers)
	}
}

func TestReviewVerifyScopeIsolationFromUnrelatedCorruptedBundle(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, "pose-mcp/z_fixture_test.go", "package main\nimport \"testing\"\nfunc TestFixture(t *testing.T) {}\n")
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	// The trace cites test:TestFixture, and a traced test must exist (spec pose-trace-test-refs-resolve).
	writeCloseoutCLIFile(t, root, "fixture_test.go", "package fixture\n\nfunc TestFixture(t *testing.T) {}\n")

	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{
  "schema_version": 2,
  "enabled": true,
  "adopted_at": "2026-08-02",
  "profiles": {"spec": "spec-closeout@2"},
  "reviewer_independence": {"spec": "same-actor-separate-execution"},
  "component_aware": true,
  "component_aware_adopted_at": "2026-08-13",
  "review_bundles": true,
  "review_bundles_adopted_at": "2026-08-13",
  "unmapped_component_behavior": "warning"
}`)
	writeCloseoutCLIFile(t, root, ".pose/review-profiles/spec-closeout.json", `{
  "schema_version": 2,
  "id": "spec-closeout",
  "version": 2,
  "scope": "spec",
  "criteria": [
    {"id": "correctness", "description": "reviewed", "evidence_classes": ["unit"]}
  ],
  "tools": [
    {"id": "review-check", "requiredness": "required", "criteria": ["correctness"]}
  ]
}`)
	writeCloseoutCLIFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","governed_roots":["docs"],"severities":{"action-mismatch":"error","undeclared":"error"}}`)
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","results_path":".pose/results/current.json"}`)
	writeCloseoutCLIFile(t, root, ".pose/rules/security.md", "# Security\n")
	writeCloseoutCLIFile(t, root, ".pose/rules/documentation-style.md", "# Docs\n")

	writeCloseoutCLIFile(t, root, "README.md", "baseline\n")
	writeCloseoutCLIFile(t, root, ".pose/specs/spec-a.md", `---
slug: spec-a
status: in-progress
created_at: 2026-08-22
completed_at:
---

# Spec A
## 2. Requirements
- R1: Works.
## 3. Technical Plan
### Artifacts
- created: docs/a.md
### Delivery targets
Nenhum
## 4. Tasks
- [x] A

## 6. Validation

### Requirement trace
- R1 [satisfied] test:TestFixture
`)
	writeCloseoutCLIFile(t, root, ".pose/specs/spec-b.md", `---
slug: spec-b
status: in-progress
created_at: 2026-08-22
completed_at:
---

# Spec B
## 2. Requirements
- R1: Works.
## 3. Technical Plan
### Artifacts
- created: docs/b.md
### Delivery targets
Nenhum
## 4. Tasks
- [x] B

## 6. Validation

### Requirement trace
- R1 [satisfied] test:TestFixture
`)
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "baseline")

	writeCloseoutCLIFile(t, root, "docs/a.md", "# A\n")
	artifactGit(t, root, "add", "--", "docs/a.md")
	artifactGit(t, root, "commit", "-q", "-m", "feat: doc a", "-m", "POSE-Spec: spec-a")

	writeCloseoutCLIFile(t, root, "docs/b.md", "# B\n")
	artifactGit(t, root, "add", "--", "docs/b.md")
	artifactGit(t, root, "commit", "-q", "-m", "feat: doc b", "-m", "POSE-Spec: spec-b")

	var out, errOut bytes.Buffer
	// Seal bundle for spec-a
	_ = cmdArtifactCheck(root, []string{"--spec", "spec-a", "--strict"}, &out, &errOut)
	publishReviewCLIIndexFixture(t, root)
	out.Reset()
	errOut.Reset()
	if code := cmdReviewBundle(root, []string{"spec:spec-a", "--seal"}, &out, &errOut); code != 0 {
		t.Fatalf("bundle seal spec-a failed: %s %s", out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	_ = cmdReviewAutoAttest(root, []string{"spec:spec-a", "--apply"}, &out, &errOut)

	// Seal bundle for spec-b
	out.Reset()
	errOut.Reset()
	_ = cmdArtifactCheck(root, []string{"--spec", "spec-b", "--strict"}, &out, &errOut)
	out.Reset()
	errOut.Reset()
	if code := cmdReviewBundle(root, []string{"spec:spec-b", "--seal"}, &out, &errOut); code != 0 {
		t.Fatalf("bundle seal spec-b failed: %s %s", out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	_ = cmdReviewAutoAttest(root, []string{"spec:spec-b", "--apply"}, &out, &errOut)

	// Now corrupt spec-a's review bundle file on disk (simulate external rename script / edit)
	bundles, _ := filepath.Glob(instPath(root, "review-bundles/*.json"))
	for _, p := range bundles {
		raw, _ := os.ReadFile(p)
		if strings.Contains(string(raw), "spec:spec-a") {
			// Alter payload bytes so digest mismatches
			corrupted := strings.Replace(string(raw), "docs/a.md", "docs/a-altered.md", 1)
			_ = os.WriteFile(p, []byte(corrupted), 0o644)
		}
	}

	// Verify and close spec-b - MUST SUCCEED despite corrupted spec-a bundle
	out.Reset()
	errOut.Reset()
	if code := cmdReviewVerify(root, []string{"spec:spec-b"}, &out, &errOut); code != 0 {
		t.Fatalf("review verify spec-b should succeed independently of corrupted spec-a: out=%s err=%s", out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := cmdClose(root, []string{"spec:spec-b"}, &out, &errOut); code != 0 {
		t.Fatalf("pose close spec-b failed: out=%s err=%s", out.String(), errOut.String())
	}
}

func TestABMCausalityCloseoutCLIMappingCarriesRiskOwnerAndDate(t *testing.T) {
	t.Parallel()
	plan := posemodel.ReviewPlan{
		Criteria:  []posemodel.ReviewPlanCriterion{{ID: "design-causality", Required: true, RequiresStructuralMapping: true}},
		Structure: &posemodel.ReviewPlanStructure{Material: []posemodel.ReviewStructuralFact{{ID: "SD-aaaa1111", Kind: "dependency"}}},
	}
	criteria := []posemodel.ReviewCriterion{{ID: "design-causality", Disposition: "passed"}}
	out, err := applyReviewCriterionMappings(plan, criteria, []string{"design-causality|SD-aaaa1111|accepted-risk|vendored next sprint|@platform|2026-12-01"})
	if err != nil || len(out[0].Mappings) != 1 || out[0].Mappings[0].Owner != "@platform" || out[0].Mappings[0].ReviewBy != "2026-12-01" {
		t.Fatalf("owner and review date were not recorded: %+v err=%v", out, err)
	}
	if _, err := applyReviewCriterionMappings(plan, criteria, []string{"design-causality|SD-aaaa1111|R1|why|@platform|2026-12-01"}); err == nil {
		t.Fatal("an owner and date were accepted on a mapped disposition")
	}
	if _, err := applyReviewCriterionMappings(plan, criteria, []string{"design-causality|SD-aaaa1111|accepted-risk|why|@platform"}); err == nil {
		t.Fatal("a five-field mapping was accepted")
	}
}
