package pose

import (
	"github.com/harne8/pose-mcp/internal/delegation"
	"os"
)

func DelegationSessionVariables() []string { return delegation.DelegationSessionVariables() }
func withoutParentSession(env, unset []string) ([]string, []string) {
	return delegation.WithoutParentSession(env, unset, os.Environ())
}
