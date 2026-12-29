package pose

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestConditionMetricsIntervals(t *testing.T) {
	start := time.Date(2026, 10, 4, 0, 0, 0, 0, time.UTC)
	at := func(day int) string { return start.AddDate(0, 0, day).Format(time.RFC3339) }
	now := start.AddDate(0, 0, 4)
	v := ActionRequestView{Request: ActionRequest{ID: "a", Kind: ActionApproval, Origin: "spec:work", Project: "proj.one", RequestedAt: at(0), Effects: []ObligationEffect{{Phase: PhaseExecution, Mode: EffectBlock}, {Phase: PhaseReview, Mode: EffectBlock, Scope: []NodeRef{{Artifact: "spec:work", Kind: "requirement", ID: "R1"}}}}}, Events: []ActionEvent{{Seq: 1, Type: ActionEventOpened, At: at(0)}, {Seq: 2, Type: ActionEventAnswered, At: at(1), Answer: "decline"}}}
	other := v
	other.Request.Project = "proj.two"
	r := governanceWaitsFrom(GovernanceWaitReport{}, []ActionRequestView{v, v, other}, now)
	c := r.Conditions[0]
	if r.SchemaVersion != 2 || *c.Response != 86400 || *c.Age != 4*86400 || *c.Pending != 4*86400 || r.KnownBlockingSeconds != 8*86400 || len(r.Restrictions) != 4 {
		t.Fatal(r)
	}
	v.Events[1].Answer = "approve"
	v.State = ActionStateInvalidated
	c, _, _ = conditionTiming(v, now)
	if c.Pending != nil || *c.Lower != 86400 || *c.Upper != 4*86400 {
		t.Fatal(c)
	}
	v.Events = append(v.Events, ActionEvent{Type: ActionEventInvalidated, Seq: 3, At: at(2)})
	c, _, _ = conditionTiming(v, now)
	if *c.Pending != 3*86400 || len(c.Intervals) != 2 {
		t.Fatal(c)
	}
	for _, kind := range []string{ActionEventWaived, ActionEventCancelled, ActionEventSuperseded} {
		v.State = ActionStateCancelled
		v.Events = append(v.Events[:3], ActionEvent{Seq: 4, Type: kind, At: at(3)})
		c, _, _ = conditionTiming(v, now)
		if *c.Pending != 2*86400 {
			t.Fatal(c)
		}
	}
	v.Events[2].At = at(0)
	c, _, _ = conditionTiming(v, now)
	if c.Pending != nil || c.Response != nil {
		t.Fatal(c)
	}
	v.Events = nil
	c, _, _ = conditionTiming(v, now)
	if c.Age != nil {
		t.Fatal(c)
	}
}

func TestConditionMetricsWork(t *testing.T) {
	s := actionFixture(t)
	body := "---\nslug: work\nstatus: in-progress\n---\n## 2. Requirements\n- R1: retry\n"
	for _, id := range []string{"one", "two"} {
		body += residualFence("spec:work#"+id, "nature=incomplete-commitment\nrequirement=spec:work#R1\nportion=retry")
	}
	body += "## 7. Final Report\n### Follow-ups\n- [open] @id(one) work\n- [open] @id(two) work\n- [open] pending\n"
	if err := os.WriteFile(filepath.Join(s.Root, ".pose/specs/2026-10-01-work.md"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Root, "main.go"), []byte("package main\n// TODO: one\n// TODO: two\n"), 0644); err != nil {
		t.Fatal(err)
	}
	w := workVolume(s.Root, FilesOrNative(s.FS), Debt(s).AnalyzeTechDebt)
	if w.Occurrences != 3 || w.Tracked != 2 || w.Untracked != 1 || w.Due != 1 || w.Markers == nil || *w.Markers != 2 {
		t.Fatalf("%+v", w)
	}
}
