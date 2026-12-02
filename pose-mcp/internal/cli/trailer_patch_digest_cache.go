package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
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

const trailerPatchDigestCacheSchema = 1

type trailerPatchDigestCache struct {
	SchemaVersion int               `json:"schema_version"`
	Context       string            `json:"context"`
	Digests       map[string]string `json:"digests"`
}

// patchDigestReuseDisabled is set by pose check --no-reuse.
var patchDigestReuseDisabled atomic.Bool

var patchDigestCacheMu sync.Mutex

func trailerPatchDigestCachePath(root string) string {
	return pose.InstancePath(root, "cache/trailer-patch-digests.json")
}

// trailerPatchDigestContext binds the cache to the Git that renders the
// patches and to the arguments that render them.
func trailerPatchDigestContext(files pose.Files, root string) string {
	version, err := gitOutputBoundedIn(files, root, 4096, "version")
	if err != nil {
		return ""
	}
	h := sha256.Sum256([]byte(strings.TrimSpace(string(version)) + "\x00show --binary --no-ext-diff --format="))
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
	raw, err := os.ReadFile(trailerPatchDigestCachePath(root))
	if err != nil {
		return fresh
	}
	var loaded trailerPatchDigestCache
	if json.Unmarshal(raw, &loaded) != nil || loaded.SchemaVersion != trailerPatchDigestCacheSchema || loaded.Context != context || loaded.Digests == nil {
		return fresh
	}
	return loaded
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
	raw, err := json.Marshal(cache)
	if err != nil {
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
