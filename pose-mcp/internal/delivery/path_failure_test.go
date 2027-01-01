package delivery_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 28, Round9PathFailurePatchCharge and Round9PublicationEvidence:
// through the production collector, a spec whose path list cannot be read
// fails before any of its patches is streamed, and every other spec's
// published change set is the one a run without that failure publishes.
func TestAPathListFailureIsLocalToItsSpec(t *testing.T) {
	root := laterRemovalFixture(t)
	collect := func() (map[string]posemodel.ChangeSet, map[string]string, map[string]bool) {
		t.Helper()
		requested := map[string]bool{}
		defer func(old func(map[string]bool)) { *delivery.TrailerPatchesRequested = old }(*delivery.TrailerPatchesRequested)
		*delivery.TrailerPatchesRequested = func(toRead map[string]bool) {
			for spec, read := range toRead {
				requested[spec] = read
			}
		}
		got, err := collectIn(posemodel.NativeFiles(), root)
		sets, gaps := got.ChangeSets, got.Gaps
		if err != nil {
			t.Fatal(err)
		}
		bySpec := map[string]posemodel.ChangeSet{}
		for _, set := range sets {
			bySpec[set.Spec] = set
		}
		return bySpec, gaps, requested
	}
	full, fullGaps, _ := collect()
	if _, ok := full["alpha"]; !ok || fullGaps["alpha"] != "" {
		t.Fatalf("fixture: alpha did not publish without the failure: %v", fullGaps)
	}
	// alpha's single commit lists three paths; every other spec's lists two.
	defer func(old int) { *delivery.TrailerPathListLimit = old }(*delivery.TrailerPathListLimit)
	*delivery.TrailerPathListLimit = 50
	cut, cutGaps, requested := collect()
	if _, ok := cut["alpha"]; ok || !strings.Contains(cutGaps["alpha"], "could not be read") {
		t.Fatalf("Round9PathFailurePatchCharge: alpha's path failure was not its gap: %v", cutGaps)
	}
	if requested["alpha"] {
		t.Fatal("Round9PathFailurePatchCharge: alpha's patches were streamed after its path list failed")
	}
	for spec, set := range full {
		if spec == "alpha" {
			continue
		}
		if !reflect.DeepEqual(cut[spec], set) {
			t.Fatalf("Round9PublicationEvidence: %s published\n%+v\nwith alpha's failure, and\n%+v\nwithout", spec, cut[spec], set)
		}
	}
}

// Batch round 30, Lookahead11: a path list read ahead that the shared budget
// cannot hold gives its bytes back and is no failure, so the view stays
// known; a list past its own limit still fails its spec.
func TestAListReadAheadNeverSpendsTheSharedBudget(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	for i := 0; i < 300; i++ {
		name := filepath.Join(root, fmt.Sprintf("a-rather-long-directory-name/file-with-a-long-name-%03d.txt", i))
		os.MkdirAll(filepath.Dir(name), 0o755)
		os.WriteFile(name, []byte("x\n"), 0o644)
	}
	git("add", "-A")
	git("commit", "-qm", "many paths")
	sha := git("rev-parse", "HEAD")
	restore := posemodel.SetGovernanceReadCeilings(6<<10, 8<<30)
	err := posemodel.WithGovernanceReadView(posemodel.ProjectRead{Root: root}, "index.delivery-integrity", func(s posemodel.ProjectRead) error {
		if err := delivery.PathListViable(repository(s.FS, root), sha, map[string][]byte{}); err != nil {
			t.Fatalf("Lookahead11: a list the budget could not hold failed its spec: %v", err)
		}
		return nil
	})
	restore()
	if err != nil {
		t.Fatalf("Lookahead11: the read ahead made the view unknown: %v", err)
	}
	defer func(old int) { *delivery.TrailerPathListLimit = old }(*delivery.TrailerPathListLimit)
	*delivery.TrailerPathListLimit = 64
	err = posemodel.WithGovernanceReadView(posemodel.ProjectRead{Root: root}, "index.delivery-integrity", func(s posemodel.ProjectRead) error {
		if err := delivery.PathListViable(repository(s.FS, root), sha, map[string][]byte{}); err == nil {
			t.Fatal("a list past its own limit was taken as viable")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Batch round 31, AuditGap12, and round 32, F1301: a speculative path-list
// read that fails for another reason than its own limit is not final on its
// own; an observed read confirms it before any patch is admitted, so a list
// that still fails excludes the spec, and one that reads keeps it.
func TestAFailedSpeculativePathListReadIsConfirmedObserved(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "base"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	head, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	missing := strings.Repeat("ab", 20)
	var confirmed, kept error
	_ = posemodel.WithGovernanceReadView(posemodel.ProjectRead{Root: root}, "index.delivery-integrity", func(s posemodel.ProjectRead) error {
		confirmed = delivery.PathListViable(repository(s.FS, root), missing, map[string][]byte{})
		kept = delivery.PathListViable(repository(s.FS, root), strings.TrimSpace(string(head)), map[string][]byte{})
		return nil
	})
	if confirmed == nil {
		t.Fatal("F1301: a path list that still fails when observed was admitted")
	}
	if kept != nil {
		t.Fatalf("a readable path list excluded its spec: %v", kept)
	}
}
