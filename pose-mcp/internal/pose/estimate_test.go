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
