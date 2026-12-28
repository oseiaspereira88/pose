package cli

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/core"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

var reportSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

type reportRecord = posemodel.ReportRecord

// reportValueFlags are the flags `pose report` accepts with a value. `pose
// report --help` is held to documenting every one of them: a flag the parser
// accepts and no help names is one nobody finds (spec
// pose-report-help-names-every-flag).
var reportValueFlags = map[string]bool{
	"task": true, "spec": true, "risk": true, "workflow": true, "rules": true,
	"validate-output": true, "type": true, "context": true,
	"validation-profile": true, "outcome": true, "since": true,
	"duration-seconds": true, "cost-usd": true, "change-from": true, "change-to": true,
}

func cmdReport(root string, args []string, stdout, stderr io.Writer) int {
	return runReport(root, args, nil, stdout, stderr)
}

// runReport is cmdReport with the validation output supplied by the caller.
// When validationLog is non-nil it is the output of the run being recorded —
// `pose validate --report` passes its own — and takes the place of reading one
// from --validate-output or the default log paths.
// validationSummary is what a validation run hands to `pose report` directly:
// the commands it executed, one line per check, and the outcome it reached.
// Before this the report parsed the run's printed output, which made every
// verdict line a contract nobody could restyle (spec
// pose-cli-output-rendering-system R5).
type validationSummary struct {
	Commands []string
	Results  []string
	// Carried are the checks this run reused from an earlier canonical
	// result, never executed here (spec
	// pose-validate-carry-report-and-closeout-coverage R1, R2).
	Carried []string
	Outcome string
}

func runReport(root string, args []string, validationLog []byte, stdout, stderr io.Writer) int {
	return runReportWith(root, args, validationLog, nil, stdout, stderr)
}

func runReportWith(root string, args []string, validationLog []byte, summary *validationSummary, stdout, stderr io.Writer) int {
	locale := cliLocaleValue()
	values := map[string]string{"type": "standard", "outcome": "", "context": "not-provided", "validation-profile": "not-provided"}
	gitStage := false
	valueFlags := reportValueFlags
	for i := 0; i < len(args); i++ {
		if args[i] == "--git-stage" {
			gitStage = true
			continue
		}
		if !strings.HasPrefix(args[i], "--") {
			fmt.Fprintln(stderr, cliText(locale, "Usage: pose report --task <description> [options]", "Uso: pose report --task <descrição> [opções]"))
			return 2
		}
		key := strings.TrimPrefix(args[i], "--")
		if !valueFlags[key] {
			fmt.Fprintf(stderr, cliText(locale, "Error: invalid argument: --%s\n", "Erro: argumento inválido: --%s\n"), key)
			return 2
		}
		if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
			fmt.Fprintf(stderr, cliText(locale, "Error: --%s requires a value.\n", "Erro: --%s exige um valor.\n"), key)
			return 2
		}
		i++
		values[key] = args[i]
	}
	task := strings.TrimSpace(values["task"])
	if task == "" {
		fmt.Fprintln(stderr, cliText(locale, "Error: --task is required.", "Erro: --task é obrigatório."))
		return 2
	}
	if values["type"] != "standard" && values["type"] != "doc-audit" {
		fmt.Fprintln(stderr, cliText(locale, "Error: --type must be 'standard' or 'doc-audit'.", "Erro: --type deve ser 'standard' ou 'doc-audit'."))
		return 2
	}
	outcome, outcomeSource := values["outcome"], "manual"
	validateOutput := values["validate-output"]
	if validateOutput != "" {
		clean := validateOutput
		if !filepath.IsAbs(clean) {
			clean = filepath.Join(root, filepath.FromSlash(clean))
		}
		rel, err := filepath.Rel(root, filepath.Clean(clean))
		if err != nil || !confinedRelativePath(rel) {
			fmt.Fprintln(stderr, cliText(locale, "Error: --validate-output must remain inside the project.", "Erro: --validate-output deve permanecer dentro do projeto."))
			return 2
		}
		validateOutput = clean
	}
	if validateOutput == "" && validationLog == nil {
		for _, candidate := range []string{posemodel.InstancePath(root, "reports/pose-validate.latest.log"), posemodel.InstancePath(root, "pose-validate.log")} {
			if _, err := os.Stat(candidate); err == nil {
				validateOutput = candidate
				break
			}
		}
	}
	var carriedChecks []string
	validationCommands, validationResults, derivedOutcome := parseValidationLog(validateOutput)
	switch {
	case summary != nil:
		// The run reports itself. Nothing here parses prose, so restyling the
		// printed output cannot change what a report records.
		validationCommands, validationResults, derivedOutcome = summary.Commands, summary.Results, summary.Outcome
		carriedChecks = summary.Carried
	case validationLog != nil:
		// A log written by an older engine, or handed in with
		// --validate-output, is still read line-wise.
		validationCommands, validationResults, derivedOutcome = parseValidationLines(validationLog)
	}
	if outcome == "" && derivedOutcome != "" {
		outcome, outcomeSource = derivedOutcome, "derived"
	}
	if outcome == "" {
		outcome = "unknown"
	}
	if !map[string]bool{"pass": true, "fail": true, "partial": true, "skipped": true, "unknown": true}[outcome] {
		fmt.Fprintln(stderr, cliText(locale, "Error: invalid --outcome (use pass|fail|partial|skipped|unknown).", "Erro: --outcome inválido (use pass|fail|partial|skipped|unknown)."))
		return 2
	}
	slug := strings.Trim(reportSlugChars.ReplaceAllString(strings.ToLower(task), "-"), "-")
	if slug == "" {
		fmt.Fprintln(stderr, cliText(locale, "Error: --task does not produce a valid slug.", "Erro: --task não produz um slug válido."))
		return 2
	}
	var changeSet *posemodel.ChangeSet
	if values["change-from"] != "" || values["change-to"] != "" {
		if values["spec"] == "" {
			fmt.Fprintln(stderr, "Error: --change-from/--change-to require --spec.")
			return 2
		}
		resolved, err := resolveGitChangeSet(root, values["spec"], values["change-from"], values["change-to"])
		if err != nil {
			fmt.Fprintf(stderr, "Error: resolving report change set: %v\n", err)
			return 1
		}
		changeSet = &resolved
	}
	now := core.SystemClock().Now().UTC()
	reports := posemodel.InstancePath(root, "reports")
	historyDir := filepath.Join(reports, "history")
	if err := os.MkdirAll(historyDir, 0o755); err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: creating reports: %v\n", "Erro: criando relatórios: %v\n"), err)
		return 1
	}
	reportPath := filepath.Join(reports, now.Format("2006-01-02")+"-"+values["type"]+"-"+slug+".md")
	historyPath := filepath.Join(historyDir, values["type"]+"-"+slug+".jsonl")
	previous := readLastReportRecord(historyPath)
	stable := map[string]string{
		"task_slug": slug, "spec": values["spec"], "report_type": values["type"],
		"workflow": values["workflow"], "rules": values["rules"],
		"validation_profile": values["validation-profile"], "context": values["context"],
	}
	if changeSet != nil {
		stable["change_set"] = changeSet.DiffDigest + ":" + changeSet.ResolvedBase + ":" + changeSet.ResolvedHead
	}
	stableJSON := stableReportJSON(stable)
	digest := sha256.Sum256(stableJSON)
	stableHash := hex.EncodeToString(digest[:])
	sequence, compareStatus, previousAt, changes := 1, "first-run", "", []string{}
	if previous != nil {
		sequence, previousAt = previous.Sequence+1, previous.GeneratedAt
		if previous.StableHash == stableHash {
			compareStatus = "stable"
		} else {
			compareStatus = "changed"
			old := map[string]string{"task_slug": previous.TaskSlug, "spec": previous.Spec, "report_type": previous.ReportType, "workflow": previous.Workflow, "rules": previous.Rules, "validation_profile": previous.ValidationProfile, "context": previous.Context}
			keys := make([]string, 0, len(stable))
			for key := range stable {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				if old[key] != stable[key] {
					changes = append(changes, fmt.Sprintf("%s: %q -> %q", key, old[key], stable[key]))
				}
			}
		}
	}
	filesChanged, err := reportChangedFilesNoted(root, values["since"], locale)
	if err != nil {
		// The report still writes, without the list it could not read
		// (review round 5, N23).
		render(stderr, stderr).Finding(cliout.Finding{State: cliout.StateWarning, Code: "report-changed-files", Message: fmt.Sprintf(cliText(locale, "the changed files cannot be listed: %v", "os arquivos alterados não podem ser listados: %v"), err)})
	}
	markdown := renderReportMarkdown(now, values, task, slug, outcome, outcomeSource, filesChanged, validationCommands, validationResults, carriedChecks, sequence, stableHash, compareStatus, previousAt, changes, changeSet)
	if err := os.WriteFile(reportPath, []byte(markdown), 0o644); err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: writing report: %v\n", "Erro: escrevendo relatório: %v\n"), err)
		return 1
	}
	record := reportRecord{GeneratedAt: now.Format(time.RFC3339), Sequence: sequence, Task: task, TaskSlug: slug, ReportType: values["type"], Spec: values["spec"], Workflow: values["workflow"], Rules: values["rules"], ValidationProfile: values["validation-profile"], Context: values["context"], Risk: values["risk"], Outcome: outcome, OutcomeSource: outcomeSource, StableHash: stableHash, ReportPath: reportPath, ChangeSet: changeSet}
	for flag, dst := range map[string]**float64{"duration-seconds": &record.DurationSeconds, "cost-usd": &record.CostUSD} {
		if v := values[flag]; v != "" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || f < 0 {
				fmt.Fprintf(stderr, cliText(locale, "Error: --%s requires a number >= 0.\n", "Erro: --%s exige número >= 0.\n"), flag)
				return 2
			}
			*dst = &f
		}
	}
	history, err := os.OpenFile(historyPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: writing history: %v\n", "Erro: escrevendo histórico: %v\n"), err)
		return 1
	}
	encodeErr := json.NewEncoder(history).Encode(record)
	closeErr := history.Close()
	if encodeErr != nil || closeErr != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: serializing history: %v %v\n", "Erro: serializando histórico: %v %v\n"), encodeErr, closeErr)
		return 1
	}
	if gitStage {
		rel, _ := filepath.Rel(root, historyPath)
		// A write, not a reading: it goes to the index the operator selected.
		cmd := core.SystemProcesses().NewProcess("git", "-C", root, "add", "--", filepath.ToSlash(rel))
		if err := core.SystemProcesses().Run(cmd); err != nil {
			fmt.Fprintf(stderr, cliText(locale, "Error: staging history: %v\n", "Erro: adicionando histórico ao stage: %v\n"), err)
			return 1
		}
	}
	fmt.Fprintln(stdout, reportPath)
	return 0
}

func parseValidationLog(path string) ([]string, []string, string) {
	commands, results, outcome := []string{}, []string{}, ""
	if path == "" {
		return commands, results, outcome
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return commands, results, outcome
	}
	return parseValidationLines(raw)
}

// parseValidationLines reads validation output in the shape `pose validate`
// prints: "  -> <command>" per check, and a final Result line.
func parseValidationLines(raw []byte) ([]string, []string, string) {
	commands, results, outcome := []string{}, []string{}, ""
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "  -> ") {
			commands = append(commands, strings.TrimPrefix(line, "  -> "))
		}
		if strings.HasPrefix(line, " - [") || strings.HasPrefix(line, "Result:") || strings.HasPrefix(line, "Resultado:") {
			results = append(results, line)
		}
		upper := strings.ToUpper(line)
		switch {
		case strings.Contains(upper, "FAILURE_TOLERATED") || strings.Contains(upper, "FALHA_TOLERADA"):
			outcome = "partial"
		case strings.Contains(upper, "RESULT: SUCCESS") || strings.Contains(upper, "RESULTADO: SUCESSO"):
			outcome = "pass"
		case strings.Contains(upper, "RESULT: FAILURE") || strings.Contains(upper, "RESULTADO: FALHA"):
			outcome = "fail"
		}
	}
	return commands, results, outcome
}

func readLastReportRecord(path string) *reportRecord {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	var last *reportRecord
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var record reportRecord
		if json.Unmarshal(scanner.Bytes(), &record) == nil {
			copy := record
			last = &copy
		}
	}
	return last
}

// reportChangedFilesNoted is reportChangedFiles for the report: outside a
// repository Git can open at all the plain listing stays silent, as before
// (review round 1, N9; round 3, N19); any other failure is returned to warn
// about, with Git's message, while the list states only that it could not be
// read (spec pose-validate-index-reads-residuals D1).
func reportChangedFilesNoted(root, since string, locale cliLocale) ([]string, error) {
	files, err := reportChangedFiles(root, since)
	if err == nil {
		return files, nil
	}
	if since == "" && core.SystemProcesses().Run(posemodel.RawGit("-C", root, "rev-parse", "--git-dir")) != nil {
		return files, nil
	}
	// The versioned report carries a fixed note, never Git's message, so no
	// path of the checkout reaches it; the caller warns with Git's message
	// (spec pose-validate-index-reads-residuals D1).
	return []string{reportNote(locale)}, err
}

// reportListsACheck reports whether results name a check this run ran or
// skipped (a "- [outcome] id" line), so a run with a skipped check is never
// said to have carried every check (spec
// pose-validate-carry-report-and-closeout-coverage, review round 1, N1).
func reportListsACheck(results []string) bool {
	for _, line := range results {
		if strings.HasPrefix(line, "- [") {
			return true
		}
	}
	return false
}

// reportNote is what the versioned report states for a list it could not
// read: no message of Git, which may name absolute paths no pattern can
// delimit (spaces, quotes); the warning on standard error carries it (spec
// pose-validate-index-reads-residuals R2, review round 1, N2–N6).
func reportNote(locale cliLocale) string {
	return cliText(locale, "_The changed files could not be listed; see the warning pose report printed._", "_Os arquivos alterados não puderam ser listados; veja o aviso que o pose report imprimiu._")
}

func reportChangedFiles(root, since string) ([]string, error) {
	args := []string{"-C", root}
	if since != "" {
		args = append(args, "diff", "--name-only", since)
	} else {
		args = append(args, "status", "--porcelain=v1")
	}
	// The diff reads the index without writing it (spec
	// pose-validate-reads-leave-the-index-alone R1).
	var output []byte
	var err error
	if since != "" {
		output, err = posemodel.RawGitDiffReadOnly(root, args...)
	} else {
		var stderr bytes.Buffer
		cmd := posemodel.RawGit(args...)
		posemodel.GitEnglish(cmd)
		cmd.Stderr = &stderr
		if output, err = core.SystemProcesses().Output(cmd); err != nil {
			err = posemodel.GitReadError("git status", err, stderr.Bytes())
		}
	}
	if err != nil {
		return nil, err
	}
	files := []string{}
	// Trim only the trailing newline: in porcelain output a leading space is
	// part of the first line's status, and trimming it shifted the path cut
	// below by one character.
	for _, line := range strings.Split(strings.TrimRight(string(output), "\n"), "\n") {
		if line == "" {
			continue
		}
		if since == "" && len(line) >= 4 {
			line = line[3:]
		}
		files = append(files, line)
	}
	return files, nil
}

func renderReportMarkdown(now time.Time, values map[string]string, task, slug, outcome, outcomeSource string, files, commands, results, carried []string, sequence int, hash, compareStatus, previousAt string, changes []string, changeSet *posemodel.ChangeSet) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "# POSE Report - %s\n\n## Report Type\n- %s\n\n## Task\n- %s\n- Task slug: %s\n", now.Format("2006-01-02"), values["type"], task, slug)
	if values["spec"] != "" {
		fmt.Fprintf(&builder, "- Spec: %s\n", values["spec"])
	}
	if values["workflow"] != "" {
		fmt.Fprintf(&builder, "- Workflow: %s\n", values["workflow"])
	}
	fmt.Fprintf(&builder, "\n## Outcome\n- Outcome: %s (source: %s)\n\n## Rules Applied\n", outcome, outcomeSource)
	writeReportList(&builder, splitNonEmpty(values["rules"], ","), "_Not provided_")
	builder.WriteString("\n## Files Changed\n")
	writeReportList(&builder, files, "_No files detected_")
	builder.WriteString("\n## Validation Commands\n")
	if len(commands) == 0 && len(carried) > 0 && !reportListsACheck(results) {
		// Every check was carried: nothing ran here (R1).
		writeReportList(&builder, commands, "_None executed: every check was carried from an earlier result_")
	} else {
		writeReportList(&builder, commands, "_Fill manually_")
	}
	builder.WriteString("\n## Results\n")
	writeReportList(&builder, results, "_No validation output detected_")
	if len(carried) > 0 {
		// Reused observations, each naming the head and time it ran at,
		// never listed as executed here (R1).
		builder.WriteString("\n## Carried Checks\n")
		writeReportList(&builder, carried, "")
	}
	if changeSet != nil {
		fmt.Fprintf(&builder, "\n## Change Set\n- ID: %s\n- Selector: %s\n- Base: %s (%s)\n- Head: %s (%s)\n- Diff digest: %s\n- Paths:\n", changeSet.ID, changeSet.Selector, changeSet.Base, changeSet.ResolvedBase, changeSet.Head, changeSet.ResolvedHead, changeSet.DiffDigest)
		for _, path := range changeSet.Paths {
			value := path.Path
			if path.Action == "renamed" {
				value = path.OldPath + " -> " + path.NewPath
			}
			fmt.Fprintf(&builder, "  - %s: %s\n", path.Action, value)
		}
	}
	fmt.Fprintf(&builder, "\n## Execution Metadata\n- Generated at (UTC): %s\n- Context: %s\n- Validation profile: %s\n- Sequence for task/spec: %d\n- Stable comparison hash: %s\n", now.Format(time.RFC3339), values["context"], values["validation-profile"], sequence, hash)
	if previousAt == "" {
		previousAt = "_No previous execution_"
	}
	fmt.Fprintf(&builder, "\n## Historical Comparison\n- Previous execution: %s\n- Status: %s\n- Stable field diffs:\n", previousAt, compareStatus)
	writeReportList(&builder, changes, "_No changes in stable fields_")
	builder.WriteString("\n## Risks\n")
	writeReportList(&builder, splitNonEmpty(values["risk"], "\n"), "_No risks provided_")
	builder.WriteString("\n## Follow-ups\n- _Add next steps if needed._\n\n## Human Review Needed\n- [ ] Review functional impact\n- [ ] Review validation coverage\n- [ ] Approve merge\n")
	return builder.String()
}

func writeReportList(builder *strings.Builder, values []string, empty string) {
	if len(values) == 0 {
		fmt.Fprintf(builder, "- %s\n", empty)
		return
	}
	for _, value := range values {
		fmt.Fprintf(builder, "- %s\n", strings.TrimSpace(value))
	}
}

func splitNonEmpty(value, separator string) []string {
	result := []string{}
	for _, item := range strings.Split(value, separator) {
		if strings.TrimSpace(item) != "" {
			result = append(result, strings.TrimSpace(item))
		}
	}
	return result
}

func stableReportJSON(values map[string]string) []byte {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var builder strings.Builder
	builder.WriteByte('{')
	for index, key := range keys {
		if index > 0 {
			builder.WriteString(", ")
		}
		encodedKey, _ := json.Marshal(key)
		encodedValue, _ := json.Marshal(values[key])
		builder.Write(encodedKey)
		builder.WriteString(": ")
		builder.Write(encodedValue)
	}
	builder.WriteByte('}')
	return []byte(builder.String())
}
