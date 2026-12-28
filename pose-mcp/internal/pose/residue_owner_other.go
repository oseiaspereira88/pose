//go:build !unix && !windows

package pose

import "os"

// ExclusiveResidueFile preserves records when ownership cannot be established.
func ExclusiveResidueFile(*os.File) bool { return false }
