package pose

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestEstimateWeekly(t *testing.T) {
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	samples := []deliverySample{{now.Add(-5 * forecastWeek), 2}, {now.Add(-4 * forecastWeek), 1}, {now.Add(-forecastWeek), 4}}
	got := calibratedDelivery(samples, now, 3)
	if got.P50 == nil || got.P85 == nil || got.P85.Before(*got.P50) || got.Weeks != 6 || got.Samples != 3 || got.Backtests == 0 {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(got, calibratedDelivery(append(samples, deliverySample{now.Add(time.Hour), 9999}), now, 3)) {
		t.Fatal("future leaked")
	}
	if f := simulateDelivery(nil, now, 1); f.P50 != nil || f.P85 != nil {
		t.Fatal(f)
	}
}
func TestEstimateCommitted(t *testing.T) {
	s := fixtureStore(t)
	all := map[string]Spec{"a": {Status: "in-progress", DependsOn: []string{"b", "spec:b", "c"}}, "b": {Status: "draft"}, "c": {Status: "done"}, "d": {Status: "draft"}}
	got, err := closeoutMembersFor(s).estimateWork("project", all)
	if err != nil || !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatal(got, err)
	}
}

func TestEstimateMilestoneAfter(t *testing.T) {
	s := fixtureStore(t)
	dir := InstancePath(s.Root, "roadmaps")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	raw := "---\nslug: work\nstatus: active\n---\n## Milestone: base\n- specs: a\n## Milestone: finish\n- after: base, spec:b\n- specs: c\n"
	if err := os.WriteFile(filepath.Join(dir, "work.md"), []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"milestone:work/finish", "roadmap:work"} {
		got, err := closeoutMembersFor(s).estimateWork(scope, map[string]Spec{"a": {}, "b": {}, "c": {}})
		if err != nil || !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
			t.Fatal(got, err)
		}
	}
}

func TestEstimateDistributionShape(t *testing.T) {
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	past := now.Add(-2 * forecastWeek)
	first := simulateDelivery([]deliverySample{{past, 1}, {past, 3}, {now, 2}}, now, 2)
	second := simulateDelivery([]deliverySample{{past, 2}, {past, 2}, {now, 2}}, now, 2)
	if first.EffortDigest == second.EffortDigest || paceChanged(first, second) {
		t.Fatal("lost effort distribution with unchanged mean")
	}
	third := simulateDelivery([]deliverySample{{past, 2}, {now.Add(-forecastWeek), 2}, {now, 2}}, now, 2)
	if !paceChanged(second, third) || second.EffortDigest != third.EffortDigest {
		t.Fatal("lost weekly distribution with unchanged mean")
	}
	second.WeeklyDigest = ""
	if paceChanged(second, third) {
		t.Fatal("legacy estimate lacks distribution data")
	}
}

func TestEstimatePriorComposition(t *testing.T) {
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	early := now.Add(-forecastWeek)
	work := []string{"a", "b"}
	prior := Forecast{P50: &early, P85: &now}
	rows := []PhaseRow{{Spec: "a", Events: []PhasePoint{{Phase: "ready", At: early}}}, {Spec: "b", Events: []PhasePoint{{Phase: "ready", At: now.Add(time.Hour)}}}, {Spec: "unrelated", Events: []PhasePoint{{Phase: "ready", At: now}}}}
	p := priorObservation(work, prior, rows, "ready", now)
	if p.Observed != 1 || p.Completed != nil || p.Within50 != nil || p.Within85 != nil {
		t.Fatal(p)
	}
	rows[1].Events[0].At = now
	p = priorObservation(work, prior, rows, "ready", now)
	if p.Observed != 2 || p.Completed == nil || !p.Completed.Equal(now) || p.Within50 == nil || *p.Within50 || p.Within85 == nil || !*p.Within85 {
		t.Fatal(p)
	}
}

func TestEstimateFromCheckout(t *testing.T) {
	s, path := startFixture(t, true, startSpecBody)
	writeReviewFixture(t, s.Root, ".pose/project.json", `{"schema_version":1,"project_id":"project.a"}`)
	runStateTestGit(t, s.Root, "add", ".pose")
	runStateTestGit(t, s.Root, "commit", "-qm", "declare project")
	before := t.TempDir()
	runStateTestGit(t, s.Root, "clone", "-q", "--no-hardlinks", ".", before)
	if err := os.WriteFile(path, []byte(strings.Replace(startSpecBody, "status: draft", "status: in-progress", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	runStateTestGit(t, s.Root, "commit", "-qam", "start work")
	now := time.Now().Add(time.Hour)
	e, err := EstimateFromCheckout(s, "project", before, now)
	if err != nil || e.Reconstructed == nil || !reflect.DeepEqual(e.Reconstructed.Work, []string{"dep"}) || !reflect.DeepEqual(e.Work, []string{"dep", "work"}) || e.Implementation.Prior == nil || e.Implementation.Prior.Members != 1 {
		t.Fatal(e, err)
	}
	writeReviewFixture(t, before, ".pose/specs/uncommitted.md", "bad")
	if _, err := EstimateFromCheckout(s, "project", before, now); err == nil {
		t.Fatal("accepted dirty checkout")
	}
}

func TestCalibrationWeeklyOrigins(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	var samples []deliverySample
	for week := 0; week < 32; week++ {
		samples = append(samples, deliverySample{now.Add(-time.Duration(week) * forecastWeek), 1})
	}
	got := calibratedDelivery(samples, now, 1)
	if got.Backtests != 12 || got.Within50 != 12 || got.Within85 != 12 {
		t.Fatal(got)
	}
	future := append(samples, deliverySample{now.Add(time.Hour), 99})
	if !reflect.DeepEqual(calibratedDelivery(future, now, 1), got) {
		t.Fatal("future information entered calibration")
	}
	// Three idle weeks leave three origins without an observation.
	delayed := calibratedDelivery(samples[3:], now, 1)
	sparse := calibratedDelivery(samples[:1], now, 1)
	if sparse.Unforecastable != 12 || sparse.Unobserved != 0 || sparse.Backtests != 0 {
		t.Fatal(sparse)
	}
	if delayed.Backtests != 9 || delayed.Unobserved != 3 || delayed.Unforecastable != 0 {
		t.Fatal(delayed)
	}
}

// Replacing a member changes the scope even if the size and throughput
// stay constant. Score only the members of the original checkout.
func TestEstimateHistoricalScopeReplacement(t *testing.T) {
	s, _ := startFixture(t, true, startSpecBody)
	writeReviewFixture(t, s.Root, ".pose/project.json", `{"schema_version":1,"project_id":"project.a"}`)
	record := func(member string) {
		writeReviewFixture(t, s.Root, ".pose/roadmaps/plan.md", "---\nslug: plan\nstatus: active\n---\n## Milestone: delivery\n- specs: "+member+"\n")
		runStateTestGit(t, s.Root, "add", ".pose")
		runStateTestGit(t, s.Root, "commit", "-qm", "plan "+member)
	}
	record("dep")
	before := t.TempDir()
	runStateTestGit(t, s.Root, "clone", "-q", "--no-hardlinks", ".", before)
	record("work")
	for _, scope := range []string{"roadmap:plan", "milestone:plan/delivery"} {
		e, err := EstimateFromCheckout(s, scope, before, time.Now().Add(time.Hour))
		if err != nil || e.Reconstructed == nil || !reflect.DeepEqual(e.Reconstructed.Work, []string{"dep"}) || !reflect.DeepEqual(e.Work, []string{"work"}) || !reflect.DeepEqual(e.Changes, []string{"scope"}) {
			t.Fatal(scope, e, err)
		}
		for _, f := range []Forecast{e.Implementation, e.Acceptance} {
			if f.Prior == nil || f.Prior.Members != 1 || f.Prior.Observed != 0 || f.Prior.Within50 != nil || f.Prior.Within85 != nil {
				t.Fatal(scope, f.Prior)
			}
		}
	}
}
