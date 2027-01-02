package cli

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// TestCheckPointsAtTheDependencyADoneSpecClosedAheadOf covers spec
// pose-approval-outlives-other-specs-changes R4: an open dependency of a
// done spec is a warning that names the spec waiting for it; one that ends
// abandoned or superseded without being done is an error; one done and
// later superseded owes nothing.
func TestCheckPointsAtTheDependencyADoneSpecClosedAheadOf(t *testing.T) {
	t.Parallel()
	spec := func(slug, status, completed, deps string) string {
		return "---\nslug: " + slug + "\nstatus: " + status + "\ncreated_at: 2026-12-14\ncompleted_at: " + completed + "\ndepends_on: " + deps + "\n---\n\n# Spec: " + slug + "\n"
	}
	run := func(depStatus, depCompleted string) (int, int, string) {
		root := t.TempDir()
		writeCloseoutCLIFile(t, root, ".pose/specs/dep/spec.md", spec("dep", depStatus, depCompleted, ""))
		writeCloseoutCLIFile(t, root, ".pose/specs/top/spec.md", spec("top", "done", "2026-12-14", "dep"))
		var out bytes.Buffer
		checker := nativeChecker{root: root, mode: "strict", locale: localeEN, stdout: &out}
		checker.checkSpecs()
		return checker.errors, checker.warnings, out.String()
	}
	errs, _, out := run("in-progress", "")
	if errs != 0 || !strings.Contains(out, "dep (in-progress) is owed by done spec(s) that closed ahead of it: top") {
		t.Fatalf("R4: an open dependency was not pointed at: %d %s", errs, out)
	}
	for _, status := range []string{"abandoned", "superseded"} {
		if errs, _, out := run(status, ""); errs == 0 || !strings.Contains(out, "top closed ahead of dep, which ended "+status) {
			t.Fatalf("R4: a dependency that ended %s was not an error: %d %s", status, errs, out)
		}
	}
	if errs, _, out := run("superseded", "2026-12-01"); errs != 0 || strings.Contains(out, "closed ahead") {
		t.Fatalf("R4: a dependency done before its supersession was reported: %d %s", errs, out)
	}
	if errs, _, out := run("done", "2026-12-01"); errs != 0 || strings.Contains(out, "closed ahead") || strings.Contains(out, "owed by") {
		t.Fatalf("R4: a done dependency was reported: %d %s", errs, out)
	}
}

// TestASealedApprovalSaysWhyItWasNotCarried covers spec
// pose-approval-outlives-other-specs-changes R2: a scope that held an
// approval and is sealed again is told why its approval was not carried; a
// scope that never held one is told nothing.
func TestASealedApprovalSaysWhyItWasNotCarried(t *testing.T) {
	root := batchInstance(t, "")
	holdBatchClose(t, "beta")
	writeCloseoutCLIFile(t, root, ".pose/specs/beta/spec.md", "---\nslug: beta\nstatus: in-progress\ncreated_at: 2026-08-02\ncompleted_at:\ndepends_on: alpha\n---\n\n# Spec: beta\n\n## 2. Requirements\n- R1: works\n\n## 6. Validation\n\n### Requirement trace\n- R1 [satisfied] test:TestFixture\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "beta waits for alpha", "-m", "POSE-Spec: beta")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if code != 0 || doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("beta was not approved with its close held: %d %s", code, out)
	}
	wt := doc.Batch.Worktree
	store := cliGovernedStore(wt)
	if holds, why := batchApprovalWhy(posemodel.Verification(store), "spec:beta"); !holds || why != "" {
		t.Fatalf("R2: a standing approval was reported: %v %q", holds, why)
	}
	writeCloseoutCLIFile(t, wt, "pose-mcp/beta.go", "package posemcp\n\n// beta changes itself\n")
	groupGit(t, wt, "add", "-A")
	groupGit(t, wt, "commit", "-q", "-m", "beta changes", "-m", "POSE-Spec: beta")
	if holds, why := batchApprovalWhy(posemodel.Verification(store), "spec:beta"); holds || why == "" {
		t.Fatalf("R2: a dropped approval did not say why: %v %q", holds, why)
	}
	// Only a scope an ended batch recorded approved is told why.
	if code, _, out := runBatch(t, root, "finish"); code != 0 {
		t.Fatalf("finish: %s", out)
	}
	held := batchesApproved(root)
	if !held["beta"] || held["alpha"] {
		t.Fatalf("R2: the scopes that held an approval were misread: %v", held)
	}
}

// TestCheckFollowsAnXrefToThisProject covers round 45, F2: a done spec
// that names its dependency as an xref of this project is pointed at as a
// bare one is.
func TestCheckFollowsAnXrefToThisProject(t *testing.T) {
	t.Setenv("POSE_PROJECT_ROOTS", "")
	t.Setenv("POSE_PROJECT_ROOT", "")
	t.Setenv("POSE_DEFAULT_PROJECT_ID", "")
	run := func(depStatus string) (int, string) {
		root := t.TempDir()
		writeCloseoutCLIFile(t, root, ".pose/project.json", `{"schema_version":1,"project_id":"proj.local"}`)
		writeCloseoutCLIFile(t, root, ".pose/specs/dep/spec.md", "---\nslug: dep\nstatus: "+depStatus+"\ncreated_at: 2026-12-14\ncompleted_at:\n---\n\n# Spec: dep\n")
		writeCloseoutCLIFile(t, root, ".pose/specs/top/spec.md", "---\nslug: top\nstatus: done\ncreated_at: 2026-12-14\ncompleted_at: 2026-12-14\ndepends_on: xref:proj.local/spec:dep\n---\n\n# Spec: top\n")
		var out bytes.Buffer
		checker := nativeChecker{root: root, mode: "strict", locale: localeEN, stdout: &out}
		checker.checkSpecs()
		return checker.errors, out.String()
	}
	if errs, out := run("in-progress"); errs != 0 || !strings.Contains(out, "dep (in-progress) is owed by done spec(s) that closed ahead of it: top") {
		t.Fatalf("F2: an xref dependency of this project was not pointed at: %d %s", errs, out)
	}
	if errs, out := run("abandoned"); errs == 0 || !strings.Contains(out, "top closed ahead of dep, which ended abandoned") {
		t.Fatalf("F2: an abandoned xref dependency was not an error: %d %s", errs, out)
	}
}

// TestAnApprovalSentBackForAFixHeldAnApproval covers round 45, F3: an
// approval a triage sent back for a fix ends the batch as changes
// requested, and it still held an approval, so a later seal says why it
// was not carried.
func TestAnApprovalSentBackForAFixHeldAnApproval(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	b := &reviewBatch{Schema: reviewBatchSchema, ID: "20261214T000000-0000000a", State: "finished", Scopes: []reviewBatchScope{
		{Slug: "fixed", State: batchChangesRequested, Approved: true},
		{Slug: "rejected", State: batchChangesRequested},
	}}
	if err := saveBatch(root, b); err != nil {
		t.Fatal(err)
	}
	held := batchesApproved(root)
	if !held["fixed"] || held["rejected"] {
		t.Fatalf("F3: the approvals sent back for a fix were misread: %v", held)
	}
}

// TestAnXrefToThisProjectIsFollowedWhenTheGraphPastItFails covers batch round
// 46, N1: the dependency depends on a project that is not available, so the
// graph check of the reference fails; the local edge still stands and the
// abandoned dependency is still an error in tolerant mode.
func TestAnXrefToThisProjectIsFollowedWhenTheGraphPastItFails(t *testing.T) {
	t.Setenv("POSE_PROJECT_ROOTS", "")
	t.Setenv("POSE_PROJECT_ROOT", "")
	t.Setenv("POSE_DEFAULT_PROJECT_ID", "")
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, ".pose/project.json", `{"schema_version":1,"project_id":"proj.local"}`)
	writeCloseoutCLIFile(t, root, ".pose/specs/dep/spec.md", "---\nslug: dep\nstatus: abandoned\ncreated_at: 2026-12-14\ncompleted_at:\ndepends_on: xref:far.away/spec:gone\n---\n\n# Spec: dep\n")
	writeCloseoutCLIFile(t, root, ".pose/specs/top/spec.md", "---\nslug: top\nstatus: done\ncreated_at: 2026-12-14\ncompleted_at: 2026-12-14\ndepends_on: xref:proj.local/spec:dep\n---\n\n# Spec: top\n")
	var out bytes.Buffer
	checker := nativeChecker{root: root, mode: "tolerant", locale: localeEN, stdout: &out}
	checker.checkSpecs()
	if checker.errors == 0 || !strings.Contains(out.String(), "top closed ahead of dep, which ended abandoned") {
		t.Fatalf("N1: the edge was dropped when the graph past it failed: %d %s", checker.errors, out.String())
	}
}

// TestALostApprovalWithoutACarryWarningSaysWhy covers batch round 47,
// Reason3: a verification that fails before the carry is weighed, a new
// bundle with no attestation, still gives the sealed row a bounded reason.
func TestALostApprovalWithoutACarryWarningSaysWhy(t *testing.T) {
	t.Parallel()
	v := posemodel.ReviewBundleVerification{Blockers: []string{"sealed review bundle has no attestation " + strings.Repeat("é", 400)}}
	holds, why := approvalWhyFrom(v)
	if holds || !strings.Contains(why, "the earlier approval does not verify: sealed review bundle has no attestation") {
		t.Fatalf("Reason3: an approval lost before the carry was not said: %v %q", holds, why)
	}
	if len(why) > 400 || !utf8.ValidString(why) {
		t.Fatalf("Reason3: the reason is not bounded whole: %d bytes", len(why))
	}
	// No blocker and no warning: the state says it, and nothing is ever
	// left blank (batch round 48, Empty4).
	if _, why := approvalWhyFrom(posemodel.ReviewBundleVerification{State: "ready-to-seal", NextAction: "seal the bundle"}); why != "the earlier approval is not this branch's: the review is ready-to-seal (seal the bundle)" {
		t.Fatalf("Empty4: a ready-to-seal scope was not said: %q", why)
	}
	if _, why := approvalWhyFrom(posemodel.ReviewBundleVerification{}); why == "" {
		t.Fatal("Empty4: an unexplained verification left the row blank")
	}
	v.Warnings = []string{"approval not carried: moved"}
	if _, why := approvalWhyFrom(v); why != "moved" {
		t.Fatalf("Reason3: the carry's own reason lost its place: %q", why)
	}
}
