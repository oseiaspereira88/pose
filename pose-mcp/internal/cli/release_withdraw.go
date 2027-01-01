package cli

import (
	"io"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// cmdReleaseWithdraw records that a prepared cut the project passed will
// never be tagged (spec pose-check-warnings-are-real R5).
func cmdReleaseWithdraw(root string, args []string, stdout, stderr io.Writer) int {
	usage := "Usage: pose release withdraw --version vX.Y.Z --reason <text>"
	version, found, err := releaseArg(args, "--version")
	if err != nil || !found {
		return usageError(stderr, usage)
	}
	reason, found, err := releaseArg(args, "--reason")
	if err != nil || !found || strings.TrimSpace(reason) == "" || len(args) != 4 {
		return usageError(stderr, usage)
	}
	r := render(stdout, stderr)
	if posemodel.ValidateReleaseVersion(version) != nil {
		r.Failure("pose release withdraw: " + version + " is not a release version")
		return 2
	}
	if err := posemodel.ReleaseChecks(posemodel.Store{Root: root}).Withdraw(version, reason); err != nil {
		r.Failure("pose release withdraw: " + err.Error())
		return 1
	}
	r.ContractLine("release.withdrawn=" + version)
	return 0
}
