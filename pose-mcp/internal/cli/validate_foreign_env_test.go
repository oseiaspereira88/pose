package cli

import (
	"path/filepath"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"strings"
	"testing"
)

// Spec pose-engine-diagnoses-operating-pitfalls R3: the project variables
// that point to another project are named; those that point here are not.
func TestValidateNamesProjectVariablesOfAnotherProject(t *testing.T) {
	t.Parallel()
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
	if len(got) != 1 || !strings.Contains(got[0], `POSE_DEFAULT_PROJECT_ID is "there"`) {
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
	t.Parallel()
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

// Batch round 30, N5: the suggested command takes results_path as one shell
// operand, whatever it holds.
func TestTheSuggestedValidateCommandQuotesItsPath(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]string{
		".pose/results/delivery-validation.json": "`pose validate --json-out .pose/results/delivery-validation.json`",
		"my results/x.json":                      "`pose validate --json-out 'my results/x.json'`",
		"r$(id)'.json":                           "`pose validate --json-out 'r$(id)'\\''.json'`",
	} {
		for _, locale := range []cliLocale{localeEN, localePtBR} {
			if got := validationEvidenceHint(path, "other.json", false, locale); !strings.Contains(got, want) {
				t.Errorf("N5: %q gives %q, want %s", path, got, want)
			}
		}
	}
}

// Batch round 30, N2 and N11: a foreign default ID is named against
// .pose/project.json without a roots map, and a map alias does not override
// the declaration; the environment's values are quoted.
func TestTheDefaultProjectIDIsComparedWithTheDeclaration(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, ".pose/project.json", `{"schema_version":1,"project_id":"declared"}`+"\n")
	if id, ok, err := posemodel.ReadProjectFile(root); err != nil || !ok || id != "declared" {
		t.Fatalf("fixture: project.json reads %q %v %v", id, ok, err)
	}
	env := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }
	if got := foreignProjectEnv(root, env(map[string]string{"POSE_DEFAULT_PROJECT_ID": "other"})); len(got) != 1 || !strings.Contains(got[0], "this project is declared") {
		t.Fatalf("N2: a foreign default ID without a roots map: %v", got)
	}
	if got := foreignProjectEnv(root, env(map[string]string{"POSE_PROJECT_ROOTS": `{"alias":"` + filepath.ToSlash(root) + `"}`, "POSE_DEFAULT_PROJECT_ID": "alias"})); len(got) == 0 || !strings.Contains(strings.Join(got, "|"), "this project is declared") {
		t.Fatalf("N2: a map alias overrode the declaration: %v", got)
	}
	if got := foreignProjectEnv(root, env(map[string]string{"POSE_DEFAULT_PROJECT_ID": "declared"})); len(got) != 0 {
		t.Fatalf("N2: the declared ID was named: %v", got)
	}
	got := foreignProjectEnv(root, env(map[string]string{"POSE_PROJECT_ROOT": "/elsewhere\nerror: forged"}))
	if len(got) != 1 || strings.Contains(got[0], "\n") {
		t.Fatalf("N11: a raw environment value reached the hint: %q", got)
	}
}

// Batch round 31, Binding: both directions of a binding are checked, as the
// resolver checks them: this project's id mapped elsewhere, and this root
// bound to another id than the declared one, or to more than one.
func TestBothDirectionsOfTheBindingAreChecked(t *testing.T) {
	t.Parallel()
	root, other := t.TempDir(), t.TempDir()
	writeCloseoutCLIFile(t, root, ".pose/project.json", `{"schema_version":1,"project_id":"local"}`+"\n")
	env := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }
	r, o := filepath.ToSlash(root), filepath.ToSlash(other)
	got := foreignProjectEnv(root, env(map[string]string{"POSE_PROJECT_ROOTS": `{"local":"` + o + `","alias":"` + r + `"}`}))
	flat := strings.Join(got, "|")
	if !strings.Contains(flat, `maps local, this project's id, to`) || !strings.Contains(flat, `binds this project to "alias"`) {
		t.Fatalf("Binding: a foreign binding was missed: %v", got)
	}
	got = foreignProjectEnv(root, env(map[string]string{"POSE_PROJECT_ROOTS": `{"local":"` + r + `","alias":"` + r + `"}`}))
	if !strings.Contains(strings.Join(got, "|"), "more than one id (alias, local)") {
		t.Fatalf("Binding: an ambiguous binding was missed: %v", got)
	}
	if got := foreignProjectEnv(root, env(map[string]string{"POSE_PROJECT_ROOTS": `{"local":"` + r + `","there":"` + o + `"}`})); len(got) != 0 {
		t.Fatalf("Binding: a consistent binding was named: %v", got)
	}
}
