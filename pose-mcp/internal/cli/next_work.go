package cli

import (
	"encoding/json"
	"fmt"
	pose "github.com/harne8/pose-mcp/internal/pose"
	"io"
)

func cmdNextWork(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "pose next implementation|review|spec:slug|review:scope [--claim --agent id] [--json]"
	if len(args) == 0 {
		return usageError(stderr, usage)
	}
	claim, asJSON := false, false
	agent := ""
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--json":
			asJSON = true
		case "--claim":
			claim = true
		case "--agent":
			i++
			if i >= len(args) || agent != "" {
				return usageError(stderr, usage)
			}
			agent = args[i]
		default:
			return usageError(stderr, usage)
		}
	}
	if claim && ((args[0] != "implementation" && args[0] != "review") || agent == "") {
		return usageError(stderr, "pose next implementation|review --claim --agent id")
	}
	s := cliGovernedStore(root)
	item, err := pose.WorkFor(s).NextWork(args[0])
	if err == nil && claim {
		item, err = pose.ClaimNextWork(s, item, agent)
	}
	if err != nil {
		writeContractLine(stderr, err.Error())
		return 1
	}
	if asJSON {
		if json.NewEncoder(stdout).Encode(item) != nil {
			return 1
		}
	} else {
		if item.ReviewClaim != "" {
			writeContractLine(stdout, fmt.Sprintf("review_claim=%s", item.ReviewClaim))
		}
		writeContractLine(stdout, fmt.Sprintf("action=%s scope=%s group=%v claimed=%t agent=%s expires_at=%s limits=%v open_requirements=%v reasons=%q\n%s", item.Action, item.Scope, item.Group, item.Claimed, item.Agent, item.ExpiresAt, item.Limits, item.Open, item.Reasons, item.Command))
	}
	return 0
}
