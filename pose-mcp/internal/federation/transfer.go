package federation

import (
	"bytes"
	"fmt"
	"github.com/harne8/pose-mcp/internal/core"
	"os"
	"path/filepath"
)

func WriteExclusive(path string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return specTransferError("path-escape")
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			previous, readErr := os.ReadFile(path)
			if readErr == nil && bytes.Equal(previous, raw) {
				return nil
			}
			return specTransferError("append-only-record-conflict")
		}
		return err
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func WriteFile(path string, raw []byte, expectedCurrentDigest string) error {
	expectedAfterDigest := core.DigestHex(raw)
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
			return specTransferError("path-escape")
		}
		current, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		currentDigest := core.DigestHex(current)
		if currentDigest == expectedAfterDigest {
			return nil
		}
		if expectedCurrentDigest == "" || currentDigest != expectedCurrentDigest {
			return specTransferError("compare-and-swap-conflict")
		}
	} else if os.IsNotExist(err) {
		if expectedCurrentDigest != "" {
			return specTransferError("compare-and-swap-conflict")
		}
	} else {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".pose-transfer-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func CreateDirectory(path string) error { return os.Mkdir(path, 0o755) }
func OpenLock(transfersDir string) (*os.File, error) {
	if err := os.MkdirAll(transfersDir, 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(transfersDir, ".authority-transfer.lock"), os.O_CREATE|os.O_RDWR, 0o644)
}
func specTransferError(code string) error { return fmt.Errorf("spec-transfer: %s", code) }
