package pose

import (
	"strings"
	"testing"
)

func TestTraceMutationsBindOnlyExplicitTests(t *testing.T) {
	prefix := "## 2. Requirements\n- R1: works\n## 6. Validation\n### Requirement trace\n- R1 [satisfied] test:T mutants:"
	m := `{"file":"mod/foo","original":"test:fake x","replacement":"","test":"T"}`
	tr := ParseRequirementTrace(prefix + "[" + m + "," + strings.Replace(m, "foo", "bar", 1) + "]")
	if len(tr.Errors) > 0 || len(tr.Requirements[0].Entry.Mutants) != 2 || len(tr.ByEvidence) != 1 {
		t.Fatalf("%+v", tr)
	}
	for _, bad := range []string{"[]", "null", "[" + strings.Replace(m, `"replacement":"",`, "", 1) + "]", "[{}]", "[" + m + "] tail", "[" + strings.Replace(m, "mod/", "../", 1) + "]", "[" + strings.Replace(m, "mod/", ".git/", 1) + "]", "[" + strings.Replace(m, `"T"`, `"fake"`, 1) + "]"} {
		if len(ParseRequirementTrace(prefix+bad).Errors) == 0 {
			t.Errorf("accepted %s", bad)
		}
	}
}
