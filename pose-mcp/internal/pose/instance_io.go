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
	"strconv"
	"strings"
	"sync"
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
	cur, err := os.OpenRoot(projectRoot)
	if err != nil {
		return nil, err
	}
	clean := path.Clean(filepath.ToSlash(rel))
	if clean == "." {
		return cur, nil
	}
	if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		cur.Close()
		return nil, fmt.Errorf("pose: %s is not inside the project", rel)
	}
	for _, comp := range strings.Split(clean, "/") {
		info, err := cur.Lstat(comp)
		if errors.Is(err, fs.ErrNotExist) && create {
			if merr := cur.Mkdir(comp, 0o755); merr != nil && !errors.Is(merr, fs.ErrExist) {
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
			return nil, err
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

// OpenRegularIn opens name in dir without blocking and without following a
// link, and returns it with the opened descriptor's stat when it is a regular
// file of at most limit bytes (R2). exists is false only when there is no
// entry. The caller reads it bounded and closes it.
func OpenRegularIn(dir *os.Root, name string, limit int64) (f *os.File, info os.FileInfo, exists bool, err error) {
	f, err = openReviewRootFile(dir, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, false, nil
	}
	if err != nil {
		return nil, nil, true, err
	}
	info, err = f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, true, err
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
	cerr := f.Close()
	if werr != nil || cerr != nil {
		dir.Remove(staging)
		return errors.Join(werr, cerr)
	}
	if err := dir.Rename(staging, name); err != nil {
		dir.Remove(staging)
		return err
	}
	return nil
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
