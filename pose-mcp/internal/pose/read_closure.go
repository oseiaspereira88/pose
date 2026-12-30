package pose

import (
	"bufio"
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
	"syscall"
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
	// ValidUntil, when set, is the instant from which a judgement the
	// operation made against the clock may change: what was read holds only
	// before it.
	ValidUntil time.Time `json:"valid_until,omitempty"`
	// JudgedAt is the latest clock a judgement of the operation was made at:
	// a verdict replayed at an earlier clock is verified again (batch round
	// 19, N1001).
	JudgedAt time.Time `json:"judged_at,omitempty"`
}

// noteClockHorizon records that a judgement made at now changes at t, when t
// is not before now; the operation keeps the earliest such instant. A claim
// that changes exactly at now was accepted at its boundary, so the verdict
// holds only before now (batch round 14, N22).
func noteClockHorizon(sourceFS Files, now, t time.Time) {
	noteOperationClock(sourceFS, now)
	if t.Before(now) {
		return
	}
	view, _ := governanceReadViewFromFiles(sourceFS)
	if view == nil || view.operation == nil {
		return
	}
	op := view.operation
	op.clockMu.Lock()
	if op.clockHorizon.IsZero() || t.Before(op.clockHorizon) {
		op.clockHorizon = t
	}
	op.clockMu.Unlock()
}

// noteClaimHorizon records when a claim judged at now changes: its expiry,
// or its issue time when that is still ahead.
func noteClaimHorizon(sourceFS Files, claim *ReviewAuthorityClaim, now time.Time) {
	if claim == nil {
		return
	}
	for _, raw := range []string{claim.ExpiresAt, claim.IssuedAt} {
		if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			noteClockHorizon(sourceFS, now, t)
		}
	}
}

// ClosureReader shares the operation inventory with evidence reads.
type ClosureReader struct {
	files     Files
	inventory *reviewInventoryBudget
}

func ReadClosures[S readInput](input S) ClosureReader {
	s := projectRead(input)
	return ClosureReader{files: FilesOrNative(s.FS), inventory: s.capture.inventory}
}

// ReadClosure returns the closure of the operation s reads through, and false
// when s is in no operation, the operation recorded an input it could not
// read, or it read something the closure cannot replay.
func (s ClosureReader) ReadClosure() (ReadClosure, bool) {
	view, _ := governanceReadViewFromFiles(s.files)
	if view == nil || view.operation == nil {
		return ReadClosure{}, false
	}
	closure := ReadClosure{}
	view.operation.clockMu.Lock()
	closure.ValidUntil = view.operation.clockHorizon
	closure.JudgedAt = view.operation.clockLatest
	view.operation.clockMu.Unlock()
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
		return readClosureErrDigest(err)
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
		return readClosureErrDigest(err)
	}
	if info == nil {
		return "none"
	}
	// Type, permissions, size, modification time and object identity for
	// every kind of entry, as the audit compares them (batch review round 3,
	// lossy-stat-observations).
	// The permission bits include setuid, setgid and sticky, as the governed
	// audit compares the full mode (batch round 14, N5).
	return fmt.Sprintf("%v:%o:%d:%d:%s", info.Mode().Type(), info.Mode()&(fs.ModePerm|fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky), info.Size(), info.ModTime().UnixNano(), fileIdentity(info))
}

// readClosureErrDigest names an error by what it is, not by the path
// spelling that produced it: absence, or the system error number.
func readClosureErrDigest(err error) string {
	if errors.Is(err, fs.ErrNotExist) {
		return "missing"
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return "error:" + errno.Error()
	}
	return "error"
}

// readClosureValueDigest keeps a link's target apart from the absence
// encoding: a target named "missing" is not a missing link (batch round 14,
// N16).
func readClosureValueDigest(method, value string) string {
	if method == "readlink" {
		return "link:" + value
	}
	return value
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
		return ReadClosureItem{Kind: o.method, Path: o.path, Digest: readClosureValueDigest(o.method, o.value)}, true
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
	opened  map[string]*os.Root
	answers map[string]*readClosureAnswer
	budget  int64
	// take, when set, charges the operation's inventory allowance in place
	// of the replayer's own budget (spec
	// pose-inventory-reads-share-one-allowance R1, batch round 24 N501).
	take func(int64) bool
	// objects are the files and directories this replayer charged, by
	// resolved path and file identity; confirms is the replay this one
	// confirms, whose stable objects are read again but not charged again
	// (batch round 28, N908).
	objects  map[string]bool
	confirms *ReadClosureReplayer
}

// ConfirmationOf makes r the independent confirmation of first: every read
// is repeated, and an object first charged, still the same file, is not
// charged twice.
func (r *ReadClosureReplayer) ConfirmationOf(first *ReadClosureReplayer) *ReadClosureReplayer {
	r.confirms = first
	return r
}

func (r *ReadClosureReplayer) chargedObject(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.objects[key]
}

// chargeObject charges n bytes of the object info describes at path, unless
// the replay this one confirms already charged that same object.
func (r *ReadClosureReplayer) chargeObject(path string, info fs.FileInfo, n int64) bool {
	key, identified := transcriptObjectKey(path, info)
	if identified && r.confirms != nil && r.confirms.chargedObject(key) {
		return true
	}
	if !r.charge(n) {
		return false
	}
	if identified {
		r.mu.Lock()
		if r.objects == nil {
			r.objects = map[string]bool{}
		}
		r.objects[key] = true
		r.mu.Unlock()
	}
	return true
}

// NewInventoryReadClosureReplayer returns a replayer whose reads are charged
// to the store's operation inventory allowance, the one counter the
// operation's JSON and transcript reads draw from.
func (s ClosureReader) NewInventoryReadClosureReplayer(roots ...string) *ReadClosureReplayer {
	r := NewReadClosureReplayer(roots...)
	r.take = reviewInventory(s.files, s.inventory).take
	return r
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
	return &ReadClosureReplayer{answers: map[string]*readClosureAnswer{}, roots: clean, opened: map[string]*os.Root{}, budget: readClosureReplayBudget}
}

// Close releases the roots the replayer opened.
func (r *ReadClosureReplayer) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, root := range r.opened {
		root.Close()
	}
	r.opened = map[string]*os.Root{}
}

// confined returns the opened authorized root holding p and p relative to
// it: every replayed file operation goes through it, so a link cannot lead
// a read out of the project (batch review round 3, replay-follows-links).
func (r *ReadClosureReplayer) confined(p string) (*os.Root, string, bool) {
	p = filepath.Clean(p)
	for _, base := range r.roots {
		if p != base && !strings.HasPrefix(p, base+string(filepath.Separator)) {
			continue
		}
		rel, err := filepath.Rel(base, p)
		if err != nil {
			return nil, "", false
		}
		r.mu.Lock()
		root, ok := r.opened[base]
		if !ok {
			opened, err := os.OpenRoot(base)
			if err != nil {
				r.mu.Unlock()
				return nil, "", false
			}
			r.opened[base], root = opened, opened
		}
		r.mu.Unlock()
		return root, rel, true
	}
	return nil, "", false
}

// Holds reports whether every read of closure returns now what it returned
// when the closure was taken. An item it cannot repeat does not hold.
func (r *ReadClosureReplayer) Holds(closure ReadClosure) bool {
	return r.Verify(closure) == nil
}

// Verify is Holds with the reason: nil when every read returns what it
// returned, ErrReadClosureAllowanceSpent when the allowance stopped the
// replay, and ErrReadClosureChanged otherwise.
func (r *ReadClosureReplayer) Verify(closure ReadClosure) error {
	if len(closure.Items) == 0 {
		return ErrReadClosureChanged
	}
	for _, item := range closure.Items {
		if !r.authorized(item) {
			return ErrReadClosureChanged
		}
		switch answer := r.answer(item); {
		case answer == readClosureBudgetSpent:
			return ErrReadClosureAllowanceSpent
		case answer == readClosureUnreplayable || answer != item.Digest:
			return ErrReadClosureChanged
		}
	}
	return nil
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
var readClosureGitConfigKeys = map[string]bool{"diff.relative": true, "diff.ignoresubmodules": true, "diff.noprefix": true, "diff.mnemonicprefix": true, "diff.renames": true, "diff.algorithm": true, "log.showroot": true, "log.showsignature": false, "color.ui": true, "core.quotepath": true, "core.autocrlf": true, "core.safecrlf": true, "core.trustctime": true, "advice.graftfiledeprecated": true}

// readClosureGitRefusedOptions run programs, write files or reach other
// repositories; a replay never passes them (batch review round 3,
// replay-git-authority).
var readClosureGitRefusedOptions = []string{"--output", "--exec", "--upload", "--receive", "--ext-diff", "--textconv", "--show-signature", "--open-files-in-pager", "--paginate", "--git-dir", "--work-tree", "--namespace", "--config-env", "--super-prefix", "--filters", "--ext-grep", "--recurse-submodules", "--remote", "--template"}

func (r *ReadClosureReplayer) authorized(item ReadClosureItem) bool {
	switch item.Kind {
	case "git", "git-stream":
		if !r.within(item.Root) {
			return false
		}
		args := item.Args
		// Exact configuration keys the engine sets for rendering, not
		// prefixes (batch review round 3, replay-git-authority).
		for len(args) >= 2 && args[0] == "-c" {
			key := strings.ToLower(strings.SplitN(args[1], "=", 2)[0])
			if !readClosureGitConfigKeys[key] {
				return false
			}
			args = args[2:]
		}
		if len(args) == 0 || !readClosureGitCommands[args[0]] {
			return false
		}
		for _, a := range args[1:] {
			if a == "--" || a == "--end-of-options" {
				break
			}
			// A refused option is refused in any spelling that begins with
			// it; an unreplayable read is only a cache miss.
			if a == "-o" || strings.HasPrefix(a, "-O") {
				return false
			}
			for _, refused := range readClosureGitRefusedOptions {
				if strings.HasPrefix(a, refused) {
					return false
				}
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
	if r.take != nil {
		return r.take(n)
	}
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
		root, rel, ok := r.confined(item.Path)
		if !ok {
			return readClosureUnreplayable
		}
		// The type is checked before the open, the open cannot wait on a
		// FIFO, and the opened object is checked again; the read itself is
		// bounded and charged by what it returned (batch review round 3,
		// unbounded-cache-and-replay-io).
		info, err := root.Lstat(rel)
		if err != nil {
			return readClosureFileDigest(nil, err)
		}
		if !info.Mode().IsRegular() {
			// A link, kept as the original read followed it, is replayed
			// through the confined root.
			if info.Mode()&fs.ModeSymlink == 0 {
				return readClosureUnreplayable
			}
		}
		f, err := root.OpenFile(rel, os.O_RDONLY|openNonBlockFlag, 0)
		if err != nil {
			return readClosureFileDigest(nil, err)
		}
		defer f.Close()
		opened, err := f.Stat()
		if err != nil || !opened.Mode().IsRegular() || opened.Size() > limit {
			return readClosureUnreplayable
		}
		// The bytes are admitted before they are read, and no more than
		// were admitted are read: a file that changed size since its stat
		// is not the one admitted (batch round 26, inventory N701).
		// A grown file is told by the descriptor's size after the read, not
		// by reading a byte past the admitted ones: no byte is read that is
		// not charged (batch round 27, N801), and an unchanged file is
		// charged only the bytes it returned, so it replays at the exact
		// allowance (batch round 28, N903).
		if !r.chargeObject(item.Path, opened, opened.Size()) {
			return readClosureBudgetSpent
		}
		raw, err := io.ReadAll(io.LimitReader(f, opened.Size()))
		if err != nil {
			return readClosureFileDigest(nil, err)
		}
		after, err := f.Stat()
		if err != nil || int64(len(raw)) != opened.Size() || after.Size() != opened.Size() {
			return readClosureUnreplayable
		}
		return readClosureFileDigest(raw, nil)
	case "stat":
		root, rel, ok := r.confined(item.Path)
		if !ok {
			return readClosureUnreplayable
		}
		info, err := root.Stat(rel)
		return readClosureInfoDigest(info, err)
	case "lstat", "direntry-info":
		root, rel, ok := r.confined(item.Path)
		if !ok {
			return readClosureUnreplayable
		}
		info, err := root.Lstat(rel)
		return readClosureInfoDigest(info, err)
	case "directory":
		root, rel, ok := r.confined(item.Path)
		if !ok {
			return readClosureUnreplayable
		}
		// A directory is confirmed one before it is opened.
		dirInfo, err := root.Stat(rel)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return "missing"
			}
			return "error"
		} else if !dirInfo.IsDir() {
			return readClosureUnreplayable
		}
		// The confirmation of a directory the first replay charged, still
		// the same, lists it again without charging it again (N908).
		dirKey, dirIdentified := transcriptObjectKey(item.Path, dirInfo)
		confirmed := dirIdentified && r.confirms != nil && r.confirms.chargedObject(dirKey)
		dir, err := root.Open(rel)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return "missing"
			}
			return "error"
		}
		// The listing is retained in the replay memo: it is charged to the
		// aggregate budget like a file's bytes (spec
		// pose-inventory-reads-share-one-allowance R2; verdict N18), and
		// admitted as it is read, a batch at a time, so a spent allowance
		// stops the enumeration instead of following it (batch round 28,
		// N910).
		var entries []fs.DirEntry
		for {
			batch, err := dir.ReadDir(readClosureReplayDirBatch)
			if len(batch) > 0 {
				charge := int64(0)
				for _, id := range dirEntryIdentities(batch) {
					charge += int64(len(id)) + 1
				}
				if !confirmed && !r.charge(charge) {
					dir.Close()
					return readClosureBudgetSpent
				}
				entries = append(entries, batch...)
				if len(entries) > readClosureReplayMaxEntries {
					dir.Close()
					return readClosureUnreplayable
				}
			}
			if err != nil {
				if !errors.Is(err, io.EOF) {
					dir.Close()
					return "error"
				}
				break
			}
			if len(batch) == 0 {
				break
			}
		}
		dir.Close()
		if dirIdentified && !confirmed {
			r.mu.Lock()
			if r.objects == nil {
				r.objects = map[string]bool{}
			}
			r.objects[dirKey] = true
			r.mu.Unlock()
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
		// A resolution is only a name; one that leaves the project does
		// not replay.
		if !r.within(real) && item.Kind != "root-eval-symlinks" {
			return readClosureUnreplayable
		}
		return real
	case "readlink":
		root, rel, ok := r.confined(item.Path)
		if !ok {
			return readClosureUnreplayable
		}
		target, err := root.Readlink(rel)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return "missing"
			}
			return "error"
		}
		return readClosureValueDigest("readlink", target)
	case "git":
		ctx, cancel := context.WithTimeout(context.Background(), readClosureReplayTimeout)
		defer cancel()
		stdout, stderr, err := runGovernanceGitCommandOutputAdmittedContext(ctx, NativeFiles(), item.Root, item.Args, item.Limit, r.charge)
		if errors.Is(err, errGovernanceReadViewBudget) {
			return readClosureBudgetSpent
		}
		if ctx.Err() != nil {
			return readClosureUnreplayable
		}
		return readClosureGitDigest(stdout, stderr, err)
	case "git-stream":
		ctx, cancel := context.WithTimeout(context.Background(), readClosureReplayTimeout)
		defer cancel()
		digest, _, _, err := runGovernanceGitStreamContext(ctx, NativeFiles(), item.Root, item.Args, item.Limit, r.charge, io.Discard)
		if errors.Is(err, errGovernanceReadViewBudget) {
			return readClosureBudgetSpent
		}
		if ctx.Err() != nil {
			return readClosureUnreplayable
		}
		return digest + "\x00" + streamErrorDigest(err)
	}
	return readClosureUnreplayable
}

// readClosureUnreplayable answers an item no replay knows; it never holds,
// whatever digest the item carries.
const readClosureUnreplayable = "unreplayable"

// readClosureBudgetSpent answers an item the allowance could not admit: it
// never holds, and it is told apart from a read that changed (batch round
// 28, N904).
const readClosureBudgetSpent = "budget-spent"

// readClosureReplayDirBatch is how many directory entries a replay reads
// before it charges them.
const readClosureReplayDirBatch = 1024

// ErrReadClosureAllowanceSpent is returned by Verify when the operation's
// allowance could not admit a replay: the inventory is incomplete, not
// changed.
var ErrReadClosureAllowanceSpent = errors.New("the read allowance could not admit the replay")

// ErrReadClosureChanged is returned by Verify when a read returned
// something else, or could not be repeated.
var ErrReadClosureChanged = errors.New("a read of the closure changed or cannot be repeated")

// IsNativeFiles reports files that read the disk directly: a preview or
// projected view never reuses or records a verdict.
func IsNativeFiles(files Files) bool {
	if _, ok := FilesOrNative(files).(nativeFiles); ok {
		return true
	}
	// A view that only observes what it passes through (pose update's
	// read view) writes the native files it wraps: it is native for the
	// install lock and the cleanup, unlike a preview that writes nothing
	// (batch round 20, ScaffoldWrappedInstallLock).
	if wrapper, ok := files.(interface{ WritesNative() bool }); ok {
		return wrapper.WritesNative()
	}
	return false
}

// ReadRegularFileBounded reads the regular file at path that info describes,
// at most limit bytes, opened without following a link or waiting on a FIFO,
// and only when the opened object is the one info described.
func ReadRegularFileBounded(path string, info os.FileInfo, limit int64) ([]byte, error) {
	f, err := openRegularNoFollow(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(opened, info) || opened.Size() > limit {
		return nil, fmt.Errorf("%s changed or is not a bounded regular file", filepath.Base(path))
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("%s exceeds %d bytes", filepath.Base(path), limit)
	}
	return raw, nil
}

// ReadRegularFrontmatter reads a regular file's frontmatter, opened as
// ReadRegularFileBounded opens it, streamed line by line through its closing
// delimiter and no further, within the bound a relocated file is moved
// under: a frontmatter longer than a fixed prefix is still read whole, so an
// archived note keeps resolving whatever its header holds (batch round 34,
// knowledge Header4). A file that opens no frontmatter returns its first
// line.
func ReadRegularFrontmatter(path string, info os.FileInfo) ([]byte, error) {
	f, err := openRegularNoFollow(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(opened, info) {
		return nil, fmt.Errorf("%s changed or is not a regular file", filepath.Base(path))
	}
	return ReadFrontmatterFrom(f)
}

// ReadFrontmatterFrom reads r's frontmatter, line by line through its
// closing delimiter and no further, within the bound a relocated file is
// moved under; a reader that opens no frontmatter gives its first line.
func ReadFrontmatterFrom(r io.Reader) ([]byte, error) {
	reader := bufio.NewReader(io.LimitReader(r, relocationContentMaxBytes))
	var out []byte
	for first := true; ; first = false {
		line, err := reader.ReadBytes('\n')
		out = append(out, line...)
		trimmed := strings.TrimSpace(string(line))
		if trimmed == "---" && !first || first && trimmed != "---" {
			return out, nil
		}
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// noteOperationClock records a clock a judgement of the operation was made
// at; the operation keeps the latest.
func noteOperationClock(sourceFS Files, now time.Time) {
	view, _ := governanceReadViewFromFiles(sourceFS)
	if view == nil || view.operation == nil {
		return
	}
	op := view.operation
	op.clockMu.Lock()
	if now.After(op.clockLatest) {
		op.clockLatest = now
	}
	op.clockMu.Unlock()
}
