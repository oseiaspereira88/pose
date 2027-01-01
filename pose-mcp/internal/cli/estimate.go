package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
	pose "github.com/harne8/pose-mcp/internal/pose"
)

func cmdEstimate(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "pose estimate [project|roadmap:slug|milestone:slug/id] [--previous-json JSON | --previous-checkout DIR] [--calibrate] [--json]"
	scope := "project"
	var prior *pose.Estimate
	var previous string
	asJSON, selected, calibrate := false, false, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			asJSON = true
		case "--calibrate":
			calibrate = true
		case "--previous-checkout":
			i++
			if previous != "" || prior != nil || i == len(args) || args[i] == "" || args[i][0] == '-' {
				return usageError(stderr, usage)
			}
			previous = args[i]
			if !filepath.IsAbs(previous) {
				previous = filepath.Join(root, previous)
			}
		case "--previous-json":
			i++
			if previous != "" || prior != nil || i == len(args) || len(args[i]) > 1<<20 || json.Unmarshal([]byte(args[i]), &prior) != nil || prior == nil {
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
	var e pose.Estimate
	var err error
	store := pose.Store{Root: root}
	if previous != "" {
		e, err = pose.EstimateFromCheckout(store, scope, previous, core.SystemClock().Now(), calibrate)
	} else {
		e, err = pose.FlowFor(store).EstimateThroughput(scope, core.SystemClock().Now(), prior, calibrate)
	}
	if err != nil {
		writeContractLine(stderr, err.Error())
		return 1
	}
	if asJSON {
		if json.NewEncoder(stdout).Encode(e) != nil {
			return 1
		}
	} else {
		writeContractLine(stdout, fmt.Sprintf("scope=%s as_of=%s work=%d history=%d distribution=%s changes=%v comparison=%s", scope, e.AsOf.Format(time.RFC3339), len(e.Work), e.History, e.Fallback, e.Changes, e.Comparison))
		if old := e.Reconstructed; old != nil {
			writeContractLine(stdout, fmt.Sprintf("previous_revision=%s previous_as_of=%s previous_work=%d", old.Revision, old.AsOf.Format(time.RFC3339), len(old.Work)))
		}
		date := func(at *time.Time) string {
			if at == nil {
				return "?"
			}
			return at.Format(time.DateOnly)
		}
		show := func(name string, f pose.Forecast) {
			writeContractLine(stdout, fmt.Sprintf("%s p50=%s p85=%s samples=%d weeks=%d backtests=%d within_p50=%d within_p85=%d unobserved_origins=%d unforecastable_origins=%d", name, date(f.P50), date(f.P85), f.Samples, f.Weeks, f.Backtests, f.Within50, f.Within85, f.Unobserved, f.Unforecastable))
		}
		show("implementation", e.Implementation)
		show("acceptance", e.Acceptance)
		if c := e.Calibration; c != nil {
			outcome := func(d *pose.ReplayedDelivery) string {
				if d == nil {
					return "?"
				}
				return fmt.Sprintf("%s/%s/%s", date(d.P50), date(d.P85), d.Outcome)
			}
			for _, o := range c.Origins {
				writeContractLine(stdout, fmt.Sprintf("calibration_origin=%s revision=%s work=%d implementation=%s acceptance=%s unavailable=%q", o.AsOf.Format(time.DateOnly), o.Revision, o.Work, outcome(o.Implementation), outcome(o.Acceptance), o.Unavailable))
			}
			for _, r := range []struct {
				name  string
				score pose.ReplayScore
			}{{"implementation", c.Implementation}, {"acceptance", c.Acceptance}} {
				writeContractLine(stdout, fmt.Sprintf("calibration %s within_p50=%d/%d within_p85=%d/%d", r.name, r.score.Within50, r.score.Scored50, r.score.Within85, r.score.Scored85))
			}
		}
	}
	return 0
}
