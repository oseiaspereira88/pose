package pose

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestResidualIdentitySnapshot(t *testing.T) {
	items := scanAssessmentFileForDebt(assessmentFile{RelPath: "a.go", Content: "// TODO TODO\n// TODO TODO\npanic(1);panic(2)\n\"TODO\""})
	if len(items) != 6 {
		t.Fatal(items)
	}
	seen := map[string]bool{}
	for _, f := range items {
		if seen[f.ID] || f.Limitation == "" || f.LegacyID == "" {
			t.Fatal(f)
		}
		seen[f.ID] = true
	}
}

func TestResidualIdentityFollowups(t *testing.T) {
	var stable string
	for _, file := range []string{"2026-10-01-work.md", "work/spec.md"} {
		root := t.TempDir()
		path := filepath.Join(root, ".pose/specs", file)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		s := Store{Root: root}
		for _, body := range []string{"- [open] @id(task) Same text\n- [open] @id(other) Same text", "- [open] Extra\n- [open] @id(other) Same text\n- [open] @id(task) Same\n  text", "- [open] @id(task) Same text"} {
			raw := "---\nslug: work\nstatus: done\n---\n## 7. Final Report\n### Follow-ups\n" + body + "\n"
			if err := os.WriteFile(path, []byte(raw), 0644); err != nil {
				t.Fatal(err)
			}
			obs, err := followupObligations(s.Root, FilesOrNative(s.FS), Followups(s).ReadFollowupCandidates, "proj.test", nil, "", nil)
			if err != nil || len(obs) != strings.Count(body, "- [open]") {
				t.Fatalf("%v %+v", err, obs)
			}
			att := BuildAttention(ObligationReport{Obligations: obs}, "")
			found := false
			for _, o := range obs {
				if o.Observation.Residual.TrackedID == "spec:work#task" {
					if stable == "" {
						stable = o.ID
					}
					if stable != o.ID || !slices.Contains(att.Residual, o.ID) {
						t.Fatal(o)
					}
					found = true
				} else if o.ID == stable {
					t.Fatal("merged intentions")
				}
			}
			got, err := os.ReadFile(path)
			if !found || err != nil || string(got) != raw {
				t.Fatal(obs, err)
			}
		}
	}
}

func TestResidualIdentityAliases(t *testing.T) {
	read := func(complete bool, decls ...string) []SpecFollowup {
		var items []SpecFollowup
		for i, d := range decls {
			id, _ := parseResidualPrefix("a", d+" issue")
			items = append(items, SpecFollowup{ResidualIdentity: id, Ordinal: i + 1})
		}
		resolveResiduals(items, complete)
		return items
	}
	old := "@id(now) @from(spec:old#then)"
	if got := read(true, old)[0]; got.Alias != "spec:old#then" || got.TrackedID != "spec:a#now" {
		t.Fatal(got)
	}
	for _, items := range [][]SpecFollowup{read(false, old), read(true, old, old), read(true, old, "@id(new) @from(spec:old#then)"), read(true, "@id(x) @from(spec:a#y)", "@id(y) @from(spec:a#x)"), read(true, "@id(x) @from(spec:a#x)"), read(true, "@id(!)"), read(true, "legacy")} {
		for _, f := range items {
			if f.IdentityLimit == "" || f.Alias != "" {
				t.Fatal(items)
			}
		}
	}
}
