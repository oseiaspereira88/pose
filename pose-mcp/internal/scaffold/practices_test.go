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
