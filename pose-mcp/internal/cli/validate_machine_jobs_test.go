package cli

import (
	valcap "github.com/harne8/pose-mcp/internal/validate"

	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-machine-use-settings R2, R4 (batch review F2, F3, F5): pose
// validate reads machine.jobs from the project, --jobs wins over it, the
// value applied is the one validated, and a value set aside is reported with
// its reason.
func TestValidateAppliesMachineJobsFromTheProject(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		stored, flag string
		jobs         int
		source       string
	}{
		{`3`, "", 3, "setting machine.jobs"},
		{`3`, "2", 2, "flag"},
		// machine.jobs keeps reading a number held in a string; only the
		// newer enum-or-int keys refuse it (batch round 28,
		// GroupsMachineJobsCompatibility).
		{`" 2 "`, "", 2, "setting machine.jobs"},
		{`"lots"`, "", 0, "machine.jobs was set aside"},
		// Batch round 14, N105: an unreadable file is not blamed on
		// machine.jobs.
		{"<broken file>", "", 0, "the settings file was set aside"},
	} {
		root := checksFixture(t, shellCheck("a", "true"))
		path := filepath.Join(root, ".pose", "policy", "settings.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		body := `{"schema_version":1,"values":{"machine.jobs":` + tc.stored + `}}`
		if tc.stored == "<broken file>" {
			body = `{"schema_version":1,`
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		args := []string{"--json", "result.json"}
		if tc.flag != "" {
			args = append(args, "--jobs", tc.flag)
		}
		if code, out := runValidate(t, root, args...); code != 0 {
			t.Fatalf("%s/%s: exit %d: %s", tc.stored, tc.flag, code, out)
		}
		run := loadRun(t, root)
		if tc.jobs != 0 && run.Jobs != tc.jobs || !strings.Contains(run.JobsSource, tc.source) {
			t.Fatalf("%s/%s: jobs=%d source=%q, want %d %q", tc.stored, tc.flag, run.Jobs, run.JobsSource, tc.jobs, tc.source)
		}
	}
}

// Batch review F1: machine.jobs=all without an effective memory budget is
// as conservative as auto.
func TestAllValidationJobsWithoutAMemoryBudgetIsConservative(t *testing.T) {
	t.Parallel()
	if got := valcap.AllJobs(valcap.Resources{CPUs: 32}); got > 4 {
		t.Fatalf("all without a memory budget ran %d checks at once", got)
	}
	if got := valcap.AllJobs(valcap.Resources{CPUs: 32, Memory: 64 << 30, MemoryKnown: true, Unresolved: true}); got > 4 {
		t.Fatalf("all under an unresolved cgroup ran %d checks at once", got)
	}
	if got := valcap.AllJobs(valcap.Resources{CPUs: 32, Memory: 64 << 30, MemoryKnown: true}); got <= 4 {
		t.Fatalf("all with a known budget stayed at %d", got)
	}
}

// Batch review F7: the scheduling line is reported when no check has a
// duration.
func TestValidationTimingNotesReportJobsWithoutDurations(t *testing.T) {
	t.Parallel()
	notes := validationTimingNotes(validationRunResult{Jobs: 3, JobsSource: "flag"})
	if len(notes) == 0 || !strings.Contains(notes[0], "jobs 3 (flag)") {
		t.Fatalf("no scheduling line: %v", notes)
	}
}
