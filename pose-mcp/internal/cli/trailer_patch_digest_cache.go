package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/harne8/pose-mcp/internal/pose"
)

// The patch digest of a spec's trailer change set is a function of the
// ordered commits it names: commits are immutable objects, so the digest of
// the same list read with the same Git never changes. The cache keeps it per
// list, so the delivery graph stops re-reading every attributed patch on each
// pose check (spec pose-delivery-contracts-wait-localized). It is local,
// untracked and grants nothing: a missing, unreadable or foreign file is
// ignored, and pose check --no-reuse reads every patch again.

// Schema 2 carries a checksum per entry (batch review F2).
const trailerPatchDigestCacheSchema = 2

// trailerPatchDigestCacheMaxBytes bounds the cache file a check reads.
const trailerPatchDigestCacheMaxBytes = 8 << 20

type trailerPatchDigestCache struct {
	SchemaVersion int               `json:"schema_version"`
	Context       string            `json:"context"`
	Digests       map[string]string `json:"digests"`
}

// patchDigestReuseDisabled is set by pose check --no-reuse.
var patchDigestReuseDisabled reuseBypass

// localPatchDigestCacheOptIn is held by the native pose check, the one entry
// point the local digest cache serves; artifact-check, surface-check and the
// other collectors read every patch (batch review round 3 of
// pose-delivery-contracts-wait-localized, F2).
var localPatchDigestCacheOptIn reuseBypass

// reuseBypass is held by every operation that asked for no reuse: reuse stays
// off while one of them runs, and the first to end never turns it back on for
// another (batch review F3). An ordinary operation overlapping one of them
// reads every patch again, which costs time and never reuses a digest.
type reuseBypass struct{ holders atomic.Int32 }

// Hold turns reuse off until the returned release runs.
func (b *reuseBypass) Hold() (release func()) {
	b.holders.Add(1)
	var once sync.Once
	return func() { once.Do(func() { b.holders.Add(-1) }) }
}

// Load reports whether reuse is off.
func (b *reuseBypass) Load() bool { return b.holders.Load() > 0 }

var patchDigestCacheMu sync.Mutex

func trailerPatchDigestCachePath(root string) string {
	return pose.InstancePath(root, "cache/trailer-patch-digests.json")
}

// trailerPatchDigestContext binds the cache to the Git binary that renders
// the patches (its resolved path, size and modification time, read without
// starting a process) and to the arguments that render them.
func trailerPatchDigestContext(files pose.Files, root string) string {
	_, _ = files, root
	path, err := exec.LookPath("git")
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	// The rendering is pinned (patchShowArgs): its arguments are part of
	// the context, so a change to them invalidates the cache (batch review
	// F1).
	h := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%d\x00%s", path, info.Size(), info.ModTime().UnixNano(), strings.Join(patchShowArgs("--format="), "\x00"))))
	return hex.EncodeToString(h[:])
}

// trailerPatchDigestKey names one spec's ordered commit list.
func trailerPatchDigestKey(commits []string) string {
	h := sha256.Sum256([]byte(strings.Join(commits, "\n")))
	return hex.EncodeToString(h[:])
}

func loadTrailerPatchDigestCache(root, context string) trailerPatchDigestCache {
	fresh := trailerPatchDigestCache{SchemaVersion: trailerPatchDigestCacheSchema, Context: context, Digests: map[string]string{}}
	if context == "" || patchDigestReuseDisabled.Load() {
		return fresh
	}
	// Only a regular file of a real cache directory, of bounded size, is
	// read: a link, a FIFO or an oversized file is ignored (batch review F4,
	// F5).
	path := trailerPatchDigestCachePath(root)
	if dir, err := os.Lstat(filepath.Dir(path)); err != nil || !dir.IsDir() || dir.Mode()&os.ModeSymlink != 0 {
		return fresh
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > trailerPatchDigestCacheMaxBytes {
		return fresh
	}
	// The opened object is the one checked, opened without following a
	// link or waiting on a FIFO, and read under the bound (F3).
	raw, err := pose.ReadRegularFileBounded(path, info, trailerPatchDigestCacheMaxBytes)
	if err != nil {
		return fresh
	}
	var loaded trailerPatchDigestCache
	if json.Unmarshal(raw, &loaded) != nil || loaded.SchemaVersion != trailerPatchDigestCacheSchema || loaded.Context != context || loaded.Digests == nil {
		return fresh
	}
	// An entry whose checksum does not bind it to this context and list is
	// dropped, never used (batch review F2).
	for key, value := range loaded.Digests {
		digest, sum, ok := strings.Cut(value, ":")
		if !ok || sum != trailerPatchDigestEntrySum(context, key, digest) {
			delete(loaded.Digests, key)
			continue
		}
		loaded.Digests[key] = digest
	}
	return loaded
}

// trailerPatchDigestEntrySum binds a cached digest to its context and list.
func trailerPatchDigestEntrySum(context, key, digest string) string {
	h := sha256.Sum256([]byte(context + "\x00" + key + "\x00" + digest))
	return hex.EncodeToString(h[:])
}

func saveTrailerPatchDigestCache(root string, cache trailerPatchDigestCache) {
	if cache.Context == "" {
		return
	}
	patchDigestCacheMu.Lock()
	defer patchDigestCacheMu.Unlock()
	dir, err := pose.EnsureInstanceCache(root)
	if err != nil {
		return
	}
	stored := trailerPatchDigestCache{SchemaVersion: trailerPatchDigestCacheSchema, Context: cache.Context, Digests: map[string]string{}}
	for key, digest := range cache.Digests {
		stored.Digests[key] = digest + ":" + trailerPatchDigestEntrySum(cache.Context, key, digest)
	}
	raw, err := json.Marshal(stored)
	// What is published can be read back (batch review round 7, N2).
	if err != nil || len(raw) > trailerPatchDigestCacheMaxBytes {
		return
	}
	tmp, err := os.CreateTemp(dir, ".trailer-patch-digests-*.tmp")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return
	}
	if tmp.Close() != nil {
		return
	}
	_ = os.Rename(tmp.Name(), filepath.Join(dir, filepath.Base(trailerPatchDigestCachePath(root))))
}
