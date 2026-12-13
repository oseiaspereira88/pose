package pose

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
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
	base := filepath.Base(target)
	var staged *os.File
	var name string
	for range 16 {
		var nonce [8]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return err
		}
		name = "." + base + "." + hex.EncodeToString(nonce[:]) + ".tmp"
		f, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			staged = f
			break
		}
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	if staged == nil {
		return errors.New("pose: no staging name was free beside " + target)
	}
	published := false
	defer func() {
		if !published {
			dir.Remove(name)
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
	if cerr := staged.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if PublishFault != nil {
		if err := PublishFault(target); err != nil {
			return err
		}
	}
	if err := dir.Rename(name, base); err != nil {
		return err
	}
	published = true
	if PublishSyncHook != nil {
		if err := PublishSyncHook("dir", target); err != nil {
			return &PublishDurabilityError{Path: target, Err: err}
		}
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
