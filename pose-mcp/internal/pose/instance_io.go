package pose

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// betweenInstanceDirCheckAndOpen lets a test replace a component after it is
// checked and before it is opened.
var betweenInstanceDirCheckAndOpen func(comp string)

// InterleaveInstanceDirCheck installs f between each component's check and
// its opening, so a consumer in another package can be tested against a swap
// (batch round 26, Round7-consumer-coverage); it returns the function that
// removes it.
func InterleaveInstanceDirCheck(f func(comp string)) (restore func()) {
	betweenInstanceDirCheckAndOpen = f
	return func() { betweenInstanceDirCheckAndOpen = nil }
}

// OpenInstanceDir opens rel, a slash path under the project root, one
// component at a time and without following a link at any of them, and
// returns the confined handle every later read, staging file and rename of
// the operation goes through. A component that is a link, not a directory,
// or that changes between its check and its opening is refused; with create,
// a missing component is made (spec pose-instance-io-is-bound-to-the-checked-
// object R1).
func OpenInstanceDir(projectRoot, rel string, create bool) (*os.Root, error) {
	if !create {
		return walkInstanceDir(projectRoot, rel, nil)
	}
	return walkInstanceDir(projectRoot, rel, &instanceCreators{
		byName:       func(parent *os.Root, name string) error { return parent.Mkdir(name, 0755) },
		byDescriptor: createInstanceDirAt,
	})
}

// Readers supply no creation operations on either traversal path.
type instanceCreators struct {
	byName       func(*os.Root, string) error
	byDescriptor func(int, string) error
}

func walkInstanceDir(projectRoot, rel string, create *instanceCreators) (*os.Root, error) {
	clean := path.Clean(filepath.ToSlash(rel))
	if clean != "." && (path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../")) {
		return nil, fmt.Errorf("pose: %s is not inside the project", rel)
	}
	// Where the platform opens a directory by descriptor, every component
	// is opened from its parent's descriptor without following a link and
	// without blocking (batch round 28, IO9LinkTraversal and
	// IO9DirectoryOpenBlocks).
	if root, handled, err := openInstanceDirByDescriptor(projectRoot, clean, create); handled {
		return root, err
	}
	return openInstanceDirByName(projectRoot, clean, rel, create)
}

func openInstanceDirByName(projectRoot, clean, rel string, create *instanceCreators) (*os.Root, error) {
	cur, err := os.OpenRoot(projectRoot)
	if err != nil {
		return nil, err
	}
	if clean == "." {
		return cur, nil
	}
	for _, comp := range strings.Split(clean, "/") {
		info, err := cur.Lstat(comp)
		if errors.Is(err, fs.ErrNotExist) && create != nil {
			if merr := create.byName(cur, comp); merr != nil && !errors.Is(merr, fs.ErrExist) {
				cur.Close()
				return nil, merr
			}
			info, err = cur.Lstat(comp)
		}
		if err != nil {
			cur.Close()
			return nil, err
		}
		if info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
			cur.Close()
			return nil, fmt.Errorf("pose: %s: %s is not a directory of the project (a link or another kind of file)", rel, comp)
		}
		if betweenInstanceDirCheckAndOpen != nil {
			betweenInstanceDirCheckAndOpen(comp)
		}
		next, err := cur.OpenRoot(comp)
		cur.Close()
		if err != nil {
			// A component that passed its check and is gone at its opening
			// changed; it is never taken for an absent one (batch round 28,
			// IO9DisappearingDirectory).
			return nil, fmt.Errorf("pose: %s: %s changed while it was opened: %v", rel, comp, err)
		}
		opened, err := next.Stat(".")
		if err != nil || !os.SameFile(info, opened) {
			next.Close()
			return nil, fmt.Errorf("pose: %s: %s changed while it was opened", rel, comp)
		}
		cur = next
	}
	return cur, nil
}

// betweenRegularCheckAndOpen and betweenStageAndPublish let a test replace
// an entry after its check and before its use.
var (
	betweenRegularCheckAndOpen func(dir *os.Root, name string)
	betweenStageAndPublish     func(dir *os.Root, staging string)
)

// ErrInstanceFileChanged marks an instance file that was not the entry
// checked when it was opened: a writer acting on it must refuse, not take it
// for other content (batch round 30, IO11Ignore).
var ErrInstanceFileChanged = errors.New("pose: an instance file changed while it was opened")

// OpenRegularIn opens name in dir without blocking and without following a
// link, and returns it with the opened descriptor's stat when it is a regular
// file of at most limit bytes (R2). exists is false only when there is no
// entry. The caller reads it bounded and closes it.
func OpenRegularIn(dir *os.Root, name string, limit int64) (f *os.File, info os.FileInfo, exists bool, err error) {
	// The entry is checked without following it before it is opened, and
	// the opened descriptor must be that entry: the confined open retries a
	// final link with its target, so a link is refused here (batch round
	// 28, IO9LinkTraversal).
	checked, err := dir.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, false, nil
	}
	if err != nil {
		return nil, nil, true, err
	}
	if !checked.Mode().IsRegular() {
		return nil, checked, true, fmt.Errorf("pose: %s is not a regular file of at most %d bytes", name, limit)
	}
	if betweenRegularCheckAndOpen != nil {
		betweenRegularCheckAndOpen(dir, name)
	}
	f, err = openReviewRootFile(dir, name)
	if err != nil {
		return nil, nil, true, fmt.Errorf("%w: %s: %v", ErrInstanceFileChanged, name, err)
	}
	info, err = f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, true, err
	}
	if !os.SameFile(checked, info) {
		f.Close()
		return nil, info, true, fmt.Errorf("%w: %s", ErrInstanceFileChanged, name)
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		f.Close()
		return nil, info, true, fmt.Errorf("pose: %s is not a regular file of at most %d bytes", name, limit)
	}
	return f, info, true, nil
}

// ReadRegularIn reads name in dir: opened without blocking and without
// following a link, its type and size taken from the opened descriptor, and
// never read past limit (R2). exists is false only when there is no entry.
func ReadRegularIn(dir *os.Root, name string, limit int64) (raw []byte, info os.FileInfo, exists bool, err error) {
	f, info, exists, err := OpenRegularIn(dir, name, limit)
	if f == nil {
		return nil, info, exists, err
	}
	defer f.Close()
	raw, err = io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, info, true, err
	}
	if int64(len(raw)) > limit {
		return nil, info, true, fmt.Errorf("pose: %s exceeds %d bytes", name, limit)
	}
	return raw, info, true, nil
}

// PublishIn replaces name in dir with data: a staging file created
// exclusively beside it, in the same handle, renamed over it. Neither the
// staging file nor the rename can be redirected out of the directory that
// was checked (R1).
func PublishIn(dir *os.Root, name string, data []byte, perm os.FileMode) error {
	return PublishInExpecting(dir, name, data, perm, PublishExpectation{})
}

// PublishInExpecting is PublishIn over what the writer read: with
// ExpectAbsent the file is created only if there is still none (a link of
// the staged file, refused when the name exists), and with ExpectDigest it
// replaces only bytes with that digest, compared after staging, so an edit
// made while the new bytes were written is never overwritten; either
// refusal is a *PublishConflictError and publishes nothing. The staging
// name must still be the file staged when it is published, and the
// directory is synced after, so a published file is durable or the error
// says it may not be (batch round 30, IO11Conflict, IO11Stage and
// IO11Sync).
func PublishInExpecting(dir *os.Root, name string, data []byte, perm os.FileMode, expect PublishExpectation) error {
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	// Named as IsPublisherStaging recognizes, so an interrupted publication
	// is not taken for a user change.
	staging := "." + name + "." + strconv.FormatUint(binary.BigEndian.Uint64(suffix[:]), 10) + ".tmp"
	f, err := dir.OpenFile(staging, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	// The mode asked for, whatever the umask, and the bytes on disk before
	// the rename publishes them.
	merr := f.Chmod(perm)
	serr := f.Sync()
	staged, ierr := f.Stat()
	cerr := f.Close()
	if werr != nil || merr != nil || serr != nil || ierr != nil || cerr != nil {
		dir.Remove(staging)
		return errors.Join(werr, merr, serr, ierr, cerr)
	}
	if betweenStageAndPublish != nil {
		betweenStageAndPublish(dir, staging)
	}
	if now, err := dir.Lstat(staging); err != nil || !os.SameFile(staged, now) {
		// The staging name no longer names the bytes synced: whatever is
		// there is not this write's, and is left alone.
		return fmt.Errorf("pose: the staging file of %s changed before it was published; nothing was published", name)
	}
	switch expect.Mode {
	case ExpectAbsent:
		if err := linkInstanceFile(dir, staging, name); err != nil {
			dir.Remove(staging)
			if errors.Is(err, fs.ErrExist) {
				return &PublishConflictError{Path: name, Expected: "absent", Found: "present"}
			}
			if !linkUnsupported(err) {
				return err
			}
			// Where the file system has no hard links, the name is created
			// exclusively in the checked directory and written, never
			// replacing what is there (batch round 31, Bound12Links).
			if err := publishExclusiveIn(dir, name, data, perm); err != nil {
				return err
			}
			break
		}
		dir.Remove(staging)
	case ExpectDigest:
		current, _, present, err := readPublishedForCompare(dir, name, int64(len(data))+publishCompareSlack)
		found := "absent"
		if present && err == nil {
			found = digestHex(current)
		} else if present && readFailedOnIO(err) {
			// A read the device failed is that failure, not other bytes: it
			// is returned as itself, never as a conflict a writer retries
			// (batch round 31, Bound12Read).
			dir.Remove(staging)
			return err
		} else if present {
			found = "unreadable"
		}
		if found != expect.Digest {
			dir.Remove(staging)
			return &PublishConflictError{Path: name, Expected: expect.Digest, Found: found}
		}
		fallthrough
	default:
		if err := dir.Rename(staging, name); err != nil {
			dir.Remove(staging)
			return err
		}
	}
	if err := syncRootDir(dir); err != nil {
		return &PublishDurabilityError{Path: name, Err: err}
	}
	return nil
}

// publishCompareSlack bounds the read of the bytes a publication replaces
// beyond the size of what it writes.
const publishCompareSlack = 64 << 20

// syncRootDir syncs the directory a handle holds, through the handle.
func syncRootDir(dir *os.Root) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	if PublishSyncHook != nil {
		if err := PublishSyncHook("dir", dir.Name()); err != nil {
			return err
		}
	}
	d, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// InstanceIONotice receives, once per process, the statement that the
// instance files were checked by name and not through an opened descriptor:
// a platform without a descriptor-bound open says so on the operation that
// used the weaker check (spec pose-instance-io-is-bound-to-the-checked-object
// D1; batch round 23, IO4Windows). The CLI prints it as a hint.
var InstanceIONotice = func(text string) { fmt.Fprintln(os.Stderr, "[hint] "+text) }

// instanceIOPathCheckNotice is the statement a path-checked open discloses.
const instanceIOPathCheckNotice = "pose: on this platform the instance files are checked by name before and after opening, not bound to an opened descriptor; a swap between the two checks is refused, not prevented"

var instanceIONoticeOnce sync.Once

// noteInstanceIOPathCheck discloses, once, that an open was checked by name.
func noteInstanceIOPathCheck() {
	instanceIONoticeOnce.Do(func() { InstanceIONotice(instanceIOPathCheckNotice) })
}

// readPublishedForCompare reads the bytes a digest publication compares; a
// test replaces it to stand for a failing device.
var readPublishedForCompare = ReadRegularIn

// linkInstanceFile links staging to name in dir; a test replaces it to stand
// for a file system without hard links.
var linkInstanceFile = func(dir *os.Root, staging, name string) error { return dir.Link(staging, name) }

// publishExclusiveIn creates name in dir only if there is none, and writes
// and syncs data into it.
// statCreatedFile reads the identity of a file just created; a variable so
// a test can make it fail.
var statCreatedFile = (*os.File).Stat

func publishExclusiveIn(dir *os.Root, name string, data []byte, perm os.FileMode) error {
	f, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return &PublishConflictError{Path: name, Expected: "absent", Found: "present"}
		}
		return err
	}
	created, ierr := statCreatedFile(f)
	if ierr != nil {
		// Without the identity of what it created, the call could neither
		// remove a cut record safely nor tell it from another file: it
		// stops before writing, and says the name may hold the empty file
		// it created (batch round 33, Publish14).
		f.Close()
		return fmt.Errorf("the identity of the newly created %s could not be read, so nothing was written; an empty file this call created may remain at the name and can be removed once no other writer uses it: %w", name, ierr)
	}
	n, werr := f.Write(data)
	if werr == nil && n != len(data) {
		werr = io.ErrShortWrite
	}
	if werr != nil {
		// A write cut short leaves no partial record behind: the name is
		// removed only while it is still the file this call created (batch
		// round 32, Publish13).
		f.Close()
		if now, err := dir.Lstat(name); err == nil && os.SameFile(created, now) {
			dir.Remove(name)
		}
		return werr
	}
	// The whole record is at its name: from here a failure is one of
	// durability, and the record stays published.
	serr := error(nil)
	if PublishSyncHook != nil {
		serr = PublishSyncHook("exclusive", name)
	}
	if serr == nil {
		serr = f.Sync()
	}
	cerr := f.Close()
	if err := errors.Join(serr, cerr); err != nil {
		return &PublishDurabilityError{Path: name, Err: err}
	}
	return nil
}

// readFailedOnIO reports a read that failed for another reason than the
// entry being something else than the regular file expected: an I/O error
// of the device, a permission refused.
func readFailedOnIO(err error) bool {
	return err != nil && !errors.Is(err, ErrInstanceFileChanged) && (errors.Is(err, syscall.EIO) || errors.Is(err, fs.ErrPermission))
}
