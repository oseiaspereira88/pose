package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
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

const activityUsage = "Usage: pose activity ls [--spec <slug>] [--since <RFC 3339 instant>] [--json]\n       pose activity flush [--json]\n       pose activity status [--json]"

// cmdActivity lists the activity journal, the most recent first (spec
// pose-activity-events-journal R4).
func cmdActivity(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "mark-ready" {
		return cmdReadyMetric(root, args[1:], stdout, stderr)
	}
	if len(args) > 0 && (args[0] == "flush" || args[0] == "status") {
		return cmdActivityDelivery(root, args, stdout, stderr)
	}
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
				// A bad slug is a usage error, never an unfiltered
				// listing (batch round 19, J11).
				if err := posemodel.ValidateSlug(filter.Spec); err != nil {
					render(io.Discard, stderr).Failure("pose activity ls: --spec: " + err.Error())
					return 2
				}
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

// deliverActivityAfter delivers the journal after an operation; a sink that
// failed is a hint, never a failure (spec pose-activity-sink-delivery R3, R4).
func deliverActivityAfter(roots []string, stderr io.Writer) {
	// One deadline covers every root (R4).
	ctx, cancel := context.WithTimeout(context.Background(), posemodel.ActivityDeliveryDeadline)
	defer cancel()
	for _, root := range roots {
		statuses, err := posemodel.DeliverActivity(ctx, root, false)
		var busy *posemodel.ActivityDeliveryBusy
		if errors.As(err, &busy) {
			// Another process is delivering; it takes these events too.
			continue
		}
		if err != nil {
			warnActivity(stderr, err)
			continue
		}
		for _, s := range statuses {
			switch {
			case s.SaveError != "":
				// A cursor that was not saved is reported even after a
				// successful post (S09).
				render(io.Discard, stderr).Hint("activity sink " + s.Name + ": " + s.SaveError + "; the events may be delivered again")
			case s.StateError != "":
				render(io.Discard, stderr).Hint("activity sink " + s.Name + ": " + s.StateError)
			case s.Delivered == 0 && s.Pending > 0 && s.LastError != "" && s.Skipped == "":
				render(io.Discard, stderr).Hint("activity sink " + s.Name + " did not take " + fmt.Sprint(s.Pending) + " event(s): " + s.LastError + "; `pose activity status` shows it, `pose activity flush` retries")
			}
		}
	}
}

// cmdActivityDelivery is `pose activity flush` and `pose activity status`
// (R3).
func cmdActivityDelivery(root string, args []string, stdout, stderr io.Writer) int {
	asJSON := false
	for _, arg := range args[1:] {
		if arg != "--json" {
			return usageError(stderr, activityUsage)
		}
		asJSON = true
	}
	var statuses []posemodel.ActivitySinkStatus
	var err error
	if args[0] == "flush" {
		if os.Getenv(posemodel.ActivityDeliveryEnv) == "off" {
			render(io.Discard, stderr).Failure("pose activity flush: delivery is off in this run (" + posemodel.ActivityDeliveryEnv + "=off)")
			return 1
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		statuses, err = posemodel.DeliverActivity(ctx, root, true)
	} else {
		statuses, err = posemodel.ActivityDeliveryStatus(root)
	}
	if err != nil {
		render(io.Discard, stderr).Failure("pose activity " + args[0] + ": " + err.Error())
		return 1
	}
	if statuses == nil {
		statuses = []posemodel.ActivitySinkStatus{}
	}
	// One outcome for both formats (batch round 19, S07): a flush that left
	// a sink failed, or its cursor unsaved, fails.
	failed := false
	for _, s := range statuses {
		failed = failed || s.Failed()
	}
	code := 0
	if args[0] == "flush" && failed {
		code = 1
	}
	if asJSON {
		if rc := writeJSON(stdout, map[string]any{"schema": posemodel.ActivitySchema + "/delivery", "sinks": statuses}); rc != 0 {
			return rc
		}
		return code
	}
	out := render(stdout, stderr)
	if len(statuses) == 0 {
		out.Hint("no activity sink is declared (setting " + settingapi.SettingActivitySinks + ")")
		return 0
	}
	for _, s := range statuses {
		line := fmt.Sprintf("pending=%d", s.Pending)
		if s.Delivered > 0 {
			line += fmt.Sprintf(" delivered=%d", s.Delivered)
		}
		if s.LastSuccessAt != "" {
			line += " last_success=" + s.LastSuccessAt
		}
		if s.LastError != "" {
			line += " last_error=" + s.LastError
		}
		if s.SaveError != "" {
			line += " save_error=" + s.SaveError
		}
		if s.StateError != "" {
			line += " state_error=" + s.StateError
		}
		if s.Rejected > 0 {
			line += fmt.Sprintf(" rejected=%d (events outside the activity contract, never sent)", s.Rejected)
		}
		if s.NextAttemptAt != "" {
			line += " next_attempt=" + s.NextAttemptAt
		}
		out.Field("activity.sink."+s.Name, line)
	}
	return code
}
