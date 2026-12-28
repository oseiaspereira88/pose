package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestSpecPhasesTimeline(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	event := func(kind string, i int) ActivityEvent {
		return ActivityEvent{Kind: kind, OccurredAt: at.Add(time.Duration(i) * time.Hour).Format(time.RFC3339), Payload: map[string]string{"run": "r1", "decision": "approved", "status": ReviewRunCompleted}}
	}
	events := []ActivityEvent{event(ActivitySpecClosed, 5), event(ActivityRunConcluded, 3), event(ActivityReviewDecided, 4), event(ActivityRunConcluded, 3), event(ActivitySpecStarted, 0)}
	sp := Spec{Slug: "example", Body: "## 4. Tasks\n- [x] implement"}
	ready := PhasePoint{Phase: "ready", At: at.Add(2 * time.Hour)}
	row := phaseRow(sp, events, ready)
	if row.Partial || row.Rounds != 1 || row.Seconds["implementation"] != 7200 || row.Seconds["review"] != 7200 || row.Seconds["closeout"] != 3600 || row.Events[2].Run != "r1" {
		t.Fatal(row)
	}
	sp.Body += "\n- [ ] test"
	if row := phaseRow(sp, events, ready); !row.Partial || len(row.Seconds) != 1 {
		t.Fatal(row)
	}
	if row := phaseRow(sp, nil, ready); !row.Partial || len(row.Seconds) != 0 {
		t.Fatal(row)
	}
}

func TestSpecPhasesOverride(t *testing.T) {
	root := activityRepo(t, "tester")
	s := Store{Root: root}
	dir := filepath.Join(root, ".pose", "specs")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "example.md"), []byte("---\nslug: example\nstatus: done\n---\n# Spec: Example\n## 4. Tasks\n- [x] shipped\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", root, "commit", "--allow-empty", "-m", "work", "-m", "POSE-Spec: example").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	got, err := s.SpecPhases("project")
	if err != nil || got.Partial != 1 || len(got.Specs) != 1 || len(got.Specs[0].Events) != 1 || got.Specs[0].Events[0].Source != activityGit(root, "rev-parse", "HEAD") {
		t.Fatal(got, err)
	}
	stamp := time.Now().Add(-time.Hour).UTC()
	if err := s.MarkImplementationReady("example", stamp); err != nil {
		t.Fatal(err)
	}
	got, err = s.SpecPhases("spec:example")
	if err != nil || len(got.Specs) != 1 || len(got.Specs[0].Events) != 1 || !got.Specs[0].Events[0].At.Equal(stamp) {
		t.Fatal(got, err)
	}
}
