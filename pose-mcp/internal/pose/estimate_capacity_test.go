package pose

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/forecast"
)

func TestWorkGraphOrder(t *testing.T) {
	s := fixtureStore(t)
	dir := InstancePath(s.Root, "roadmaps")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string]string{
		"first": "---\nslug: first\nstatus: active\n---\n## Milestone: only\n- specs: z\n",
		"work":  "---\nslug: work\nstatus: active\ndepends_on: roadmap:first\n---\n## Milestone: base\n- specs: a, gone\n## Milestone: finish\n- after: base, spec:b\n- specs: c, d\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(raw), 0644); err != nil {
			t.Fatal(err)
		}
	}
	all := map[string]Spec{"a": {}, "b": {}, "c": {DependsOn: []string{"spec:b", "gone"}}, "d": {DependsOn: []string{"c"}}, "gone": {Status: "done"}, "z": {}}
	g, err := closeoutMembersFor(s).estimateGraph("roadmap:work", all)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"a": {"z"}, "c": {"a", "b", "z"}, "d": {"a", "b", "c", "z"}}
	if !reflect.DeepEqual(g.work, []string{"a", "b", "c", "d", "z"}) || !reflect.DeepEqual(g.needs, want) {
		t.Fatal(g)
	}
	g, err = closeoutMembersFor(s).estimateGraph("milestone:work/finish", all)
	if err != nil || !reflect.DeepEqual(g.needs["c"], []string{"a", "b", "z"}) {
		t.Fatal(g, err)
	}
}

func capacityReport(now time.Time) PhaseReport {
	ago := func(hours int) time.Time { return now.Add(-time.Duration(hours) * time.Hour) }
	span := func(from, to int) timeSpan { return timeSpan{ago(from), ago(to)} }
	point := func(phase string, hours int, run ...string) PhasePoint {
		return PhasePoint{Phase: phase, At: ago(hours), Run: strings.Join(run, "")}
	}
	// a and b were reviewed together twice, and c once, after the cutoff.
	return PhaseReport{
		reviews: map[string]timeSpan{"one": span(50, 48), "two": span(38, 37), "late": {now, now.Add(time.Hour)}},
		Specs: []PhaseRow{
			{Spec: "a", Events: []PhasePoint{point("start", 100), point("ready", 80), point("round", 48, "one"), point("round", 37, "two"), point("accepted", 36)}},
			{Spec: "b", Events: []PhasePoint{point("start", 90), point("ready", 60), point("round", 48, "one"), point("round", 37, "two"), point("accepted", 37)}},
			{Spec: "c", Events: []PhasePoint{point("start", 10), {Phase: "ready", At: now.Add(time.Hour)}}},
			{Spec: "old", Events: []PhasePoint{point("start", 9000), point("ready", 8900)}},
		},
	}
}

func TestCapacityHistory(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	h := readCapacityHistory(capacityReport(now), now)
	want := forecast.Samples{Implementation: []float64{20, 30}, Review: []float64{1, 2}, Rework: []float64{10}, Rounds: []int{2, 2}}
	if !reflect.DeepEqual(h.samples, want) {
		t.Fatal(h.samples)
	}
	// Of 40 busy hours, two implemented at once for 10. Corrections do not count.
	if h.implementers != (Concurrency{1, 2}) || h.reviewers != (Concurrency{1, 1}) {
		t.Fatal(h.implementers, h.reviewers)
	}
	// Three at once for one hour in a hundred is no history of three.
	brief := []timeSpan{{now, now.Add(100 * time.Hour)}, {now, now.Add(60 * time.Hour)}, {now, now.Add(time.Hour)}}
	if got := concurrency(brief); got != (Concurrency{2, 2}) {
		t.Fatal(got)
	}
}

func TestCapacityItemsReadTheState(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	at := func(phase string, hours int) PhasePoint {
		return PhasePoint{Phase: phase, At: now.Add(time.Duration(hours) * time.Hour)}
	}
	rows := []PhaseRow{
		{Spec: "a", Events: []PhasePoint{at("ready", -9), at("round", -5), at("accepted", -4)}},
		{Spec: "b", Events: []PhasePoint{at("ready", -9), at("round", -5), at("accepted", -4), at("round", -1), at("accepted", 1)}},
		{Spec: "c", Events: []PhasePoint{at("round", -1)}},
	}
	got := capacityItems(workGraph{work: []string{"a", "b", "c"}, needs: map[string][]string{"c": {"a", "b"}}}, map[string]bool{"a": true, "b": true}, rows, now)
	want := []forecast.Item{{Name: "a", Implemented: true, Accepted: true, ReadyAt: -9, Rounds: 1}, {Name: "b", Implemented: true, ReadyAt: -9, Rounds: 2}, {Name: "c", Needs: []int{0, 1}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
}

func TestCapacityScenarioKinds(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	rows := []PhaseRow{{Spec: "b", Events: []PhasePoint{{Phase: "ready", At: now.Add(-time.Hour)}, {Phase: "round", At: now.Add(-time.Minute)}, {Phase: "round", At: now.Add(time.Minute)}}}}
	h := capacityHistory{implementers: Concurrency{1, 2}, reviewers: Concurrency{1, 2},
		samples: forecast.Samples{Implementation: []float64{24, 24}, Review: []float64{24, 24}, Rework: []float64{24, 24}, Rounds: []int{2, 2}}}
	graph := workGraph{work: []string{"a", "b", "c"}, needs: map[string][]string{}}
	ask := func(q CapacityQuery) *CapacityEstimate {
		t.Helper()
		e, err := capacityScenario(q, graph, map[string]bool{"b": true}, h, rows, forecast.Policy{Name: forecast.Continuous, WIP: 9}, now)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := ask(CapacityQuery{ReduceBy: 10})
	if e.Kind != CapacityForecast || e.Implementers != 1 || e.Reviewers != 1 || len(e.Reductions) != 2 {
		t.Fatalf("%+v", e)
	}
	// One implementer corrects b, writes a and c, and corrects both: five days
	// of its own. The last review follows.
	if day := now.Add(6 * 24 * time.Hour); !e.Acceptance.P50.Equal(day) || !e.Acceptance.P85.Equal(day) {
		t.Fatal(e.Acceptance.P50, e.Acceptance.P85)
	}
	for _, r := range e.Reductions {
		// Two of each take five days. One more of a single role takes six.
		if !r.Reached || r.Added != 2 || r.Implementers != 2 || r.Kind != CapacityForecast || !r.Acceptance.Equal(now.Add(5*24*time.Hour)) {
			t.Fatalf("%+v", r)
		}
	}
	for _, r := range ask(CapacityQuery{ReduceBy: 20}).Reductions {
		// Four days take three of each, which was never seen.
		if !r.Reached || r.Added != 4 || r.Kind != CapacityScenario {
			t.Fatalf("%+v", r)
		}
	}
	for _, r := range ask(CapacityQuery{ReduceBy: 90}).Reductions {
		// Write, review, correct and review takes four days whoever is added.
		if r.Reached || !r.Acceptance.Equal(now.Add(4*24*time.Hour)) {
			t.Fatalf("%+v", r)
		}
	}
	for _, q := range []CapacityQuery{{Implementers: 3}, {Reviewers: 3}} {
		if e := ask(q); e.Kind != CapacityScenario {
			t.Fatalf("%+v: a concurrency never seen is called %s", q, e.Kind)
		}
	}
	h.samples.Implementation = h.samples.Implementation[:1]
	if e := ask(CapacityQuery{}); !strings.Contains(e.Unavailable, "implementations") || e.Acceptance.P50 != nil {
		t.Fatalf("%+v", e)
	}
}
