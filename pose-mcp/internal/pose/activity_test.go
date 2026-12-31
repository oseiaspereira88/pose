package pose

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

func activityRepo(t *testing.T, userName string) string {
	t.Helper()
	root := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", userName}, {"config", "user.email", "person@example.invalid"}, {"commit", "-q", "--allow-empty", "-m", "base"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return root
}

// Spec pose-activity-events-journal R1, R3, R4, R5.
func TestActivityEventsAreStableBoundedAndCarryNoEmail(t *testing.T) {
	t.Setenv("CLAUDECODE", "")
	for _, entry := range os.Environ() {
		if name, _, _ := strings.Cut(entry, "="); strings.HasPrefix(name, "CODEX_") {
			t.Setenv(name, "")
			os.Unsetenv(name)
		}
	}
	os.Unsetenv("CLAUDECODE")
	root := activityRepo(t, "Dev Name")
	s := ProjectRead{Root: root}
	payload := map[string]string{"bundle": "rvb-1", "notes": "free text is dropped", "status": "someone@example.invalid"}
	for i := 0; i < 2; i++ {
		if err := Activities(s.Root, s.Federation.ProjectID).RecordActivity(settingapi.ActivityBundleSealed, "alpha", payload, "rvb-1"); err != nil {
			t.Fatal(err)
		}
	}
	if err := Activities(s.Root, s.Federation.ProjectID).RecordActivity(settingapi.ActivitySpecStarted, "beta", nil, "plan-1"); err != nil {
		t.Fatal(err)
	}
	events, err := ReadActivity(root, ActivityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	// R1/R4: a repeated operation has one event id and is listed once.
	if len(events) != 2 {
		t.Fatalf("R1/R4: %d events, want 2 (the repeated seal once): %+v", len(events), events)
	}
	for _, e := range events {
		raw, _ := json.Marshal(e)
		// R5 and the constraint: no email, no free text.
		if strings.Contains(string(raw), "@") || strings.Contains(string(raw), "free text") {
			t.Fatalf("an event carries an email or free text: %s", raw)
		}
		if e.Actor != "Dev Name" || e.Schema != ActivitySchema || e.Head == "" || e.Branch == "" {
			t.Fatalf("R1/R5: event %+v", e)
		}
	}
	if only, _ := ReadActivity(root, ActivityFilter{Spec: "alpha"}); len(only) != 1 || only[0].Kind != settingapi.ActivityBundleSealed {
		t.Fatalf("R4: --spec selected %+v", only)
	}
	if later, _ := ReadActivity(root, ActivityFilter{Since: time.Now().Add(time.Hour)}); len(later) != 0 {
		t.Fatalf("R4: --since kept %d events", len(later))
	}

	// R5: a Git name holding an email is never an actor; a pseudonym is.
	other := activityRepo(t, "dev@example.invalid")
	if actor := activityActor(other); actor != "unknown" {
		t.Fatalf("R5: actor %q", actor)
	}
	raw, err := settingapi.ParseSettingValue(mustSetting(t, settingapi.SettingActivityActor), "pseudonym:dev-7")
	if err != nil {
		t.Fatal(err)
	}
	if err := SettingsDisk(other).Replace(settingapi.ProjectSettings{SchemaVersion: 1, Values: map[string]json.RawMessage{settingapi.SettingActivityActor: raw}}); err != nil {
		t.Fatal(err)
	}
	if _, err := settingapi.ParseSettingValue(mustSetting(t, settingapi.SettingActivityActor), "pseudonym:a@b"); err == nil {
		t.Fatal("R5: a pseudonym holding an email was accepted")
	}
	if actor := activityActor(other); actor != "dev-7" {
		t.Fatalf("R5: pseudonym actor %q", actor)
	}

	// R3: a journal that cannot be written is an error for the caller to
	// warn about, never a panic; the journal is bounded and rotates.
	dir := activityGit(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	journal := filepath.Join(dir, activityJournalName)
	if err := os.Truncate(journal, activityJournalMaxBytes); err != nil {
		t.Fatal(err)
	}
	if err := Activities(s.Root, s.Federation.ProjectID).RecordActivity(settingapi.ActivitySpecClosed, "beta", nil, "close"); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(journal + ".1"); err != nil || info.Size() != activityJournalMaxBytes {
		t.Fatalf("R3: the full journal was not rotated: %v", err)
	}
	if info, _ := os.Stat(journal); info.Size() >= activityJournalMaxBytes {
		t.Fatalf("R3: the journal passed its bound: %d", info.Size())
	}
	os.Remove(journal)
	if err := os.Mkdir(journal, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Activities(s.Root, s.Federation.ProjectID).RecordActivity(settingapi.ActivitySpecClosed, "beta", nil, "close-again"); err == nil {
		t.Fatal("R3: an unwritable journal was not reported")
	}
}

func mustSetting(t *testing.T, key string) settingapi.SettingDefinition {
	t.Helper()
	def, ok := settingapi.LookupSetting(key)
	if !ok {
		t.Fatalf("setting %s is not registered", key)
	}
	return def
}

// R2: a seal, a dispatched run and its conclusion each leave an event.
func TestASealedAndReviewedSpecLeavesItsActivity(t *testing.T) {
	f := provenanceRunFixture(t, "openai", "probe-model")
	plan, err := DispatchPlans(f.store).PlanReviewDispatch(f.bundle.BundleID, "review", "fixture labelled notes", "fake", "probe")
	if err != nil {
		t.Fatal(err)
	}
	run, err := DispatchRuns(f.store).RunReviewDispatchContext(context.Background(), plan, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	events, err := ReadActivity(f.store.Root, ActivityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	sealed, dispatched, concluded := 0, 0, 0
	for _, e := range events {
		switch {
		case e.Kind == settingapi.ActivityBundleSealed && e.Payload["bundle"] == f.bundle.BundleID:
			sealed++
		// J01, J08: the dispatch is keyed by the admitted attempt, which the
		// terminal event carries too.
		case e.Kind == settingapi.ActivityRunDispatched && e.Payload["bundle"] == f.bundle.BundleID && run.AttemptID != "" && e.Payload["attempt"] == run.AttemptID:
			dispatched++
		case e.Kind == settingapi.ActivityRunConcluded && e.Payload["run"] == run.RunID:
			concluded++
			if e.Spec != "backend" || e.Payload["status"] != run.Status || e.Payload["attempt"] != run.AttemptID {
				t.Fatalf("R2: conclusion %+v", e)
			}
		}
	}
	if sealed != 1 || dispatched != 1 || concluded != 1 {
		t.Fatalf("R2: sealed %d, dispatched %d, concluded %d", sealed, dispatched, concluded)
	}
}

func TestActivityRefusesAliasedGeneration(t *testing.T) {
	dir := t.TempDir()
	journal := filepath.Join(dir, "events")
	alias := filepath.Join(dir, "alias")
	if err := os.WriteFile(journal, []byte("old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(journal, alias); err != nil {
		t.Skip(err)
	}
	info, err := os.Stat(journal)
	if err != nil {
		t.Fatal(err)
	}
	if !extraHardLinks(info) {
		t.Skip("link count unavailable")
	}
	for _, size := range []int64{4, activityJournalMaxBytes, activityReadMaxBytes + 1} {
		if err := os.Truncate(alias, size); err != nil {
			t.Fatal(err)
		}
		if err := appendActivityLine(journal, []byte("new\n")); err == nil {
			t.Fatal("accepted alias", size)
		}
		if current, err := os.Stat(journal); err != nil || !os.SameFile(current, info) || current.Size() != size {
			t.Fatal("changed journal", size, err)
		}
	}
}

func TestActivityRotationProtectsPriorGeneration(t *testing.T) {
	for _, suffix := range []string{".1", ".overgrown"} {
		t.Run(suffix, func(t *testing.T) {
			dir := t.TempDir()
			name := filepath.Join(dir, activityJournalName)
			if err := os.WriteFile(name, nil, 0600); err != nil {
				t.Fatal(err)
			}
			size := int64(activityJournalMaxBytes)
			if suffix == ".overgrown" {
				size = activityReadMaxBytes + 1
			}
			if err := os.Truncate(name, size); err != nil {
				t.Fatal(err)
			}
			prior := name + suffix
			if err := os.WriteFile(prior, []byte("kept"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Link(prior, filepath.Join(dir, "session")); err != nil {
				t.Fatal(err)
			}
			if err := appendActivityLine(name, []byte("{}\n")); err == nil {
				t.Fatal("replaced shared prior generation")
			}
			if got, err := os.ReadFile(prior); err != nil || string(got) != "kept" {
				t.Fatal("changed prior", err)
			}
			if info, err := os.Stat(name); err != nil || info.Size() != size {
				t.Fatal("changed active", err)
			}
		})
	}
}

func TestActivityRotationCountsSeparator(t *testing.T) {
	path := filepath.Join(t.TempDir(), activityJournalName)
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	line := []byte("{}\n")
	if err := os.Truncate(path, activityJournalMaxBytes-int64(len(line))); err != nil {
		t.Fatal(err)
	}
	if err := appendActivityLine(path, line); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(line) {
		t.Fatal("partial tail exceeded rotation bound", len(got), err)
	}
}
