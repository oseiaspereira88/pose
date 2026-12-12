package pose

import (
	"os/exec"
	"strings"
	"testing"
)

// Spec pose-instance-relocation-journal R4: a declared artifact the engine
// moved (a knowledge archive) exists where the journal says it went; an
// unrecorded or ambiguous move is still a missing artifact.
func TestADeclaredArtifactTheEngineMovedExistsWhereTheJournalSays(t *testing.T) {
	from, to := ".pose/knowledge/2026-10-20-handoff.md", ".pose/knowledge/archive/2026-10-20-handoff.md"
	claims := []ArtifactClaim{{Spec: "alpha", Action: "created", Path: from}}
	specs := []Spec{{Slug: "alpha", Status: "done"}}
	tracked := []string{to, ".pose/knowledge/other.md", ".pose/specs/alpha.md"}
	existence := func(relocations []RelocationEntry) int {
		graph := BuildDeliveryIntegrityWithJournalIn(nil, specs, claims, nil, tracked, ArtifactPolicy{}, nil, nil, relocations)
		n := 0
		for _, f := range graph.Findings {
			if f.Code == "existence" {
				n++
			}
		}
		return n
	}
	moved := RelocationEntry{From: from, To: to, Operation: "knowledge-archive"}
	if n := existence([]RelocationEntry{moved}); n != 0 {
		t.Fatalf("an archived artifact the journal records was reported missing (%d)", n)
	}
	if n := existence(nil); n != 1 {
		t.Fatalf("an unrecorded move was not reported (%d)", n)
	}
	elsewhere := RelocationEntry{From: from, To: ".pose/knowledge/other.md", Operation: "knowledge-archive"}
	if n := existence([]RelocationEntry{moved, elsewhere}); n != 1 {
		t.Fatalf("an ambiguous move was resolved (%d)", n)
	}
}

func relocationExistence(t *testing.T, policy ArtifactPolicy, claims []ArtifactClaim, tracked []string, relocations []RelocationEntry) (int, DeliveryIntegrityGraph) {
	t.Helper()
	specs := []Spec{{Slug: "alpha", Status: "done"}}
	graph := BuildDeliveryIntegrityWithJournalIn(nil, specs, claims, nil, tracked, policy, nil, nil, relocations)
	n := 0
	for _, f := range graph.Findings {
		if f.Code == "existence" {
			n++
		}
	}
	return n, graph
}

// Batch round 28, GraphLayoutAndRename and GraphDanglingEdge: a renamed
// claim and a file inside a journaled directory move resolve, a layout-2
// endpoint is read in the claims' vocabulary, and the destination is a
// node the graph can traverse and look up.
func TestTheJournalResolvesRenamesDirectoriesAndLayoutEndpoints(t *testing.T) {
	renamed := []ArtifactClaim{{Spec: "alpha", Action: "renamed", OldPath: "docs/a.md", NewPath: "docs/b.md"}}
	if n, _ := relocationExistence(t, ArtifactPolicy{}, renamed, []string{"docs/moved/b.md"}, []RelocationEntry{{From: "docs/b.md", To: "docs/moved/b.md"}}); n != 0 {
		t.Fatalf("GraphLayoutAndRename: a renamed claim the journal moved was reported missing (%d)", n)
	}
	inDir := []ArtifactClaim{{Spec: "alpha", Action: "created", Path: "docs/old/x.md"}}
	n, graph := relocationExistence(t, ArtifactPolicy{}, inDir, []string{"docs/new/x.md"}, []RelocationEntry{{From: "docs/old", To: "docs/new", Kind: "directory"}})
	if n != 0 {
		t.Fatalf("GraphLayoutAndRename: a file of a journaled directory move was reported missing (%d)", n)
	}
	found := false
	for _, node := range graph.Nodes {
		found = found || node.ID == "artifact:docs/new/x.md"
	}
	if !found || len(graph.Reverse["docs/new/x.md"]) == 0 {
		t.Fatalf("GraphDanglingEdge: the destination is not a node with its owner: %v %v", found, graph.Reverse["docs/new/x.md"])
	}
	// A layout-2 instance: the journal records the layout-2 destination,
	// the graph speaks layout 1.
	v2 := ArtifactPolicy{LayoutVersion: LayoutVersion2}
	from := ".pose/reports/old.md"
	toV2 := ".pose/knowledge/reports/archive/old.md"
	if LayoutV1Path(toV2) == toV2 {
		t.Fatal("the fixture needs a destination layout 2 spells differently")
	}
	if n, _ := relocationExistence(t, v2, []ArtifactClaim{{Spec: "alpha", Action: "created", Path: from}}, []string{toV2}, []RelocationEntry{{From: from, To: toV2}}); n != 0 {
		t.Fatalf("GraphLayoutAndRename: a layout-2 journal endpoint was not read in the claims' vocabulary (%d)", n)
	}
}

// Batch round 28, ReleaseLedgerBypass and JournalGraphDiagnostics: a
// pending fragment the release ledger refuses is not cleared by a move, and
// an unreadable journal is reported.
func TestTheJournalDoesNotOverrideTheLedgerAndReportsItsReadError(t *testing.T) {
	fragment := pendingFragmentDir + "alpha.md"
	claims := []ArtifactClaim{{Spec: "alpha", Action: "created", Path: fragment}}
	if n, _ := relocationExistence(t, ArtifactPolicy{}, claims, []string{"docs/anywhere.md"}, []RelocationEntry{{From: fragment, To: "docs/anywhere.md"}}); n != 1 {
		t.Fatalf("ReleaseLedgerBypass: a move cleared a fragment the ledger refused (%d)", n)
	}
	n, graph := relocationExistence(t, ArtifactPolicy{}, []ArtifactClaim{{Spec: "alpha", Action: "created", Path: "docs/x.md"}}, []string{"docs/y.md"}, []RelocationEntry{{SchemaVersion: relocationJournalUnreadable, From: "permission denied"}})
	text := ""
	for _, f := range graph.Findings {
		text += f.Message + "\n"
	}
	if n != 2 || !strings.Contains(text, "relocation journal cannot be read") {
		t.Fatalf("JournalGraphDiagnostics: an unreadable journal was not reported: %d %s", n, text)
	}
}

// Batch round 28, GraphJournalAuthority and GraphMoveIntegrity: the graph
// resolves only through committed journal records whose file destination
// still has the recorded digest.
func TestTheGraphResolvesOnlyThroughCommittedIntactMoves(t *testing.T) {
	root := relocationRepo(t)
	writeRelocated(t, root, "moved/lib.go", "package lib\n")
	if _, err := (Store{Root: root}).RecordRelocation("src/lib.go", "moved/lib.go", "m"); err != nil {
		t.Fatal(err)
	}
	if got := LoadRelocationsIn(NativeFiles(), root); len(got) != 0 {
		t.Fatalf("GraphJournalAuthority: an uncommitted record is authority: %+v", got)
	}
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "move"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if got := LoadRelocationsIn(NativeFiles(), root); len(got) != 1 || got[0].To != "moved/lib.go" {
		t.Fatalf("a committed intact move was not kept: %+v", got)
	}
	writeRelocated(t, root, "moved/lib.go", "package other\n")
	if got := LoadRelocationsIn(NativeFiles(), root); len(got) != 0 {
		t.Fatalf("GraphMoveIntegrity: a destination with another digest was accepted: %+v", got)
	}
}
