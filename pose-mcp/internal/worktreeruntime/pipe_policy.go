package worktreeruntime

import (
	"crypto/sha256"
	"fmt"
)

// Hash the namespace as data. Even a UNC path in the directory setting
// must not redirect the pipe to a remote host.
func pipeName(owner, namespace string) string {
	return fmt.Sprintf(`\\.\pipe\pose-%x`, sha256.Sum256([]byte(owner+"\x00"+namespace)))
}

// owner is the canonical OS token SID. Protect the DACL from inheritance.
func pipeSecurity(owner string) string {
	return "O:" + owner + "D:P(A;;GA;;;" + owner + ")"
}

func samePipePrincipal(owner, peer string) bool { return owner != "" && peer == owner }
