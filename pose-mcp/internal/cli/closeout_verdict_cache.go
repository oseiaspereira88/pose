package cli

import (
	"github.com/harne8/pose-mcp/internal/core"

	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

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
	// miss says, bounded and without paths or key material, why a loaded
	// record was set aside (batch review round 3, silent-cache-misses).
	miss string
	// missedClock and missedReplay count the recorded verdicts set aside by
	// their clock and by a read that changed (batch round 14, N24);
	// missedAllowance those whose replay the operation's allowance could not
	// admit, an incomplete inventory rather than a changed input (batch
	// round 28, N904).
	missedClock, missedReplay, missedAllowance int
}

type closeoutVerdictScope struct {
	Items []int `json:"items"`
	// ValidUntil is when a clock-bound judgement of the verdict may change;
	// the verdict is not reused from then on.
	ValidUntil time.Time `json:"valid_until,omitempty"`
	// JudgedAt is the clock the verdict was judged at: a later run whose
	// clock reads earlier verifies again, since a claim judged then may not
	// have been issued yet (batch round 14, N6).
	JudgedAt time.Time `json:"judged_at"`
}

// Schema 2 carries the record's MAC; schema 3 each scope's valid_until;
// schema 4 each scope's judged_at.
const closeoutVerdictCacheSchema = 4

// closeoutVerdictCacheMaxBytes bounds the cache file a check reads.
const closeoutVerdictCacheMaxBytes = 64 << 20

func closeoutVerdictCachePath(root string) string {
	return pose.InstancePath(root, "cache/"+pose.CloseoutVerdictCache)
}

// closeoutVerdictContext binds a cache to the engine binary and to what the
// coordinator reads outside every scope: the review policy and the published
// index generation.
//
// Any part that cannot be read makes the context "", and nothing is reused or
// published (batch review context-on-error); the index's current input
// bindings stand for what the coordinator reads outside every scope (batch
// review coordinator-closure).
func closeoutVerdictContext(store pose.ProjectRead) string {
	root := store.Root
	// Every shared input is read through the coordinator's audited view, so
	// a change after this comparison reaches the final audit (batch review
	// round 5, shared-context-outside-audit).
	files := pose.FilesOrNative(store.FS)
	h := sha256.New()
	// The running image, not whatever file now sits at its path: on Linux
	// /proc/self/exe stays the started binary after a replacement (batch
	// review round 6, F3).
	exe := "/proc/self/exe"
	if runtime.GOOS != "linux" {
		var err error
		if exe, err = os.Executable(); err != nil {
			return ""
		}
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
		raw, err := files.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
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
	// The review-bundle catalogue the coordinator reads to select owners and
	// coverage: every record's bytes, so a changed record with the same name
	// and type is a miss (batch review round 3, unbound-shared-catalogue).
	if !writeCatalogueDigest(files, h, pose.InstancePath(root, "review-bundles")) {
		return ""
	}
	// The bundles kept by scope are of the catalogue too (spec
	// pose-evidence-ledgers-keyed-by-scope R1).
	if !writeKeyedCatalogueDigest(files, store.Root, pose.Evidence(store), h) {
		return ""
	}
	bindings, unknown, _ := pose.IndexInputBindingsForStoreIn(store)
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
// in the user's configuration directory, never in the project, created once
// with mode 0600. An existing key is used only when it is a regular file the
// current user owns, closed to others, not a link, and outside the project
// (batch review round 3, key-trust-boundary).
func closeoutVerdictKey(root string) []byte {
	// Where the key's owner and access cannot be verified, nothing is
	// trusted and nothing is reused (batch review round 5,
	// unverified-key-on-windows).
	if runtime.GOOS == "windows" {
		return nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil
	}
	dir = filepath.Join(dir, "pose")
	if keyDirInsideProject(root, dir) {
		return nil
	}
	path := filepath.Join(dir, "closeout-verdict-cache.key")
	if key, exists := readCloseoutVerdictKey(path); exists {
		return key
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		key, _ := readCloseoutVerdictKey(path)
		return key
	}
	_, werr := file.Write(key)
	if cerr := file.Close(); werr != nil || cerr != nil {
		return nil
	}
	return key
}

// readCloseoutVerdictKey reads an existing key that may be trusted; exists
// is false only when there is none.
func readCloseoutVerdictKey(path string) ([]byte, bool) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, false
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() != 32 || info.Mode().Perm()&0o077 != 0 && runtime.GOOS != "windows" || !pose.FileOwnedByCurrentUser(info) {
		return nil, true
	}
	raw, err := pose.ReadRegularFileBounded(path, info, 32)
	if err != nil || len(raw) != 32 {
		return nil, true
	}
	return raw, true
}

// keyDirInsideProject reports whether dir is root or inside it, links resolved.
func keyDirInsideProject(root, dir string) bool {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		realRoot = root
	}
	realDir := dir
	for probe := dir; ; probe = filepath.Dir(probe) {
		if resolved, err := filepath.EvalSymlinks(probe); err == nil {
			rest, _ := filepath.Rel(probe, dir)
			realDir = filepath.Join(resolved, rest)
			break
		}
		if filepath.Dir(probe) == probe {
			break
		}
	}
	rel, err := filepath.Rel(filepath.Clean(realRoot), filepath.Clean(realDir))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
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
		// Without a context nothing is reused, and --timings says why
		// (batch round 14, N19).
		fresh.miss = "the inputs this run would be judged against could not be fixed"
		return fresh
	}
	// The cache directory is opened from the project root without following
	// a link, and the record is read through that handle with its type taken
	// from the opened descriptor (spec pose-instance-io-is-bound-to-the-
	// checked-object R1–R3).
	path := closeoutVerdictCachePath(root)
	dir, err := pose.OpenInstanceDir(root, pose.InstanceRel(root, "cache"), false)
	if errors.Is(err, fs.ErrNotExist) {
		fresh.miss = "no record yet"
		return fresh
	}
	if err != nil {
		fresh.miss = "the record is not a bounded regular file"
		return fresh
	}
	raw, _, exists, err := pose.ReadRegularIn(dir, filepath.Base(path), closeoutVerdictCacheMaxBytes)
	dir.Close()
	if !exists {
		fresh.miss = "no record yet"
		return fresh
	}
	if err != nil {
		fresh.miss = "the record is not a bounded regular file"
		return fresh
	}
	var loaded closeoutVerdictCache
	if json.Unmarshal(raw, &loaded) != nil || loaded.SchemaVersion != closeoutVerdictCacheSchema || loaded.Scopes == nil {
		fresh.miss = "the record is malformed or of another schema"
		return fresh
	}
	if loaded.Context != context {
		fresh.miss = "the engine, policy, index or review catalogue changed"
		return fresh
	}
	key := closeoutVerdictKey(root)
	if key == nil {
		fresh.miss = "no trusted local key"
		return fresh
	}
	if !hmac.Equal([]byte(loaded.MAC), []byte(closeoutVerdictMAC(key, root, &loaded))) {
		fresh.miss = "the record is not authenticated by the local key"
		return fresh
	}
	for _, scope := range loaded.Scopes {
		for _, i := range scope.Items {
			if i < 0 || i >= len(loaded.Items) {
				fresh.miss = "the record names items it does not hold"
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
	until, judged := scope.ValidUntil, scope.JudgedAt
	c.mu.Unlock()
	// A verdict whose clock-bound judgements may have changed is verified
	// again (batch review round 6, F7), and so is one judged at a clock
	// later than this run's (batch round 14, N6).
	if !ok {
		return false
	}
	if closeoutVerdictExpired(until, core.SystemClock().Now()) || judged.IsZero() || core.SystemClock().Now().Before(judged) {
		c.countMiss(&c.missedClock)
		return false
	}
	if err := replayer.Verify(pose.ReadClosure{Items: items}); err != nil {
		if errors.Is(err, pose.ErrReadClosureAllowanceSpent) {
			c.countMiss(&c.missedAllowance)
		} else {
			c.countMiss(&c.missedReplay)
		}
		return false
	}
	// The deadline is checked again after the replay, which can take long
	// enough to cross it (batch review round 7, N2), and so is a clock that
	// went back past the judgment during it (batch round 15, ClockInterval).
	if now := core.SystemClock().Now(); closeoutVerdictExpired(until, now) || now.Before(judged) {
		c.countMiss(&c.missedClock)
		return false
	}
	return true
}

func (c *closeoutVerdictCache) countMiss(n *int) {
	c.mu.Lock()
	*n++
	c.mu.Unlock()
}

// missSummary says why recorded verdicts were not reused, for --timings.
func (c *closeoutVerdictCache) missSummary() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.missedClock == 0 && c.missedReplay == 0 && c.missedAllowance == 0 {
		return ""
	}
	summary := fmt.Sprintf("%d set aside by a read that changed, %d by the clock", c.missedReplay, c.missedClock)
	if c.missedAllowance > 0 {
		summary += fmt.Sprintf(", %d unverified because the read allowance was spent", c.missedAllowance)
	}
	return summary
}

func (c *closeoutVerdictCache) record(ref string, closure pose.ReadClosure, judged time.Time) {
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
	c.Scopes[ref] = closeoutVerdictScope{Items: indices, ValidUntil: closure.ValidUntil, JudgedAt: judged.UTC()}
}

func (c *closeoutVerdictCache) forget(ref string) {
	c.mu.Lock()
	delete(c.Scopes, ref)
	c.mu.Unlock()
}

// save writes the cache keeping only the items a scope still names.
func (c *closeoutVerdictCache) save(root string) string {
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
		scopes[ref] = closeoutVerdictScope{Items: indices, ValidUntil: scope.ValidUntil, JudgedAt: scope.JudgedAt}
	}
	out := closeoutVerdictCache{SchemaVersion: closeoutVerdictCacheSchema, Context: c.Context, Items: compact, Scopes: scopes}
	c.mu.Unlock()
	key := closeoutVerdictKey(root)
	if out.Context == "" || key == nil {
		return "no record kept: this host keeps no verdict key, or the context is unknown"
	}
	out.MAC = closeoutVerdictMAC(key, root, &out)
	raw, err := json.Marshal(&out)
	if err != nil {
		return "no record kept: it could not be encoded"
	}
	// What is published can be read back (batch review round 6, F13).
	if len(raw) > closeoutVerdictCacheMaxBytes {
		return fmt.Sprintf("no record kept: it would exceed %d bytes", closeoutVerdictCacheMaxBytes)
	}
	path := closeoutVerdictCachePath(root)
	// Staged and renamed through the handle the cache's initialization
	// checked, so neither can be redirected out of it (R1; batch round 23,
	// IO4Cache).
	_, dir, err := pose.OpenInstanceCache(root)
	if err != nil {
		return "no record kept: the cache directory is unusable"
	}
	defer dir.Close()
	if pose.PublishIn(dir, filepath.Base(path), raw, 0o600) != nil {
		return "no record kept: it could not be published"
	}
	return ""
}

// writeCatalogueDigest writes every record of dir, read through files, to h:
// its name and its bytes, streamed under the same bounds as full
// verification, so a record whose bytes change — even with its size and
// modification time restored — is a miss (batch review round 6, F1). False,
// and so no reuse, when the catalogue cannot be listed, holds anything but
// regular files, or exceeds the bounds. An absent catalogue is one state
// among others.
func writeCatalogueDigest(files pose.Files, h io.Writer, dir string) bool {
	entries, err := files.ReadDir(dir)
	if os.IsNotExist(err) {
		h.Write([]byte("catalogue absent\x00"))
		return true
	}
	if err != nil || len(entries) > 1000000 {
		return false
	}
	h.Write([]byte("catalogue\x00"))
	var read int64
	for _, entry := range entries {
		// The records a fresh review reads, and no other entry: a file it
		// ignores neither changes the digest nor is opened (batch review
		// round 7, N1).
		// A directory is skipped as fresh discovery skips it (batch round
		// 14, N17).
		if !strings.HasSuffix(entry.Name(), ".json") || entry.IsDir() {
			continue
		}
		if !writeCatalogueRecord(files, h, entry.Name(), filepath.Join(dir, entry.Name()), &read) {
			return false
		}
	}
	return true
}

const catalogueRecordMax, catalogueTotalMax = int64(32 << 20), int64(512 << 20)

// writeCatalogueRecord writes one record's name and bytes into the digest,
// within the per-record and total bounds.
func writeCatalogueRecord(files pose.Files, h io.Writer, name, path string, read *int64) bool {
	info, err := files.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > catalogueRecordMax {
		return false
	}
	f, err := files.Open(path)
	if err != nil {
		return false
	}
	h.Write([]byte(name + "\x00"))
	n, err := io.Copy(h, io.LimitReader(f, catalogueRecordMax+1))
	f.Close()
	*read += n
	if err != nil || n > catalogueRecordMax || *read > catalogueTotalMax {
		return false
	}
	h.Write([]byte(fmt.Sprintf("\x00%d\x00", n)))
	return true
}

// writeKeyedCatalogueDigest writes the bundles kept by scope, each by its
// path, into the digest.
func writeKeyedCatalogueDigest(files pose.Files, root string, ledger pose.EvidenceLedger, h io.Writer) bool {
	rels, err := ledger.KeyedReviewBundleRecords()
	if err != nil {
		return false
	}
	h.Write([]byte(fmt.Sprintf("keyed catalogue\x00%d\x00", len(rels))))
	var read int64
	for _, rel := range rels {
		if !writeCatalogueRecord(files, h, rel, filepath.Join(root, filepath.FromSlash(rel)), &read) {
			return false
		}
	}
	return true
}

// closeoutVerdictExpired reports whether a verdict whose clock-bound
// judgements change at until may have changed by now; a verdict that made
// none never expires by the clock.
func closeoutVerdictExpired(until, now time.Time) bool {
	return !until.IsZero() && !now.Before(until)
}
