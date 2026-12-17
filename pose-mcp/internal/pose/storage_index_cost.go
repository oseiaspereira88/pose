package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
)

// reusableIndexProjection only saves a rename of an existing tracked file.
// Never share an inode with an immutable generation, rely on a timestamp, or
// read through a projected view to decide what to skip. When metadata or the
// native read is unavailable, keep the original publication path.
func reusableIndexProjection(files Files, path string, want IndexGenerationFile) bool {
	if guard, ok := files.(*governanceGuardFiles); ok {
		files = guard.Files
	}
	if _, ok := files.(nativeFiles); !ok {
		return false
	}
	info, err := files.Lstat(path)
	if err != nil || !ordinaryProjection(info, want) {
		return false
	}
	file, err := openRegularNoFollow(layoutPath(path))
	if err != nil {
		return false
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) || !ordinaryProjection(opened, want) {
		return false
	}
	// Bound both the read and the working set even for a large delivery graph.
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(file, int64(want.Bytes)+1))
	if err != nil || n != int64(want.Bytes) || "sha256:"+hex.EncodeToString(h.Sum(nil)) != want.SHA256 {
		return false
	}
	current, err := files.Lstat(path)
	return err == nil && os.SameFile(opened, current) && ordinaryProjection(current, want)
}

func ordinaryProjection(info os.FileInfo, want IndexGenerationFile) bool {
	links, known := physicalLinkCount(info)
	return known && links == 1 && info.Mode() == 0o644 && info.Size() == int64(want.Bytes) && FileOwnedByCurrentUser(info)
}
