package scaffold

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/scaffold/practices"
)

func practiceSource(t *testing.T) ([]byte, []practices.Practice) {
	t.Helper()
	raw, err := fs.ReadFile(Dist(), ".pose/rules/operating-practices.json")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := practices.Parse(raw, os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	return raw, rows
}

func TestOperatingPracticesPagesMatchCatalog(t *testing.T) {
	_, rows := practiceSource(t)
	root := poseDistDir(t)
	for name, expected := range practices.Pages(rows) {
		raw, err := os.ReadFile(filepath.Join(root, "docs-site", "docs", name))
		if err != nil || string(raw) != expected {
			t.Errorf("%s drifted, run go generate ./internal/scaffold: %v", name, err)
		}
	}
}

func TestOperatingPracticesRejectMissingReferencesAndTranslation(t *testing.T) {
	_, rows := practiceSource(t)
	for _, state := range []string{"diagnosed", "enforced"} {
		for _, ref := range []string{"", "internal/cli/suggest.go#Missing", "internal/cli/absent.go#cmdSuggestChanges"} {
			m := rows[0]
			m.State, m.Engine = state, ref
			raw, _ := json.Marshal([]practices.Practice{m})
			if _, err := practices.Parse(raw, os.DirFS("../..")); err == nil {
				t.Errorf("accepted %s %q", state, ref)
			}
		}
	}
	rows[0].Portuguese.Action = ""
	raw, _ := json.Marshal(rows)
	if _, err := practices.Parse(raw, os.DirFS("../..")); err == nil || !strings.Contains(err.Error(), "translation") {
		t.Fatal(err)
	}
}

func TestOperatingPracticesSkillReferences(t *testing.T) {
	_, rows := practiceSource(t)
	known := map[string]bool{}
	for _, row := range rows {
		known[row.ID] = true
	}
	for skill, required := range map[string][]string{
		"feature":               {"spec-need", "measure-path", "keep-indexes", "fixture-identity", "mutation-witness"},
		"bugfix":                {"spec-need", "measure-path", "keep-indexes", "fixture-identity", "mutation-witness"},
		"review":                {"first-inventory", "batch-triage", "batch-order", "batch-finish"},
		"spec-closeout":         {"batch-triage", "batch-order", "batch-finish", "closed-followup"},
		"knowledge":             {"measure-path"},
		"recurrence-escalation": {"spec-need"},
	} {
		for _, prefix := range []string{"", "locales/pt-BR/"} {
			paths := []string{prefix + ".agents/skills/pose-" + skill + "/SKILL.md"}
			if skill == "feature" || skill == "review" || skill == "bugfix" {
				paths = append(paths, prefix+".pose/workflows/"+skill+".md")
			}
			for _, name := range paths {
				raw, err := fs.ReadFile(Dist(), name)
				if err != nil {
					t.Fatal(err)
				}
				for _, id := range required {
					if !known[id] || !strings.Contains(string(raw), "`"+id+"`") {
						t.Errorf("%s lacks practice %s", name, id)
					}
				}
				if skill == "recurrence-escalation" {
					for _, state := range []string{"documented", "diagnosed", "enforced"} {
						if !strings.Contains(string(raw), state) {
							t.Error(name, state)
						}
					}
				}
				if skill == "knowledge" && !strings.Contains(string(raw), "practice candidate") && !strings.Contains(string(raw), "candidata a prática") {
					t.Error(name)
				}
			}
		}
	}
}
