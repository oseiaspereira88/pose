package pose

// The trusted-process backend bounds engine capture, not the adapter's address
// space or filesystem. Capabilities describe enforcement, never configuration.
import (
	"bytes"

	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"

	"strings"

	"unicode/utf8"
)

const ReviewNotesMaxBytes = 16 << 10

// ReadReviewAdapterFile refuses links/special files before opening; the platform
// opener also uses nonblocking/no-follow semantics where available.
func ReadReviewAdapterFile(path string, limit int64) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || before.Size() > limit {
		return nil, fmt.Errorf("adapter file must be regular, non-symlink and at most %d bytes", limit)
	}
	f, err := openReviewAdapterFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	after, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !after.Mode().IsRegular() || !os.SameFile(before, after) {
		return nil, fmt.Errorf("adapter file changed identity")
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("adapter file exceeds %d bytes", limit)
	}
	last, err := os.Lstat(path)
	if err != nil || !os.SameFile(after, last) || last.Size() != int64(len(raw)) {
		return nil, fmt.Errorf("adapter file changed while reading")
	}
	return raw, nil
}

func readReviewAdapterOutput(root *os.Root, limit int64) ([]byte, error) {
	return readReviewRootFile(root, "output.txt", limit)
}
func readReviewRootFile(root *os.Root, path string, limit int64) ([]byte, error) {
	before, err := root.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || before.Size() > limit {
		return nil, fmt.Errorf("unsafe or oversized output file")
	}
	f, err := openReviewRootFile(root, path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	after, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !after.Mode().IsRegular() || !os.SameFile(before, after) {
		return nil, fmt.Errorf("output identity changed")
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("output exceeds byte budget")
	}
	last, err := root.Lstat(path)
	if err != nil || !os.SameFile(last, after) || last.Size() != int64(len(raw)) {
		return nil, fmt.Errorf("output changed while reading")
	}
	return raw, nil
}

func validateReviewNotes(notes string) error {
	return validateReviewNotesWithin(notes, ReviewNotesMaxBytes)
}

// ReviewConvergenceRuleMaxBytes bounds the convergence rule the policy puts
// before the caller's notes. It has its own allowance, so notes accepted at
// the --note-file boundary are never refused for the rule's size (batch
// round 14, convergence F6).
const ReviewConvergenceRuleMaxBytes = 4 << 10

// validateDispatchNotes bounds what a dispatch carries: the caller's notes
// and, when the policy states one, the convergence rule before them.
func validateDispatchNotes(notes string) error {
	return validateReviewNotesWithin(notes, ReviewNotesMaxBytes+ReviewConvergenceRuleMaxBytes+1)
}

func validateReviewNotesWithin(notes string, limit int) error {
	if len(notes) > limit || !utf8.ValidString(notes) || strings.ContainsRune(notes, 0) {
		return fmt.Errorf("review notes must be valid UTF-8, without NUL, at most %d bytes", limit)
	}
	return nil
}

// reviewCleanupOwnership holds descriptors opened before the adapter starts.
// Git's recursive worktree-remove command takes a path, so it cannot safely
// delete after a hostile rename. Workspace and exact registration are instead
// removed independently through confined roots. No global prune is performed.
type reviewCleanupOwnership struct {
	removed bool
	// releaseLock releases the run's runtime lock: the cleanup holds it
	// until the worktree's registration is gone, so no collector moves the
	// checkout during the teardown, and releases it before the runtime's
	// own contents, the lock file among them, are removed (batch round 34,
	// reclaims C3).
	releaseLock      func()
	runtime          *os.Root
	registry         *os.Root
	registration     string
	registrationInfo os.FileInfo
	backlink         string
	// inventoryBytes bounds the bytes the worktree's cleanup may remove: the
	// checked-out commit's tree plus the snapshot margin, read from the
	// coordinator repository when the worktree is registered (spec
	// pose-git-snapshot-budget-scales-with-the-tree).
	inventoryBytes       int64
	gitlinkMetadata      os.FileInfo
	gitlinkMetadataBytes int64
	// committedBytes and committedEntries are the exact size and entry count
	// of the checked-out tree, known only when its listing was read; a
	// gitlink is never added to a tree of unknown size (batch review F2, F4).
	committedBytes   int64
	committedEntries int64
	committedKnown   bool
}

func captureReviewCleanupOwnership(projectRoot string, runtime *os.Root, worktree string, marker []byte) (*reviewCleanupOwnership, error) {
	raw, err := snapshotGit(projectRoot, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	parent := filepath.Join(strings.TrimSpace(string(raw)), "worktrees")
	path := strings.TrimSpace(strings.TrimPrefix(string(marker), "gitdir: "))
	if !strings.HasPrefix(string(marker), "gitdir: ") || !filepath.IsAbs(path) || filepath.Dir(path) != parent {
		return nil, fmt.Errorf("unexpected worktree registration")
	}
	registry, err := os.OpenRoot(parent)
	if err != nil {
		return nil, err
	}
	name := filepath.Base(path)
	info, err := registry.Lstat(name)
	if err != nil || !info.IsDir() {
		registry.Close()
		return nil, fmt.Errorf("worktree registration unavailable")
	}
	o := &reviewCleanupOwnership{runtime: runtime, registry: registry, registration: name, registrationInfo: info, backlink: filepath.Join(worktree, ".git"), inventoryBytes: gitSnapshotMarginBytes}
	if head, err := registry.ReadFile(filepath.Join(name, "HEAD")); err == nil {
		if commit := strings.TrimSpace(string(head)); !strings.HasPrefix(commit, "ref:") && commit != "" {
			if listing, err := listCommittedTree(projectRoot, commit); err == nil {
				o.committedBytes = gitCommittedTreeBytes(listing)
				o.committedEntries, _ = gitTreeInventory(listing)
				o.committedKnown = true
				o.inventoryBytes = gitSnapshotBudget(o.committedBytes)
			}
		}
	}
	child, err := registry.OpenRoot(name)
	if err != nil {
		registry.Close()
		return nil, err
	}
	backlink, err := readReviewRootFile(child, "gitdir", 4096)
	child.Close()
	if err != nil || strings.TrimSpace(string(backlink)) != o.backlink {
		registry.Close()
		return nil, fmt.Errorf("worktree registration backlink differs")
	}
	return o, nil
}

func cleanupReviewResources(tmp string, owned os.FileInfo, worktree string, worktreeOwned os.FileInfo, gitMarker []byte, ownership ...*reviewCleanupOwnership) error {
	var o *reviewCleanupOwnership
	if len(ownership) > 0 {
		o = ownership[0]
	}
	current, err := os.Lstat(tmp)
	if errors.Is(err, os.ErrNotExist) {
		if (o != nil && !o.removed) || (o == nil && worktreeOwned != nil) {
			return fmt.Errorf("runtime path disappeared without confirmed cleanup; resources may remain")
		}
		return nil
	}
	if err != nil || !current.IsDir() || !os.SameFile(owned, current) {
		return fmt.Errorf("cleanup refused: runtime directory identity changed")
	}

	var root *os.Root
	if o != nil {
		root = o.runtime
	} else {
		root, err = os.OpenRoot(tmp)
		if err != nil {
			return fmt.Errorf("runtime cleanup root unavailable")
		}
		defer root.Close()
	}
	stat, err := root.Stat(".")
	if err != nil || !os.SameFile(owned, stat) {
		return fmt.Errorf("runtime cleanup root identity changed")
	}
	if worktreeOwned != nil {
		info, err := root.Lstat("worktree")
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("worktree cleanup unavailable")
		}
		if err == nil {
			marker, e := readReviewRootFile(root, "worktree/.git", 4096)
			if e != nil || !info.IsDir() || !os.SameFile(worktreeOwned, info) || !bytes.Equal(marker, gitMarker) {
				return fmt.Errorf("cleanup refused: worktree identity changed")
			}
		}
		if o == nil || o.registry == nil {
			return fmt.Errorf("cleanup registration ownership unavailable; resources retained")
		}
		info, e := o.registry.Lstat(o.registration)
		if e != nil || !info.IsDir() || !os.SameFile(info, o.registrationInfo) {
			return fmt.Errorf("cleanup registration identity changed")
		}
		registration, e := o.registry.OpenRoot(o.registration)
		if e != nil {
			return fmt.Errorf("cleanup registration unavailable")
		}
		defer registration.Close()
		info, e = registration.Stat(".")
		if e != nil || !os.SameFile(info, o.registrationInfo) {
			return fmt.Errorf("cleanup registration identity changed")
		}
		backlink, e := readReviewRootFile(registration, "gitdir", 4096)
		if e != nil || strings.TrimSpace(string(backlink)) != o.backlink {
			return fmt.Errorf("cleanup registration backlink changed")
		}
		for _, lock := range []string{"locked", "index.lock", "HEAD.lock"} {
			if _, e := registration.Lstat(lock); !errors.Is(e, os.ErrNotExist) {
				return fmt.Errorf("worktree registration has a live or unknown lock; resources retained")
			}
		}
		if err == nil {
			tree, e := root.OpenRoot("worktree")
			if e != nil {
				return fmt.Errorf("worktree cleanup root unavailable")
			}
			info, e := tree.Stat(".")
			if e != nil || !os.SameFile(info, worktreeOwned) {
				tree.Close()
				return fmt.Errorf("worktree cleanup identity changed")
			}
			limit := gitSnapshotMarginBytes
			if o.inventoryBytes > limit {
				limit = o.inventoryBytes
			}
			e = removeReviewOwnedContents(tree, reviewCleanupMaxEntries, limit)
			tree.Close()
			if e != nil {
				return e
			}
			if e := root.Remove("worktree"); e != nil && !errors.Is(e, os.ErrNotExist) {
				return fmt.Errorf("worktree cleanup incomplete")
			}
		}
		if e := removeReviewOwnedContents(registration, 1024, 256<<20); e != nil {
			return e
		}
		registration.Close()
		if e := o.registry.Remove(o.registration); e != nil && !errors.Is(e, os.ErrNotExist) {
			return fmt.Errorf("worktree registration cleanup incomplete")
		}
	} else if _, e := root.Lstat("worktree"); !errors.Is(e, os.ErrNotExist) {
		return fmt.Errorf("partial worktree setup has no verified ownership; resources retained")
	}
	// The runtime lock is held through the whole teardown where a locked
	// file can be unlinked: released before the gitlink and Go cleanup, a
	// collector could take the runtime for ended and move it, failing the
	// final check (batch round 35, reclaims J2). Windows cannot remove the
	// locked file, so there it is released here, as before.
	releaseAtEnd := runtime.GOOS != "windows"
	if o != nil && o.releaseLock != nil && !releaseAtEnd {
		// Before the runtime lock goes, the collectors of its directory are
		// held off until the runtime is removed: none moves it while the
		// teardown still works in it (batch round 36, reclaims K8).
		unlockCollectors, err := holdCollectorLock(filepath.Dir(tmp))
		if err != nil {
			return fmt.Errorf("the collectors cannot be held off during cleanup; runtime resources retained: %v", err)
		}
		defer unlockCollectors()
		o.releaseLock()
	}
	if o != nil && o.releaseLock != nil && releaseAtEnd {
		defer o.releaseLock()
	}
	if o != nil && o.gitlinkMetadata != nil {
		if err := removeReviewGitlinkMetadata(root, o.gitlinkMetadata, o.gitlinkMetadataBytes); err != nil {
			return err
		}
	}
	if err := removeReviewGoBuildLeftovers(root); err != nil {
		return err
	}
	if err := removeReviewOwnedContents(root, reviewRuntimeMaxEntries, 128<<20); err != nil {
		return err
	}
	current, err = os.Lstat(tmp)
	if err != nil || !os.SameFile(owned, current) {
		return fmt.Errorf("runtime path changed during cleanup; replacement retained")
	}
	if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("runtime directory cleanup incomplete")
	}
	if o != nil {
		o.removed = true
	}
	return nil
}

// Private gitlink stores are charged separately from the adapter's runtime
// output. Both the opened directory and the removal target must be the
// directory setup created inside the operation root.
func removeReviewGitlinkMetadata(root *os.Root, owned os.FileInfo, limit int64) error {
	dir, err := root.OpenRoot(reviewGitlinkMetadataDir)
	if err != nil {
		return fmt.Errorf("private gitlink metadata cleanup unavailable")
	}
	defer dir.Close()
	info, err := dir.Stat(".")
	if err != nil || !os.SameFile(owned, info) {
		return fmt.Errorf("private gitlink metadata identity changed")
	}
	if err := removeReviewOwnedContents(dir, reviewCleanupMaxEntries, limit); err != nil {
		return err
	}
	info, err = root.Lstat(reviewGitlinkMetadataDir)
	if err != nil || !os.SameFile(owned, info) {
		return fmt.Errorf("private gitlink metadata identity changed")
	}
	dir.Close()
	if err := root.Remove(reviewGitlinkMetadataDir); err != nil {
		return fmt.Errorf("private gitlink metadata cleanup incomplete")
	}
	return nil
}

// reviewGoBuildDir names the temporary build directory the Go toolchain
// creates under the TMPDIR the engine gives a review run.
var reviewGoBuildDir = regexp.MustCompile(`^go-build[0-9]+$`)

// reviewGoBuildBeforeOpen runs after a go-build name is listed and before it
// is opened, reviewGoBuildAfterContents after the directory is emptied and
// before its name is checked again, and reviewGoBuildBeforeRemove between that
// check and the removal; tests use them to change the name there.
var (
	reviewGoBuildBeforeOpen    = func(string) {}
	reviewGoBuildAfterContents = func(string) {}
	reviewGoBuildBeforeRemove  = func(string) {}
)

// removeReviewGoBuildLeftovers removes the Go build directories a reviewer's
// interrupted `go test` or `go build` left at the top of the run's runtime
// directory, each under its own bounded inventory, before the runtime's own
// inventory, which a single test binary can exceed (spec
// pose-review-cleanup-removes-go-build-leftovers). Only a real directory is
// removed; the platform implementation opens it without blocking and only as
// a directory, so a link, a FIFO or any other entry stays for the runtime
// inventory to judge.
func removeReviewGoBuildLeftovers(root *os.Root) error {
	// The top level is read in bounded batches and each go-build directory
	// is removed as it is read, so nothing accumulates; only the other
	// entries, which the runtime inventory will judge, count against its
	// bound (review rounds 5 and 6, N6 and N10).
	dir, err := root.Open(".")
	if err != nil {
		return fmt.Errorf("runtime cleanup inventory incomplete; resources retained")
	}
	defer dir.Close()
	others := 0
	for {
		batch, err := dir.Readdirnames(256)
		for _, name := range batch {
			if !reviewGoBuildDir.MatchString(name) {
				others++
				if others > reviewRuntimeMaxEntries {
					return fmt.Errorf("runtime cleanup inventory incomplete; resources retained")
				}
				continue
			}
			if err := removeReviewGoBuildDir(root, name); err != nil {
				return err
			}
		}
		if len(batch) == 0 {
			if err == nil || errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("runtime cleanup inventory incomplete; resources retained")
		}
	}
}

// reviewRuntimeMaxEntries is the runtime inventory's own entry bound.
const reviewRuntimeMaxEntries = 4096

// reviewCleanupMaxEntries and reviewCleanupMaxDepth bound what a worktree or
// private store cleanup removes.
const (
	reviewCleanupMaxEntries = 100000
	reviewCleanupMaxDepth   = 128
)

func removeReviewOwnedContents(root *os.Root, maxFiles int, maxBytes int64) error {
	paths := []string{}
	var total int64
	err := fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == "." {
			return nil
		}
		if len(paths) >= maxFiles || strings.Count(path, "/") > reviewCleanupMaxDepth {
			return fmt.Errorf("cleanup inventory exceeds coverage")
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			total += info.Size()
			if total > maxBytes {
				return fmt.Errorf("cleanup inventory exceeds bytes")
			}
		}
		paths = append(paths, path)
		return nil
	})
	if err != nil {
		return fmt.Errorf("runtime cleanup inventory incomplete; resources retained")
	}
	for i := len(paths) - 1; i >= 0; i-- {
		if err := root.Remove(paths[i]); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("runtime cleanup incomplete; resources retained")
		}
	}
	return nil
}

func reviewSafetyConflict(run ReviewRun) string {
	if run.Safety == nil {
		return ""
	} // Historical runs have no invented observations.
	if run.Safety.SchemaVersion != 1 || (run.Status == ReviewRunCompleted && !run.Safety.CaptureComplete) {
		return "adapter capture incomplete"
	}
	if run.Safety.Operation.Outcome != OutcomeCompleted {
		return "adapter cleanup incomplete"
	}
	return ""
}

func existingReviewDispatchResult(run ReviewRun) (ReviewRun, error) {
	if run.Safety != nil && run.Safety.Operation.Outcome != OutcomeCompleted {
		return run, fmt.Errorf("existing dispatch has incomplete cleanup; no new adapter was started")
	}
	return run, nil
}
