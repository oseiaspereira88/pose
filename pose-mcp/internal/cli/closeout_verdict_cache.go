package cli

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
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
	// MAC authenticates the whole record with a key kept outside the
	// repository: a record edited in the checkout is a miss, never a verdict
	// (batch review cache-authority).
	MAC string `json:"mac,omitempty"`

	mu    sync.Mutex
	index map[string]int
}

type closeoutVerdictScope struct {
	Items []int `json:"items"`
}

// Schema 2 carries the record's MAC.
const closeoutVerdictCacheSchema = 2

// closeoutVerdictCacheMaxBytes bounds the cache file a check reads.
const closeoutVerdictCacheMaxBytes = 64 << 20

func closeoutVerdictCachePath(root string) string {
	return pose.InstancePath(root, "cache/closeout-verdicts.json")
}

// closeoutVerdictContext binds a cache to the engine binary and to what the
// coordinator reads outside every scope: the review policy and the published
// index generation.
//
// Any part that cannot be read makes the context "", and nothing is reused or
// published (batch review context-on-error); the index's current input
// bindings stand for what the coordinator reads outside every scope (batch
// review coordinator-closure).
func closeoutVerdictContext(root string) string {
	h := sha256.New()
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	f, err := os.Open(exe)
	if err != nil {
		return ""
	}
	_, err = io.Copy(h, f)
	f.Close()
	if err != nil {
		return ""
	}
	for _, rel := range []string{pose.InstanceRel(root, "policy/review.json"), pose.InstanceRel(root, "indexes/generation.json")} {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil && !os.IsNotExist(err) {
			return ""
		}
		h.Write([]byte(rel + "\x00"))
		if err == nil {
			h.Write([]byte("present\x00"))
			h.Write(raw)
		} else {
			h.Write([]byte("absent"))
		}
		h.Write([]byte{0})
	}
	bindings, unknown, _ := pose.IndexInputBindingsForStoreIn(pose.Store{Root: root})
	if len(unknown) > 0 {
		return ""
	}
	keys := make([]string, 0, len(bindings))
	for k := range bindings {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		h.Write([]byte(k + "\x00" + bindings[k] + "\x00"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// closeoutVerdictKey is the local key that authenticates cache records: kept
// in the user's configuration directory, never in the repository, created
// once with mode 0600.
func closeoutVerdictKey() []byte {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil
	}
	path := filepath.Join(dir, "pose", "closeout-verdict-cache.key")
	if raw, err := os.ReadFile(path); err == nil && len(raw) == 32 {
		return raw
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if raw, rerr := os.ReadFile(path); rerr == nil && len(raw) == 32 {
			return raw
		}
		return nil
	}
	_, werr := file.Write(key)
	if cerr := file.Close(); werr != nil || cerr != nil {
		return nil
	}
	return key
}

// closeoutVerdictMAC authenticates a record for root.
func closeoutVerdictMAC(key []byte, root string, record *closeoutVerdictCache) string {
	raw, _ := json.Marshal(struct {
		SchemaVersion int                             `json:"schema_version"`
		Context       string                          `json:"context"`
		Items         []pose.ReadClosureItem          `json:"items"`
		Scopes        map[string]closeoutVerdictScope `json:"scopes"`
	}{record.SchemaVersion, record.Context, record.Items, record.Scopes})
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(filepath.Clean(root) + "\x00"))
	mac.Write(raw)
	return hex.EncodeToString(mac.Sum(nil))
}

func loadCloseoutVerdictCache(root, context string) *closeoutVerdictCache {
	fresh := &closeoutVerdictCache{SchemaVersion: closeoutVerdictCacheSchema, Context: context, Scopes: map[string]closeoutVerdictScope{}, index: map[string]int{}}
	if context == "" {
		return fresh
	}
	path := closeoutVerdictCachePath(root)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > closeoutVerdictCacheMaxBytes {
		return fresh
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > closeoutVerdictCacheMaxBytes {
		return fresh
	}
	var loaded closeoutVerdictCache
	if json.Unmarshal(raw, &loaded) != nil || loaded.SchemaVersion != closeoutVerdictCacheSchema || loaded.Context != context || loaded.Scopes == nil {
		return fresh
	}
	key := closeoutVerdictKey()
	if key == nil || !hmac.Equal([]byte(loaded.MAC), []byte(closeoutVerdictMAC(key, root, &loaded))) {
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
	key := closeoutVerdictKey()
	if out.Context == "" || key == nil {
		return
	}
	out.MAC = closeoutVerdictMAC(key, root, &out)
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
