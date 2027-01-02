package pose

import (
	"os"
	"os/exec"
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
	e, err := EstimateFromCheckout(s, "project", before, now, EstimateOptions{})
	if err != nil || e.Reconstructed == nil || !reflect.DeepEqual(e.Reconstructed.Work, []string{"dep"}) || !reflect.DeepEqual(e.Work, []string{"dep", "work"}) || e.Implementation.Prior == nil || e.Implementation.Prior.Members != 1 {
		t.Fatal(e, err)
	}
	writeReviewFixture(t, before, ".pose/specs/uncommitted.md", "bad")
	if _, err := EstimateFromCheckout(s, "project", before, now, EstimateOptions{}); err == nil {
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
		e, err := EstimateFromCheckout(s, scope, before, time.Now().Add(time.Hour), EstimateOptions{})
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

func TestScoreReplay(t *testing.T) {
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	day := func(n int) *time.Time { at := now.AddDate(0, 0, n); return &at }
	yes, no := true, false
	specs := map[string]Spec{
		"open": {Status: "in-progress"}, "gone": {Status: "cancelled"}, "dated": {Status: "done"},
		"closed": {Status: "done", CompletedAt: "2026-12-10"}, "undated": {Status: "done"}, "traced": {Status: "in-progress"},
	}
	dates := map[string]time.Time{"dated": *day(-10)}
	for name, tc := range map[string]struct {
		work     []string
		p50, p85 *time.Time
		outcome  string
		in50     *bool
		in85     *bool
	}{
		"observed between":      {[]string{"dated", "gone"}, day(-12), day(-8), "observed", &no, &yes},
		"late for both":         {[]string{"dated", "open"}, day(-3), day(-2), "late", &no, &no},
		"open, one date ahead":  {[]string{"open"}, day(-3), day(5), "late", &no, nil},
		"open, both ahead":      {[]string{"open"}, day(3), day(5), "pending", nil, nil},
		"closed in time":        {[]string{"closed"}, day(-10), day(-5), "bounded", &yes, &yes},
		"closed after p50":      {[]string{"closed"}, day(-20), day(-5), "bounded", nil, &yes},
		"late without closure":  {[]string{"dated", "undated"}, day(-12), day(-5), "bounded", &no, nil},
		"nothing to go on":      {[]string{"undated"}, day(-5), day(-3), "unknown", nil, nil},
		"absent from catalogue": {[]string{"removed"}, day(-5), day(-3), "unknown", nil, nil},
		"all cancelled":         {[]string{"gone"}, day(-5), day(-3), "unknown", nil, nil},
		"implemented, undated":  {[]string{"traced"}, day(-5), day(-3), "unknown", nil, nil},
		"no forecast":           {[]string{"dated"}, nil, nil, "unforecastable", nil, nil},
	} {
		got := scoreReplay(Forecast{P50: tc.p50, P85: tc.p85}, tc.work, dates, map[string]bool{"traced": true}, specs, now)
		if got.Outcome != tc.outcome || !reflect.DeepEqual(got.Within50, tc.in50) || !reflect.DeepEqual(got.Within85, tc.in85) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// Each origin takes the members Git had then, in the layout of then, and never
// learns from what came after it.
func TestEstimateCalibrationReplaysTheCatalogue(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	week := func(n int) time.Time { return now.Add(-time.Duration(n) * forecastWeek) }
	runStateTestGit(t, root, "init", "-q")
	commit := func(at time.Time, files map[string]string) {
		t.Helper()
		for name, body := range files {
			writeReviewFixture(t, root, name, body)
		}
		runStateTestGit(t, root, "add", "-A")
		cmd := exec.Command("git", "-C", root, "-c", "user.name=F", "-c", "user.email=f@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "state")
		cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE="+at.Format(time.RFC3339), "GIT_AUTHOR_DATE="+at.Format(time.RFC3339))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	spec := func(slug, status string) string {
		return "---\nslug: " + slug + "\nstatus: " + status + "\n---\n# Spec: " + slug + "\n"
	}
	plan := func(specs string) string {
		return "---\nslug: plan\nstatus: active\n---\n## Milestone: m\n- specs: " + specs + "\n"
	}
	commit(week(5).Add(-time.Hour), map[string]string{
		".pose/specs/2026-10-01-old.md": spec("old", "done"), ".pose/specs/2026-10-01-older.md": spec("older", "done"),
		".pose/specs/first/spec.md": spec("first", "in-progress"), ".pose/specs/parts/intent.md": "# Spec: parts\n",
		".pose/specs/parts/STATUS.md": "status: in-progress\n", ".pose/roadmaps/plan.md": plan("first, parts"),
	})
	commit(week(2).Add(-time.Hour), map[string]string{".pose/specs/2026-11-01-second.md": spec("second", "draft"), ".pose/roadmaps/plan.md": plan("first, second")})

	point := func(slug string, at time.Time) PhaseRow {
		return PhaseRow{Spec: slug, Events: []PhasePoint{{Phase: "ready", At: at}}}
	}
	rows := []PhaseRow{point("old", week(6)), point("older", week(7)), point("first", week(4)), point("second", now.Add(-time.Hour))}
	current := map[string]Spec{"old": {Status: "done"}, "older": {Status: "done"}, "first": {Status: "done"}, "parts": {Status: "cancelled"}, "second": {Status: "in-progress"}}
	got, err := FlowFor(ProjectRead{Root: root}).calibrate("roadmap:plan", now, rows, current)
	if err != nil || len(got.Origins) != replayOrigins {
		t.Fatal(got, err)
	}
	if o := got.Origins[4]; o.Work != 2 || o.Revision == "" || o.Implementation == nil || o.Implementation.Outcome != "observed" || !o.Implementation.Completed.Equal(week(4)) {
		t.Fatalf("five weeks ago: %+v %+v", o, o.Implementation)
	}
	if o := got.Origins[1]; o.Work != 2 || o.Implementation.Outcome != "observed" || !o.Implementation.Completed.Equal(now.Add(-time.Hour)) {
		t.Fatalf("two weeks ago: %+v %+v", o, o.Implementation)
	}
	if o := got.Origins[5]; o.Unavailable == "" || o.Implementation != nil {
		t.Fatalf("before the first revision: %+v", o)
	}
	if got.Implementation.Scored50 != 5 || got.Acceptance.Scored50 != 0 {
		t.Fatalf("%+v", got)
	}
	later := append([]PhaseRow{point("third", week(3))}, rows...)
	current["third"] = Spec{Status: "done"}
	again, err := FlowFor(ProjectRead{Root: root}).calibrate("roadmap:plan", now, later, current)
	if err != nil || !reflect.DeepEqual(again.Origins[4], got.Origins[4]) {
		t.Fatal("a later delivery changed an earlier forecast", err)
	}
}

// A forecast saved before the digests existed is compared by distribution when
// the evidence still gives its sample, and by averages when it does not.
func TestEstimateRestoresMissingDigests(t *testing.T) {
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	samples := []deliverySample{{now.Add(-2 * forecastWeek), 1}, {now.Add(-2 * forecastWeek), 3}, {now, 2}}
	full := simulateDelivery(samples, now, 1)
	legacy := full
	legacy.WeeklyDigest, legacy.EffortDigest = "", ""
	if !restoreDigests(&legacy, append(samples, deliverySample{now.Add(time.Hour), 9}), now) || !reflect.DeepEqual(legacy, full) {
		t.Fatal(legacy)
	}
	legacy.WeeklyDigest, legacy.EffortDigest = "", ""
	if restoreDigests(&legacy, samples[1:], now) || legacy.EffortDigest != "" {
		t.Fatal("restored from another sample", legacy)
	}
}

// A spec that only waits for its review is not implementation left to do, even
// with no date for when it got there.
func TestEstimateUndatedImplementation(t *testing.T) {
	row := phaseRow(Spec{Slug: "work", Status: "in-progress", Body: tracedWorkBody}, nil, PhasePoint{Phase: "ready", At: time.Now()})
	all := map[string]Spec{"work": {Status: "in-progress"}}
	rows, work := []PhaseRow{row}, []string{"work", "other"}
	h := throughputHistory(rows, all, time.Now())
	if h.remaining(work) != 2 {
		t.Fatal("a past forecast learned today's state", h)
	}
	if h = h.withUndated(rows); h.remaining(work) != 1 || len(h.ready) != 0 {
		t.Fatal(row, h)
	}
}
