package pose

import (
	"testing"
	"time"
)

func TestStorageRetentionClocks(t *testing.T) {
	date := func(day string) time.Time {
		t.Helper()
		v, e := time.Parse(time.DateOnly, day)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	now := date("2024-03-30")
	closed := date("2024-02-29")
	for _, tc := range []struct {
		name   string
		events []time.Time
		want   string
	}{
		{"leap-year", []time.Time{closed}, "2024-03-30"},
		{"later verified consolidation", []time.Time{closed, date("2024-03-01")}, "2024-03-31"},
		{"later release", []time.Time{closed, date("2024-03-01"), date("2024-03-04")}, "2024-04-03"},
		{"no event", nil, ""}, {"missing", []time.Time{closed, {}}, ""},
		{"regressive", []time.Time{closed, date("2024-02-28")}, ""},
		{"future", []time.Time{closed, date("2024-03-31")}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := retentionDeadline(now, 30, tc.events...)
			if tc.want == "" && ok || tc.want != "" && (!ok || got.Format(time.DateOnly) != tc.want) {
				t.Fatalf("%v %v", got, ok)
			}
		})
	}
	g := newStorageReferences("proj.sample")
	g.scopes["spec:closed"] = &storageClock{status: "done", closed: "2024-02-29", logs: []time.Time{date("2024-03-23")}}
	g.scopes["spec:reopened"] = &storageClock{status: "in-progress", closed: "2020-01-01"}
	g.scopes["spec:missing"] = &storageClock{status: "done"}
	g.pin("spec:closed", "hold", "explicit-hold")
	report, err := g.forecast(now, RetentionOptions{})
	if err != nil || report.Eligible != 0 || len(report.Profiles) != 3 || report.Suspended != 1 || report.Unknown != 1 {
		t.Fatalf("%+v %v", report, err)
	}
	e, b, a := report.Profiles[0], report.Profiles[1], report.Profiles[2]
	if e.Evidence.Reached != 1 || e.Logs.Reached != 1 || b.Evidence.Reached != 0 || b.Logs.Reached != 0 || a.Evidence.Days != nil || a.Logs.Days != nil || a.Logs.Reached != 0 {
		t.Fatal(report.Profiles)
	}
	if _, err = g.forecast(now, RetentionOptions{Profile: "unknown"}); err == nil {
		t.Fatal("accepted unknown profile")
	}
}

func TestStorageRetentionProjectedClockIgnoresMtime(t *testing.T) {
	root := storageProject(t, "proj.sample", map[string]string{
		"specs/old.md":                  "---\nslug: old\nstatus: done\ncompleted_at: 2024-02-29\n---\n",
		"policy/storage-retention.json": `{"schema_version":1,"holds":["spec:old"]}`,
	})
	before := readStorageTest(t, root)
	if len(before.losses) != 0 {
		t.Fatal(before.losses)
	}
	now := time.Date(2024, 3, 30, 0, 0, 0, 0, time.UTC)
	opts := RetentionOptions{Scope: "spec:old", Profile: "essential"}
	r, err := before.forecast(now, opts)
	if err != nil || !r.Complete || r.Eligible != 0 || r.ScopeClosed == nil || r.Profiles[0].Evidence.Reached != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	storageFixture(t, root, "policy/storage-retention.json", `{"schema_version":1,"profile":"essential"}`)
	bad := readStorageTest(t, root)
	if bad.losses["invalid-retention-policy"] == 0 || bad.digest == before.digest {
		t.Fatal("unapproved setting accepted")
	}
}
