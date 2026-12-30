package pose

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const startSpecBody = "---\nslug: work\nstatus: draft\ncreated_at: 2026-09-27\n---\n\n# Spec: work\n\n## 2. Requirements\n\n- R1: Record the baseline.\n- R2: Move to in-progress once.\n\n## 5. Decisions\n\n### Decision D1\n- Basis: R1\n"

func startFixture(t *testing.T, adopted bool, spec string) (ProjectRead, string) {
	t.Helper()
	root := t.TempDir()
	policy := `{"schema_version":1,"enabled":false}`
	if adopted {
		policy = `{"schema_version":1,"enabled":false,"atomic_start_version":1}`
	}
	for path, body := range map[string]string{
		".pose/policy/review.json":       policy,
		".pose/specs/2026-09-27-work.md": spec,
		".pose/specs/2026-09-27-dep.md":  "---\nslug: dep\nstatus: in-progress\ncreated_at: 2026-09-27\n---\n\n# Spec: dep\n\n## 2. Requirements\n\n- R1: Dep.\n",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, path), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "POSE start"}, {"config", "user.email", "start@example.invalid"}, {"add", "--all"}, {"commit", "-q", "-m", "fixture"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return ProjectRead{Root: root}, filepath.Join(root, ".pose/specs/2026-09-27-work.md")
}

func TestABMAtomicStartPreviewIsReadOnlyAndDigestBound(t *testing.T) {
	store, specPath := startFixture(t, false, startSpecBody)
	before, _ := os.ReadFile(specPath)
	first, err := Starts(store).PreviewStart("work")
	if err != nil {
		t.Fatal(err)
	}
	second, _ := Starts(store).PreviewStart("work")
	if first.Digest == "" || first.Digest != second.Digest || !first.Ready || first.FromStatus != "draft" || len(first.Baseline.Nodes) != 3 || first.Revision == "" {
		t.Fatalf("preview is not a stable, ready, digest-bound plan: %+v", first)
	}
	after, _ := os.ReadFile(specPath)
	if string(after) != string(before) {
		t.Fatal("preview wrote the spec")
	}
	if _, err := os.Stat(filepath.Join(store.Root, ".pose", "starts")); !os.IsNotExist(err) {
		t.Fatal("preview created start state")
	}
	if _, err := StartWrites(store).ApplyStart(first, first.Digest, nil); err == nil || !strings.Contains(err.Error(), "atomic-start-capability-not-adopted") {
		t.Fatalf("apply ran without the capability: %v", err)
	}
}

func TestABMAtomicStartApplyRecordsBaselineAndTransitionsOnce(t *testing.T) {
	store, specPath := startFixture(t, true, startSpecBody)
	plan, _ := Starts(store).PreviewStart("work")
	record, err := StartWrites(store).ApplyStart(plan, plan.Digest, nil)
	if err != nil || record.Phase != "started" || record.Baseline.Digest != plan.Baseline.Digest {
		t.Fatalf("apply = %+v err=%v", record, err)
	}
	spec, _ := Specs(store).Get("work")
	if spec.Status != "in-progress" {
		t.Fatalf("spec status = %s", spec.Status)
	}
	again, err := StartWrites(store).ApplyStart(plan, plan.Digest, nil)
	if err != nil || again.Phase != "started" || again.RecordedAt != record.RecordedAt {
		t.Fatalf("repeating the same start was not idempotent: %+v err=%v", again, err)
	}
	status, _ := Starts(store).GetStartStatus("work")
	for _, node := range status.Nodes {
		if node.Origin != "recorded-before-managed-execution" {
			t.Fatalf("unchanged node not classified as recorded before execution: %+v", status.Nodes)
		}
	}
	raw, _ := os.ReadFile(specPath)
	edited := strings.Replace(strings.Replace(string(raw), "- R2: Move to in-progress once.", "- R2: Move to in-progress exactly once.\n- R3: Report origins.", 1), "- R1:", "- R1:", 1)
	if err := os.WriteFile(specPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	status, _ = Starts(store).GetStartStatus("work")
	origins := map[string]string{}
	for _, node := range status.Nodes {
		origins[node.ID] = node.Origin
	}
	if origins["R1"] != "recorded-before-managed-execution" || origins["R2"] != "introduced-during-execution" || origins["R3"] != "introduced-during-execution" {
		t.Fatalf("origins after edits = %v", origins)
	}
	if _, err := StartWrites(store).ApplyStart(plan, plan.Digest, nil); err != nil {
		t.Fatalf("a started spec's own plan must stay a no-op: %v", err)
	}
	fresh, _ := Starts(store).PreviewStart("work")
	if _, err := StartWrites(store).ApplyStart(fresh, fresh.Digest, nil); err == nil || !strings.Contains(err.Error(), "spec-already-started-with-another-plan") {
		t.Fatalf("a second, different start was accepted: %v", err)
	}
}

func TestABMAtomicStartResumesAfterInterruptionAndCancels(t *testing.T) {
	store, _ := startFixture(t, true, startSpecBody)
	plan, _ := Starts(store).PreviewStart("work")
	stop := errors.New("interrupted")
	if _, err := StartWrites(store).ApplyStart(plan, plan.Digest, func(phase string) error {
		if phase == "baseline-recorded" {
			return stop
		}
		return nil
	}); !errors.Is(err, stop) {
		t.Fatalf("interruption not reported: %v", err)
	}
	spec, _ := Specs(store).Get("work")
	status, _ := Starts(store).GetStartStatus("work")
	if spec.Status != "draft" || status.Phase != "baseline-recorded" || !strings.Contains(strings.Join(status.Reconciliation, " "), "interrupted") {
		t.Fatalf("interrupted start left an unclear state: status=%s %+v", spec.Status, status)
	}
	if record, err := StartWrites(store).ApplyStart(plan, plan.Digest, nil); err != nil || record.Phase != "started" {
		t.Fatalf("retry did not resume: %+v err=%v", record, err)
	}
	if err := StartWrites(store).CancelStart("work"); err == nil {
		t.Fatal("a completed start was cancelled")
	}

	store2, _ := startFixture(t, true, startSpecBody)
	plan2, _ := Starts(store2).PreviewStart("work")
	_, _ = StartWrites(store2).ApplyStart(plan2, plan2.Digest, func(phase string) error { return stop })
	if err := StartWrites(store2).CancelStart("work"); err != nil {
		t.Fatalf("cancel of an untransitioned start failed: %v", err)
	}
	if status, _ := Starts(store2).GetStartStatus("work"); status.Phase != "not-started" {
		t.Fatalf("cancel left start state: %+v", status)
	}
}

func TestABMAtomicStartRefusesStaleAndUnreadyPlans(t *testing.T) {
	store, specPath := startFixture(t, true, startSpecBody)
	plan, _ := Starts(store).PreviewStart("work")
	raw, _ := os.ReadFile(specPath)
	if err := os.WriteFile(specPath, []byte(strings.Replace(string(raw), "Record the baseline.", "Record the baseline first.", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := StartWrites(store).ApplyStart(plan, plan.Digest, nil); err == nil || !strings.Contains(err.Error(), "stale-plan") {
		t.Fatalf("a plan made before an edit was applied: %v", err)
	}
	if _, err := StartWrites(store).ApplyStart(plan, "0000", nil); err == nil || !strings.Contains(err.Error(), "plan-digest-mismatch") {
		t.Fatalf("a wrong digest was accepted: %v", err)
	}
	blocked, _ := startFixture(t, true, strings.Replace(startSpecBody, "created_at: 2026-09-27\n", "created_at: 2026-09-27\ndepends_on: dep\n", 1))
	waiting, _ := Starts(blocked).PreviewStart("work")
	if waiting.Ready {
		t.Fatalf("a spec waiting on an open dependency previewed ready: %+v", waiting)
	}
	if _, err := StartWrites(blocked).ApplyStart(waiting, waiting.Digest, nil); err == nil || !strings.Contains(err.Error(), "spec-not-ready") {
		t.Fatalf("an unready spec was started: %v", err)
	}
}

func TestABMAtomicStartConcurrentAppliesRecordOneBaseline(t *testing.T) {
	store, _ := startFixture(t, true, startSpecBody)
	plan, _ := Starts(store).PreviewStart("work")
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = StartWrites(store).ApplyStart(plan, plan.Digest, nil)
		}(i)
	}
	wg.Wait()
	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
		} else if !strings.Contains(err.Error(), "start-in-progress") && !errors.Is(err, ErrGovernanceWriteGuardBusy) {
			t.Fatalf("concurrent apply failed for another reason: %v", err)
		}
	}
	raw, err := os.ReadFile(startRecordPath(store.Root, "work"))
	if err != nil || succeeded == 0 {
		t.Fatalf("no start recorded: %v", err)
	}
	var record StartRecord
	if json.Unmarshal(raw, &record) != nil || record.Phase != "started" || record.PlanDigest != plan.Digest {
		t.Fatalf("record after concurrent applies = %s", raw)
	}
}

func TestGovernanceWriteGuardStartRefusesBeforeLifecycleEffects(t *testing.T) {
	store, specPath := startFixture(t, true, startSpecBody)
	plan, err := Starts(store).PreviewStart("work")
	if err != nil {
		t.Fatal(err)
	}
	err = WithGovernanceWriteGuard("test.hold-root-before-start", []ProjectRead{store}, func([]ProjectRead) error {
		_, applyErr := StartWrites(store).ApplyStart(plan, plan.Digest, nil)
		if !errors.Is(applyErr, ErrGovernanceWriteGuardBusy) {
			return fmt.Errorf("competing start = %v, want root-guard refusal", applyErr)
		}
		if _, err := os.Lstat(startRecordPath(store.Root, "work")); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("start record exists after refusal: %v", err)
		}
		if _, err := os.Lstat(startLockPath(store.Root, "work")); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("lifecycle lock exists after root-guard refusal: %v", err)
		}
		raw, err := os.ReadFile(specPath)
		if err != nil {
			return err
		}
		if !strings.Contains(string(raw), "status: draft") {
			return fmt.Errorf("spec status after refusal is not draft")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGovernanceReadViewStartRetryRechecksRestrictionsBeforeTransition(t *testing.T) {
	store, specPath := startFixture(t, true, startSpecBody)
	plan, err := Starts(store).PreviewStart("work")
	if err != nil {
		t.Fatal(err)
	}
	stop := errors.New("stop after baseline receipt")
	partial, err := StartWrites(store).ApplyStart(plan, plan.Digest, func(phase string) error {
		if phase == "baseline-recorded" {
			return stop
		}
		return nil
	})
	if !errors.Is(err, stop) || partial.Phase != "baseline-recorded" {
		t.Fatalf("interrupted start = %+v, %v", partial, err)
	}

	reviewPolicy := `{"schema_version":2,"enabled":false,"profiles":{"spec":"spec-closeout@1"},"atomic_start_version":1,"agency_readiness_version":1}`
	if err := os.WriteFile(filepath.Join(store.Root, ".pose/policy/review.json"), []byte(reviewPolicy), 0o644); err != nil {
		t.Fatal(err)
	}
	request := decisionRequest()
	request.Origin = "spec:work"
	request.Recipient = ObligationActor{Principal: "human:maintainer"}
	request.Targets = []NodeRef{{Artifact: "self"}}
	request.Effects = []ObligationEffect{{Phase: PhaseStart, Mode: EffectBlock}}
	if _, err := ActionWrites(store).OpenActionRequest(request, time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}

	if _, err := StartWrites(store).ApplyStart(plan, plan.Digest, nil); err == nil || !strings.Contains(err.Error(), "spec-not-ready") {
		t.Fatalf("retry ignored a new start restriction: %v", err)
	}
	record, exists, err := Starts(store).GetStartRecord("work")
	if err != nil || !exists || record.Phase != "baseline-recorded" {
		t.Fatalf("baseline record after refusal = %+v, exists=%v, err=%v", record, exists, err)
	}
	raw, err := os.ReadFile(specPath)
	if err != nil || !strings.Contains(string(raw), "status: draft") {
		t.Fatalf("spec transitioned after refusal: %v", err)
	}
}

func TestGovernanceWriteGuardStartDropsCapturedReadViewBeforeReevaluation(t *testing.T) {
	store, specPath := startFixture(t, true, startSpecBody)
	viewStore := newGovernanceReadView(store.Root, FilesOrNative(store.FS)).bindProducer(store, "test.advisory-start")
	plan, err := Starts(viewStore).PreviewStart("work")
	if err != nil {
		t.Fatal(err)
	}

	reviewPolicy := `{"schema_version":2,"enabled":false,"profiles":{"spec":"spec-closeout@1"},"atomic_start_version":1,"agency_readiness_version":1}`
	if err := os.WriteFile(filepath.Join(store.Root, ".pose/policy/review.json"), []byte(reviewPolicy), 0o644); err != nil {
		t.Fatal(err)
	}
	request := decisionRequest()
	request.Origin = "spec:work"
	request.Recipient = ObligationActor{Principal: "human:maintainer"}
	request.Targets = []NodeRef{{Artifact: "self"}}
	request.Effects = []ObligationEffect{{Phase: PhaseStart, Mode: EffectBlock}}
	if _, err := ActionWrites(store).OpenActionRequest(request, time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}

	if _, err := StartWrites(viewStore).ApplyStart(plan, plan.Digest, nil); err == nil || !(strings.Contains(err.Error(), "spec-not-ready") || strings.Contains(err.Error(), "stale-plan")) {
		t.Fatalf("ApplyStart did not reject the changed restriction or plan: %v", err)
	}
	if _, err := os.Stat(startRecordPath(store.Root, "work")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("start record appeared despite fresh restriction: %v", err)
	}
	raw, err := os.ReadFile(specPath)
	if err != nil || !strings.Contains(string(raw), "status: draft") {
		t.Fatalf("spec transitioned despite fresh restriction: %v", err)
	}
}

func TestABMAtomicStartReconciliationNeverFabricatesHistory(t *testing.T) {
	legacy, _ := startFixture(t, true, strings.Replace(startSpecBody, "status: draft", "status: in-progress", 1))
	status, _ := Starts(legacy).GetStartStatus("work")
	if status.Phase != "not-started" || !strings.Contains(strings.Join(status.Reconciliation, " "), "without a recorded start") {
		t.Fatalf("an in-progress spec without a start was not flagged: %+v", status)
	}
	for _, node := range status.Nodes {
		if node.Origin != "legacy-unbaselined" {
			t.Fatalf("a legacy node was given an origin: %+v", status.Nodes)
		}
	}
	unadopted, _ := startFixture(t, false, strings.Replace(startSpecBody, "status: draft", "status: in-progress", 1))
	if status, _ := Starts(unadopted).GetStartStatus("work"); len(status.Reconciliation) != 0 {
		t.Fatalf("reconciliation was demanded without the capability: %+v", status)
	}

	store, specPath := startFixture(t, true, startSpecBody)
	plan, _ := Starts(store).PreviewStart("work")
	if _, err := StartWrites(store).ApplyStart(plan, plan.Digest, nil); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(specPath)
	if err := os.WriteFile(specPath, []byte(strings.Replace(string(raw), "status: in-progress", "status: draft", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	recordPath := startRecordPath(store.Root, "work")
	recordRaw, _ := os.ReadFile(recordPath)
	var record StartRecord
	_ = json.Unmarshal(recordRaw, &record)
	record.Baseline.Nodes[0].Hash = "forged"
	forged, _ := json.Marshal(record)
	if err := os.WriteFile(recordPath, forged, 0o644); err != nil {
		t.Fatal(err)
	}
	status, _ = Starts(store).GetStartStatus("work")
	joined := strings.Join(status.Reconciliation, " ")
	if !strings.Contains(joined, "moved back to draft") || !strings.Contains(joined, "baseline was edited") {
		t.Fatalf("manual edits were not flagged: %+v", status)
	}
}

// Spec pose-settings-and-deferred-gates-mode R6: under deferred gates a spec
// whose only wait is an in-progress spec dependency starts, with the
// dependency reported as pending; under full gates it still waits.
func TestADeferredStartAcceptsAnInProgressDependency(t *testing.T) {
	store, _ := startFixture(t, true, strings.Replace(startSpecBody, "created_at: 2026-09-27\n", "created_at: 2026-09-27\ndepends_on: dep\n", 1))
	writeSettingsFile(t, store.Root, `{"schema_version":1,"values":{"gates.mode":"deferred"}}`)
	for _, args := range [][]string{{"add", "--all"}, {"commit", "-q", "-m", "deferred"}} {
		if out, err := exec.Command("git", append([]string{"-C", store.Root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	plan, err := Starts(store).PreviewStart("work")
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Ready || len(plan.PendingDependencies) != 1 || plan.PendingDependencies[0] != "dep" {
		t.Fatalf("R6: the in-progress dependency kept a deferred start waiting: %+v", plan)
	}
	if _, err := StartWrites(store).ApplyStart(plan, plan.Digest, nil); err != nil {
		t.Fatalf("R6: the deferred start was refused: %v", err)
	}
	// The close no longer waits for the dependency (spec
	// pose-approval-outlives-other-specs-changes R3).
	for _, args := range [][]string{{"add", "--all"}, {"commit", "-q", "-m", "started"}} {
		if out, err := exec.Command("git", append([]string{"-C", store.Root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	closeout, err := CloseoutPlans(store).PlanCloseout("spec:work")
	if err != nil || strings.Contains(strings.Join(closeout.Blockers, "; "), "dependencies") {
		t.Fatalf("R3: the dependent's closeout waited for its dependency: %+v %v", closeout.Blockers, err)
	}
	recorded := false
	for _, st := range closeout.Steps {
		if st.ID == CloseoutStepContext && st.State == CloseoutStateDone && strings.Contains(st.Reason, "closes ahead of its spec dependencies that are not done: dep (in-progress)") {
			recorded = true
		}
	}
	if !recorded {
		t.Fatalf("R3: the closeout did not record the dependency it closes ahead of: %+v", closeout.Steps)
	}
	// A done-but-other wait (a draft dependency) is not accepted.
	other, _ := startFixture(t, true, strings.Replace(startSpecBody, "created_at: 2026-09-27\n", "created_at: 2026-09-27\ndepends_on: dep\n", 1))
	writeSettingsFile(t, other.Root, `{"schema_version":1,"values":{"gates.mode":"deferred"}}`)
	dep := filepath.Join(other.Root, ".pose", "specs", "2026-09-27-dep.md")
	raw, _ := os.ReadFile(dep)
	os.WriteFile(dep, []byte(strings.Replace(string(raw), "status: in-progress", "status: draft", 1)), 0o644)
	if plan, _ := Starts(other).PreviewStart("work"); plan.Ready {
		t.Fatalf("R6: a draft dependency was accepted: %+v", plan)
	}
}

func TestStartReadersRecoverPublishedTransition(t *testing.T) {
	store, _ := startFixture(t, true, startSpecBody)
	plan, err := Starts(store).PreviewStart("work")
	if err != nil {
		t.Fatal(err)
	}
	stop := errors.New("interrupted after transition")
	_, err = StartWrites(store).ApplyStart(plan, plan.Digest, func(phase string) error {
		if phase == "transitioned" {
			return stop
		}
		return nil
	})
	if !errors.Is(err, stop) {
		t.Fatalf("interruption: %v", err)
	}
	reopened := ProjectRead{Root: store.Root}
	reader := Starts(reopened)
	if state, err := reader.StartRecovery("work", plan.Digest); err != nil || state != StartRecoveryPublished {
		t.Fatalf("recovery: %s %v", state, err)
	}
	writer := StartWrites(reopened)
	if _, err := writer.ResumeStart("work", "wrong", nil); err == nil {
		t.Fatal("resumed a different plan")
	}
	if record, err := writer.ResumeStart("work", plan.Digest, nil); err != nil || record.Phase != "started" {
		t.Fatalf("resume: %+v %v", record, err)
	}
	if state, err := reader.StartRecovery("work", plan.Digest); err != nil || state != StartRecoveryStarted {
		t.Fatalf("after resume: %s %v", state, err)
	}
}
