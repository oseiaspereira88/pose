package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-delivery-contracts-wait-localized: a spec's patch digest is
// reused for the same ordered commit list, recomputed when the list grows,
// and every patch is read again under --no-reuse or a foreign cache.
func TestTrailerPatchDigestsAreReusedForTheSameCommitList(t *testing.T) {
	repo := newRemovalRepo(t)
	repo.write("a.txt", "one\n")
	repo.commit("first\n\nPOSE-Spec: alpha")
	repo.write("b.txt", "two\n")
	repo.commit("second\n\nPOSE-Spec: beta")

	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	shim, count := t.TempDir(), filepath.Join(t.TempDir(), "shows")
	script := "#!/bin/sh\nfor a in \"$@\"; do [ \"$a\" = show ] && printf x >> '" + count + "'; done\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shim, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	wanted := map[string]bool{"alpha": true, "beta": true}
	run := func() (map[string][]byte, int) {
		t.Helper()
		_ = os.Remove(count)
		_, order, err := allCommitsWithSpecTrailersOrderedIn(posemodel.NativeFiles(), repo.root)
		if err != nil {
			t.Fatal(err)
		}
		digests, failed := trailerPatchDigests(posemodel.NativeFiles(), repo.root, order, wanted)
		if len(failed) != 0 {
			t.Fatalf("failed: %v", failed)
		}
		shows, _ := os.ReadFile(count)
		return digests, len(shows)
	}

	first, reads := run()
	if reads == 0 {
		t.Fatal("the first run read no patch")
	}
	second, reads := run()
	if reads != 0 {
		t.Fatalf("the same commit lists read %d patches again", reads)
	}
	for _, spec := range []string{"alpha", "beta"} {
		if !bytes.Equal(first[spec], second[spec]) || len(second[spec]) == 0 {
			t.Fatalf("%s: reused digest %x differs from %x", spec, second[spec], first[spec])
		}
	}

	// A new commit on alpha changes its list: alpha is read again, beta not.
	repo.write("a.txt", "three\n")
	repo.commit("third\n\nPOSE-Spec: alpha")
	third, reads := run()
	if reads != 1 {
		t.Fatalf("a grown list read %d batches, want 1", reads)
	}
	if bytes.Equal(third["alpha"], first["alpha"]) || !bytes.Equal(third["beta"], first["beta"]) {
		t.Fatal("the grown list kept its old digest or the unchanged list changed")
	}
	set, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := "sha256:" + hexString(third["alpha"]); got != set.DiffDigest {
		t.Fatalf("alpha: %s, its own resolution %s", got, set.DiffDigest)
	}

	// --no-reuse reads every patch again.
	release := patchDigestReuseDisabled.Hold()
	// A second holder keeps reuse off after the first releases (batch
	// review F3).
	other := patchDigestReuseDisabled.Hold()
	release()
	if _, reads := run(); reads == 0 {
		t.Fatal("--no-reuse took digests from the cache")
	}
	other()
	if patchDigestReuseDisabled.Load() {
		t.Fatal("reuse stayed off after every holder released")
	}

	// A cache written for another Git (another context) is ignored.
	path := trailerPatchDigestCachePath(repo.root)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cache trailerPatchDigestCache
	if err := json.Unmarshal(raw, &cache); err != nil {
		t.Fatal(err)
	}
	for key := range cache.Digests {
		cache.Digests[key] = "00"
	}
	cache.Context = "another-git"
	raw, _ = json.Marshal(cache)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if digests, reads := run(); reads == 0 || !bytes.Equal(digests["beta"], first["beta"]) {
		t.Fatal("a foreign cache was trusted")
	}
}

func hexString(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, c := range b {
		out = append(out, digits[c>>4], digits[c&15])
	}
	return string(out)
}
