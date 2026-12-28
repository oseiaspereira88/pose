package cli

import (
	"encoding/json"
	"fmt"
	pose "github.com/harne8/pose-mcp/internal/pose"
	"io"
	"time"
)

func cmdEstimate(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "pose estimate [project|roadmap:slug|milestone:slug/id] [--previous-json JSON] [--json]"
	scope := "project"
	var prior *pose.Estimate
	asJSON, selected := false, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			asJSON = true
		case "--previous-json":
			i++
			if prior != nil || i == len(args) || len(args[i]) > 1<<20 || json.Unmarshal([]byte(args[i]), &prior) != nil || prior == nil {
				return usageError(stderr, usage)
			}
		default:
			if selected || args[i] == "" || args[i][0] == '-' {
				return usageError(stderr, usage)
			}
			scope = args[i]
			selected = true
		}
	}
	e, err := (pose.Store{Root: root}).EstimateThroughput(scope, time.Now(), prior)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if asJSON {
		if json.NewEncoder(stdout).Encode(e) != nil {
			return 1
		}
	} else {
		fmt.Fprintf(stdout, "scope=%s as_of=%s work=%d history=%d distribution=%s changes=%v\n", scope, e.AsOf.Format(time.RFC3339), len(e.Work), e.History, e.Fallback, e.Changes)
		date := func(at *time.Time) string {
			if at == nil {
				return "?"
			}
			return at.Format(time.DateOnly)
		}
		show := func(name string, f pose.Forecast) {
			fmt.Fprintf(stdout, "%s p50=%s p85=%s samples=%d weeks=%d backtests=%d within_p50=%d within_p85=%d\n", name, date(f.P50), date(f.P85), f.Samples, f.Weeks, f.Backtests, f.Within50, f.Within85)
		}
		show("implementation", e.Implementation)
		show("acceptance", e.Acceptance)
	}
	return 0
}
