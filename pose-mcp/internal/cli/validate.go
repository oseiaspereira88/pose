package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/core"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	valcap "github.com/harne8/pose-mcp/internal/validate"
)

type validationCheck = valcap.Check

// validationTimingNotes says where the run's time went: its wall time beside
// the sum of its checks, and the slowest checks (spec
// pose-validate-concurrent-steps R4).
func validationTimingNotes(run validationRunResult) []string {
	var total float64
	ran := make([]checkResult, 0, len(run.Checks))
	for _, check := range run.Checks {
		if check.DurationSeconds > 0 {
			total += check.DurationSeconds
			ran = append(ran, check)
		}
	}
	sort.SliceStable(ran, func(i, j int) bool { return ran[i].DurationSeconds > ran[j].DurationSeconds })
	// The scheduling configuration is reported even when no check ran
	// (batch review F7).
	lines := []string{fmt.Sprintf("[time] wall %.1fs, checks %.1fs, jobs %d", run.WallSeconds, total, run.Jobs)}
	if run.JobsSource != "" {
		lines[0] += " (" + run.JobsSource + ")"
	}
	for i, check := range ran {
		if i == 5 {
			break
		}
		lines = append(lines, fmt.Sprintf("[time] %.1fs %s/%s", check.DurationSeconds, check.Module, check.Name))
	}
	return lines
}

type validationStack = valcap.Stack

type validationOverride = valcap.Override[mutationTest]

type validationMatrix = valcap.Matrix[mutationTest, posemodel.DeliveryProfile]

type validationModule = valcap.Module

func parseValidationMatrix(raw []byte) (validationMatrix, error) {
	return valcap.Parse[mutationTest, posemodel.DeliveryProfile](raw)
}

func parseStructuredChecks(raw []byte) ([]validationCheck, error) {
	return valcap.StructuredChecks[mutationTest, posemodel.DeliveryProfile](raw)
}

func confinedRelativePath(path string) bool { return valcap.ConfinedRelativePath(path) }

func discoverValidationModulesIn(files posemodel.Files, root string) ([]validationModule, error) {
	// testdata/fixture(s): see index.go's scanModules for why these are
	// excluded (spec pose-upgrade-path-audit-fixes).
	ignored := map[string]bool{".git": true, ".qwen": true, "node_modules": true, "vendor": true, ".venv": true, ".pnpm-store": true, "target": true, "dist": true, "build": true, ".next": true, "coverage": true, ".pose": true, "testdata": true, "fixture": true, "fixtures": true}
	// A gitignored subtree (a locally-checked-out project the repository
	// deliberately excludes, e.g. a vendored tool) is never a governed
	// deliverable module — see posemodel.GitIgnoredPaths (spec
	// pose-discovery-gitignore-and-root-alias-fix).
	gitIgnored := posemodel.GitIgnoredPathsIn(files, root)
	byPath := map[string]string{}
	err := posemodel.WalkDirIn(files, root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && ignored[entry.Name()] {
				return filepath.SkipDir
			}
			if path != root {
				if rel, relErr := filepath.Rel(root, path); relErr == nil && (gitIgnored[filepath.ToSlash(rel)+"/"] || gitIgnored[filepath.ToSlash(rel)]) {
					return filepath.SkipDir
				}
			}
			return nil
		}
		// spec pose-stack-catalog-expansion: the Python manager (poetry/
		// pipenv/pip/setuptools/pep517) is resolved by the matrix `when`
		// predicates, not at discovery time — every marker maps to the
		// "python" stack. stackForManifestFile is shared with scanModules
		// (spec pose-validation-scanner-consolidation) so a stack-detection
		// fix here applies there too.
		stack := stackForManifestFile(entry.Name())
		if stack != "" {
			// Existing overwrite-by-walk-order semantics preserved
			// unchanged for compatibility; `pose stacks` surfaces the full
			// per-directory catalog resolution (including any conflicting
			// markers) independently of what this single-stack map picks.
			byPath[filepath.Dir(path)] = stack
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	modules := make([]validationModule, 0, len(byPath))
	for abs, stack := range byPath {
		if stack == "java" && isAndroidModuleIn(files, abs) {
			// A Gradle module carrying an AndroidManifest.xml is an Android
			// app/library, not a generic JVM backend module — conflating the
			// two under "java" made every Android module's domain
			// misleading (spec pose-upgrade-path-audit-fixes). Kotlin-only
			// non-Android Gradle modules are unaffected: they have no
			// AndroidManifest.xml and keep classifying as "java".
			stack = "android"
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil {
			return nil, err
		}
		modules = append(modules, validationModule{Rel: filepath.ToSlash(rel), Abs: abs, Stack: stack})
	}
	sort.Slice(modules, func(i, j int) bool { return modules[i].Rel < modules[j].Rel })
	return modules, nil
}

// discoverValidationModules reads and writes the filesystem directly; discoverValidationModulesIn takes the
// operation's files.
func discoverValidationModules(root string) ([]validationModule, error) {
	return discoverValidationModulesIn(posemodel.NativeFiles(), root)
}

// isAndroidModule reports whether a Gradle module directory is an Android
// app/library rather than a generic JVM module, by the one file every
// Android module has and no other Gradle module does: AndroidManifest.xml,
// at its conventional root-relative location or directly in the module
// (some legacy layouts skip the src/main nesting).
func isAndroidModuleIn(files posemodel.Files, moduleDir string) bool {
	for _, candidate := range []string{
		filepath.Join(moduleDir, "src", "main", "AndroidManifest.xml"),
		filepath.Join(moduleDir, "AndroidManifest.xml"),
	} {
		if _, err := files.Stat(candidate); err == nil {
			return true
		}
	}
	return false
}

func validateDeliveryMatrixContract(matrix validationMatrix) error {
	for scope, checks := range matrix.Stacks {
		for _, check := range checks.Checks {
			if check.EvidenceClass != "" && !posemodel.ValidEvidenceClasses[check.EvidenceClass] {
				return fmt.Errorf("stacks.%s check %s has unknown evidenceClass %q", scope, check.Name, check.EvidenceClass)
			}
		}
	}
	for scope, override := range matrix.ModuleOverrides {
		for _, check := range override.Checks {
			if check.EvidenceClass != "" && !posemodel.ValidEvidenceClasses[check.EvidenceClass] {
				return fmt.Errorf("moduleOverrides.%s check %s has unknown evidenceClass %q", scope, check.Name, check.EvidenceClass)
			}
		}
	}
	for name, profile := range matrix.DeliveryProfiles {
		if _, _, err := posemodel.ParseDeliveryRef(profile.Kind + ":profile"); err != nil {
			return fmt.Errorf("deliveryProfiles.%s has invalid kind %q", name, profile.Kind)
		}
		for _, class := range append(append([]string{}, profile.RequiredEvidenceClasses...), profile.AnyEvidenceClasses...) {
			if !posemodel.ValidEvidenceClasses[class] {
				return fmt.Errorf("deliveryProfiles.%s has unknown evidence class %q", name, class)
			}
		}
		if profile.Kind == "surface" {
			requiresReachability := false
			for _, class := range profile.RequiredEvidenceClasses {
				if class == "reachability" {
					requiresReachability = true
				}
			}
			hasIntegrationLevel := false
			for _, class := range append(append([]string{}, profile.RequiredEvidenceClasses...), profile.AnyEvidenceClasses...) {
				if class == "integration" || class == "e2e" {
					hasIntegrationLevel = true
				}
			}
			if !requiresReachability || !hasIntegrationLevel {
				return fmt.Errorf("deliveryProfiles.%s surface profile requires reachability and integration/e2e evidence", name)
			}
		}
		if profile.Kind == "capability" {
			hasIntegration := false
			for _, class := range append(append([]string{}, profile.RequiredEvidenceClasses...), profile.AnyEvidenceClasses...) {
				if class == "integration" {
					hasIntegration = true
				}
			}
			if !hasIntegration {
				return fmt.Errorf("deliveryProfiles.%s capability profile requires integration evidence", name)
			}
		}
	}
	return nil
}

func cmdValidate(root string, args []string, stdout, stderr io.Writer) int {
	return cmdValidateWithStore(cliGovernedStore(root), args, stdout, stderr)
}

// Closeout already holds its root lease. Keep that Store through canonical
// result publication instead of trying to acquire a second, competing lease.
func cmdValidateWithStore(store posemodel.ProjectRead, args []string, stdout, stderr io.Writer) int {
	root := store.Root
	locale := cliLocaleValue()
	mode, stackFilter, moduleFilter, reportTask := "", "", "", ""
	jsonOut, junitOut, sarifOut, planOut := "", "", "", ""
	changedFrom, changedTo := "", ""
	explain := false
	verbose := false
	autoReport := false
	rootOnly := false
	carry := false
	workspaceFilter := ""
	jobs := 0
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--strict":
			mode = "strict"
		case "--tolerant":
			mode = "tolerant"
		case "--report":
			autoReport = true
		case "--explain":
			explain = true
		case "--verbose":
			// A check's output is captured by default; --verbose streams it
			// (spec pose-cli-output-rendering-system R7).
			verbose = true
		case "--carry":
			// Refresh the canonical result, carrying the checks a change
			// cannot affect (spec pose-validate-carries-unchanged-checks).
			carry = true
		case "--root-only":
			// Documented alias of --module . (spec
			// pose-monorepo-validation-advisory, R2) — sugar over the
			// existing selector, no new selection logic.
			rootOnly = true
		case "--stack", "--module", "--workspace", "--report-task", "--json", "--json-out", "--junit", "--sarif", "--emit-plan", "--changed-from", "--changed-to", "--jobs":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				fmt.Fprintf(stderr, cliText(locale, "Error: %s requires a value.\n", "Erro: %s exige um valor.\n"), args[i])
				return 2
			}
			i++
			switch args[i-1] {
			case "--jobs":
				n, err := strconv.Atoi(args[i])
				if err != nil || n < 1 {
					render(stdout, stderr).Failure(cliText(locale, "--jobs must be a positive integer", "--jobs deve ser um inteiro positivo"))
					return 2
				}
				jobs = n
			case "--stack":
				stackFilter = args[i]
			case "--module":
				moduleFilter = filepath.ToSlash(filepath.Clean(args[i]))
			case "--workspace":
				// Documented alias of --module <path> (R3) that resolves a
				// package/crate name to its module path, for the case
				// where the operator knows the workspace member's name but
				// not its relative directory.
				workspaceFilter = args[i]
			case "--report-task":
				reportTask = args[i]
			case "--json-out":
				jsonOut = args[i]
			case "--json":
				// Everywhere else --json prints to stdout; here it named a file.
				// It keeps working, announced as deprecated (spec
				// pose-cli-output-machine-channel, R2).
				jsonOut = args[i]
				render(stdout, stderr).Hint(cliText(locale, "validate --json <path> is deprecated; use --json-out <path>.", "validate --json <path> está depreciado; use --json-out <path>."))
			case "--junit":
				junitOut = args[i]
			case "--sarif":
				sarifOut = args[i]
			case "--emit-plan":
				planOut = args[i]
			case "--changed-from":
				changedFrom = args[i]
			case "--changed-to":
				changedTo = args[i]
			}
		default:
			fmt.Fprintf(stderr, cliText(locale, "Error: invalid argument: %s\n", "Erro: argumento inválido: %s\n"), args[i])
			return 2
		}
	}
	if rootOnly && moduleFilter != "" {
		fmt.Fprintln(stderr, cliText(locale, "Error: --root-only and --module are mutually exclusive.", "Erro: --root-only e --module são mutuamente exclusivos."))
		return 2
	}
	if workspaceFilter != "" && (moduleFilter != "" || rootOnly) {
		fmt.Fprintln(stderr, cliText(locale, "Error: --workspace, --module and --root-only are mutually exclusive.", "Erro: --workspace, --module e --root-only são mutuamente exclusivos."))
		return 2
	}
	if rootOnly {
		moduleFilter = "."
	}
	for _, out := range []string{jsonOut, junitOut, sarifOut, planOut} {
		if out != "" && !confinedRelativePath(out) {
			fmt.Fprintln(stderr, cliText(locale, "Error: result output paths must remain inside the project.", "Erro: paths de saída de resultado devem permanecer dentro do projeto."))
			return 2
		}
	}
	// An output path written in the layout-1 vocabulary lands where the
	// instance's layout keeps it (spec pose-instance-path-resolver).
	jsonOut, junitOut, sarifOut, planOut = resolveOutputPath(root, jsonOut), resolveOutputPath(root, junitOut), resolveOutputPath(root, sarifOut), resolveOutputPath(root, planOut)
	// Two outputs that resolve to one file would replace each other: refuse
	// them before anything runs (batch review round 3 of
	// pose-instance-path-resolver, validation-output-alias-collision).
	// In a fixed order, so the refusal names the same flags, in the same
	// order, every time (batch round 39, path-resolver Order22).
	seenOutputs := map[string]string{}
	for _, output := range []struct{ flag, out string }{{"--json-out", jsonOut}, {"--junit", junitOut}, {"--sarif", sarifOut}, {"--emit-plan", planOut}} {
		flag, out := output.flag, output.out
		if out == "" {
			continue
		}
		key := filepath.Clean(filepath.FromSlash(out))
		if other, clash := seenOutputs[key]; clash {
			render(stdout, stderr).Failure(fmt.Sprintf(cliText(locale, "%s and %s resolve to the same file %s", "%s e %s resolvem para o mesmo arquivo %s"), other, flag, out))
			return 2
		}
		seenOutputs[key] = flag
	}
	canonicalResultsPath := ""
	if len(seenOutputs) != 0 || carry {
		canonicalResultsPath = configuredDeliveryResultsPath(root)
	}
	for _, diagnostic := range []string{junitOut, sarifOut, planOut, jsonOut} {
		if diagnostic == "" || canonicalResultsPath == "" {
			continue
		}
		if diagnostic == jsonOut && normalizeValidationOutputPath(diagnostic) == canonicalResultsPath {
			continue // Only the canonical JSON publisher may replace the result.
		}
		if aliasesDeliveryResult(root, diagnostic, canonicalResultsPath) {
			render(stdout, stderr).Failure(cliText(locale, "Diagnostic output would replace results_path.", "A saída de diagnóstico substituiria results_path."))
			return 2
		}
	}
	if carry {
		switch {
		case moduleFilter != "" || stackFilter != "" || workspaceFilter != "" || changedFrom != "" || changedTo != "":
			render(stdout, stderr).Failure(cliText(locale, "--carry refreshes the whole canonical result; it cannot be combined with --module, --stack, --workspace, --root-only, --changed-from or --changed-to", "--carry renova o resultado canônico inteiro; não combina com --module, --stack, --workspace, --root-only, --changed-from ou --changed-to"))
			return 2
		case canonicalResultsPath == "":
			render(stdout, stderr).Failure(cliText(locale, "--carry needs results_path in .pose/policy/delivery.json", "--carry exige results_path em .pose/policy/delivery.json"))
			return 2
		case normalizeValidationOutputPath(jsonOut) != canonicalResultsPath:
			render(stdout, stderr).Failure(fmt.Sprintf(cliText(locale, "--carry writes the canonical result: use --json-out %s", "--carry grava o resultado canônico: use --json-out %s"), shellOperand(canonicalResultsPath)))
			return 2
		}
	}
	// The report --report writes records this run, so it reads this run's own
	// output. It used to look for a pose-validate.latest.log that native
	// validation never writes, and every report said "Fill manually" and "No
	// validation output detected" under an outcome it could not support (spec
	// pose-validate-report-carries-its-run).
	// The report records this run from the run's own structured result, not
	// from its printed output (spec pose-cli-output-rendering-system R5).
	// Capturing stdout to re-parse it is what made every printed line a
	// contract.
	if stackFilter != "" && !map[string]bool{"node": true, "go": true, "rust": true, "java": true, "python": true, "dotnet": true, "contract": true}[stackFilter] {
		fmt.Fprintf(stderr, cliText(locale, "Error: invalid --stack: %s\n", "Erro: --stack inválido: %s\n"), stackFilter)
		return 2
	}
	if moduleFilter == ".." || strings.HasPrefix(moduleFilter, "../") || filepath.IsAbs(moduleFilter) {
		fmt.Fprintln(stderr, cliText(locale, "Error: --module must remain inside the project.", "Erro: --module deve permanecer dentro do projeto."))
		return 2
	}
	request := valcap.Request{Mode: mode, Stack: stackFilter, Module: moduleFilter, Workspace: workspaceFilter, From: changedFrom, To: changedTo, Results: canonicalResultsPath, Carry: carry, Jobs: jobs}
	show := &validationView{root: root, stdout: stdout, stderr: stderr, locale: locale, verbose: verbose, explain: explain, jsonOut: jsonOut, report: autoReport}
	// The signals stay caught until the results are written.
	defer func() {
		if show.stop != nil {
			show.stop()
		}
	}()
	project := validationProject(store.Root, posemodel.SettingsReader(store))
	project.Runner.Verbose, project.Runner.Stdout, project.Runner.Stderr, project.Runner.BeforeStream = verbose, stdout, stderr, func() { show.steps.Release() }
	result, err := project.Run(request, show)
	if err != nil {
		return validationRefused(err, stderr, locale)
	}
	run := result.Run
	r := show.out
	for _, line := range validationTimingNotes(run) {
		show.steps.Note(line)
	}
	show.steps.Summary()
	if run.Counts.Executed == 0 && run.Counts.Carried == 0 {
		fmt.Fprintln(stdout, "No modules/checks matched the matrix and filters.")
	}
	if run.Cancelled {
		r.Verdict(cliout.Verdict{State: cliout.StateFail, Text: cliText(locale, "validation cancelled", "validação cancelada")})
	} else if result.Tally.Required > 0 {
		r.Verdict(cliout.Verdict{State: cliout.StateFail, Text: cliText(locale, "required check failed", "check obrigatório falhou")})
	} else {
		if result.Tally.Optional > 0 {

			r.Finding(cliout.Finding{State: cliout.StateWarning, Code: "optional-check",
				Message: fmt.Sprintf(cliText(locale, "%d optional check(s) failed", "%d check(s) opcional(is) falharam"), result.Tally.Optional)})
		}
		r.Verdict(cliout.Verdict{State: cliout.StatePass})
	}

	usageFindings := make([]usageFinding, 0, run.Counts.Failed+run.Counts.OptionalFailed+run.Counts.Errored)
	for _, check := range run.Checks {
		if check.Outcome != "fail" && check.Outcome != "error" {
			continue
		}
		severity := check.Severity
		if check.Outcome == "error" {
			severity = "error"
		}
		usageFindings = append(usageFindings, usageFinding{ID: check.ID, Severity: severity})
	}
	noteUsageFindings(stdout, run.Outcome, usageFindings, true)
	for name, writer := range map[string]struct {
		path  string
		write func(string, string, validationRunResult) error
	}{
		"json":  {jsonOut, writeValidationJSON},
		"junit": {junitOut, writeValidationJUnit},
		"sarif": {sarifOut, writeValidationSARIF},
	} {
		if writer.path == "" {
			continue
		}
		target := filepath.Join(root, filepath.FromSlash(writer.path))
		if name == "json" && canonicalResultsPath != "" && normalizeValidationOutputPath(writer.path) == canonicalResultsPath {
			err := publishCanonicalValidationJSONIn(store, writer.path, canonicalResultsPath, run)
			if err != nil {
				if errors.Is(err, posemodel.ErrPublishUnsynced) {
					out := render(stdout, stderr)
					out.ContractLine(fmt.Sprintf("%s: %s", name, target))
					out.Finding(cliout.Finding{State: cliout.StateWarning, Code: "validation-result-durability",
						Message: fmt.Sprintf("%s result was published but durability is unconfirmed: %v", name, err)})
					return 1
				}
				render(io.Discard, stderr).Failure(fmt.Sprintf(cliText(locale, "writing %s result: %v", "escrevendo resultado %s: %v"), name, err))
				return 1
			}
			render(stdout, stderr).ContractLine(fmt.Sprintf("%s: %s", name, target))
			continue
		}
		if aliasesDeliveryResult(root, writer.path, configuredDeliveryResultsPath(root)) {
			render(stdout, stderr).Failure(cliText(locale, "Diagnostic output would replace results_path.", "A saída de diagnóstico substituiria results_path."))
			return 1
		}
		if err := writer.write(root, target, run); err != nil {
			fmt.Fprintf(stderr, cliText(locale, "Error: writing %s result: %v\n", "Erro: escrevendo resultado %s: %v\n"), name, err)
			return 1
		}
		fmt.Fprintf(stdout, "%s: %s\n", name, target)
	}
	project.Keep(request, run)
	if planOut != "" {
		head := ""
		if out, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "rev-parse", "HEAD")); err == nil {
			head = strings.TrimSpace(string(out))
		}
		plan := executionPlan{
			SchemaVersion: validationResultSchema,
			GeneratedAt:   run.GeneratedAt,
			ProjectID:     posemodel.DefaultProjectID(root),
			Spec:          reportTask,
			GitHead:       head,
			MatrixSHA256:  strings.TrimPrefix(run.MatrixSHA256, "sha256:"),
			Checks:        result.Isolated,
			Approval:      planApproval{Required: true},
		}
		if plan.Checks == nil {
			plan.Checks = []checkResult{}
		}
		target := filepath.Join(root, filepath.FromSlash(planOut))
		if aliasesDeliveryResult(root, planOut, configuredDeliveryResultsPath(root)) {
			render(stdout, stderr).Failure(cliText(locale, "Diagnostic output would replace results_path.", "A saída de diagnóstico substituiria results_path."))
			return 1
		}
		if err := writeExecutionPlan(root, target, plan); err != nil {
			fmt.Fprintf(stderr, cliText(locale, "Error: writing execution plan: %v\n", "Erro: escrevendo plano de execução: %v\n"), err)
			return 1
		}
		fmt.Fprintf(stdout, "plan: %s (%d isolated check(s); approval required before Harness execution)\n", target, len(plan.Checks))
	}
	if autoReport {
		if reportTask == "" {
			reportTask = "validate-native"
		}
		reportArgs := []string{"--task", reportTask, "--context", "auto-validate", "--validation-profile", run.Mode}
		// The outcome travels inside the summary, so it stays derived rather
		// than being recorded as a manual assertion.
		_ = runReportWith(root, reportArgs, nil, validationSummaryOf(run), io.Discard, stderr)
	}
	if run.Outcome == "fail" {
		return 1
	}
	return 0
}

// validationView prints a run as it happens, in matrix order.
type validationView struct {
	root                     string
	stdout, stderr           io.Writer
	locale                   cliLocale
	verbose, explain, report bool
	jsonOut                  string
	out                      *cliout.Renderer
	steps                    *cliout.StepSet
	step                     *cliout.Step
	stop                     func()
}

func (v *validationView) Scope(sel valcap.ScopeSelection, modules []validationModule) {
	if !v.explain {
		return
	}
	fmt.Fprintf(v.stdout, "[changed-scope] %s: %d changed file(s), %d/%d module(s) selected\n", sel.Range(), len(sel.Changed), len(sel.Selected), len(modules))
	for _, m := range modules {
		if reason, ok := sel.Selected[m.Rel]; ok {
			fmt.Fprintf(v.stdout, "  + %s: %s\n", m.Rel, reason)
		} else {
			fmt.Fprintf(v.stdout, "  - %s: not affected by %s\n", m.Rel, sel.Range())
		}
	}
}

func (v *validationView) Carry(record valcap.CarryRecord, modules []validationModule) {
	out := render(v.stdout, v.stderr)
	if !record.Used {
		out.ContractLine("[carry] full run: " + record.Reason)
		return
	}
	out.ContractLine(fmt.Sprintf("[carry] base %s: %d changed file(s), %d/%d module(s) run", record.BaseHead, record.Changed, len(record.Selected), len(modules)))
	if !v.explain {
		return
	}
	for _, m := range modules {
		if reason, ok := record.Selected[m.Rel]; ok {
			out.ContractLine("  + " + m.Rel + ": " + reason)
		} else {
			out.ContractLine("  = " + m.Rel + ": carried from " + record.BaseHead)
		}
	}
}

func (v *validationView) Begin(steps int, jobs func() int) (context.Context, func(string) func()) {
	r := render(v.stdout, v.stderr)
	v.out = r
	// A run recorded somewhere else is not the evidence a close reads (spec
	// pose-engine-diagnoses-operating-pitfalls R5). It is said before the
	// checks run, so a run that fails later, at the checks, the export or
	// the plan, still names the canonical command (batch round 32, N402).
	if hint := validationEvidenceHint(configuredDeliveryResultsPath(v.root), v.jsonOut, v.report, v.locale); hint != "" {
		r.Hint(hint)
	}
	r.SetVerbose(v.verbose)
	for _, warning := range foreignProjectEnv(v.root, os.Getenv) {
		r.Hint(warning)
	}
	v.steps = r.Steps(steps)
	most := jobs()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	v.stop = stop
	// The first signal cancels the run; a second one acts as it always did,
	// even while the run shuts down (review round 1, B4).
	go func() {
		<-ctx.Done()
		stop()
	}()
	if profile := r.ErrProfile(); profile.TTY && !profile.Quiet {
		r.Hint(fmt.Sprintf(cliText(v.locale, "jobs is a maximum (%d). Executed includes checks cancelled before launch. wall_seconds covers dispatch through ordered results, including waits and excluding setup and exports.", "jobs é o máximo (%d). Executed inclui checks cancelados antes de iniciar. wall_seconds vai do despacho até os resultados em ordem, incluindo esperas e excluindo preparação e exportação."), most))
		if most > 1 && cliout.IsTerminal(v.stderr) {
			return ctx, (&validationProgress{out: v.stderr}).start
		}
	}
	return ctx, nil
}

func (v *validationView) Module(plan valcap.ModulePlan) {
	v.steps.Note(fmt.Sprintf("[module] %s (%s, mode=%s)", plan.Module.Rel, plan.Stack, plan.Mode))
}

// A skipped check used to print nothing at all, so a reader could not tell it
// from one that never existed (R7).
func (v *validationView) Skipped(check validationCheck, reason string) {
	v.steps.Start(check.Name, "").Resolve(cliout.StateSkipped, reason)
}

func (v *validationView) Started(check validationCheck, result checkResult) {
	v.step = v.steps.Start(check.Name, strings.TrimSpace(check.Program+" "+strings.Join(check.Args, " "))).Named(result.ID)
}

func (v *validationView) Finished(result checkResult) {
	note := ""
	if result.LimitState != "" {
		note = result.LimitState
	} else if result.ExitCode != nil {
		note = fmt.Sprintf("exit=%d", *result.ExitCode)
	}
	failed := result.Outcome == "fail" || result.Outcome == "error"
	if failed {
		// The summary names what failed inside the check too, so the
		// last lines a publish keeps say which tests to look at.
		if what := failedTestsIn(result.Output); what != "" {
			v.step.Named(result.ID + " (" + what + ")")
		}
	}
	v.step.Resolve(cliout.StateFromKey(result.Outcome), note)
	if failed && !v.verbose {
		v.step.Detail(failureExcerpt(result.Output), v.jsonOut)
	}
}

// validationRefused says why a run did not start.
func validationRefused(err error, stderr io.Writer, locale cliLocale) int {
	say := func(code int, en, pt string, args ...any) int {
		fmt.Fprintf(stderr, cliText(locale, en, pt), args...)
		return code
	}
	refused := valcap.AsRefusal(err)
	if refused == nil {
		return say(1, "Error: %v\n", "Erro: %v\n", err)
	}
	switch refused.Stage {
	case valcap.RefusedMatrix:
		return say(2, "Error: validation matrix not found at %s\n", "Erro: matriz de validação não encontrada em %s\n", refused.Detail)
	case valcap.RefusedSyntax:
		return say(2, "Error: invalid validation matrix: %v\n", "Erro: matriz de validação inválida: %v\n", refused.Err)
	case valcap.RefusedPath:
		return say(2, "Error: invalid validation matrix path: %v\n", "Erro: path inválido na matriz de validação: %v\n", refused.Err)
	case valcap.RefusedContract:
		return say(2, "Error: invalid delivery validation contract: %v\n", "Erro: contrato de validação de delivery inválido: %v\n", refused.Err)
	case valcap.RefusedLegacy:
		return say(2, "Error: legacy shell 'command' checks are unsupported; migrate each check to program + args + env.\n", "Erro: checks shell legados em 'command' não são suportados; migre cada check para program + args + env.\n")
	case valcap.RefusedDiscovery:
		return say(1, "Error: discovering modules: %v\n", "Erro: descobrir módulos: %v\n", refused.Err)
	case valcap.RefusedWorkspace:
		return say(2, "Error: no module's manifest name matches --workspace %q.\n", "Erro: nenhum module tem name de manifesto igual a --workspace %q.\n", refused.Detail)
	case valcap.RefusedOverride:
		return say(2, "Error: moduleOverrides contains a path outside the project: %s\n", "Erro: moduleOverrides contém path fora do projeto: %s\n", refused.Detail)
	case valcap.RefusedRange:
		return say(2, "Error: --changed-to requires --changed-from.\n", "Erro: --changed-to exige --changed-from.\n")
	default:
		return say(2, "Error: changed-scope selection: %v\n", "Erro: seleção por escopo alterado: %v\n", refused.Err)
	}
}

// tailLines keeps the last n lines of a check's captured output: enough to see
// why it failed, with the full output one path away.
// goTestFailure matches the lines go test prints for what failed: a test
// (--- FAIL: name), a package that did not build, a panic.
var goTestFailure = regexp.MustCompile(`^\s*--- FAIL: (\S+)|^FAIL\s+(\S+)\s+\[(build failed|setup failed)\]|^(panic): `)

// failedTestsIn names, from a check's output, the tests that failed, the
// packages that did not build and a panic, at most five and then "+N";
// "" when the output names none, as a check that is not go test.
func failedTestsIn(output string) string {
	seen := map[string]bool{}
	names := []string{}
	named := false
	for _, line := range strings.Split(output, "\n") {
		// A package that failed with no failure named in it exited on its
		// own (os.Exit, log.Fatal, a detected race): the package is what
		// failed (spec pose-a-failed-package-is-named).
		if pkg := goTestPackageFailure.FindStringSubmatch(line); pkg != nil {
			if !named && !seen[pkg[1]] {
				seen[pkg[1]] = true
				names = append(names, pkg[1])
			}
			named = false
			continue
		}
		m := goTestFailure.FindStringSubmatch(line)
		name := ""
		switch {
		case m == nil:
			continue
		case m[1] != "":
			name = m[1]
		case m[2] != "":
			name = m[2] + " " + m[3]
		default:
			name = m[4]
		}
		named = true
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	if len(names) > 5 {
		names = append(names[:5], fmt.Sprintf("+%d", len(names)-5))
	}
	return strings.Join(names, ", ")
}

// goTestPackageFailure is a package's failed result line, with its time;
// goTestPackageResult is any package's result line.
var (
	goTestPackageFailure = regexp.MustCompile(`^FAIL\s+(\S+)\s+[0-9.]+s$`)
	goTestPackageResult  = regexp.MustCompile(`^(ok|FAIL|\?)\s+\S+`)
)

// goTestPackageLeadLines bounds the lines an excerpt shows before a package
// that failed with no failure named in it.
const goTestPackageLeadLines = 15

// goTestBoundary ends the excerpt of one failure: the next test's start or
// result, or the package's.
var goTestBoundary = regexp.MustCompile(`^\s*(=== (RUN|PAUSE|CONT|NAME)|--- (PASS|FAIL|SKIP):)|^(PASS|FAIL)$|^(ok|FAIL|---)\s`)

// failureExcerptLines bounds the excerpt a failed check prints.
const failureExcerptLines = 40

// failureExcerpt is what a failed check shows: each go test failure with the
// lines it printed, and a panic with its first lines, at most
// failureExcerptLines; the last ten lines when the output holds none, as a
// check that is not go test (spec pose-operator-flow-gaps-of-2026-12-15 R5).
func failureExcerpt(output string) string {
	lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
	out := []string{}
	named := false
	for i := 0; i < len(lines) && len(out) < failureExcerptLines; i++ {
		if goTestPackageFailure.MatchString(lines[i]) {
			// What made the package fail precedes its result line: the
			// lines since the previous package's result, at most
			// goTestPackageLeadLines.
			if !named {
				start := i
				for start > 0 && i-start < goTestPackageLeadLines && !goTestPackageResult.MatchString(lines[start-1]) {
					start--
				}
				for _, line := range lines[start : i+1] {
					if len(out) < failureExcerptLines {
						out = append(out, line)
					}
				}
			}
			named = false
			continue
		}
		m := goTestFailure.FindStringSubmatch(lines[i])
		if m == nil || m[2] != "" {
			continue
		}
		named = true
		out = append(out, lines[i])
		for j := i + 1; j < len(lines) && len(out) < failureExcerptLines; j++ {
			if m[4] == "" && goTestBoundary.MatchString(lines[j]) || m[4] != "" && j-i > 10 {
				break
			}
			out = append(out, lines[j])
			i = j
		}
	}
	if len(out) == 0 {
		return tailLines(output, 10)
	}
	if len(out) >= failureExcerptLines {
		out = append(out, "…")
	}
	return strings.Join(out, "\n")
}

func tailLines(text string, n int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) <= n {
		return strings.Join(lines, "\n")
	}
	return strings.Join(lines[len(lines)-n:], "\n")
}

func validationSummaryOf(run validationRunResult) *validationSummary {
	summary := &validationSummary{Outcome: run.Outcome}
	for _, check := range run.Checks {
		if check.CarriedFrom != "" {
			// Carried, not executed: kept apart with where and when it ran
			// (spec pose-validate-carry-report-and-closeout-coverage R1, R2).
			carriedLine := fmt.Sprintf("[%s] %s (carried from %s, generated at %s)", check.Outcome, check.ID, check.CarriedFrom, check.CarriedGeneratedAt)
			// The skip reason and exit code the check had, as an executed
			// check shows them (review round 1, N6).
			if check.SkipReason != "" {
				carriedLine += " (" + check.SkipReason + ")"
			}
			if check.ExitCode != nil {
				carriedLine += fmt.Sprintf(" exit=%d", *check.ExitCode)
			}
			summary.Carried = append(summary.Carried, carriedLine)
			continue
		}
		command := strings.TrimSpace(check.Program + " " + strings.Join(check.Args, " "))
		if check.Outcome != "skipped" && command != "" {
			summary.Commands = append(summary.Commands, command)
		}
		line := "- [" + check.Outcome + "] " + check.ID
		switch {
		case check.SkipReason != "":
			line += " (" + check.SkipReason + ")"
		case check.DurationSeconds > 0:
			line += fmt.Sprintf(" (%.1fs)", check.DurationSeconds)
		}
		if check.ExitCode != nil {
			line += fmt.Sprintf(" exit=%d", *check.ExitCode)
		}
		summary.Results = append(summary.Results, line)
	}
	// The report records the run's verdict too, built from the outcome rather
	// than copied from the printed line, so the recorded evidence keeps its
	// shape while the terminal is free to change.
	if run.Counts.OptionalFailed > 0 {
		summary.Results = append(summary.Results, fmt.Sprintf("Warning: %d optional check(s) failed.", run.Counts.OptionalFailed))
	}
	switch run.Outcome {
	case "fail":
		summary.Results = append(summary.Results, "Result: FAILURE (required check failed)")
	default:
		summary.Results = append(summary.Results, "Result: SUCCESS")
	}
	return summary
}

func resolveOutputPath(root, out string) string {
	if out == "" {
		return ""
	}
	return posemodel.ResolveInstanceRef(root, out)
}

// foreignProjectEnv names the project variables of the environment that
// point to another project than root: the checks inherit them and resolve
// that project instead (spec pose-engine-diagnoses-operating-pitfalls R3).
func foreignProjectEnv(root string, getenv func(string) string) []string {
	out := []string{}
	const fix = "; the checks inherit it: unset it for this run"
	// The values are the environment's: quoted, so a newline in one cannot
	// read as another diagnostic (batch round 30, N11).
	if v := getenv("POSE_PROJECT_ROOT"); v != "" && !sameCLIProjectRoot(v, root) {
		out = append(out, "POSE_PROJECT_ROOT points to "+strconv.Quote(v)+", not to this project"+fix)
	}
	// Both directions of the binding are checked, as the resolver checks
	// them: the ids the roots map binds to this root, and where it maps this
	// project's id (batch round 31, Binding).
	here := []string{}
	roots, err := posemodel.ParseRootsJSON(getenv("POSE_PROJECT_ROOTS"))
	if err != nil {
		out = append(out, "POSE_PROJECT_ROOTS does not read: "+err.Error()+fix)
	} else if len(roots) > 0 {
		for id, path := range roots {
			if sameCLIProjectRoot(path, root) {
				here = append(here, id)
			}
		}
		sort.Strings(here)
		switch len(here) {
		case 0:
			out = append(out, "POSE_PROJECT_ROOTS names no root at this project"+fix)
		case 1:
		default:
			out = append(out, "POSE_PROJECT_ROOTS binds this project to more than one id ("+strings.Join(here, ", ")+")"+fix)
		}
	}
	declared := ""
	if id, ok, err := posemodel.ReadProjectFile(root); err == nil && ok {
		declared = id
	}
	if declared != "" && len(here) == 1 && here[0] != declared {
		out = append(out, "POSE_PROJECT_ROOTS binds this project to "+strconv.Quote(here[0])+", and .pose/project.json declares "+declared+fix)
	}
	// The default project ID is compared with what .pose/project.json
	// declares, with or without a roots map, as the resolver does; a map
	// alias does not stand in for the declaration (batch round 30, N2).
	envID := getenv("POSE_DEFAULT_PROJECT_ID")
	want := declared
	if want == "" && len(here) == 1 {
		want = here[0]
	}
	if envID != "" && want != "" && envID != want {
		out = append(out, "POSE_DEFAULT_PROJECT_ID is "+strconv.Quote(envID)+", and this project is "+want+fix)
	}
	// This project's id mapped to another root is a binding the resolver
	// refuses, whatever binds this root.
	self := want
	if self == "" {
		self = envID
	}
	if path, ok := roots[self]; ok && self != "" && !sameCLIProjectRoot(path, root) {
		out = append(out, "POSE_PROJECT_ROOTS maps "+self+", this project's id, to "+strconv.Quote(path)+fix)
	}
	return out
}

// validationEvidenceHint says when a run's recorded results are not the
// closeout evidence: written to another file than results_path, or only as a
// report.
func validationEvidenceHint(resultsPath, jsonOut string, report bool, locale cliLocale) string {
	if resultsPath == "" || (jsonOut == "" && !report) {
		return ""
	}
	if jsonOut != "" && normalizeValidationOutputPath(jsonOut) == resultsPath {
		return ""
	}
	return fmt.Sprintf(cliText(locale,
		"these results are not the closeout evidence: pose close and the review seal read %s; record it with `pose validate --json-out %s`",
		"estes resultados não são a evidência do fechamento: o pose close e o selo da revisão leem %s; grave-a com `pose validate --json-out %s`"), resultsPath, shellOperand(resultsPath))
}

// shellOperand writes a path into a suggested command as one shell operand:
// as is when it holds only characters no shell splits or expands, quoted
// otherwise (batch round 30, N5).
func shellOperand(s string) string {
	// A path that starts with a dash would be read as an option: it is
	// quoted as ./-path (batch round 31, Operand).
	if strings.HasPrefix(s, "-") {
		s = "./" + s
	}
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._/@%+=:,-", r))
	}) < 0 {
		return s
	}
	return shellQuote(s)
}
