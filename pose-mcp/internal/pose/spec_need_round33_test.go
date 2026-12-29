package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 33, N1: in tree mode, a provider deleted from the working
// tree is still a contract surface: HEAD's version is read.
func TestATreeDeletionOfAProviderIsStillASurface(t *testing.T) {
	root, git := specNeedRepo(t)
	writeRound28(t, root, "srv/routes.go", round28Routes)
	git("add", "-A")
	git("commit", "-q", "-m", "provider")
	if err := os.Remove(filepath.Join(root, "srv", "routes.go")); err != nil {
		t.Fatal(err)
	}
	need, err := Needs(Store{Root: root}).SpecNeedFor("tree", []string{"srv/routes.go"})
	if err != nil || len(need.Paths) != 1 || !strings.HasPrefix(need.Paths[0].Contract, "provider:") || need.Level != SpecNeedSpec {
		t.Fatalf("N1: a provider deleted in the tree lost its surface: %+v %v", need, err)
	}
}

// Batch round 33, N8: a version that exists and cannot be inspected is said
// in the measure's incomplete list, not dropped as if absent.
func TestAnUninspectedVersionIsSaid(t *testing.T) {
	root, git := specNeedRepo(t)
	writeRound28(t, root, "srv/big.go", strings.Repeat("// padding\n", maxAssessmentFileSize/11+1))
	git("add", "-A")
	git("commit", "-q", "-m", "big")
	need, err := Needs(Store{Root: root}).SpecNeedFor("tree", []string{"srv/big.go"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, why := range need.Incomplete {
		if strings.Contains(why, "srv/big.go") {
			found = true
		}
	}
	if !found {
		t.Fatalf("N8: an oversized version was dropped silently: %+v", need.Incomplete)
	}
}
