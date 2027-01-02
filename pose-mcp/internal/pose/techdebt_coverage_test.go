package pose

import (
	specapi "github.com/harne8/pose-mcp/internal/specs"
	"strings"
	"testing"
)

func TestTechDebtIDIsDerivedFromMarkerIdentityNotScanPosition(t *testing.T) {
	first := techDebtID("internal/pose/state.go", "TODO", "// TODO: reconcile the ledger")
	same := techDebtID("internal/pose/state.go", "TODO", "// TODO: reconcile the ledger")
	if first != same {
		t.Errorf("the same marker must keep the same id: %s != %s", first, same)
	}

	// Adding an unrelated marker anywhere in the scan leaves this one alone.
	other := techDebtID("internal/pose/state.go", "FIXME", "// FIXME: drop the cache")
	if other == first {
		t.Error("different markers must not collide")
	}

	// The same text in another file is a different debt.
	elsewhere := techDebtID("internal/cli/report.go", "TODO", "// TODO: reconcile the ledger")
	if elsewhere == first {
		t.Error("the same marker text in another file must be a different debt")
	}

	// Moving down the file is not a new debt: the line number is excluded on
	// purpose, or an id would change whenever unrelated code is inserted above.
	if !strings.HasPrefix(first, "DEBT-") || len(first) != len("DEBT-")+8 {
		t.Errorf("unexpected id shape: %s", first)
	}
}
func TestDocumentCoversDebtRequiresMarkerEvidence(t *testing.T) {
	items := scanAssessmentFileForDebt(assessmentFile{RelPath: "a.go", Content: "// TODO a\n// TODO b"})
	a, b := items[0], items[1]
	section := "### Debt commitments\n- covers: " + a.ID
	if ids := specapi.DebtCommitments(section, "in-progress"); !ids[a.ID] || ids[b.ID] {
		t.Fatal(ids)
	}
	for _, body := range []string{"a.go", a.ID, section + "-more", "not " + section, strings.Replace(section, "\n", "\nExample only:\n", 1), "~~~\n" + section + "\n~~~", "<!--\n" + section + "\n-->", "    ### Debt commitments\n    - covers: " + a.ID} {
		if specapi.DebtCommitments(body, "in-progress")[a.ID] {
			t.Error(body)
		}
	}
	if specapi.DebtCommitments(section, "draft")[a.ID] || mentionsDebt("a.go.bak dir/a.go "+a.ID+"x", a) || !mentionsDebt("see a.go.", a) {
		t.Fatal("scope")
	}
}
