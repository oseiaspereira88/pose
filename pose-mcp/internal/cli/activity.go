package cli

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// An activity event the engine could not record is a warning on the
// process's stderr, never a failure of the command (spec
// pose-activity-events-journal R3). It is installed once: commands of the
// resident runtime run concurrently.
func init() {
	posemodel.SetActivityWarn(func(err error) { warnActivity(os.Stderr, err) })
}

// warnActivity tells that an activity event was not recorded; the operation
// that emitted it goes on (spec pose-activity-events-journal R3).
func warnActivity(stderr io.Writer, err error) {
	if err != nil {
		render(io.Discard, stderr).Hint("warning: " + err.Error())
	}
}

const activityUsage = "Usage: pose activity ls [--spec <slug>] [--since <RFC 3339 instant>] [--json]"

// cmdActivity lists the activity journal, the most recent first (spec
// pose-activity-events-journal R4).
func cmdActivity(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "ls" {
		return usageError(stderr, activityUsage)
	}
	var filter posemodel.ActivityFilter
	asJSON := false
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--json":
			asJSON = true
		case "--spec", "--since":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				render(io.Discard, stderr).Failure("pose activity ls: " + args[i] + " needs a value")
				return usageError(stderr, activityUsage)
			}
			value := args[i+1]
			i++
			if args[i-1] == "--spec" {
				filter.Spec = strings.TrimPrefix(value, "spec:")
				continue
			}
			at, err := time.Parse(time.RFC3339Nano, value)
			if err != nil {
				render(io.Discard, stderr).Failure("pose activity ls: --since must be an RFC 3339 instant, such as 2026-12-08T10:00:00Z")
				return 2
			}
			filter.Since = at
		default:
			return usageError(stderr, activityUsage)
		}
	}
	events, err := posemodel.ReadActivity(root, filter)
	if err != nil {
		render(io.Discard, stderr).Failure("pose activity ls: " + err.Error())
		return 1
	}
	if asJSON {
		if events == nil {
			events = []posemodel.ActivityEvent{}
		}
		return writeJSON(stdout, map[string]any{"schema": posemodel.ActivitySchema + "/list", "events": events})
	}
	out := render(stdout, stderr)
	if len(events) == 0 {
		out.Hint("no activity recorded")
		return 0
	}
	for _, e := range events {
		subject := e.Spec
		if subject == "" {
			subject = "-"
		}
		payload, _ := json.Marshal(e.Payload)
		if e.Payload == nil {
			payload = nil
		}
		out.Field(e.OccurredAt, strings.TrimSpace(strings.Join([]string{e.Kind, subject, e.Actor, e.Branch, shortHead(e.Head), string(payload)}, " ")))
	}
	return 0
}

func shortHead(head string) string {
	if len(head) > 12 {
		return head[:12]
	}
	return head
}
