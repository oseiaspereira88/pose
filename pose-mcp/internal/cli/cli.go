// Package cli implements the native-only unified `pose` binary.
package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/core"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/version"
)

// Version mirrors the authoritative release version. The release pipeline
// stamps internal/version via -ldflags (spec pose-version-contract).
var Version = version.Version

// The engine package records the version in assessment bindings without
// importing internal/version (spec pose-engine-package-stays-mirrorable).
func init() {
	posemodel.EngineVersion = version.Version
	posemodel.EngineReleaseBase = version.ReleaseBase()
}

// Invocation supplies the directory and environment used by the dispatcher.
// It does not change the process directory or environment. Subcommands with
// native effects can still consult their process, so this is not a sandbox.
type Invocation struct {
	Dir     string
	Getenv  func(string) string
	Environ func() []string
	// Only the native entry point owns inherited registration descriptors.
	awaitRegistration func() bool
}

func processInvocation() Invocation {
	return Invocation{Dir: ".", Getenv: os.Getenv, Environ: os.Environ, awaitRegistration: awaitBatchChildGate}
}

// invocationIn is this process's invocation from another directory, without
// entering it.
func invocationIn(dir string) Invocation {
	inv := processInvocation()
	inv.Dir = dir
	return inv
}

// path places a file argument: one relative to the invocation's directory is
// read from there, and the process's own directory leaves it as written.
func (inv Invocation) path(p string) string {
	if p == "" || inv.Dir == "." || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(inv.Dir, p)
}

// A supplied environment cannot confer ownership of a process descriptor.
// Even an empty gate value means registration was required.
func (inv Invocation) registeredChild() bool {
	if inv.awaitRegistration != nil {
		return inv.awaitRegistration()
	}
	if inv.Getenv(batchChildGateEnv) != "" {
		return false
	}
	for _, pair := range inv.Environ() {
		if strings.HasPrefix(pair, batchChildGateEnv+"=") {
			return false
		}
	}
	return true
}

// Main keeps the conventional process entry point for embedded callers.
func Main(args []string, stdout, stderr io.Writer) int {
	return processInvocation().Main(args, stdout, stderr)
}

func (inv Invocation) Main(args []string, stdout, stderr io.Writer) int {
	if inv.Dir == "" || inv.Getenv == nil || inv.Environ == nil {
		writeContractLine(stderr, "pose: missing invocation directory or environment")
		return 2
	}
	if len(args) > 0 && args[0] == posemodel.ReviewShimArg {
		return posemodel.RunReviewShim(args[1:])
	}
	// A batch child starts its work only once its pass registered it
	// (batch round 32, N2).
	if !inv.registeredChild() {
		_, _ = io.WriteString(stderr, "pose: the review batch that started this command ended before registering it; nothing was done\n")
		return 1
	}
	// The caller accounts for usage. A limited child runs the same dispatcher
	// as an in-process hosted command and must never route back to its parent.
	if len(args) > 0 && hostedCommands[args[0]] && inv.Getenv("POSE_RUNTIME_CHILD") == "1" {
		return inv.mainCommandWithMemoHits(args, runtimeStream(stdout, inv.Getenv("POSE_CHILD_OUT_TTY") == "true"), runtimeStream(stderr, inv.Getenv("POSE_CHILD_ERR_TTY") == "true"), nil)
	}
	return inv.mainWithUsage(args, stdout, stderr)
}

func mainCommand(args []string, stdout, stderr io.Writer) int {
	return mainCommandWithMemoHits(args, stdout, stderr, nil)
}

func mainCommandWithMemoHits(args []string, stdout, stderr io.Writer, hits *atomic.Int64) int {
	return processInvocation().mainCommandWithMemoHits(args, stdout, stderr, hits)
}

func (inv Invocation) mainCommandWithMemoHits(args []string, stdout, stderr io.Writer, hits *atomic.Int64) int {
	locale := localeForValue(inv.Getenv("POSE_LOCALE"), stderr)
	cmd := "help"
	if len(args) > 0 {
		cmd = args[0]
		args = args[1:]
	}

	if cmd == "help" {
		return cmdHelp(stdout, args)
	}

	if hasHelpFlag(args) || cmd == "-h" || cmd == "--help" {
		if cmd == "-h" || cmd == "--help" {
			return cmdHelp(stdout, nil)
		}
		if dispatchCommandHelp(cmd, args, stdout, locale) {
			return 0
		}
		return cmdHelp(stdout, []string{cmd})
	}

	switch cmd {
	case "version", "--version", "-v":
		target := ""
		if len(args) > 0 {
			target = args[0]
		}
		return inv.cmdVersion(stdout, target)
	case "init":
		root, err := inv.projectRoot()
		if err != nil {
			writeContractLine(stderr, fmt.Sprintf("pose init: %v", err))
			return 1
		}
		return cmdInitCommand(root, args, stdout, stderr)
	case "context":
		root, err := inv.projectRoot()
		if err != nil {
			render(io.Discard, stderr).Failure("pose context: " + err.Error())
			return 1
		}
		return cmdProjectContext(root, args, stdout, stderr)
	case "new-spec":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose new-spec: %v\n", err)
			return 1
		}
		return cmdNewSpec(root, args, stdout, stderr)
	case "new-spec-qualified":
		root, err := inv.projectRoot()
		if err != nil {
			render(io.Discard, stderr).Failure("pose new-spec-qualified: " + err.Error())
			return 1
		}
		return cmdNewSpecQualified(root, args, stdout, stderr)
	case "new-roadmap":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose new-roadmap: %v\n", err)
			return 1
		}
		return cmdNewRoadmap(root, args, stdout, stderr)
	case "new-adr":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose new-adr: %v\n", err)
			return 1
		}
		return cmdNewADR(root, args, stdout, stderr)
	case "new-knowledge":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose new-knowledge: %v\n", err)
			return 1
		}
		return cmdNewKnowledge(root, args, stdout, stderr)
	case "migrate":
		root, err := inv.projectRoot()
		if err != nil {
			render(io.Discard, stderr).Failure("pose migrate: " + err.Error())
			return 1
		}
		return cmdMigrate(root, args, stdout, stderr)
	case "specs":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose specs: %v\n", err)
			return 1
		}
		return cmdSpecs(root, args, stdout, stderr)
	case "storage":
		root, err := projectRootAt(inv.Dir)
		if err != nil {
			render(stdout, stderr).Failure("pose storage: project root unavailable")
			return 1
		}
		return cmdStorage(root, args, stdout, stderr)
	case "path":
		root, err := inv.projectRoot()
		if err != nil {
			render(io.Discard, stderr).Failure("pose path: " + err.Error())
			return 1
		}
		return cmdPath(root, args, stdout, stderr)
	case "spec-format":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose spec-format: %v\n", err)
			return 1
		}
		return cmdSpecFormat(root, args, stdout, stderr)
	case "spec-transfer":
		root, err := inv.projectRoot()
		if err != nil {
			render(io.Discard, stderr).Failure("pose spec-transfer: " + err.Error())
			return 1
		}
		return cmdSpecTransfer(root, args, stdout, stderr)
	case "settings":
		root, err := inv.projectRoot()
		if err != nil {
			render(stdout, stderr).Failure("pose settings: " + err.Error())
			return 1
		}
		return cmdSettings(root, args, stdout, stderr)
	case "followups":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose followups: %v\n", err)
			return 1
		}
		return cmdFollowups(root, args, stdout, stderr)
	case "amend":
		return inv.cmdAmend(args, stdout, stderr)
	case "activity":
		root, err := inv.projectRoot()
		if err != nil {
			render(io.Discard, stderr).Failure("pose activity: " + err.Error())
			return 1
		}
		return cmdActivity(root, args, stdout, stderr)
	case "assess":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose assess: %v\n", err)
			return 1
		}
		return cmdAssess(root, args, stdout, stderr)
	case "state":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose state: %v\n", err)
			return 1
		}
		return cmdState(root, args, stdout, stderr)
	case "docs-init":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose docs-init: %v\n", err)
			return 1
		}
		return cmdDocsInit(root, args, stdout, stderr)
	case "docs-check":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose docs-check: %v\n", err)
			return 1
		}
		return cmdDocsCheck(root, args, stdout, stderr)
	case "docs-review":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose docs-review: %v\n", err)
			return 1
		}
		return cmdDocsReview(root, args, stdout, stderr)
	case "public-claims":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose public-claims: %v\n", err)
			return 1
		}
		return cmdPublicClaims(root, args, stdout, stderr)
	case "docs-sync":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose docs-sync: %v\n", err)
			return 1
		}
		return cmdDocsSync(root, args, stdout, stderr)
	case "report-limitation", "feedback":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose report-limitation: %v\n", err)
			return 1
		}
		return cmdReportLimitation(root, args, stdout, stderr)
	case "report":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose report: %v\n", err)
			return 1
		}
		return cmdReport(root, args, stdout, stderr)
	case "validate":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose validate: %v\n", err)
			return 1
		}
		return cmdValidate(root, args, stdout, stderr)
	case "check":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose check: %v\n", err)
			return 1
		}
		return cmdCheck(root, args, stdout, stderr)
	case "start":
		root, err := inv.projectRoot()
		if err != nil {
			render(stdout, stderr).Failure("pose start: " + err.Error())
			return 2
		}
		return cmdStart(root, args, stdout, stderr)
	case "setup":
		root, err := inv.projectRoot()
		if err != nil {
			render(stdout, stderr).Failure("pose setup: " + err.Error())
			return 2
		}
		return cmdSetup(root, args, stdout, stderr)
	case "issuer":
		root, err := inv.projectRoot()
		if err != nil {
			render(stdout, stderr).Failure("pose issuer: " + err.Error())
			return 2
		}
		return cmdIssuer(root, args, stdout, stderr)
	case "identity":
		root, err := inv.projectRoot()
		if err != nil {
			render(stdout, stderr).Failure("pose identity: " + err.Error())
			return 2
		}
		return cmdIdentity(root, args, stdout, stderr)
	case "adopt":
		root, err := inv.projectRoot()
		if err != nil {
			render(stdout, stderr).Failure("pose adopt: " + err.Error())
			return 2
		}
		return cmdAdopt(root, args, stdout, stderr)
	case "runtime":
		root, err := inv.projectRoot()
		if err != nil {
			render(stdout, stderr).Failure("pose runtime: " + err.Error())
			return 2
		}
		return cmdRuntime(root, args, stdout, stderr)
	case "delegate":
		root, err := inv.projectRoot()
		// The root a caller resolved and authorized wins over the one the
		// directory would yield (spec pose-delegation-mcp R6).
		if given := inv.Getenv(posemodel.DelegateRootEnv); given != "" {
			root, err = delegateGivenRoot(given)
		}
		if err != nil {
			render(stdout, stderr).Failure("pose delegate: " + err.Error())
			return 2
		}
		readDetachedCallerRoot()
		return inv.cmdDelegate(root, args, stdout, stderr)
	case "action":
		root, err := inv.projectRoot()
		if err != nil {
			render(stdout, stderr).Failure("pose action: " + err.Error())
			return 2
		}
		return cmdAction(root, args, stdout, stderr)
	case "review", "review-plan", "review-check", "closeout-check", "close", "continuous-closeout", "artifact-check", "artifact-backfill", "surface-check", "roadmap-check":
		root, err := inv.projectRoot()
		if err != nil {
			render(io.Discard, stderr).Failure("pose " + cmd + ": " + err.Error())
			return 1
		}
		switch cmd {
		case "review":
			return cmdReview(root, args, stdout, stderr)
		case "review-plan":
			return cmdReviewPlan(root, args, stdout, stderr)
		case "review-check":
			return cmdReviewCheckWithMemoHits(root, args, stdout, stderr, hits)
		case "closeout-check":
			return cmdCloseoutCheckWithMemoHits(root, args, stdout, stderr, hits)
		case "continuous-closeout":
			return cmdContinuousCloseout(root, args, stdout, stderr)
		case "artifact-check":
			return cmdArtifactCheck(root, args, stdout, stderr)
		case "artifact-backfill":
			return cmdArtifactBackfill(root, args, stdout, stderr)
		case "surface-check":
			return cmdSurfaceCheck(root, args, stdout, stderr)
		case "roadmap-check":
			return cmdRoadmapCheckWithMemoHits(root, args, stdout, stderr, hits)
		default:
			return cmdClose(root, args, stdout, stderr)
		}
	case "update":
		// The update of the binary comes before the layout guard (see
		// cmdUpdate).
		root, err := projectRootAt(inv.Dir)
		if err != nil {
			fmt.Fprintf(stderr, "pose %s: %v\n", cmd, err)
			return 1
		}
		return cmdUpdate(root, args, stdout, stderr)
	case "index", "knowledge-check", "knowledge-housekeeping", "knowledge-usage", "knowledge-suggest", "reports-housekeeping", "recurrence-check", "recurrence-effect", "hooks", "suggest", "commit", "publish", "fixes", "next", "estimate", "stats", "insights", "usage", "stacks", "skills-check", "record-deployment", "record-incident", "dora-metrics", "adoption-metrics", "events-housekeeping", "semantic-suggest", "suggest-feedback", "portfolio-projection", "reconcile-evidence":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose %s: %v\n", cmd, err)
			return 1
		}
		switch cmd {
		case "index":
			return cmdIndex(root, args, stdout, stderr)
		case "knowledge-check":
			return cmdKnowledgeCheck(root, args, stdout, stderr)
		case "knowledge-housekeeping":
			return cmdKnowledgeHousekeeping(root, args, stdout, stderr)
		case "knowledge-usage":
			return cmdKnowledgeUsage(root, stdout, stderr)
		case "knowledge-suggest":
			return cmdKnowledgeSuggest(root, args, stdout, stderr)
		case "reports-housekeeping":
			return cmdReportsHousekeeping(root, args, stdout, stderr)
		case "recurrence-check":
			return cmdRecurrenceCheck(root, args, stdout, stderr)
		case "recurrence-effect":
			return cmdRecurrenceEffect(root, args, stdout, stderr)
		case "skills-check":
			return cmdSkillsCheck(root, args, stdout, stderr)
		case "stacks":
			return cmdStacks(root, args, stdout, stderr)
		case "hooks":
			return cmdHooks(root, args, stdout, stderr)
		case "suggest":
			return cmdSuggest(root, args, stdout, stderr)
		case "commit":
			return inv.cmdCommit(root, args, stdout, stderr)
		case "publish":
			return cmdPublish(root, args, stdout, stderr)
		case "fixes":
			return inv.cmdFixes(root, args, stdout, stderr)
		case "usage":
			return cmdUsage(root, args, stdout, stderr)
		case "record-deployment":
			return cmdRecordDeployment(root, args, stdout, stderr)
		case "record-incident":
			return cmdRecordIncident(root, args, stdout, stderr)
		case "dora-metrics":
			return cmdDORAMetrics(root, args, stdout, stderr)
		case "adoption-metrics":
			return cmdAdoptionMetrics(root, args, stdout, stderr)
		case "events-housekeeping":
			return cmdEventsHousekeeping(root, args, stdout, stderr)
		case "semantic-suggest":
			return cmdSemanticSuggest(root, args, stdout, stderr)
		case "suggest-feedback":
			return cmdSuggestFeedback(root, args, stdout, stderr)
		case "next":
			return cmdNextWork(root, args, stdout, stderr)
		case "estimate":
			return cmdEstimate(root, args, stdout, stderr)
		case "portfolio-projection":
			return cmdPortfolioProjection(root, args, stdout, stderr)
		case "reconcile-evidence":
			return cmdReconcileEvidence(root, args, stdout, stderr)
		default:
			return cmdStats(root, args, stdout, stderr)
		}
	case "changelog-fill":
		root, err := inv.projectRoot()
		if err != nil {
			render(stdout, stderr).Failure("pose changelog-fill: " + err.Error())
			return 1
		}
		return cmdChangelogFill(root, args, stdout, stderr)
	case "release-notes":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose release-notes: %v\n", err)
			return 1
		}
		return cmdReleaseNotes(root, args, stdout, stderr)
	case "release":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose release: %v\n", err)
			return 1
		}
		return cmdRelease(root, args, stdout, stderr)
	case "release-package-manifests":
		return cmdReleasePackageManifests(args, stdout, stderr)
	case "install":
		return cmdInstall(args, stdout, stderr)
	case "doctor":
		return (doctorInvocation{inv, commitGraphHistoryThreshold}).cmdDoctor(args, stdout, stderr)
	case "cleanup":
		return inv.cmdCleanup(args, stdout, stderr)
	case "import":
		defer inv.emitTelemetry("import")
		return inv.cmdImport(args, stdout, stderr)
	case "extension":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose extension: %v\n", err)
			return 1
		}
		return cmdExtension(root, args, stdout, stderr)
	case "contribute":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintf(stderr, "pose contribute: %v\n", err)
			return 1
		}
		return cmdContribute(root, args, stdout, stderr)
	case "trace-replay":
		root, err := inv.projectRoot()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return cmdTraceReplay(root, args, stdout, stderr)
	case "lint-spec":
		defer inv.emitTelemetry("lint-spec")
		return inv.cmdLintSpec(args, stdout, stderr)
	case "history-check":
		defer inv.emitTelemetry("history-check")
		return inv.cmdHistoryCheck(args, stdout, stderr)
	case "telemetry":
		return inv.cmdTelemetry(args, stdout, stderr)
	case "serve-mcp":
		// Blocking; wiring lives in internal/bootstrap.
		runServeMCP(args)
		return 0
	}

	// It used to print the whole argv as if it were the command's name, and
	// offered nothing when the input was a typo (spec
	// pose-cli-output-rendering-system R11).
	cliout.Resolve(stdout, stderr, cliout.ColorAuto, inv.Getenv).UnknownToken(cliText(locale, "command", "comando"), cmd, knownCommandNames())
	fmt.Fprintln(stderr, cliText(locale, "Run 'pose help' to see available commands.", "Execute 'pose help' para ver os comandos disponíveis."))
	return 2
}

// projectRoot resolves the git toplevel, falling back to the current directory.
func (inv Invocation) projectRoot() (string, error) {
	root, err := projectRootAt(inv.Dir)
	if err != nil {
		return "", err
	}
	// A layout this engine does not know is refused before any path inside
	// it is read (spec pose-instance-path-resolver R3).
	if err := posemodel.CheckInstanceLayoutVersion(root); err != nil {
		return "", err
	}
	return root, nil
}

// projectRootAt resolves the git top-level starting from dir, falling back
// to dir's own absolute path when dir isn't inside a git work tree (spec
// pose-instance-engine-version-tracking R2) — the same fallback shape
// projectRoot already had for ".".
func projectRootAt(dir string) (string, error) {
	out, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(dir, "rev-parse", "--show-toplevel"))
	if err == nil {
		return strings.TrimSpace(string(out)), nil
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return abs, nil
}

// cmdVersion prints the binary version and, when an instance is resolvable
// (target, or the current directory when target is ""), its schema and —
// when recorded — the engine version that last delivered its machinery
// (spec pose-instance-engine-version-tracking).
func cmdVersion(w io.Writer, target string) int { return processInvocation().cmdVersion(w, target) }

func (inv Invocation) cmdVersion(w io.Writer, target string) int {
	fmt.Fprintf(w, "pose %s\n", Version)
	dir := inv.Dir
	if target != "" {
		dir = target
		if inv.Dir != "." && !filepath.IsAbs(target) {
			dir = filepath.Join(inv.Dir, target)
		}
	}
	if root, err := projectRootAt(dir); err == nil {
		// A layout this engine does not know is refused before any file of
		// the instance is read (batch round 14 of
		// pose-instance-path-resolver, version-bypasses-layout-guard).
		if err := posemodel.CheckInstanceLayoutVersion(root); err != nil {
			render(io.Discard, w).Failure("instance: " + err.Error())
			return 1
		}
		sv := posemodel.InstancePath(root, "schema-version")
		if b, err := os.ReadFile(sv); err == nil {
			fmt.Fprintf(w, "schema: %s\n", strings.TrimSpace(string(b)))
		} else if _, err := os.Stat(filepath.Join(root, ".pose")); err == nil {
			fmt.Fprintf(w, "schema: unversioned (run 'pose update')\n")
		}
		if ev := instanceEngineVersion(root); ev != "" {
			fmt.Fprintf(w, "instance last updated by: pose %s\n", ev)
		}
	}
	return 0
}

const helpTextEN = `POSE - Project Operating Standard for Engineering

Usage: pose <command> [options]

Native binary:
  version                             Binary and instance schema versions
  init                                Ensure the minimum POSE repository structure
  serve-mcp [--stdio]                 Start the POSE MCP server (POSE_* environment)
  doctor [--json]                     Diagnose installation and instance health
  cleanup [--json] [--apply]          List, and with --apply remove, what the engine left under TMPDIR
  report-limitation --title "..."     Report an engine limitation, bug or proposal
                                      [--kind limitation|bug|suggestion] [--submit]
  install <dir> [--locale tag] [...]  Install embedded POSE without cloning
  import <spec-kit|openspec> <path>   Import external specs [--dry-run]
  telemetry <enable|disable|status>   Anonymous opt-in telemetry
  setup [--json] [--no-input]         See what is in force, what is new and what is missing
  context [--project-id <id>] [--task <ref>]  Resolve the selected project and qualified task context
  identity <add|list|remove> [...]    Register the SSH keys a principal proves its answers with
  issuer <init|pin|list|...>          Create and pin native issuers that sign review attestations
  adopt <capability> | --list         Turn a governed capability on or off in this instance
  migrate <layout|evidence> --dry-run Preview layout or evidence relocation
  migrate v7 --dry-run [--json]       Dry-run the legacy inventory a future major would convert

Scaffolds:
  new-spec <slug>                     Create a feature spec scaffold
  new-spec-qualified <slug>           Create via a qualified authority and fresh context
  new-roadmap <slug>                  Create a governed roadmap
  new-adr "<title>"                   Create an ADR
  new-knowledge <type> <slug>         Create a handoff, note, or decision log
  spec-transfer <preview|apply|resume|status> Transfer specification authority across projects
  specs [--visibility <view>]         List active specs, use all or historical for history
  spec-format <migrate|status>        Inspect and migrate specs to the chronological layout
  storage <status|analyze|retention>   Measure local and versioned storage without writing
  path <.pose/ path>... [--absolute]  Print where the instance's layout keeps each path
  next <queue> [--claim --agent id]   Select or reserve work
  estimate [project|roadmap:slug]     Estimate delivery from project history
  trace-replay <slug> --commit <rev>  Replay mutation witnesses at a trusted revision
  start spec:<slug> [--apply]         Preview or apply the atomic start of a draft spec

Deterministic gates:
  check | validate | knowledge-check | recurrence-check | lint-spec |
  followups | settings | amend | history-check | skills-check | review-check | closeout-check |
  artifact-check | surface-check | roadmap-check | public-claims | docs-check

Documentation governance:
  docs-init | docs-review | docs-sync Seed, review and export the docs contract of a project

Governed closeout:
  review-plan <scope> [--explain]     Resolve component-aware criteria and tools
  review bundle <scope> [--seal]      Prepare or seal an immutable review subject
  review attest <bundle-id> [...]     Record/import a separate attestation
  review verify <scope|bundle-id>     Verify freshness and closeout readiness
  review record <scope> [...]         Compatibility entrypoint
  action <open|list|show|resolve|...> Open, read and resolve material requests to a person or system
  delegate review <scope> [--agent]   Run a delegated review; also adjudicate, smoke, ls, resume, cancel, agents
  runtime <serve|start|attach|status|stop|restart|run>   Optional per-worktree runtime (opt-in); run hosts the checks in it; commands run standalone without it
  close <scope>                         Apply a review-gated lifecycle transition
  continuous-closeout <action>          Persist and project a terminal scope
  artifact-backfill --from-git          Propose explicit historical provenance

Release lifecycle:
  release <plan|prepare|check|notes|record|status|open-next|backfill|withdraw>
  changelog-fill [--apply]              Write the changelog fragments done specs owe
  release-notes --version vX.Y.Z        Compatibility alias for immutable notes
  release-package-manifests --version X.Y.Z --checksums <file> --out <dir>
                                        Package-manager manifests of a release

Project state:
  state [init|refresh|diff]           Native project-state artifact (bare = validate)

Discovery and metrics:
  suggest | stats | insights | usage | recurrence-effect | stacks
  record-deployment | record-incident | dora-metrics | adoption-metrics
  semantic-suggest | suggest-feedback | portfolio-projection | reconcile-evidence
  activity ls [--spec <slug>] [--since <instant>]  List the local activity journal
  assess <discover|integrate|tech-debt|design>  Bounded local assessments of modules and contracts

Extensions:
  extension install <dir> [--target <dir>] [--dry-run] [--yes] [--force] [--allow-unsigned]
  extension list [--json] | extension remove <id> [...] | extension verify <dir>

Contributions:
  contribute <enable|disable|status|stage|list|submit|mark-submitted|dismiss> [--target <dir>] [--json]

Commits and publication:
  commit --spec <slug> -m <message> <path>...  Commit paths under a spec, trailer block contiguous
  publish [--spec <slug>]             Validate, index, check and push; stops at the first failing step
  fixes start|commit|publish          Correct in a lane of its own while a batch runs

Artifacts and maintenance:
  index | report | update [--dry-run] | knowledge-housekeeping |
  knowledge-usage | knowledge-suggest | reports-housekeeping | events-housekeeping | hooks

All commands execute in the Go binary without Bash or Python fallbacks.
`

const helpTextPtBR = `POSE - Project Operating Standard for Engineering

Uso: pose <comando> [opções]

Nativos (binário):
  version                             Versão do binário + schema da instância
  init                                Garante a estrutura mínima do POSE no repo
  serve-mcp [--stdio]                 Sobe o servidor MCP do POSE (env POSE_*)
  doctor [--json]                     Diagnóstico da instalação/instância
  cleanup [--json] [--apply]          Lista e, com --apply, remove o que o motor deixou no TMPDIR
  report-limitation --title "..."     Relata limitação, bug ou sugestão do engine
                                      [--kind limitation|bug|suggestion] [--submit]
  install <dir> [--locale tag] [...]  Instala o POSE embutido num repo (sem clone)
  import <spec-kit|openspec> <path>   Importa specs externas [--dry-run]
  telemetry <enable|disable|status>   Telemetria anônima OPT-IN (nada é enviado sem opt-in E POSE_TELEMETRY_URL)
  setup [--json] [--no-input]         Veja o que está em vigor, o que é novo e o que falta
  context [--project-id <id>] [--task <ref>]  Resolve o projeto selecionado e o contexto qualificado da tarefa
  identity <add|list|remove> [...]    Registra as chaves SSH com que um principal prova suas respostas
  issuer <init|pin|list|...>          Cria e fixa issuers nativos que assinam atestações de review
  adopt <capacidade> | --list         Liga ou desliga uma capacidade governada nesta instância
  migrate <layout|evidence> --dry-run Prévia do layout ou da realocação de evidências
  migrate v7 --dry-run [--json]       Simula o inventário legado que um major futuro converteria

Scaffold:
  new-spec <slug>                     Cria scaffold de spec por feature
  new-spec-qualified <slug>           Cria pela autoridade qualificada com contexto atual
  new-roadmap <slug>                  Cria roadmap governado em .pose/roadmaps/
  new-adr "<título>"                  Cria ADR com template padrão
  new-knowledge <type> <slug>         Cria handoff/note/decision-log
  spec-transfer <preview|apply|resume|status> Transfere autoridade de spec entre projetos
  specs [--visibility <visão>]        Lista specs ativas, use all ou historical para o histórico
  spec-format <migrate|status>        Inspeciona e migra specs para o layout cronológico
  storage <status|analyze|retention>   Mede o acervo local e versionado sem gravar
  path <caminho de .pose/>... [--absolute] Mostra onde o layout da instância guarda cada caminho
  next <fila> [--claim --agent id]    Seleciona ou reserva trabalho
  estimate [project|roadmap:slug]     Estima a entrega pelo histórico do projeto
  trace-replay <slug> --commit <rev>  Repete mutações em uma revisão confiável
  start spec:<slug> [--apply]         Pré-visualiza ou aplica o início atômico de uma spec em rascunho

Gates determinísticos:
  check | validate | knowledge-check | recurrence-check | lint-spec |
  followups | settings | amend | history-check | skills-check | review-check | closeout-check |
  artifact-check | surface-check | roadmap-check | public-claims | docs-check

Governança de documentação:
  docs-init | docs-review | docs-sync Semeia, revisa e exporta o contrato de docs de um projeto

Fechamento governado:
  review-plan <escopo> [--explain]     Resolve critérios e ferramentas por componente
  review bundle <escopo> [--seal]      Prepara ou sela o sujeito imutável do review
  review attest <bundle-id> [...]      Registra/importa atestação separada
  review verify <escopo|bundle-id>     Verifica atualidade e prontidão para fechamento
  review record <escopo> [...]         Entrada de compatibilidade
  action <open|list|show|resolve|...>  Abre, lê e resolve pedidos materiais a uma pessoa ou sistema
  delegate review <escopo> [--agent]   Roda um review delegado; também adjudicate, smoke, ls, resume, cancel, agents
  runtime <serve|start|attach|status|stop|restart|run>   Runtime opcional por worktree (opt-in); run hospeda os checks nele; sem ele os comandos rodam standalone
  close <escopo>                        Aplica transição de ciclo de vida governada
  continuous-closeout <ação>            Persiste e projeta um escopo terminal
  artifact-backfill --from-git          Propõe proveniência histórica explícita

Ciclo de release:
  release <plan|prepare|check|notes|record|status|open-next|backfill|withdraw>
  changelog-fill [--apply]              Grava os fragmentos de changelog que specs done devem
  release-notes --version vX.Y.Z        Alias para notas imutáveis
  release-package-manifests --version X.Y.Z --checksums <arquivo> --out <dir>
                                        Manifestos de gerenciadores de pacote de uma release

Estado do projeto:
  state [init|refresh|diff]           Artefato nativo de project-state (sem subcomando = validar)

Descoberta e métricas:
  suggest | stats | insights | usage | recurrence-effect | stacks
  record-deployment | record-incident | dora-metrics | adoption-metrics
  semantic-suggest | suggest-feedback | portfolio-projection | reconcile-evidence
  activity ls [--spec <slug>] [--since <instante>]  Lista o diário local de atividade
  assess <discover|integrate|tech-debt|design>  Avaliações locais limitadas de módulos e contratos

Extensões:
  extension install <dir> [--target <dir>] [--dry-run] [--yes] [--force] [--allow-unsigned]
  extension list [--json] | extension remove <id> [...] | extension verify <dir>

Contribuições:
  contribute <enable|disable|status|stage|list|submit|mark-submitted|dismiss> [--target <dir>] [--json]

Geração de artefatos:
  index | report

Commits e publicação:
  commit --spec <slug> -m <mensagem> <caminho>...  Comita caminhos sob uma spec, bloco de trailers contíguo
  publish [--spec <slug>]             Valida, indexa, verifica e envia; para no primeiro passo que falha
  fixes start|commit|publish          Corrige numa faixa própria enquanto um lote roda

Manutenção:
  update [--dry-run] | knowledge-housekeeping | knowledge-usage |
  knowledge-suggest | reports-housekeeping | events-housekeeping | hooks

Todos os comandos executam no binário Go, sem fallbacks Bash ou Python.
'pose help' completo por comando: consulte o POSE.md da instância.
`
