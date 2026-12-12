package cli

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
