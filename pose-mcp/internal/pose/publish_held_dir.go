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
	// edited in place between its check and the rename is caught, and that
	// publication is undone, never staged again (batch round 36, relocation
	// Stage18; batch round 45, Retry24; batch round 47, Docs26).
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
	// One attempt: a publication that fails its check is undone, never
	// published again, since another writer's result may reach the name
	// while a second one is staged (batch round 45, relocation Retry24).
	if staged, perr := publishOnceInHeldDir(dir, target, data, perm); perr != nil {
		err = perr
	} else {
		ours = append(ours, staged)
		if beforeHeldDirVerify != nil {
			beforeHeldDirVerify(dir, base)
		}
		// Hold the prior generation through the durability barrier. A first
		// publication has no predecessor to restore and retains its existing
		// published-but-unconfirmed contract.
		err = errors.New("pose: what was published at " + target + " is not what was written")
		if publishedIs(dir, base, staged, data) {
			if syncErr := syncHeldDir(dir, target); syncErr != nil {
				if backup == "" {
					return syncErr
				}
				err = fmt.Errorf("pose: directory sync failed before confirmation of %s: %v", target, syncErr)
			} else if publishedIs(dir, base, staged, data) {
				if backup != "" && asideIsPrior() {
					dir.Remove(backup)
				}
				return nil
			}
		}
	}
	isOurs := func(info fs.FileInfo) bool {
		for _, o := range ours {
			if os.SameFile(info, o) {
				return true
			}
		}
		return false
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
		claim, why := takeBackHeldDirName(dir, base, isOurs)
		if claim == "" {
			// Another writer's result is at the name, or one this call
			// cannot prove its own: it is not overwritten with the older
			// one, and the older one is kept aside, not removed (batch
			// round 43, relocation Ownership22).
			return fmt.Errorf("%w; %s; the result there before is kept at %s", err, why, backup)
		}
		defer removeHeldDirClaim(dir, claim, isOurs)
		// The prior result is linked back, never renamed over the name: a
		// writer's result put there after the claim stays (batch round 44,
		// relocation Undo23).
		if lerr := dir.Link(backup, base); lerr != nil {
			return fmt.Errorf("%w; the result there before could not be put back from %s: %v", err, backup, lerr)
		}
		if asideIsPrior() {
			dir.Remove(backup)
		}
		return fmt.Errorf("%w; the result there before was put back", err)
	default:
		// Nothing was there before: a published object that is not what
		// was written is taken from the name first and removed only when
		// it is one this call put there.
		claim, why := takeBackHeldDirName(dir, base, isOurs)
		if claim != "" {
			removeHeldDirClaim(dir, claim, isOurs)
		} else if why != "" {
			return fmt.Errorf("%w; %s", err, why)
		}
	}
	return err
}

// beforeHeldDirVerify runs, in tests, between a publication's rename and
// its check; afterHeldDirClaim once an undo took the name back.
var beforeHeldDirVerify, afterHeldDirClaim func(dir *os.Root, base string)

// takeBackHeldDirName renames what is at base in dir to a fresh private
// claim and returns the claim when it is one of this call's own objects.
// What is not is put back by a link, which replaces nothing, and the
// reason says where it is (batch round 44, relocation Undo23).
func takeBackHeldDirName(dir *os.Root, base string, ours func(fs.FileInfo) bool) (string, string) {
	// A name that holds none of this call's objects is left untouched,
	// never renamed aside to be looked at (batch round 45, relocation
	// Undo24).
	if now, err := dir.Lstat(base); err != nil {
		return "", "nothing is at the name now"
	} else if !ours(now) {
		return "", "another result is at the name and is left as it is"
	}
	claim, err := freshHeldDirName(base)
	if err != nil {
		return "", "the name could not be taken back (" + err.Error() + ")"
	}
	if err := dir.Rename(base, claim); err != nil {
		return "", "nothing this call put there is at the name"
	}
	if afterHeldDirClaim != nil {
		afterHeldDirClaim(dir, base)
	}
	if now, err := dir.Lstat(claim); err == nil && ours(now) {
		return claim, ""
	}
	if err := dir.Link(claim, base); err != nil {
		return "", "another result was at the name and is left at " + claim + ", as the name was taken again meanwhile"
	}
	dir.Remove(claim)
	return "", "another result is at the name now and is left as it is"
}

// removeHeldDirClaim removes claim, while it is still one of this call's
// own objects.
func removeHeldDirClaim(dir *os.Root, claim string, ours func(fs.FileInfo) bool) {
	if now, err := dir.Lstat(claim); err == nil && ours(now) {
		dir.Remove(claim)
	}
}

// freshHeldDirName is a private name beside base, in the form an
// interrupted write is told by (batch round 35, relocation Temp17).
func freshHeldDirName(base string) (string, error) {
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	return "." + base + "." + strconv.FormatUint(binary.BigEndian.Uint64(nonce[:]), 10) + ".tmp", nil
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

// afterHeldDirMkdir is a test hook run after the private staging directory
// is made and before it is first looked at.
var afterHeldDirMkdir func(dir *os.Root, stage string)

// heldDirPrivate is a directory owned by this user with no access for
// others. Windows has no such mode bits, and FileOwnedByCurrentUser cannot
// read an owner there, so the check holds nothing on Windows: other
// accounts' access is the accepted limit L2, which pose doctor checks
// (batch round 48, relocation Comment27).
func heldDirPrivate(info fs.FileInfo) bool {
	if !info.IsDir() || !FileOwnedByCurrentUser(info) {
		return false
	}
	return runtime.GOOS == "windows" || info.Mode().Perm()&0o077 == 0
}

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
	// The staging file is made in a private directory of its own, created
	// for this write with no access for others, and both are named as an
	// interrupted write is told (batch round 35, relocation Temp17): its
	// name is no longer one any process beside it can swap by reaching the
	// target's directory (batch round 44, relocation Swap23).
	var stage string
	for range 16 {
		name, err := freshHeldDirName(base)
		if err != nil {
			return nil, err
		}
		err = dir.Mkdir(name, 0o700)
		if err == nil {
			stage = name
			break
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	if stage == "" {
		return nil, errors.New("pose: no staging name was free beside " + target)
	}
	if afterHeldDirMkdir != nil {
		afterHeldDirMkdir(dir, stage)
	}
	stageInfo, err := dir.Lstat(stage)
	if err != nil {
		return nil, err
	}
	sub, err := dir.OpenRoot(stage)
	if err != nil {
		return nil, err
	}
	defer sub.Close()
	stageHeld := func() bool {
		now, err := dir.Lstat(stage)
		opened, oerr := sub.Stat(".")
		return err == nil && oerr == nil && now.IsDir() && os.SameFile(now, stageInfo) && os.SameFile(opened, stageInfo)
	}
	// The private directory goes once empty, while it is still the one
	// made: one found not private is another's, and stays (batch round 47,
	// relocation Cleanup26).
	private := false
	defer func() {
		if private && stageHeld() {
			dir.Remove(stage)
		}
	}()
	if !stageHeld() {
		return nil, errors.New("pose: the staging directory of " + target + " changed before it was used; nothing was published")
	}
	// The directory held is the private one this write made: owned by this
	// user and closed to others. One another writer of the parent put at
	// the name between the Mkdir and the first look passes every identity
	// check, so it is told by its owner and access (batch round 46,
	// relocation Stage25).
	if opened, err := sub.Stat("."); err != nil || !heldDirPrivate(opened) {
		return nil, errors.New("pose: the staging directory of " + target + " is not this write's private directory; nothing was published")
	}
	private = true
	name := stage + "/" + stage
	staged, err := sub.OpenFile(stage, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	// Only the staging file this write created is removed on failure: a
	// replacement put at its name is not this write's (batch round 37,
	// relocation Clean19).
	created, _ := staged.Stat()
	published := false
	defer func() {
		if !published {
			if now, err := sub.Lstat(stage); err == nil && created != nil && os.SameFile(now, created) {
				sub.Remove(stage)
			}
		}
	}()
	_, err = staged.Write(data)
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
	if now, err := sub.Lstat(stage); err != nil || !stageHeld() || !os.SameFile(synced, now) || now.Size() != synced.Size() || !now.ModTime().Equal(synced.ModTime()) {
		published = true
		return nil, errors.New("pose: the staging file of " + target + " changed before it was published; nothing was published")
	}
	if beforeHeldDirRename != nil {
		beforeHeldDirRename(dir, name)
	}
	// The file is renamed out of the directory this write holds, never
	// through the staging directory's name, which a writer of the parent
	// could have replaced after the check (batch round 45, relocation
	// Swap24).
	if err := renameFromHeldDir(sub, stage, dir, base); err != nil {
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
