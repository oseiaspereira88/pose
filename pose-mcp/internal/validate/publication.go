package validate

import (
	"encoding/json"
	"fmt"
	"os"
	pathpkg "path"
	"path/filepath"
)

func MarshalResult(run any) ([]byte, error) {
	payload, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(payload, '\n'), nil
}
func NormalizeOutputPath(path string) string {
	if path == "" {
		return ""
	}
	return filepath.ToSlash(filepath.Clean(filepath.FromSlash(path)))
}

// PublishResult runs inside the caller's governance lease. Recheck policy
// before creating a directory and promote only through the verified handle.
func PublishResult(root, relative, expectedPolicyPath, configured string, run any, openDir func(string, string, bool) (*os.Root, error), before func(string), promote func(*os.Root, string, []byte) error) error {
	currentPath := NormalizeOutputPath(configured)
	if currentPath == "" || currentPath != expectedPolicyPath || currentPath != NormalizeOutputPath(relative) {
		return fmt.Errorf("configured delivery results path changed before publication; nothing was written")
	}
	payload, err := MarshalResult(run)
	if err != nil {
		return err
	}

	target := filepath.Join(root, filepath.FromSlash(currentPath))
	// The results directory is made and opened one component at a time
	// without following a link, and the path published through must
	// still name that directory: an authorized spelling whose parent is
	// a link to other files never redirects the write (batch round 33,
	// N1511).
	dir, err := openDir(root, pathpkg.Dir(currentPath), true)
	if err != nil {
		return fmt.Errorf("the results directory of %s cannot be opened without following a link: %w; nothing was written", currentPath, err)
	}
	defer dir.Close()
	held, herr := dir.Stat(".")
	named, nerr := os.Lstat(filepath.Dir(target))
	if herr != nil || nerr != nil || !os.SameFile(held, named) {
		return fmt.Errorf("the results directory of %s changed while it was opened; nothing was written", currentPath)
	}
	if before != nil {
		before(filepath.Dir(target))
	}
	// The staging file and the replacing rename go through the checked
	// handle, never by name (batch round 34, relocation N161).
	err = promote(dir, target, payload)
	return err
}
