package pose

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/harne8/pose-mcp/internal/delivery"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The relocation journal records every artifact the engine moves: the path
// it had, the path it has, the digest of its content, the operation that
// moved it and the commit it was moved on. Sealed records keep the paths they
// were sealed with; a reader resolves such a path through the journal instead
// of rewriting the record (ADR instance-layout-by-purpose; spec
// pose-instance-relocation-journal).
//
// Each entry is its own immutable file named by the digest of its move, so
// two branches that move different artifacts merge without conflict, and two
// that move the same artifact to different places are found as a conflict.
// Every writer, the API and the layout migrator, publishes through
// publishRelocationEntry, which checks conflicts and creates the entry under
// one journal lock (batch review, missing-writer and writer-race).

// RelocationsDir is the journal directory under the project root.
const RelocationsDir = ".pose/relocations"

// RelocationEntry is one move.
type RelocationEntry struct {
	SchemaVersion int    `json:"schema_version"`
	From          string `json:"from"`
	To            string `json:"to"`
	Digest        string `json:"digest"`
	Operation     string `json:"operation"`
	At            string `json:"at"`
	// Kind is "directory" for a whole directory moved at once, whose records
	// verify themselves by their own digests; empty is one file.
	Kind string `json:"kind,omitempty"`
	// Commit is the commit the move was made on; schema 2 requires it
	// (batch review, missing-commit).
	Commit string `json:"commit,omitempty"`
	// untrusted marks a committed record the graph does not resolve
	// through (its destination does not hold what it moved, or another
	// record diverges on it) yet still counts when two records move one
	// source to two places (batch round 30, J12Conflict).
	untrusted bool
	// untrustedWhy says why a record is not resolved through, when its
	// destination's content is the reason.
	untrustedWhy string
	// origin is where an authoritative record was read, so the graph can
	// check a chain's final destination against the bytes its first file
	// move carried (batch round 31, J13Inherited and J13Snapshot).
	origin *relocationOrigin
}

// RelocationDirectoryDigest is the digest of a directory entry: its content
// is not hashed, each record in it carries its own digest.
const RelocationDirectoryDigest = "directory"

// RelocationKeyedKind and RelocationKeyedDigest mark the move of a ledger
// directory's records into the keyed evidence tree, each found by its id
// (spec pose-evidence-ledgers-keyed-by-scope R4, R5).
const (
	RelocationKeyedKind   = "keyed"
	RelocationKeyedDigest = "keyed"
)

// relocationEntrySchema is the schema new entries are written with.
const relocationEntrySchema = 2

const (
	// relocationMaxHops bounds a chain of moves.
	relocationMaxHops = 64
	// relocationEntryMaxBytes bounds one journal entry read.
	relocationEntryMaxBytes = 64 << 10
	// relocationContentMaxBytes bounds a relocated file read to verify it.
	relocationContentMaxBytes = 256 << 20
)

// relocationOrigin is the project and files a journal record was read from.
type relocationOrigin struct {
	files Files
	root  string
}

// ErrRelocationConflict is a path the journal moves to two places.
var ErrRelocationConflict = errors.New("pose: the relocation journal moves this path to more than one place")

// InheritedDestinationMissing is a path that moved only with its directory
// and is not at the destination that move gave it. It is an absence
// (errors.Is fs.ErrNotExist), and the resolver returns that destination with
// it so a caller can look the path up where it would have been.
type InheritedDestinationMissing struct{ From, To string }

func (e *InheritedDestinationMissing) Error() string {
	return "pose: " + e.From + " moved with its directory to " + e.To + ", which does not exist"
}

func (e *InheritedDestinationMissing) Unwrap() error { return fs.ErrNotExist }

// ErrRelocationDestinationMissing is a recorded move whose destination is
// gone: not the absence of a move, which callers may fall back from (batch
// review round 3, journal-missing-destination).
var ErrRelocationDestinationMissing = errors.New("pose: the relocation journal moved this path to a destination that no longer exists")

// relocationJournalMaxEntries bounds one enumeration of the journal.
var relocationJournalMaxEntries = 100000

var relocationDigestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var relocationCommitPattern = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

func relocationDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func cleanRelocationPath(p string) (string, error) {
	p = path.Clean(filepath.ToSlash(p))
	if p == "." || strings.HasPrefix(p, "../") || p == ".." || path.IsAbs(p) {
		return "", fmt.Errorf("pose: relocation path %q is not project-relative", p)
	}
	return p, nil
}

// relocationEntryName is the file name an entry is published under: the move
// and the commit it was made on, so the same move recorded on two branches is
// two files a merge keeps side by side, which the journal reads as one move
// (batch review round 3, journal-equivalent-branch-conflict).
func relocationEntryName(entry RelocationEntry) string {
	key := relocationDigest([]byte(entry.From + "\x00" + entry.To + "\x00" + entry.Digest + "\x00" + entry.Commit))
	return strings.TrimPrefix(key, "sha256:")[:24] + ".json"
}

// legacyRelocationEntryName is the name entries had before the commit was
// part of it; a reader still accepts it.
func legacyRelocationEntryName(entry RelocationEntry) string {
	key := relocationDigest([]byte(entry.From + "\x00" + entry.To + "\x00" + entry.Digest))
	return strings.TrimPrefix(key, "sha256:")[:24] + ".json"
}

// validateRelocationEntry checks an entry at the read and write boundaries:
// canonical project-relative paths, a well-formed digest and commit, and a
// known kind (batch review, unsafe-path-validation).
func validateRelocationEntry(entry RelocationEntry) error {
	if entry.SchemaVersion != 1 && entry.SchemaVersion != relocationEntrySchema {
		return fmt.Errorf("unknown schema %d", entry.SchemaVersion)
	}
	for _, p := range []string{entry.From, entry.To} {
		clean, err := cleanRelocationPath(p)
		if err != nil || clean != p {
			return fmt.Errorf("path %q is not canonical and project-relative", p)
		}
	}
	if entry.From == entry.To {
		return errors.New("a move to itself")
	}
	switch entry.Kind {
	case "":
		if !relocationDigestPattern.MatchString(entry.Digest) {
			return fmt.Errorf("digest %q is not sha256", entry.Digest)
		}
	case "directory":
		if entry.Digest != RelocationDirectoryDigest {
			return errors.New("a directory entry carries a content digest")
		}
	case RelocationKeyedKind:
		// The records of a ledger directory moved, each by the keyed rule,
		// into the keyed evidence tree (spec pose-evidence-ledgers-keyed-by-scope R4).
		if entry.Digest != RelocationKeyedDigest || entry.To != KeyedEvidenceRoot {
			return errors.New("a keyed entry moves a ledger directory into the keyed evidence tree, without a content digest")
		}
	default:
		return fmt.Errorf("unknown kind %q", entry.Kind)
	}
	// R1: every record names the operation that moved the file; schema 2
	// requires it at both boundaries (batch round 30, J12Operation).
	if entry.SchemaVersion == relocationEntrySchema && strings.TrimSpace(entry.Operation) == "" {
		return errors.New("a schema 2 entry names no operation")
	}
	if entry.SchemaVersion == relocationEntrySchema && !relocationCommitPattern.MatchString(entry.Commit) {
		return fmt.Errorf("commit %q is not a commit id", entry.Commit)
	}
	if entry.Commit != "" && !relocationCommitPattern.MatchString(entry.Commit) {
		return fmt.Errorf("commit %q is not a commit id", entry.Commit)
	}
	return nil
}

// RelocationRecordable reports whether moves in root can be recorded: they
// name the commit they are made on, and a repository without one has no
// history a move could break.
//
// Only a directory outside Git or a repository whose HEAD is confirmed
// unborn is "not recordable";
// any other failure to read HEAD is an error, never a reason to move without
// a record (batch round 20, N8).
func RelocationRecordable(root string) (bool, error) {
	if _, err := relocationCommit(root); err == nil {
		return true, nil
	} else if !hasGitMetadata(root) || delivery.HeadIsUnborn(func(args ...string) ([]byte, error) { return engineEffects().Output(RawHistoryGit(root, args...)) }) {
		return false, nil
	} else {
		return false, err
	}
}

// relocationAt is the time a move is stamped with: the commit time of the
// commit it is made on, so two equal moves made from one HEAD in different
// branches write the same bytes and merge without an add/add conflict (batch
// round 20, N4).
func relocationAt(root, commit string) (string, error) {
	out, err := engineEffects().Output(RawHistoryGit(root, "show", "-s", "--format=%ct", commit))
	if err != nil {
		return "", fmt.Errorf("pose: the time of the commit a relocation is made on cannot be read: %w", err)
	}
	secs, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return "", fmt.Errorf("pose: the time of the commit a relocation is made on cannot be read: %w", err)
	}
	return time.Unix(secs, 0).UTC().Format(time.RFC3339), nil
}

// relocationStamp is the commit and the time of a move made now.
func relocationStamp(root string) (string, string, error) {
	commit, err := relocationCommit(root)
	if err != nil {
		return "", "", err
	}
	at, err := relocationAt(root, commit)
	return commit, at, err
}

// relocationCommit is the commit a move is made on: the repository's HEAD.
func relocationCommit(root string) (string, error) {
	out, err := engineEffects().Output(RawHistoryGit(root, "rev-parse", "--verify", "-q", "HEAD^{commit}"))
	if err != nil {
		return "", fmt.Errorf("pose: the commit a relocation is made on cannot be read: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// readRelocationEntryBounded reads a regular file of at most limit bytes, refusing a
// link, a device or a FIFO before opening it (batch review, unbounded-reads).
func readRelocationEntryBounded(files Files, full string, limit int64) ([]byte, error) {
	info, err := files.Lstat(full)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("pose: %s is not a regular file", full)
	}
	if info.Size() > limit {
		return nil, fmt.Errorf("pose: %s exceeds %d bytes", full, limit)
	}
	// The opened object is read under the limit, never whole first (batch
	// review round 3, journal-bounds).
	file, err := openCheckedEntry(files, full)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	// The opened object is the one checked: a replacement between the check
	// and the open is refused (batch round 28, JournalObjectBinding).
	if opened, err := file.Stat(); err != nil || !opened.Mode().IsRegular() || (IsNativeFiles(files) && !os.SameFile(opened, info)) {
		return nil, fmt.Errorf("pose: %s changed while it was read", full)
	}
	raw, err := readEvidencePayload(file, limit, fmt.Errorf("pose: %s exceeds %d bytes", full, limit))
	if err != nil {
		return nil, err
	}

	return raw, nil
}

// digestConfined returns the digest of a project-relative regular file whose
// every component stays inside root, read under the content bound.
func digestConfined(files Files, root, rel string) (string, error) {
	if err := ValidateArtifactPathIn(files, root, rel, false); err != nil {
		return "", err
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	info, err := files.Lstat(full)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("pose: %s is not a regular file", rel)
	}
	if info.Size() > relocationContentMaxBytes {
		return "", fmt.Errorf("pose: %s exceeds %d bytes", rel, relocationContentMaxBytes)
	}
	// The bytes hashed are read through the same files the path and type
	// were checked with, and the opened object must be the one checked
	// (batch review round 3, relocation-digest-read-view).
	file, err := openCheckedEntry(files, full)
	if err != nil {
		return "", err
	}
	defer file.Close()
	if opened, err := file.Stat(); err != nil || !opened.Mode().IsRegular() || opened.Size() != info.Size() || (IsNativeFiles(files) && !os.SameFile(opened, info)) {
		return "", fmt.Errorf("pose: %s changed while it was read", rel)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(file, relocationContentMaxBytes+1))
	if err != nil {
		return "", err
	}
	if n > relocationContentMaxBytes {
		return "", fmt.Errorf("pose: %s exceeds %d bytes", rel, relocationContentMaxBytes)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

var relocationWriteMu sync.Mutex

// lockRelocationJournal holds the journal lock: an in-process mutex and an
// operating-system lock on a file in the instance's lock directory
// (instanceLockDir), which the kernel
// releases when its holder exits, so no age decides that a writer is gone and
// a stalled writer never loses its lock to another (batch review round 3,
// journal-lock-takeover). Where the platform has no file lock, a lock
// directory is held and never taken over.
func lockRelocationJournal(root string) (func(), error) {
	relocationWriteMu.Lock()
	release, err := lockInstanceFile(root, "relocation-journal.lock")
	if err != nil {
		relocationWriteMu.Unlock()
		return nil, err
	}
	return func() { release(); relocationWriteMu.Unlock() }, nil
}

// lockInstanceFile holds an operating-system lock on a file of the instance's
// lock directory, which the kernel releases when its holder exits, so no age decides
// that a writer is gone; where the platform has no file lock, a lock
// directory is held and never taken over.
//
// The lock lives outside the disposable cache when the project is a Git
// repository: deleting the cache must never unlink a lock a writer holds,
// or a second writer would lock a new file at the same path (batch round 14
// of pose-instance-cache-family, N3).
func lockInstanceFile(root, name string) (func(), error) {
	dir, err := instanceLockRoot(root)
	if err != nil {
		return nil, err
	}
	return lockFileIn(dir, name, name)
}

// instanceLockRoot opens the lock directory instanceLockDir decides, as a
// handle reached from verified components, and the lock is created and
// released through that handle: a lock parent replaced after its check
// cannot redirect the creation or split writers between two objects (batch
// round 30, IO11Parent).
// afterCommonDirDiscovered is a test seam between Git naming the common
// directory and the lock opening it.
var afterCommonDirDiscovered func(common string)

// afterLockDirWitnessed is a test seam between the first witness of
// pose-locks and its opening.
var afterLockDirWitnessed func(common string)

// Bound discovery independently of the wait for a contended lock. A Git
// child inheriting the output pipe must not extend the deadline either.
var commonDirProbeTimeout = 3 * time.Second

func probeLockCommonDir(root string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commonDirProbeTimeout)
	defer cancel()
	cmd := RawHistoryGitContext(ctx, root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	cmd.WaitDelay = 250 * time.Millisecond
	out, err := engineEffects().Output(cmd)
	if ctx.Err() != nil {
		return nil, fmt.Errorf("pose: Git common directory probe: %w", ctx.Err())
	}
	return out, err
}

func instanceLockRoot(root string) (*os.Root, error) {
	// Nothing is made by pathname before the anchor is held: the common Git
	// directory, or the project root, is opened first, and the lock
	// directory below it is made and opened through that handle, one
	// component at a time, without following a link and without blocking
	// on a FIFO put in its place (batch round 31, Bound12Parent and
	// Bound12Git). The handle is the lock's until its release.
	out, probeErr := probeLockCommonDir(root)
	if errors.Is(probeErr, context.DeadlineExceeded) {
		return nil, probeErr
	}
	if probeErr == nil {
		// The common directory itself is walked from its parent like
		// every component below it: a .git replaced by a link after Git
		// named it is refused, never followed (batch round 32, Anchor13).
		common := filepath.Clean(strings.TrimSpace(string(out)))
		// Its identity is taken as soon as Git names it and kept through
		// the opening: a valid Git directory put in its place later passes
		// a second lookup, but is not the directory discovered (batch round
		// 34, instance-io Anchor15).
		discovered, err := os.Lstat(common)
		if err != nil || !discovered.IsDir() {
			return nil, fmt.Errorf("pose: the common Git directory %s cannot be read as the lock anchor", common)
		}
		if afterCommonDirDiscovered != nil {
			afterCommonDirDiscovered(common)
		}
		return openCommonLockDir(root, common, discovered)
	}
	// A project inside a Git work tree whose Git lookup failed is refused,
	// not sent to .pose/.locks: a writer there and one holding the
	// common-directory lock would both enter (batch round 28,
	// Cache13LockSplit).
	if inside := enclosingGitEntry(root); inside != "" {
		return nil, fmt.Errorf("pose: %s is in a Git work tree (%s) but Git could not resolve its common directory; the writer lock is not taken elsewhere", root, inside)
	}
	// Outside Git the locks live beside the instance, never in the cache,
	// which may be deleted at any time: a lock deleted with it would let a
	// second writer in (batch round 20, CacheFallbackLock).
	instance, err := filepath.Rel(root, filepath.Dir(InstancePath(root, "project.json")))
	if err != nil || !filepath.IsLocal(instance) {
		return nil, fmt.Errorf("pose: the instance directory is not a directory of the project")
	}
	return OpenInstanceDir(root, filepath.ToSlash(filepath.Join(instance, ".locks")), true)
}

// openCommonLockDir opens the existing common Git directory without
// following a link and without making it, confirms that Git still names
// that very directory for root, and makes and opens pose-locks through the
// handle. A .git moved after discovery is never recreated empty, and a
// replacement directory Git does not name is refused (batch round 33,
// Anchor14).
func openCommonLockDir(root, common string, discovered os.FileInfo) (*os.Root, error) {
	anchor, err := OpenInstanceDir(filepath.Dir(common), filepath.Base(common), false)
	if err != nil {
		return nil, fmt.Errorf("pose: the common Git directory %s cannot be opened as the lock anchor: %w", common, err)
	}
	held, err := anchor.Stat(".")
	if err != nil {
		anchor.Close()
		return nil, err
	}
	again, err := probeLockCommonDir(root)
	named, nerr := os.Lstat(common)
	if err != nil || filepath.Clean(strings.TrimSuffix(strings.TrimSuffix(string(again), "\n"), "\r")) != common || nerr != nil || !os.SameFile(held, named) || discovered == nil || !os.SameFile(held, discovered) {
		anchor.Close()
		return nil, fmt.Errorf("pose: the common Git directory %s changed while the lock anchor was taken", common)
	}
	defer anchor.Close()
	// The first witness of pose-locks, taken through the held anchor, is
	// the one the opened directory is bound to: the existing directory's
	// first lookup is that witness, never a second one a replacement in
	// between would pass (batch round 34, instance-io Child15; round 35,
	// Child16). Only a directory this call makes is looked up again, once
	// made.
	witness, err := anchor.Lstat("pose-locks")
	if errors.Is(err, fs.ErrNotExist) {
		if merr := anchor.Mkdir("pose-locks", 0o755); merr != nil && !errors.Is(merr, fs.ErrExist) {
			return nil, merr
		}
		witness, err = anchor.Lstat("pose-locks")
	}
	if err != nil {
		return nil, fmt.Errorf("pose: the lock directory in %s cannot be read: %w", common, err)
	}
	if !witness.IsDir() {
		return nil, fmt.Errorf("pose: %s is not a directory", filepath.Join(common, "pose-locks"))
	}
	if afterLockDirWitnessed != nil {
		afterLockDirWitnessed(common)
	}
	// Opened component by component without following a link or blocking,
	// then bound to the held anchor: the directory opened must be the
	// pose-locks inside the verified common directory.
	locks, err := OpenInstanceDir(filepath.Dir(common), filepath.Base(common)+"/pose-locks", false)
	if err != nil {
		return nil, err
	}
	opened, oerr := locks.Stat(".")
	child, cerr := anchor.Lstat("pose-locks")
	if oerr != nil || cerr != nil || !os.SameFile(opened, child) || !os.SameFile(opened, witness) {
		locks.Close()
		return nil, fmt.Errorf("pose: the lock directory in %s changed while it was opened", common)
	}
	return locks, nil
}

// LockInstall serializes the installs of one project, so a concurrent or a
// later install never decides the layout or the identity from a half-written
// instance (batch round 14 of pose-instance-layout-docs-and-scaffold, N1). It
// writes nothing under .pose/: the lock lives in the common Git directory,
// or, outside a repository, in the system's temporary directory under a name
// derived from the project's path.
// ErrLockHeld is a lock another writer holds past the wait: the one lock
// failure waiting can remedy (batch round 28, Scaffold11LockDiagnosis).
var ErrLockHeld = errors.New("is held by another writer")

func LockInstall(root string) (func(), error) {
	out, probeErr := probeLockCommonDir(root)
	if errors.Is(probeErr, context.DeadlineExceeded) {
		return nil, probeErr
	}
	if probeErr == nil {
		dir := filepath.Join(strings.TrimSpace(string(out)), "pose-locks")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		return lockFileAt(filepath.Join(dir, "install.lock"), "install.lock")
	}
	if inside := enclosingGitEntry(root); inside != "" {
		return nil, fmt.Errorf("pose: cannot establish the install lock in %s: %w", inside, probeErr)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	// The physical directory, not a spelling of it: two installs through a
	// link or a relative path serialize on one lock (batch round 20,
	// ScaffoldNonGitLock).
	if physical, err := filepath.EvalSymlinks(abs); err == nil {
		abs = physical
	}
	sum := sha256.Sum256([]byte(abs))
	return lockFileAt(filepath.Join(os.TempDir(), "pose-install-"+hex.EncodeToString(sum[:8])+".lock"), "install.lock")
}

// LockFileAt takes the exclusive lock at path, waiting for another holder,
// as the engine's own locks are taken; the returned function releases it.
func LockFileAt(path, name string) (func(), error) { return lockFileAt(path, name) }

func lockFileAt(path, name string) (func(), error) {
	// The lock is created and opened through a handle on its directory, so
	// a replaced parent cannot take the creation elsewhere and every writer
	// locks the same object (batch review round 10, N8; batch round 28,
	// IO9SettingsLock).
	dir, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	return lockFileIn(dir, filepath.Base(path), name)
}

// LockFileWait is how long the engine's file locks wait for another holder;
// a test that proves a refusal shortens it rather than wait the production
// bound (spec pose-validation-and-review-cost-less R5).
var LockFileWait = 30 * time.Second

// betweenLockCheckAndOpen lets a test replace the lock entry after its
// check and before its opening.
var betweenLockCheckAndOpen func(dir *os.Root, base string)

// lockFileIn locks base in dir, and owns dir: it is closed when the lock is
// released or not taken. The file is created exclusively, which never
// follows a link, and otherwise opened without creating, so a link put in
// its place cannot make its target exist; the opened descriptor must be the
// regular entry checked (batch round 30, IO11Create).
func lockFileIn(dir *os.Root, base, name string) (func(), error) {
	deadline := engineEffects().Now().Add(LockFileWait)
	if info, err := dir.Lstat(base); err == nil && !info.Mode().IsRegular() {
		dir.Close()
		return nil, fmt.Errorf("pose: the lock %s is not a regular file", name)
	}
	if betweenLockCheckAndOpen != nil {
		betweenLockCheckAndOpen(dir, base)
	}
	file, err := dir.OpenFile(base, os.O_RDWR|os.O_CREATE|os.O_EXCL|openNoFollowFlag, 0o600)
	if errors.Is(err, fs.ErrExist) {
		file, err = dir.OpenFile(base, os.O_RDWR|openNoFollowFlag, 0)
	}
	if err != nil {
		dir.Close()
		return nil, err
	}
	checked, lerr := dir.Lstat(base)
	opened, ferr := file.Stat()
	if lerr != nil || ferr != nil || !checked.Mode().IsRegular() || !os.SameFile(checked, opened) {
		file.Close()
		dir.Close()
		return nil, fmt.Errorf("pose: the lock %s is not a regular file", name)
	}
	for {
		release, err := lockSpecTransferFile(file)
		if err == nil {
			return func() { release(); file.Close(); dir.Close() }, nil
		}
		if errors.Is(err, errFileLockUnsupported) {
			file.Close()
			return lockInstanceDirIn(dir, base+".d", deadline)
		}
		// Only another holder is waited for; an error waiting cannot clear
		// is reported as itself (batch round 14, settings N509).
		if !lockContended(err) {
			file.Close()
			dir.Close()
			return nil, fmt.Errorf("pose: %s cannot be locked: %w", name, err)
		}
		if engineEffects().Now().After(deadline) {
			file.Close()
			dir.Close()
			return nil, fmt.Errorf("pose: %s %w", name, ErrLockHeld)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// instanceLockDir is where the instance's writer locks live: the common Git
// directory, shared by every worktree and outside the instance's families;
// for a project that is not a Git repository, .pose/.locks, beside the
// instance and outside the disposable cache (batch round 26, Cache11Lock).
func instanceLockDir(root string) (string, error) {
	dir, err := instanceLockRoot(root)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	return dir.Name(), nil
}

// lockInstanceDir is the lock where files cannot be locked.
func lockInstanceDir(lock string, deadline time.Time) (func(), error) {
	dir, err := os.OpenRoot(filepath.Dir(lock))
	if err != nil {
		return nil, fmt.Errorf("pose: the lock %s could not be taken: %w", lock, err)
	}
	return lockInstanceDirIn(dir, filepath.Base(lock), deadline)
}

// lockInstanceDirIn holds the lock directory name in dir, which it owns: the
// directory is made and removed through the handle the lock file was
// checked in, never by a path resolved again (batch round 30, IO11Parent).
func lockInstanceDirIn(dir *os.Root, name string, deadline time.Time) (func(), error) {
	lock := filepath.Join(dir.Name(), name)
	for {
		err := dir.Mkdir(name, 0o700)
		if err == nil {
			return func() { dir.Remove(name); dir.Close() }, nil
		}
		// Only an existing lock is contention; any other error is returned
		// as it is (batch round 15, settings N608).
		if !os.IsExist(err) {
			dir.Close()
			return nil, fmt.Errorf("pose: the lock %s could not be taken: %w", lock, err)
		}
		if engineEffects().Now().After(deadline) {
			dir.Close()
			return nil, fmt.Errorf("pose: the lock %w; if none runs, remove %s", ErrLockHeld, lock)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// publishRelocationEntry is the one journal write: under the journal lock it
// reads every entry, refuses a move of the same source elsewhere, keeps an
// identical move, and creates the entry exclusively.
func publishRelocationEntry(root, dir string, entry RelocationEntry) (RelocationEntry, error) {
	published, _, err := publishRelocationEntryCreated(root, dir, entry)
	return published, err
}

// publishRelocationEntryCreated is publishRelocationEntry that also says
// whether this call created the entry, so a caller that undoes its move
// retracts only what it wrote.
func publishRelocationEntryCreated(root, dir string, entry RelocationEntry) (RelocationEntry, bool, error) {
	published, witness, err := publishRelocationEntryWitnessed(root, dir, entry)
	return published, witness != nil, err
}

// betweenJournalConfineAndLock lets a test act after the journal directory
// is confined and before the lock is taken.
var betweenJournalConfineAndLock func(dir string)

// publishRelocationEntryWitnessed publishes entry and returns, when it
// created the entry, the stat of the file it linked, so an undo removes that
// file and never a replacement of the same name.
//
// The journal directory is opened as a handle after the lock is held, from
// the project root without following a link, and the temporary file, the
// link and its removal go through that handle: a directory swapped for a
// link after the check cannot redirect them (batch round 31,
// J13Publication).
func publishRelocationEntryWitnessed(root, dir string, entry RelocationEntry) (RelocationEntry, fs.FileInfo, error) {
	if err := validateRelocationEntry(entry); err != nil {
		return RelocationEntry{}, nil, fmt.Errorf("pose: invalid relocation: %w", err)
	}
	// The journal's place is confined before anything is created there: a
	// linked ancestor would otherwise create it outside the project (batch
	// round 14, journal-directory-created-before-confinement).
	if err := confineRelocationDir(NativeFiles(), root, dir); err != nil {
		return RelocationEntry{}, nil, err
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return RelocationEntry{}, nil, err
	}
	if betweenJournalConfineAndLock != nil {
		betweenJournalConfineAndLock(dir)
	}
	unlock, err := lockRelocationJournal(root)
	if err != nil {
		return RelocationEntry{}, nil, err
	}
	defer unlock()
	journal, err := OpenInstanceDir(root, filepath.ToSlash(rel), true)
	if err != nil {
		return RelocationEntry{}, nil, err
	}
	defer journal.Close()
	// The entries are listed by path: the path must still name the
	// directory the handle holds.
	if byPath, err := os.Lstat(dir); err != nil {
		return RelocationEntry{}, nil, err
	} else if held, err := journal.Stat("."); err != nil || !os.SameFile(byPath, held) {
		return RelocationEntry{}, nil, fmt.Errorf("pose: the relocation journal changed while it was opened")
	}
	existing, listed, err := readRelocationsListed(NativeFiles(), dir)
	if err != nil {
		return RelocationEntry{}, nil, err
	}
	var same *RelocationEntry
	for i, prior := range existing {
		if prior.From != entry.From {
			continue
		}
		if prior.To != entry.To || prior.Digest != entry.Digest || prior.Kind != entry.Kind {
			return RelocationEntry{}, nil, fmt.Errorf("%w: %s", ErrRelocationConflict, entry.From)
		}
		same = &existing[i]
	}
	if same != nil {
		return *same, nil, nil
	}
	// A new entry, and the temporary file that publishes it, stay within
	// what a reader enumerates: the writer never leaves a journal no reader
	// accepts (batch round 26, R8Capacity).
	if listed+2 > relocationJournalMaxEntries {
		return RelocationEntry{}, nil, fmt.Errorf("pose: the relocation journal holds %d entries, at its ceiling of %d", listed, relocationJournalMaxEntries)
	}
	body, _ := json.MarshalIndent(entry, "", "  ")
	if int64(len(body))+1 > relocationEntryMaxBytes {
		return RelocationEntry{}, nil, fmt.Errorf("pose: the relocation entry of %s exceeds %d bytes", entry.From, relocationEntryMaxBytes)
	}
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return RelocationEntry{}, nil, err
	}
	// A decimal suffix: the index tells an interrupted write by its
	// digits (batch round 35, relocation Temp17).
	tmp := ".relocation." + strconv.FormatUint(binary.BigEndian.Uint64(suffix[:]), 10) + ".tmp"
	f, err := journal.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return RelocationEntry{}, nil, err
	}
	defer journal.Remove(tmp)
	if _, err := f.Write(append(body, '\n')); err != nil {
		f.Close()
		return RelocationEntry{}, nil, err
	}
	// The witness is the object this call created, read from its own
	// handle: a lookup by name after the link could name a replacement
	// (batch round 32, N1404).
	witness, err := f.Stat()
	if err != nil {
		f.Close()
		return RelocationEntry{}, nil, err
	}
	if err := f.Close(); err != nil {
		return RelocationEntry{}, nil, err
	}
	// Link, never rename: an entry is immutable, and a second writer of the
	// same name never replaces it.
	name := relocationEntryName(entry)
	if err := journal.Link(tmp, name); err != nil {
		return RelocationEntry{}, nil, err
	}
	return entry, witness, nil
}

// RecordRelocation writes the journal entry of a move whose destination
// already holds the content; it is idempotent for the same move.
func (s EvidenceLedger) RecordRelocation(from, to, operation string) (RelocationEntry, error) {
	var err error
	if from, err = cleanRelocationPath(from); err != nil {
		return RelocationEntry{}, err
	}
	if to, err = cleanRelocationPath(to); err != nil {
		return RelocationEntry{}, err
	}
	if from == to {
		return RelocationEntry{}, fmt.Errorf("pose: a relocation from %s to itself", from)
	}
	digest, err := digestConfined(NativeFiles(), s.root, to)
	if err != nil {
		return RelocationEntry{}, fmt.Errorf("pose: the relocated content cannot be read at %s: %w", to, err)
	}
	commit, at, err := relocationStamp(s.root)
	if err != nil {
		return RelocationEntry{}, err
	}
	entry := RelocationEntry{SchemaVersion: relocationEntrySchema, From: from, To: to, Digest: digest, Operation: operation, At: at, Commit: commit}
	return publishRelocationEntry(s.root, InstancePath(s.root, "relocations"), entry)
}

// RecordRelocationUndoable records a move of a file or, with directory, of a
// directory, and returns how to retract the entry when the caller undoes the
// move: nil when the entry was already there, since it is not this call's
// (batch round 20, N2, N6).
func (s EvidenceLedger) RecordRelocationUndoable(from, to, operation string, directory bool) (RelocationEntry, func() error, error) {
	return s.recordRelocationUndoable(from, to, operation, directory, "")
}

// RecordRelocationOfDigest records a file move whose content digest the
// caller took from the moved object itself, held open through the move: the
// journal never hashes what the destination's name holds by then, which
// another writer may have replaced (batch round 35, knowledge Identity5).
// recordKeyedRelocation records that the records of the ledger directory
// from moved into the keyed evidence tree.
func (s EvidenceLedger) recordKeyedRelocation(from, operation string) (RelocationEntry, error) {
	entry, _, err := s.recordRelocationUndoable(from, KeyedEvidenceRoot, operation, false, RelocationKeyedDigest)
	return entry, err
}

func (s EvidenceLedger) RecordRelocationOfDigest(from, to, operation, digest string) (RelocationEntry, func() error, error) {
	if !strings.HasPrefix(digest, "sha256:") {
		return RelocationEntry{}, nil, fmt.Errorf("pose: a relocation digest must be sha256, got %q", digest)
	}
	return s.recordRelocationUndoable(from, to, operation, false, digest)
}

func (s EvidenceLedger) recordRelocationUndoable(from, to, operation string, directory bool, digest string) (RelocationEntry, func() error, error) {
	var err error
	if from, err = cleanRelocationPath(from); err != nil {
		return RelocationEntry{}, nil, err
	}
	if to, err = cleanRelocationPath(to); err != nil {
		return RelocationEntry{}, nil, err
	}
	if from == to {
		return RelocationEntry{}, nil, fmt.Errorf("pose: a relocation from %s to itself", from)
	}
	entry := RelocationEntry{SchemaVersion: relocationEntrySchema, From: from, To: to, Operation: operation}
	if digest == RelocationKeyedDigest {
		entry.Digest, entry.Kind = RelocationKeyedDigest, RelocationKeyedKind
	} else if directory {
		entry.Digest, entry.Kind = RelocationDirectoryDigest, "directory"
	} else if digest != "" {
		entry.Digest = digest
	} else if entry.Digest, err = digestConfined(NativeFiles(), s.root, to); err != nil {
		return RelocationEntry{}, nil, fmt.Errorf("pose: the relocated content cannot be read at %s: %w", to, err)
	}
	if entry.Commit, entry.At, err = relocationStamp(s.root); err != nil {
		return RelocationEntry{}, nil, err
	}
	dir := InstancePath(s.root, "relocations")
	published, witness, err := publishRelocationEntryWitnessed(s.root, dir, entry)
	if err != nil || witness == nil {
		return published, nil, err
	}
	name := relocationEntryName(published)
	rel, err := filepath.Rel(s.root, dir)
	if err != nil {
		return published, nil, err
	}
	// The undo removes the file this publication linked, through a handle
	// on the journal, and leaves a replacement of the same name in place
	// (batch round 31, J13Publication).
	return published, func() error {
		unlock, err := lockRelocationJournal(s.root)
		if err != nil {
			return err
		}
		defer unlock()
		journal, err := OpenInstanceDir(s.root, filepath.ToSlash(rel), false)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		defer journal.Close()
		// Whatever the name holds is moved aside in one step, then
		// checked: only the object this publication created is removed,
		// and a replacement goes back to its name, or, if the name was
		// taken again meanwhile, stays aside and is reported, never
		// deleted (batch round 32, N1404).
		var suffix [8]byte
		if _, err := rand.Read(suffix[:]); err != nil {
			return err
		}
		aside := ".relocation." + hex.EncodeToString(suffix[:]) + ".undo"
		if err := journal.Rename(name, aside); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		now, err := journal.Lstat(aside)
		if err == nil && os.SameFile(now, witness) && now.ModTime().Equal(witness.ModTime()) && now.Size() == witness.Size() {
			return journal.Remove(aside)
		}
		if lerr := journal.Link(aside, name); lerr != nil {
			return fmt.Errorf("pose: the relocation entry %s was replaced after it was published, and the replacement is kept as %s: %v", name, aside, lerr)
		}
		_ = journal.Remove(aside)
		return fmt.Errorf("pose: the relocation entry %s was replaced after it was published; it is left in place", name)
	}, nil
}

// ReadRelocations reads every journal entry, sorted by source path. A
// malformed entry is an error: an unreadable journal resolves nothing.
func (s EvidenceLedger) ReadRelocations() ([]RelocationEntry, error) {
	dir := InstancePath(s.root, "relocations")
	if _, err := s.files.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err := confineRelocationDir(s.files, s.root, dir); err != nil {
		return nil, err
	}
	return readRelocationsIn(s.files, dir)
}

// confineRelocationDir refuses a journal directory that, or whose ancestor,
// is a link or leads out of the project: the journal is versioned authority
// and is read and written only inside the instance (batch review round 3,
// journal-directory-confinement).
func confineRelocationDir(files Files, root, dir string) error {
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("pose: the relocation journal is not inside the project")
	}
	if err := ValidateArtifactPathIn(files, root, filepath.ToSlash(rel), true); err != nil {
		return fmt.Errorf("pose: the relocation journal is not inside the project: %w", err)
	}
	return nil
}

func readRelocationsIn(files Files, dir string) ([]RelocationEntry, error) {
	out, _, err := readRelocationsListed(files, dir)
	return out, err
}

// readJournalDirBounded lists dir in chunks and stops past limit entries, so an
// oversized journal is refused before its whole listing is held (batch
// round 26, R8Capacity).
func readJournalDirBounded(files Files, dir string, limit int) ([]fs.DirEntry, error) {
	f, err := files.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rd, ok := f.(fs.ReadDirFile)
	if !ok {
		entries, err := files.ReadDir(dir)
		if err == nil && len(entries) > limit {
			return nil, fmt.Errorf("pose: the relocation journal holds more than %d entries", limit)
		}
		return entries, err
	}
	var entries []fs.DirEntry
	for {
		chunk, err := rd.ReadDir(1024)
		entries = append(entries, chunk...)
		if len(entries) > limit {
			return nil, fmt.Errorf("pose: the relocation journal holds more than %d entries", limit)
		}
		if errors.Is(err, io.EOF) || (err == nil && len(chunk) == 0) {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	return entries, nil
}

// readRelocationsListed is readRelocationsIn with the number of directory
// entries listed, which the writer keeps below the reader's ceiling.
func readRelocationsListed(files Files, dir string) ([]RelocationEntry, int, error) {
	entries, err := readJournalDirBounded(files, dir, relocationJournalMaxEntries)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	out := []RelocationEntry{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		raw, err := readRelocationEntryBounded(files, filepath.Join(dir, e.Name()), relocationEntryMaxBytes)
		if err != nil {
			return nil, 0, fmt.Errorf("pose: relocation entry %s cannot be read: %w", e.Name(), err)
		}
		var entry RelocationEntry
		if err := DecodeStrictJSON(raw, &entry); err != nil {
			return nil, 0, fmt.Errorf("pose: relocation entry %s is not valid: %w", e.Name(), err)
		}
		if err := validateRelocationEntry(entry); err != nil {
			return nil, 0, fmt.Errorf("pose: relocation entry %s is not valid: %w", e.Name(), err)
		}
		// The file name is bound to the move it holds.
		if e.Name() != relocationEntryName(entry) && e.Name() != legacyRelocationEntryName(entry) {
			return nil, 0, fmt.Errorf("pose: relocation entry %s is not named by its move", e.Name())
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		return out[i].To < out[j].To
	})
	return out, len(entries), nil
}

// ResolveRelocatedPath returns where a project-relative path recorded before
// a move is now: the layout spelling, the path itself when it still exists,
// or the end of its chain in the journal. Along a chain of file moves every
// hop carries the same digest, and the end must still hold it. A path moved
// to two places is ErrRelocationConflict; an unrelated conflicting source
// does not stop it (ADR instance-layout-by-purpose, section 4).
func (s EvidenceLedger) ResolveRelocatedPath(recorded string) (string, error) {
	return s.resolveRelocated(recorded, true)
}

// ResolveRelocatedWritablePath is ResolveRelocatedPath for a path the engine
// keeps rewriting, such as the delivery results: the journal says where it
// went, and its content is not held to the digest it had when it moved, since
// every validation replaces it (batch round 14 of
// pose-instance-relocation-journal, results-refresh-breaks-policy-load).
func (s EvidenceLedger) ResolveRelocatedWritablePath(recorded string) (string, error) {
	return s.resolveRelocated(recorded, false)
}

func (s EvidenceLedger) resolveRelocated(recorded string, contentBound bool) (string, error) {
	p, err := cleanRelocationPath(recorded)
	if err != nil {
		return "", err
	}
	// The recorded path itself first, then the journal, whose conflict and
	// digest checks a move must pass, then the layout spelling of a path no
	// journal entry names; every check reads through the operation's files
	// (batch review P4).
	// A path the layout maps elsewhere is never taken as still in place: the
	// engine's own reads would find it at its new spelling.
	mapped := ResolveInstanceRef(s.root, p)
	// Only absence sends the lookup on; any other failure is reported, never
	// read as a move (batch round 14, lookup-errors-treated-as-absence).
	if mapped == p {
		if _, err := s.files.Lstat(filepath.Join(s.root, filepath.FromSlash(p))); err == nil {
			return p, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("pose: %s cannot be inspected: %w", p, err)
		}
	}
	// A review record the keyed migration moved is found by its id, in the
	// directory of its bundle, whose move the journal records; its content
	// answers to the seal that cites it (spec
	// pose-evidence-ledgers-keyed-by-scope R5).
	if keyed, ok, err := s.resolveByKeyedRule(p); err != nil {
		return "", err
	} else if ok {
		return keyed, nil
	}
	resolved, jerr := s.resolveThroughJournal(p, contentBound)
	var inheritedMissing *InheritedDestinationMissing
	if jerr == nil || !errors.Is(jerr, fs.ErrNotExist) || errors.As(jerr, &inheritedMissing) {
		return resolved, jerr
	}
	if mapped != p {
		if _, err := s.files.Lstat(filepath.Join(s.root, filepath.FromSlash(mapped))); err == nil {
			return mapped, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("pose: %s cannot be inspected: %w", mapped, err)
		}
	}
	return p, fs.ErrNotExist
}

// resolveThroughJournal follows p's chain in the journal; fs.ErrNotExist when
// the journal names no move of it.
func (s EvidenceLedger) resolveThroughJournal(p string, contentBound bool) (string, error) {
	entries, err := s.ReadRelocations()
	if err != nil {
		return "", err
	}
	bySource := map[string][]RelocationEntry{}
	for _, entry := range entries {
		bySource[entry.From] = append(bySource[entry.From], entry)
	}
	inherited := false
	next := func(current string) (RelocationEntry, bool, error) {
		inherited = false
		if moves := bySource[current]; len(moves) > 0 {
			for _, other := range moves[1:] {
				if other.To != moves[0].To || other.Digest != moves[0].Digest || other.Kind != moves[0].Kind {
					return RelocationEntry{}, false, fmt.Errorf("%w: %s", ErrRelocationConflict, current)
				}
			}
			return moves[0], true, nil
		}
		// A file under a moved directory moves with it; the deepest
		// directory wins.
		best := ""
		for from, moves := range bySource {
			if strings.HasPrefix(current, from+"/") && len(from) > len(best) && slices.ContainsFunc(moves, func(m RelocationEntry) bool { return m.Kind == "directory" }) {
				best = from
			}
		}
		if best == "" {
			return RelocationEntry{}, false, nil
		}
		dir := bySource[best]
		// Every record of the ancestor must be the same directory move: a
		// file and a directory declared for one source conflict (batch
		// review round 3, journal-conflicting-directory-kind).
		for _, other := range dir[1:] {
			if other.To != dir[0].To || other.Kind != dir[0].Kind || other.Digest != dir[0].Digest {
				return RelocationEntry{}, false, fmt.Errorf("%w: %s", ErrRelocationConflict, best)
			}
		}
		inherited = true
		return RelocationEntry{From: current, To: dir[0].To + strings.TrimPrefix(current, best), Kind: "directory", Digest: RelocationDirectoryDigest}, true, nil
	}
	current, seen := p, map[string]bool{}
	fileDigest := ""
	lastInherited := false
	for {
		entry, ok, err := next(current)
		if err != nil {
			return "", err
		}
		if !ok {
			break
		}
		if seen[current] {
			return "", fmt.Errorf("pose: the relocation journal moves %s in a cycle", p)
		}
		// A chain is bounded (batch review F12).
		if len(seen) >= relocationMaxHops {
			return "", fmt.Errorf("pose: the relocation journal moves %s more than %d times", p, relocationMaxHops)
		}
		seen[current] = true
		if entry.Kind == "" {
			// Every file hop moves the same content (batch review,
			// chain-digest).
			// A path the engine rewrites holds new content between moves:
			// its hops are not held to one digest (batch round 23, N501).
			if contentBound && fileDigest != "" && entry.Digest != fileDigest {
				return "", fmt.Errorf("pose: %s was moved again with other content (%s, then %s)", p, fileDigest, entry.Digest)
			}
			fileDigest = entry.Digest
		}
		lastInherited = inherited
		current = entry.To
		// The journal is followed only while the path it reached is gone
		// (D2): a move back to a live path ends the chain there instead of
		// following that path's own earlier move into a cycle (batch round
		// 20, N3).
		if _, err := s.files.Lstat(filepath.Join(s.root, filepath.FromSlash(current))); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("pose: %s cannot be inspected: %w", current, err)
		}
	}
	if current == p {
		return p, fs.ErrNotExist
	}
	if fileDigest == "" || !contentBound {
		if err := ValidateArtifactPathIn(s.files, s.root, current, false); err != nil {
			return "", err
		}
		// The destination of a directory move is held to the file policy
		// the callers read with (batch review round 3,
		// journal-directory-target-type).
		info, err := s.files.Lstat(filepath.Join(s.root, filepath.FromSlash(current)))
		if errors.Is(err, fs.ErrNotExist) {
			// A path that moved only with its directory, with no record of
			// its own, may have left it later (a fragment a release
			// archived): its absence is the caller's to resolve, at the
			// destination it would have had (batch round 16 of
			// pose-instance-layout-migrator, N14).
			if lastInherited {
				return current, &InheritedDestinationMissing{From: p, To: current}
			}
			return "", fmt.Errorf("%w: %s moved to %s", ErrRelocationDestinationMissing, p, current)
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() || info.Size() > relocationContentMaxBytes {
			return "", fmt.Errorf("pose: %s moved to %s, which is not a bounded regular file", p, current)
		}
		return current, nil
	}
	digest, err := digestConfined(s.files, s.root, current)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w: %s moved to %s", ErrRelocationDestinationMissing, p, current)
	}
	if err != nil {
		return "", err
	}
	if digest != fileDigest {
		return "", fmt.Errorf("pose: %s was moved to %s, whose content no longer matches the journal", p, current)
	}
	return current, nil
}

// recordDirectoryRelocationIn writes a directory entry into the journal
// directory dir through the one journal write, for the migrator, which
// writes into the journal's destination while the instance still declares
// the old layout.
func recordDirectoryRelocationIn(dir, root, from, to, operation string) error {
	commit, at, err := relocationStamp(root)
	if err != nil {
		return err
	}
	_, err = publishRelocationEntry(root, dir, RelocationEntry{SchemaVersion: relocationEntrySchema, From: from, To: to, Digest: RelocationDirectoryDigest, Operation: operation, At: at, Kind: "directory", Commit: commit})
	return err
}

// recordFileRelocationIn writes a file entry the same way.
func recordFileRelocationIn(dir, root, from, to, operation string) error {
	digest, err := digestConfined(NativeFiles(), root, to)
	if err != nil {
		return err
	}
	commit, at, err := relocationStamp(root)
	if err != nil {
		return err
	}
	_, err = publishRelocationEntry(root, dir, RelocationEntry{SchemaVersion: relocationEntrySchema, From: from, To: to, Digest: digest, Operation: operation, At: at, Commit: commit})
	return err
}

// enclosingGitEntry names the .git entry of root or of its nearest ancestor
// that has a repository one, "" when none does.
func enclosingGitEntry(root string) string {
	if physical, err := filepath.EvalSymlinks(root); err == nil && physical != root {
		if entry := gitEntryAbove(physical); entry != "" {
			return entry
		}
	}
	return gitEntryAbove(root)
}

func gitEntryAbove(root string) string {
	dir, err := filepath.Abs(root)
	if err != nil {
		return ""
	}
	for {
		// A .git file (a worktree's or submodule's gitdir link) or a .git
		// directory holding HEAD; an empty .git directory is no repository.
		candidate := filepath.Join(dir, ".git")
		if info, err := os.Lstat(candidate); err == nil {
			// A .git link to a repository directory or gitdir file is a
			// repository too: the lock must not split from the writers Git
			// serializes there (batch round 29, Cache14LockAlias). A dangling
			// link is still a repository entry, refused rather than ignored.
			if info.Mode()&fs.ModeSymlink != 0 {
				target, terr := os.Stat(candidate)
				if terr != nil || target.Mode().IsRegular() {
					return candidate
				}
				if target.IsDir() {
					if _, err := os.Stat(filepath.Join(candidate, "HEAD")); err == nil {
						return candidate
					}
				}
			}
			if info.Mode().IsRegular() {
				return candidate
			}
			if info.IsDir() {
				if _, err := os.Lstat(filepath.Join(candidate, "HEAD")); err == nil {
					return candidate
				}
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// openCheckedEntry opens a journal or relocation file whose type was just
// checked. On the native files it neither follows a final link nor waits on
// a FIFO or device that replaced the checked file, so the caller's identity
// check refuses the replacement instead of blocking on it (batch round 28,
// JournalObjectBinding).
func openCheckedEntry(files Files, full string) (fs.File, error) {
	if IsNativeFiles(files) {
		return openRegularNoFollow(layoutPath(full))
	}
	return files.Open(full)
}
