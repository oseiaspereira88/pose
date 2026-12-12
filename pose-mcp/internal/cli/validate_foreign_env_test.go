package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-engine-diagnoses-operating-pitfalls R3: the project variables
// that point to another project are named; those that point here are not.
func TestValidateNamesProjectVariablesOfAnotherProject(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	env := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }
	if got := foreignProjectEnv(root, env(map[string]string{"POSE_PROJECT_ROOT": root, "POSE_PROJECT_ROOTS": `{"here":"` + filepath.ToSlash(root) + `","there":"` + filepath.ToSlash(other) + `"}`, "POSE_DEFAULT_PROJECT_ID": "here"})); len(got) != 0 {
		t.Fatalf("this project's variables were named: %v", got)
	}
	got := foreignProjectEnv(root, env(map[string]string{"POSE_PROJECT_ROOT": other, "POSE_PROJECT_ROOTS": `{"there":"` + filepath.ToSlash(other) + `"}`}))
	if len(got) != 2 || !strings.Contains(got[0], "POSE_PROJECT_ROOT points to") || !strings.Contains(got[1], "names no root at this project") {
		t.Fatalf("another project's variables: %v", got)
	}
	got = foreignProjectEnv(root, env(map[string]string{"POSE_PROJECT_ROOTS": `{"here":"` + filepath.ToSlash(root) + `"}`, "POSE_DEFAULT_PROJECT_ID": "there"}))
	if len(got) != 1 || !strings.Contains(got[0], "POSE_DEFAULT_PROJECT_ID is there") {
		t.Fatalf("another default project: %v", got)
	}
}

// Spec pose-engine-diagnoses-operating-pitfalls R3: a check runs in the C
// locale whatever the caller's, and its own env still wins.
func TestValidateRunsChecksInTheCLocale(t *testing.T) {
	t.Setenv("LC_ALL", "pt_BR.UTF-8")
	t.Setenv("LANGUAGE", "pt_BR")
	root := checksFixture(t,
		map[string]any{"name": "locale", "program": "sh", "args": []string{"-c", `test "$LC_ALL" = C && test "$LANGUAGE" = C`}, "severity": "required"},
		map[string]any{"name": "own", "program": "sh", "args": []string{"-c", `test "$LC_ALL" = en_US.UTF-8`}, "severity": "required", "env": map[string]string{"LC_ALL": "en_US.UTF-8"}},
	)
	code, out := runValidate(t, root, "--jobs", "1", "--json", "result.json")
	for _, check := range loadRun(t, root).Checks {
		if check.Outcome != "pass" {
			t.Fatalf("%s: %s (exit %d): %s", check.Name, check.Outcome, code, out)
		}
	}
}

// Spec pose-engine-diagnoses-operating-pitfalls R5: results recorded outside
// results_path, or only as a report, are said not to be the closeout
// evidence; results_path itself, or no recording, says nothing.
func TestValidationResultsOutsideTheResultsPathAreNamed(t *testing.T) {
	const rp = ".pose/results/delivery-validation.json"
	for _, c := range []struct {
		jsonOut string
		report  bool
		named   bool
	}{{"other.json", false, true}, {"", true, true}, {rp, false, false}, {"./" + rp, true, false}, {"", false, false}} {
		got := validationEvidenceHint(rp, c.jsonOut, c.report, localeEN)
		if (got != "") != c.named || (c.named && !strings.Contains(got, "--json-out "+rp)) {
			t.Fatalf("%+v: %q", c, got)
		}
	}
	if got := validationEvidenceHint("", "other.json", true, localeEN); got != "" {
		t.Fatalf("no results_path: %q", got)
	}
}
