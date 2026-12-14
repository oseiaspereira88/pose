package pose

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
)

// heldDirPublisher publishes a file inside a directory already opened and
// checked: the staging file and the replacing rename go through that
// handle, so the directory replaced by a link after its check never
// redirects them (batch round 34, relocation N161).
type heldDirPublisher interface {
	publishInHeldDir(dir *os.Root, target string, data []byte, perm fs.FileMode) error
}

// PublishThroughHeldDir publishes target, whose parent is dir, through the
// handle where files writes to disk, and through files' own Publish where it
// does not (a preview stages it).
func PublishThroughHeldDir(files Files, dir *os.Root, target string, data []byte, perm fs.FileMode) error {
	if p, ok := files.(heldDirPublisher); ok {
		return p.publishInHeldDir(dir, target, data, perm)
	}
	return files.Publish(target, data, perm, PublishAuthoritative, PublishExpectation{Mode: ExpectAny})
}

func (nativeFiles) publishInHeldDir(dir *os.Root, target string, data []byte, perm fs.FileMode) error {
	return publishInHeldDir(dir, target, data, perm)
}

func (f *governanceGuardFiles) publishInHeldDir(dir *os.Root, target string, data []byte, perm fs.FileMode) error {
	if err := f.writable(); err != nil {
		return err
	}
	return PublishThroughHeldDir(f.Files, dir, target, data, perm)
}

func (v *governanceRootVectorFiles) publishInHeldDir(dir *os.Root, target string, data []byte, perm fs.FileMode) error {
	f, err := v.forPath(target)
	if err != nil {
		return err
	}
	return PublishThroughHeldDir(f, dir, target, data, perm)
}

// publishInHeldDir stages data beside target's name inside dir, syncs it and
// renames it into place, all through dir; on failure only the staging file
// is removed.
func publishInHeldDir(dir *os.Root, target string, data []byte, perm fs.FileMode) error {
	// What is published is checked to be the bytes written, by identity and
	// content, through the name after the rename: a staging file swapped or
	// edited in place between its check and the rename is caught, and the
	// write is staged and published again over it (batch round 36,
	// relocation Stage18).
	//
	// The result there before is kept aside, by a hard link through dir,
	// until the publication is verified: a staging file edited on every
	// attempt leaves the prior result in place, not the bad bytes (batch
	// round 37, relocation Stage19).
	base := filepath.Base(target)
	backup := ""
	prior, perr := dir.Lstat(base)
	if perr == nil && prior.Mode().IsRegular() {
		// A result that cannot be kept aside is not replaced unprotected
		// (batch round 38, relocation Backup20).
		name, err := heldDirLinkAside(dir, base)
		if err != nil {
			return fmt.Errorf("pose: the result at %s could not be kept aside before it is replaced (%v); nothing was published", target, err)
		}
		backup = name
	}
	// The aside is the prior result only while it is that object: one
	// replaced meanwhile is neither restored nor removed.
	asideIsPrior := func() bool {
		now, err := dir.Lstat(backup)
		return err == nil && os.SameFile(now, prior)
	}
	var err error
	// Every object this call published at the name: what an error leaves
	// there is undone only when it is one of them, and a failed attempt
	// does not forget the last one (batch round 38, relocation Retry20 and
	// Restore20).
	var ours []fs.FileInfo
	ownsName := func() bool {
		now, lerr := dir.Lstat(base)
		if lerr != nil {
			return false
		}
		for _, o := range ours {
			if os.SameFile(now, o) {
				return true
			}
		}
		return false
	}
	for attempt := 0; attempt < 3; attempt++ {
		var staged fs.FileInfo
		staged, err = publishOnceInHeldDir(dir, target, data, perm)
		if err != nil {
			break
		}
		ours = append(ours, staged)
		if publishedIs(dir, base, staged, data) {
			if backup != "" && asideIsPrior() {
				dir.Remove(backup)
			}
			return syncHeldDir(dir, target)
		}
		err = errors.New("pose: what was published at " + target + " is not what was written")
	}
	switch {
	case backup != "" && !asideIsPrior():
		return fmt.Errorf("%w; the result there before, kept aside at %s, was replaced and is not put back", err, backup)
	case backup != "":
		if now, lerr := dir.Lstat(base); lerr == nil && os.SameFile(now, prior) {
			// Nothing replaced the result: the aside goes.
			dir.Remove(backup)
			return err
		}
		if !ownsName() {
			// Another writer's result is at the name, or one this call
			// cannot prove its own: it is not overwritten with the older
			// one, and the older one is kept aside, not removed (batch
			// round 43, relocation Ownership22).
			return fmt.Errorf("%w; another result is at the name now and is left as it is; the result there before is kept at %s", err, backup)
		}
		if rerr := dir.Rename(backup, base); rerr != nil {
			return fmt.Errorf("%w; the result there before could not be put back from %s: %v", err, backup, rerr)
		}
		return fmt.Errorf("%w; the result there before was put back", err)
	case ownsName():
		// Nothing was there before: a published object that is not what
		// was written is removed, when it is still one this call put
		// there.
		dir.Remove(base)
	}
	return err
}

// heldDirLinkAside is linkAsideInHeldDir; a test makes it fail.
var heldDirLinkAside = linkAsideInHeldDir

// linkAsideInHeldDir links name to a fresh private name in dir and returns
// it.
func linkAsideInHeldDir(dir *os.Root, name string) (string, error) {
	for range 16 {
		var nonce [8]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return "", err
		}
		aside := "." + name + "." + strconv.FormatUint(binary.BigEndian.Uint64(nonce[:]), 10) + ".tmp"
		err := dir.Link(name, aside)
		if err == nil {
			return aside, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", errors.New("pose: no name was free beside " + name)
}

// publishedIs reports whether name in dir is the staged file with data.
func publishedIs(dir *os.Root, name string, staged fs.FileInfo, data []byte) bool {
	// Opened without blocking: a FIFO put at the name never stalls the
	// check (batch round 37, relocation Fifo19).
	f, err := dir.OpenFile(name, os.O_RDONLY|openNonBlockFlag, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(info, staged) || info.Size() != int64(len(data)) {
		return false
	}
	now, err := dir.Lstat(name)
	if err != nil || !os.SameFile(now, info) {
		return false
	}
	got, err := io.ReadAll(io.LimitReader(f, int64(len(data))+1))
	return err == nil && bytes.Equal(got, data)
}

// beforeHeldDirRename runs, in tests, between the staging file's last check
// and its rename.
var beforeHeldDirRename func(dir *os.Root, staging string)

// afterHeldDirRename runs, in tests, between the rename and the look at
// what it put at the name.
var afterHeldDirRename func(dir *os.Root, base string)

// publishOnceInHeldDir stages data and renames it into place, and returns
// the staged file's identity.
//
// Only the staged file is this call's own at the name. Whatever else is
// there after the rename, a replacement of the staging file before it or
// another writer's result after it, cannot be told apart: it is never
// undone, and the publication stops there without another attempt over it
// (batch round 42, relocation Swap21; batch round 43, relocation
// Ownership22).
func publishOnceInHeldDir(dir *os.Root, target string, data []byte, perm fs.FileMode) (fs.FileInfo, error) {
	base := filepath.Base(target)
	var staged *os.File
	var name string
	for range 16 {
		var nonce [8]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return nil, err
		}
		// A decimal suffix: the index tells an interrupted write by its
		// digits (batch round 35, relocation Temp17).
		name = "." + base + "." + strconv.FormatUint(binary.BigEndian.Uint64(nonce[:]), 10) + ".tmp"
		f, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			staged = f
			break
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	if staged == nil {
		return nil, errors.New("pose: no staging name was free beside " + target)
	}
	// Only the staging file this write created is removed on failure: a
	// replacement put at its name is not this write's (batch round 37,
	// relocation Clean19).
	created, _ := staged.Stat()
	published := false
	defer func() {
		if !published {
			if now, err := dir.Lstat(name); err == nil && created != nil && os.SameFile(now, created) {
				dir.Remove(name)
			}
		}
	}()
	_, err := staged.Write(data)
	if err == nil {
		err = staged.Chmod(perm)
	}
	if err == nil && PublishSyncHook != nil {
		err = PublishSyncHook("file", target)
	}
	if err == nil {
		err = staged.Sync()
	}
	var synced fs.FileInfo
	if err == nil {
		synced, err = staged.Stat()
	}
	if cerr := staged.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	if PublishFault != nil {
		if err := PublishFault(target); err != nil {
			return nil, err
		}
	}
	// The staging name must still name the bytes synced: one replaced
	// after the close, by another file or a link, is not this write's and
	// is never renamed over the target, nor removed (batch round 35,
	// relocation Stage17; as instance_io.go does).
	if now, err := dir.Lstat(name); err != nil || !os.SameFile(synced, now) || now.Size() != synced.Size() || !now.ModTime().Equal(synced.ModTime()) {
		published = true
		return nil, errors.New("pose: the staging file of " + target + " changed before it was published; nothing was published")
	}
	if beforeHeldDirRename != nil {
		beforeHeldDirRename(dir, name)
	}
	if err := dir.Rename(name, base); err != nil {
		return nil, err
	}
	published = true
	if afterHeldDirRename != nil {
		afterHeldDirRename(dir, base)
	}
	if landed, err := dir.Lstat(base); err != nil || !os.SameFile(landed, synced) {
		return nil, &heldDirUncertainError{target: target}
	}
	return synced, nil
}

// heldDirUncertainError is a rename whose result at the name is not the
// staged file.
type heldDirUncertainError struct{ target string }

func (e *heldDirUncertainError) Error() string {
	return "pose: what is at " + e.target + " after the rename is not the file this write staged; it is left as it is"
}

// syncHeldDir makes a publication in dir durable.
func syncHeldDir(dir *os.Root, target string) error {
	if PublishSyncHook != nil {
		if err := PublishSyncHook("dir", target); err != nil {
			return &PublishDurabilityError{Path: target, Err: err}
		}
	}
	// A directory is not synced on Windows, where FlushFileBuffers on a
	// read-only directory handle fails every publication (batch round 35,
	// relocation Sync17; as syncRootDir does).
	if runtime.GOOS == "windows" {
		return nil
	}
	held, err := dir.Open(".")
	if err == nil {
		err = held.Sync()
		held.Close()
	}
	if err != nil {
		return &PublishDurabilityError{Path: target, Err: err}
	}
	return nil
}
