package pose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// A read closure is every input an operation read through its governance read
// view, each with a digest of what the read returned. A verdict computed from
// a closure is the same verdict while every read returns the same thing, which
// is what lets pose check reuse a closeout verdict without recomputing it
// (ADR closeout-verdicts-reused-by-their-read-closure; spec
// pose-closeout-verdict-reused-by-input-digest).

// ReadClosureItem is one read: a file, a stat-like observation, a directory
// listing, a Git command or a streamed Git read.
type ReadClosureItem struct {
	Kind   string   `json:"kind"`
	Path   string   `json:"path,omitempty"`
	Root   string   `json:"root,omitempty"`
	Args   []string `json:"args,omitempty"`
	Limit  int64    `json:"limit,omitempty"`
	Digest string   `json:"digest"`
}

// ReadClosure is an operation's reads, sorted.
type ReadClosure struct {
	Items []ReadClosureItem `json:"items"`
}

// ReadClosure returns the closure of the operation s reads through, and false
// when s is in no operation, the operation recorded an input it could not
// read, or it read something the closure cannot replay.
func (s Store) ReadClosure() (ReadClosure, bool) {
	view, _ := governanceReadViewFromFiles(s.fsys())
	if view == nil || view.operation == nil {
		return ReadClosure{}, false
	}
	closure := ReadClosure{}
	// Every view of the operation: the scope's root and any federated root
	// it read through.
	views := []*governanceReadView{view}
	view.operation.mu.Lock()
	if len(view.operation.unknown) > 0 {
		view.operation.mu.Unlock()
		return ReadClosure{}, false
	}
	for _, root := range view.operation.roots {
		if root != nil && root.view != nil && root.view != view {
			views = append(views, root.view)
		}
	}
	view.operation.mu.Unlock()
	for _, v := range views {
		if !v.appendReadClosure(&closure) {
			return ReadClosure{}, false
		}
	}
	if state := view.operation.git; state != nil {
		state.mu.Lock()
		for _, g := range state.observations {
			closure.Items = append(closure.Items, ReadClosureItem{Kind: "git", Root: g.root, Args: append([]string(nil), g.args...), Limit: g.maxOutputBytes, Digest: readClosureGitDigest(g.stdout, g.stderr, g.err)})
		}
		for _, st := range state.streams {
			closure.Items = append(closure.Items, ReadClosureItem{Kind: "git-stream", Root: st.root, Args: append([]string(nil), st.args...), Limit: st.maxBytes, Digest: st.digest + "\x00" + st.errText})
		}
		state.mu.Unlock()
	}
	sort.Slice(closure.Items, func(i, j int) bool { return readClosureKey(closure.Items[i]) < readClosureKey(closure.Items[j]) })
	return closure, true
}

func (v *governanceReadView) appendReadClosure(closure *ReadClosure) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.unknown) > 0 {
		return false
	}
	for path, file := range v.files {
		if file.errText != "" && !errors.Is(file.err, fs.ErrNotExist) {
			return false
		}
		closure.Items = append(closure.Items, ReadClosureItem{Kind: "file", Path: path, Limit: file.readLimit, Digest: readClosureFileDigest(file.bytes, file.err)})
	}
	for _, o := range v.observed {
		item, ok := readClosureObservation(o)
		if !ok {
			return false
		}
		closure.Items = append(closure.Items, item)
	}
	return true
}

func readClosureKey(item ReadClosureItem) string {
	return item.Kind + "\x00" + item.Root + "\x00" + item.Path + "\x00" + strings.Join(item.Args, "\x00") + "\x00" + fmt.Sprint(item.Limit)
}

func readClosureFileDigest(raw []byte, err error) string {
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "missing"
		}
		return "error"
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// readClosureGitDigest binds a Git read's stdout, stderr and the identity of
// its error, as the audit compares them (batch review lossy-observations).
func readClosureGitDigest(stdout, stderr []byte, err error) string {
	sum := sha256.Sum256(stdout)
	errSum := sha256.Sum256(stderr)
	digest := hex.EncodeToString(sum[:]) + ":" + hex.EncodeToString(errSum[:8])
	if err != nil {
		digest += ":" + errorText(err)
	}
	return digest
}

// readClosureInfoDigest keeps what a stat answers for a verdict: whether the
// entry exists, its type, and a regular file's size.
func readClosureInfoDigest(info fs.FileInfo, err error) string {
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "missing"
		}
		return "error"
	}
	if info == nil {
		return "none"
	}
	// Type, permissions, size and modification time, as the audit compares
	// them (batch review lossy-observations).
	if info.Mode().IsRegular() {
		return fmt.Sprintf("%v:%o:%d:%d", info.Mode().Type(), info.Mode().Perm(), info.Size(), info.ModTime().UnixNano())
	}
	return fmt.Sprintf("%v:%o", info.Mode().Type(), info.Mode().Perm())
}

func readClosureObservation(o *governanceReadObservation) (ReadClosureItem, bool) {
	switch o.method {
	case "stat", "lstat", "direntry-info":
		return ReadClosureItem{Kind: o.method, Path: o.path, Digest: readClosureInfoDigest(o.info, o.err)}, true
	case "directory":
		if o.err != nil && !errors.Is(o.err, fs.ErrNotExist) {
			return ReadClosureItem{}, false
		}
		digest := "missing"
		if o.err == nil {
			digest = strings.Join(o.entries, "\x00")
		}
		return ReadClosureItem{Kind: "directory", Path: o.path, Digest: digest}, true
	case "root-eval-symlinks", "eval-symlinks", "eval-parent-symlinks", "readlink":
		if o.err != nil {
			if errors.Is(o.err, fs.ErrNotExist) {
				return ReadClosureItem{Kind: o.method, Path: o.path, Digest: "missing"}, true
			}
			return ReadClosureItem{}, false
		}
		return ReadClosureItem{Kind: o.method, Path: o.path, Digest: o.value}, true
	}
	return ReadClosureItem{}, false
}

// ReadClosureReplayer repeats the reads of closures on the native
// filesystem, each distinct read once even when closures are checked in
// parallel, so many closures sharing the same ledgers cost one read of each.
// It repeats only reads inside its authorized roots and only read-only Git
// commands, under per-read and aggregate bounds (batch review replay-authority,
// duplicate-replay, read-bounds).
type ReadClosureReplayer struct {
	mu      sync.Mutex
	roots   []string
	answers map[string]*readClosureAnswer
	budget  int64
}

type readClosureAnswer struct {
	once   sync.Once
	answer string
}

const (
	// readClosureReplayMaxFile bounds one replayed file read.
	readClosureReplayMaxFile = 64 << 20
	// readClosureReplayMaxEntries bounds one replayed directory listing.
	readClosureReplayMaxEntries = 100000
	// readClosureReplayBudget bounds every replayed read together.
	readClosureReplayBudget = 2 << 30
	// readClosureReplayTimeout bounds one replayed Git command.
	readClosureReplayTimeout = 2 * time.Minute
)

// NewReadClosureReplayer returns a replayer with no answers yet that repeats
// reads only inside roots.
func NewReadClosureReplayer(roots ...string) *ReadClosureReplayer {
	clean := []string{}
	for _, root := range roots {
		if abs, err := filepath.Abs(root); err == nil {
			clean = append(clean, filepath.Clean(abs))
		}
	}
	return &ReadClosureReplayer{answers: map[string]*readClosureAnswer{}, roots: clean, budget: readClosureReplayBudget}
}

// Holds reports whether every read of closure returns now what it returned
// when the closure was taken. An item it cannot repeat does not hold.
func (r *ReadClosureReplayer) Holds(closure ReadClosure) bool {
	if len(closure.Items) == 0 {
		return false
	}
	for _, item := range closure.Items {
		if !r.authorized(item) {
			return false
		}
		if answer := r.answer(item); answer == readClosureUnreplayable || answer != item.Digest {
			return false
		}
	}
	return true
}

// within reports whether p is one of the authorized roots or inside one.
func (r *ReadClosureReplayer) within(p string) bool {
	if p == "" || !filepath.IsAbs(p) {
		return false
	}
	p = filepath.Clean(p)
	for _, root := range r.roots {
		if p == root || strings.HasPrefix(p, root+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// readClosureGitCommands are the Git commands a replay may run: each only
// reads.
var readClosureGitCommands = map[string]bool{"show": true, "log": true, "rev-parse": true, "ls-tree": true, "cat-file": true, "status": true, "diff": true, "diff-tree": true, "rev-list": true, "for-each-ref": true, "merge-base": true, "ls-files": true, "show-ref": true, "symbolic-ref": true, "describe": true, "name-rev": true, "var": true, "grep": true, "count-objects": true}

// readClosureGitConfigPrefixes are the configuration a replayed command may
// set for itself: rendering only.
var readClosureGitConfigPrefixes = []string{"diff.", "log.", "color.", "advice.", "core.quotepath", "core.autocrlf", "core.safecrlf"}

func (r *ReadClosureReplayer) authorized(item ReadClosureItem) bool {
	switch item.Kind {
	case "git", "git-stream":
		if !r.within(item.Root) {
			return false
		}
		args := item.Args
		for len(args) >= 2 && args[0] == "-c" {
			key := strings.ToLower(strings.SplitN(args[1], "=", 2)[0])
			ok := false
			for _, prefix := range readClosureGitConfigPrefixes {
				ok = ok || strings.HasPrefix(key, prefix)
			}
			if !ok {
				return false
			}
			args = args[2:]
		}
		if len(args) == 0 || !readClosureGitCommands[args[0]] {
			return false
		}
		for _, a := range args[1:] {
			if strings.HasPrefix(a, "--output") || strings.HasPrefix(a, "--exec") || strings.HasPrefix(a, "--upload") || strings.HasPrefix(a, "--receive") || a == "-o" {
				return false
			}
		}
		return true
	default:
		return r.within(item.Path)
	}
}

func (r *ReadClosureReplayer) answer(item ReadClosureItem) string {
	key := readClosureKey(item)
	r.mu.Lock()
	entry, ok := r.answers[key]
	if !ok {
		entry = &readClosureAnswer{}
		r.answers[key] = entry
	}
	r.mu.Unlock()
	entry.once.Do(func() { entry.answer = r.replay(item) })
	return entry.answer
}

// charge takes n bytes from the aggregate budget; false when it is spent.
func (r *ReadClosureReplayer) charge(n int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n > r.budget {
		r.budget = 0
		return false
	}
	r.budget -= n
	return true
}

func (r *ReadClosureReplayer) replay(item ReadClosureItem) string {
	switch item.Kind {
	case "file":
		limit := int64(readClosureReplayMaxFile)
		if item.Limit > 0 && item.Limit < limit {
			limit = item.Limit
		}
		info, err := os.Stat(item.Path)
		if err != nil {
			return readClosureFileDigest(nil, err)
		}
		if !info.Mode().IsRegular() || info.Size() > limit || !r.charge(info.Size()) {
			return readClosureUnreplayable
		}
		raw, err := os.ReadFile(item.Path)
		if err == nil && int64(len(raw)) > limit {
			return readClosureUnreplayable
		}
		return readClosureFileDigest(raw, err)
	case "stat":
		info, err := os.Stat(item.Path)
		return readClosureInfoDigest(info, err)
	case "lstat", "direntry-info":
		info, err := os.Lstat(item.Path)
		return readClosureInfoDigest(info, err)
	case "directory":
		dir, err := os.Open(item.Path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return "missing"
			}
			return "error"
		}
		entries, err := dir.ReadDir(readClosureReplayMaxEntries + 1)
		dir.Close()
		if err != nil && !errors.Is(err, io.EOF) {
			return "error"
		}
		if len(entries) > readClosureReplayMaxEntries {
			return readClosureUnreplayable
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		return strings.Join(dirEntryIdentities(entries), "\x00")
	case "root-eval-symlinks", "eval-symlinks", "eval-parent-symlinks":
		real, err := filepath.EvalSymlinks(item.Path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return "missing"
			}
			return "error"
		}
		return real
	case "readlink":
		target, err := os.Readlink(item.Path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return "missing"
			}
			return "error"
		}
		return target
	case "git":
		ctx, cancel := context.WithTimeout(context.Background(), readClosureReplayTimeout)
		defer cancel()
		stdout, stderr, err := runGovernanceGitCommandOutputAdmittedContext(ctx, NativeFiles(), item.Root, item.Args, item.Limit, r.charge)
		if ctx.Err() != nil || errors.Is(err, errGovernanceReadViewBudget) {
			return readClosureUnreplayable
		}
		return readClosureGitDigest(stdout, stderr, err)
	case "git-stream":
		ctx, cancel := context.WithTimeout(context.Background(), readClosureReplayTimeout)
		defer cancel()
		digest, _, _, err := runGovernanceGitStreamContext(ctx, NativeFiles(), item.Root, item.Args, item.Limit, r.charge, io.Discard)
		if ctx.Err() != nil || errors.Is(err, errGovernanceReadViewBudget) {
			return readClosureUnreplayable
		}
		return digest + "\x00" + streamErrorDigest(err)
	}
	return readClosureUnreplayable
}

// readClosureUnreplayable answers an item no replay knows; it never holds,
// whatever digest the item carries.
const readClosureUnreplayable = "unreplayable"

// IsNativeFiles reports files that read the disk directly: a preview or
// projected view never reuses or records a verdict.
func IsNativeFiles(files Files) bool {
	_, ok := FilesOrNative(files).(nativeFiles)
	return ok
}
