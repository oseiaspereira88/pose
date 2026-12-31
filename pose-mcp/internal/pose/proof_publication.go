package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// Only evidence publications carry this precondition. Preview Files still
// receive a normal authoritative publication and never open a native writer.
type proofPublication struct {
	digest    string
	verify    func() error
	installed fs.FileInfo
}

func (e PublishExpectation) checkProof(data []byte) error {
	if e.proof == nil {
		return nil
	}
	if sha256Prefixed(data) != e.proof.digest {
		return ErrInstanceFileChanged
	}
	if e.proof.verify != nil {
		return e.proof.verify()
	}
	return nil
}

// An interrupted writer may have installed the whole file but never synced
// its directory. Even a byte-identical retry must finish both barriers.
func confirmProof(dir *os.Root, target string, data []byte, perm fs.FileMode, expect PublishExpectation) error {
	base := filepath.Base(target)
	f, info, exists, err := OpenRegularIn(dir, base, int64(len(data)))
	if err != nil || !exists || !publishedIs(dir, base, info, data) || (perm == 0600 && runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		if f != nil {
			f.Close()
		}
		return &PublishConflictError{Path: target, Expected: "absent or identical", Found: "different or unavailable"}
	}
	if PublishSyncHook != nil {
		err = PublishSyncHook("file", target)
	}
	if err == nil {
		err = syncExistingProof(dir, base, f, info)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return &PublishDurabilityError{Path: target, Err: err}
	}
	if err := syncHeldDir(dir, target); err != nil {
		return err
	}
	if !publishedIs(dir, base, info, data) {
		return &PublishDurabilityError{Path: target, Err: ErrInstanceFileChanged}
	}
	if err := expect.checkProof(data); err != nil {
		return err
	}
	if expect.proof != nil {
		expect.proof.installed = info
	}
	return nil
}

// Stream exactly the observed generation, even if a writer appends during
// the copy. Recheck the directory entry as well as the open descriptor.
func streamPrior(dir *os.Root, name string, info fs.FileInfo, dst io.Writer) (string, error) {
	f, opened, exists, err := OpenRegularIn(dir, name, info.Size())
	if err != nil {
		return "", err
	}
	if !exists {
		return "", fs.ErrNotExist
	}
	defer f.Close()
	if !os.SameFile(opened, info) {
		return "", ErrInstanceFileChanged
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h), io.LimitReader(f, info.Size()+1))
	if err != nil {
		return "", err
	}
	now, err := dir.Lstat(name)
	if err != nil || n != info.Size() || now.Size() != n || !os.SameFile(now, info) {
		return "", ErrInstanceFileChanged
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type priorProof struct {
	saved        fs.FileInfo
	name, digest string
}

func (p priorProof) matches(dir *os.Root, name string, info fs.FileInfo) bool {
	d, err := streamPrior(dir, name, info, io.Discard)
	return err == nil && d == p.digest
}

func keepPriorProof(dir *os.Root, base string, prior fs.FileInfo) (priorProof, error) {
	p := priorProof{saved: prior}
	var err error
	p.name, err = heldDirLinkAside(dir, base)
	if linkUnsupported(err) {
		// The copy is private, exclusive and durable before any replacement.
		p.name, err = freshHeldDirName(base)
		if err != nil {
			return p, err
		}
		f, err := dir.OpenFile(p.name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return p, err
		}
		p.digest, err = streamPrior(dir, base, prior, f)
		if err == nil {
			err = f.Chmod(prior.Mode().Perm())
		}
		if err == nil {
			err = f.Sync()
		}
		if err == nil {
			p.saved, err = f.Stat()
		}
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return p, fmt.Errorf("copy previous proof: %w", err)
		}
	} else if err != nil {
		return p, err
	} else {
		p.digest, err = streamPrior(dir, base, prior, io.Discard)
		if err != nil {
			return p, err
		}
	}
	if !p.matches(dir, p.name, p.saved) {
		return p, ErrInstanceFileChanged
	}
	return p, syncProofDirectory(dir)
}

// Windows requires a writable handle for FlushFileBuffers. Reopen
// without truncation and confirm identity before flushing that handle.
func syncExistingProof(dir *os.Root, name string, f *os.File, info fs.FileInfo) error {
	if runtime.GOOS != "windows" {
		return f.Sync()
	}
	writable, err := dir.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer writable.Close()
	opened, err := writable.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(opened, info) {
		return ErrInstanceFileChanged
	}
	return writable.Sync()
}

func syncProofDirectory(dir *os.Root) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
