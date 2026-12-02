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
			closure.Items = append(closure.Items, ReadClosureItem{Kind: "git", Root: g.root, Args: append([]string(nil), g.args...), Limit: g.maxOutputBytes, Digest: readClosureGitDigest(g.stdout, g.err)})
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

func readClosureGitDigest(stdout []byte, err error) string {
	sum := sha256.Sum256(stdout)
	if err != nil {
		return hex.EncodeToString(sum[:]) + "\x00error"
	}
	return hex.EncodeToString(sum[:])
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
	if info.Mode().IsRegular() {
		return fmt.Sprintf("%v:%d", info.Mode().Type(), info.Size())
	}
	return fmt.Sprint(info.Mode().Type())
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
// filesystem, each distinct read once, so many closures sharing the same
// ledgers cost one read of each.
type ReadClosureReplayer struct {
	mu      sync.Mutex
	answers map[string]string
}

// NewReadClosureReplayer returns a replayer with no answers yet.
func NewReadClosureReplayer() *ReadClosureReplayer {
	return &ReadClosureReplayer{answers: map[string]string{}}
}

// Holds reports whether every read of closure returns now what it returned
// when the closure was taken. An item it cannot repeat does not hold.
func (r *ReadClosureReplayer) Holds(closure ReadClosure) bool {
	if len(closure.Items) == 0 {
		return false
	}
	for _, item := range closure.Items {
		if answer := r.answer(item); answer == readClosureUnreplayable || answer != item.Digest {
			return false
		}
	}
	return true
}

func (r *ReadClosureReplayer) answer(item ReadClosureItem) string {
	key := readClosureKey(item)
	r.mu.Lock()
	if answer, ok := r.answers[key]; ok {
		r.mu.Unlock()
		return answer
	}
	r.mu.Unlock()
	answer := replayReadClosureItem(item)
	r.mu.Lock()
	r.answers[key] = answer
	r.mu.Unlock()
	return answer
}

func replayReadClosureItem(item ReadClosureItem) string {
	switch item.Kind {
	case "file":
		raw, err := os.ReadFile(item.Path)
		if err == nil && item.Limit > 0 && int64(len(raw)) > item.Limit {
			return "error"
		}
		return readClosureFileDigest(raw, err)
	case "stat":
		info, err := os.Stat(item.Path)
		return readClosureInfoDigest(info, err)
	case "lstat", "direntry-info":
		info, err := os.Lstat(item.Path)
		return readClosureInfoDigest(info, err)
	case "directory":
		entries, err := os.ReadDir(item.Path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return "missing"
			}
			return "error"
		}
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
		stdout, err := runGovernanceGitCommandContext(context.Background(), NativeFiles(), item.Root, item.Args, item.Limit)
		return readClosureGitDigest(stdout, err)
	case "git-stream":
		digest, _, _, err := runGovernanceGitStreamContext(context.Background(), NativeFiles(), item.Root, item.Args, item.Limit, func(int64) bool { return true }, io.Discard)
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
