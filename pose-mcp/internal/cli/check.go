package cli

import (
	"github.com/harne8/pose-mcp/internal/core"

	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/text/unicode/norm"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime/pprof"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/pose"
	cfg "github.com/harne8/pose-mcp/internal/settings"
	"github.com/harne8/pose-mcp/internal/version"
)

const nativeSchemaVersion = 1

var checkReference = regexp.MustCompile(`(?:^|[\s\x60"'(<])(\.pose/[A-Za-z0-9_./-]*|\.agents/skills/[A-Za-z0-9_./-]*|local/[A-Za-z0-9_./-]*)`)
var checkSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
var checkMilestoneRef = regexp.MustCompile(`^milestone:[a-z0-9][a-z0-9._-]*/[a-z0-9][a-z0-9._-]*$`)
var checkRoadmapRef = regexp.MustCompile(`^roadmap:[a-z0-9][a-z0-9._-]*$`)

type nativeChecker struct {
	root string
	// files is the filesystem the gate reads: the disk, or the view of an
	// update preview projecting the state the update leaves (spec
	// pose-update-dry-run-reports-the-whole-update D2).
	files    pose.Files
	mode     string
	locale   cliLocale
	stdout   io.Writer
	out      *cliout.Renderer
	errors   int
	warnings int
	// noReuse forces every closeout verdict to be verified (--no-reuse).
	noReuse bool
	// timings, with --timings, receives diagnostics such as why the closeout
	// verdict cache reused nothing.
	timings func(string)
	// workers and workerSource are the run's one worker choice.
	workers      int
	workerSource string
}

func (checker *nativeChecker) fsys() pose.Files { return pose.FilesOrNative(checker.files) }

func (checker *nativeChecker) message(english, portuguese string) string {
	return cliText(checker.locale, english, portuguese)
}

// issue emits one gate finding. The level used to be the literal string "ERRO"
// or "AVISO" printed as-is — a Portuguese anchor in an English interface, and a
// counter that compared prose to decide what had failed. The state comes from
// the closed vocabulary, its word is rendered in the reader's language, and the
// untranslated anchor a tool needs is the severity in `--json`
// (spec pose-cli-output-rendering-system R3, R8).
func (checker *nativeChecker) issue(state cliout.State, message string) {
	checker.renderer().Finding(cliout.Finding{State: state, Message: message})
	if state == cliout.StateError {
		checker.errors++
	} else {
		checker.warnings++
	}
}

// renderer resolves the checker's output lazily, so a caller that builds a
// checker for one sub-check — the tests do — still reports through the layer.
func (checker *nativeChecker) renderer() *cliout.Renderer {
	if checker.out == nil {
		checker.out = render(checker.stdout, io.Discard)
	}
	return checker.out
}

func (checker *nativeChecker) failOrWarn(message string) {
	if checker.mode == "tolerant" {
		checker.issue(cliout.StateWarning, message)
	} else {
		checker.issue(cliout.StateError, message)
	}
}

// cmdCheck runs the strict/tolerant gate in the invoking shell's own locale
// (the command has no --locale flag of its own). cmdCheckWithLocale lets an
// internal caller that already resolved an explicit locale — `pose install`/
// `pose update`'s post-install gate, driven by their own --locale — report
// in that locale instead, matching the language the operator actually asked
// for on the outer command rather than whatever the shell's $LANG happens to
// be (spec pose-upgrade-path-audit-fixes).
func cmdCheck(root string, args []string, stdout, stderr io.Writer) int {
	return cmdCheckWithLocale(root, args, stdout, stderr, cliLocaleValue())
}

func cmdCheckWithLocaleIn(files pose.Files, root string, args []string, stdout, stderr io.Writer, locale cliLocale) (code int) {
	mode := "strict"
	usage := cliText(locale, "Usage: pose check [--strict|--tolerant] [--json] [--json-out <path>] [--quiet] [--timings] [--cpu-profile <path>] [--no-reuse] [--color auto|always|never]",
		"Uso: pose check [--strict|--tolerant] [--json] [--json-out <path>] [--quiet] [--timings] [--cpu-profile <path>] [--no-reuse] [--color auto|always|never]")
	known := []string{"--strict", "--tolerant", "--json", "--json-out", "--quiet", "--timings", "--cpu-profile", "--no-reuse", "--color"}
	asJSON, quiet, timings, noReuse := false, false, false, false
	jsonOut, cpuProfile := "", ""
	colorMode := cliout.ColorAuto
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--strict":
			mode = "strict"
		case "--tolerant":
			mode = "tolerant"
		case "--json":
			asJSON = true
		case "--quiet":
			quiet = true
		case "--timings":
			timings = true
		case "--cpu-profile":
			// A CPU profile of the run, read with go tool pprof, so a phase's
			// cost is measured reproducibly (spec
			// pose-check-strict-remaining-cost-measured R2).
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") || strings.TrimSpace(args[i+1]) == "" {
				render(stdout, stderr).Failure(cliText(locale, "--cpu-profile requires a path", "--cpu-profile exige um caminho"))
				return 2
			}
			i++
			cpuProfile = args[i]
		case "--no-reuse":
			noReuse = true
		case "--json-out":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") || !confinedRelativePath(args[i+1]) {
				render(stdout, stderr).Failure(cliText(locale, "--json-out requires a relative path inside the project", "--json-out exige um caminho relativo dentro do projeto"))
				return 2
			}
			i++
			jsonOut = pose.ResolveInstanceRef(root, args[i])
		case "--color":
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, cliText(locale, "Error: %s requires a value.\n", "Erro: %s exige um valor.\n"), args[i])
				return 2
			}
			i++
			parsed, ok := cliout.ParseColorMode(args[i])
			if !ok {
				render(stdout, stderr).UnknownToken(cliText(locale, "value", "valor"), args[i], []string{"auto", "always", "never"})
				return 2
			}
			colorMode = parsed
		default:
			r := render(stdout, stderr)
			r.UnknownToken(cliText(locale, "flag", "flag"), args[i], known)
			r.Usage(usage)
			return 2
		}
	}
	if quiet && timings {
		// --quiet prints the verdict alone, so it cannot carry timings
		// (batch review, quiet-suppresses-timings).
		render(stdout, stderr).Failure(cliText(locale, "--timings prints phase lines, which --quiet suppresses; use one of them", "--timings imprime linhas de fase, que --quiet suprime; use apenas um"))
		return 2
	}
	finishProfile := func() error { return nil }
	if cpuProfile != "" {
		// The profile is a new regular file: an existing file, link or FIFO
		// is refused rather than truncated or blocked on, the JSON output is
		// never its destination, and a write failure fails the command
		// (batch review, profile-truncates-existing-output,
		// profile-special-file-blocks, profile-write-errors).
		if jsonOut != "" {
			// Compared where the paths lead, links of their directories
			// resolved (batch review round 4, profile-json-alias).
			// The same file, or one inside the other: the second write could
			// not be made (batch review round 11, N52).
			if sameDestination(cpuProfile, filepath.Join(root, filepath.FromSlash(jsonOut))) {
				render(stdout, stderr).Failure(cliText(locale, "--cpu-profile and --json-out name the same file", "--cpu-profile e --json-out apontam para o mesmo arquivo"))
				return 2
			}
			// One inside the other is a directory conflict, not the same
			// file: neither may sit in a directory the other names (batch
			// round 14, N713).
			if nestedDestination(cpuProfile, filepath.Join(root, filepath.FromSlash(jsonOut))) {
				render(stdout, stderr).Failure(cliText(locale, "--cpu-profile and --json-out conflict: one names a directory the other must be written into; give them separate places", "--cpu-profile e --json-out conflitam: um nomeia um diretório onde o outro precisa ser gravado; dê a eles lugares separados"))
				return 2
			}
		}
		// The profile is staged beside its destination and linked into
		// place only when it is complete, so a failure removes only the
		// staged file and never a name someone else may now own, and the
		// publication is part of the verdict (batch review round 6, F3–F5).
		// A `..` after a linked directory is resolved by the kernel past the
		// link, but lexically before it: the staged file and the link would
		// name different directories, so such a path is refused (batch
		// review round 7, N1).
		for _, part := range strings.Split(filepath.ToSlash(cpuProfile), "/") {
			if part == ".." {
				render(stdout, stderr).Failure(fmt.Sprintf("pose check: --cpu-profile %s: name the file without `..`", cpuProfile))
				return 2
			}
		}
		if _, err := os.Lstat(cpuProfile); err == nil || !os.IsNotExist(err) {
			why := "it already exists"
			if err != nil {
				why = err.Error()
			}
			render(stdout, stderr).Failure(fmt.Sprintf("pose check: --cpu-profile %s: %s (the profile is written to a new file)", cpuProfile, why))
			return 2
		}
		// A short fixed prefix: a long destination name cannot push the
		// staged name past the file-name limit (batch review round 7, N2).
		if canonical := configuredDeliveryResultsPath(root); canonical != "" && sameDestination(cpuProfile, filepath.Join(root, filepath.FromSlash(canonical))) {
			render(stdout, stderr).Failure("pose check: --cpu-profile conflicts with results_path")
			return 2
		}
		scratch, err := newResultScratch(filepath.Dir(cpuProfile), ".pose-cpu-profile-*.tmp", "check-cpu-profile")
		if err != nil {
			render(stdout, stderr).Failure(fmt.Sprintf("pose check: --cpu-profile %s: %v (the profile is written to a new file)", cpuProfile, err))
			return 2
		}
		file := scratch.file
		staged := file.Name()
		sink := &profileSink{w: file}
		removeOwn := func() { _ = scratch.remove() }
		if err := pprof.StartCPUProfile(sink); err != nil {
			_ = scratch.finish(err)
			removeOwn()
			render(stdout, stderr).Failure(fmt.Sprintf("pose check: --cpu-profile %s: %v", cpuProfile, err))
			return 2
		}
		// The profile is finished before the verdict is rendered, so a
		// profile that could not be written is part of the verdict and of
		// the JSON result, never a late exit code (batch review round 5,
		// profile-error-after-result); the deferred call covers an early
		// return.
		var once sync.Once
		finishProfile = func() error {
			once.Do(func() {
				pprof.StopCPUProfile()
				sink.err = scratch.finish(sink.err)
				if sink.err == nil && !scratch.current() {
					sink.err = pose.ErrInstanceFileChanged
				}
				if sink.err == nil {
					// A link never replaces: a file that appeared at the
					// destination meanwhile fails the publication.
					sink.err = os.Link(staged, cpuProfile)
					if sink.err == nil {
						scratch.output.Class = "diagnostic"
						scratch.output.Recovery = "regenerate-export"
					}
				}
				removeOwn()
			})
			if sink.err != nil {
				return fmt.Errorf("pose check: --cpu-profile %s: the profile was not written: %v", cpuProfile, sink.err)
			}
			return nil
		}
		defer func() {
			if err := finishProfile(); err != nil && code == 0 {
				render(stdout, stderr).Failure(err.Error())
				code = 1
			}
		}()
	}
	out := renderWithColor(stdout, stderr, colorMode)
	out.SetQuiet(quiet)
	switch {
	case asJSON:
		out.RecordJSON("check")
	case jsonOut != "":
		out.RecordTee("check")
	}
	checker := &nativeChecker{root: root, files: files, mode: mode, locale: locale, stdout: stdout, out: out, noReuse: noReuse}
	if timings {
		checker.timings = func(line string) { out.Hint(line) }
	}
	if noReuse {
		defer patchDigestReuseDisabled.Hold()()
	} else {
		defer localPatchDigestCacheOptIn.Hold()()
	}
	// --timings prints each phase's wall time to stderr, so the cost of a
	// gate is measured without rebuilding the engine (spec
	// pose-check-strict-remaining-cost-measured R1).
	phase := func(name string, run func()) {
		started := core.SystemClock().Now()
		run()
		if timings {
			out.Hint(fmt.Sprintf("timing %s %.1fs", name, time.Since(started).Seconds()))
		}
	}
	// The worker choice is resolved once for the whole run, used by every
	// phase, and recorded in every result; --timings also prints it (batch
	// review round 6, check-omits-worker-choice-by-default).
	checker.workers, checker.workerSource = checkWorkerChoice(checker.fsys(), checker.root)
	out.RecordCount("workers", checker.workers)
	out.RecordField("workers_source", checker.workerSource)
	if timings {
		workers, source := checker.workers, checker.workerSource
		// The pool size, its origin, and the effective ceiling of the
		// review-closeout phase, which holds at most 16 live scopes (batch
		// review round 5, check-reports-worker-ceiling).
		out.Hint(fmt.Sprintf("workers %d (%s), at most one per item of a phase; review closeout runs at most %d", workers, source, min(workers, 16)))
	} else if !quiet && !asJSON {
		// An ordinary run states its worker choice too (batch review round
		// 7, N1); --quiet keeps the verdict alone and --json carries it as
		// fields.
		out.Hint(fmt.Sprintf("workers %d (%s)", checker.workers, checker.workerSource))
	}
	phase("checkRequiredStructure", checker.checkRequiredStructure)
	phase("checkSchemaVersion", checker.checkSchemaVersion)
	phase("checkReferences", checker.checkReferences)
	phase("checkValidationMatrix", checker.checkValidationMatrix)
	phase("checkIndexGeneration", checker.checkIndexGeneration)
	phase("checkTaskMap", checker.checkTaskMap)
	phase("checkSpecs", checker.checkSpecs)
	phase("checkReviewCloseout", checker.checkReviewCloseout)
	phase("checkArtifactContracts", checker.checkArtifactContracts)
	phase("checkDeliveryContracts", checker.checkDeliveryContracts)
	phase("checkChangelogs", checker.checkChangelogs)
	// Every check runs inside a timed phase (batch review, untimed-phases).
	phase("checkReleasePolicy", func() { appendReleasePolicyChecks(checker) })
	phase("checkReadyTransitions", checker.checkReadyTransitions)
	phase("checkCapabilities", checker.checkCapabilities)
	phase("checkSettings", checker.checkSettings)
	phase("checkReviewConvergence", checker.checkReviewConvergence)
	phase("checkSpecTrailers", checker.checkSpecTrailers)
	phase("checkStaleInstance", func() {
		if stale := staleInstanceEngineIn(checker.fsys(), checker.root); stale != "" {
			checker.issue(cliout.StateWarning, checker.message("instance: last updated by POSE "+stale+", older than this engine "+version.ReleaseBase()+"; run pose update", "instância: atualizada pela última vez pelo POSE "+stale+", mais antigo que este motor "+version.ReleaseBase()+"; rode pose update"))
		}
	})
	phase("checkDocs", checker.checkDocs)
	phase("checkCommandReference", checker.checkCommandReference)
	if err := finishProfile(); err != nil {
		checker.issue(cliout.StateError, err.Error())
	}
	// The promised report's place is proved writable before the verdict,
	// after the profile took its own path: a report that cannot be written
	// is an error of this check, never an exit 1 after a printed success
	// (batch round 14, N702, N703).
	if jsonOut != "" {
		if err := prepareJSONOut(root, jsonOut); err != nil {
			checker.issue(cliout.StateError, "--json-out: "+err.Error())
		}
	}
	out.RecordCount("errors", checker.errors)
	out.RecordCount("warnings", checker.warnings)
	defer func() {
		if jsonOut != "" {
			// The promised artifact not written fails the command (batch
			// review round 11, N52).
			if err := writeJSONOut(out, root, jsonOut); err != nil {
				out.Failure(err.Error())
				if code == 0 {
					code = 1
				}
			}
		}
		_ = out.FlushJSON()
	}()
	if checker.errors > 0 {
		noteCommandUsage(stdout, countedUsageResult("fail", checker.errors, checker.warnings, false))
		out.Verdict(cliout.Verdict{State: cliout.StateFail,
			Text: fmt.Sprintf(cliText(locale, "POSE structure has %d error(s).", "estrutura POSE com %d erro(s)."), checker.errors)})
		if !asJSON && !quiet {
			// --quiet is the verdict alone; a hint is not the verdict.
			PrintContributorFailureHintIn(files, checker.root, stderr, locale)
		}
		return 1
	}
	if checker.warnings > 0 {
		noteCommandUsage(stdout, countedUsageResult("partial", 0, checker.warnings, false))
		// The mode is interpolated here for the same reason it already was in the
		// zero-warning verdict below. A `--strict` run whose only findings were
		// non-escalating warnings printed `(tolerant mode)`, which invites two
		// opposite errors: recording a strict pass nobody claimed, or re-running
		// the gate believing the flag was dropped. The escalation is unchanged —
		// `--strict` still turns a failOrWarn finding into an error above — so
		// this is the label catching up with the run (spec
		// check-strict-verdict-names-its-mode).
		out.Verdict(cliout.Verdict{State: cliout.StatePass,
			Text: fmt.Sprintf(cliText(locale, "(%s mode) with %d warning(s).", "(modo %s) com %d aviso(s)."), mode, checker.warnings)})
		return 0
	}
	noteCommandUsage(stdout, countedUsageResult("pass", 0, 0, false))
	out.Verdict(cliout.Verdict{State: cliout.StatePass,
		Text: fmt.Sprintf(cliText(locale, "valid POSE structure (%s mode).", "estrutura POSE válida (modo %s)."), mode)})
	return 0
}

// cmdCheckWithLocale reads and writes the filesystem directly; cmdCheckWithLocaleIn takes the
// operation's files.
func cmdCheckWithLocale(root string, args []string, stdout, stderr io.Writer, locale cliLocale) int {
	return cmdCheckWithLocaleIn(pose.NativeFiles(), root, args, stdout, stderr, locale)
}

func (checker *nativeChecker) checkDeliveryContracts() {
	policy, err := pose.LoadDeliveryPolicyIn(checker.fsys(), checker.root)
	if err != nil {
		checker.failOrWarn("delivery contract: " + err.Error())
		return
	}
	if !policy.Enabled {
		return
	}
	store := pose.ProjectRead{Root: checker.root, FS: checker.fsys()}
	// Built once for the whole loop. It used to be rebuilt inside
	// deliverySpecBlockers for every done spec, and the graph depends on the
	// repository and not on the slug: on this repository that was 117 rebuilds at
	// about five seconds each, 600 of the 635 seconds `check --strict` took. The
	// reuse is only safe because focusSurfaceGraph no longer filters through the
	// caller's backing array.
	var op patchRead
	graph, graphErr := op.buildCurrentDeliveryGraphIn(checker.fsys(), checker.root)
	// A show/2 change set that no longer renders its recorded digest keeps
	// its identity; the drift is the known limit of that rendering (ADR
	// patch-rendering-full-index).
	for _, entry := range op.warnings() {
		en, pt := patchRenderingDriftMessage(entry)
		message := checker.message("delivery contracts: "+en, "contratos de entrega: "+pt)
		f := patchWarning(entry, message)
		out := checker.renderer()
		out.Finding(f)
		checker.warnings++
		reportQuietPatchFailure(out, f)
	}

	if graphErr != nil {
		checker.failOrWarn("delivery contract: " + graphErr.Error())
		return
	}
	slugs := []string{}
	for _, path := range findSpecFilesIn(checker.fsys(), checker.root) {
		fm := simpleFrontmatterIn(checker.fsys(), path)
		if fm["status"] != "done" || fm["completed_at"] < policy.AdoptedAt {
			continue
		}
		slug := fm["slug"]
		if slug == "" {
			slug = filepath.Base(filepath.Dir(path))
		}
		slugs = append(slugs, slug)
	}
	lookup, lookupErr := pose.SpecDiscoveryFor(store).SpecLookup()
	if lookupErr != nil {
		lookup = pose.Specs(store).Get
	}
	checker.failOrWarnPerItem(len(slugs), func(i int) []string {
		slug := slugs[i]
		full, err := lookup(slug)
		if err != nil {
			return []string{"delivery contract: spec:" + slug + ": " + err.Error()}
		}
		targets, found, err := pose.ParseDeliveryTargets(*full)
		if err != nil || len(full.Delivers) > 0 && (!found || len(targets) == 0) {
			return []string{fmt.Sprintf("delivery contract: spec:%s: %v", slug, err)}
		}
		messages := []string{}
		for _, blocker := range deliverySpecBlockersFromGraph(graph, slug) {
			messages = append(messages, "delivery contract: spec:"+slug+": "+blocker)
		}
		return messages
	})
}

func (checker *nativeChecker) checkArtifactContracts() {
	policy, err := pose.LoadArtifactPolicyIn(checker.fsys(), checker.root)
	if err != nil {
		checker.failOrWarn("artifact contract: " + err.Error())
		return
	}
	if !policy.Enabled {
		return
	}
	for _, problem := range historyBaselineProblems(checker.fsys(), checker.root, policy) {
		checker.failOrWarn("artifact contract: history baseline: " + problem)
	}
	store := pose.ProjectRead{Root: checker.root, FS: checker.fsys()}
	lookup, lookupErr := pose.SpecDiscoveryFor(store).SpecLookup()
	if lookupErr != nil {
		lookup = pose.Specs(store).Get
	}
	paths := findSpecFilesIn(checker.fsys(), checker.root)
	for _, path := range paths {
		fm := simpleFrontmatterIn(checker.fsys(), path)
		if fm["status"] != "done" || fm["completed_at"] < policy.AdoptedAt {
			continue
		}
		slug := fm["slug"]
		if slug == "" {
			slug = filepath.Base(filepath.Dir(path))
		}
		spec, err := lookup(slug)
		if err != nil {
			checker.failOrWarn("artifact contract: spec:" + slug + ": " + err.Error())
			continue
		}
		claims, found, err := pose.ParseArtifactClaims(*spec, policy)
		if err != nil || !found || len(claims) == 0 {
			checker.failOrWarn(fmt.Sprintf("artifact contract: spec:%s requires one structured claim or none reason: %v", slug, err))
		}
	}
}

func (checker *nativeChecker) checkReviewCloseout() {
	policyPath := pose.InstancePath(checker.root, "policy/review.json")
	store := pose.ProjectRead{Root: checker.root, FS: checker.fsys()}
	var findings []string
	// The cache is written after the coordinator's final audit: writing it
	// inside the operation would change an input the audit repeats.
	var saveCache *closeoutVerdictCache
	// Published only after the coordinator's own audit succeeded (batch
	// review coordinator-closure).
	var viewErr error
	defer func() {
		if saveCache != nil && viewErr == nil {
			// A record that could not be kept is said under --timings
			// (batch round 14, N13).
			if why := saveCache.save(checker.root); why != "" && checker.timings != nil {
				checker.timings("closeout verdict cache: " + why)
			}
		}
	}()
	viewErr = pose.WithReviewCoordinator(store, func(store pose.ProjectRead) error {
		files := pose.FilesOrNative(store.FS)
		// The ledger's transcript integrity is checked whatever the review
		// policy says: a rewritten witnessed transcript fails the gate even
		// where closeout approval is not required (batch review F2).
		sweepLedger := func() {
			ledger, err := pose.ReviewRuns(store).ReviewRunLedgerFindings("")
			if err != nil {
				findings = append(findings, "review run ledger: "+err.Error())
			}
			for _, finding := range ledger {
				findings = append(findings, "review run ledger: "+finding)
			}
		}
		raw, err := files.ReadFile(policyPath)
		if os.IsNotExist(err) {
			sweepLedger()
			return nil
		}
		// An unreadable or invalid policy, or roadmaps that cannot be
		// listed, are reported with the ledger's findings, never instead of
		// them (batch review round 3, F1).
		if err != nil {
			sweepLedger()
			return fmt.Errorf("cannot read policy: %w", err)
		}
		var policy struct {
			Enabled   bool   `json:"enabled"`
			AdoptedAt string `json:"adopted_at"`
		}
		if err := json.Unmarshal(raw, &policy); err != nil || policy.AdoptedAt == "" {
			sweepLedger()
			return fmt.Errorf("invalid review policy")
		}
		if !policy.Enabled {
			sweepLedger()
			return nil
		}
		refs := []string{}
		for _, path := range findSpecFilesIn(files, checker.root) {
			fm := simpleFrontmatterIn(files, path)
			if fm["status"] != "done" || fm["completed_at"] < policy.AdoptedAt {
				continue
			}
			slug := fm["slug"]
			if slug == "" {
				slug = filepath.Base(filepath.Dir(path))
			}
			refs = append(refs, "spec:"+slug)
		}
		roadmapPaths, err := pose.GlobIn(files, pose.InstancePath(checker.root, "roadmaps/*.md"))
		if err != nil {
			sweepLedger()
			return fmt.Errorf("cannot enumerate roadmaps: %w", err)
		}
		for _, path := range roadmapPaths {
			fm := simpleFrontmatterIn(files, path)
			if fm["status"] == "done" && fm["created_at"] >= policy.AdoptedAt {
				refs = append(refs, "roadmap:"+strings.TrimSuffix(filepath.Base(path), ".md"))
			}
		}
		results := make([][]string, len(refs))
		// A terminal verdict whose reads all return what they returned is
		// reused; every other scope is verified (spec
		// pose-closeout-verdict-reused-by-input-digest).
		var cache *closeoutVerdictCache
		defer func() { saveCache = cache }()
		// Only reads inside the project are replayed (batch review
		// replay-authority).
		// Replayed reads draw from the operation's one inventory allowance
		// (batch round 24 of pose-inventory-reads-share-one-allowance, N501).
		replayer := pose.ReadClosures(store).NewInventoryReadClosureReplayer(checker.root)
		defer replayer.Close()
		// With no eligible scope the cache is not prepared: its preflight
		// reads would be the coordinator's own, and a check must read what
		// --no-reuse reads (batch review round 9, N43).
		if !checker.noReuse && pose.IsNativeFiles(checker.files) && len(refs) > 0 {
			cache = loadCloseoutVerdictCache(checker.root, closeoutVerdictContext(store))
			if cache.miss != "" && checker.timings != nil {
				checker.timings("closeout verdict cache: nothing reused: " + cache.miss)
			}
		}
		hits := make([]bool, len(refs))
		verify := func(i int) {
			ref := refs[i]
			var state pose.CloseoutState
			// The verdict is judged at the clock its verification ended, which
			// bounds every clock the verification pinned; a clock that went
			// back during it (the end before the start or before a pinned
			// clock) records nothing (batch round 15, ClockInterval; round 19,
			// N1001).
			began := core.SystemClock().Now().UTC()
			err := pose.WithReviewScopeOperationView(store, func(scoped pose.ProjectRead) error {
				var err error
				state, err = pose.Closeouts(scoped).GetCloseoutState(ref)
				if cache != nil {
					ended := core.SystemClock().Now().UTC()
					if closure, ok := pose.ReadClosures(scoped).ReadClosure(); ok && err == nil && state.Terminal && verdictRecordable(began, ended, closure) {
						cache.record(ref, closure, ended)
					} else {
						cache.forget(ref)
					}
				}
				return err
			})
			if cache != nil && (err != nil || !state.Terminal) {
				cache.forget(ref)
			}
			if err != nil {
				results[i] = []string{"review closeout: " + ref + ": " + err.Error()}
			} else if !state.Terminal {
				results[i] = []string{"review closeout: " + ref + ": " + state.NextAction}
			}
		}
		// Bound live scope closures even when the worker override or host CPU count
		// is large. Retain only evaluated findings after each scope's final audit.
		slots := min(16, len(refs))
		checker.failOrWarnPerItem(slots, func(slot int) []string {
			for i := slot; i < len(refs); i += slots {
				if cache != nil && cache.holds(refs[i], replayer) {
					hits[i] = true
					continue
				}
				verify(i)
			}
			return nil
		})
		// A reused verdict is confirmed once more at the end, as the
		// coordinator's audit confirms what it read: a read that changed
		// while the gate ran is verified in full (batch review round 3,
		// reuse-outside-audit).
		if cache != nil {
			// Every read is repeated; an object the first replay charged,
			// still the same, is not charged twice (batch round 28, N908).
			confirm := pose.ReadClosures(store).NewInventoryReadClosureReplayer(checker.root).ConfirmationOf(replayer)
			defer confirm.Close()
			reused := 0
			for i, hit := range hits {
				if !hit {
					continue
				}
				if cache.holds(refs[i], confirm) {
					reused++
					continue
				}
				verify(i)
			}
			if checker.timings != nil {
				line := fmt.Sprintf("closeout verdict cache: %d of %d scope(s) reused", reused, len(refs))
				if why := cache.missSummary(); why != "" {
					line += " (" + why + ")"
				}
				checker.timings(line)
			}
		}
		for _, messages := range results {
			findings = append(findings, messages...)
		}
		saveCache = cache
		// A scope's read checks its own runs' transcripts; the whole
		// ledger's are checked here, once, so a rewritten transcript of any
		// run still fails the gate (spec pose-governance-ledgers-indexed-by-scope D1).
		sweepLedger()
		return nil
	})
	// A failed coordinator audit prevents a green gate, but does not erase
	// independently audited scope failures already buffered above.
	for _, finding := range findings {
		checker.failOrWarn(finding)
	}
	if viewErr != nil {
		checker.failOrWarn("review closeout: " + viewErr.Error())
	}
}

func (checker *nativeChecker) checkRequiredStructure() {
	required := []string{"AGENTS.md", "POSE.md", ".pose", pose.InstanceRel(checker.root, "workflows"), pose.InstanceRel(checker.root, "templates"), pose.InstanceRel(checker.root, "rules"), pose.InstanceRel(checker.root, "workflows/feature.md"), pose.InstanceRel(checker.root, "workflows/review.md"), pose.InstanceRel(checker.root, "workflows/bugfix.md"), pose.InstanceRel(checker.root, "templates/spec.md")}
	for _, rel := range required {
		if _, err := checker.fsys().Stat(filepath.Join(checker.root, filepath.FromSlash(rel))); err != nil {
			checker.issue(cliout.StateError, checker.message("Required path missing: ", "Path obrigatório ausente: ")+filepath.Join(checker.root, filepath.FromSlash(rel)))
		}
	}
}

func (checker *nativeChecker) checkSchemaVersion() {
	path := pose.InstancePath(checker.root, "schema-version")
	content, err := checker.fsys().ReadFile(path)
	if err != nil {
		checker.failOrWarn(checker.message("schema: instance has no .pose/schema-version — run 'pose update'", "schema: instância sem .pose/schema-version — rode 'pose update'"))
		return
	}
	version, err := strconv.Atoi(strings.TrimSpace(string(content)))
	if err != nil {
		checker.issue(cliout.StateError, fmt.Sprintf(checker.message("schema: invalid .pose/schema-version (%q)", "schema: .pose/schema-version inválido (%q)"), strings.TrimSpace(string(content))))
		return
	}
	// The schema an instance carries follows its layout: layout 2 carries
	// schema 2 (spec pose-instance-layout-switch R7).
	expected := pose.InstanceSchemaVersion(checker.root)
	if version > expected {
		checker.issue(cliout.StateError, fmt.Sprintf(checker.message("schema: instance v%d is newer than engine v%d", "schema: instância v%d é mais nova que o motor v%d"), version, expected))
	}
	if version < expected {
		checker.failOrWarn(fmt.Sprintf(checker.message("schema: instance v%d is behind engine v%d — run 'pose update'", "schema: instância v%d atrás do motor v%d — rode 'pose update'"), version, expected))
	}
	// A layout-2 instance holds the barrier that stops engines from before
	// layout 2 (R7, R9).
	if missing := pose.MissingLayoutBarrier(checker.root); len(missing) > 0 {
		checker.failOrWarn(checker.message("layout: the barrier for engines before layout 2 is incomplete (", "layout: a barreira para motores anteriores ao layout 2 está incompleta (") + strings.Join(missing, ", ") + checker.message(") — run 'pose update'", ") — rode 'pose update'"))
	}
}

func (checker *nativeChecker) checkReferences() {
	for _, rel := range []string{"AGENTS.md", "POSE.md"} {
		path := filepath.Join(checker.root, rel)
		content, err := checker.fsys().ReadFile(path)
		if err != nil {
			continue
		}
		seen := map[string]bool{}
		for _, match := range checkReference.FindAllStringSubmatch(string(content), -1) {
			ref := strings.TrimRight(match[1], "/")
			if ref == "" || seen[ref] {
				continue
			}
			seen[ref] = true
			if !confinedRelativePath(ref) {
				checker.failOrWarn(fmt.Sprintf(checker.message("Reference escapes the project root: %q (source: %s)", "Referência escapa da raiz do projeto: %q (origem: %s)"), ref, rel))
				continue
			}
			// In a layout-2 instance a layout-1 spelling names a barrier
			// file, not the record (spec pose-instance-layout-switch R5).
			if want, stale := pose.CitedPosePathInLayout(checker.root, ref); stale {
				checker.failOrWarn(fmt.Sprintf(checker.message("Reference in the layout-1 spelling: %q is at %q in this instance's layout (source: %s)", "Referência na grafia do layout 1: %q fica em %q no layout desta instância (origem: %s)"), ref, want, rel))
				continue
			}
			if isRuntimeReference(ref) {
				if _, err := checker.fsys().Stat(filepath.Join(checker.root, ".pose")); err != nil {
					checker.failOrWarn(fmt.Sprintf(checker.message("Broken reference: %q (source: %s)", "Referência quebrada: %q (origem: %s)"), ref, rel))
				}
				continue
			}
			// A manual cites either layout's spelling; the reference is
			// looked for where this instance's layout keeps it (spec
			// pose-instance-layout-switch R3).
			if _, err := checker.fsys().Stat(filepath.Join(checker.root, filepath.FromSlash(pose.ResolveInstanceRef(checker.root, pose.LayoutV1Path(ref))))); err != nil {
				checker.failOrWarn(fmt.Sprintf(checker.message("Broken reference: %q (source: %s)", "Referência quebrada: %q (origem: %s)"), ref, rel))
			}
		}
		if len(seen) == 0 {
			checker.issue(cliout.StateError, checker.message("No POSE reference found to validate in ", "Nenhuma referência POSE encontrada para validar em ")+rel)
		}
	}
}

func isRuntimeReference(ref string) bool {
	runtimePrefixes := []string{
		// Action request journals are created by `pose action open --apply`,
		// and the action policy by an instance that addresses requests to a
		// role; neither exists on a fresh install (spec pose-action-requests).
		".pose/actions",
		".pose/policy/actions.json",
		// The adoption decision record exists only once a project declines or
		// defers a capability (spec pose-capability-catalog), and the project
		// identity file only once an id is declared — an instance installed
		// before it existed, with no id to recover, has none until it declares
		// one (spec pose-project-identity-file).
		".pose/policy/adoption-decisions.json",
		".pose/project.json",
		".pose/closeout-plans",
		// Delegated attempt and witness records are created only by dispatch.
		".pose/review-attempts",
		".pose/policy/reviewers.json",
		".pose/policy/delegation.json",
		".pose/policy-migrations",
		".pose/review-continuations",
		".pose/review-private",
		".pose/review-run-ledger",
		".pose/review-run-proofs",
		".pose/contributions",
		// The docs manifest exists once `pose docs-init` runs, and release
		// records once the project releases; a fresh install has neither, and
		// Attention reads their absence as a source the project does not use
		// (spec pose-fresh-install-doctor-is-clean).
		".pose/docs.json",
		".pose/releases",
		".pose/feedback",
		".pose/results",
		".pose/reports/history",
		".pose/specs",
	}
	// The list is in the layout-1 vocabulary; a manual cites either layout
	// (spec pose-instance-layout-switch R3).
	ref = pose.LayoutV1Path(ref)
	for _, rp := range runtimePrefixes {
		if ref == rp || strings.HasPrefix(ref, rp+"/") {
			return true
		}
	}
	return false
}

// checkIndexGeneration reports an index set that cannot be read as a whole: the descriptor names a
// generation whose files are gone or no longer match it, or files under .pose/indexes differ from
// the generation they belong to. It is the structural half of `pose index --verify` (no input is
// recomputed): a commit that regenerated indexes without their descriptor leaves the set exactly
// so, and every review closeout after it is unknown (spec
// pose-commit-gate-refuses-index-without-descriptor).
func (checker *nativeChecker) checkIndexGeneration() {
	view := pose.IndexReads(pose.ProjectRead{Root: checker.root, FS: checker.fsys()}).ReadIndexGeneration()
	switch {
	case view.Status == pose.IndexGenerationUnavailable:
		remedy := checker.message("; run `pose index`", "; rode `pose index`")
		if strings.Contains(view.Reason, "pose index") {
			// Some reasons already name the remedy.
			remedy = ""
		}
		checker.failOrWarn(checker.message("index set unavailable: ", "conjunto de índices indisponível: ") + view.Reason + remedy)
	case view.Status == pose.IndexGenerationCurrent && len(view.Diverged) > 0:
		checker.failOrWarn(checker.message("index files differ from generation ", "arquivos de índice diferem da geração ") + view.Descriptor.GenerationID + ": " + strings.Join(view.Diverged, ", ") + checker.message("; run `pose index`", "; rode `pose index`"))
	}
}

func (checker *nativeChecker) checkValidationMatrix() {
	path := pose.InstancePath(checker.root, "indexes/validation-matrix.json")
	raw, err := checker.fsys().ReadFile(path)
	if err != nil {
		return
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		checker.failOrWarn(checker.message("validation-matrix.json: invalid JSON: ", "validation-matrix.json: JSON inválido: ") + err.Error())
		return
	}
	allowedTop := map[string]bool{"defaults": true, "stacks": true, "moduleOverrides": true, "deliveryProfiles": true}
	for key := range document {
		if !allowedTop[key] {
			checker.failOrWarn(checker.message("validation-matrix.json: root: unknown key '", "validation-matrix.json: root: chave desconhecida '") + key + "'")
		}
	}
	if defaults, ok := document["defaults"]; ok {
		object, valid := defaults.(map[string]any)
		if !valid {
			checker.failOrWarn(checker.message("validation-matrix.json: defaults: must be an object", "validation-matrix.json: defaults: deve ser objeto"))
		} else if mode, exists := object["mode"]; exists && mode != "strict" && mode != "tolerant" {
			checker.failOrWarn(checker.message("validation-matrix.json: defaults.mode: must be strict or tolerant", "validation-matrix.json: defaults.mode: deve ser strict ou tolerant"))
		}
	}
	checker.validateMatrixObjects(document, "stacks", map[string]bool{"checks": true})
	checker.validateMatrixObjects(document, "moduleOverrides", map[string]bool{"stack": true, "mode": true, "checks": true, "replaceDefaultChecks": true, "mutationTest": true})
	if profiles, exists := document["deliveryProfiles"]; exists {
		objects, ok := profiles.(map[string]any)
		if !ok {
			checker.failOrWarn("validation-matrix.json: deliveryProfiles: must be an object")
		} else {
			allowed := map[string]bool{"kind": true, "requiredEvidenceClasses": true, "anyEvidenceClasses": true}
			for name, raw := range objects {
				profile, ok := raw.(map[string]any)
				if !ok {
					checker.failOrWarn("validation-matrix.json: deliveryProfiles." + name + ": must be an object")
					continue
				}
				for key := range profile {
					if !allowed[key] {
						checker.failOrWarn("validation-matrix.json: deliveryProfiles." + name + ": unknown key '" + key + "'")
					}
				}
			}
		}
	}
	matrix, err := parseValidationMatrix(raw)
	if err != nil {
		checker.failOrWarn("validation-matrix.json: " + err.Error())
		return
	}
	if err := validateDeliveryMatrixContract(matrix); err != nil {
		checker.failOrWarn("validation-matrix.json: " + err.Error())
	}
	for stackName, stack := range matrix.Stacks {
		for index, check := range stack.Checks {
			checker.validateMatrixCheck(fmt.Sprintf("stacks.%s.checks[%d]", stackName, index), check)
		}
	}
	for module, override := range matrix.ModuleOverrides {
		for index, check := range override.Checks {
			checker.validateMatrixCheck(fmt.Sprintf("moduleOverrides.%s.checks[%d]", module, index), check)
		}
	}
}

func (checker *nativeChecker) validateMatrixObjects(document map[string]any, field string, allowed map[string]bool) {
	value, exists := document[field]
	if !exists {
		return
	}
	objects, ok := value.(map[string]any)
	if !ok {
		checker.failOrWarn("validation-matrix.json: " + field + checker.message(": must be an object", ": deve ser objeto"))
		return
	}
	allowedCheck := map[string]bool{"name": true, "command": true, "program": true, "args": true, "env": true, "severity": true, "when": true, "timeoutSeconds": true, "isolation": true, "evidenceClass": true, "exclusive": true}
	for name, rawObject := range objects {
		object, ok := rawObject.(map[string]any)
		if !ok {
			checker.failOrWarn(fmt.Sprintf(checker.message("validation-matrix.json: %s.%s: must be an object", "validation-matrix.json: %s.%s: deve ser objeto"), field, name))
			continue
		}
		for key := range object {
			if !allowed[key] {
				checker.failOrWarn(fmt.Sprintf(checker.message("validation-matrix.json: %s.%s: unknown key '%s'", "validation-matrix.json: %s.%s: chave desconhecida '%s'"), field, name, key))
			}
		}
		if selector, ok := object["mutationTest"]; ok && field == "moduleOverrides" {
			data, _ := json.Marshal(selector)
			var m mutationTest
			if err := pose.DecodeStrictJSON(data, &m); err != nil || !m.valid() {
				checker.failOrWarn("validation-matrix.json: invalid mutationTest for " + name)
			}
		}
		checks, exists := object["checks"]
		if !exists {
			continue
		}
		list, ok := checks.([]any)
		if !ok {
			checker.failOrWarn(fmt.Sprintf(checker.message("validation-matrix.json: %s.%s.checks: must be a list", "validation-matrix.json: %s.%s.checks: deve ser lista"), field, name))
			continue
		}
		for index, rawCheck := range list {
			check, ok := rawCheck.(map[string]any)
			if !ok {
				checker.failOrWarn(fmt.Sprintf(checker.message("validation-matrix.json: %s.%s.checks[%d]: must be an object", "validation-matrix.json: %s.%s.checks[%d]: deve ser objeto"), field, name, index))
				continue
			}
			for key := range check {
				if !allowedCheck[key] {
					checker.failOrWarn(fmt.Sprintf(checker.message("validation-matrix.json: %s.%s.checks[%d]: unknown key '%s'", "validation-matrix.json: %s.%s.checks[%d]: chave desconhecida '%s'"), field, name, index, key))
				}
			}
			if exclusive, set := check["exclusive"]; set {
				if _, isBool := exclusive.(bool); !isBool {
					checker.failOrWarn(fmt.Sprintf(checker.message("validation-matrix.json: %s.%s.checks[%d]: exclusive must be a boolean", "validation-matrix.json: %s.%s.checks[%d]: exclusive deve ser booleano"), field, name, index))
				}
			}
		}
	}
}

func (checker *nativeChecker) validateMatrixCheck(prefix string, check validationCheck) {
	if strings.TrimSpace(check.Name) == "" {
		checker.failOrWarn(prefix + checker.message(".name: required", ".name: obrigatório"))
	}
	if (check.Command == "") == (check.Program == "") {
		checker.failOrWarn(prefix + checker.message(": requires exactly one of command or program", ": exige exatamente um de command ou program"))
	}
	if check.Command != "" && len(check.Args) > 0 {
		checker.failOrWarn(prefix + checker.message(".args: accepted only with structured program", ".args: só é aceito com program estruturado"))
	}
	if check.Severity != "" && check.Severity != "required" && check.Severity != "optional" {
		checker.failOrWarn(prefix + checker.message(".severity: invalid", ".severity: inválida"))
	}
	for key := range check.Env {
		if strings.TrimSpace(key) == "" || strings.Contains(key, "=") {
			checker.failOrWarn(prefix + checker.message(".env: invalid key", ".env: chave inválida"))
		}
	}
	for field, path := range map[string]string{"fileExists": check.When.FileExists, "fileNotExists": check.When.FileNotExists} {
		if !confinedRelativePath(path) {
			checker.failOrWarn(prefix + ".when." + field + checker.message(": must remain inside its module", ": deve permanecer dentro do módulo"))
		}
	}
}

func (checker *nativeChecker) checkTaskMap() {
	path := pose.InstancePath(checker.root, "indexes/task-map.json")
	raw, err := checker.fsys().ReadFile(path)
	if err != nil {
		return
	}
	var rawDocument map[string]any
	if err := json.Unmarshal(raw, &rawDocument); err != nil {
		checker.failOrWarn(checker.message("task-map.json: invalid JSON: ", "task-map.json: JSON inválido: ") + err.Error())
		return
	}
	if _, ok := rawDocument["tasks"].(map[string]any); !ok {
		checker.failOrWarn(checker.message("task-map.json: tasks: must be an object", "task-map.json: tasks: deve ser objeto"))
		return
	}
	var document struct {
		Tasks map[string]struct {
			Workflow, Skill string
			Rules           []string
		} `json:"tasks"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		checker.failOrWarn(checker.message("task-map.json: invalid schema: ", "task-map.json: schema inválido: ") + err.Error())
		return
	}
	if tasks, ok := rawDocument["tasks"].(map[string]any); ok {
		for name, entry := range tasks {
			if fields, isObject := entry.(map[string]any); isObject {
				if err := taskFieldSpellingError(fields); err != nil {
					checker.failOrWarn("task-map.json: " + name + ": " + err.Error())
				}
			}
		}
	}
	for name, task := range document.Tasks {
		if task.Workflow != "" {
			checker.requireTaskRef(name+".workflow", task.Workflow)
		}
		if task.Skill != "" {
			checker.requireTaskRef(name+".skill", filepath.ToSlash(filepath.Join(".agents", "skills", task.Skill, "SKILL.md")))
		}
		for _, rule := range task.Rules {
			checker.requireTaskRef(name+".rules", filepath.ToSlash(filepath.Join(".pose", "rules", rule+".md")))
		}
	}
}

func (checker *nativeChecker) requireTaskRef(field, rel string) {
	if !confinedRelativePath(rel) {
		checker.failOrWarn(fmt.Sprintf(checker.message("task-map.json: %s escapes the project root: %s", "task-map.json: %s escapa da raiz do projeto: %s"), field, rel))
		return
	}
	if _, err := checker.fsys().Stat(filepath.Join(checker.root, filepath.FromSlash(pose.ResolveInstanceRef(checker.root, rel)))); err != nil {
		checker.failOrWarn(fmt.Sprintf(checker.message("task-map.json: %s does not exist: %s", "task-map.json: %s inexistente: %s"), field, rel))
	}
}

type checkSpec struct {
	slug, status, dependsOn, path, completedAt string
	priority                                   int
}

func (checker *nativeChecker) checkSpecs() {
	canonical, _ := pose.Specs((pose.ProjectRead{Root: checker.root, FS: checker.fsys()})).List("", "")
	specs := map[string]checkSpec{}
	validStatus := map[string]bool{"draft": true, "in-progress": true, "done": true, "blocked": true, "superseded": true, "abandoned": true}
	for _, sp := range canonical {
		if sp.Status != "" && !validStatus[sp.Status] {
			checker.failOrWarn(fmt.Sprintf("spec status: %s: invalid status: %q", sp.Slug, sp.Status))
		}
		priority := 0
		if sp.Priority != nil {
			priority = *sp.Priority
		}
		if fi, err := checker.fsys().Stat(sp.Path); err == nil && !fi.IsDir() {
			raw, _ := checker.fsys().ReadFile(sp.Path)
			body := string(raw)
			fields := frontmatterFromText(body)
			if sp.Body != "" {
				body = sp.Body
			}
			if strings.Contains(body, " mutants:") {
				for _, row := range mutationStatuses(checker.root, sp.Slug, body) {
					if row.Warning {
						checker.issue(cliout.StateWarning, "trace mutation: "+row.String())
					} else {
						checker.renderer().Field("trace.mutation", row.String())
					}
				}
			}
			if value := fields["priority"]; value != "" {
				if parsed, err := strconv.Atoi(value); err != nil || parsed < 0 {
					checker.failOrWarn("spec deps: " + sp.Slug + ": invalid priority")
				}
			}
		}
		if _, exists := specs[sp.Slug]; exists {
			checker.failOrWarn("spec deps: conflicting artifact identity: spec:" + sp.Slug)
		}
		specs[sp.Slug] = checkSpec{slug: sp.Slug, status: sp.Status, dependsOn: strings.Join(sp.DependsOn, ","), path: sp.Path, completedAt: sp.CompletedAt, priority: priority}
	}
	edges := map[string][]string{}
	for slug, spec := range specs {
		seen := map[string]bool{}
		for _, ref := range splitInlineList(spec.dependsOn) {
			if seen[ref] {
				checker.issue(cliout.StateWarning, fmt.Sprintf(checker.message("spec deps: %s: duplicate dependency: %s", "spec deps: %s: dependência duplicada: %s"), slug, ref))
				continue
			}
			seen[ref] = true
			if _, err := pose.ParseArtifactRef(ref); err != nil {
				checker.failOrWarn("spec deps: " + slug + ": invalid reference: " + ref)
				continue
			}
			switch {
			case strings.HasPrefix(ref, "xref:"):
				resolver, project, err := pose.EnvironmentArtifactResolverIn(checker.fsys(), checker.root, "")
				if err != nil {
					checker.failOrWarn("spec deps: " + slug + ": invalid-project-configuration")
					continue
				}
				if reason := resolver.ValidateGraph(project, ref); reason != "" {
					checker.failOrWarn("spec deps: " + slug + ": " + ref + ": " + reason)
				}
				// A reference to a spec of this project is an edge of the
				// local graph, as a bare one is (round 45, F2), even when the
				// graph past it fails: the open or abandoned dependency is
				// still said (batch round 46, N1).
				if parsed, err := pose.ParseArtifactRef(ref); err == nil && parsed.Project == project && parsed.Kind == "spec" && parsed.Milestone == "" {
					if _, ok := specs[parsed.Slug]; ok {
						edges[slug] = append(edges[slug], parsed.Slug)
					}
				}
			case strings.HasPrefix(ref, "spec:"):
				parsed, err := pose.ParseArtifactRef(ref)
				if err != nil {
					checker.failOrWarn("spec deps: invalid reference: " + ref)
					continue
				}
				if _, ok := specs[parsed.Slug]; !ok {
					checker.failOrWarn("spec deps: missing spec: " + ref)
				} else {
					edges[slug] = append(edges[slug], parsed.Slug)
				}
			case checkSlug.MatchString(ref):
				if ref == slug {
					checker.failOrWarn(fmt.Sprintf(checker.message("spec deps: %s: depends on itself", "spec deps: %s: depende da própria spec"), slug))
				} else if _, ok := specs[ref]; !ok {
					checker.failOrWarn(fmt.Sprintf(checker.message("spec deps: %s: missing spec: %s", "spec deps: %s: spec inexistente: %s"), slug, ref))
				} else {
					edges[slug] = append(edges[slug], ref)
				}
			case checkMilestoneRef.MatchString(ref), checkRoadmapRef.MatchString(ref):
			default:
				checker.failOrWarn(fmt.Sprintf(checker.message("spec deps: %s: invalid reference: %s", "spec deps: %s: ref inválida: %s"), slug, ref))
			}
		}
	}
	visiting, visited := map[string]bool{}, map[string]bool{}
	var visit func(string) bool
	visit = func(slug string) bool {
		if visiting[slug] {
			return true
		}
		if visited[slug] {
			return false
		}
		visiting[slug] = true
		for _, dep := range edges[slug] {
			if visit(dep) {
				return true
			}
		}
		delete(visiting, slug)
		visited[slug] = true
		return false
	}
	for slug := range specs {
		if visit(slug) {
			checker.failOrWarn(checker.message("spec deps: cycle detected involving ", "spec deps: ciclo detectado envolvendo ") + slug)
			break
		}
	}
	checker.checkClosedAhead(specs, edges)
	checker.checkRoadmaps(specs)
}

// checkClosedAhead points at each local spec dependency a done spec closed
// ahead of: a warning while it is open, an error once it ends abandoned or
// superseded without ever having been done (spec
// pose-approval-outlives-other-specs-changes R4). A dependency stamped
// completed_at was done, and a later supersession of it owes nothing here.
func (checker *nativeChecker) checkClosedAhead(specs map[string]checkSpec, edges map[string][]string) {
	waiting := map[string][]string{}
	for slug, spec := range specs {
		if spec.status != "done" {
			continue
		}
		for _, dep := range edges[slug] {
			d := specs[dep]
			if d.status == "done" || strings.TrimSpace(d.completedAt) != "" {
				continue
			}
			if d.status == "abandoned" || d.status == "superseded" {
				checker.issue(cliout.StateError, fmt.Sprintf(checker.message("spec deps: %s closed ahead of %s, which ended %s without being done: amend %s or follow it up", "spec deps: %s fechou antes de %s, que terminou %s sem chegar a done: emende %s ou registre um follow-up"), slug, dep, d.status, slug))
				continue
			}
			waiting[dep] = append(waiting[dep], slug)
		}
	}
	deps := make([]string, 0, len(waiting))
	for dep := range waiting {
		deps = append(deps, dep)
	}
	sort.Strings(deps)
	for _, dep := range deps {
		sort.Strings(waiting[dep])
		checker.issue(cliout.StateWarning, fmt.Sprintf(checker.message("spec deps: %s (%s) is owed by done spec(s) that closed ahead of it: %s", "spec deps: %s (%s) é devida a spec(s) done que fecharam antes dela: %s"), dep, specs[dep].status, strings.Join(waiting[dep], ", ")))
	}
}

type checkMilestone struct {
	id, targetStart, targetDue string
	after, specs               []string
}

type checkRoadmap struct {
	front        string
	slug, status string
	dependsOn    []string
	milestones   []checkMilestone
}

func parseRoadmapIn(files pose.Files, path string) checkRoadmap {
	fields := simpleFrontmatterIn(files, path)
	roadmap := checkRoadmap{front: fields["vision_front"], slug: fields["slug"], status: fields["status"], dependsOn: splitInlineList(fields["depends_on"])}
	if roadmap.slug == "" {
		roadmap.slug = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	raw, err := files.ReadFile(path)
	if err != nil {
		return roadmap
	}
	current := -1
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## Milestone:") {
			roadmap.milestones = append(roadmap.milestones, checkMilestone{id: strings.TrimSpace(strings.TrimPrefix(trimmed, "## Milestone:"))})
			current = len(roadmap.milestones) - 1
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			current = -1
			continue
		}
		if current < 0 || !strings.HasPrefix(trimmed, "- ") {
			continue
		}
		key, value, found := strings.Cut(strings.TrimPrefix(trimmed, "- "), ":")
		if !found {
			continue
		}
		value = strings.TrimSpace(strings.SplitN(value, "#", 2)[0])
		switch strings.TrimSpace(key) {
		case "after":
			roadmap.milestones[current].after = splitInlineList(value)
		case "specs":
			roadmap.milestones[current].specs = splitInlineList(value)
		case "target_start":
			roadmap.milestones[current].targetStart = value
		case "target_due":
			roadmap.milestones[current].targetDue = value
		}
	}
	return roadmap
}

// parseRoadmap reads and writes the filesystem directly; parseRoadmapIn takes the
// operation's files.
func parseRoadmap(path string) checkRoadmap {
	return parseRoadmapIn(pose.NativeFiles(), path)
}

// checkFederatedRoadmapRef validates a qualified roadmap member or `after`
// entry through the authorized project graph, as spec depends_on does.
func (checker *nativeChecker) checkFederatedRoadmapRef(roadmap, milestone, ref string) {
	resolver, project, err := pose.EnvironmentArtifactResolverIn(checker.fsys(), checker.root, "")
	if err != nil {
		checker.failOrWarn(fmt.Sprintf("spec deps: roadmap %s/%s: invalid-project-configuration", roadmap, milestone))
		return
	}
	if reason := resolver.ValidateGraph(project, ref); reason != "" {
		checker.failOrWarn(fmt.Sprintf("spec deps: roadmap %s/%s: %s: %s", roadmap, milestone, ref, reason))
	}
}

func (checker *nativeChecker) checkRoadmaps(specs map[string]checkSpec) {
	paths, _ := pose.GlobIn(checker.fsys(), pose.InstancePath(checker.root, "roadmaps/*.md"))
	roadmaps := map[string]checkRoadmap{}
	for _, path := range paths {
		if strings.EqualFold(filepath.Base(path), "README.md") {
			continue
		}
		rm := parseRoadmapIn(checker.fsys(), path)
		roadmaps[rm.slug] = rm
	}
	checker.checkVision(roadmaps)
	owners := map[string]string{}
	milestones := map[string]bool{}
	roadmapEdges := map[string][]string{}
	validRoadmapStatus := map[string]bool{"draft": true, "active": true, "done": true, "abandoned": true}
	datePattern := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	for slug, rm := range roadmaps {
		if rm.status != "" && !validRoadmapStatus[rm.status] {
			checker.failOrWarn(fmt.Sprintf(checker.message("spec deps: roadmap %s: invalid status: %s", "spec deps: roadmap %s: status inválido: %s"), slug, rm.status))
		}
		for _, dep := range rm.dependsOn {
			if dep == slug {
				checker.failOrWarn(fmt.Sprintf(checker.message("spec deps: roadmap %s depends on itself", "spec deps: roadmap %s depende de si próprio"), slug))
			} else if _, ok := roadmaps[dep]; !ok {
				checker.failOrWarn(fmt.Sprintf(checker.message("spec deps: roadmap %s references missing roadmap: %s", "spec deps: roadmap %s referencia roadmap inexistente: %s"), slug, dep))
			} else {
				roadmapEdges[slug] = append(roadmapEdges[slug], dep)
			}
		}
		seen := map[string]bool{}
		for _, milestone := range rm.milestones {
			if !checkSlug.MatchString(milestone.id) {
				checker.failOrWarn(fmt.Sprintf(checker.message("spec deps: roadmap %s: invalid milestone: %s", "spec deps: roadmap %s: milestone inválido: %s"), slug, milestone.id))
				continue
			}
			if seen[milestone.id] {
				checker.failOrWarn(fmt.Sprintf(checker.message("spec deps: roadmap %s: duplicate milestone: %s", "spec deps: roadmap %s: milestone duplicado: %s"), slug, milestone.id))
			}
			seen[milestone.id] = true
			milestones[slug+"/"+milestone.id] = true
			for name, value := range map[string]string{"target_start": milestone.targetStart, "target_due": milestone.targetDue} {
				if value != "" && !datePattern.MatchString(value) {
					checker.failOrWarn(fmt.Sprintf(checker.message("spec deps: roadmap %s/%s: invalid %s: %s", "spec deps: roadmap %s/%s: %s inválido: %s"), slug, milestone.id, name, value))
				}
			}
			if milestone.targetStart != "" && milestone.targetDue != "" && milestone.targetStart > milestone.targetDue {
				checker.failOrWarn(fmt.Sprintf("spec deps: roadmap %s/%s: target_start > target_due", slug, milestone.id))
			}
			for _, spec := range milestone.specs {
				if strings.HasPrefix(spec, "xref:") {
					// Another project's member: its existence, status and
					// ownership are resolved by the authorized federated graph.
					checker.checkFederatedRoadmapRef(slug, milestone.id, spec)
					continue
				}
				if _, ok := specs[spec]; !ok {
					checker.failOrWarn(fmt.Sprintf(checker.message("spec deps: roadmap %s/%s: missing spec: %s", "spec deps: roadmap %s/%s: spec inexistente: %s"), slug, milestone.id, spec))
				} else if rm.status == "active" && owners[spec] != "" && owners[spec] != slug {
					checker.failOrWarn(fmt.Sprintf(checker.message("spec deps: spec %s belongs to two active roadmaps: %s and %s", "spec deps: spec %s pertence a dois roadmaps ativos: %s e %s"), spec, owners[spec], slug))
				} else if rm.status == "active" {
					owners[spec] = slug
				}
			}
		}
		milestoneEdges := map[string][]string{}
		for _, milestone := range rm.milestones {
			for _, dep := range milestone.after {
				if strings.HasPrefix(dep, "xref:") {
					checker.checkFederatedRoadmapRef(slug, milestone.id, dep)
				} else if strings.HasPrefix(dep, "spec:") {
					if _, ok := specs[strings.TrimPrefix(dep, "spec:")]; !ok {
						checker.failOrWarn(fmt.Sprintf(checker.message("spec deps: roadmap %s/%s: after references a missing spec: %s", "spec deps: roadmap %s/%s: after referencia spec inexistente: %s"), slug, milestone.id, dep))
					}
				} else if !seen[dep] {
					checker.failOrWarn(fmt.Sprintf(checker.message("spec deps: roadmap %s/%s: after references a missing milestone: %s", "spec deps: roadmap %s/%s: after referencia milestone inexistente: %s"), slug, milestone.id, dep))
				} else {
					milestoneEdges[milestone.id] = append(milestoneEdges[milestone.id], dep)
				}
			}
		}
		if graphHasCycle(milestoneEdges) {
			checker.failOrWarn(checker.message("spec deps: milestone cycle in roadmap ", "spec deps: ciclo entre milestones do roadmap ") + slug)
		}
	}
	if graphHasCycle(roadmapEdges) {
		checker.failOrWarn(checker.message("spec deps: dependency cycle between roadmaps", "spec deps: ciclo de dependência entre roadmaps"))
	}
	if len(roadmaps) > 0 {
		for slug, spec := range specs {
			for _, ref := range splitInlineList(spec.dependsOn) {
				if strings.HasPrefix(ref, "roadmap:") {
					if _, ok := roadmaps[strings.TrimPrefix(ref, "roadmap:")]; !ok {
						checker.failOrWarn(fmt.Sprintf(checker.message("spec deps: %s references a missing roadmap: %s", "spec deps: %s referencia roadmap inexistente: %s"), slug, ref))
					}
				} else if strings.HasPrefix(ref, "milestone:") && !milestones[strings.TrimPrefix(ref, "milestone:")] {
					checker.failOrWarn(fmt.Sprintf(checker.message("spec deps: %s references a missing milestone: %s", "spec deps: %s referencia milestone inexistente: %s"), slug, ref))
				}
			}
		}
	}
}

func graphHasCycle(edges map[string][]string) bool {
	visiting, visited := map[string]bool{}, map[string]bool{}
	var visit func(string) bool
	visit = func(node string) bool {
		if visiting[node] {
			return true
		}
		if visited[node] {
			return false
		}
		visiting[node] = true
		for _, dep := range edges[node] {
			if visit(dep) {
				return true
			}
		}
		delete(visiting, node)
		visited[node] = true
		return false
	}
	for node := range edges {
		if visit(node) {
			return true
		}
	}
	return false
}

func (checker *nativeChecker) checkChangelogs() {
	paths, _ := pose.GlobIn(checker.fsys(), pose.InstancePath(checker.root, "changelogs/unreleased/*.md"))
	// The third copy of this list used to live here. It is one setting in one
	// file now (spec pose-changelog-and-dor-policy-types).
	changelogPolicy := pose.LoadChangelogPolicyIn(checker.fsys(), checker.root)
	valid := changelogPolicy.ValidCategories()
	covered := map[string]bool{}
	for _, path := range paths {
		if strings.EqualFold(filepath.Base(path), "README.md") {
			continue
		}
		fields := simpleFrontmatterIn(checker.fsys(), path)
		slug := strings.TrimSuffix(filepath.Base(path), ".md")
		if fields["spec"] != "" {
			slug = fields["spec"]
		}
		covered[slug] = true
		store := pose.ProjectRead{Root: checker.root, FS: checker.fsys()}
		if _, err := pose.Specs(store).Get(slug); err != nil {
			checker.failOrWarn(fmt.Sprintf(checker.message("changelog: fragment %s points to a missing spec: %s", "changelog: fragment %s aponta para spec inexistente: %s"), filepath.Base(path), slug))
		}
		if !valid[fields["category"]] {
			checker.failOrWarn(fmt.Sprintf(checker.message("changelog: fragment %s has an invalid category", "changelog: fragment %s tem category inválida"), filepath.Base(path)))
		}
		if strings.TrimSpace(stripHTMLComments(frontmatterBodyIn(checker.fsys(), path))) == "" {
			checker.failOrWarn(fmt.Sprintf(checker.message("changelog: fragment %s has an empty body", "changelog: fragment %s tem corpo vazio"), filepath.Base(path)))
		}
	}
	released, _ := pose.GlobIn(checker.fsys(), pose.InstancePath(checker.root, "changelogs/*.md"))
	for _, path := range released {
		raw, err := checker.fsys().ReadFile(path)
		if err != nil {
			continue
		}
		text := string(raw)
		specPaths := findSpecFilesIn(checker.fsys(), checker.root)
		for _, specPath := range specPaths {
			fm := simpleFrontmatterIn(checker.fsys(), specPath)
			slug := fm["slug"]
			if slug == "" {
				slug = filepath.Base(filepath.Dir(specPath))
			}
			if strings.Contains(text, slug) {
				covered[slug] = true
			}
		}
	}
	missing, err := specsOwingAFragment(checker.fsys(), checker.root, covered)
	switch {
	case errors.Is(err, errChangelogPolicyMissing):
		if _, releaseErr := checker.fsys().Stat(pose.InstancePath(checker.root, "release-policy.json")); releaseErr == nil {
			checker.failOrWarn("changelog: adopted repository is missing .pose/policy/changelog.json")
		}
		return
	case err != nil:
		checker.failOrWarn("changelog: invalid policy")
		return
	}
	for _, spec := range missing {
		checker.issue(cliout.StateWarning, checker.message("changelog: done spec without a changelog fragment: ", "changelog: spec done sem changelog fragment: ")+spec.slug+checker.message(" (run `pose changelog-fill --apply`)", " (rode `pose changelog-fill --apply`)"))
	}
}

func frontmatterBodyIn(files pose.Files, path string) string {
	raw, err := files.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(string(raw), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return string(raw)
	}
	for index, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			return strings.Join(lines[index+2:], "\n")
		}
	}
	return string(raw)
}

// frontmatterBody reads and writes the filesystem directly; frontmatterBodyIn takes the
// operation's files.
func frontmatterBody(path string) string {
	return frontmatterBodyIn(pose.NativeFiles(), path)
}

func stripHTMLComments(value string) string {
	return regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllString(value, "")
}

func (checker *nativeChecker) checkReadyTransitions() {
	for _, rel := range checker.readyTransitionCandidates() {
		checker.checkReadyTransition(rel)
	}
}

// readyTransitionCandidates lists the spec files that differ from HEAD or are new.
func (checker *nativeChecker) readyTransitionCandidates() []string {
	if _, err := core.SystemProcesses().Output(pose.RawHistoryGit(checker.root, "rev-parse", "--verify", "HEAD")); err != nil {
		return nil
	}
	changed := map[string]bool{}
	for _, command := range [][]string{
		// --relative: with the root below the repository top, Git names the
		// paths top-relative otherwise and the filter below drops them (spec
		// pose-validate-index-reads-residuals R1).
		// -z: a name with a space or a non-ASCII letter is listed as it is,
		// not split or quoted (spec pose-residuals-after-2026-11-28 R1).
		{"diff", "--relative", "--name-only", "-z", "HEAD", "--", pose.InstanceRel(checker.root, "specs")},
		{"ls-files", "-z", "--others", "--exclude-standard", "--", pose.InstanceRel(checker.root, "specs")},
	} {
		// The diff reads the index without writing it (spec
		// pose-validate-reads-leave-the-index-alone R1).
		cmd := pose.RawHistoryGit(checker.root, command...)
		done := func() {}
		if command[0] == "diff" {
			var err error
			if done, err = pose.ReadOnlyIndex(cmd, checker.root); err != nil {
				done()
				// The specs this read would name go unchecked: say so
				// (review round 5, N23).
				checker.failOrWarn(checker.message(fmt.Sprintf("ready transitions: the changed specs cannot be listed: %v", err), fmt.Sprintf("transições de prontidão: as specs alteradas não podem ser listadas: %v", err)))
				continue
			}
		}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		pose.GitEnglish(cmd)
		output, err := core.SystemProcesses().Output(cmd)
		done()
		if err != nil {
			err = pose.GitReadError("git "+command[0], err, stderr.Bytes())
			checker.failOrWarn(checker.message(fmt.Sprintf("ready transitions: the changed specs cannot be listed: %v", err), fmt.Sprintf("transições de prontidão: as specs alteradas não podem ser listadas: %v", err)))
			continue
		}
		for _, rel := range strings.Split(string(output), "\x00") {
			if rel == "" {
				continue
			}
			relNorm := filepath.ToSlash(rel)
			if strings.HasPrefix(relNorm, pose.InstanceRel(checker.root, "specs/")) && (strings.HasSuffix(relNorm, "/spec.md") || (strings.HasSuffix(relNorm, ".md") && !strings.EqualFold(filepath.Base(relNorm), "README.md"))) {
				changed[relNorm] = true
			}
		}
	}
	found := make([]string, 0, len(changed))
	for rel := range changed {
		found = append(found, rel)
	}
	sort.Strings(found)
	return found
}

func (checker *nativeChecker) checkReadyTransition(rel string) {
	path := filepath.Join(checker.root, filepath.FromSlash(rel))
	if simpleFrontmatterIn(checker.fsys(), path)["status"] != "in-progress" {
		return
	}
	// HEAD:./ is relative to the root, as the candidates are; HEAD: alone
	// resolves from the repository top (spec
	// pose-validate-index-reads-residuals, review round 1, N1).
	old, _ := core.SystemProcesses().Output(pose.RawHistoryGit(checker.root, "show", "HEAD:./"+rel))
	if frontmatterFromText(string(old))["status"] == "in-progress" {
		return
	}
	if !specReadyIn(checker.fsys(), checker.root, path) {
		slug := simpleFrontmatterIn(checker.fsys(), path)["slug"]
		if slug == "" {
			slug = filepath.Base(filepath.Dir(path))
		}
		checker.failOrWarn(checker.message("DoR: transition to in-progress without Definition of Ready: ", "DoR: transição para in-progress sem Definition of Ready: ") + slug + checker.message(" (details: pose lint-spec ", " (detalhes: pose lint-spec ") + slug + " --ready-check)")
	}
}

func specReadyIn(files pose.Files, root, path string) bool {
	raw, err := files.ReadFile(path)
	if err != nil {
		return false
	}
	fields := frontmatterFromText(string(raw))
	taskType := fields["task_type"]
	if taskType == "" {
		taskType = "feature"
	}
	required := []string{"Intent", "Requirements", "Technical Plan"}
	// The second half of the file, read through the same type as the first
	// (spec pose-changelog-and-dor-policy-types). It used to be an anonymous
	// struct here and another one in readiness.go, and between them neither
	// described the policy.
	policy := pose.LoadDoRPolicyIn(files, root)
	if fields["task_type"] == "" && policy.DefaultTaskType != "" {
		taskType = policy.DefaultTaskType
	}
	if configured, ok := policy.TaskTypes[taskType]; ok {
		required = configured
	} else if configured, ok := policy.TaskTypes[policy.DefaultTaskType]; ok {
		taskType, required = policy.DefaultTaskType, configured
	}
	sections := specSections(stripHTMLComments(string(raw)))
	for _, name := range required {
		if !sectionFilled(sections[name]) {
			return false
		}
	}
	if taskType == "feature" {
		criterion := regexp.MustCompile(`(?m)^\s*-\s*R\d+\s*(?:\[[^]]+\])?\s*[:—-]\s*\S`)
		if !criterion.MatchString(strings.Join(sections["Requirements"], "\n")) {
			return false
		}
	}
	// The reference grammar is lint-spec --ready-check's, so a qualified xref
	// dependency is as ready here as it is there.
	for _, ref := range splitInlineList(fields["depends_on"]) {
		if _, err := pose.ParseArtifactRef(ref); err != nil {
			return false
		}
	}
	return true
}

// specReady reads and writes the filesystem directly; specReadyIn takes the
// operation's files.
func specReady(root, path string) bool {
	return specReadyIn(pose.NativeFiles(), root, path)
}

func specSections(text string) map[string][]string {
	sections := map[string][]string{}
	canonical := regexp.MustCompile(`^##\s+(?:\d+\.\s*)?(Intent|Requirements|Technical Plan|Tasks|Decisions|Validation|Final Report)\s*$`)
	current := ""
	for _, line := range strings.Split(text, "\n") {
		if match := canonical.FindStringSubmatch(strings.TrimSpace(line)); match != nil {
			current = match[1]
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(line), "## ") {
			current = ""
			continue
		}
		if current != "" {
			sections[current] = append(sections[current], line)
		}
	}
	return sections
}

func sectionFilled(lines []string) bool {
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || trimmed == "-" || trimmed == "- [ ]" {
			continue
		}
		if strings.HasPrefix(trimmed, "> Definition of Ready") || strings.HasPrefix(trimmed, "> Published IDs") || strings.HasPrefix(trimmed, "> Optional EARS") {
			continue
		}
		return true
	}
	return false
}

func simpleFrontmatterIn(files pose.Files, path string) map[string]string {
	fields := map[string]string{}
	raw, err := files.ReadFile(path)
	if err != nil {
		return fields
	}
	return frontmatterFromText(string(raw))
}

// simpleFrontmatter reads and writes the filesystem directly; simpleFrontmatterIn takes the
// operation's files.
func simpleFrontmatter(path string) map[string]string {
	return simpleFrontmatterIn(pose.NativeFiles(), path)
}

func frontmatterFromText(text string) map[string]string {
	fields := map[string]string{}
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return fields
	}
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		if strings.HasPrefix(strings.TrimSpace(line), "#") || !strings.Contains(line, ":") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		fields[strings.TrimSpace(parts[0])] = strings.TrimSpace(strings.SplitN(parts[1], "#", 2)[0])
	}
	return fields
}

func splitInlineList(value string) []string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		value = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(value, "["), "]"))
	}
	result := []string{}
	for _, item := range strings.Split(value, ",") {
		if strings.TrimSpace(item) != "" {
			result = append(result, strings.TrimSpace(item))
		}
	}
	sort.Strings(result)
	return result
}

// checkCapabilities runs the capability-assessment validation (spec
// pose-capability-mechanism, R7) when the opt-in artifact exists. Absence is
// not an issue; a present artifact must validate, and staleness surfaces as
// warnings regardless of mode.
func (checker *nativeChecker) checkCapabilities() {
	store := pose.ProjectRead{Root: checker.root, FS: checker.fsys()}
	if !pose.Capabilities(store).HasCapabilityAssessment() {
		return
	}
	report, err := runAssessValidationIn(checker.fsys(), checker.root)
	if err != nil {
		checker.failOrWarn(checker.message("capabilities: ", "capabilities: ") + err.Error())
		return
	}
	for _, issue := range report.Errors {
		checker.failOrWarn(checker.message("capabilities: ", "capabilities: ") + issue)
	}
	for _, warning := range report.Warnings {
		checker.issue(cliout.StateWarning, checker.message("capabilities: ", "capabilities: ")+warning)
	}
}

// checkDocs incorporates `pose docs-check` (spec pose-docs-governance-contract
// R7) — opt-in by presence of the manifest, same mechanic as checkCapabilities
// above. Only errors gate the outer `pose check` result; docs warnings (e.g.
// undeclared, stale) surface but never block strict mode by themselves —
// the same warning/error split docs-check itself uses.
func (checker *nativeChecker) checkDocs() {
	docs := pose.Docs(pose.ProjectRead{Root: checker.root, FS: checker.fsys()})
	if !docs.HasDocsManifest() {
		return
	}
	manifest, err := docs.LoadDocsManifest()
	if err != nil {
		checker.failOrWarn(checker.message("docs: ", "docs: ") + err.Error())
		return
	}
	result := docs.CheckDocs(context.Background(), manifest)
	for _, issue := range result.Issues {
		text := checker.message("docs: ", "docs: ") + fmt.Sprintf("%s: %s: %s", issue.Path, issue.Rule, issue.Message)
		if issue.Severity == "error" {
			checker.failOrWarn(text)
		} else {
			checker.issue(cliout.StateWarning, text)
		}
	}
}

func findSpecFilesIn(files pose.Files, root string) []string {
	var results []string
	matches1, _ := pose.GlobIn(files, pose.InstancePath(root, "specs/*/spec.md"))
	results = append(results, matches1...)
	matches2, _ := pose.GlobIn(files, pose.InstancePath(root, "specs/*.md"))
	for _, m := range matches2 {
		base := filepath.Base(m)
		if !strings.EqualFold(base, "README.md") {
			results = append(results, m)
		}
	}
	return results
}

// findSpecFiles reads and writes the filesystem directly; findSpecFilesIn takes the
// operation's files.
func findSpecFiles(root string) []string {
	return findSpecFilesIn(pose.NativeFiles(), root)
}

// checkSettings reports the settings file's problems and, in deferred-gates
// mode, how many specs wait for their batch (spec
// pose-settings-and-deferred-gates-mode R4, R5).
// checkReviewConvergence refuses a review policy whose convergence rule
// makes findings follow-ups that its accepted risk severities would keep
// from closing (spec pose-review-convergence-rule-in-the-flow R1). A policy
// that does not decode, a convergence rule of the wrong type included, is
// reported here: the closeout precheck reads only its adoption fields
// (batch round 32, Flow6).
func (checker *nativeChecker) checkReviewConvergence() {
	policy, err := (pose.ReviewSettings{Root: checker.root, FS: checker.fsys()}).GetReviewPolicy()
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			checker.issue(cliout.StateError, checker.message("review policy: "+err.Error(), "política de revisão: "+err.Error()))
		}
		return
	}
	if why := pose.ReviewConvergenceContradiction(policy); why != "" {
		checker.issue(cliout.StateError, checker.message("review policy: "+why, "política de revisão: "+why))
	}
}

func (checker *nativeChecker) checkSettings() {
	reader := pose.SettingsReader(pose.ProjectRead{Root: checker.root, FS: checker.fsys()})
	settings, err := reader.Load()
	if err != nil {
		checker.issue(cliout.StateError, checker.message("settings: "+err.Error(), "configurações: "+err.Error()))
		return
	}
	unknown, invalid := settings.Problems()
	for _, key := range unknown {
		checker.issue(cliout.StateWarning, checker.message("settings: "+key+" is not a setting this engine knows", "configurações: "+key+" não é uma configuração que este motor conhece"))
	}
	for _, problem := range invalid {
		checker.issue(cliout.StateError, checker.message("settings: "+problem.Error(), "configurações: "+problem.Error()))
	}
	if len(invalid) > 0 {
		return
	}
	// Waiting specs are counted through the checker's own view (batch
	// review round 6, settings-check-mixes-file-views).
	gates, err := reader.DeferredGates(settings)
	if err != nil {
		checker.issue(cliout.StateError, checker.message("settings: "+err.Error(), "configurações: "+err.Error()))
		return
	}
	if policy, err := settings.Resolve(cfg.SettingFlowPolicy); err == nil && policy.Value != "sequential" {
		queue, err := pose.FlowFor(pose.ProjectRead{Root: checker.root, FS: checker.fsys()}).FlowQueue(settings, gates, core.SystemClock().Now())
		if err != nil {
			checker.issue(cliout.StateError, err.Error())
			return
		}
		for _, reason := range queue.Reasons {
			if reason == "batch_ceiling" {
				continue
			}
			checker.issue(cliout.StateWarning, checker.message("review queue above flow."+reason, "fila de revisão acima de flow."+reason))
		}
	}
	if gates.Mode != cfg.GateModeDeferred {
		return
	}
	en := fmt.Sprintf("deferred gates: %d in-progress spec(s) wait for their batch review and closeout (ceiling %d)", len(gates.Waiting), gates.Ceiling)
	pt := fmt.Sprintf("gates adiados: %d spec(s) in-progress aguardam revisão e fechamento em lote (teto %d)", len(gates.Waiting), gates.Ceiling)
	if gates.Due {
		en += "; the batch closeout is due"
		pt += "; o fechamento em lote venceu"
	}
	checker.issue(cliout.StateWarning, checker.message(en, pt))
}

// profileSink keeps the first error of the CPU profile's writes, which pprof
// does not report.
type profileSink struct {
	w   io.Writer
	err error
}

func (s *profileSink) Write(p []byte) (int, error) {
	if s.err != nil {
		return 0, s.err
	}
	n, err := s.w.Write(p)
	if n != len(p) && err == nil {
		err = io.ErrShortWrite
	}
	if err != nil {
		s.err = err
	}
	return n, err
}

// sameDestination reports whether two paths lead to the same file once the
// links of their directories are resolved.
func sameDestination(a, b string) bool {
	resolve := func(p string) string {
		abs, err := filepath.Abs(p)
		if err != nil {
			return p
		}
		if dir, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
			return filepath.Join(dir, filepath.Base(abs))
		}
		return abs
	}
	// Compared without case and in one Unicode normalization: on a
	// case-insensitive or normalization-insensitive volume two spellings are
	// one file, so they are refused as one (batch review rounds 8 and 9,
	// N10, N43).
	return strings.EqualFold(norm.NFC.String(resolve(a)), norm.NFC.String(resolve(b)))
}

// historyBaselineProblems checks the artifact policy's history baseline: it
// is an ancestor of HEAD, and every time the policy's history moved it
// forward, that version names an answered action request (ADR
// history-attribution-baseline, R3). Moving it back is always allowed.
func historyBaselineProblems(files pose.Files, root string, policy pose.ArtifactPolicy) []string {
	var problems []string
	ancestor := func(a, b string) bool {
		_, err := gitOutputBoundedIn(files, root, 4096, "merge-base", "--is-ancestor", a, b)
		return err == nil
	}
	if policy.HistoryBaseline != "" && !ancestor(policy.HistoryBaseline, "HEAD") {
		problems = append(problems, policy.HistoryBaseline+" is not an ancestor of HEAD")
	}
	rel := pose.InstanceRel(root, "policy/artifacts.json")
	raw, err := gitOutputBoundedIn(files, root, 4<<20, "log", "--reverse", "--format=%H", "--", rel)
	if err != nil {
		return append(problems, "the history of the artifact policy cannot be read")
	}
	type version struct{ baseline, approval, where string }
	versions := []version{}
	for _, sha := range strings.Fields(string(raw)) {
		body, err := gitOutputBoundedIn(files, root, 1<<20, "show", sha+":"+rel)
		if err != nil {
			continue
		}
		var doc pose.ArtifactPolicy
		if json.Unmarshal(body, &doc) == nil {
			versions = append(versions, version{doc.HistoryBaseline, doc.HistoryBaselineApproval, sha[:12]})
		}
	}
	versions = append(versions, version{policy.HistoryBaseline, policy.HistoryBaselineApproval, "the working tree"})
	store := pose.ProjectRead{Root: root, FS: files}
	for i := 1; i < len(versions); i++ {
		prev, cur := versions[i-1], versions[i]
		if prev.baseline == "" || cur.baseline == prev.baseline || cur.baseline == "" || !ancestor(prev.baseline, cur.baseline) {
			continue
		}
		// Moved forward: the version must name an answered action request.
		if cur.approval == "" {
			problems = append(problems, fmt.Sprintf("moved forward from %s to %s at %s without an answered action request", short(prev.baseline), short(cur.baseline), cur.where))
			continue
		}
		view, err := pose.ActionHistoryFor(store).LoadActionRequest(cur.approval)
		if err != nil || view.Answer == "" {
			problems = append(problems, fmt.Sprintf("moved forward at %s naming action request %s, which is not answered", cur.where, cur.approval))
		}
	}
	return problems
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// nestedDestination reports whether one path lies inside the other, once
// resolved as sameDestination resolves them.
func nestedDestination(a, b string) bool {
	clean := func(p string) string {
		abs, err := filepath.Abs(p)
		if err != nil {
			return norm.NFC.String(strings.ToLower(p))
		}
		return norm.NFC.String(strings.ToLower(abs))
	}
	x, y := clean(a), clean(b)
	sep := string(filepath.Separator)
	return strings.HasPrefix(y, x+sep) || strings.HasPrefix(x, y+sep)
}

// verdictRecordable reports whether a verification that began and ended at
// these clocks can record its verdict at ended: the clock did not go back
// during it, and no clock it pinned is later (batch round 19, N1001).
func verdictRecordable(began, ended time.Time, closure pose.ReadClosure) bool {
	return !ended.Before(began) && !ended.Before(closure.JudgedAt)
}

// checkSpecTrailers reads the commits since the last release tag (spec
// pose-spec-need-is-measured R4): one that touches a declared contract
// surface with no POSE-Spec line is a warning, listed; one carrying the
// trailer of a spec already done in its parent is an error from the rule's
// adoption on, and the earlier ones are counted in one warning.
func (checker *nativeChecker) checkSpecTrailers() {
	audit, err := pose.Changes(pose.ProjectRead{Root: checker.root, FS: checker.fsys()}).TrailerAudit()
	untrailed, closed, base := audit.Untrailed, audit.Closed, audit.Base
	if err != nil {
		checker.issue(cliout.StateWarning, checker.message("spec trailers: "+err.Error(), "trailers de spec: "+err.Error()))
		return
	}
	short := func(sha string) string {
		if len(sha) > 12 {
			return sha[:12]
		}
		return sha
	}
	for _, c := range untrailed {
		paths := strings.Join(c.Paths, ", ")
		checker.issue(cliout.StateWarning, checker.message(
			"spec trailers: commit "+short(c.Commit)+" ("+escapeFindingText(c.Subject)+") since "+base+" touches a contract surface with no POSE-Spec line: "+escapeFindingText(paths),
			"trailers de spec: o commit "+short(c.Commit)+" ("+escapeFindingText(c.Subject)+") desde "+base+" toca uma superfície de contrato sem linha POSE-Spec: "+escapeFindingText(paths)))
	}
	// An index commit that is not admissible is an error: POSE-Index takes
	// a commit out of every change set, so it may hold nothing but the index
	// (ADR 2026-12-15-an-index-commit-carries-pose-index-not-a-spec).
	for _, c := range audit.IndexInadmissible {
		checker.issue(cliout.StateError, checker.message(
			"spec trailers: commit "+short(c.Commit)+" ("+escapeFindingText(c.Subject)+") carries "+pose.IndexTrailerKey+" but is not an index commit: "+escapeFindingText(c.Reason),
			"trailers de spec: o commit "+short(c.Commit)+" ("+escapeFindingText(c.Subject)+") carrega "+pose.IndexTrailerKey+" mas não é um commit de índice: "+escapeFindingText(c.Reason)))
	}
	// Commits are counted once, however many closed trailers one carries
	// (batch round 29, N14).
	earlierCommits := map[string]bool{}
	for _, c := range closed {
		if !pose.AfterSpecTrailerRule(c.Date) {
			earlierCommits[c.Commit] = true
			continue
		}
		checker.issue(cliout.StateError, checker.message(
			"spec trailers: commit "+short(c.Commit)+" ("+escapeFindingText(c.Subject)+") carries the trailer of spec "+c.Spec+", already done before it; a closed spec takes no later commit",
			"trailers de spec: o commit "+short(c.Commit)+" ("+escapeFindingText(c.Subject)+") carrega o trailer da spec "+c.Spec+", já concluída antes dele; spec fechada não recebe commit posterior"))
	}
	if earlier := len(earlierCommits); earlier > 0 {
		n := strconv.Itoa(earlier)
		checker.issue(cliout.StateWarning, checker.message(
			"spec trailers: "+n+" commit(s) since "+base+" from before "+pose.SpecTrailerRuleAdoptedAt+" carry the trailer of a spec already done before them; they predate the rule",
			"trailers de spec: "+n+" commit(s) desde "+base+" anteriores a "+pose.SpecTrailerRuleAdoptedAt+" carregam o trailer de uma spec já concluída antes deles; são anteriores à regra"))
	}
}
