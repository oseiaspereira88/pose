package cli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 31, Compression15: a binary patch renders the same bytes
// whatever compression the repository configures.
func TestABinaryPatchIgnoresTheConfiguredCompression(t *testing.T) {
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
	var body strings.Builder
	body.WriteString("\x00")
	for i := 0; i < 3000; i++ {
		fmt.Fprintf(&body, "line %d some repetitive text %d\n", i, i%7)
	}
	os.WriteFile(filepath.Join(root, "f.bin"), []byte(body.String()), 0o644)
	git("add", "f.bin")
	git("commit", "-q", "-m", "binary")
	render := func() string {
		return fmt.Sprintf("%x", sha256.Sum256(git(patchShowArgs("HEAD")...)))
	}
	want := render()
	for _, level := range []string{"0", "9"} {
		git("config", "core.compression", level)
		if got := render(); got != want {
			t.Fatalf("Compression15: core.compression=%s rendered another patch", level)
		}
	}
	git("config", "--unset", "core.compression")
	git("config", "core.loosecompression", "9")
	if got := render(); got != want {
		t.Fatal("Compression15: core.loosecompression=9 rendered another patch")
	}
}

// Batch round 32, Upgrade16: a show/3 digest published before the
// compression pin, under core.compression=0, keeps its identity when
// --no-reuse renders it again; a digest no rendering derives is read fresh.
func TestAShow3DigestFromBeforeThePinKeepsItsIdentity(t *testing.T) {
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
		fmt.Fprintf(&body, "line %d some repetitive text %d\n", i, i%7)
	}
	os.WriteFile(filepath.Join(root, "f.bin"), []byte(body.String()), 0o644)
	git("add", "f.bin")
	git("commit", "-q", "-m", "binary\n\nPOSE-Spec: s")
	sha := strings.TrimSpace(string(git("rev-parse", "HEAD")))
	order := []posemodel.SpecTrailerLogEntry{{SHA: sha, Specs: []string{"s"}}}
	before := sha256.Sum256(git(patchShowArgsBeforeThePin("--format=", sha, "--")...))
	pinned := sha256.Sum256(git(patchShowArgs("--format=", sha, "--")...))
	if before == pinned {
		t.Fatal("the fixture renders the same patch with and without the pin")
	}
	for name, tc := range map[string]struct {
		digest   []byte
		verified bool
	}{"before the pin": {before[:], true}, "pinned": {pinned[:], true}, "neither": {make([]byte, 32), false}} {
		recorded := map[string]recordedPatch{"s": {digest: tc.digest, rendering: patchRenderingVersion}}
		_, _, pending := recordedPatchDecisions(nil, root, order, recorded, map[string]bool{"s": true}, true, true)
		kept, mismatched := settleShow3Origins(nil, root, order, pending, map[string][]byte{"s": pinned[:]})
		// Batch round 34, Proof18: a digest no rendering derives is not
		// kept unverified: it is a mismatch its caller fails on.
		if tc.verified && !bytes.Equal(kept["s"], tc.digest) {
			t.Errorf("Upgrade16 %s: the recorded digest was not kept: %x", name, kept["s"])
		}
		if !tc.verified && (kept["s"] != nil || !strings.Contains(mismatched["s"], "cannot be verified")) {
			t.Errorf("Proof18 %s: an unverified show/3 digest was kept: %x %q", name, kept["s"], mismatched["s"])
		}
	}
}
