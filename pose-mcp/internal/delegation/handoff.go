package delegation

import (
	"fmt"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

// HandoffRenderer is the version of the commands renderer a new handoff run
// records; a verifier renders a run's section with the version it recorded.
const HandoffRenderer = 2

// HandoffRenderers are the commands renderers by version; 0 is a run recorded
// before the version was, whose section any of the three renderers may have
// made (0ac1cb6 already rendered as version 2 without recording it).
var HandoffRenderers = map[int][]func([]DelegationEvent) []string{
	0:               {handoffCommands, handoffCommandsV1, handoffCommandsV0},
	HandoffRenderer: {handoffCommands},
}

// DelegationHandoffBound bounds the handoff section; what does not fit is
// cut, and the section says so.
const DelegationHandoffBound = 16 << 10

// Handoffable reports why a run cannot be handed off, or "" when it can (R1).
func Handoffable(r ReviewRun) string {
	switch r.Status {
	case ReviewRunInterrupted, ReviewRunFailed:
		return ""
	case ReviewRunCompleted:
		return "it completed: a concluded run is not handed off; start a new run with a reason"
	}
	return "it is " + r.Status
}

// RenderHandoffSection is the labelled section the handoff brief carries:
// derived only from the predecessor's recorded output and normalized events,
// so a verifier derives the same bytes.
func RenderHandoffSection(prior ReviewRun, events []DelegationEvent, eventsErr error) string {
	return renderHandoffSectionWith(prior, events, eventsErr, handoffCommands)
}

func renderHandoffSectionWith(prior ReviewRun, events []DelegationEvent, eventsErr error, render func([]DelegationEvent) []string) string {
	var b strings.Builder
	cause := prior.Status
	if prior.Interruption != nil {
		cause += ", " + prior.Interruption.Cause
	} else if prior.Failure != "" {
		cause += ", " + firstLine(prior.Failure)
	}
	fmt.Fprintf(&b, "\n## Handoff from run %s (%s, %s)\n\n", prior.RunID, prior.Adapter, cause)
	b.WriteString("The run above stopped before it concluded and you continue its task. What follows is what it recorded. It is not a review, a verdict or evidence: re-verify anything you rely on, and conclude only from your own work.\n\n")
	partial := strings.TrimSpace(prior.Output)
	fmt.Fprintf(&b, "### Partial final message (%s)\n\n", core.DigestBytes([]byte(prior.Output)))
	if partial == "" {
		b.WriteString("> (none)\n")
	}
	for _, line := range strings.Split(partial, "\n") {
		if partial != "" {
			b.WriteString("> " + line + "\n")
		}
	}
	b.WriteString("\n")
	commands := render(events)
	listed := strings.Join(commands, "\n")
	fmt.Fprintf(&b, "### Commands it ran (%s)\n\n", core.DigestBytes([]byte(listed)))
	switch {
	case eventsErr != nil:
		b.WriteString("> (its normalized events could not be read: " + eventsErr.Error() + ")\n")
	case prior.EventsDigest == "":
		b.WriteString("> (the run recorded no normalized events, so its commands are not known)\n")
	case len(commands) == 0:
		b.WriteString("> (none)\n")
	default:
		b.WriteString(listed + "\n")
	}
	section := b.String()
	if len(section) > DelegationHandoffBound {
		cut := DelegationHandoffBound
		for cut > 0 && !Utf8RuneStart(section[cut]) {
			cut--
		}
		section = section[:cut] + "\n\n> (this section was cut at " + fmt.Sprint(DelegationHandoffBound) + " bytes; the rest is in the predecessor's record)\n"
	}
	return section
}

// handoffCommands lists the commands a run made with their exit status. An
// output is paired with a call only when nothing else could have produced it:
// by a call identifier that names exactly one waiting call, or, without one,
// when exactly one call waits and none is owed an earlier ambiguous output.
// Anything else is listed with its status unknown rather than guessed (R3).
func handoffCommands(events []DelegationEvent) []string {
	type call struct {
		text string
		exit string
	}
	var calls []*call
	byID := map[string][]*call{} // waiting calls by identifier
	ambiguous := map[string]bool{}
	var anonymous []*call // waiting calls without an identifier
	// unclaimed counts outputs still owed to calls that became ambiguous:
	// until they arrive, no anonymous output is paired by elimination.
	unclaimed := 0
	waitingIdentified := func() int {
		n := 0
		for _, waiting := range byID {
			n += len(waiting)
		}
		return n
	}
	unknown := func(code string) {
		calls = append(calls, &call{text: "(an output whose command is not known)", exit: code})
	}
	for _, e := range events {
		switch e.Kind {
		case DelegationEventToolCall:
			c := &call{text: strings.ReplaceAll(strings.Join(strings.Fields(e.Text), " "), "`", "'"), exit: "unknown"}
			calls = append(calls, c)
			if e.Call == "" {
				anonymous = append(anonymous, c)
				continue
			}
			byID[e.Call] = append(byID[e.Call], c)
			if len(byID[e.Call]) > 1 {
				ambiguous[e.Call] = true
			}
		case DelegationEventToolOutput:
			code := "unknown"
			if e.ExitCode != nil {
				code = fmt.Sprint(*e.ExitCode)
			}
			if e.Call != "" {
				waiting := byID[e.Call]
				switch {
				case len(waiting) == 0:
					unknown(code)
				case ambiguous[e.Call]:
					// Several calls share the identifier: one of them ended,
					// which one is not known.
					unknown(code)
					byID[e.Call] = waiting[1:]
				default:
					waiting[0].exit = code
					delete(byID, e.Call)
				}
				continue
			}
			if len(anonymous) == 1 && waitingIdentified() == 0 && unclaimed == 0 {
				anonymous[0].exit = code
				anonymous = nil
				continue
			}
			// Several calls wait, or none: which command this output belongs
			// to is not known, and the anonymous calls it may answer stay
			// unknown.
			unknown(code)
			unclaimed += len(anonymous)
			anonymous = nil
			if unclaimed > 0 {
				unclaimed--
			}
		}
	}
	out := make([]string, 0, len(calls))
	for _, c := range calls {
		out = append(out, fmt.Sprintf("> `%s` → exit %s", c.text, c.exit))
	}
	return out
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

// AttemptContinuationBudget is what attempt of prior has spent and may spend:
// its ceiling is the resume budget of the agent that opened it, whichever agent
// continues it, so changing agents never widens it (spec
// pose-delegation-handoff R2, D1).
func AttemptContinuationBudget(runs []ReviewRun, prior ReviewRun, policy ReviewersPolicy) (int, time.Duration, int, time.Duration, error) {
	return ContinuationBudget(runs, prior.AttemptID, func(r ReviewRun) AttemptRun {
		return AttemptRun{AttemptID: r.AttemptID, SupersededBy: r.SupersededBy, StartedAt: r.StartedAt, EndedAt: r.EndedAt, Adapter: r.Adapter, Continues: r.Continues() != ""}
	}, func(agent string) (Limits, bool) {
		adapter, ok := policy.Adapters[agent]
		if !ok || adapter.Resume == nil {
			return Limits{}, ok
		}
		return Limits{MaxResumes: adapter.Resume.MaxResumes, MaxWallTime: adapter.Resume.MaxWallTime}, true
	})
}

func HandoffSectionMatching(run, prior ReviewRun, events []DelegationEvent, err error) string {
	for _, render := range HandoffRenderers[run.HandoffRenderer] {
		if section := renderHandoffSectionWith(prior, events, err, render); core.DigestBytes([]byte(section)) == run.HandoffDigest {
			return section
		}
	}
	return ""
}

// handoffCommandsV0 paired each output with the last call (eb4ad73).
func handoffCommandsV0(events []DelegationEvent) []string {
	var commands []string
	pending := ""
	for _, e := range events {
		switch e.Kind {
		case DelegationEventToolCall:
			pending = strings.Join(strings.Fields(e.Text), " ")
		case DelegationEventToolOutput:
			code := 0
			if e.ExitCode != nil {
				code = *e.ExitCode
			}
			if pending != "" {
				commands = append(commands, fmt.Sprintf("> `%s` → exit %d", strings.ReplaceAll(pending, "`", "'"), code))
				pending = ""
			}
		}
	}
	return commands
}

// handoffCommandsV1 paired by identifier and by a lone anonymous call, without
// counting identified calls still waiting (8b2da51).
func handoffCommandsV1(events []DelegationEvent) []string {
	type call struct {
		text string
		exit string
	}
	var calls []*call
	byID := map[string]*call{}
	var waiting []*call // calls with no identifier and no output yet
	// unclaimed counts outputs still owed to calls that became ambiguous:
	// until they arrive, no anonymous output is paired by elimination.
	unclaimed := 0
	for _, e := range events {
		switch e.Kind {
		case DelegationEventToolCall:
			c := &call{text: strings.ReplaceAll(strings.Join(strings.Fields(e.Text), " "), "`", "'"), exit: "unknown"}
			calls = append(calls, c)
			if e.Call != "" {
				byID[e.Call] = c
			} else {
				waiting = append(waiting, c)
			}
		case DelegationEventToolOutput:
			code := "unknown"
			if e.ExitCode != nil {
				code = fmt.Sprint(*e.ExitCode)
			}
			switch {
			case e.Call != "" && byID[e.Call] != nil:
				byID[e.Call].exit = code
				delete(byID, e.Call)
			case e.Call == "" && len(waiting) == 1 && unclaimed == 0:
				waiting[0].exit = code
				waiting = nil
			default:
				// Several calls wait, or the call was never recorded: which
				// command this output belongs to is not known, and the calls
				// it may answer stay unknown.
				calls = append(calls, &call{text: "(an output whose command is not known)", exit: code})
				if e.Call == "" {
					unclaimed += len(waiting)
					waiting = nil
					if unclaimed > 0 {
						unclaimed--
					}
				}
			}
		}
	}
	out := make([]string, 0, len(calls))
	for _, c := range calls {
		out = append(out, fmt.Sprintf("> `%s` → exit %s", c.text, c.exit))
	}
	return out
}
