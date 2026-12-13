package pose

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 33, N1502: a file move whose destination a later directory
// move carried on ends where that move put it: src/a to docs/a, then docs to
// arch, is resolved through arch/a, and held to the content it carried.
func TestAFileMoveEndsWhereALaterDirectoryMoveCarriedIt(t *testing.T) {
	for _, tc := range []struct {
		name    string
		body    string
		trusted bool
	}{{"same content", "package lib\n", true}, {"other content", "package other\n", false}} {
		t.Run(tc.name, func(t *testing.T) {
			root := relocationRepo(t)
			writeRelocated(t, root, "docs/a.go", "package lib\n")
			if _, err := (Store{Root: root}).RecordRelocation("src/a.go", "docs/a.go", "m"); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(filepath.Join(root, "docs"), filepath.Join(root, "arch")); err != nil {
				t.Fatal(err)
			}
			if _, _, err := (Store{Root: root}).RecordRelocationUndoable("docs", "arch", "m", true); err != nil {
				t.Fatal(err)
			}
			writeRelocated(t, root, "arch/a.go", tc.body)
			commitAll(t, root, "moves")
			for _, e := range LoadRelocationsIn(NativeFiles(), root) {
				if e.From == "src/a.go" {
					if !e.untrusted != tc.trusted {
						t.Fatalf("N1502: trusted=%v (%s), want %v", !e.untrusted, e.untrustedWhy, tc.trusted)
					}
					return
				}
			}
			t.Fatal("the file move is not read")
		})
	}
}
