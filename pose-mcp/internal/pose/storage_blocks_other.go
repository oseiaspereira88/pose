//go:build !unix

package pose

import "os"

func storageBlocks(os.FileInfo) (int64, bool) { return 0, false }

func releasedBlocks(os.FileInfo) (int64, bool) { return 0, false }
