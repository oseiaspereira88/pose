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
			if _, err := Evidence((Store{Root: root})).RecordRelocation("src/a.go", "docs/a.go", "m"); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(filepath.Join(root, "docs"), filepath.Join(root, "arch")); err != nil {
				t.Fatal(err)
			}
			if _, _, err := Evidence((Store{Root: root})).RecordRelocationUndoable("docs", "arch", "m", true); err != nil {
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

// Batch round 34, relocation N163: a directory moved before a file arrived
// in a directory of the same name never claims it: docs to arch, docs made
// again, then src/a to docs/a ends at docs/a, which HEAD holds.
func TestADirectoryMovedBeforeTheFileArrivedDoesNotClaimIt(t *testing.T) {
	root := relocationRepo(t)
	writeRelocated(t, root, "docs/readme.md", "old docs\n")
	commitAll(t, root, "docs")
	if err := os.Rename(filepath.Join(root, "docs"), filepath.Join(root, "arch")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Evidence((Store{Root: root})).RecordRelocationUndoable("docs", "arch", "m", true); err != nil {
		t.Fatal(err)
	}
	writeRelocated(t, root, "src/a.go", "package lib\n")
	commitAll(t, root, "src")
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "src", "a.go"), filepath.Join(root, "docs", "a.go")); err != nil {
		t.Fatal(err)
	}
	if _, err := Evidence((Store{Root: root})).RecordRelocation("src/a.go", "docs/a.go", "m"); err != nil {
		t.Fatal(err)
	}
	commitAll(t, root, "moves")
	for _, e := range LoadRelocationsIn(NativeFiles(), root) {
		if e.From == "src/a.go" {
			if e.untrusted {
				t.Fatalf("N163: a committed, matching docs/a.go was held to arch/a.go: %s", e.untrustedWhy)
			}
			return
		}
	}
	t.Fatal("the file move is not read")
}

// Batch round 34, relocation N163: at each stop the nearest moved parent
// carries the path: docs/sub to x carried docs/sub/a.go, and docs to arch,
// which moved what was left of docs, does not claim it.
func TestTheNearestMovedParentCarriesThePath(t *testing.T) {
	for _, order := range []bool{false, true} {
		root := relocationRepo(t)
		writeRelocated(t, root, "src/a.go", "package lib\n")
		writeRelocated(t, root, "docs/readme.md", "docs\n")
		commitAll(t, root, "src")
		if err := os.MkdirAll(filepath.Join(root, "docs", "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(root, "src", "a.go"), filepath.Join(root, "docs", "sub", "a.go")); err != nil {
			t.Fatal(err)
		}
		if _, err := Evidence((Store{Root: root})).RecordRelocation("src/a.go", "docs/sub/a.go", "m"); err != nil {
			t.Fatal(err)
		}
		moveSub := func() {
			if err := os.Rename(filepath.Join(root, "docs", "sub"), filepath.Join(root, "x")); err != nil {
				t.Fatal(err)
			}
			if _, _, err := Evidence((Store{Root: root})).RecordRelocationUndoable("docs/sub", "x", "m", true); err != nil {
				t.Fatal(err)
			}
		}
		moveDocs := func() {
			if err := os.Rename(filepath.Join(root, "docs"), filepath.Join(root, "arch")); err != nil {
				t.Fatal(err)
			}
			if _, _, err := Evidence((Store{Root: root})).RecordRelocationUndoable("docs", "arch", "m", true); err != nil {
				t.Fatal(err)
			}
		}
		moveSub()
		if order {
			// A second docs/sub that the docs move carried, so both moves
			// have a parent of the path in their source.
			writeRelocated(t, root, "docs/sub/other.md", "other\n")
		}
		moveDocs()
		commitAll(t, root, "moves")
		found := false
		for _, e := range LoadRelocationsIn(NativeFiles(), root) {
			if e.From == "src/a.go" {
				found = true
				if e.untrusted {
					t.Fatalf("N163: the nearest moved parent did not carry the path: %s", e.untrustedWhy)
				}
			}
		}
		if !found {
			t.Fatal("the file move is not read")
		}
	}
}
