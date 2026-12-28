package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/core"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
	valcap "github.com/harne8/pose-mcp/internal/validate"
)

type validationWhen = valcap.When
type validationCheck = valcap.Check

// validationEntry is one line of a validation run, in matrix order: a module
// note, a skipped check or a check to execute.
type validationEntry struct {
	progress  *validationProgress
	note      string
	check     validationCheck
	moduleDir string
	// skip is why the check does not run. silent marks a changed-scope skip,
	// recorded in order without a step line.
	skip     string
	silent   bool
	isolated bool
	// carried marks a check whose result comes from the canonical base (spec
	// pose-validate-carries-unchanged-checks R4); it is silent and never runs.
	carried bool
	result  checkResult
	done    chan struct{}
	// recordPath is where a check that runs Go test slices may list what it
	// ran, and record what it listed (spec
	// pose-validate-derives-integration-checks R1).
	recordPath string
	record     *testRecord
}

// resolveWhen evaluates the check's condition at the moment it would start,
// so an earlier check, finished by then, can decide it (review round 1, B1).
func (e *validationEntry) resolveWhen() {
	if e.skip == "" {
		e.skip = validationSkipReason(e.moduleDir, e.check.When)
	}
}

func validationRunner() valcap.Runner {
	return valcap.Runner{Processes: core.SystemProcesses(), Configure: func(cmd *exec.Cmd) {
		setProcessGroup(cmd)
		cmd.Cancel = func() error { return killProcessGroup(cmd) }
	}}
}
func (e *validationEntry) execute(parent context.Context, matrix validationMatrix, verbose bool, stdout, stderr io.Writer, beforeStream func()) {
	runner := validationRunner()
	runner.Verbose, runner.Stdout, runner.Stderr, runner.BeforeStream = verbose, stdout, stderr, beforeStream
	runner.RecordPath = e.recordPath
	runner.OnRecord = func(path string) {
		if record, ok := readTestRecord(path); ok {
			e.record = &record
		}
	}
	if e.progress != nil {
		runner.Progress = e.progress.start
	}
	valcap.Execute(parent, runner, e.moduleDir, e.check, matrix, &e.result)
}

// markCancelled records a check the run's cancellation stopped or kept from
// starting.
func (e *validationEntry) markCancelled() {
	e.result.MarkCancelled()
}

// dispatchValidationEntries starts the entries in matrix order, up to jobs at
// a time; an exclusive check waits for the running ones and runs alone (spec
// pose-validate-concurrent-steps R1–R2). A cancelled run starts nothing more.
func dispatchValidationEntries(ctx context.Context, entries []*validationEntry, jobs int, matrix validationMatrix) {

	valcap.Dispatch(ctx, entries, jobs, valcap.Hooks[*validationEntry, testCoverage]{
		Eligible:  func(e *validationEntry) bool { return e.note == "" && !e.silent && !e.isolated },
		Plain:     func(e *validationEntry) bool { _, _, plain := plainGoTestSelection(e.check, os.Getenv); return plain },
		SetRecord: func(e *validationEntry, path string) { e.recordPath = path },
		Exclusive: func(e *validationEntry) bool { return e.check.Exclusive },
		Ready:     func(e *validationEntry) bool { e.resolveWhen(); return e.skip == "" },
		Execute:   func(e *validationEntry) { e.execute(ctx, matrix, false, nil, nil, nil) },
		Cancel:    func(e *validationEntry) { e.markCancelled() },
		Finish:    func(e *validationEntry) { close(e.done) },
		Coverage:  coverageOf,
		Derived:   func(e *validationEntry, c testCoverage) bool { return deriveFromSlices(e, c, os.Getenv) },
	})

}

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

// isAndroidModule reads and writes the filesystem directly; isAndroidModuleIn takes the
// operation's files.
func isAndroidModule(moduleDir string) bool {
	return isAndroidModuleIn(posemodel.NativeFiles(), moduleDir)
}

// validationSkipReason returns the deterministic selection reason when a
// check must be skipped ("" = run it). Every skip is recorded with its
// reason in the structured result (spec pose-structured-validation-results).
func validationSkipReason(module string, when validationWhen) string {
	return valcap.SkipReason(module, when)
}

func validateStructuredMatrixPaths(matrix validationMatrix) error {
	validate := func(scope string, checks []validationCheck) error {
		for index, check := range checks {
			for field, path := range map[string]string{"fileExists": check.When.FileExists, "fileNotExists": check.When.FileNotExists} {
				if !confinedRelativePath(path) {
					return fmt.Errorf("%s.checks[%d].when.%s must remain inside its module", scope, index, field)
				}
			}
			for i, path := range check.When.FileNotExistsAny {
				if !confinedRelativePath(path) {
					return fmt.Errorf("%s.checks[%d].when.fileNotExistsAny[%d] must remain inside its module", scope, index, i)
				}
			}
		}
		return nil
	}
	for name, stack := range matrix.Stacks {
		if err := validate("stacks."+name, stack.Checks); err != nil {
			return err
		}
	}
	for name, override := range matrix.ModuleOverrides {
		if err := validate("moduleOverrides."+name, override.Checks); err != nil {
			return err
		}
	}
	return nil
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

func matrixHasLegacyChecks(matrix validationMatrix) bool {
	for _, stack := range matrix.Stacks {
		for _, check := range stack.Checks {
			if check.Command != "" {
				return true
			}
		}
	}
	for _, override := range matrix.ModuleOverrides {
		for _, check := range override.Checks {
			if check.Command != "" {
				return true
			}
		}
	}
	return false
}

func cmdValidate(root string, args []string, stdout, stderr io.Writer) int {
	return cmdValidateWithStore(cliGovernedStore(root), args, stdout, stderr)
}

// Closeout already holds its root lease. Keep that Store through canonical
// result publication instead of trying to acquire a second, competing lease.
func cmdValidateWithStore(store posemodel.Store, args []string, stdout, stderr io.Writer) int {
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
	var isolationChecks []checkResult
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
	// HEAD and its movement witness are pinned before any plan input is read:
	// the matrix and the module discovery then belong to this head, or the
	// end-of-run comparison sees the move (review round 13, N37).
	pinnedHead := ""
	if head, err := gitOutputBounded(root, 1024, "rev-parse", "HEAD"); err == nil {
		pinnedHead = strings.TrimSpace(string(head))
	}
	startReflog := movementWitness(root, pinnedHead)
	// The working copy must match the pinned head before the plan inputs are
	// read, by the same full predicate checked at the end: status, hidden
	// index entries and submodule checkouts (review round 14, N40 and N41).
	startedClean := pinnedHead != "" && validationMaterialClean(root, pinnedHead)
	matrixPath := posemodel.InstancePath(root, "indexes/validation-matrix.json")
	raw, err := os.ReadFile(matrixPath)
	if err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: validation matrix not found at %s\n", "Erro: matriz de validação não encontrada em %s\n"), matrixPath)
		return 2
	}
	matrix, err := parseValidationMatrix(raw)
	if err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: invalid validation matrix: %v\n", "Erro: matriz de validação inválida: %v\n"), err)
		return 2
	}
	if err := validateStructuredMatrixPaths(matrix); err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: invalid validation matrix path: %v\n", "Erro: path inválido na matriz de validação: %v\n"), err)
		return 2
	}
	if err := validateDeliveryMatrixContract(matrix); err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: invalid delivery validation contract: %v\n", "Erro: contrato de validação de delivery inválido: %v\n"), err)
		return 2
	}
	if matrixHasLegacyChecks(matrix) {
		fmt.Fprintln(stderr, cliText(locale, "Error: legacy shell 'command' checks are unsupported; migrate each check to program + args + env.", "Erro: checks shell legados em 'command' não são suportados; migre cada check para program + args + env."))
		return 2
	}
	if mode == "" {
		mode = matrix.Defaults.Mode
		if mode == "" {
			mode = "strict"
		}
	}
	modules, err := discoverValidationModules(root)
	if err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: discovering modules: %v\n", "Erro: descobrir módulos: %v\n"), err)
		return 1
	}
	if workspaceFilter != "" {
		resolved, ok := resolveWorkspaceModulePath(root, modules, workspaceFilter)
		if !ok {
			fmt.Fprintf(stderr, cliText(locale, "Error: no module's manifest name matches --workspace %q.\n", "Erro: nenhum module tem name de manifesto igual a --workspace %q.\n"), workspaceFilter)
			return 2
		}
		moduleFilter = resolved
	}
	knownModules := map[string]bool{}
	for _, module := range modules {
		knownModules[module.Rel] = true
	}
	for rel, override := range matrix.ModuleOverrides {
		clean := filepath.ToSlash(filepath.Clean(rel))
		if clean == ".." || strings.HasPrefix(clean, "../") || filepath.IsAbs(rel) {
			fmt.Fprintf(stderr, cliText(locale, "Error: moduleOverrides contains a path outside the project: %s\n", "Erro: moduleOverrides contém path fora do projeto: %s\n"), rel)
			return 2
		}
		if knownModules[clean] {
			if override.Stack != "" {
				for idx := range modules {
					if modules[idx].Rel == clean {
						modules[idx].Stack = override.Stack
					}
				}
			}
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(clean))
		if info, err := os.Stat(abs); err == nil && info.IsDir() {
			stack := override.Stack
			if stack == "" {
				stack = "contract"
			}
			modules = append(modules, validationModule{Rel: clean, Abs: abs, Stack: stack})
			knownModules[clean] = true
		}
	}
	sort.Slice(modules, func(i, j int) bool { return modules[i].Rel < modules[j].Rel })
	var scope *scopeSelection
	if changedTo != "" && changedFrom == "" {
		fmt.Fprintln(stderr, cliText(locale, "Error: --changed-to requires --changed-from.", "Erro: --changed-to exige --changed-from."))
		return 2
	}
	if changedFrom != "" {
		sel, err := computeChangedScope(root, changedFrom, changedTo, modules)
		if err != nil {
			fmt.Fprintf(stderr, cliText(locale, "Error: changed-scope selection: %v\n", "Erro: seleção por escopo alterado: %v\n"), err)
			return 2
		}
		scope = &sel
		if explain {
			fmt.Fprintf(stdout, "[changed-scope] %s: %d changed file(s), %d/%d module(s) selected\n", sel.rangeLabel(), len(sel.Changed), len(sel.Selected), len(modules))
			for _, m := range modules {
				if reason, ok := sel.Selected[m.Rel]; ok {
					fmt.Fprintf(stdout, "  + %s: %s\n", m.Rel, reason)
				} else {
					fmt.Fprintf(stdout, "  - %s: not affected by %s\n", m.Rel, sel.rangeLabel())
				}
			}
		}
	}
	run := validationRunResult{
		SchemaVersion: validationResultSchema,
		GeneratedAt:   core.SystemClock().Now().UTC().Format(time.RFC3339),
		Mode:          mode,
		StackFilter:   stackFilter,
		ModuleFilter:  moduleFilter,
		Checks:        []checkResult{},
	}
	matrixDigest := sha256.Sum256(raw)
	run.MatrixSHA256 = "sha256:" + hex.EncodeToString(matrixDigest[:])
	run.EngineVersion = validationEngineIdentity()
	// The head is pinned before anything is planned: selection, carried
	// results and the end-of-run comparison all name this one commit (review
	// round 5, N14).
	run.GitHead = pinnedHead
	var carryState valcap.CarryPlan
	if carry {
		carryState = planCarry(root, canonicalResultsPath, mode, run.MatrixSHA256, run.GitHead, matrix, modules)
		run.Carry = carryState.Record
		out := render(stdout, stderr)
		if !carryState.Record.Used {
			out.ContractLine("[carry] full run: " + carryState.Record.Reason)
		} else {
			out.ContractLine(fmt.Sprintf("[carry] base %s: %d changed file(s), %d/%d module(s) run", carryState.Record.BaseHead, carryState.Record.Changed, len(carryState.Record.Selected), len(modules)))
			if explain {
				for _, m := range modules {
					if reason, ok := carryState.Record.Selected[m.Rel]; ok {
						out.ContractLine("  + " + m.Rel + ": " + reason)
					} else {
						out.ContractLine("  = " + m.Rel + ": carried from " + carryState.Record.BaseHead)
					}
				}
			}
		}
	}
	if graph, err := buildCurrentDeliveryGraph(root); err == nil {
		run.ProvenanceDigest = graph.ProvenanceDigest
		run.ScopeProvenance = map[string]string{}
		seenSpecs := map[string]bool{}
		for _, set := range graph.ChangeSets {
			if set.Spec != "" {
				seenSpecs[set.Spec] = true
			}
		}
		// The binding names the committed tree. Checks run on the working copy, so a
		// working copy that differs from it in any material path validated something
		// else: the run then records the binding as unavailable.
		clean := materialWorktreeClean(root)
		for spec := range seenSpecs {
			run.ScopeProvenance[spec] = posemodel.ScopedDeliveryProvenanceDigest(graph, spec)
			if !clean {
				if run.MaterialProvenance == nil {
					run.MaterialProvenance = map[string]string{}
				}
				run.MaterialProvenance[spec] = posemodel.MaterialBindingUnavailable
			} else if material, ok := posemodel.MaterialBinding(graph, spec); ok {
				if run.MaterialProvenance == nil {
					run.MaterialProvenance = map[string]string{}
				}
				run.MaterialProvenance[spec] = material
			}
		}
	}
	var tally valcap.Tally
	r := render(stdout, stderr)
	// A run recorded somewhere else is not the evidence a close reads (spec
	// pose-engine-diagnoses-operating-pitfalls R5). It is said before the
	// checks run, so a run that fails later, at the checks, the export or
	// the plan, still names the canonical command (batch round 32, N402).
	if hint := validationEvidenceHint(configuredDeliveryResultsPath(root), jsonOut, autoReport, locale); hint != "" {
		r.Hint(hint)
	}
	r.SetVerbose(verbose)
	for _, warning := range foreignProjectEnv(store.Root, os.Getenv) {
		r.Hint(warning)
	}
	filters := valcap.Filters{Stack: stackFilter, Module: moduleFilter, Mode: mode}
	if scope != nil {
		filters.OutOfScope = func(rel string) string {
			if _, selected := scope.Selected[rel]; !selected {
				return "changed-scope: module not affected by " + scope.rangeLabel()
			}
			return ""
		}
	}
	plans, planned := valcap.Plan(modules, matrix, filters, carryState)
	steps := r.Steps(planned)
	var entries []*validationEntry
	for _, plan := range plans {
		if plan.Active {
			entries = append(entries, &validationEntry{note: fmt.Sprintf("[module] %s (%s, mode=%s)", plan.Module.Rel, plan.Stack, plan.Mode)})
		}
		for _, step := range plan.Steps {
			entry := &validationEntry{check: step.Check, result: step.Result, isolated: step.Isolated, skip: step.Skip, carried: step.Carried, silent: !plan.Active}
			if plan.Active {
				entry.moduleDir = plan.Module.Abs
				entry.done = make(chan struct{})
			}
			entries = append(entries, entry)
		}
	}
	// Checks run up to jobs at a time; results are shown and counted here,
	// in matrix order, whatever order they finish in (spec
	// pose-validate-concurrent-steps R1). --verbose streams a check's output,
	// so it runs them one at a time.
	jobsSource := "flag"
	if jobs == 0 {
		// machine.jobs, then the engine's default (spec
		// pose-machine-use-settings R2).
		choice := posemodel.SettingsReader(store).MachineJobs()
		// The machine is sampled only for a choice that uses it (batch
		// review round 8, N7).
		var resources valcap.Resources
		if choice.Mode != "fixed" {
			resources = valcap.EffectiveResources(os.ReadFile, runtime.NumCPU())
		}
		switch choice.Mode {
		case "fixed":
			jobs, jobsSource = choice.N, "setting machine.jobs"
		case settingapi.MachineJobsAll:
			jobs, jobsSource = valcap.AllJobs(resources), "setting machine.jobs=all"
			// Which branch all took is said: the memory budget, or the
			// ceiling of 4 when that budget is not established (batch review
			// round 7, N5).
			if !resources.MemoryKnown || resources.Unresolved {
				jobsSource += ", memory budget not established: at most 4"
			}
		default:
			// Where auto came from is reported, and a stored value set aside
			// says why (batch review F2).
			jobs, jobsSource = valcap.DefaultJobs(resources), "auto ("+choice.Source+")"
			if choice.Source == "setting machine.jobs" {
				jobsSource = "setting machine.jobs=auto"
			}
			if choice.Problem != "" {
				// A source label, never the rejected value (batch review,
				// machine-use F2).
				jobsSource = "auto: machine.jobs was set aside as not valid"
				if choice.FileUnreadable {
					jobsSource = "auto: the settings file was set aside as unreadable"
				}
			}
		}
	}
	if verbose {
		jobs, jobsSource = 1, "--verbose"
	}
	run.Jobs = jobs
	run.JobsSource = jobsSource
	runCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	// The first signal cancels the run; a second one acts as it always did,
	// even while the run shuts down (review round 1, B4).
	go func() {
		<-runCtx.Done()
		stopSignals()
	}()
	if profile := r.ErrProfile(); profile.TTY && !profile.Quiet {
		r.Hint(fmt.Sprintf(cliText(locale, "jobs is a maximum (%d). Executed includes checks cancelled before launch. wall_seconds covers dispatch through ordered results, including waits and excluding setup and exports.", "jobs é o máximo (%d). Executed inclui checks cancelados antes de iniciar. wall_seconds vai do despacho até os resultados em ordem, incluindo esperas e excluindo preparação e exportação."), jobs))
		if jobs > 1 && cliout.IsTerminal(stderr) {
			progress := &validationProgress{out: stderr}
			for _, entry := range entries {
				entry.progress = progress
			}
		}
	}
	wallStart := core.SystemClock().Now()
	if jobs > 1 {
		go dispatchValidationEntries(runCtx, entries, jobs, matrix)
	}
	for _, entry := range entries {
		if entry.note != "" {
			steps.Note(entry.note)
			continue
		}
		if entry.carried {
			// A carried result counts toward the outcome exactly as it did in
			// its own run; a carried failure stays a failure (R4).
			tally.Add(&run, entry.result, true)
			continue
		}
		if !entry.silent && !entry.isolated {
			if jobs > 1 {
				<-entry.done
			} else if runCtx.Err() != nil {
				entry.markCancelled()
			} else {
				entry.resolveWhen()
			}
		}
		if entry.skip != "" {
			entry.result.Outcome, entry.result.SkipReason = "skipped", entry.skip

			if entry.isolated {
				entry.result.Isolation = "required"
				isolationChecks = append(isolationChecks, entry.result)
			}
			tally.Add(&run, entry.result, false)
			// A skipped check used to print nothing at all, so a reader
			// could not tell it from one that never existed (R7).
			if !entry.silent {
				steps.Start(entry.check.Name, "").Resolve(cliout.StateSkipped, entry.skip)
			}
			continue
		}

		step := steps.Start(entry.check.Name, strings.TrimSpace(entry.check.Program+" "+strings.Join(entry.check.Args, " "))).Named(entry.result.ID)
		if jobs == 1 && entry.result.Outcome == "" {
			entry.execute(runCtx, matrix, verbose, stdout, stderr, steps.Release)
		}
		result := &entry.result
		note := ""
		if result.LimitState != "" {
			note = result.LimitState
		} else if result.ExitCode != nil {
			note = fmt.Sprintf("exit=%d", *result.ExitCode)
		}
		if result.Outcome == "fail" || result.Outcome == "error" {
			// The summary names what failed inside the check too, so the
			// last lines a publish keeps say which tests to look at.
			if what := failedTestsIn(result.Output); what != "" {
				step.Named(result.ID + " (" + what + ")")
			}
		}
		step.Resolve(cliout.StateFromKey(result.Outcome), note)
		if !verbose && (result.Outcome == "fail" || result.Outcome == "error") {
			step.Detail(failureExcerpt(result.Output), jsonOut)
		}
		tally.Add(&run, *result, false)
	}
	run.WallSeconds = time.Since(wallStart).Seconds()
	// A check that changed a tracked file changed the material it ran over: the
	// committed tree no longer describes what was validated.
	endedClean := materialTrackedUnchanged(root)
	// The run validated its recorded head only if HEAD never moved: a commit
	// made while checks ran would let them observe code the record does not
	// name (review round 4, N10).
	endHead := ""
	if head, err := gitOutputBounded(root, 1024, "rev-parse", "HEAD"); err == nil {
		endHead = strings.TrimSpace(string(head))
	}
	// Untracked material created while checks ran counts too (review round 8,
	// N21): only ignored files may differ from the recorded head.

	// Equal endpoints do not show HEAD never moved: H -> H' -> H leaves them
	// equal. The reflog must not have grown (review round 12, N34).
	// The witness covers HEAD and every submodule's HEAD: a submodule moved
	// away and back while checks ran is movement too (review round 15, N43).
	endReflog := movementWitness(root, run.GitHead)
	run.MaterialClean = startedClean && endedClean && run.GitHead != "" && endHead == run.GitHead && validationMaterialClean(root, run.GitHead) && startReflog != "" && endReflog == startReflog
	// A run that did not validate its recorded head binds no material: its
	// bindings would let a later tree make a misattributed pass current again
	// (review round 5, N12).
	tally.Finish(&run, runCtx.Err() != nil, posemodel.MaterialBindingUnavailable)
	for _, line := range validationTimingNotes(run) {
		steps.Note(line)
	}
	steps.Summary()
	if run.Counts.Executed == 0 && run.Counts.Carried == 0 {
		fmt.Fprintln(stdout, "No modules/checks matched the matrix and filters.")
	}
	if run.Cancelled {
		r.Verdict(cliout.Verdict{State: cliout.StateFail, Text: cliText(locale, "validation cancelled", "validação cancelada")})
	} else if tally.Required > 0 {
		r.Verdict(cliout.Verdict{State: cliout.StateFail, Text: cliText(locale, "required check failed", "check obrigatório falhou")})
	} else {
		if tally.Optional > 0 {

			r.Finding(cliout.Finding{State: cliout.StateWarning, Code: "optional-check",
				Message: fmt.Sprintf(cliText(locale, "%d optional check(s) failed", "%d check(s) opcional(is) falharam"), tally.Optional)})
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
		write func(string, validationRunResult) error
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
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			fmt.Fprintf(stderr, cliText(locale, "Error: creating %s result directory: %v\n", "Erro: criando diretório do resultado %s: %v\n"), name, err)
			return 1
		}
		if aliasesDeliveryResult(root, writer.path, configuredDeliveryResultsPath(root)) {
			render(stdout, stderr).Failure(cliText(locale, "Diagnostic output would replace results_path.", "A saída de diagnóstico substituiria results_path."))
			return 1
		}
		if err := writer.write(target, run); err != nil {
			fmt.Fprintf(stderr, cliText(locale, "Error: writing %s result: %v\n", "Erro: escrevendo resultado %s: %v\n"), name, err)
			return 1
		}
		fmt.Fprintf(stdout, "%s: %s\n", name, target)
	}
	// A whole, clean run is kept beside the repository, so a later run at a
	// descendant head can carry what the change did not touch (spec
	// pose-review-batch-prepare-reuses-and-parallelizes R1).
	if moduleFilter == "" && stackFilter == "" && workspaceFilter == "" && changedFrom == "" && run.MaterialClean && !run.Cancelled {
		keepValidationForCarry(root, run)
	}
	if planOut != "" {
		digest := sha256.Sum256(raw)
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
			MatrixSHA256:  hex.EncodeToString(digest[:]),
			Checks:        isolationChecks,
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
		if err := writeExecutionPlan(target, plan); err != nil {
			fmt.Fprintf(stderr, cliText(locale, "Error: writing execution plan: %v\n", "Erro: escrevendo plano de execução: %v\n"), err)
			return 1
		}
		fmt.Fprintf(stdout, "plan: %s (%d isolated check(s); approval required before Harness execution)\n", target, len(plan.Checks))
	}
	if autoReport {
		if reportTask == "" {
			reportTask = "validate-native"
		}
		reportArgs := []string{"--task", reportTask, "--context", "auto-validate", "--validation-profile", mode}
		// The outcome travels inside the summary, so it stays derived rather
		// than being recorded as a manual assertion.
		_ = runReportWith(root, reportArgs, nil, validationSummaryOf(run), io.Discard, stderr)
	}
	if run.Outcome == "fail" {
		return 1
	}
	return 0
}

// validationSummaryOf projects a finished run for `pose report`: the commands
// it executed and one line per check, with the outcome the run reached. It is
// the structured replacement for parsing the printed output (spec
// pose-cli-output-rendering-system R5).
// moduleValidationChecks resolves the stack and checks one module runs after
// overrides, and whether the stack/module filters select it at all. The counting
// pass and the executing pass share it so a filter can never mean two things
// (spec pose-cli-output-rendering-system R6).
func moduleValidationChecks(module validationModule, matrix validationMatrix, stackFilter, moduleFilter string) (string, []validationCheck, bool) {
	return valcap.Select(module, matrix, stackFilter, moduleFilter)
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

// materialWorktreeClean reports whether the working copy equals HEAD in every
// path outside the administrative classes, untracked files included. A status
// that cannot be read is not clean.
func materialWorktreeClean(root string) bool {
	// Mode changes count whatever core.fileMode says (review round 13, N36).
	out, err := gitOutputBounded(root, 16*1024*1024, "-c", "core.fileMode=true", "status", "--porcelain=v1", "-z", "--ignore-submodules=none", "--untracked-files=all")
	if err != nil {
		return false
	}
	records := strings.Split(string(out), "\x00")
	var administrative []string
	for i := 0; i < len(records); i++ {
		record := records[i]
		if len(record) < 4 {
			continue
		}
		paths := []string{record[3:]}
		if record[0] == 'R' || record[0] == 'C' || record[1] == 'R' || record[1] == 'C' {
			// A rename or copy carries its source as the next record.
			if i+1 < len(records) {
				i++
				paths = append(paths, records[i])
			}
		}
		for _, p := range paths {
			if !posemodel.IsAdministrativePathAt(root, p) {
				return false
			}
			administrative = append(administrative, p)
		}
	}
	return administrativeRecordsAreRegular(root, administrative)
}

// materialTrackedUnchanged reports whether no tracked file differs from HEAD
// outside the administrative records. Untracked files are not counted: checks
// leave build products behind, and those are not the material they ran over.
func materialTrackedUnchanged(root string) bool {
	out, err := gitOutputBounded(root, 16*1024*1024, "-c", "core.fileMode=true", "status", "--porcelain=v1", "-z", "--ignore-submodules=none", "--untracked-files=no")
	if err != nil {
		return false
	}
	records := strings.Split(string(out), "\x00")
	var administrative []string
	for i := 0; i < len(records); i++ {
		record := records[i]
		if len(record) < 4 {
			continue
		}
		paths := []string{record[3:]}
		if record[0] == 'R' || record[0] == 'C' || record[1] == 'R' || record[1] == 'C' {
			if i+1 < len(records) {
				i++
				paths = append(paths, records[i])
			}
		}
		for _, p := range paths {
			if !posemodel.IsAdministrativePathAt(root, p) {
				return false
			}
			administrative = append(administrative, p)
		}
	}
	return administrativeRecordsAreRegular(root, administrative)
}

// administrativeRecordsAreRegular reports whether every changed administrative
// path is a regular file at HEAD (or new): editing a committed symlink or
// submodule inside a class is a material change, as in MaterialSetDigest.
func administrativeRecordsAreRegular(root string, paths []string) bool {
	if len(paths) == 0 {
		return true
	}
	args := []string{"ls-tree", "-z", "HEAD", "--"}
	for _, p := range paths {
		if strings.ContainsAny(p, "\n\x00") {
			return false
		}
		// The working copy as well as HEAD: a regular record replaced by a link, or
		// a new link, is not a record.
		if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p))); err == nil && !info.Mode().IsRegular() {
			return false
		}
		args = append(args, ":(literal)"+p)
	}
	out, err := gitOutputBounded(root, 8*1024*1024, args...)
	if err != nil {
		return false
	}
	for _, record := range strings.Split(string(out), "\x00") {
		meta, _, ok := strings.Cut(record, "\t")
		if !ok {
			continue
		}
		if fields := strings.Fields(meta); len(fields) == 3 && fields[0] != "100644" && fields[0] != "100755" {
			return false
		}
	}
	return true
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

// validationCarryCacheKeep is how many whole runs the carry cache keeps.
const validationCarryCacheKeep = valcap.CacheKeep

// validationCarryCacheDir is where whole, clean runs are kept: in the
// repository's common Git directory, shared by its worktrees and never
// committed.
func validationCarryCacheDir(root string) (string, error) {
	out, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	if err != nil {
		return "", err
	}
	return filepath.Join(gitOutputLine(out), "pose-validations"), nil
}

// gitOutputLine is a one-line Git answer without its line ending only: a
// path may end in spaces, and trimming them would name a sibling (batch
// round 33, Common5).
// Git ends its answer with LF on every platform but Windows, where a CR
// may precede it; a path of its own may end in a carriage return on Unix,
// which is kept, or it would name a sibling (batch round 34, prepare N602).
func gitOutputLine(out []byte) string {
	line := strings.TrimSuffix(string(out), "\n")
	if runtime.GOOS == "windows" {
		line = strings.TrimSuffix(line, "\r")
	}
	return line
}

const validationCarryCacheMaxBytes = valcap.CacheMaxBytes

// openValidationCarryCache opens the cache directory as a root, creating
// it when asked; a directory that is a link is not the cache. The directory
// opened must be the one checked: OpenRoot follows a link, so a swap between
// the check and the opening is refused (batch round 31, Dir3). A project
// below the Git top keeps its runs apart, keyed by its path from the top,
// which every worktree shares: the relative check ids of sub/ are not those
// of the repository's top (batch round 31, Root3).
func openValidationCarryCache(root string, create bool) (*os.Root, error) {
	dir, err := validationCarryCacheDir(root)
	if err != nil {
		return nil, err
	}
	prefix, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "rev-parse", "--show-prefix"))
	if err != nil {
		return nil, err
	}
	if create {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	cache, err := openCheckedDir(dir, nil, "")
	if err != nil {
		return nil, err
	}
	sub := gitPrefixKey(prefix)
	if sub == "" {
		return cache, nil
	}
	sum := sha256.Sum256([]byte(sub))
	name := "p-" + hex.EncodeToString(sum[:8])
	if create {
		if err := cache.Mkdir(name, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			cache.Close()
			return nil, err
		}
	}
	defer cache.Close()
	return openCheckedDir(name, cache, name)
}

// gitPrefixKey is the subdirectory git rev-parse --show-prefix printed,
// without its trailing slash: only Git's line terminator is stripped, so a
// directory named with spaces keeps its own key and never shares the
// top-level one (batch round 32, Prefix4).
func gitPrefixKey(out []byte) string {
	p := strings.TrimSuffix(string(out), "\n")
	p = strings.TrimSuffix(p, "\r")
	return strings.TrimSuffix(p, "/")
}

// openCheckedDir opens dir (in parent when given) as a root only when it is
// a directory, not a link, and the directory opened is the one checked.
func openCheckedDir(dir string, parent *os.Root, name string) (*os.Root, error) {
	var info fs.FileInfo
	var err error
	if parent != nil {
		info, err = parent.Lstat(name)
	} else {
		info, err = os.Lstat(dir)
	}
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("the validation cache is not a directory")
	}
	if betweenCacheCheckAndOpen != nil {
		betweenCacheCheckAndOpen()
	}
	var opened *os.Root
	if parent != nil {
		opened, err = parent.OpenRoot(name)
	} else {
		opened, err = os.OpenRoot(dir)
	}
	if err != nil {
		return nil, err
	}
	if now, err := opened.Stat("."); err != nil || !os.SameFile(info, now) {
		opened.Close()
		return nil, fmt.Errorf("the validation cache changed while it was opened")
	}
	return opened, nil
}

// betweenCacheCheckAndOpen lets a test act between a cache directory's
// check and its opening.
var betweenCacheCheckAndOpen func()

// beforeCarryList lets a test act once a keep published its entry, before
// it lists the cache.
var beforeCarryList func()

// betweenCarryListAndPrune lets a test act while a keep holds the cache lock,
// between listing the entries and pruning them.
var betweenCarryListAndPrune func()

func validationCache(root string) valcap.Cache {
	return valcap.Cache{
		Schema: validationResultSchema, Open: func() (*os.Root, error) { return openValidationCarryCache(root, true) },
		Common:  func() (string, error) { return validationCarryCacheDir(root) },
		Lock:    func(path string) (func(), error) { return posemodel.LockFileAt(path, "the validation cache lock") },
		Publish: posemodel.PublishIn, OrderPath: func(common string) (string, error) { return validationCarryOrderPath(root, common) },
		WriteOrder: posemodel.WriteFileAtomic, ReadOrder: posemodel.ReadRegularFileBounded,
		BeforeList: beforeCarryList, BeforePrune: betweenCarryListAndPrune,
	}
}

func keepValidationForCarry(root string, run validationRunResult) { validationCache(root).Keep(run) }

// validationCarryOrderSuffix names the cache's publication order, oldest
// first, beside its lock; the cache bounds it.
const (
	validationCarryOrderSuffix = ".order"
)

// validationCarryOrderPath is the publication order file of root's
// project cache, beside the shared cache lock.
func validationCarryOrderPath(root, common string) (string, error) {
	prefix, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "rev-parse", "--show-prefix"))
	if err != nil {
		return "", err
	}
	sub := gitPrefixKey(prefix)
	if sub == "" {
		return common + validationCarryOrderSuffix, nil
	}
	sum := sha256.Sum256([]byte(sub))
	return common + ".p-" + hex.EncodeToString(sum[:8]) + validationCarryOrderSuffix, nil
}

func readKeptValidation(cache *os.Root, head, mode string) (validationRunResult, bool) {
	return valcap.ReadKept(cache, head, mode, validationResultSchema)
}

// parentPathDistance is the length of the shortest parent path from HEAD
// back to head, the nearest-ancestor measure: rev-list --count counts every
// commit of the range, so at a merge a grandparent on a short side could
// outrank a parent on a long one (batch round 32, Distance4).
func parentPathDistance(root, head string) (int, bool) {
	top, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "rev-parse", "HEAD"))
	if err != nil {
		return 0, false
	}
	start := strings.TrimSpace(string(top))
	if start == head {
		return 0, true
	}
	out, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "rev-list", "--parents", "--ancestry-path", head+"..HEAD"))
	if err != nil {
		return 0, false
	}
	return valcap.ParentDistance(start, head, out)
}

// seedValidationCarry copies into root's results path the kept run, in
// mode, whose head is the nearest ancestor of root's HEAD (or HEAD itself),
// so `pose validate --carry` carries what changed nothing since. It answers
// the head it seeded, "" when no kept run applies. The seed is published
// as validate publishes its results: the policy is read again under the
// governance guard and the file replaced whole, never through a link
// (batch round 30, N1); a results path outside the administrative records
// is not seeded, since the seed would make the material unclean before the
// validation reads it (N6).
func seedValidationCarry(root, resultsPath, mode string) string {
	if !posemodel.IsAdministrativePathAt(root, resultsPath) {
		return ""
	}
	cache, err := openValidationCarryCache(root, false)
	if err != nil {
		return ""
	}
	defer cache.Close()
	return valcap.Seed(cache, mode, validationResultSchema,
		func(head string) bool {
			return core.SystemProcesses().Run(posemodel.RawHistoryGit(root, "merge-base", "--is-ancestor", head, "HEAD")) == nil
		},
		func(head string) (int, bool) { return parentPathDistance(root, head) },
		func(run validationRunResult) error {
			return publishCanonicalValidationJSON(root, resultsPath, normalizeValidationOutputPath(resultsPath), run)
		})
}
