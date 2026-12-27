package pose

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The bytes a snapshot reads are bounded by the committed tree it compares
// against plus a margin, never less than the margin alone and never more than
// the ceiling: a fixed bound stopped every closeout once a repository's
// committed tree outgrew it (spec pose-git-snapshot-budget-scales-with-the-tree).
var (
	gitSnapshotMarginBytes  int64 = 256 << 20
	gitSnapshotCeilingBytes int64 = 4 << 30
)

func gitSnapshotBudget(committedBytes int64) int64 {
	if committedBytes < 0 {
		committedBytes = 0
	}
	if committedBytes > gitSnapshotCeilingBytes-gitSnapshotMarginBytes {
		return gitSnapshotCeilingBytes
	}
	return committedBytes + gitSnapshotMarginBytes
}

// A committed tree listing is read through a bounded buffer under a
// deadline: 100,000 entries of ordinary paths fit well inside it, and a
// listing past it fails closed before it is retained (review N2).
var (
	gitTreeListingMaxBytes int64 = 64 << 20
	gitTreeListingTimeout        = 2 * time.Minute
)

// listCommittedTree returns `ls-tree -r -l -z commit` of root, bounded.
func listCommittedTree(root, commit string) ([]byte, error) {
	return listCommittedTreeContext(context.Background(), root, commit)
}

func listCommittedTreeContext(ctx context.Context, root, commit string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTreeListingTimeout)
	defer cancel()
	return runGovernanceGitCommandContext(ctx, NativeFiles(), root, []string{"ls-tree", "-r", "-l", "-z", commit}, gitTreeListingMaxBytes)
}

// gitCommittedTreeBytes sums the blob sizes of an `ls-tree -r -l -z` listing.
func gitCommittedTreeBytes(listing []byte) int64 {
	var total int64
	for _, record := range bytes.Split(listing, []byte{0}) {
		i := bytes.IndexByte(record, '\t')
		if i < 0 {
			continue
		}
		fields := strings.Fields(string(record[:i]))
		if len(fields) == 4 {
			if size, err := strconv.ParseInt(fields[3], 10, 64); err == nil && size > 0 {
				total += size
			}
		}
	}
	return total
}

// Snapshot disk, including ignored files. Git status alone cannot witness
// creation of an ignored output. WalkDir never follows a directory symlink.
func dispatchDiskSnapshot(root string, committedGitlinks ...int64) (map[string]string, error) {
	return dispatchDiskSnapshotContext(context.Background(), root, committedGitlinks...)
}

func dispatchDiskSnapshotContext(ctx context.Context, root string, committedGitlinks ...int64) (map[string]string, error) {
	entries := map[string]string{}
	var total int64
	committed := int64(0)
	if listing, err := listCommittedTreeContext(ctx, root, "HEAD"); err == nil {
		committed = gitCommittedTreeBytes(listing)
	}
	for _, size := range committedGitlinks {
		committed += size
	}
	budget := gitSnapshotBudget(committed)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if rel == ".git" {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		// The per-root authority lock is runtime coordination state, not a
		// project input. Ignore only the exact regular file: a linked or special
		// replacement remains visible to the snapshot and fails closed.
		if filepath.ToSlash(rel) == InstanceRel(root, "transfers/.authority-transfer.lock") && info.Mode().IsRegular() {
			return nil
		}
		if len(entries) >= 100000 {
			return fmt.Errorf("disk snapshot exceeds 100000 entries")
		}
		hash := sha256.New()
		fmt.Fprintf(hash, "%s\x00", info.Mode().String())
		switch {
		case info.Mode().IsRegular():
			file, err := os.Open(path)
			if err != nil {
				return err
			}
			n, readErr := io.Copy(hash, io.LimitReader(file, budget-total+1))
			closeErr := file.Close()
			total += n
			if readErr != nil {
				return readErr
			}
			if closeErr != nil {
				return closeErr
			}
			if total > budget {
				return fmt.Errorf("disk snapshot exceeds its budget of %d bytes", budget)
			}
		case info.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			hash.Write([]byte(target))
		case info.IsDir():
		default:
			return fmt.Errorf("unsupported file type at %q", rel)
		}
		entries[filepath.ToSlash(rel)] = hex.EncodeToString(hash.Sum(nil))
		return nil
	})
	if err != nil {
		return nil, &GitSnapshotError{"disk snapshot", err}
	}
	return entries, nil
}

// GitSnapshotError means a repository observation was unavailable, not clean.
type GitSnapshotError struct {
	Operation string
	Cause     error
}

func (e *GitSnapshotError) Error() string {
	return fmt.Sprintf("pose: Git snapshot unavailable (%s): %v", e.Operation, e.Cause)
}
func (e *GitSnapshotError) Unwrap() error { return e.Cause }

func snapshotGit(root string, args ...string) ([]byte, error) {
	return snapshotGitContext(context.Background(), root, args...)
}

// snapshotGitContext is snapshotGit on the caller's clock: the dispatch
// setup passes its own, so a Git read still running when it ends is
// stopped (batch round 27, GL15-SetupClock).
func snapshotGitContext(ctx context.Context, root string, args ...string) ([]byte, error) {
	cmd := gitCommandContext(ctx, append([]string{"-C", root}, args...)...)
	// Asking about the worktree writes nothing under .git: without this `git status` refreshes
	// and rewrites the index, which a governed read view that watches .git reads as an input that
	// changed during the operation (spec pose-git-status-leaves-the-git-directory-alone).
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	if err != nil {
		return nil, &GitSnapshotError{Operation: strings.Join(args, " "), Cause: err}
	}
	return out, nil
}

// gitChangedPaths uses the NUL protocol; porcelain's quoted display is not a path.
func gitChangedPaths(root string) ([]string, error) {
	return gitChangedPathsContext(context.Background(), root)
}

func gitChangedPathsContext(ctx context.Context, root string) ([]string, error) {
	out, err := snapshotGitContext(ctx, root, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return nil, err
	}
	entries, err := parseGitStatusEntries(out)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(entries)*2)
	for _, entry := range entries {
		if untrackedAuthorityTransferLock(root, entry) {
			continue
		}
		paths = append(paths, entry.Path)
		if entry.OrigPath != "" {
			paths = append(paths, entry.OrigPath)
		}
	}
	sort.Strings(paths)
	return paths, nil
}

// untrackedAuthorityTransferLock is the lock at the active layout's own path,
// never the other layout's spelling of it (batch review F8).
func untrackedAuthorityTransferLock(root string, entry GitStatusEntry) bool {
	return entry.XY == "??" && entry.Path == InstanceRel(root, "transfers/.authority-transfer.lock")
}

func parseGitChangedPaths(out []byte) ([]string, error) {
	entries, err := parseGitStatusEntries(out)
	if err != nil {
		return nil, err
	}
	paths := []string{}
	for _, entry := range entries {
		paths = append(paths, entry.Path)
		if entry.OrigPath != "" {
			paths = append(paths, entry.OrigPath)
		}
	}
	sort.Strings(paths)
	return paths, nil
}

// gitMaterializedChanges checks the committed tree against disk independently
// of index flags. No refresh/update-index mutation is needed to see hidden edits.
func gitMaterializedChanges(root, commit string) ([]string, error) {
	return gitMaterializedChangesFor(root, commit, nil)
}
func gitMaterializedChangesFor(root, commit string, matters func(string) bool) ([]string, error) {
	return gitMaterializedChangesForIn(NativeFiles(), root, commit, matters, "")
}

func gitMaterializedChangesForIn(files Files, root, commit string, matters func(string) bool, producer string) ([]string, error) {
	return gitMaterializedChangesForInContext(context.Background(), files, root, commit, matters, producer)
}

func gitMaterializedChangesForInContext(ctx context.Context, files Files, root, commit string, matters func(string) bool, producer string) ([]string, error) {
	files = FilesOrNative(files)
	if producer != "" {
		producer = governanceProducerFromFiles(files, producer)
	}
	runGit := func(root string, args ...string) ([]byte, error) {
		if len(args) == 5 && args[0] == "ls-tree" {
			return listCommittedTreeContext(ctx, root, args[4])
		}
		return snapshotGitContext(ctx, root, args...)
	}
	worktreeIdentity := func(root string) (string, error) { return dispatchWorktreeIdentityContext(ctx, root) }
	if producer != "" {
		runGit = func(root string, args ...string) ([]byte, error) {
			if len(args) == 5 && args[0] == "ls-tree" {
				// The governed listing keeps its read-view provenance under the
				// listing's own bound and deadline (review N4).
				ctx, cancel := context.WithTimeout(ctx, gitTreeListingTimeout)
				defer cancel()
				return CaptureGovernanceGitContextIn(files, ctx, root, producer, gitTreeListingMaxBytes, args...)
			}
			return captureGovernanceGit(files, root, producer, args...)
		}
		worktreeIdentity = func(root string) (string, error) {
			return dispatchWorktreeIdentityGoverned(files, root, producer)
		}
	}
	var err error
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, &GitSnapshotError{"root", err}
	}
	if _, err := worktreeIdentity(root); err != nil {
		return nil, err
	}
	out, err := runGit(root, "ls-tree", "-r", "-l", "-z", commit)
	if err != nil {
		return nil, err
	}
	var conversion conversionTree
	if bytes.Contains(out, []byte(".gitattributes\x00")) {
		conversion, err = newConversionTree(ctx, root)
		if err != nil {
			return nil, &GitSnapshotError{"conversion tree", err}
		}
		defer conversion.close()
		if err := conversion.loadAttributes(ctx, commit, out); err != nil {
			return nil, &GitSnapshotError{"committed attributes", err}
		}
	}
	budget := gitSnapshotBudget(gitCommittedTreeBytes(out))
	var changed []string
	var total int64
	count := 0
	for _, record := range bytes.Split(out, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		count++
		if count > 100000 {
			return nil, &GitSnapshotError{"tree snapshot", fmt.Errorf("exceeds 100000 entries")}
		}
		i := bytes.IndexByte(record, '\t')
		if i < 0 {
			return nil, &GitSnapshotError{"tree protocol", fmt.Errorf("missing path")}
		}
		fields := strings.Fields(string(record[:i]))
		if len(fields) != 4 {
			return nil, &GitSnapshotError{"tree protocol", fmt.Errorf("invalid entry")}
		}
		fields = fields[:3]
		path := string(record[i+1:])
		if fields[0] == "160000" && matters != nil && !matters(path) {
			continue
		}
		full := filepath.Join(root, filepath.FromSlash(path))
		// Lstat every parent: a link in a parent must never read outside root.
		unsafe := false
		for parent := filepath.Dir(full); parent != root; parent = filepath.Dir(parent) {
			if parent == filepath.Dir(parent) {
				return nil, &GitSnapshotError{"path", fmt.Errorf("path outside worktree: %q", path)}
			}
			var info os.FileInfo
			var e error
			if producer != "" {
				info, e = files.Lstat(parent)
			} else {
				info, e = os.Lstat(parent)
			}
			if e != nil || !info.IsDir() {
				unsafe = true
				break
			}
		}
		if unsafe {
			changed = append(changed, path)
			continue
		}
		var info os.FileInfo
		var e error
		// A Git path is physical. In a layout-2 tree the barrier files are
		// the tracked paths spelled in layout 1, which Files would send to
		// their layout-2 directories: they are read where they are (spec
		// pose-instance-layout-switch R9).
		if producer != "" && !isLayoutMarkerPath(path) {
			info, e = files.Lstat(full)
		} else {
			info, e = os.Lstat(full)
		}
		if os.IsNotExist(e) {
			changed = append(changed, path)
			continue
		}
		if e != nil {
			return nil, &GitSnapshotError{"lstat " + path, e}
		}
		if fields[0] == "160000" {
			if !info.IsDir() {
				changed = append(changed, path)
				continue
			}
			if _, err := worktreeIdentity(full); err != nil {
				return nil, err
			}
			head, e := runGit(full, "rev-parse", "--verify", "HEAD")
			if e != nil {
				return nil, e
			}
			var dirty []string
			if producer != "" {
				dirty, e = gitChangedPathsGovernedIn(files, full, producer)
			} else {
				dirty, e = gitChangedPathsContext(ctx, full)
			}
			if e != nil {
				return nil, e
			}
			if strings.TrimSpace(string(head)) != fields[2] || len(dirty) != 0 {
				changed = append(changed, path)
			} else {
				var nested []string
				if producer != "" {
					nested, err = gitMaterializedChangesForInContext(ctx, files, full, fields[2], matters, producer)
				} else {
					nested, err = gitMaterializedChangesForInContext(ctx, NativeFiles(), full, fields[2], nil, "")
				}
				if err != nil {
					return nil, err
				}
				if len(nested) != 0 {
					changed = append(changed, path)
				}
			}
			continue
		}
		var raw []byte
		if fields[0] == "120000" {
			if info.Mode()&os.ModeSymlink == 0 {
				changed = append(changed, path)
				continue
			}
			var target string
			target, e = os.Readlink(full)
			raw = []byte(target)
		} else {
			if !info.Mode().IsRegular() {
				changed = append(changed, path)
				continue
			}
			// Verify executable materialization even when index flags hide it.
			// Windows does not materialize POSIX executable bits.
			if runtime.GOOS != "windows" && (info.Mode().Perm()&0111 != 0) != (fields[0] == "100755") {
				changed = append(changed, path)
			}
			if info.Size() > budget-total {
				return nil, &GitSnapshotError{"read " + path, fmt.Errorf("snapshot exceeds its budget of %d bytes", budget)}
			}
			var file *os.File
			file, e = os.Open(full)
			if e == nil {
				raw, e = io.ReadAll(io.LimitReader(file, budget-total+1))
				closeErr := file.Close()
				if e == nil {
					e = closeErr
				}
				total += int64(len(raw))
				if total > budget {
					return nil, &GitSnapshotError{"read " + path, fmt.Errorf("snapshot exceeds its budget of %d bytes", budget)}
				}
			}
		}
		if e != nil {
			return nil, &GitSnapshotError{"read " + path, e}
		}
		if fields[0] == "120000" {
			cmd := gitCommandContext(ctx, "-C", root, "hash-object", "--stdin", "--no-filters")
			cmd.Stdin = bytes.NewReader(raw)
			hash, e := cmd.Output()
			if e != nil {
				return nil, &GitSnapshotError{"hash " + path, e}
			}
			if strings.TrimSpace(string(hash)) != fields[2] {
				changed = append(changed, path)
			}
			continue
		}
		same, e := conversion.matches(ctx, path, fields[2], raw)
		if e != nil {
			return nil, &GitSnapshotError{"materialize " + path, e}
		}
		if !same {
			changed = append(changed, path)
		}
	}
	sort.Strings(changed)
	return changed, nil
}

// Without committed attributes no conversion is possible under this policy.
func (t conversionTree) matches(ctx context.Context, path, blob string, raw []byte) (bool, error) {
	if t.dir == "" {
		format := "sha1"
		if len(blob) == 64 {
			format = "sha256"
		}
		return gitBlobID(format, raw) == blob, nil
	}
	return streamEquals(t.command(ctx, "cat-file", "--filters", "--path="+path, blob), raw)
}

// streamEquals runs cmd and reports whether its standard output is exactly
// want, reading at most len(want)+1 bytes; a mismatch stops the command by
// closing its output. A command that fails on its own — a conversion error,
// even after output that already differed — is a typed snapshot failure
// with its bounded stderr, not an inequality (batch round 26,
// Autocrlf11StreamError).
func streamEquals(cmd *exec.Cmd, want []byte) (bool, error) {
	stderr := &headBuffer{limit: 4 << 10}
	cmd.Stderr = stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return false, err
	}
	// A descendant that inherits stdout or stderr must not hold the wait
	// past the command's own end: the pipes are closed after the grace
	// (batch round 28, Autocrlf13PipeJoin).
	cmd.WaitDelay = materializedMismatchGrace
	if err := cmd.Start(); err != nil {
		return false, err
	}
	// A conversion that stalls, before or during its output, is killed at
	// its deadline, and its output closed, so a read blocked on a
	// descendant that inherited the descriptor ends too (batch round 27,
	// N12Clock; round 28, Autocrlf13PipeJoin).
	stalled := time.AfterFunc(materializedConversionTimeout, func() {
		_ = cmd.Process.Kill()
		_ = out.Close()
	})
	defer stalled.Stop()
	// The conversion's own stderr is external text: it is not carried into
	// an error a run may persist; its exit and size are (batch round 27,
	// N12UnsafeDiagnostic).
	failed := func(err error) error {
		detail := ""
		if n := stderr.total; n > 0 {
			detail = fmt.Sprintf(" (the conversion wrote %d bytes to stderr, not kept)", n)
		}
		return &GitSnapshotError{Operation: "materialized-bytes", Cause: fmt.Errorf("%w%s", err, detail)}
	}
	buf := make([]byte, 32<<10)
	off, same := 0, true
	for {
		// Never more than one byte past what is wanted (batch round 26,
		// Autocrlf11ReadLimit).
		n, rerr := out.Read(buf[:min(len(buf), len(want)-off+1)])
		if n > 0 {
			if off+n > len(want) || !bytes.Equal(buf[:n], want[off:off+n]) {
				same = false
				break
			}
			off += n
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return false, failed(rerr)
		}
	}
	if !same {
		// Closing the output ends a command still writing with a broken
		// pipe, which is this stop and no failure; any other exit is the
		// command's own.
		_ = out.Close()
		// A conversion that no longer writes its output is not stopped by
		// the closed pipe: its end is awaited for a bounded time, then it
		// is killed and the mismatch stands (batch round 27,
		// N12WaitAfterMismatch).
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		var err error
		select {
		case err = <-done:
		case <-time.After(materializedMismatchGrace):
			// Killed after the grace; a command that had already ended keeps
			// its own exit, so a genuine failure is not discarded (batch
			// round 28, Autocrlf13PipeJoin). The wait is bounded by
			// WaitDelay even when a descendant holds a pipe.
			if kerr := cmd.Process.Kill(); errors.Is(kerr, os.ErrProcessDone) {
				err = <-done
			} else {
				<-done
				err = nil
			}
		}
		// An exit 141 is the closed pipe only when the command explained
		// nothing on stderr: one that wrote a reason failed on its own
		// (batch round 28, Autocrlf13Exit141).
		if err != nil && !stoppedByClosedOutput(err) && !errors.Is(err, exec.ErrWaitDelay) || explicitExit141(err, stderr.total) {
			return false, failed(err)
		}
		return false, nil
	}
	if err := cmd.Wait(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return false, failed(err)
	}
	return off == len(want), nil
}

// materializedMismatchGrace is how long a conversion found to differ has to
// end after its output is closed.
var materializedMismatchGrace = 5 * time.Second

// materializedConversionTimeout bounds one conversion's whole run.
var materializedConversionTimeout = gitTreeListingTimeout

// stoppedByClosedOutput reports whether a command ended because its output
// was closed: killed by SIGPIPE, or exiting with the shell's 141 for it.
func stoppedByClosedOutput(err error) bool {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false
	}
	if exit.ExitCode() == 141 {
		return true
	}
	ws, ok := exit.Sys().(interface{ Signal() syscall.Signal })
	return ok && exit.ExitCode() == -1 && ws.Signal() == syscall.SIGPIPE
}

// explicitExit141 reports an exit status 141 that came with stderr: the
// command's own failure, never the stop a closed output causes.
func explicitExit141(err error, stderrBytes int64) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 141 && stderrBytes > 0
}

// headBuffer keeps the first limit bytes written to it and accepts the rest.
type headBuffer struct {
	buf   bytes.Buffer
	limit int
	// total counts every byte written, kept or not (batch round 28,
	// Autocrlf13StderrCount).
	total int64
}

func (h *headBuffer) Write(p []byte) (int, error) {
	h.total += int64(len(p))
	if room := h.limit - h.buf.Len(); room > 0 {
		h.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

func (h *headBuffer) String() string { return h.buf.String() }

// These readers are shared by the bundle, obligation and execution snapshots.
var ErrGitUnknown = errors.New("pose: git state is unknown")
var ErrGitUnavailable = errors.New("pose: not a git repository")

func (e *GitSnapshotError) Is(target error) bool { return target == ErrGitUnknown }

func hasGitMetadata(root string) bool {
	dir, err := filepath.Abs(root)
	if err != nil {
		return true
	}
	if gitMetadataAbove(dir) {
		return true
	}
	// git walks the physical path, and a link can lead out of the lexical one.
	physical, err := filepath.EvalSymlinks(dir)
	return err == nil && physical != dir && gitMetadataAbove(physical)
}

func gitMetadataAbove(dir string) bool {
	for {
		if gitMetadataAt(dir) {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

// gitMetadataAt reports that dir holds something of a repository, however broken. An empty
// `.git` directory holds nothing: git walks past it, and a sandbox masks the name with one in
// every root it makes writable. A bare repository has no `.git` and is its own directory.
func gitMetadataAt(dir string) bool {
	if isBareRepository(dir) {
		return true
	}
	path := filepath.Join(dir, ".git")
	info, err := os.Lstat(path)
	if err != nil {
		return !errors.Is(err, os.ErrNotExist)
	}
	if !info.IsDir() {
		return true
	}
	entries, err := os.ReadDir(path)
	return err != nil || len(entries) > 0
}

// isBareRepository applies the test git applies to a directory it is asked to treat as one.
func isBareRepository(dir string) bool {
	head, err := os.Lstat(filepath.Join(dir, "HEAD"))
	if err != nil || head.IsDir() {
		return false
	}
	for _, name := range []string{"objects", "refs"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || !info.IsDir() {
			return false
		}
	}
	return true
}

type GitStatusEntry struct{ XY, Path, OrigPath string }

func parseGitStatusEntries(out []byte) ([]GitStatusEntry, error) {
	var entries []GitStatusEntry
	for len(out) > 0 {
		i := bytes.IndexByte(out, 0)
		if i <= 3 || out[2] != ' ' {
			return nil, &GitSnapshotError{"status protocol", fmt.Errorf("malformed porcelain record")}
		}
		record := out[:i]
		out = out[i+1:]
		entry := GitStatusEntry{XY: string(record[:2]), Path: string(record[3:])}
		if record[0] == 'R' || record[0] == 'C' || record[1] == 'R' || record[1] == 'C' {
			i = bytes.IndexByte(out, 0)
			if i <= 0 {
				return nil, &GitSnapshotError{"status protocol", fmt.Errorf("missing rename source")}
			}
			entry.OrigPath = string(out[:i])
			out = out[i+1:]
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func ReadGitStatusIn(files Files, root string, pathspecs ...string) ([]GitStatusEntry, error) {
	args := []string{"status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignore-submodules=none"}
	if len(pathspecs) > 0 {
		args = append(args, "--")
		args = append(args, pathspecs...)
	}
	preview := FilesOrNative(files).Preview()
	run := snapshotGit
	if preview != nil {
		run = previewGit
	}
	out, err := run(root, args...)
	if err != nil {
		if !hasGitMetadata(root) {
			return nil, fmt.Errorf("%w: %v", ErrGitUnavailable, err)
		}
		return nil, err
	}
	entries, err := parseGitStatusEntries(out)
	if err != nil || preview == nil {
		return entries, err
	}
	return projectGitStatus(preview, root, entries, pathspecs)
}

// ReadGitStatus reads and writes the filesystem directly; ReadGitStatusIn takes the
// operation's files.
func ReadGitStatus(root string, pathspecs ...string) ([]GitStatusEntry, error) {
	return ReadGitStatusIn(NativeFiles(), root, pathspecs...)
}

func ReadGitHead(root string) (string, error) {
	out, err := snapshotGit(root, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// IsDerivedRegeneration lists candidate native producer outputs. It grants no
// authority to an adapter: dispatch passes no allowance to WorktreeDivergence.
func IsDerivedRegeneration(path string, tracked bool) bool {
	if filepath.ToSlash(filepath.Clean(path)) != path {
		return false
	}
	// One normalization: both layouts' spellings classify alike here, and
	// the status filter that calls this keeps only the active layout's
	// (batch round 27, Scaffold10Derived).
	path = LayoutV1Path(path)
	if !tracked && path == ".pose/transfers/.authority-transfer.lock" {
		return true
	}
	if path == ".pose/state/project-state.md" || path == ".pose/state/project-state.json" || path == ".pose/assessments/technical-debt.md" || path == ".pose/state/technical-debt.json" {
		return true
	}
	for _, name := range append(append([]string{}, IndexGenerationFiles...), indexDescriptorName) {
		if path == ".pose/indexes/"+name {
			return true
		}
	}
	if !tracked && path == ".pose/results/delivery-validation.json" {
		return true
	}
	return false
}

// WorktreeDivergence uses one content reader even for paths hidden from status.
func WorktreeDivergence(root, commit string, allowed func(string, bool) bool) ([]string, error) {
	return WorktreeDivergenceFor(root, commit, allowed, nil)
}
func WorktreeDivergenceFor(root, commit string, allowed func(string, bool) bool, matters func(string) bool) ([]string, error) {
	return WorktreeDivergenceForContext(context.Background(), root, commit, allowed, matters)
}

func WorktreeDivergenceForContext(ctx context.Context, root, commit string, allowed func(string, bool) bool, matters func(string) bool) ([]string, error) {
	top, err := snapshotGitContext(ctx, root, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	if !sameOrAbove(strings.TrimSpace(string(top)), root) {
		return nil, fmt.Errorf("Git selected another worktree")
	}
	root = strings.TrimSpace(string(top))
	changed, err := gitMaterializedChangesForInContext(ctx, NativeFiles(), root, commit, matters, "")
	if err != nil {
		return nil, err
	}
	status, err := readGitStatusContext(ctx, root)
	if err != nil {
		return nil, err
	}
	// Status compares under the person's own conversion settings. A tracked
	// file that status calls modified only in the worktree, and whose bytes
	// the materialized comparison above found to be its checkout, differs by
	// conversion alone (batch round 23, N83).
	materialized := map[string]bool{}
	for _, path := range changed {
		materialized[path] = true
	}
	blobs := map[string]bool{}
	if out, err := snapshotGitContext(ctx, root, "ls-tree", "-r", "-z", commit); err == nil {
		for _, record := range bytes.Split(out, []byte{0}) {
			if i := bytes.IndexByte(record, '\t'); i > 0 {
				if fields := strings.Fields(string(record[:i])); len(fields) == 3 && (fields[0] == "100644" || fields[0] == "100755") {
					blobs[string(record[i+1:])] = true
				}
			}
		}
	} else {
		return nil, err
	}
	for _, entry := range status {
		// Fixture worktrees need not carry the root .gitignore. Keep an
		// untracked lock out of material status in that case, while still
		// treating a staged/modified lock as a real repository change.
		if untrackedAuthorityTransferLock(root, entry) {
			continue
		}
		if entry.XY == " M" && entry.OrigPath == "" && blobs[entry.Path] && !materialized[entry.Path] {
			continue
		}
		changed = append(changed, entry.Path)
		if entry.OrigPath != "" {
			changed = append(changed, entry.OrigPath)
		}
	}
	tracked := map[string]bool{}
	if allowed != nil {
		out, err := snapshotGit(root, "ls-tree", "-r", "-z", "--name-only", commit)
		if err != nil {
			return nil, err
		}
		for _, path := range bytes.Split(out, []byte{0}) {
			tracked[string(path)] = true
		}
	}
	seen := map[string]bool{}
	result := []string{}
	for _, path := range changed {
		_, regularErr := dispatchRegularInputPath(root, path)
		if seen[path] || (allowed != nil && allowed(path, tracked[path]) && regularErr == nil) {
			continue
		}
		seen[path] = true
		result = append(result, path)
	}
	sort.Strings(result)
	return result, nil
}

func gitCommand(args ...string) *exec.Cmd {
	return gitCommandContext(context.Background(), args...)
}

// gitCommandContext is gitCommand under ctx. Both read raw object history: a
// replace ref or a graft changes what a commit is, and every gate has to judge
// the same commit (spec pose-history-readers-read-raw R1, D1).
func gitCommandContext(ctx context.Context, args ...string) *exec.Cmd {
	// The graft file below is the null device, and Git hints at any graft file on
	// stderr, which a caller that reads stderr as uncertainty would take for a failure.
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "advice.graftFileDeprecated=false"}, args...)...)
	env := make([]string, 0, len(os.Environ())+2)
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if !gitRedirectingEnv[name] && name != "GIT_ATTR_SOURCE" {
			env = append(env, kv)
		}
	}
	// An engine read never takes the optional index lock nor rewrites the
	// index's stat cache: a concurrent reader would see .git change under
	// it (spec pose-validate-reads-leave-the-index-alone R1).
	// Nor does it fetch: a missing object fails instead of being imported
	// from a promisor remote (spec pose-review-dispatch-materializes-sealed-gitlinks,
	// batch review F1).
	// Every engine Git call speaks the C locale, as the matrix commands
	// do: a message the engine matches is never translated (spec
	// pose-engine-diagnoses-operating-pitfalls R3; batch round 31, Locale).
	cmd.Env = append(env, "GIT_NO_REPLACE_OBJECTS=1", "GIT_GRAFT_FILE="+os.DevNull, "GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1", "LC_ALL=C", "LANGUAGE=C")
	return cmd
}

// gitTreeInventory counts the entries an `ls-tree -r -l -z` listing checks
// out (files and the directories that hold them) and its deepest path, as
// the cleanup inventory counts them.
func gitTreeInventory(listing []byte) (entries int64, depth int) {
	dirs := map[string]bool{}
	for _, record := range bytes.Split(listing, []byte{0}) {
		i := bytes.IndexByte(record, '\t')
		if i < 0 {
			continue
		}
		path := string(record[i+1:])
		depth = max(depth, strings.Count(path, "/"))
		// A tree record (ls-tree -t) is a directory: counted once, with
		// the directories its paths imply, so a leafless one counts too.
		if fields := bytes.Fields(record[:i]); len(fields) > 1 && string(fields[1]) == "tree" {
			dirs[path] = true
			continue
		}
		entries++
		for dir := filepath.ToSlash(filepath.Dir(path)); dir != "." && dir != "/" && !dirs[dir]; dir = filepath.ToSlash(filepath.Dir(dir)) {
			dirs[dir] = true
		}
	}
	return entries + int64(len(dirs)), depth
}

const (
	gitEmptyTreeSHA1   = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
	gitEmptyTreeSHA256 = "6ef19b41225c5369f1c104d45d8d85efa9b057b53b14b4b9b939dd74decc5321"
)

// GitEmptyTree is the empty tree in commit's object format: the base of a change
// set that starts at a repository's first commit (spec
// pose-history-readers-read-raw R2, D2).
func GitEmptyTree(commit string) string {
	if len(commit) == len(gitEmptyTreeSHA256) {
		return gitEmptyTreeSHA256
	}
	return gitEmptyTreeSHA1
}

// IsGitEmptyTree says that revision is the base of such a change set.
func IsGitEmptyTree(revision string) bool {
	return revision == gitEmptyTreeSHA1 || revision == gitEmptyTreeSHA256
}

// ChangeSetRange is the revision range of a change set for rev-list and log.
func ChangeSetRange(base, head string) string {
	if IsGitEmptyTree(base) {
		return head
	}
	return base + ".." + head
}

func linkAbove(worktree, name string, checked map[string]bool) bool {
	parts := strings.Split(name, "/")
	dir := ""
	for _, part := range parts[:len(parts)-1] {
		dir = path.Join(dir, part)
		if bad, seen := checked[dir]; seen {
			if bad {
				return true
			}
			continue
		}
		info, err := os.Lstat(filepath.Join(worktree, filepath.FromSlash(dir)))
		checked[dir] = err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir()
		if checked[dir] {
			return true
		}
	}
	return false
}

func sameOrAbove(top, dir string) bool {
	rt, err := filepath.EvalSymlinks(top)
	if err != nil {
		return false
	}
	rd, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rt, rd)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func gitBlobID(format string, content []byte) string {
	var h hash.Hash
	if format == "sha256" {
		h = sha256.New()
	} else {
		h = sha1.New()
	}
	fmt.Fprintf(h, "blob %d\x00", len(content))
	h.Write(content)
	return hex.EncodeToString(h.Sum(nil))
}

func gitlinkMaterialized(dir, commit string) bool {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	if g, gerr := os.Lstat(filepath.Join(dir, ".git")); gerr != nil || g.Mode()&os.ModeSymlink != 0 {
		return false
	}
	out, err := gitCommand("-C", dir, "rev-parse", "--verify", "HEAD").Output()
	if err != nil || strings.TrimSpace(string(out)) != commit {
		return false
	}
	diverged, derr := WorktreeDivergenceFor(dir, commit, nil, nil)
	return derr == nil && len(diverged) == 0
}

var gitRedirectingEnv = map[string]bool{
	"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true, "GIT_OBJECT_DIRECTORY": true,
	"GIT_ALTERNATE_OBJECT_DIRECTORIES": true, "GIT_COMMON_DIR": true, "GIT_NAMESPACE": true,
	"GIT_CEILING_DIRECTORIES": true, "GIT_PREFIX": true, "GIT_QUARANTINE_PATH": true, "GIT_REPLACE_REF_BASE": true,
}

// gitCommand is a git subprocess that reads the repository of the directory it is given with
// -C, whatever the environment of the process says: an inherited GIT_DIR or GIT_WORK_TREE would
// answer for another materialization than the one that was asked about.

// RepositoryIsPartialClone reports a repository with a promisor remote, whose
// objects may be missing until fetched: extensions.partialClone, a remote
// whose promisor setting is true as Git reads booleans (batch review round 4,
// F3), or a remote with a partial-clone filter, which Git treats as a
// promisor (round 5, promisor-config-detection).
func RepositoryIsPartialClone(root string) bool {
	if out, err := gitCommand("-C", root, "config", "--get", "extensions.partialClone").Output(); err == nil && strings.TrimSpace(string(out)) != "" {
		return true
	}
	if out, err := gitCommand("-C", root, "config", "--get-regexp", `^remote\..*\.partialclonefilter$`).Output(); err == nil && strings.TrimSpace(string(out)) != "" {
		return true
	}
	out, err := gitCommand("-C", root, "config", "--type=bool", "--get-regexp", `^remote\..*\.promisor$`).Output()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if fields := strings.Fields(line); len(fields) == 2 && fields[1] == "true" {
			return true
		}
	}
	return false
}

// RequireGitNeverFetches refuses a Git that ignores GIT_NO_LAZY_FETCH. Review
// dispatch reads the origin's objects and its gitlinks' with
// GIT_NO_LAZY_FETCH=1, so with such a Git no configuration, read before or
// changed after, can make a read fetch; no repository is probed, and none
// outside the sealed scope can refuse a dispatch (spec
// pose-dispatch-git-guard-is-scoped R1–R4, D2).
func RequireGitNeverFetches() error {
	return RequireGitNeverFetchesContext(context.Background())
}

// RequireGitNeverFetchesContext is RequireGitNeverFetches on the caller's
// clock: the dispatch passes its setup context (spec
// pose-dispatch-git-guard-is-scoped R3).
func RequireGitNeverFetchesContext(ctx context.Context) error {
	if honorsNoLazyFetch(ctx) {
		return nil
	}
	return fmt.Errorf("pose: review dispatch needs a Git that never fetches a missing object (GIT_NO_LAZY_FETCH is honored from 2.44.1, 2.45.1 and 2.46); update Git and dispatch again")
}

// RequireNoLazyFetch is RequireNoLazyFetchContext under a 30-second
// deadline of its own.
func RequireNoLazyFetch(root string) error {
	return RequireNoLazyFetchContext(context.Background(), root)
}

// RequireNoLazyFetchContext refuses root when this Git would fetch missing
// objects and root, a submodule repository under a Git directory, or a
// gitlink checked out with its own Git directory — at any depth — is a
// partial clone, or when that cannot be established: a listing past its
// bound or a configuration that cannot be read refuses, never passes (batch
// review rounds 5–7). Every probe runs under ctx and a 30-second deadline.
func RequireNoLazyFetchContext(ctx context.Context, root string) error {
	return requireNoLazyFetchFor(ctx, root, nil)
}

// RequireIndexNoLazyFetch limits the old-Git probe to the index subject.
// Retained repositories under modules/ are not evidence of a selected pin.
func RequireIndexNoLazyFetch(root string, claims []ArtifactClaim) error {
	selected := map[string]bool{}
	for _, claim := range claims {
		for _, name := range []string{claim.Path, claim.NewPath} {
			if name != "" {
				selected[filepath.ToSlash(filepath.Clean(name))] = true
			}
		}
	}
	return requireNoLazyFetchFor(context.Background(), root, selected)
}
func requireNoLazyFetchFor(ctx context.Context, root string, selected map[string]bool) error {
	if honorsNoLazyFetch(ctx) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	const update = "; update Git to 2.44.1, 2.45.1 or 2.46, or use a full clone"
	// Configuration injected through the environment reaches the object
	// readers but not a repository's own files: with a Git that would fetch,
	// the state those readers see cannot be established, so it is refused
	// (batch review round 9, git-config-view-mismatch).
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		// Values injected directly; GIT_CONFIG_GLOBAL and _SYSTEM only
		// choose files, which the guard and the readers both read.
		if name == "GIT_CONFIG_PARAMETERS" || name == "GIT_CONFIG_COUNT" || name == "GIT_CONFIG" {
			return fmt.Errorf("pose: %s sets Git configuration from the environment, and this Git would fetch missing objects%s, or unset it", name, update)
		}
	}
	output := func(args ...string) ([]byte, error) {
		cmd := gitCommandContext(ctx, args...)
		var buf bytes.Buffer
		cmd.Stdout = &limitedBuffer{buf: &buf, limit: 4 << 20}
		err := cmd.Run()
		if lb := cmd.Stdout.(*limitedBuffer); lb.over {
			return nil, fmt.Errorf("git output past 4 MiB")
		}
		return buf.Bytes(), err
	}
	seen := map[string]bool{}
	var repos []string
	entries := 0
	var collect func(repo string, depth int) error
	collect = func(repo string, depth int) error {
		if seen[repo] {
			return nil
		}
		seen[repo] = true
		repos = append(repos, repo)
		if depth > 8 || len(repos) > 1000 {
			return fmt.Errorf("the nested repositories go past the inspected bound")
		}
		if selected == nil {
			out, err := output("-C", repo, "rev-parse", "--git-common-dir")
			if err != nil {
				return fmt.Errorf("the Git directory of %s cannot be read: %v", filepath.Base(repo), err)
			}
			common := strings.TrimSpace(string(out))
			if !filepath.IsAbs(common) {
				common = filepath.Join(repo, common)
			}
			walkErr := filepath.WalkDir(filepath.Join(common, "modules"), func(p string, d fs.DirEntry, err error) error {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				entries++
				if entries > 100000 {
					return fmt.Errorf("the submodule repositories go past the inspected bound")
				}
				if err != nil {
					if errors.Is(err, fs.ErrNotExist) {
						return nil
					}
					return err
				}
				if !d.IsDir() && d.Name() == "config" {
					if !seen[filepath.Dir(p)] {
						seen[filepath.Dir(p)] = true
						repos = append(repos, filepath.Dir(p))
					}
				}
				return nil
			})
			if walkErr != nil {
				return walkErr
			}
		} else if depth == 0 && len(selected) == 0 {
			return nil
		}
		// A gitlink checked out as a standalone repository has its own Git
		// directory, outside the common one; its own gitlinks are followed.
		listing, err := output("-C", repo, "ls-files", "-z", "--stage")
		if err != nil {
			return fmt.Errorf("the index of %s cannot be listed: %v", filepath.Base(repo), err)
		}
		for _, record := range strings.Split(string(listing), "\x00") {
			if !strings.HasPrefix(record, "160000 ") {
				continue
			}
			if i := strings.IndexByte(record, '\t'); i > 0 {
				name := record[i+1:]
				if depth == 0 && selected != nil && !selected[name] {
					continue
				}
				if !filepath.IsLocal(name) {
					return fmt.Errorf("invalid gitlink path")
				}
				dir := filepath.Join(repo, filepath.FromSlash(name))
				if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
					if err := collect(dir, depth+1); err != nil {
						return err
					}
				} else if !os.IsNotExist(err) {
					return err
				}
			}
		}
		return nil
	}
	if err := collect(root, 0); err != nil {
		return fmt.Errorf("pose: whether a repository is a partial clone cannot be established (%v), and this Git would fetch missing objects%s", err, update)
	}
	for _, repo := range repos {
		partial, err := repositoryPartialCloneState(ctx, repo)
		if err != nil {
			return fmt.Errorf("pose: the configuration of %s cannot be read (%v), and this Git would fetch missing objects%s", filepath.Base(repo), err, update)
		}
		if partial {
			return fmt.Errorf("pose: %s is a partial clone and this Git would fetch missing objects (GIT_NO_LAZY_FETCH is honored from 2.44.1, 2.45.1 and 2.46)%s", filepath.Base(repo), update)
		}
	}
	return nil
}

// repositoryPartialCloneState is RepositoryIsPartialClone that tells an
// absent setting (git config's exit 1) from a configuration it could not
// read, which is an error.
func repositoryPartialCloneState(ctx context.Context, repo string) (bool, error) {
	query := func(args ...string) (string, error) {
		// The repository's own configuration, not one the environment
		// overrides, and bounded (batch review round 8, N1, N3).
		cmd := gitCommandContext(ctx, append([]string{"-C", repo, "config"}, args...)...)
		cmd.Env = withoutGitConfigOverrides(cmd.Env)
		var buf bytes.Buffer
		lb := &limitedBuffer{buf: &buf, limit: 1 << 20}
		cmd.Stdout = lb
		err := cmd.Run()
		if lb.over {
			return "", fmt.Errorf("the configuration output passed 1 MiB")
		}
		out := buf.Bytes()
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		return string(out), nil
	}
	for _, args := range [][]string{{"--get", "extensions.partialClone"}, {"--get-regexp", `^remote\..*\.partialclonefilter$`}} {
		out, err := query(args...)
		if err != nil {
			return false, err
		}
		if strings.TrimSpace(out) != "" {
			return true, nil
		}
	}
	out, err := query("--type=bool", "--get-regexp", `^remote\..*\.promisor$`)
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(out, "\n") {
		if fields := strings.Fields(line); len(fields) == 2 && fields[1] == "true" {
			return true, nil
		}
	}
	return false, nil
}

// limitedBuffer keeps at most limit bytes and remembers that more came.
type limitedBuffer struct {
	buf   *bytes.Buffer
	limit int
	over  bool
}

func (w *limitedBuffer) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > w.limit {
		w.over = true
		return 0, fmt.Errorf("output past its limit")
	}
	return w.buf.Write(p)
}

// gitHonorsNoLazyFetch, when set, replaces the probe: tests use it to judge
// a Git that ignores the variable.
var gitHonorsNoLazyFetch func() bool

// honorsNoLazyFetch is the probe under ctx, or the test's replacement.
func honorsNoLazyFetch(ctx context.Context) bool {
	if gitHonorsNoLazyFetch != nil {
		return gitHonorsNoLazyFetch()
	}
	return GitHonorsNoLazyFetchContext(ctx)
}

// gitNoLazyFetch remembers the probe's answer; lock is a one-slot channel
// so a caller waits for a running probe only as long as its own context
// allows (batch round 21, ProbeLockContext).
var gitNoLazyFetch = struct {
	lock  chan struct{}
	known bool
	ok    bool
}{lock: make(chan struct{}, 1)}

// GitHonorsNoLazyFetch reports whether the Git on PATH honors
// GIT_NO_LAZY_FETCH on every fetch path: 2.44.1, 2.45.1, 2.46 and later
// (2.44.0 and 2.45.0 lack it on the promisor path) (batch review round 5,
// no-fetch-version-floor).
func GitHonorsNoLazyFetch() bool {
	return GitHonorsNoLazyFetchContext(context.Background())
}

// GitHonorsNoLazyFetchContext probes under ctx, within ten seconds, through
// the setup executor (its own process group, killed on cancellation) with a
// bounded capture. Only a probe that read the version is remembered: one
// cut short by its context answers false this time and is tried again
// (batch round 20, dispatch-git-guard N1).
func GitHonorsNoLazyFetchContext(ctx context.Context) bool {
	// The ten seconds start when the caller asks, the wait for a probe
	// another caller runs included.
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case gitNoLazyFetch.lock <- struct{}{}:
	case <-ctx.Done():
		return false
	}
	defer func() { <-gitNoLazyFetch.lock }()
	if gitNoLazyFetch.known {
		return gitNoLazyFetch.ok
	}
	cmd := reviewSetupCommand(ctx, gitCommand("version"))
	var buf bytes.Buffer
	cmd.Stdout = &limitedBuffer{buf: &buf, limit: 4 << 10}
	if err := cmd.Run(); err != nil || ctx.Err() != nil {
		return false
	}
	gitNoLazyFetch.known, gitNoLazyFetch.ok = true, gitVersionHonorsNoLazyFetch(buf.String())
	return gitNoLazyFetch.ok
}

// gitVersionHonorsNoLazyFetch reads `git version` output.
func gitVersionHonorsNoLazyFetch(out string) bool {
	words := strings.Fields(strings.TrimPrefix(strings.TrimSpace(out), "git version "))
	if len(words) == 0 {
		return false
	}
	fields := strings.Split(words[0], ".")
	if len(fields) < 2 {
		return false
	}
	major, err1 := strconv.Atoi(fields[0])
	minor, err2 := strconv.Atoi(fields[1])
	if err1 != nil || err2 != nil {
		return false
	}
	patch := 0
	if len(fields) > 2 {
		patch, _ = strconv.Atoi(fields[2])
	}
	return major > 2 || major == 2 && (minor >= 46 || (minor == 44 || minor == 45) && patch >= 1)
}

// withoutGitConfigOverrides is env (the process's when nil) without the
// variables that add or replace Git configuration from the environment.
func withoutGitConfigOverrides(env []string) []string {
	if env == nil {
		env = os.Environ()
	}
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if name == "GIT_CONFIG" || name == "GIT_CONFIG_PARAMETERS" || name == "GIT_CONFIG_COUNT" || strings.HasPrefix(name, "GIT_CONFIG_KEY_") || strings.HasPrefix(name, "GIT_CONFIG_VALUE_") || name == "GIT_DIR" || name == "GIT_COMMON_DIR" {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// readGitStatusContext is ReadGitStatus of the native filesystem on the
// caller's clock.
func readGitStatusContext(ctx context.Context, root string) ([]GitStatusEntry, error) {
	out, err := snapshotGitContext(ctx, root, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		if !hasGitMetadata(root) {
			return nil, fmt.Errorf("%w: %v", ErrGitUnavailable, err)
		}
		return nil, err
	}
	return parseGitStatusEntries(out)
}
