package delivery_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-delivery-contracts-wait-localized: a spec's patch digest is
// reused for the same ordered commit list, recomputed when the list grows,
// and every patch is read again under --no-reuse or a foreign cache.
func TestTrailerPatchDigestsAreReusedForTheSameCommitList(t *testing.T) {
	repo := newRemovalRepo(t)
	localPatchAttributes(t, repo.root)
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
		_, order, err := repository(posemodel.NativeFiles(), repo.root).TrailerCommits()
		if err != nil {
			t.Fatal(err)
		}
		digests, failed := delivery.TrailerPatchDigests(repository(posemodel.NativeFiles(), repo.root), order, wanted)
		if len(failed) != 0 {
			t.Fatalf("failed: %v", failed)
		}
		shows, _ := os.ReadFile(count)
		return digests, len(shows)
	}

	// Without the check's opt-in the cache is neither written nor read
	// (batch review round 3, F2).
	if _, reads := run(); reads == 0 {
		t.Fatal("the first run read no patch")
	}
	if _, reads := run(); reads == 0 {
		t.Fatal("a collector outside pose check reused the local cache")
	}
	defer localPatchDigestCacheOptIn.Hold()()
	first, reads := run()
	if reads == 0 {
		t.Fatal("the first cached run read no patch")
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
	path := posemodel.DeliveryDigestStore(repo.root).Path
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cache delivery.DigestCache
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

// Batch review F2, F4, F5: the cache grants nothing it cannot bind. A
// tampered entry is dropped, a FIFO, an oversized file or a cache directory
// that is a link is ignored, and only the current lists are kept.
func TestTrailerPatchDigestCacheIgnoresWhatItCannotBind(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".pose"), 0o755); err != nil {
		t.Fatal(err)
	}
	const context = "ctx"
	key := delivery.TrailerPatchDigestKey([]string{"a1"})
	delivery.SaveTrailerPatchDigestCache(cachedRepository(root), delivery.DigestCache{SchemaVersion: delivery.DigestCacheSchema, Context: context, Digests: map[string]string{key: "aa"}})
	if got := delivery.LoadTrailerPatchDigestCache(cachedRepository(root), context); got.Digests[key] != "aa" {
		t.Fatalf("a bound entry was not read back: %v", got.Digests)
	}
	path := posemodel.DeliveryDigestStore(root).Path
	raw, _ := os.ReadFile(path)
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), `"aa:`, `"bb:`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := delivery.LoadTrailerPatchDigestCache(cachedRepository(root), context); len(got.Digests) != 0 {
		t.Fatalf("a tampered entry was used: %v", got.Digests)
	}
	if err := os.WriteFile(path, bytes.Repeat([]byte(" "), delivery.DigestCacheMaxBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := delivery.LoadTrailerPatchDigestCache(cachedRepository(root), context); len(got.Digests) != 0 {
		t.Fatal("an oversized cache was read")
	}
	os.Remove(path)
	assertFIFODoesNotBlock(t, path, func() { delivery.LoadTrailerPatchDigestCache(cachedRepository(root), context) })
	cache := filepath.Dir(path)
	os.RemoveAll(cache)
	outside := t.TempDir()
	if err := os.Symlink(outside, cache); err != nil {
		t.Fatal(err)
	}
	delivery.SaveTrailerPatchDigestCache(cachedRepository(root), delivery.DigestCache{SchemaVersion: delivery.DigestCacheSchema, Context: context, Digests: map[string]string{key: "aa"}})
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("the cache wrote through a link out of the instance: %v", entries)
	}
}

// Batch review round 8 (delivery N1, index-streamed N2): a recorded patch
// digest stands in for a fresh read only without promisor configuration and
// without attributes outside the commit.
func TestPatchReuseIsSafeOnlyWithoutPromisorsOrAttributes(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	localPatchAttributes(t, dir)
	if !delivery.PatchReuseIsSafe(repository(nil, dir)) {
		t.Fatal("a plain repository was judged unsafe")
	}
	// GIT_CONFIG makes git config read another file (round 11).
	// Set even empty, it selects a file (round 12, N2).
	t.Setenv("GIT_CONFIG", "")
	if delivery.PatchReuseIsSafe(repository(nil, dir)) {
		t.Fatal("an empty GIT_CONFIG was ignored")
	}
	os.Unsetenv("GIT_CONFIG")
	// It changes the context lines of every patch (round 12, N3).
	t.Setenv("GIT_DIFF_OPTS", "-u0")
	if delivery.PatchReuseIsSafe(repository(nil, dir)) {
		t.Fatal("GIT_DIFF_OPTS was ignored")
	}
	os.Unsetenv("GIT_DIFF_OPTS")
	// GIT_ATTR_NOSYSTEM is a Git boolean (round 11).
	// Git reads other values as integers with a unit (round 12, N1).
	for v, want := range map[string]bool{"": false, "0": false, "false": false, "No": false, "off": false, "00": false, "+0": false, "0x0": false, "0k": false, "1": true, "yes": true, "true": true, "2k": true} {
		if delivery.GitEnvTrue(v) != want {
			t.Errorf("GIT_ATTR_NOSYSTEM=%q read as %v", v, !want)
		}
	}
	os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("*.go -diff\n"), 0o644)
	if delivery.PatchReuseIsSafe(repository(nil, dir)) {
		t.Fatal("an untracked .gitattributes was ignored")
	}
	os.Remove(filepath.Join(dir, ".gitattributes"))
	os.WriteFile(filepath.Join(dir, ".git", "info", "attributes"), []byte("*.go -diff\n"), 0o644)
	if delivery.PatchReuseIsSafe(repository(nil, dir)) {
		t.Fatal("info/attributes was ignored")
	}
	os.Remove(filepath.Join(dir, ".git", "info", "attributes"))
	// Any value Git reads as true, not only the literal (round 9, N2).
	git("config", "remote.origin.promisor", "yes")
	if delivery.PatchReuseIsSafe(repository(nil, dir)) {
		t.Fatal("a promisor remote was ignored")
	}
	git("config", "--unset", "remote.origin.promisor")
	// A diff driver's own settings reach git show without any attribute for
	// the driver named default (batch round 15).
	git("config", "diff.default.binary", "true")
	if delivery.PatchReuseIsSafe(repository(nil, dir)) {
		t.Fatal("diff.default.binary was ignored")
	}
	git("config", "--unset", "diff.default.binary")
	git("config", "diff.default.xfuncname", "^x")
	if delivery.PatchReuseIsSafe(repository(nil, dir)) {
		t.Fatal("diff.default.xfuncname was ignored")
	}
	git("config", "--unset", "diff.default.xfuncname")
	// An ignored .gitattributes still applies (round 9, N1).
	os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".gitattributes\n"), 0o644)
	os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("*.go -diff\n"), 0o644)
	if delivery.PatchReuseIsSafe(repository(nil, dir)) {
		t.Fatal("an ignored .gitattributes was missed")
	}
}

// Batch round 14: a Git variable not known to leave renderings unchanged
// turns reuse off, set to anything; a harmless one does not.
func TestReuseIsOffUnderAnyRenderingGitVariable(t *testing.T) {
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	localPatchAttributes(t, dir)
	t.Setenv("GIT_EDITOR", "true")
	t.Setenv("GIT_SSL_CAINFO", "/etc/ssl/proxy.crt")
	if !delivery.PatchReuseIsSafe(repository(nil, dir)) {
		t.Fatal("a harmless Git variable turned reuse off")
	}
	for _, kv := range [][2]string{{"GIT_LITERAL_PATHSPECS", "1"}, {"GIT_ATTR_NOSYSTEM", "bogus"}, {"GIT_NOTES_REF", "refs/notes/x"}} {
		t.Run(kv[0], func(t *testing.T) {
			t.Setenv(kv[0], kv[1])
			if delivery.PatchReuseIsSafe(repository(nil, dir)) {
				t.Fatalf("%s=%s left reuse on", kv[0], kv[1])
			}
		})
	}
}
