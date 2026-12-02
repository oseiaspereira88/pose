package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/harne8/pose-mcp/internal/pose"
)

// closeoutVerdictCache keeps, per scope, the read closure of a terminal
// closeout verdict, so the next pose check repeats the reads instead of the
// verification (ADR closeout-verdicts-reused-by-their-read-closure; spec
// pose-closeout-verdict-reused-by-input-digest). It is local, untracked and
// grants nothing: a missing, unreadable or foreign file is ignored.
type closeoutVerdictCache struct {
	SchemaVersion int                             `json:"schema_version"`
	Context       string                          `json:"context"`
	Items         []pose.ReadClosureItem          `json:"items"`
	Scopes        map[string]closeoutVerdictScope `json:"scopes"`

	mu    sync.Mutex
	index map[string]int
}

type closeoutVerdictScope struct {
	Items []int `json:"items"`
}

const closeoutVerdictCacheSchema = 1

func closeoutVerdictCachePath(root string) string {
	return pose.InstancePath(root, "cache/closeout-verdicts.json")
}

// closeoutVerdictContext binds a cache to the engine binary and to what the
// coordinator reads outside every scope: the review policy and the published
// index generation.
func closeoutVerdictContext(root string) string {
	h := sha256.New()
	if exe, err := os.Executable(); err == nil {
		if f, err := os.Open(exe); err == nil {
			_, _ = io.Copy(h, f)
			f.Close()
		}
	}
	for _, rel := range []string{pose.InstanceRel(root, "policy/review.json"), pose.InstanceRel(root, "indexes/generation.json")} {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		h.Write([]byte(rel + "\x00"))
		if err == nil {
			h.Write(raw)
		}
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func loadCloseoutVerdictCache(root, context string) *closeoutVerdictCache {
	fresh := &closeoutVerdictCache{SchemaVersion: closeoutVerdictCacheSchema, Context: context, Scopes: map[string]closeoutVerdictScope{}, index: map[string]int{}}
	raw, err := os.ReadFile(closeoutVerdictCachePath(root))
	if err != nil {
		return fresh
	}
	var loaded closeoutVerdictCache
	if json.Unmarshal(raw, &loaded) != nil || loaded.SchemaVersion != closeoutVerdictCacheSchema || loaded.Context != context || loaded.Scopes == nil {
		return fresh
	}
	for _, scope := range loaded.Scopes {
		for _, i := range scope.Items {
			if i < 0 || i >= len(loaded.Items) {
				return fresh
			}
		}
	}
	loaded.index = map[string]int{}
	for i, item := range loaded.Items {
		loaded.index[closureItemKey(item)] = i
	}
	return &loaded
}

func closureItemKey(item pose.ReadClosureItem) string {
	raw, _ := json.Marshal(item)
	return string(raw)
}

// holds reports whether ref has a recorded terminal verdict whose reads all
// return what they returned.
func (c *closeoutVerdictCache) holds(ref string, replayer *pose.ReadClosureReplayer) bool {
	c.mu.Lock()
	scope, ok := c.Scopes[ref]
	items := make([]pose.ReadClosureItem, 0, len(scope.Items))
	for _, i := range scope.Items {
		items = append(items, c.Items[i])
	}
	c.mu.Unlock()
	return ok && replayer.Holds(pose.ReadClosure{Items: items})
}

func (c *closeoutVerdictCache) record(ref string, closure pose.ReadClosure) {
	c.mu.Lock()
	defer c.mu.Unlock()
	indices := make([]int, 0, len(closure.Items))
	for _, item := range closure.Items {
		key := closureItemKey(item)
		i, ok := c.index[key]
		if !ok {
			i = len(c.Items)
			c.Items = append(c.Items, item)
			c.index[key] = i
		}
		indices = append(indices, i)
	}
	c.Scopes[ref] = closeoutVerdictScope{Items: indices}
}

func (c *closeoutVerdictCache) forget(ref string) {
	c.mu.Lock()
	delete(c.Scopes, ref)
	c.mu.Unlock()
}

// save writes the cache keeping only the items a scope still names.
func (c *closeoutVerdictCache) save(root string) {
	c.mu.Lock()
	used := map[int]int{}
	compact := []pose.ReadClosureItem{}
	scopes := map[string]closeoutVerdictScope{}
	for ref, scope := range c.Scopes {
		indices := make([]int, 0, len(scope.Items))
		for _, i := range scope.Items {
			j, ok := used[i]
			if !ok {
				j = len(compact)
				compact = append(compact, c.Items[i])
				used[i] = j
			}
			indices = append(indices, j)
		}
		scopes[ref] = closeoutVerdictScope{Items: indices}
	}
	out := closeoutVerdictCache{SchemaVersion: closeoutVerdictCacheSchema, Context: c.Context, Items: compact, Scopes: scopes}
	c.mu.Unlock()
	raw, err := json.Marshal(&out)
	if err != nil {
		return
	}
	path := closeoutVerdictCachePath(root)
	if _, err := pose.EnsureInstanceCache(root); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".closeout-verdicts-*.tmp")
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
	_ = os.Rename(tmp.Name(), path)
}
