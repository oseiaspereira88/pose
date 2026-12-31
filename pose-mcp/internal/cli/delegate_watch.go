package cli

// pose delegate watch (spec pose-delegated-review-completion-signal R9–R12).
// An attempt is shown as one task: the runs it recorded are replayed first,
// with a marker where a run resumed another, and a running attempt is then
// followed through the live events its process writes, until the record is
// published. Colours follow the terminal profile: none when the output is not
// a terminal or NO_COLOR is set.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/core"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

const (
	delegateWatchSchema = "pose.delegate.watch/v1"
	delegateWatchStep   = 300 * time.Millisecond
	delegateWatchLines  = 12
)

// Seams the tests replace: whether a person is at a terminal, what they type,
// and the picker command.
var (
	delegateInteractive           = func() bool { return cliout.IsTerminal(os.Stdout) && cliout.IsTerminal(os.Stdin) }
	delegateStdin       io.Reader = os.Stdin
	delegatePicker                = "fzf"
)

func cmdDelegateWatch(root string, args []string, stdout, stderr io.Writer) int {
	f, problem := parseDelegateFlags(args, "-v", "--lines", "--no-follow", "--refresh")
	if problem == "" && len(f.positional) > 1 {
		problem = tr("one run reference at most", "no máximo uma referência de run")
	}
	if problem != "" {
		return delegateUsage(stdout, stderr, args, "watch", problem+"\n"+tr("Usage: ", "Uso: ")+"pose delegate watch [<run>|<label>] [-v] [--lines <n>] [--no-follow] [--refresh <d>] [--json]")
	}
	if f.lines == 0 {
		f.lines = delegateWatchLines
	}
	if f.refresh == 0 && !containsFlag(args, "--refresh") {
		f.refresh = 2 * time.Second
	}
	store := posemodel.ProjectRead{Root: root}
	attempts, lost, err := posemodel.Delegations(store).ListDelegationAttempts()
	if err != nil {
		return delegateFail(stdout, stderr, f.jsonOut, "watch", 1, err)
	}
	var attempt posemodel.DelegationAttempt
	if len(f.positional) == 1 || f.label != "" {
		a, code, err := namedAttempt(attempts, f)
		if err != nil {
			return delegateFail(stdout, stderr, f.jsonOut, "watch", code, err)
		}
		attempt = a
	} else {
		a, code, err := chooseWatchedAttempt(root, attempts, f, stderr)
		if err != nil {
			return delegateFail(stdout, stderr, f.jsonOut, "watch", code, err)
		}
		attempt = a
	}
	w := &watchPrinter{out: stdout, profile: render(stdout, stderr).OutProfile(), f: f, losses: map[string]bool{}}
	w.lose(lost)
	code := w.follow(root, posemodel.ReviewRuns(store), posemodel.Delegations(store), attempt)
	// What could not be read is said, and the watch does not end as if the
	// history it showed were whole.
	if len(w.losses) > 0 {
		out := render(stdout, stderr)
		for loss := range w.losses {
			out.Failure(tr("delegated run history incomplete: ", "histórico de runs delegados incompleto: ") + loss)
		}
		return 1
	}
	return code
}

func (w *watchPrinter) lose(lost []string) {
	for _, loss := range lost {
		w.losses[loss] = true
	}
}

func containsFlag(args []string, name string) bool {
	for _, arg := range args {
		if arg == name || strings.HasPrefix(arg, name+"=") {
			return true
		}
	}
	return false
}

// chooseWatchedAttempt follows the only active run, or lets a person pick one
// at a terminal; elsewhere an absent reference exits 2 with the candidates
// (R11).
func chooseWatchedAttempt(root string, attempts []posemodel.DelegationAttempt, f delegateFlags, stderr io.Writer) (posemodel.DelegationAttempt, int, error) {
	var active, candidates []posemodel.DelegationAttempt
	for _, a := range attempts {
		if f.mismatch(a) != "" {
			continue
		}
		candidates = append(candidates, a)
		if a.Active {
			active = append(active, a)
		}
	}
	if len(active) == 1 {
		return active[0], 0, nil
	}
	if len(active) > 1 {
		candidates = active
	}
	if len(candidates) == 0 {
		return posemodel.DelegationAttempt{}, 2, errors.New(tr("no delegated run to watch", "nenhum run delegado para acompanhar"))
	}
	if !delegateInteractive() {
		ids := make([]string, 0, len(candidates))
		for _, a := range candidates {
			ids = append(ids, a.AttemptID)
		}
		return posemodel.DelegationAttempt{}, 2, &posemodel.ErrDelegationRefAmbiguous{Candidates: ids}
	}
	chosen, err := pickAttempt(root, candidates, f, stderr)
	if err != nil {
		return posemodel.DelegationAttempt{}, 2, err
	}
	for _, a := range candidates {
		if a.AttemptID == chosen {
			return a, 0, nil
		}
	}
	return posemodel.DelegationAttempt{}, 2, errors.New(tr("nothing was picked", "nada foi escolhido"))
}

// pickAttempt opens fzf with a live preview of the run under the cursor, or a
// numbered menu without it.
func pickAttempt(root string, candidates []posemodel.DelegationAttempt, f delegateFlags, stderr io.Writer) (string, error) {
	lines := pickerLines(candidates)
	if path, err := exec.LookPath(delegatePicker); err == nil {
		self, err := os.Executable()
		if err != nil {
			return "", err
		}
		preview := pickerPreviewCommand(self, f)
		cmd := core.SystemProcesses().NewProcess(path, pickerArgs(preview, candidates)...)
		cmd.Dir = root
		cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
		cmd.Stderr = stderr
		out, err := core.SystemProcesses().Output(cmd)
		if err != nil {
			return "", errors.New(tr("nothing was picked", "nada foi escolhido"))
		}
		id, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\t")
		return id, nil
	}
	menu := render(io.Discard, stderr)
	for i, line := range lines {
		menu.Usage(fmt.Sprintf("%d) %s", i+1, strings.ReplaceAll(line, "\t", "  ")))
	}
	menu.Usage(tr("run to watch (number): ", "run a acompanhar (número): "))
	answer, _ := bufio.NewReader(delegateStdin).ReadString('\n')
	n, err := strconv.Atoi(strings.TrimSpace(answer))
	if err != nil || n < 1 || n > len(candidates) {
		return "", errors.New(tr("nothing was picked", "nada foi escolhido"))
	}
	return candidates[n-1].AttemptID, nil
}

// pickerStateWidth is the width of the state column: the widest "glyph state" among the
// candidates, counted in terminal cells, and never less than the header.
func pickerStateWidth(candidates []posemodel.DelegationAttempt) int {
	width := pickerCells(tr("STATE", "ESTADO"))
	for _, a := range candidates {
		if n := pickerCells(delegateStateGlyph(a.State) + " " + a.State); n > width {
			width = n
		}
	}
	return width
}

// pickerLines are the rows fzf shows. The id leads and is hidden (--with-nth 2..): it is what
// {1} hands the preview. The columns are padded so the state, the agent and the age line up
// and the label, which varies in length, comes last.
func pickerLines(candidates []posemodel.DelegationAttempt) []string {
	width := pickerStateWidth(candidates)
	lines := make([]string, 0, len(candidates))
	for _, a := range candidates {
		lines = append(lines, fmt.Sprintf("%s\t%s %-18s %-5s %s", a.AttemptID, padCells(delegateStateGlyph(a.State)+" "+a.State, width), a.Agent, delegateAge(a.StartedAt), a.Label))
	}
	return lines
}

// Picker states are short labels with a single leading glyph. Follow the
// locale for East Asian ambiguous glyphs, independently of POSE's language.
func pickerCells(s string) int {
	locale := strings.ToLower(firstNonemptyPickerLocale())
	lang, _, _ := strings.Cut(locale, "_")
	lang, _, _ = strings.Cut(lang, ".")
	lang, _, _ = strings.Cut(lang, "-")
	cjk := lang == "ja" || lang == "ko" || lang == "zh"
	cells := 0
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
			continue
		}
		cells++
		switch width.LookupRune(r).Kind() {
		case width.EastAsianFullwidth, width.EastAsianWide:
			cells++
		case width.EastAsianAmbiguous:
			if cjk {
				cells++
			}
		}
	}
	return cells
}

func firstNonemptyPickerLocale() string {
	for _, key := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := os.Getenv(key); v != "" {
			return v
		}
	}
	return ""
}

func padCells(s string, width int) string {
	if n := pickerCells(s); n < width {
		return s + strings.Repeat(" ", width-n)
	}
	return s
}

// pickerArgs are the arguments of fzf: the hidden id, the preview, the layout and the header
// over the same columns as the rows.
func pickerArgs(preview string, candidates []posemodel.DelegationAttempt) []string {
	return []string{"--delimiter", "\t", "--with-nth", "2..", "--preview", preview,
		"--preview-window", "right,55%,border-left,wrap", "--layout", "reverse", "--height", "90%", "--border",
		"--prompt", "run> ", "--no-sort",
		"--header", fmt.Sprintf("%s %-18s %-5s %s", padCells(tr("STATE", "ESTADO"), pickerStateWidth(candidates)), tr("AGENT", "AGENTE"), tr("AGE", "IDADE"), tr("LABEL", "RÓTULO"))}
}

// pickerPreviewCommand is the command fzf runs for the run under the cursor. fzf hands it to
// the user's login shell ($SHELL -c), which may be fish or any other: the command is
// therefore one word of POSIX sh, `sh -c '<script>' <pose> {1}`, with the script in single
// quotes and the pose path and the id passed as arguments, never a `while` loop written in
// the login shell's own syntax (fish refuses it: "Missing end to balance this while loop").
func pickerPreviewCommand(self string, f delegateFlags) string {
	watch := `"$0" delegate watch "$1" --no-follow --lines ` + strconv.Itoa(f.lines)
	if f.verbose {
		watch += " -v"
	}
	script := watch
	if f.refresh > 0 {
		// fzf replaces the preview when the cursor moves; the loop keeps the one in view current.
		script = "while :; do clear; " + watch + "; sleep " + strconv.FormatFloat(f.refresh.Seconds(), 'f', -1, 64) + "; done"
	}
	// Fish interprets paired backslashes and escaped quotes even inside
	// single quotes. Emit each literal backslash outside the quoted spans,
	// where both fish and sh read two backslashes as one.
	parts := strings.Split(self, "\\")
	for i, part := range parts {
		parts[i] = shellQuote(part)
	}
	return "sh -c " + shellQuote(script) + " " + strings.Join(parts, "\\\\") + " {1}"
}

// delegateStateGlyph marks a state so a list can be read at a glance.
func delegateStateGlyph(state string) string {
	switch state {
	case "running":
		return "●"
	case "completed":
		return "✓"
	case "failed", "stalled":
		return "✗"
	case "interrupted":
		return "◐"
	}
	return "·"
}

// shellQuote quotes a path for the shell fzf runs its preview with.
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

type watchPrinter struct {
	out     io.Writer
	profile cliout.Profile
	f       delegateFlags
	// liveSeq is the last live event shown; the record of the run followed
	// live then adds only what the live file did not carry.
	liveSeq int
	losses  map[string]bool
}

// follow replays the attempt's recorded runs, then its live events until the
// record is published (R9, R10).
func (w *watchPrinter) follow(root string, runs posemodel.ReviewRunReader, history posemodel.DelegationHistory, attempt posemodel.DelegationAttempt) int {
	shown := map[string]bool{}
	w.replay(root, runs, attempt, shown)
	if attempt.State == posemodel.DelegationStalled {
		w.marker("■", tr("stalled: its process is gone and left no record (since ", "travado: o processo não existe mais e não deixou registro (desde ")+attempt.StalledAt+")", cliout.ToneBad, map[string]any{"attempt": attempt.AttemptID, "status": posemodel.DelegationStalled})
		return 0
	}
	if !attempt.Active || w.f.noFollow {
		if attempt.Active {
			w.live(root, attempt, 0)
		}
		return 0
	}
	w.marker("▶", tr("live: ", "ao vivo: ")+attempt.Agent+" ("+attempt.Purpose+")", cliout.ToneInfo, map[string]any{"attempt": attempt.AttemptID})
	var offset int64
	for {
		offset = w.live(root, attempt, offset)
		attempts, lost, err := history.ListDelegationAttempts()
		if err != nil {
			return 1
		}
		w.lose(lost)
		current, found := attempt, false
		for _, a := range attempts {
			if a.AttemptID == attempt.AttemptID {
				current, found = a, true
			}
		}
		if !found || !current.Active {
			// The record is published: what the live file did not carry —
			// the final message, the end state — comes from it. A loss read
			// while the run was still writing its record is not one: what the
			// watch ends on is the history read now, whole or not.
			w.losses = map[string]bool{}
			if _, final, err := history.ListDelegationAttempts(); err == nil {
				w.lose(final)
			} else {
				return 1
			}
			if found {
				w.replay(root, runs, current, shown)
			}
			return 0
		}
		time.Sleep(delegateWatchStep)
	}
}

// replay prints the recorded runs of the attempt not printed yet.
func (w *watchPrinter) replay(root string, reader posemodel.ReviewRunReader, attempt posemodel.DelegationAttempt, shown map[string]bool) {
	runs, lost, err := reader.ReadReviewRuns("")
	if err != nil {
		w.lose([]string{err.Error()})
		return
	}
	// A task's runs are read where tasks keep them (spec pose-delegation-task R8).
	tasks, taskLost := (posemodel.DelegationTasks{Root: root}).ReadDelegationTaskRuns()
	runs, lost = append(runs, tasks...), append(lost, taskLost...)
	w.lose(lost)
	byID := map[string]posemodel.ReviewRun{}
	continuedBy := map[string]string{}
	for _, r := range runs {
		byID[r.RunID] = r
		if r.Resumes != "" {
			continuedBy[r.Resumes] = r.RunID
		} else if r.HandsOffFrom != "" {
			continuedBy[r.HandsOffFrom] = r.RunID
		}
	}
	for _, id := range attempt.Runs {
		run, ok := byID[id]
		if !ok || shown[id] {
			continue
		}
		shown[id] = true
		followed := w.liveSeq > 0
		if followed {
			// The run just followed live: its header and the events already
			// shown are not repeated.
		} else if run.Resumes != "" {
			w.marker("↻", tr("resumed ", "retomado ")+run.Resumes+" → "+run.RunID+" ("+run.Adapter+")", cliout.ToneInfo, map[string]any{"run": run.RunID, "resumes": run.Resumes})
		} else if run.HandsOffFrom != "" {
			w.marker("⇄", tr("handed off ", "repassado ")+run.HandsOffFrom+" → "+run.RunID+" ("+run.Adapter+")", cliout.ToneInfo, map[string]any{"run": run.RunID, "hands_off_from": run.HandsOffFrom})
		} else {
			w.marker("▶", tr("run ", "run ")+run.RunID+" ("+run.Adapter+", "+run.Purpose+")", cliout.ToneBold, map[string]any{"run": run.RunID})
		}
		events, err := (posemodel.DelegationActivity{Root: root}).ReadDelegationEvents(run)
		if err != nil {
			w.marker("✗", tr("the events of this run could not be read: ", "os eventos deste run não puderam ser lidos: ")+err.Error(), cliout.ToneBad, map[string]any{"run": run.RunID})
		}
		for _, e := range events {
			if followed && e.Seq <= w.liveSeq && e.Kind != posemodel.DelegationEventFinal {
				continue
			}
			w.event(run.RunID, e)
		}
		end := run.Status
		if run.Interruption != nil {
			end += " (" + run.Interruption.Cause + ")"
		}
		if next := continuedBy[run.RunID]; next != "" {
			end += tr(", continued by ", ", continuado por ") + next
		}
		tone := cliout.ToneOK
		if run.Status != posemodel.ReviewRunCompleted {
			tone = cliout.ToneWarn
		}
		w.marker("■", end, tone, map[string]any{"run": run.RunID, "status": run.Status})
	}
}

// live prints the live events from offset and returns the offset after them.
func (w *watchPrinter) live(root string, attempt posemodel.DelegationAttempt, offset int64) int64 {
	events, next, err := (posemodel.DelegationActivity{Root: root}).ReadDelegationLiveEvents(attempt.AttemptID, offset)
	if err != nil {
		w.lose([]string{"the live events of attempt " + attempt.AttemptID + " could not be read: " + err.Error()})
		return offset
	}
	for _, e := range events {
		w.event("", e)
		if e.Seq > w.liveSeq {
			w.liveSeq = e.Seq
		}
	}
	return next
}

// marker prints a hand-over or a run boundary.
func (w *watchPrinter) marker(symbol, text, tone string, fields map[string]any) {
	if w.f.jsonOut {
		doc := map[string]any{"schema": delegateWatchSchema, "kind": "marker", "text": text}
		for k, v := range fields {
			doc[k] = v
		}
		raw, _ := json.Marshal(doc)
		render(w.out, io.Discard).ContractLine(string(raw))
		return
	}
	render(w.out, io.Discard).ContractLine(cliout.Tint(w.profile, tone, symbol+" "+text))
}

// event prints one normalized event; -v adds the tail of a tool's output.
func (w *watchPrinter) event(run string, e posemodel.DelegationEvent) {
	out := render(w.out, io.Discard)
	if w.f.jsonOut {
		raw, _ := json.Marshal(struct {
			Run string `json:"run,omitempty"`
			posemodel.DelegationEvent
		}{run, e})
		out.ContractLine(string(raw))
		return
	}
	text := strings.Join(strings.Fields(e.Text), " ")
	if len(text) > 160 {
		cut := 157
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut] + "..."
	}
	switch e.Kind {
	case posemodel.DelegationEventTurn:
		out.ContractLine(cliout.Tint(w.profile, cliout.ToneDim, "── turn ──"))
	case posemodel.DelegationEventMessage:
		out.ContractLine(cliout.Tint(w.profile, cliout.ToneBold, "agent: ") + text)
	case posemodel.DelegationEventToolCall:
		out.ContractLine(cliout.Tint(w.profile, cliout.ToneInfo, "▶ ") + text)
	case posemodel.DelegationEventToolOutput:
		code := 0
		if e.ExitCode != nil {
			code = *e.ExitCode
		}
		if code == 0 {
			out.ContractLine(cliout.Tint(w.profile, cliout.ToneOK, "  ✓ exit 0"))
		} else {
			out.ContractLine(cliout.Tint(w.profile, cliout.ToneBad, fmt.Sprintf("  ✗ exit %d", code)))
		}
		if w.f.verbose && strings.TrimSpace(e.Text) != "" {
			lines := strings.Split(strings.TrimRight(e.Text, "\n"), "\n")
			if len(lines) > w.f.lines {
				lines = lines[len(lines)-w.f.lines:]
			}
			for _, line := range lines {
				out.ContractLine(cliout.Tint(w.profile, cliout.ToneDim, "    "+line))
			}
		}
	case posemodel.DelegationEventUsageLimit:
		line := "⏸ usage limit"
		if e.ResetAt != "" {
			line += " (reset " + e.ResetAt + ")"
		}
		out.ContractLine(cliout.Tint(w.profile, cliout.ToneWarn, line))
	case posemodel.DelegationEventFinal:
		out.ContractLine(cliout.Tint(w.profile, cliout.ToneBold, "final: ") + text)
	case posemodel.DelegationEventError:
		out.ContractLine(cliout.Tint(w.profile, cliout.ToneBad, "✗ error: ") + text)
	}
}
