package cli

import (
	"bytes"
	"crypto/sha256"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 33, Origin17: a show/3 digest published before the pin under
// core.compression=0 is not re-identified once the setting changes to 9,
// where neither rendering derives it any more: it stands, reported as
// unverified with the binary file that explains it (ADR
// binary-patches-named-by-blob, which amends round 34's Proof18 for it).
func TestAChangedCompressionKeepsAPrePinOrigin(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) []byte {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return out
	}
	git("init", "-q")
	git("config", "core.compression", "0")
	var body strings.Builder
	body.WriteString("\x00")
	for i := 0; i < 3000; i++ {
		body.WriteString("line some repetitive text\n")
	}
	os.WriteFile(filepath.Join(root, "f.bin"), []byte(body.String()), 0o644)
	git("add", "f.bin")
	git("commit", "-q", "-m", "binary\n\nPOSE-Spec: s")
	sha := strings.TrimSpace(string(git("rev-parse", "HEAD")))
	order := []posemodel.SpecTrailerLogEntry{{SHA: sha, Specs: []string{"s"}}}
	origin := sha256.Sum256(git(patchShowArgsBeforeThePin("--format=", sha, "--")...))
	git("config", "core.compression", "9")
	pinned := sha256.Sum256(git(patchShowArgsCompressed("--format=", sha, "--")...))
	fresh := sha256.Sum256(git(patchShowArgs("--format=", sha, "--")...))
	unpinned := sha256.Sum256(git(patchShowArgsBeforeThePin("--format=", sha, "--")...))
	if origin == pinned || origin == unpinned {
		t.Skip("fixture: a rendering still derives the origin")
	}
	recorded := map[string]recordedPatch{"s": {digest: origin[:], rendering: patchRenderingCompressed}}
	var op patchRead
	_, _, pending := op.recordedPatchDecisions(nil, root, order, recorded, map[string]bool{"s": true}, true, true)
	kept, unverified, mismatched := settlePendingSets(nil, root, order, pending, map[string][]byte{"s": fresh[:]})
	// Label18: no show/2 warning is queued for it.
	if !bytes.Equal(kept["s"].digest, origin[:]) || strings.Join(unverified["s"], " ") != "f.bin" || len(mismatched) != 0 {
		t.Fatalf("an origin no rendering derives was re-identified or kept silently: %+v %v %v", kept["s"], unverified, mismatched)
	}
	if drift := op.warnings(); len(drift) != 0 {
		t.Fatalf("Label18: a show/3 mismatch was queued as show/2 drift: %v", drift)
	}
}

// Batch round 33, Repeat17: the decision streams nothing for a show/3 set;
// it is pending for the shared collector, after the path checks.
func TestAShow3DecisionStreamsNothing(t *testing.T) {
	notARepo := t.TempDir()
	recorded := map[string]recordedPatch{"s": {digest: bytes.Repeat([]byte{1}, 32), rendering: patchRenderingCompressed}}
	digests, _, pending := recordedPatchDecisions(nil, notARepo, nil, recorded, map[string]bool{"s": true}, false, true)
	if digests["s"] != nil || pending["s"].digest == nil {
		t.Fatalf("Repeat17: the show/3 set was decided before the shared read: %v %v", digests, pending)
	}
	if kept, _, _ := settlePendingSets(nil, notARepo, nil, pending, map[string][]byte{}); len(kept) != 0 {
		t.Fatal("a set whose fresh read failed was kept")
	}
}
