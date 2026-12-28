package pose

import (
	"github.com/harne8/pose-mcp/internal/core"

	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const reviewGitlinkMetadataDir = "gitlinks"

type reviewGitlinkSetup struct {
	ctx               context.Context
	cancel            context.CancelFunc
	hooks             string
	metadata          string
	metadataOwned     os.FileInfo
	maxCommittedBytes int64
	maxEntries        int64
	// metadataMaxEntries bounds the private stores' entries, which their
	// own cleanup removes under a separate entry ceiling (batch round 27,
	// GL15-StoreEntries).
	metadataMaxEntries int64
	metadataEntries    int64
	count              int
	committedBytes     int64
	entries            int64
	// metadataBytes bounds what the private stores hold beside the blobs:
	// each pin's commit object, its trees and Git's own files (batch review
	// F5).
	metadataBytes      int64
	captureOverflow    bool
	terminationFailure bool
}

func (s *reviewGitlinkSetup) materialize(origin, worktree, commit string, entries []ReviewBundleSubjectEntry) error {
	seen := map[string]bool{}
	for _, entry := range entries {
		if entry.Class != "submodule" {
			continue
		}
		name := filepath.Clean(reviewBundleEntryPath(entry))
		if seen[name] {
			return fmt.Errorf("duplicate sealed gitlink %q", name)
		}
		seen[name] = true
	}
	for _, entry := range entries {
		if entry.Class != "submodule" {
			continue
		}
		path := reviewBundleEntryPath(entry)
		raw, err := s.git(64<<10, "--literal-pathspecs", "-C", worktree, "ls-tree", "-l", "-z", commit, "--", path)
		if err != nil {
			return fmt.Errorf("read sealed gitlink %q: %w", path, err)
		}
		pin, name, _, err := reviewGitlinkRecord(bytes.TrimSuffix(raw, []byte{0}))
		if err != nil || name != path || pin == "" || digestBytes([]byte(pin)) != entry.Digest {
			return fmt.Errorf("sealed gitlink %q does not match the subject", path)
		}
		if err := s.checkout(origin, worktree, path, pin, path); err != nil {
			return err
		}
	}
	return nil
}

// reviewGitlinkMaxCommitBytes bounds a pinned commit object a review fetches.
const reviewGitlinkMaxCommitBytes = 1 << 20

// identity is dispatchWorktreeIdentity under the setup's deadline, capture
// limits and process-group checks (batch review F3).
func (s *reviewGitlinkSetup) identity(root string) error {
	top, err := s.git(64<<10, "-C", root, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	if abs, err = filepath.EvalSymlinks(abs); err != nil {
		return err
	}
	topPath, err := filepath.EvalSymlinks(strings.TrimSpace(string(top)))
	if err != nil || abs != topPath {
		return fmt.Errorf("dispatch origin conflict: Git selected a different worktree")
	}
	_, err = s.git(64<<10, "-C", root, "rev-parse", "--absolute-git-dir")
	return err
}

func reviewGitlinkRecord(record []byte) (pin, path string, size int64, err error) {
	metadata, path, ok := strings.Cut(string(record), "\t")
	if !ok {
		return "", "", 0, fmt.Errorf("sealed tree record has no path")
	}
	fields := strings.Fields(metadata)
	if len(fields) != 4 || strings.ContainsRune(path, 0) {
		return "", "", 0, fmt.Errorf("invalid sealed tree record")
	}
	// A tree is listed (ls-tree -t) so a leafless subtree is charged too;
	// its serialized bytes are bounded by its line of the listing (batch
	// round 27, GL15-TreeBytes).
	if fields[1] == "tree" {
		if fields[0] != "040000" || fields[3] != "-" {
			return "", "", 0, fmt.Errorf("invalid sealed tree record")
		}
		return "", path, 0, nil
	}
	if fields[0] != "160000" {
		size, err := strconv.ParseInt(fields[3], 10, 64)
		if fields[1] != "blob" || err != nil || size < 0 {
			return "", "", 0, errGitlinkBlobSizeUnavailable
		}
		return "", path, size, nil
	}
	if fields[1] != "commit" || !isGitRevision(fields[2]) {
		return "", "", 0, fmt.Errorf("invalid sealed gitlink")
	}
	return fields[2], path, 0, nil
}

func (s *reviewGitlinkSetup) checkout(origin, worktree, path, pin, within string) error {
	source, err := dispatchInputPath(origin, path)
	if err != nil {
		return err
	}
	target, err := dispatchInputPath(worktree, path)
	if err != nil {
		return err
	}
	if err := s.identity(source); err != nil {
		return err
	}
	children, err := os.ReadDir(target)
	if err != nil || len(children) != 0 {
		return fmt.Errorf("sealed gitlink %q has no empty checkout directory", path)
	}
	// Charge the exact shallow tree before transferring its objects. This also
	// witnesses the pin's availability in the selected local repository.
	raw, err := s.git(gitTreeListingMaxBytes, "-C", source, "ls-tree", "-r", "-t", "-l", "-z", pin)
	if err != nil {
		return fmt.Errorf("read local tree for sealed gitlink %q: %w; %s", path, err, gitlinkLocalObjectRemedy(path))
	}
	type nestedGitlink struct{ path, pin string }
	var nested []nestedGitlink
	var treeBytes int64
	for record := range bytes.SplitSeq(bytes.TrimSuffix(raw, []byte{0}), []byte{0}) {
		if len(record) == 0 {
			continue
		}
		nestedPin, nestedPath, size, err := reviewGitlinkRecord(record)
		if errors.Is(err, errGitlinkBlobSizeUnavailable) {
			// A blob whose size Git cannot give is a blob not present
			// locally: the same remedy as the tree and transfer exits
			// (batch round 28, GL16-N7).
			return fmt.Errorf("inspect local tree for sealed gitlink %q: %w; %s", path, err, gitlinkLocalObjectRemedy(path))
		}
		if err != nil {
			return fmt.Errorf("inspect local tree for sealed gitlink %q: %w", path, err)
		}
		if size > s.maxCommittedBytes-s.committedBytes-treeBytes {
			return fmt.Errorf("sealed gitlink %q exceeds the snapshot byte ceiling", path)
		}
		treeBytes += size
		if nestedPin != "" {
			nested = append(nested, nestedGitlink{path: nestedPath, pin: nestedPin})
		}
	}
	// The whole checkout stays within the cleanup's entry and depth bounds,
	// checked before anything is written (batch review F4).
	entries, depth := gitTreeInventory(raw)
	if s.entries+entries+2 > s.maxEntries {
		return fmt.Errorf("sealed gitlink %q exceeds the cleanup entry bound", path)
	}
	if strings.Count(within, "/")+1+depth > reviewCleanupMaxDepth {
		return fmt.Errorf("sealed gitlink %q exceeds the cleanup depth bound", path)
	}
	size, err := s.git(64, "-C", source, "cat-file", "-s", pin)
	if err != nil {
		return fmt.Errorf("read the commit of sealed gitlink %q: %w; %s", path, err, gitlinkLocalObjectRemedy(path))
	}
	commitBytes, err := strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64)
	if err != nil || commitBytes < 0 || commitBytes > reviewGitlinkMaxCommitBytes {
		return fmt.Errorf("the commit of sealed gitlink %q exceeds %d bytes", path, reviewGitlinkMaxCommitBytes)
	}
	// Trees are no larger than their listing; Git's own files are bounded
	// by a fixed allowance per private store. The private store's estimate
	// is admitted with the checkout against the cleanup's ceiling before
	// anything is transferred (batch review round 4, F4).
	metadata := commitBytes + int64(len(raw)) + 256<<10
	if s.committedBytes+treeBytes+s.metadataBytes+metadata > s.maxCommittedBytes {
		return fmt.Errorf("sealed gitlink %q and its private store exceed the cleanup byte ceiling", path)
	}
	// A store fetched into one pack holds a fixed set of Git's files; it is
	// charged before the transfer, against the stores' own ceiling.
	if s.metadataEntries > min(s.metadataMaxEntries, int64(reviewCleanupMaxEntries))-reviewGitlinkStoreEntries {
		return fmt.Errorf("sealed gitlink %q and its private store exceed the cleanup entry bound", path)
	}
	s.metadataEntries += reviewGitlinkStoreEntries
	s.entries += entries + 2
	s.metadataBytes += metadata
	s.committedBytes += treeBytes
	if s.metadataOwned == nil {
		if err := os.Mkdir(s.metadata, 0700); err != nil {
			return fmt.Errorf("private gitlink metadata directory unavailable")
		}
		s.metadataOwned, err = os.Lstat(s.metadata)
		if err != nil {
			return fmt.Errorf("private gitlink metadata identity unavailable")
		}
	}
	s.count++
	gitDir := filepath.Join(s.metadata, strconv.Itoa(s.count))
	objectFormat := "sha1"
	if len(pin) == 64 {
		objectFormat = "sha256"
	}
	if _, err := s.git(64<<10, "-C", target, "init", "-q", "--object-format="+objectFormat, "--template="+s.hooks, "--separate-git-dir="+gitDir); err != nil {
		return fmt.Errorf("initialize private Git directory for %q: %w; %s", path, err, gitlinkRuntimeRemedy())
	}
	// Git writes an absolute marker on init. Preserve a reproducible checkout
	// snapshot by expressing the path within the owned runtime directory.
	marker, err := filepath.Rel(target, gitDir)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(target, ".git"), []byte("gitdir: "+filepath.ToSlash(marker)+"\n"), 0600); err != nil {
		return err
	}
	if _, err := s.git(64<<10, "-C", target, "-c", "fetch.unpackLimit=1", "-c", "transfer.unpackLimit=1", "fetch", "-q", "--depth=1", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head", "--no-auto-maintenance", "--", source, pin); err != nil {
		return fmt.Errorf("fetch local objects for sealed gitlink %q: %w; %s", path, err, gitlinkLocalObjectRemedy(path))
	}
	if _, err := s.git(64<<10, "-C", target, "checkout", "-q", "--detach", pin, "--"); err != nil {
		return fmt.Errorf("check out sealed gitlink %q: %w; %s", path, err, gitlinkRuntimeRemedy())
	}
	for _, child := range nested {
		if err := s.checkout(source, target, child.path, child.pin, within+"/"+child.path); err != nil {
			return err
		}
	}
	return nil
}

func (s *reviewGitlinkSetup) git(limit int64, args ...string) ([]byte, error) {
	command := conversionCommand(s.ctx, append([]string{"-c", "core.hooksPath=" + s.hooks}, args...)...)
	env := command.Env[:0]
	for _, variable := range command.Env {
		name, _, _ := strings.Cut(variable, "=")
		if !strings.HasPrefix(name, "GIT_") {
			env = append(env, variable)
		}
	}
	command.Env = append(env,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_ALLOW_PROTOCOL=file",
		"GIT_TERMINAL_PROMPT=0", "GIT_ATTR_NOSYSTEM=1", "GIT_OPTIONAL_LOCKS=0",
		"GIT_NO_REPLACE_OBJECTS=1", "GIT_GRAFT_FILE="+os.DevNull,
		// A missing object fails; nothing is fetched lazily from a promisor
		// remote into the source (batch review F1).
		"GIT_NO_LAZY_FETCH=1",
	)
	cmd := reviewSetupCommand(s.ctx, command)
	// Standard output is the data and standard error never mixes into it;
	// each is bounded, and a failure is reported by category, not by Git's
	// text (batch review round 6, gitlink-setup-capture).
	output := core.NewBoundedCapture(limit, s.cancel)
	diagnostics := core.NewBoundedCapture(64<<10, s.cancel)
	cmd.Stdout, cmd.Stderr = output, diagnostics
	runErr := engineEffects().Run(cmd)
	data, overflow := output.Result()
	_, diagOverflow := diagnostics.Result()
	overflow = overflow || diagOverflow
	terminationErr := killProcessGroup(cmd)
	s.captureOverflow = overflow
	s.terminationFailure = terminationErr != nil
	if runErr != nil || terminationErr != nil || overflow || s.ctx.Err() != nil {
		category := "exited with an error"
		// An overflow cancels the command itself, so it is named before the
		// cancellation it caused (batch review round 7, N6).
		switch {
		case overflow:
			category = "produced more output than allowed"
		case s.ctx.Err() != nil:
			category = "was cancelled or ran out of time"
		case terminationErr != nil:
			category = "left processes that could not be stopped"
		}
		var exit *exec.ExitError
		if errors.As(runErr, &exit) {
			category += fmt.Sprintf(" (exit %d)", exit.ExitCode())
		}
		return nil, fmt.Errorf("gitlink setup command %s", category)
	}
	return data, nil
}

// gitlinkStoreControls digests what in the private gitlink stores steers Git:
// each store's config, HEAD, commondir, info/, hooks/ and objects/info/. The
// worktree snapshot sees only the .git marker, and an adapter that rewrote a
// store's configuration (a filter, an fsmonitor, a hooks path) would have the
// engine's recursive verification run it outside containment (batch round 15,
// gitlinks N1). The separate administration inventory also covers objects and indexes.
func gitlinkStoreControls(metadata string) (map[string]string, error) {
	return gitlinkStoreControlsContext(context.Background(), metadata)
}
func gitlinkStoreControlsContext(parent context.Context, metadata string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(parent, gitlinkControlMaxDuration)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := map[string]string{}
	stores, err := readControlDir(ctx, metadata, gitlinkControlMaxEntries)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	budget := &gitlinkControlBudget{ctx: ctx, entries: gitlinkControlMaxEntries, bytes: gitlinkControlMaxBytes, deadline: engineEffects().Now().Add(gitlinkControlMaxDuration)}
	for _, store := range stores {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		base := filepath.Join(metadata, store.Name())
		if !store.IsDir() {
			out[store.Name()] = "not a directory: " + store.Type().String()
			continue
		}
		for _, name := range []string{"config", "HEAD", "commondir", "info", "hooks", filepath.Join("objects", "info")} {
			if err := digestControlTree(filepath.Join(base, name), filepath.ToSlash(filepath.Join(store.Name(), name)), out, budget, 0); err != nil {
				return nil, err
			}
		}
	}
	return out, ctx.Err()
}

// The control inventory is bounded as a whole: entries, depth and bytes read
// across every store (batch round 22, GL10-ControlInventory).
const (
	gitlinkControlMaxEntries = 4096
	gitlinkControlMaxDepth   = 16
	gitlinkControlMaxBytes   = 16 << 20
)

type gitlinkControlBudget struct {
	ctx            context.Context
	entries, bytes int64
	// deadline bounds the inventory's time: a store on a stalled
	// filesystem stops it rather than the dispatch (batch round 23,
	// GL11Inventory).
	deadline time.Time
}

// gitlinkControlMaxDuration bounds the time the control inventory takes.
const gitlinkControlMaxDuration = 30 * time.Second

// readControlDir reads at most limit entries of dir and fails past them,
// without listing the rest.
func readControlDir(ctx context.Context, dir string, limit int) ([]os.DirEntry, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, err := f.ReadDir(limit + 1)
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(entries) > limit {
		return nil, fmt.Errorf("%s holds more than %d entries", dir, limit)
	}
	return entries, nil
}

func digestControlTree(path, rel string, out map[string]string, budget *gitlinkControlBudget, depth int) error {
	if budget.ctx != nil && budget.ctx.Err() != nil {
		return budget.ctx.Err()
	}
	if depth > gitlinkControlMaxDepth {
		return fmt.Errorf("private gitlink store %s is nested deeper than %d", rel, gitlinkControlMaxDepth)
	}
	if budget.entries--; budget.entries < 0 {
		return fmt.Errorf("the private gitlink stores hold more than %d control entries", gitlinkControlMaxEntries)
	}
	if !budget.deadline.IsZero() && engineEffects().Now().After(budget.deadline) {
		return fmt.Errorf("the private gitlink stores' controls were not read within %s", gitlinkControlMaxDuration)
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	switch {
	case info.Mode().IsRegular():
		if info.Size() > 1<<20 {
			out[rel] = fmt.Sprintf("large:%d:%d", info.Size(), info.ModTime().UnixNano())
			return nil
		}
		raw, err := readControlFile(path, 1<<20)
		if err != nil {
			return err
		}
		// The bytes charged are the bytes read, not the size seen before
		// the read (batch round 23, GL11Inventory).
		if budget.bytes -= int64(len(raw)); budget.bytes < 0 {
			return fmt.Errorf("the private gitlink stores' control files exceed %d bytes", gitlinkControlMaxBytes)
		}
		sum := sha256.Sum256(raw)
		out[rel] = info.Mode().String() + ":" + hex.EncodeToString(sum[:])
	case info.IsDir():
		out[rel] = "dir"
		entries, err := readControlDir(budget.ctx, path, int(max(budget.entries, 0)))
		if err != nil {
			return fmt.Errorf("private gitlink store %s: %w", rel, err)
		}
		for _, e := range entries {
			if err := digestControlTree(filepath.Join(path, e.Name()), rel+"/"+e.Name(), out, budget, depth+1); err != nil {
				return err
			}
		}
	default:
		target, _ := os.Readlink(path)
		out[rel] = info.Mode().String() + ":" + target
	}
	return nil
}

// gitlinkLocalObjectRemedy says how to make a sealed pin readable: the
// dispatch never fetches, so the pinned commit, its tree and its nested pins
// must already be in the origin's own nested repository (batch round 26,
// GL14-Remedy).
// gitlinkRuntimeRemedy is the remedy of a failure after the pin's objects
// were found: the private store or the checkout could not be written in the
// dispatch's runtime directory (batch round 27, GL15-Remedy).
func gitlinkRuntimeRemedy() string {
	return "the pin's objects are present locally; the dispatch's runtime directory (under TMPDIR) could not take the private store or the checkout: free space or fix its permissions, then dispatch again"
}

// errGitlinkBlobSizeUnavailable is a tree record whose blob size Git could
// not give: the blob is not in the local repository.
var errGitlinkBlobSizeUnavailable = errors.New("sealed tree blob size unavailable")

func gitlinkLocalObjectRemedy(path string) string {
	// A path with a control character is never put inside the command: the
	// command would not be valid shell (batch round 30, G18F7).
	if strings.ContainsFunc(path, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return fmt.Sprintf("make the sealed pin present locally: in the origin, enter the gitlink at %s (it holds a control character: type the path by hand) and run `git fetch` (or check the pin out once) so the commit, its tree and its nested pins are in that repository, then dispatch again", strconv.Quote(path))
	}
	return fmt.Sprintf("make the sealed pin present locally: in the origin, `git -C %s fetch` (or check the pin out once) so the commit, its tree and its nested pins are in that repository, then dispatch again", gitlinkShellArg(path))
}

// gitlinkShellArg quotes a path as one POSIX shell word, so a copied command
// means what it shows whatever the path holds; a control character is shown
// escaped, since a terminal would act on it (batch round 28, GL16-N8).
func gitlinkShellArg(path string) string {
	for _, r := range path {
		if r < 0x20 || r == 0x7f {
			return strconv.Quote(path) + " (holds a control character: type the path by hand)"
		}
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// reviewGitlinkStoreEntries is the most entries one private store holds:
// Git's own files and directories around a single pack, which the fetch
// keeps (unpackLimit 1) instead of one file per object.
const reviewGitlinkStoreEntries = 96

// readControlFile reads one control file; tests replace it to make a file
// grow between its stat and its read (batch round 27, GL15-InventoryFixture).
var readControlFile = readBoundedRegular
