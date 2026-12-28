package pose

import (
	"os"
	"path/filepath"
	"reflect"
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
	got, err := s.estimateWork("project", all)
	if err != nil || !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatal(got, err)
	}
}

func TestEstimateMilestoneAfter(t *testing.T) {
	s := fixtureStore(t)
	dir := s.roadmapsDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	raw := "---\nslug: work\nstatus: active\n---\n## Milestone: base\n- specs: a\n## Milestone: finish\n- after: base, spec:b\n- specs: c\n"
	if err := os.WriteFile(filepath.Join(dir, "work.md"), []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"milestone:work/finish", "roadmap:work"} {
		got, err := s.estimateWork(scope, map[string]Spec{"a": {}, "b": {}, "c": {}})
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
