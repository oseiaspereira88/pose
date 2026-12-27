package cli

import (
	"io"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// The read-only, side-effect-free commands the MCP wrappers of the domain package
// run in process instead of spawning the binary (spec
// pose-common-domain-and-cli-mcp-handoff R1). The skills scanner also checks cancellation between skills.
// Check and lint-spec retain the process boundary for hard deadlines.
func init() {
	posemodel.RegisterSkillsGate(cmdSkillsCheckContext)
	posemodel.BindReadAdapters(posemodel.ReadAdapters{
		Suggest: func(root, taskType, domain, path string, out, err io.Writer) int {
			args := []string{taskType}
			if domain != "" {
				args = append(args, "--domain", domain)
			}
			if path != "" {
				args = append(args, "--path", path)
			}
			return cmdSuggest(root, append(args, "--json"), out, err)
		},
		Followups: func(root string, all bool, out, err io.Writer) int {
			scope := "--open"
			if all {
				scope = "--all"
			}
			return cmdFollowups(root, []string{scope, "--json"}, out, err)
		},
	})
}
