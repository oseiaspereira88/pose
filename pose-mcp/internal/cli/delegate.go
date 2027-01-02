package cli

// pose delegate: the one surface for delegated executions (spec
// pose-delegation-surface; ADR 2026-10-26-delegation-is-a-first-class-execution-surface).
//
// pose review governs the subject (bundle, brief, attestation, verify);
// pose delegate governs executions: who runs, with which access, and what
// happened. review, adjudicate and smoke run through the delivered dispatch
// path; the lifecycle commands read the same run records.
//
// Every subcommand takes the common flags with one meaning (R2): where a
// command starts a run they set it (--agent, --access, --label, --lead);
// where it names or lists runs they select them, and a run that does not
// match is not the one named; --dry-run changes nothing anywhere.

import (
	"github.com/harne8/pose-mcp/internal/core"

	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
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
	"time"

	"github.com/harne8/pose-mcp/internal/delegation"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

const delegateUsageText = "pose delegate <review|adjudicate|smoke|task|ls|watch|wait|resume|handoff|cancel|agents> [args] [--agent auto|<name>] [--access read|sandboxed|write|full] [--label <name>] [--lead <vendor>] [--dry-run] [--json]"

// Versioned JSON documents of pose delegate (R10).
const (
	delegateRunSchema    = "pose.delegate.run/v1"
	delegatePlanSchema   = "pose.delegate.plan/v1"
	delegateListSchema   = "pose.delegate.ls/v1"
	delegateCancelSchema = "pose.delegate.cancel/v1"
	delegateAgentsSchema = "pose.delegate.agents/v1"
	delegateErrorSchema  = "pose.delegate.error/v1"
)

// Subcommands named by the ADR whose behaviour a later spec delivers.
var delegatePlanned = map[string]string{}

var (
	delegateLabelRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
)

// commonDelegateFlags are taken by every subcommand.
var commonDelegateFlags = []string{"--agent", "--access", "--label", "--lead", "--dry-run", "--json"}

// tr picks the message for the session's locale.
func tr(english, portuguese string) string { return cliText(cliLocaleValue(), english, portuguese) }

type delegateFlags struct {
	// dir is where the caller stands: a detached run starts there.
	dir                                          string
	reviewClaim                                  string
	agent, access, label, lead, reason, noteFile string
	group                                        string
	// independence is the --independence opt-in (spec
	// pose-reviewer-independence-levels R2).
	independence                          string
	request                               string
	to, cd, effort, promptFile, session   string
	addDirs                               []string
	noNetwork, record, confirmAbandoned   bool
	dryRun, jsonOut, active, wait, detach bool
	verbose, noFollow                     bool
	batchHead                             bool
	// batchCommit is the batch head a group pinned for all its members.
	batchCommit               string
	lines                     int
	waitMax, timeout, refresh time.Duration
	positional                []string
}

// placeDelegateFiles reads the file and directory arguments from where the
// caller stands; a task without --cd runs there.
func (inv Invocation) placeDelegateFiles(f *delegateFlags) {
	f.dir = inv.Dir
	f.noteFile, f.cd = inv.path(f.noteFile), inv.path(f.cd)
	if f.promptFile != "-" {
		f.promptFile = inv.path(f.promptFile)
	}
	if f.cd == "" && inv.Dir != "." {
		f.cd = inv.Dir
	}
	for i := range f.addDirs {
		f.addDirs[i] = inv.path(f.addDirs[i])
	}
}

// parseDelegateFlags reads the common flags and the extra ones a subcommand
// takes; problem is a message for the person, in their locale.
func parseDelegateFlags(args []string, extra ...string) (delegateFlags, string) {
	f := delegateFlags{waitMax: 24 * time.Hour}
	permit := map[string]bool{}
	for _, name := range append(append([]string(nil), commonDelegateFlags...), extra...) {
		permit[name] = true
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, inline, hasInline := strings.Cut(arg, "=")
		// A lone - names stdin (spec pose-delegation-task R1).
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			f.positional = append(f.positional, arg)
			continue
		}
		if !permit[name] {
			return f, tr("unknown or inapplicable flag "+name, "flag desconhecida ou inaplicável "+name)
		}
		switch name {
		case "--dry-run", "--json", "--active", "--detach", "-v", "--no-follow", "--no-network", "--record", "--confirm-abandoned", "--batch-head":
			if hasInline {
				return f, tr(name+" takes no value", name+" não recebe valor")
			}
			switch name {
			case "--dry-run":
				f.dryRun = true
			case "--json":
				f.jsonOut = true
			case "--detach":
				f.detach = true
			case "--batch-head":
				f.batchHead = true
			case "-v":
				f.verbose = true
			case "--no-network":
				f.noNetwork = true
			case "--record":
				f.record = true
			case "--confirm-abandoned":
				f.confirmAbandoned = true
			case "--no-follow":
				f.noFollow = true
			default:
				f.active = true
			}
		case "--wait-until-reset":
			f.wait = true
			if hasInline {
				d, err := time.ParseDuration(inline)
				if err != nil || d <= 0 || d > 24*time.Hour {
					return f, tr("--wait-until-reset takes a duration up to 24h", "--wait-until-reset recebe uma duração de até 24h")
				}
				f.waitMax = d
			}
		default:
			value := inline
			if !hasInline {
				// --prompt - reads stdin (spec pose-delegation-task R8).
				if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") && !(name == "--prompt" && args[i+1] == "-") {
					return f, tr(name+" needs a value", name+" precisa de um valor")
				}
				value = args[i+1]
				i++
			}
			switch name {
			case "--agent":
				f.agent = value
			case "--independence":
				if !posemodel.ValidReviewerLevel(value) {
					return f, tr("--independence takes vendor, model or session", "--independence recebe vendor, model ou session")
				}
				f.independence = value
			case "--access":
				if !containsString([]string{posemodel.DelegationAccessRead, posemodel.DelegationAccessSandboxed, posemodel.DelegationAccessWrite, posemodel.DelegationAccessFull}, value) {
					return f, tr("--access takes read, sandboxed, write or full", "--access recebe read, sandboxed, write ou full")
				}
				f.access = value
			case "--label":
				if !delegateLabelRE.MatchString(value) {
					return f, tr("--label takes letters, digits, '.', '_' and '-' (64 at most)", "--label aceita letras, dígitos, '.', '_' e '-' (no máximo 64)")
				}
				f.label = value
			case "--lead":
				vendor, model, err := delegation.ParseLead(value)
				if err != nil {
					return f, tr("--lead takes <vendor>[/<model>], such as openai or anthropic/claude-opus-5-5", "--lead recebe <vendor>[/<modelo>], como openai ou anthropic/claude-opus-5-5")
				}
				f.lead = vendor
				if model != "" {
					f.lead += "/" + model
				}
			case "--queue-claim":
				if value == "" || f.reviewClaim != "" {
					return f, "expected one queue claim"
				}
				f.reviewClaim = value
			case "--reason":
				f.reason = value
			case "--session":
				f.session = value
			case "--request":
				f.request = value
			case "--lines":
				n, err := strconv.Atoi(value)
				if err != nil || n < 1 || n > 1000 {
					return f, tr("--lines takes a number from 1 to 1000", "--lines recebe um número de 1 a 1000")
				}
				f.lines = n
			case "--refresh":
				d, err := time.ParseDuration(value)
				if err != nil || d < 0 || d > time.Hour {
					return f, tr("--refresh takes a duration from 0 to 1h (0 turns the preview's refresh off)", "--refresh recebe uma duração de 0 a 1h (0 desliga a atualização do preview)")
				}
				f.refresh = d
			case "--timeout":
				d, err := time.ParseDuration(value)
				if err != nil || d <= 0 {
					return f, tr("--timeout takes a positive duration", "--timeout recebe uma duração positiva")
				}
				f.timeout = d
			case "--to":
				f.to = value
			case "--cd":
				f.cd = value
			case "--add-dir":
				f.addDirs = append(f.addDirs, value)
			case "--effort":
				f.effort = value
			case "--prompt":
				f.promptFile = value
			case "--note-file":
				f.noteFile = value
			case "--group":
				if err := posemodel.ValidateReviewGroupName(value); err != nil {
					return f, tr("--group takes a slug: lowercase letters, digits, '.', '_' and '-' (64 at most)", "--group recebe um slug: letras minúsculas, dígitos, '.', '_' e '-' (no máximo 64)")
				}
				f.group = value
			}
		}
	}
	return f, ""
}

func (inv Invocation) cmdDelegate(root string, args []string, stdout, stderr io.Writer) int {
	if log := ownedSupervisorLog(stdout, stderr); log != nil {
		defer log.finish()
		stdout, stderr = log, log
	} else if delegateSupervised() {
		// Never fall back to the raw inherited descriptors after a failed
		// ownership check. Attempt reporting uses a separate handback.
		stdout, stderr = io.Discard, io.Discard
	}
	if len(args) == 0 {
		dispatchCommandHelp("delegate", nil, stdout, cliLocaleValue())
		return 0
	}
	sub, rest := args[0], args[1:]
	if spec, planned := delegatePlanned[sub]; planned {
		return delegateUsage(stdout, stderr, rest, sub, tr("not available yet; it is delivered by spec "+spec, "ainda não está disponível; é entregue pela spec "+spec))
	}
	switch sub {
	case posemodel.DelegationPurposeReview, posemodel.DelegationPurposeAdjudicate, posemodel.DelegationPurposeSmoke:
		return inv.cmdDelegatePurpose(root, sub, rest, stdout, stderr)
	case posemodel.DelegationPurposeTask:
		return inv.cmdDelegateTask(root, rest, stdout, stderr)
	case "ls":
		return cmdDelegateLs(root, rest, stdout, stderr)
	case "resume":
		return inv.cmdDelegateResume(root, rest, stdout, stderr)
	case "cancel":
		return cmdDelegateCancel(root, rest, stdout, stderr)
	case "agents":
		return cmdDelegateAgents(root, rest, stdout, stderr)
	case "wait":
		return cmdDelegateWait(root, rest, stdout, stderr)
	case "watch":
		return cmdDelegateWatch(root, rest, stdout, stderr)
	case "handoff":
		return inv.cmdDelegateHandoff(root, rest, stdout, stderr)
	}
	return delegateUsage(stdout, stderr, rest, sub, tr("unknown subcommand", "subcomando desconhecido")+"\n"+tr("Usage: ", "Uso: ")+delegateUsageText)
}

// delegateUsage reports a usage error: exit 2, as text, or as the error
// document when the caller asked for --json (R10).
func delegateUsage(stdout, stderr io.Writer, args []string, command, msg string) int {
	for _, arg := range args {
		if arg == "--json" {
			writeDelegateJSON(stdout, map[string]any{"schema": delegateErrorSchema, "command": command, "error": msg, "usage": true})
			return 2
		}
	}
	handBackRefusal(map[string]any{"schema": delegateErrorSchema, "command": command, "error": msg, "usage": true}, 2)
	return usageError(stderr, "pose delegate "+command+": "+msg)
}

func writeDelegateJSON(stdout io.Writer, doc any) {
	// Every error document a detached run writes is handed back (B03); a
	// caller that knows its exit code hands it back first.
	if m, ok := doc.(map[string]any); ok && m["schema"] == delegateErrorSchema {
		code := 1
		if m["usage"] == true {
			code = 2
		}
		handBackRefusal(m, code)
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(doc)
}

// delegateFail reports a failure as text or as the error document.
func delegateFail(stdout, stderr io.Writer, jsonOut bool, command string, code int, err error) int {
	msg := strings.TrimPrefix(err.Error(), "pose: ")
	doc := map[string]any{"schema": delegateErrorSchema, "command": command, "error": msg}
	// The reason code of a refusal is the same over MCP (spec
	// pose-delegation-mcp R5).
	if code := posemodel.DelegationReasonCode(err); code != "" {
		doc["reason_code"] = code
	}
	var ambiguous *posemodel.ErrDelegationRefAmbiguous
	if errors.As(err, &ambiguous) {
		doc["candidates"] = ambiguous.Candidates
	}
	handBackRefusal(doc, code)
	if jsonOut {
		writeDelegateJSON(stdout, doc)
		return code
	}
	if code == 2 {
		return usageError(stderr, "pose delegate "+command+": "+msg)
	}
	render(stdout, stderr).Failure("pose delegate " + command + ": " + msg)
	return code
}

// refError renders a reference error in the person's locale.
func refError(err error) error {
	var ambiguous *posemodel.ErrDelegationRefAmbiguous
	if errors.As(err, &ambiguous) {
		return localizedRefError{err: ambiguous, msg: tr(err.Error(), "a referência nomeia mais de um run delegado: "+strings.Join(ambiguous.Candidates, ", "))}
	}
	var unknown *posemodel.ErrDelegationRefUnknown
	if errors.As(err, &unknown) {
		return errors.New(tr(err.Error(), "nenhum run delegado corresponde à referência (um id de run, um id de tentativa, um label ou um prefixo de sessão de seis caracteres ou mais)"))
	}
	return err
}

// localizedRefError words a reference error in the person's locale and keeps
// the engine's error, so the error document still carries its candidates.
type localizedRefError struct {
	err error
	msg string
}

func (e localizedRefError) Error() string { return e.msg }
func (e localizedRefError) Unwrap() error { return e.err }

// mismatch names the first selecting flag an attempt does not match.
func (f delegateFlags) mismatch(a posemodel.DelegationAttempt) string {
	filter := delegation.Selection{Agent: f.agent, Access: f.access, Label: f.label, Lead: f.lead}
	return filter.Mismatch(delegation.Selection{Agent: a.Agent, Access: a.Access, Label: a.Label, Lead: a.Lead})
}

// namedAttempt resolves the one reference a lifecycle command takes: the
// positional reference, or --label when there is none; the other common
// flags then select, and a run that does not match is refused.
func namedAttempt(attempts []posemodel.DelegationAttempt, f delegateFlags) (posemodel.DelegationAttempt, int, error) {
	ref := ""
	switch len(f.positional) {
	case 0:
		ref = f.label
	case 1:
		ref = f.positional[0]
	default:
		return posemodel.DelegationAttempt{}, 2, errors.New(tr("one run reference at most", "no máximo uma referência de run"))
	}
	if ref == "" {
		return posemodel.DelegationAttempt{}, 2, errors.New(tr("name a run (a run id, an attempt id, a label or a session prefix)", "nomeie um run (id de run, id de tentativa, label ou prefixo de sessão)"))
	}
	attempt, err := delegation.ResolveDelegationRef(attempts, ref)
	if err != nil {
		return attempt, 2, refError(err)
	}
	if flag := f.mismatch(attempt); flag != "" {
		return attempt, 2, errors.New(tr("attempt "+attempt.AttemptID+" does not match "+flag, "a tentativa "+attempt.AttemptID+" não corresponde a "+flag))
	}
	return attempt, 0, nil
}

// routeDelegateAgent applies --agent (spec pose-delegation-routing R5–R9): a
// name is taken as given and the run still records the independence it
// achieves; auto (or no flag) routes among the agents that can run the
// purpose. The returned warnings go to stderr.
func routeDelegateAgent(ctx context.Context, store posemodel.ProjectRead, kind, ref, notes string, f delegateFlags, now time.Time) (string, *posemodel.DelegationRoutingRecord, string, int, error) {
	if err := ctx.Err(); err != nil {
		return "", nil, "", 130, err
	}
	// A --independence weaker than the project's default is a usage error,
	// refused before availability is read: never a missing agent that
	// opens a maintainer request (batch round 30, N706).
	if f.independence != "" {
		if def, err := posemodel.ReviewerIndependenceDefault(store.Root); err != nil {
			return "", nil, "", 2, err
		} else if posemodel.ReviewerLevelBelow(f.independence, def) {
			_, _, werr := reviewRoutingBounds(store.Root, posemodel.ReviewBundlePlan{}, f.independence)
			return "", nil, "", 2, werr
		}
	}
	readers, found, err := posemodel.ReviewSettingsFor(store.Root, store.FS).LoadReviewersPolicyFor(kind)
	if err != nil {
		return "", nil, "", 1, err
	}
	if !found || len(readers.Adapters) == 0 {
		return "", nil, "", 1, posemodel.ErrNoReviewerAdapter
	}
	policy, _, _, err := (posemodel.DelegationSettings{Root: store.Root}).LoadDelegationPolicy()
	if err != nil {
		return "", nil, "", 1, err
	}
	brief, err := posemodel.Briefs(store).RenderReviewBrief(ref, kind, notes)
	if err != nil {
		return "", nil, "", 1, err
	}
	bundle, err := posemodel.Evidence(store).LoadReviewBundle(brief.BundleID)
	if err != nil {
		return "", nil, "", 1, err
	}
	reviewPolicy, err := posemodel.ReviewSettingsFor(store.Root, store.FS).GetReviewPolicy()
	if err != nil {
		return "", nil, bundle.BundleID, 1, err
	}
	executionRequired := reviewPolicy.DelegatedReview || bundle.Payload.Plan.DelegatedRunProofRequired
	if executionRequired && bundle.Payload.Plan.Independence == "mandatory-human" {
		return "", nil, bundle.BundleID, 1, &posemodel.ErrNoDelegationAgentAvailable{}
	}
	impl, from, err := (posemodel.DelegationSettings{Root: store.Root}).RoutingImplementation(bundle, policy, f.lead)
	if err != nil {
		return "", nil, "", 2, err
	}
	if executionRequired {
		if why := signedReviewExecutionMissing(bundle, kind); why != "" {
			return "", nil, bundle.BundleID, 2, errors.New(why)
		}
	}
	// An explicit --independence binds the dispatch even where delegated
	// proof is not required: a request recorded and not enforced would
	// disclose a level the run never had to reach (batch round 26, N37).
	// A plan whose floor is above the session level, a legacy
	// different-actor plan mapped to the model level among them, binds the
	// routing too, whether or not delegated proof is adopted: the legacy
	// fallback could otherwise take a same-model agent (batch round 28,
	// N508).
	enforced := routingEnforced(executionRequired, f.independence, bundle.Payload.Plan)
	if f.agent != "" && f.agent != "auto" {
		// A named agent is recorded by the plan itself (R9), but it is held
		// to the same floor and opt-in as a routed one (batch round 24,
		// F3).
		if enforced {
			if err := namedAgentReachesFloor(store.Root, bundle.Payload.Plan, f.independence, impl, policy, f.agent); err != nil {
				return "", nil, bundle.BundleID, 2, err
			}
		}
		return f.agent, nil, bundle.BundleID, 0, nil
	}
	eligible := make([]string, 0, len(readers.Adapters))
	for name := range readers.Adapters {
		eligible = append(eligible, name)
	}
	avail := posemodel.Delegations(store).DelegationAvailabilityOfContext(ctx, policy, now, true)
	if err := ctx.Err(); err != nil {
		return "", nil, "", 130, err
	}
	// Routing tries the default level first and descends one level at a
	// time to the plan's floor: an agent that cannot reach the floor is never
	// dispatched (spec pose-reviewer-independence-levels R2, R3).
	var agent string
	var record posemodel.DelegationRoutingRecord
	// A legacy same-actor-separate-execution plan, without delegated proof
	// or an opt-in, is routed in the same default order too: its floor is
	// the session level, but another vendor still comes first when one is
	// available (batch round 31, N803).
	agent, record, err, lerr := routeReviewByLevel(store.Root, bundle.Payload.Plan, f.independence, impl, policy, eligible, from, avail, now)
	if lerr != nil {
		return "", nil, bundle.BundleID, 2, lerr
	}
	if err != nil {
		return "", &record, bundle.BundleID, 1, err
	}
	return agent, &record, bundle.BundleID, 0, nil
}

// routeReviewByLevel routes a review from the default level down to the
// plan's floor; boundsErr is a refused opt-in or default.
func routeReviewByLevel(root string, plan posemodel.ReviewBundlePlan, optIn string, impl posemodel.ReviewBundleImplementation, policy posemodel.DelegationPolicy, eligible []string, from string, avail map[string]posemodel.DelegationAvailability, now time.Time) (agent string, record posemodel.DelegationRoutingRecord, err, boundsErr error) {
	start, floor, boundsErr := reviewRoutingBounds(root, plan, optIn)
	if boundsErr != nil {
		return "", record, nil, boundsErr
	}
	agent, record, err = routeByIndependence(plan, impl, policy, eligible, from, avail, now, start, floor)
	return agent, record, err, nil
}

// routingEnforced reports whether a dispatch is routed by level: delegated
// proof is required, an opt-in was given, or the plan's floor is above the
// session level (N508).
func routingEnforced(executionRequired bool, optIn string, plan posemodel.ReviewBundlePlan) bool {
	return executionRequired || optIn != "" || posemodel.PlanReviewerFloor(plan) != settingapi.ReviewerLevelSession
}

// namedAgentReachesFloor refuses an agent named with --agent that cannot
// reach the floor the plan and the opt-in set (batch round 24, F3).
func namedAgentReachesFloor(root string, plan posemodel.ReviewBundlePlan, optIn string, impl posemodel.ReviewBundleImplementation, policy posemodel.DelegationPolicy, name string) error {
	_, floor, err := reviewRoutingBounds(root, plan, optIn)
	if err != nil {
		return err
	}
	if candidate, ok := policy.Agents[name]; ok && !posemodel.AgentReachesLevel(floor, impl.Vendor, impl.Model, candidate.Vendor, candidate.Model) {
		return errors.New(tr("agent "+name+" cannot reach the independence level "+floor+" this review requires", "o agente "+name+" não alcança o nível de independência "+floor+" que esta revisão exige"))
	} else if ok && floor == settingapi.ReviewerLevelSession {
		if why := sessionLevelUnprovable(plan, impl, candidate); why != "" {
			return errors.New("agent " + name + ": " + why)
		}
	}
	return nil
}

// leadVendor is the vendor part of a --lead value.
func leadVendor(lead string) string {
	vendor, _, _ := strings.Cut(lead, "/")
	return vendor
}

// waitForRoute sleeps until the reset the wait step chose, without polling,
// or until ctx ends (R7).
func waitForRoute(ctx context.Context, stderr io.Writer, record *posemodel.DelegationRoutingRecord, agent string) error {
	if record == nil || record.Step != posemodel.DelegationStepWait {
		return nil
	}
	until, err := time.Parse(time.RFC3339Nano, record.WaitUntil)
	if err != nil {
		return err
	}
	render(io.Discard, stderr).Hint(tr("pose delegate: every earlier agent is limited; waiting until "+record.WaitUntil+" to start "+agent,
		"pose delegate: todos os agentes anteriores estão limitados; esperando até "+record.WaitUntil+" para iniciar "+agent))
	timer := time.NewTimer(time.Until(until))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (inv Invocation) cmdDelegatePurpose(root, purpose string, args []string, stdout, stderr io.Writer) int {
	f, problem := parseDelegateFlags(args, "--queue-claim", "--reason", "--note-file", "--detach", "--request", "--group", "--batch-head", "--independence")
	inv.placeDelegateFiles(&f)
	if problem != "" {
		return delegateUsage(stdout, stderr, args, purpose, problem)
	}
	if f.reviewClaim != "" && purpose != "review" {
		return delegateUsage(stdout, stderr, args, purpose, "--queue-claim requires review")
	}
	if len(f.positional) != 1 && !(f.group != "" && len(f.positional) > 1) {
		return delegateUsage(stdout, stderr, args, purpose, tr("Usage: ", "Uso: ")+"pose delegate "+purpose+" <scope|bundle-id> [--agent auto|<name>] [--label <name>] [--lead <vendor>] [--reason <text>] [--note-file <path>] [--dry-run] [--json] | pose delegate review --group <name> <scope|bundle-id>... [--agent <name>]")
	}
	// --batch-head is refused for other purposes before any routing, wait or
	// escalation (review round 1, F13).
	if f.batchHead && purpose != "review" {
		return delegateUsage(stdout, stderr, args, purpose, tr("--batch-head applies to pose delegate review", "--batch-head vale para pose delegate review"))
	}
	if f.group != "" {
		if purpose != "review" {
			return delegateUsage(stdout, stderr, args, purpose, tr("--group applies to pose delegate review", "--group vale para pose delegate review"))
		}
		if err := posemodel.ValidateReviewGroupName(f.group); err != nil {
			return delegateFail(stdout, stderr, f.jsonOut, purpose, 2, err)
		}
	}
	// A review group is run by this one process, its members in order: only
	// this process continues the group's session, from the member it just ran
	// (spec pose-review-groups-share-a-session, D16).
	if f.group != "" && len(f.positional) > 1 {
		if f.detach || f.request != "" {
			return delegateUsage(stdout, stderr, args, purpose, tr("a review group runs in the foreground, without --detach or --request", "um grupo de review roda em primeiro plano, sem --detach nem --request"))
		}
		// Whether a member continues depends on how the one before it ends:
		// a preview names one member (review round 13).
		if f.dryRun {
			return delegateUsage(stdout, stderr, args, purpose, tr("a dry run of a review group previews one member: pass one scope", "um dry run de grupo de review mostra um membro: passe um escopo"))
		}
		return delegateReviewGroup(root, purpose, args, f, stdout, stderr)
	}
	// A detached run is this command run again in its own session (R1).
	if f.detach && !f.dryRun && !delegateSupervised() {
		return detachDelegateRun(root, purpose, args, f, stdout, stderr)
	}
	return delegatePurposeOne(context.Background(), root, purpose, args, f, f.positional[0], nil, "", nil, stdout, stderr)
}

// delegateReviewGroup runs a review group's members in order in this process:
// a signal stops the whole group, a member's run is passed to the next one,
// and under --json one document reports every member (review round 13).
func delegateReviewGroup(root, purpose string, args []string, f delegateFlags, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	code := 0
	var prior *posemodel.ReviewRun
	note := ""
	members := []map[string]any{}
	// A batch group pins one batch head and checks every member against it
	// before any member starts (review round 1, F2).
	// A signal during that preflight is the group's interruption: every
	// member is reported not started and the exit is 130 (batch review round
	// 7, N29-C).
	interruptedBeforeStart := func() int {
		for _, member := range f.positional {
			members = append(members, map[string]any{"scope": member, "status": "not-started", "reason": "the group was interrupted"})
		}
		if f.jsonOut {
			writeDelegateJSON(stdout, map[string]any{"schema": "pose.delegate.group/v1", "group": f.group, "members": members})
		} else {
			// Each member is named in text too (batch review round 8, N30C).
			out := render(stdout, stderr)
			for _, member := range f.positional {
				// Operands are escaped, as in the preflight failure (batch
				// round 28, G45-OperandDisplay).
				out.Failure(tr("pose delegate review: the group was interrupted; "+escapeFindingText(member)+" did not start", "pose delegate review: o grupo foi interrompido; "+escapeFindingText(member)+" não começou"))
			}
		}
		return 130
	}
	// A preflight that fails is reported as the group's document too: the
	// failing member with its error, every member not started (batch review
	// round 9, batch-preflight-error-loses-group-results).
	failedBeforeStart := func(failing string, err error) int {
		if !f.jsonOut {
			// Text names each member not started, as JSON does (batch
			// round 26, G43PreflightText).
			out := render(stdout, stderr)
			for _, member := range f.positional {
				out.Hint(tr("pose delegate review: "+escapeFindingText(member)+" did not start: the batch-head preflight failed", "pose delegate review: "+escapeFindingText(member)+" não começou: a verificação da cabeça do lote falhou"))
			}
			return delegateFail(stdout, stderr, f.jsonOut, purpose, 1, err)
		}
		for _, member := range f.positional {
			doc := map[string]any{"scope": member, "status": "not-started", "reason": "the batch-head preflight failed"}
			if member == failing || failing == "" {
				doc["error"] = strings.TrimPrefix(err.Error(), "pose: ")
			}
			members = append(members, doc)
		}
		writeDelegateJSON(stdout, map[string]any{"schema": "pose.delegate.group/v1", "group": f.group, "members": members, "error": strings.TrimPrefix(err.Error(), "pose: ")})
		return 1
	}
	if f.batchHead {
		head, err := posemodel.ResolveBatchHead(ctx, root)
		if ctx.Err() != nil {
			return interruptedBeforeStart()
		}
		if err != nil {
			return failedBeforeStart("", err)
		}
		store := cliGovernedStore(root)
		for _, member := range f.positional {
			err := posemodel.DispatchPlans(store).CheckBatchHead(ctx, member, head)
			if ctx.Err() != nil {
				return interruptedBeforeStart()
			}
			if err != nil {
				return failedBeforeStart(member, fmt.Errorf("%s: %w", member, err))
			}
		}
		f.batchCommit = head
	}
	// After a member reaches the agent's usage limit, the members after it
	// are not dispatched: each would fail at once and spend an attempt; the
	// interrupted run is resumed when the limit resets (spec
	// pose-review-group-stops-at-the-usage-limit R1).
	limitedAt, limitedAdvice := "", ""
	for _, member := range f.positional {
		if limitedAt != "" {
			members = append(members, map[string]any{"scope": member, "status": "not-started", "reason": "the agent reached its usage limit on " + limitedAt + "; " + limitedAdvice})
			if !f.jsonOut {
				// Operands are printed escaped: they are not yet resolved
				// (batch round 15 of pose-review-group-stops-at-the-usage-limit, N2).
				shown := escapeFindingText(member)
				render(stdout, stderr).Hint(tr("pose delegate review: "+shown+" did not start: the agent reached its usage limit on "+limitedAt, "pose delegate review: "+shown+" não começou: o agente atingiu o limite de uso em "+limitedAt))
			}
			continue
		}
		if ctx.Err() != nil {
			members = append(members, map[string]any{"scope": member, "status": "not-started", "reason": "the group was interrupted"})
			if !f.jsonOut {
				render(stdout, stderr).Failure(tr("pose delegate review: the group was interrupted; "+escapeFindingText(member)+" did not start", "pose delegate review: o grupo foi interrompido; "+escapeFindingText(member)+" não começou"))
			}
			if code == 0 {
				code = 130
			}
			continue
		}
		var last posemodel.ReviewRun
		one := f
		one.positional = []string{member}
		out := stdout
		var captured bytes.Buffer
		if f.jsonOut {
			out = &captured
		}
		c := delegatePurposeOne(ctx, root, purpose, args, one, member, prior, note, &last, out, stderr)
		// R3: a member whose continuation of the predecessor's session the
		// agent refused is reviewed once more in a new session; the failed
		// attempt stays recorded and reported. Only a refusal shape is
		// retried — the agent launched and exited non-zero with no draft,
		// no interruption, no capture or containment cause — never a setup,
		// capture or verification failure (batch review round 7, N29-A). The
		// new session is a new attempt under the configured ceiling: when
		// none is left, the member reports that refusal, not a fresh review
		// (N29-B).
		var first []byte
		retried := ""
		if c != 0 && ctx.Err() == nil && continuationRefused(root, last) {
			refused := last
			first = append([]byte(nil), captured.Bytes()...)
			retried = refused.RunID
			last = posemodel.ReviewRun{}
			captured.Reset()
			c = delegatePurposeOne(ctx, root, purpose, args, one, member, nil, "the agent refused to continue the session of the member before (run "+refused.RunID+")", &last, out, stderr)
			if last.RunID == "" {
				last = refused
			}
		}
		// A signal that cancelled the member before it produced a run is the
		// group's interruption (review round 23).
		if last.RunID == "" && ctx.Err() != nil && c != 0 {
			c = 130
			// The text says it was the interruption, not only the
			// member's own error (batch round 26, G43CancelDisplay).
			if !f.jsonOut {
				render(stdout, stderr).Failure(tr("pose delegate review: the group was interrupted while "+escapeFindingText(member)+" was being prepared; it produced no run", "pose delegate review: o grupo foi interrompido enquanto "+escapeFindingText(member)+" era preparado; nenhum run foi produzido"))
			}
		}
		if c != 0 && code == 0 {
			code = c
		}
		if f.jsonOut {
			doc := map[string]any{"scope": member, "exit": c}
			var parsed map[string]any
			if json.NewDecoder(bytes.NewReader(captured.Bytes())).Decode(&parsed) == nil {
				doc["result"] = parsed
			}
			if retried != "" {
				var original map[string]any
				if json.NewDecoder(bytes.NewReader(first)).Decode(&original) == nil {
					doc["refused_continuation"] = original
				}
				doc["retried_after"] = retried
			}
			members = append(members, doc)
		}
		if last.Status == posemodel.ReviewRunInterrupted && last.Interruption != nil && last.Interruption.Cause == "usage-limit" {
			limitedAt = member
			// A resume is prescribed only where the limiting run can be
			// resumed: it has a session and is no continuation of another
			// scope (batch round 24, R7Hint).
			limitedAdvice = "dispatch it again when the limit resets: run " + last.RunID + " has no session this scope can resume"
			if last.Interruption.Resumable {
				if _, err := posemodel.DispatchPlans(cliGovernedStore(root)).PlanReviewResume(last.RunID); err == nil {
					limitedAdvice = "resume run " + last.RunID + " when the limit resets"
				}
			}
		}
		prior, note = nil, ""
		if last.RunID != "" {
			copy := last
			prior = &copy
		} else {
			note = "the member before, " + member + ", produced no run"
		}
	}
	// An interruption wins the group's exit status over an earlier member's
	// failure; the members' own results stay (batch review round 6,
	// group-signal-masks-exit).
	if ctx.Err() != nil {
		code = 130
	}
	if f.jsonOut {
		writeDelegateJSON(stdout, map[string]any{"schema": "pose.delegate.group/v1", "group": f.group, "members": members})
	}
	return code
}

// delegatePurposeOne dispatches one scope or bundle. A review group's member
// after the first is given the run of the member before it, whose session its
// first round continues when it can; last receives the run.
// delegateBeforeDispatch, when set by a test, runs after the last
// interruption check and before the dispatch.
var delegateBeforeDispatch func()

func delegatePurposeOne(parent context.Context, root, purpose string, args []string, f delegateFlags, target string, groupPrior *posemodel.ReviewRun, groupNote string, last *posemodel.ReviewRun, stdout, stderr io.Writer) int {
	// R3: the review-path purposes read only.
	if f.access != "" && f.access != posemodel.DelegationAccessRead {
		return delegateUsage(stdout, stderr, args, purpose, tr("runs with read access only; --access "+f.access+" is for pose delegate task",
			"roda só com acesso de leitura; --access "+f.access+" é para pose delegate task"))
	}
	notes := ""
	if f.noteFile != "" {
		// R5 of spec pose-review-readiness-before-seal: an oversized note is
		// named with its size and the limit, not as a generic adapter file.
		if info, err := os.Lstat(f.noteFile); err == nil && info.Mode().IsRegular() && info.Size() > posemodel.ReviewNotesMaxBytes {
			return delegateFail(stdout, stderr, f.jsonOut, purpose, 1, fmt.Errorf("the note file %s has %d bytes; implementer notes must be at most %d bytes: shorten it", f.noteFile, info.Size(), posemodel.ReviewNotesMaxBytes))
		}
		raw, err := posemodel.ReadReviewAdapterFile(f.noteFile, posemodel.ReviewNotesMaxBytes)
		if err != nil {
			return delegateFail(stdout, stderr, f.jsonOut, purpose, 1, err)
		}
		notes = string(raw)
	}
	if parent.Err() != nil {
		return delegateFail(stdout, stderr, f.jsonOut, purpose, 130, errors.New(tr("interrupted before the run started", "interrompido antes de o run começar")))
	}
	store := cliGovernedStore(root)
	planner := posemodel.DispatchPlans(store)
	if f.batchHead {
		// The run checks out at the batch head, where the batch's validation
		// lives; the no-agent brief is the same (spec
		// pose-batch-review-checks-out-the-batch-head; review round 1, F14).
		planner = planner.WithBatchHead(parent, f.batchCommit)
	}
	ref := target
	if !strings.HasPrefix(target, "rvb-") {
		resolved, err := resolveReviewBundleScope(posemodel.Evidence(store), target)
		if err != nil {
			return delegateFail(stdout, stderr, f.jsonOut, purpose, 1, err)
		}
		ref = resolved
	}
	// A run asked for by a delegated-review request runs the request's brief
	// with an agent it accepts, and fulfils it (spec
	// pose-delegated-review-action-fulfillment R3).
	var request *posemodel.ActionRequestView
	if f.request != "" {
		view, err := delegateRequestFor(posemodel.ActionHistoryFor(store), &f, purpose, ref, notes)
		if err != nil {
			return delegateFail(stdout, stderr, f.jsonOut, purpose, 1, err)
		}
		request = &view
	}
	kind := delegation.DelegationKindForPurpose(purpose)
	// The group's interruption is honoured at each preparation boundary:
	// before routing, after it and before planning (batch round 28,
	// G45-PreparationContext).
	if parent.Err() != nil {
		return delegateFail(stdout, stderr, f.jsonOut, purpose, 130, errors.New(tr("interrupted before the run started", "interrompido antes de o run começar")))
	}
	agent, route, routedBundle, code, err := routeDelegateAgent(parent, store, kind, ref, notes, f, core.SystemClock().Now())
	if parent.Err() != nil {
		return delegateFail(stdout, stderr, f.jsonOut, purpose, 130, errors.New(tr("interrupted before the run started", "interrompido antes de o run começar")))
	}
	var unavailable *posemodel.ErrNoDelegationAgentAvailable
	if f.dryRun && f.jsonOut && (errors.Is(err, posemodel.ErrNoReviewerAdapter) || errors.As(err, &unavailable)) {
		required, policyErr := posemodel.DelegationFor(store).DelegatedReviewExecutionRequired(ref)
		if policyErr != nil {
			return delegateFail(stdout, stderr, true, purpose, 1, policyErr)
		}
		if required {
			writeDelegateJSON(stdout, map[string]any{"schema": delegateErrorSchema, "command": purpose, "error": err.Error(), "routing": route, "reason_code": posemodel.DelegationReasonAgentUnavailable, "escalation_required": true})
			return 1
		}
	}
	if !f.dryRun && (errors.Is(err, posemodel.ErrNoReviewerAdapter) || errors.As(err, &unavailable)) {
		// A cancelled member records nothing (review round 15).
		if parent.Err() != nil {
			return delegateFail(stdout, stderr, f.jsonOut, purpose, 130, errors.New(tr("interrupted before the run started", "interrompido antes de o run começar")))
		}
		id, escalationErr := posemodel.DelegationFor(store).EscalateUnavailableDelegationContext(parent, ref, purpose, err.Error(), core.SystemClock().Now())
		// A request published before the cancellation took effect is
		// reported, never hidden behind the interruption (review round 17).
		if parent.Err() != nil && id == "" {
			return delegateFail(stdout, stderr, f.jsonOut, purpose, 130, errors.New(tr("interrupted before the run started", "interrompido antes de o run começar")))
		}
		if escalationErr != nil {
			return delegateFail(stdout, stderr, f.jsonOut, purpose, 1, fmt.Errorf("%w; escalation could not be recorded: %v", err, escalationErr))
		}
		if id != "" {
			if f.jsonOut {
				writeDelegateJSON(stdout, map[string]any{"schema": delegateErrorSchema, "command": purpose, "error": err.Error(), "escalation": id, "routing": route})
				return 1
			}
			return delegateFail(stdout, stderr, false, purpose, 1, fmt.Errorf("%w; decision request %s asks the maintainer how to proceed", err, id))
		}
	}
	if errors.Is(err, posemodel.ErrNoReviewerAdapter) {
		return delegateNoAgentWithBrief(planner, ref, kind, notes, f, purpose, stdout, stderr)
	}
	if err != nil {
		var none *posemodel.ErrNoDelegationAgentAvailable
		if errors.As(err, &none) && f.jsonOut {
			writeDelegateJSON(stdout, map[string]any{"schema": delegateErrorSchema, "command": purpose, "error": strings.TrimPrefix(err.Error(), "pose: "), "routing": none.Record, "reason_code": posemodel.DelegationReasonCode(err)})
			return code
		}
		return delegateFail(stdout, stderr, f.jsonOut, purpose, code, err)
	}
	// A group's signal reaches its member, preflight included (review round
	// 14, N2).
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	if !f.dryRun && route != nil && route.Step == posemodel.DelegationStepWait {
		// A detached run hands its attempt back when it starts; one that would
		// first wait hours for a reset has none to hand back (D3).
		if delegateSupervised() {
			return delegateFail(stdout, stderr, f.jsonOut, purpose, 1, errors.New(tr("every agent is limited until "+route.WaitUntil+"; a detached run does not wait for a reset: run it without --detach, or after the reset",
				"todos os agentes estão limitados até "+route.WaitUntil+"; um run destacado não espera um reset: rode sem --detach, ou depois do reset")))
		}
		if err := waitForRoute(ctx, stderr, route, agent); err != nil {
			// An interruption during the wait is reported like any other
			// interruption before dispatch (review round 22).
			if ctx.Err() != nil {
				return delegateFail(stdout, stderr, f.jsonOut, purpose, 130, errors.New(tr("interrupted before the run started", "interrompido antes de o run começar")))
			}
			return delegateFail(stdout, stderr, f.jsonOut, purpose, 1, err)
		}
		// The bundle or the policy may have changed during the wait: route
		// again against what the run will read, and start only the same agent
		// (R7, R8).
		again, rerouted, rebundle, code, err := routeDelegateAgent(ctx, store, kind, ref, notes, f, core.SystemClock().Now())
		if err != nil {
			return delegateFail(stdout, stderr, f.jsonOut, purpose, code, err)
		}
		if again != agent || rebundle != routedBundle || rerouted.Step == posemodel.DelegationStepWait {
			return delegateFail(stdout, stderr, f.jsonOut, purpose, 1, errors.New(tr("the bundle, the policy or the agents changed while waiting; run pose delegate again",
				"o bundle, a policy ou os agentes mudaram durante a espera; rode pose delegate de novo")))
		}
		route.Implementation, route.ImplementationFrom = rerouted.Implementation, rerouted.ImplementationFrom
	}
	if parent.Err() != nil {
		return delegateFail(stdout, stderr, f.jsonOut, purpose, 130, errors.New(tr("interrupted before the run started", "interrompido antes de o run começar")))
	}
	var plan posemodel.DispatchPlan
	if f.group != "" && purpose == "review" {
		// A member records its group; only the process running the group
		// passes the member before it, whose session it may continue (D16).
		plan, err = planner.PlanReviewDispatchInGroupContext(ctx, ref, kind, notes, agent, &posemodel.ReviewGroupMember{Group: f.group, Prior: groupPrior, Note: groupNote}, f.reason)
	} else if f.group != "" {
		return delegateUsage(stdout, stderr, args, purpose, tr("--group applies to pose delegate review", "--group vale para pose delegate review"))
	} else {
		plan, err = planner.PlanReviewDispatchInGroupContext(ctx, ref, kind, notes, agent, nil, f.reason)
	}
	if ctx.Err() != nil {
		return delegateFail(stdout, stderr, f.jsonOut, purpose, 130, ctx.Err())
	}
	if errors.Is(err, posemodel.ErrNoReviewerAdapter) {
		return delegateNoAgentWithBrief(planner, ref, kind, notes, f, purpose, stdout, stderr)
	}
	if err != nil {
		delegateEscalateRefusal(posemodel.DelegationFor(store), request, err, f.dryRun, stdout, stderr)
		return delegateFail(stdout, stderr, f.jsonOut, purpose, 1, err)
	}
	if request != nil && plan.Brief.Digest != request.Request.Review.BriefDigest {
		return delegateFail(stdout, stderr, f.jsonOut, purpose, 1, errors.New(tr("the brief changed since request "+request.Request.ID+" was asked; ask it again",
			"o brief mudou desde que o request "+request.Request.ID+" foi pedido; peça de novo")))
	}
	if plan.Bundle.BundleID != routedBundle {
		return delegateFail(stdout, stderr, f.jsonOut, purpose, 1, errors.New(tr("the bundle of the scope changed while the run was being routed; run pose delegate again",
			"o bundle do escopo mudou enquanto o run era roteado; rode pose delegate de novo")))
	}
	if f.reviewClaim != "" {
		if err := posemodel.CheckReviewClaim(store.Root, plan.Brief.Scope, f.reviewClaim, core.SystemClock().Now()); err != nil {
			return delegateFail(stdout, stderr, f.jsonOut, purpose, 1, err)
		}
		plan.ReviewClaim = f.reviewClaim
	}
	plan.Label, plan.Purpose, plan.Lead, plan.Independence = f.label, purpose, f.lead, f.independence
	warnings := plan.Warnings
	if route == nil {
		(posemodel.DelegationSettings{Root: store.Root}).PlanImplementationWithLead(&plan, f.lead)
		warnings = plan.Warnings
		if plan.SameVendorWarning != "" {
			warnings = append(warnings, plan.SameVendorWarning)
		}
	} else {
		plan.Routing = route
	}
	for _, warning := range warnings {
		render(stdout, stderr).Hint("pose delegate " + purpose + ": " + warning)
	}
	impl := plan.Implementation()
	independence := posemodel.AchievedIndependence(impl.Vendor, impl.Model, plan.Config.Vendor, plan.Config.Model)
	if f.dryRun {
		// The preview shows the session the run will use: a continued round or
		// group member runs the agent's resume command (review round 2, N9).
		command := plan.Config.Command
		if plan.Thread() != nil && plan.Thread().Mode == posemodel.ReviewThreadContinued && plan.Config.Resume != nil {
			command = plan.Config.Resume.Command
		}
		session := ""
		if plan.Thread() != nil && plan.Thread().Mode == posemodel.ReviewThreadContinued {
			session = "{session}"
		}
		argv := redactArgv(delegation.ReviewerArgv(command, "{output}", session, plan.Effort, plan.Config.Effort), plan.Config)
		return delegatePrintPlan(stdout, stderr, f.jsonOut, plan, argv, map[string]any{"scope": plan.Brief.Scope, "bundle": plan.Bundle.BundleID,
			"brief_digest": plan.Brief.Digest, "prior_runs": plan.PriorRuns, "label": plan.Label, "lead": plan.Lead,
			"routing": plan.Routing, "independence": independence, "implementation": delegation.DescribeImplementation(impl), "thread": plan.Thread(), "group": f.group})
	}
	if delegateSupervised() {
		plan.OnStart = supervisorHandback()
	}
	// The containment the run will run under is disclosed before it runs, as
	// pose review dispatch disclosed it (spec pose-delegation-parity-gate R6;
	// review round 1, PG-R1-08); the JSON document carries it with the run.
	if safety, _ := delegation.ResolveReviewerContainment(plan.Config, posemodel.ReviewHost()); safety != nil && !f.jsonOut {
		raw, _ := json.Marshal(safety)
		render(stdout, stderr).Field("delegate.safety", string(raw))
	}
	if delegateBeforeDispatch != nil {
		delegateBeforeDispatch()
	}
	run, err := posemodel.DispatchRuns(store).RunReviewDispatchContext(ctx, plan, core.SystemClock().Now)
	handBackExisting(run, err)
	concluded := delegateAutoConclude(store.Root, posemodel.Conclusions(store), run, err, stdout, stderr)
	if request != nil {
		delegateFulfilRequest(posemodel.Conclusions(store), posemodel.ActionHistoryFor(store), posemodel.Fulfillments(store), *request, run, err, stdout, stderr)
	}
	delegateTerminalHook(store.Root, run, err, stdout, stderr, purpose)
	if last != nil {
		*last = run
	}
	// A signal that stopped the dispatch before it produced a run is shown
	// as that interruption, with the exit of one; a group shows its own
	// (batch round 27, G44CancelDisplay).
	if run.RunID == "" && err != nil && ctx.Err() != nil {
		if last == nil && !f.jsonOut {
			render(stdout, stderr).Failure(tr("pose delegate "+purpose+": interrupted before the run started; it produced no run ("+err.Error()+")", "pose delegate "+purpose+": interrompido antes de o run começar; nenhum run foi produzido ("+err.Error()+")"))
		}
		// Under --json the document says the interruption too, not an
		// empty run (batch round 28, G45-CancelJSON); a group writes its
		// own document.
		if last == nil && f.jsonOut {
			writeDelegateJSON(stdout, map[string]any{"schema": delegateRunSchema, "purpose": purpose, "run": "", "status": "interrupted",
				"interruption": map[string]any{"reason": "interrupted before the run started; it produced no run"}, "error": strings.TrimPrefix(err.Error(), "pose: ")})
		}
		return 130
	}
	code = delegatePrintRun(stdout, stderr, f.jsonOut, purpose, run, err, concluded, delegateRunNextActions(store, run, err)...)
	if err == nil && !f.jsonOut && !delegateSupervised() && last == nil {
		if next, chose := offerDelegateChoices(root, run, stdout, stderr); chose {
			return next
		}
	}
	return code
}

// delegateNoAgentWithBrief refuses a review-path run no agent can take and
// hands over the brief a reviewer would receive, so the review can still be
// run by hand, as pose review dispatch did (spec pose-delegation-parity-gate
// R6; review round 1, PG-R1-06).
func delegateNoAgentWithBrief(planner posemodel.DispatchPlanner, ref, kind, notes string, f delegateFlags, command string, stdout, stderr io.Writer) int {
	plan, _ := planner.PlanReviewDispatch(ref, kind, notes, "", f.reason)
	brief := plan.Brief.Text
	if brief == "" {
		return delegateNoAgent(stdout, stderr, f.jsonOut, command)
	}
	if f.jsonOut {
		doc := map[string]any{"schema": delegateErrorSchema, "command": command, "error": strings.TrimPrefix(posemodel.ErrNoReviewerAdapter.Error(), "pose: "),
			"brief": brief, "brief_digest": plan.Brief.Digest}
		if code := posemodel.DelegationReasonCode(posemodel.ErrNoReviewerAdapter); code != "" {
			doc["reason_code"] = code
		}
		handBackRefusal(doc, 1)
		writeDelegateJSON(stdout, doc)
		return 1
	}
	code := delegateNoAgent(stdout, stderr, false, command)
	out := render(stdout, stderr)
	out.Hint(tr("The brief a reviewer would receive follows.", "O brief que um revisor receberia vem a seguir."))
	out.ContractLine(strings.TrimRight(brief, "\n"))
	return code
}

func delegateNoAgent(stdout, stderr io.Writer, jsonOut bool, command string) int {
	// The document keeps the typed refusal and no example: the example is
	// for a person reading the terminal (spec pose-delegation-mcp R5, R7).
	if jsonOut {
		return delegateFail(stdout, stderr, true, command, 1, posemodel.ErrNoReviewerAdapter)
	}
	example, _ := delegation.CanonicalDelegationPolicy(delegation.ExampleDelegationPolicy())
	err := errors.New(tr("no agent is configured; add .pose/policy/delegation.json, for example:\n", "nenhum agente configurado; adicione .pose/policy/delegation.json, por exemplo:\n") + string(example))
	return delegateFail(stdout, stderr, jsonOut, command, 1, err)
}

// delegateGivenRoot checks the root a caller names: an absolute directory
// holding a POSE instance.
func delegateGivenRoot(root string) (string, error) {
	if !filepath.IsAbs(root) {
		return "", errors.New(posemodel.DelegateRootEnv + " must be an absolute path")
	}
	if info, err := os.Stat(filepath.Join(root, ".pose")); err != nil || !info.IsDir() {
		return "", errors.New(posemodel.DelegateRootEnv + " names no POSE instance")
	}
	return filepath.Clean(root), nil
}

// delegateTerminalHook runs the policy's on_terminal hook once the run is
// recorded, and says so when it failed; the run's state does not change (R7).
func delegateTerminalHook(root string, run posemodel.ReviewRun, err error, stdout, stderr io.Writer, command string) {
	if err != nil || run.RunID == "" {
		return
	}
	if outcome := (posemodel.DelegationActivity{Root: root}).RunDelegationTerminalHook(run); outcome != nil && outcome.Failure != "" {
		render(stdout, stderr).Hint("pose delegate " + command + ": on_terminal: " + outcome.Failure)
	}
}

// routeSummary renders a routing decision for a person: the step chosen and
// each agent skipped with its reason.
func routeSummary(route *posemodel.DelegationRoutingRecord) string {
	text := "step=" + route.Step
	if route.WaitUntil != "" {
		text += " wait_until=" + route.WaitUntil
	}
	for _, c := range route.Candidates {
		if c.Skipped != "" {
			text += "; " + c.Agent + " " + tr("skipped", "ignorado") + ": " + c.Skipped
		}
	}
	return text
}

// redactArgv hides the values of the credentials an agent is authorized to
// receive, wherever a template carries them (security of R12).
func redactArgv(argv []string, config posemodel.ReviewerAdapter) []string {
	out := append([]string(nil), argv...)
	if config.Containment == nil {
		return out
	}
	// One pass, the longest value first: a credential that contains another
	// is replaced whole, whatever order the policy lists them in, and a
	// replacement is never scanned again (review round 3 of
	// pose-delegation-task, R3-B1).
	var values []string
	for _, name := range config.Containment.Credentials {
		if value := os.Getenv(name); len(value) >= 4 {
			values = append(values, value)
		}
	}
	sort.Slice(values, func(i, j int) bool { return len(values[i]) > len(values[j]) })
	pairs := make([]string, 0, 2*len(values))
	for _, value := range values {
		pairs = append(pairs, value, "[credential]")
	}
	if len(pairs) == 0 {
		return out
	}
	replacer := strings.NewReplacer(pairs...)
	for i := range out {
		out[i] = replacer.Replace(out[i])
	}
	return out
}

// delegatePrintPlan prints what a run would do (R12): agent, purpose, access,
// working directory and argv, plus the fields of the command at hand.
func delegatePrintPlan(stdout, stderr io.Writer, jsonOut bool, plan posemodel.DispatchPlan, argv []string, extra map[string]any) int {
	workdir := tr("a disposable worktree at ", "um worktree descartável em ") + plan.SealedCommit
	doc := map[string]any{"schema": delegatePlanSchema, "purpose": plan.Purpose, "agent": plan.Adapter, "vendor": plan.Config.Vendor, "model": plan.Config.Model,
		"access": posemodel.DelegationAccessRead, "workdir": workdir, "argv": argv, "reserves_attempt": false}
	for k, v := range extra {
		doc[k] = v
	}
	// The containment a run would run under is disclosed before it runs, as
	// pose review dispatch did (spec pose-delegated-adapter-containment;
	// pose-delegation-parity-gate R6).
	safety, _ := delegation.ResolveReviewerContainment(plan.Config, posemodel.ReviewHost())
	if safety != nil {
		doc["safety"] = safety
	}
	if jsonOut {
		writeDelegateJSON(stdout, doc)
		return 0
	}
	out := render(stdout, stderr)
	out.Field("delegate.purpose", plan.Purpose)
	out.Field("delegate.agent", fmt.Sprintf("%s (%s %s)", plan.Adapter, plan.Config.Vendor, plan.Config.Model))
	out.Field("delegate.access", posemodel.DelegationAccessRead)
	out.Field("delegate.workdir", workdir)
	raw, _ := json.Marshal(argv)
	out.Field("delegate.argv", string(raw))
	if safety != nil {
		raw, _ := json.Marshal(safety)
		out.Field("delegate.safety", string(raw))
	}
	keys := make([]string, 0, len(extra))
	for k := range extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if route, ok := extra[k].(*posemodel.DelegationRoutingRecord); ok {
			if route != nil {
				out.Field("delegate.routing", routeSummary(route))
			}
			continue
		}
		if value := fmt.Sprint(extra[k]); value != "" {
			out.Field("delegate."+k, value)
		}
	}
	out.Field("delegate.dry_run", tr("true (nothing reserved or claimed)", "true (nada reservado nem reivindicado)"))
	return 0
}

func delegatePrintRun(stdout, stderr io.Writer, jsonOut bool, command string, run posemodel.ReviewRun, err error, concluded string, next ...delegateNextAction) int {
	code := 0
	if err != nil || run.Status != posemodel.ReviewRunCompleted {
		code = 1
	}
	attestation := tr("not recorded: a run's conclusion is recorded only by the engine's verified step", "não registrada: a conclusão de um run só é registrada pelo passo verificado do motor")
	if jsonOut {
		doc := map[string]any{"schema": delegateRunSchema, "purpose": run.Purpose, "agent": run.Adapter, "vendor": run.Vendor, "model": run.Model,
			"label": run.Label, "lead": run.Lead, "scope": run.Scope, "bundle": run.BundleID, "attempt": run.AttemptID, "run": run.RunID, "resumes": run.Resumes, "hands_off_from": run.HandsOffFrom,
			"status": run.Status, "failure": run.Failure, "record": run.Path, "events": run.EventsDigest != "", "env_removed": run.EnvRemoved, "attestation": attestation}
		if run.Interruption != nil {
			doc["interruption"] = run.Interruption
		}
		if run.Safety != nil {
			doc["safety"] = run.Safety
		}
		if len(next) > 0 {
			doc["next_actions"] = next
		}
		// A completed review lists its follow-ups and the guidance in the
		// one document stdout carries (spec pose-follow-ups-judged-on-merit
		// R1; batch round 14, delegate-json-fields).
		if run.Status == posemodel.ReviewRunCompleted && run.Purpose == posemodel.DelegationPurposeReview {
			if followUps := draftFollowUps(run.Output); len(followUps) > 0 {
				// The guidance assumes a verified review: without a recorded
				// conclusion the findings are listed as unverified.
				doc["follow_ups"] = followUps
				if concluded == posemodel.ReviewConclusionRecorded {
					doc["follow_up_guidance"] = reviewFollowUpGuidance()
				} else {
					doc["follow_ups_unverified"] = true
				}
			}
		}
		if err != nil {
			doc["error"] = strings.TrimPrefix(err.Error(), "pose: ")
		}
		writeDelegateJSON(stdout, doc)
		return code
	}
	out := render(stdout, stderr)
	if run.RunID != "" {
		out.Field("delegate.purpose", run.Purpose)
		out.Field("delegate.agent", fmt.Sprintf("%s (%s %s)", run.Adapter, run.Vendor, run.Model))
		if run.Label != "" {
			out.Field("delegate.label", run.Label)
		}
		out.Field("delegate.attempt", run.AttemptID)
		if run.Resumes != "" {
			out.Field("delegate.resumes", run.Resumes)
		}
		if run.HandsOffFrom != "" {
			out.Field("delegate.hands_off_from", run.HandsOffFrom)
		}
		out.Field("delegate.run", run.RunID)
		// R9 outside a terminal: the ways forward of a stopped run.
		for _, action := range next {
			value := action.Command
			if !action.Available {
				value = tr("unavailable: ", "indisponível: ") + action.Why
			} else if value == "" {
				value = action.Why
			}
			out.Field("delegate.next."+action.Action, value)
		}
		out.Field("delegate.status", run.Status)
		if run.Failure != "" {
			out.Field("delegate.failure", run.Failure)
		}
		if run.Interruption != nil {
			out.Field("delegate.interruption", fmt.Sprintf("cause=%s resumable=%t reset_at=%s", run.Interruption.Cause, run.Interruption.Resumable, run.Interruption.ResetAt))
		}
		if run.Safety != nil {
			raw, _ := json.Marshal(run.Safety)
			out.Field("delegate.safety", string(raw))
		}
		out.Field("delegate.record", run.Path)
		out.Field("delegate.attestation", attestation)
	}
	if err != nil {
		out.Failure("pose delegate " + command + ": " + strings.TrimPrefix(err.Error(), "pose: "))
	}
	return code
}

func delegateAge(at string) string {
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return "unknown"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

func cmdDelegateLs(root string, args []string, stdout, stderr io.Writer) int {
	f, problem := parseDelegateFlags(args, "--active")
	if problem == "" && len(f.positional) > 1 {
		problem = tr("one reference at most", "no máximo uma referência")
	}
	if problem != "" {
		return delegateUsage(stdout, stderr, args, "ls", problem+"\n"+tr("Usage: ", "Uso: ")+"pose delegate ls [<run>|<bundle-id>] [--active] [--agent <name>] [--access <level>] [--label <name>] [--lead <vendor>] [--json]")
	}
	store := posemodel.ProjectRead{Root: root}
	attempts, lost, err := posemodel.Delegations(store).ListDelegationAttempts()
	if err != nil {
		return delegateFail(stdout, stderr, f.jsonOut, "ls", 1, err)
	}
	if len(f.positional) == 1 && !strings.HasPrefix(f.positional[0], "rvb-") {
		one, err := delegation.ResolveDelegationRef(attempts, f.positional[0])
		if err != nil {
			return delegateFail(stdout, stderr, f.jsonOut, "ls", 2, withDelegationLosses(refError(err), lost))
		}
		// A named run is refused when a selecting flag does not match it, as on
		// every other lifecycle command (D8); without a reference they filter.
		if flag := f.mismatch(one); flag != "" {
			return delegateFail(stdout, stderr, f.jsonOut, "ls", 2, errors.New(tr("attempt "+one.AttemptID+" does not match "+flag, "a tentativa "+one.AttemptID+" não corresponde a "+flag)))
		}
		attempts = []posemodel.DelegationAttempt{one}
	}
	selected := []posemodel.DelegationAttempt{}
	for _, a := range attempts {
		if len(f.positional) == 1 && strings.HasPrefix(f.positional[0], "rvb-") && a.BundleID != f.positional[0] {
			continue
		}
		if f.active && !a.Active || f.mismatch(a) != "" {
			continue
		}
		selected = append(selected, a)
	}
	if lost == nil {
		lost = []string{}
	}
	if f.jsonOut {
		// R9: a stopped attempt carries the ways forward it has now.
		type listed struct {
			posemodel.DelegationAttempt
			NextActions []delegateNextAction `json:"next_actions,omitempty"`
		}
		rows := make([]listed, 0, len(selected))
		for _, a := range selected {
			rows = append(rows, listed{a, delegateNextActions(store, a)})
		}
		writeDelegateJSON(stdout, map[string]any{"schema": delegateListSchema, "attempts": rows, "losses": lost})
	} else {
		out := render(stdout, stderr)
		if len(selected) == 0 {
			out.Field("delegate.runs", tr("none", "nenhum"))
		}
		for _, a := range selected {
			value := fmt.Sprintf("state=%s purpose=%s agent=%s turns=%d age=%s", a.State, a.Purpose, a.Agent, a.Turns, delegateAge(a.StartedAt))
			if a.Round > 0 {
				value += fmt.Sprintf(" round=%d", a.Round)
			}
			if a.Label != "" {
				value += " label=" + a.Label
			}
			if a.Active && a.Liveness != "" {
				value += " owner=" + a.Liveness
			}
			if a.HeartbeatAge != "" {
				value += " heartbeat=" + a.HeartbeatAge
			}
			if a.StalledAt != "" {
				value += " stalled_at=" + a.StalledAt
			}
			if a.State == posemodel.DelegationStalled && a.Failure != "" {
				value += " cause=" + strconv.Quote(a.Failure)
			}
			if a.HookFailure != "" {
				value += " on_terminal_failed=" + strconv.Quote(a.HookFailure)
			}
			if a.Interruption != nil {
				value += fmt.Sprintf(" cause=%s resumable=%t partial=%t", a.Interruption.Cause, a.Interruption.Resumable, a.Partial)
				if a.Interruption.ResetAt != "" {
					value += " reset_at=" + a.Interruption.ResetAt + " time_left=" + a.TimeLeft
				}
			}
			if a.LatestRun != "" {
				value += " run=" + a.LatestRun
			}
			if a.LastStep != "" {
				value += " last=" + a.LastStep
			}
			out.Field("delegate."+a.AttemptID, value)
		}
		for _, loss := range lost {
			out.Failure(tr("delegated run history incomplete: ", "histórico de runs delegados incompleto: ") + loss)
		}
	}
	if len(lost) > 0 {
		return 1
	}
	return 0
}

// resumeTarget is the run a resume continues (R11 with the delivered
// continuity): the run named by its id, or the attempt's latest run when it
// is interrupted, or the interrupted run the latest one continued, whose
// recorded continuation is then returned instead of a new run.
func resumeTarget(attempt posemodel.DelegationAttempt, ref string) (string, error) {
	latest := attempt.Latest()
	var last *delegation.Continuation
	if latest != nil {
		last = &delegation.Continuation{ID: latest.RunID, Status: latest.Status, Resumes: latest.Resumes}
	}
	if target, ok := delegation.ResumeTarget(attempt.Runs, ref, last); ok {
		return target, nil
	}
	if latest == nil {
		return "", errors.New(tr("attempt "+attempt.AttemptID+" has no recorded run", "a tentativa "+attempt.AttemptID+" não tem run registrado"))
	}
	return "", errors.New(tr("the latest run of attempt "+attempt.AttemptID+" is "+latest.Status+", not interrupted",
		"o run mais recente da tentativa "+attempt.AttemptID+" está "+latest.Status+", não interrompido"))
}

func (inv Invocation) cmdDelegateResume(root string, args []string, stdout, stderr io.Writer) int {
	f, problem := parseDelegateFlags(args, "--wait-until-reset", "--prompt", "--detach")
	inv.placeDelegateFiles(&f)
	if problem != "" {
		return delegateUsage(stdout, stderr, args, "resume", problem+"\n"+tr("Usage: ", "Uso: ")+"pose delegate resume <run> [--wait-until-reset[=<max>]] [--prompt <file|->] [--detach] [--dry-run] [--json]")
	}
	// A detached resume is this command run again in its own session (spec
	// pose-delegation-mcp R4); it hands its attempt back once it starts.
	if f.detach && !f.dryRun && !delegateSupervised() {
		if f.wait {
			return delegateUsage(stdout, stderr, args, "resume", tr("--detach does not wait for a reset: resume after it, or without --detach", "--detach não espera um reset: retome depois dele, ou sem --detach"))
		}
		return detachDelegateRun(root, "resume", args, f, stdout, stderr)
	}
	store := cliGovernedStore(root)
	attempts, _, err := posemodel.Delegations(store).ListDelegationAttempts()
	if err != nil {
		return delegateFail(stdout, stderr, f.jsonOut, "resume", 1, err)
	}
	attempt, code, err := namedAttempt(attempts, f)
	if err != nil {
		return delegateFail(stdout, stderr, f.jsonOut, "resume", code, err)
	}
	if attempt.Active {
		return delegateFail(stdout, stderr, f.jsonOut, "resume", 1, errors.New(tr("attempt "+attempt.AttemptID+" is still running", "a tentativa "+attempt.AttemptID+" ainda está rodando")))
	}
	ref := attempt.AttemptID
	if len(f.positional) == 1 {
		ref = f.positional[0]
	}
	target, err := resumeTarget(attempt, ref)
	if err != nil {
		return delegateFail(stdout, stderr, f.jsonOut, "resume", 1, err)
	}
	if attempt.Purpose == posemodel.DelegationPurposeTask {
		return cmdDelegateTaskResume(root, store, f, attempt, target, stdout, stderr)
	}
	if f.promptFile != "" {
		return delegateUsage(stdout, stderr, args, "resume", tr("--prompt is for a task; a review is resumed with its own brief", "--prompt é para uma task; uma review é retomada com o próprio brief"))
	}
	plan, err := posemodel.DispatchPlans(store).PlanReviewResume(target)
	if err != nil {
		return delegateFail(stdout, stderr, f.jsonOut, "resume", 1, err)
	}
	if pending := plan.PendingContinuation; pending != nil {
		// A continuation already reserved is answered, as pose review resume
		// answered it: pending, with its ids, and no second process (spec
		// pose-delegation-parity-gate R6; review round 1, PG-R1-07).
		handBackAttempt(pending.AttemptID)
		if f.jsonOut {
			writeDelegateJSON(stdout, map[string]any{"schema": delegateRunSchema, "purpose": attempt.Purpose, "attempt": pending.AttemptID, "resumes": pending.Predecessor,
				"continuation": pending.ID, "status": "pending"})
			return 0
		}
		out := render(stdout, stderr)
		out.Field("delegate.resumes", pending.Predecessor)
		out.Field("delegate.continuation", pending.ID)
		out.Field("delegate.attempt", pending.AttemptID)
		out.Field("delegate.status", "pending")
		return 0
	}
	var delay time.Duration
	if f.wait && plan.Existing == nil {
		var seed [1]byte
		if _, err := rand.Read(seed[:]); err != nil {
			return delegateFail(stdout, stderr, f.jsonOut, "resume", 1, err)
		}
		var prior posemodel.ReviewRun
		if latest := attempt.Latest(); latest != nil && latest.RunID == target {
			prior = *latest
		} else if runs, rerr := posemodel.ReviewRuns(store).ListReviewRuns(""); rerr == nil {
			for _, r := range runs {
				if r.RunID == target {
					prior = r
				}
			}
		}
		delay, err = posemodel.ReviewResumeDelay(prior, core.SystemClock().Now(), f.waitMax, time.Duration(seed[0])*time.Second/255)
		if err != nil {
			return delegateFail(stdout, stderr, f.jsonOut, "resume", 1, err)
		}
	}
	// Resuming before a recorded reset is the person's call (R1): say it, so
	// a refusal by the agent reads as a limit still in force.
	if !f.wait && plan.Existing == nil {
		noteEarlyResume(attempt, target, stderr)
	}
	if f.dryRun {
		extra := map[string]any{"resumes": target, "attempt": attempt.AttemptID, "label": attempt.Label}
		if plan.Existing != nil {
			extra["recorded_continuation"] = plan.Existing.RunID
		}
		if f.wait {
			extra["wait"] = delay.String()
		}
		plan.Purpose = attempt.Purpose
		argv := redactArgv(delegation.ReviewerArgv(plan.Config.Resume.Command, "{output}", "{session}", plan.Effort, plan.Config.Effort), plan.Config)
		return delegatePrintPlan(stdout, stderr, f.jsonOut, plan, argv, extra)
	}
	if delay > 0 {
		if !f.jsonOut {
			render(stdout, stderr).Field("delegate.wait", delay.String())
		}
		time.Sleep(delay)
		if plan, err = posemodel.DispatchPlans(store).PlanReviewResume(target); err != nil {
			return delegateFail(stdout, stderr, f.jsonOut, "resume", 1, err)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if delegateSupervised() {
		plan.OnStart = supervisorHandback()
	}
	// The containment the run will run under is disclosed before it runs, as
	// pose review dispatch disclosed it (spec pose-delegation-parity-gate R6;
	// review round 1, PG-R1-08); the JSON document carries it with the run.
	if safety, _ := delegation.ResolveReviewerContainment(plan.Config, posemodel.ReviewHost()); safety != nil && !f.jsonOut {
		raw, _ := json.Marshal(safety)
		render(stdout, stderr).Field("delegate.safety", string(raw))
	}
	run, err := posemodel.DispatchRuns(store).RunReviewDispatchContext(ctx, plan, core.SystemClock().Now)
	handBackExisting(run, err)
	concluded := delegateAutoConclude(store.Root, posemodel.Conclusions(store), run, err, stdout, stderr)
	delegateTerminalHook(store.Root, run, err, stdout, stderr, "resume")
	code = delegatePrintRun(stdout, stderr, f.jsonOut, "resume", run, err, concluded, delegateRunNextActions(store, run, err)...)
	if err == nil && !f.jsonOut {
		if next, chose := offerDelegateChoices(root, run, stdout, stderr); chose {
			return next
		}
	}
	return code
}

func cmdDelegateCancel(root string, args []string, stdout, stderr io.Writer) int {
	f, problem := parseDelegateFlags(args, "--confirm-abandoned")
	if problem != "" {
		return delegateUsage(stdout, stderr, args, "cancel", problem+"\n"+tr("Usage: ", "Uso: ")+"pose delegate cancel <run> [--confirm-abandoned] [--dry-run] [--json]")
	}
	store := posemodel.ProjectRead{Root: root}
	attempts, lost, err := posemodel.Delegations(store).ListDelegationAttempts()
	if err != nil {
		return delegateFail(stdout, stderr, f.jsonOut, "cancel", 1, err)
	}
	attempt, code, err := namedAttempt(attempts, f)
	if err != nil {
		return delegateFail(stdout, stderr, f.jsonOut, "cancel", code, withDelegationLosses(err, lost))
	}
	if !attempt.Active && !f.dryRun {
		// An attempt whose dispatch, or whose earlier release, ended before
		// its receipt is released with a failed run and its receipt, so it
		// stops blocking the bundle; the release proves the abandonment
		// itself (spec pose-review-run-reaps-lingering-reviewer-processes R5,
		// review round 4, N1).
		run, err := posemodel.AttemptRecovery(store).ReleaseAbandonedAttempt(attempt.AttemptID, core.SystemClock().Now(), f.confirmAbandoned)
		if err != nil && (attempt.State == posemodel.DelegationStalled || !errors.Is(err, posemodel.ErrAttemptNotAbandoned)) {
			return delegateFail(stdout, stderr, f.jsonOut, "cancel", 1, err)
		}
		if err != nil {
			return delegateFail(stdout, stderr, f.jsonOut, "cancel", 1, withDelegationLosses(errors.New(tr("attempt "+attempt.AttemptID+" is "+attempt.State+", not running",
				"a tentativa "+attempt.AttemptID+" está "+attempt.State+", não rodando")), lost))
		}
		if f.jsonOut {
			writeDelegateJSON(stdout, map[string]any{"schema": delegateCancelSchema, "attempt": attempt.AttemptID, "released": true, "run": run.RunID, "status": run.Status})
			return 0
		}
		out := render(stdout, stderr)
		out.Field("delegate.attempt", attempt.AttemptID)
		switch {
		case run.RunID == "":
			out.Field("delegate.released", tr("true: no reservation was published; the stalled marker was removed", "true: nenhuma reserva foi publicada; o marcador parado foi removido"))
		case run.Status == posemodel.ReviewRunFailed && strings.HasPrefix(run.Failure, posemodel.DelegationAbandonedCause):
			out.Field("delegate.released", tr("true: recorded as failed run "+run.RunID+" (abandoned before its run was recorded)", "true: registrada como run com falha "+run.RunID+" (abandonada antes de o run ser registrado)"))
		default:
			// The attempt had a run already: its receipt was completed with
			// it (review round 11, N3).
			out.Field("delegate.released", tr("true: completed with run "+run.RunID+", already recorded as "+run.Status, "true: concluída com o run "+run.RunID+", já registrado como "+run.Status))
		}
		return 0
	}
	if !attempt.Active {
		return delegateFail(stdout, stderr, f.jsonOut, "cancel", 1, withDelegationLosses(errors.New(tr("attempt "+attempt.AttemptID+" is "+attempt.State+", not running",
			"a tentativa "+attempt.AttemptID+" está "+attempt.State+", não rodando")), lost))
	}
	if f.dryRun {
		if f.jsonOut {
			writeDelegateJSON(stdout, map[string]any{"schema": delegateCancelSchema, "attempt": attempt.AttemptID, "requested": false, "dry_run": true, "owner": attempt.Liveness})
			return 0
		}
		out := render(stdout, stderr)
		out.Field("delegate.attempt", attempt.AttemptID)
		out.Field("delegate.owner", attempt.Liveness)
		out.Field("delegate.dry_run", tr("true (no cancellation requested)", "true (nenhum cancelamento pedido)"))
		return 0
	}
	marker, err := (posemodel.DelegationActivity{Root: store.Root}).RequestDelegationCancel(attempt.AttemptID)
	if err != nil {
		return delegateFail(stdout, stderr, f.jsonOut, "cancel", 1, err)
	}
	deadline := core.SystemClock().Now().Add(60 * time.Second)
	for (posemodel.DelegationActivity{Root: store.Root}).DelegationRunActive(marker) && core.SystemClock().Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
	}
	stopped := !(posemodel.DelegationActivity{Root: store.Root}).DelegationRunActive(marker)
	status, run := "", ""
	if after, _, err := posemodel.Delegations(store).ListDelegationAttempts(); err == nil {
		for _, a := range after {
			if a.AttemptID == attempt.AttemptID && a.Latest() != nil {
				status, run = a.Latest().Status, a.Latest().RunID
			}
		}
	}
	if f.jsonOut {
		writeDelegateJSON(stdout, map[string]any{"schema": delegateCancelSchema, "attempt": attempt.AttemptID, "requested": true, "stopped": stopped, "run": run, "status": status})
	} else {
		out := render(stdout, stderr)
		out.Field("delegate.attempt", attempt.AttemptID)
		out.Field("delegate.cancel", tr("requested", "pedido"))
		out.Field("delegate.stopped", fmt.Sprint(stopped))
		if run != "" {
			out.Field("delegate.run", run)
			out.Field("delegate.status", status)
		}
	}
	if !stopped {
		return 1
	}
	return 0
}

// withDelegationLosses names what the listing could not read beside a run it
// did not find running: the run may be the one an unreadable marker hides.
func withDelegationLosses(err error, lost []string) error {
	if len(lost) == 0 {
		return err
	}
	return fmt.Errorf("%w (%s %s)", err, tr("unread:", "não lido:"), strings.Join(lost, "; "))
}

// delegateAgentRow is one line of pose delegate agents (R14).
type delegateAgentRow struct {
	Name              string   `json:"name"`
	Vendor            string   `json:"vendor"`
	Model             string   `json:"model"`
	CLI               string   `json:"cli"`
	OnPath            bool     `json:"on_path"`
	Access            []string `json:"access"`
	Events            string   `json:"events"`
	LimitResetAt      string   `json:"limit_reset_at,omitempty"`
	Limited           bool     `json:"limited"`
	State             string   `json:"state"`
	LimitedUntil      string   `json:"limited_until,omitempty"`
	Detail            string   `json:"detail,omitempty"`
	IndependentOfLead *bool    `json:"independent_of_lead,omitempty"`
	// ReviewerLevel is the independence level the agent reaches against
	// --lead (spec pose-reviewer-independence-levels R6).
	ReviewerLevel string `json:"reviewer_level,omitempty"`
	// Unavailable names the access profiles whose dependencies are missing, with what is
	// missing and how to install it.
	Unavailable map[string]string `json:"unavailable_access,omitempty"`
}

func cmdDelegateAgents(root string, args []string, stdout, stderr io.Writer) int {
	f, problem := parseDelegateFlags(args)
	if problem == "" && len(f.positional) > 0 {
		problem = tr("no arguments", "sem argumentos")
	}
	if problem != "" {
		return delegateUsage(stdout, stderr, args, "agents", problem+"\n"+tr("Usage: ", "Uso: ")+"pose delegate agents [--agent <name>] [--access <level>] [--label <name>] [--lead <vendor>] [--json]")
	}
	store := posemodel.ProjectRead{Root: root}
	policy, path, found, err := (posemodel.DelegationSettings{Root: store.Root}).LoadDelegationPolicy()
	if err != nil {
		return delegateFail(stdout, stderr, f.jsonOut, "agents", 1, err)
	}
	labelled := map[string]bool{}
	if runs, _, err := posemodel.ReviewRuns(store).ReadReviewRuns(""); err == nil {
		for _, run := range runs {
			if f.label != "" && run.Label == f.label {
				labelled[run.Adapter] = true
			}
		}
	}
	// Availability as routing reads it (spec pose-delegation-routing R6).
	avail := posemodel.Delegations(store).DelegationAvailabilityOf(policy, core.SystemClock().Now(), true)
	// Without --lead, every row's level is reached against the session's
	// own implementation, as a seal from this session records it; one no
	// session names is an explicit unknown with the flag that resolves it
	// (batch round 31, N802).
	sessionVendor, sessionModel := "", ""
	// A declared lead resolves its model as sealing does: a bare vendor
	// takes routing.lead_models, so the level shown is the level a seal
	// records (batch round 32, N903).
	leadVendorDeclared, leadModelDeclared, _ := delegation.ParseLead(f.lead)
	if f.lead != "" {
		if identity, _, ierr := posemodel.Sealer(store).SealingIdentity(f.lead); ierr == nil && identity.Vendor == leadVendorDeclared && identity.Model != posemodel.ImplementationUnknown {
			leadModelDeclared = identity.Model
		}
	}
	if f.lead == "" {
		if identity, _, ierr := posemodel.Sealer(store).SealingIdentity(""); ierr == nil && identity.Vendor != posemodel.ImplementationUnknown {
			sessionVendor, sessionModel = identity.Vendor, identity.Model
		}
	}
	rows := []delegateAgentRow{}
	for _, name := range policy.DeclaredAgentNames() {
		agent := policy.Agents[name]
		access := make([]string, 0, len(agent.Commands))
		for level := range agent.Commands {
			access = append(access, level)
		}
		sort.Strings(access)
		if f.agent != "" && f.agent != "auto" && f.agent != name || f.access != "" && !containsString(access, f.access) || f.label != "" && !labelled[name] {
			continue
		}
		events := agent.Events
		if events == "" {
			events = posemodel.DelegationEventsPlain
		}
		a := avail[name]
		row := delegateAgentRow{Name: name, Vendor: agent.Vendor, Model: agent.Model, CLI: a.CLI, OnPath: a.OnPath, Access: access, Events: events, LimitResetAt: a.LimitResetAt,
			State: a.State, LimitedUntil: a.LimitedUntil, Detail: a.Detail}
		// limited is the state routing reads now; limit_reset_at stays the
		// reset of the last limit ever recorded.
		row.Limited = a.State == posemodel.DelegationAgentLimited
		for access, missing := range agent.MissingRequirements() {
			if row.Unavailable == nil {
				row.Unavailable = map[string]string{}
			}
			row.Unavailable[access] = tr("missing ", "falta ") + strings.Join(missing, ", ") + installHint(agent, access)
		}
		if f.lead != "" {
			independent := !strings.EqualFold(strings.TrimSpace(agent.Vendor), leadVendor(f.lead))
			row.IndependentOfLead = &independent
			row.ReviewerLevel = posemodel.ReachableReviewerLevel(leadVendorDeclared, leadModelDeclared, agent.Vendor, agent.Model)
		} else if sessionVendor != "" {
			row.ReviewerLevel = posemodel.ReachableReviewerLevel(sessionVendor, sessionModel, agent.Vendor, agent.Model)
		} else {
			row.ReviewerLevel = tr("unknown: no implementing session is detected; pass --lead <vendor>/<model>", "desconhecido: nenhuma sessão implementadora detectada; passe --lead <vendor>/<model>")
		}
		rows = append(rows, row)
	}
	if f.jsonOut {
		doc := map[string]any{"schema": delegateAgentsSchema, "configured": found, "agents": rows}
		if found {
			doc["policy"] = path
		}
		// The levels an agent decides with (R6): the policy's floor per
		// scope kind, the default routing tries first, and the levels,
		// strongest first; another vendor is preferred, not required.
		// Levels that cannot be read are said, not left out: the floor and
		// the default are what an agent decides with (batch round 34,
		// N1104).
		if levels, lerr := reviewerLevelsDoc(posemodel.ReviewSettingsFor(store.Root, store.FS)); lerr == nil {
			doc["reviewer_levels"] = levels
		} else {
			doc["reviewer_levels_error"] = lerr.Error()
			writeDelegateJSON(stdout, doc)
			return 1
		}
		writeDelegateJSON(stdout, doc)
		return 0
	}
	out := render(stdout, stderr)
	if !found {
		out.Field("delegate.agents", tr("none configured (.pose/policy/delegation.json)", "nenhum configurado (.pose/policy/delegation.json)"))
		return 0
	}
	out.Field("delegate.policy", path)
	for _, row := range rows {
		state := row.State
		switch {
		case row.State == posemodel.DelegationAgentLimited && row.LimitedUntil != "":
			state = tr("limited until ", "limitado até ") + row.LimitedUntil
		case row.State == posemodel.DelegationAgentAvailable:
			state = tr("available", "disponível")
		case row.State == posemodel.DelegationAgentMissing:
			state = tr("missing", "ausente")
		case row.Detail != "":
			state += " (" + row.Detail + ")"
		}
		value := fmt.Sprintf("%s · vendor=%s model=%s cli=%s on_path=%t access=%s events=%s", state, row.Vendor, row.Model, row.CLI, row.OnPath, strings.Join(row.Access, ","), row.Events)
		if row.LimitResetAt != "" {
			value += " last_limit_reset=" + row.LimitResetAt
			if row.Limited {
				value += tr(" (limited now)", " (limitado agora)")
			}
		}
		if row.IndependentOfLead != nil {
			value += fmt.Sprintf(" independent_of_lead=%t", *row.IndependentOfLead)
		}
		accesses := make([]string, 0, len(row.Unavailable))
		for access := range row.Unavailable {
			accesses = append(accesses, access)
		}
		sort.Strings(accesses)
		for _, access := range accesses {
			value += " unavailable_access=" + access + "(" + row.Unavailable[access] + ")"
		}
		out.Field("delegate.agent."+row.Name, value)
	}
	return 0
}

// installHint is how to install what an access profile needs, when the policy says.
func installHint(agent posemodel.DelegationAgent, access string) string {
	if install := agent.Requires[access].Install; install != "" {
		return tr("; install: ", "; instale: ") + install
	}
	return ""
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

// continuedSessionExpired matches a provider error saying the session a
// continuation resumed no longer exists: expired, unknown or not found.
// The session must be what expired: "session <id> not found" or "unknown
// session", never another noun after it, as in "session setup failed: model
// not found" (batch round 30, X47 and Y47). The identifier carries a digit
// or quotes and may follow a labelled colon, so "session id: abc-123 not
// found" matches and "invalid session configuration" does not (batch round
// 31, Config48 and Colon48). The identifier may be the placeholder the
// containment masks a private session with, and is set apart from the noun
// by a colon or a space, so "invalid session_timeout_v2" is no session
// (batch round 32, Mask49 and Token49). The placeholder is the
// containment's own marker only, so "Session [config] not found" is no
// session (batch round 33, Bracket50); and a colon ends the phrase only
// after an identifier, so "Invalid session: model not found" is the model's
// failure, not an expiry (Colon50).
//
// A bare token after an unlabelled noun and a colon is the subject of
// another failure, "Invalid session: model-v2 not found" a missing model:
// only a labelled identifier, a quoted one or the placeholder follows that
// colon (batch round 34, Typed51).
var continuedSessionExpired = regexp.MustCompile(`(?i)\b(session|thread|conversation)(\s+(id|identifier):?(\s+(["'\x60][^"'\x60\s]+["'\x60]|\[private-session\]|[\w-]*\d[\w-]*))?|:?(\s+(["'\x60][^"'\x60\s]+["'\x60]|\[private-session\]))?|\s+[\w-]*\d[\w-]*)?:?\s+(has\s+|is\s+)?(expired|not found|no longer (exists|available)|does not exist|unknown)\b|\b(unknown|expired|invalid)\s+(session|thread|conversation)(\s+(id|identifier))?(((:\s*|\s+)(["'\x60][^"'\x60\s]+["'\x60]|\[private-session\]|[\w-]*\d[\w-]*))\s*([.,;:!)\n]|$)|\s*([.,;!)\n]|$))|\bno (conversation|session|thread) found\b`)

// continuationRefused reports whether run is a continued session the agent
// refused: it launched, exited non-zero, drafted nothing, and records no
// interruption, capture limit or containment cause. Setup, capture and
// verification failures have one of those, or never launched.
func continuationRefused(root string, run posemodel.ReviewRun) bool {
	if run.RunID == "" || run.Status != posemodel.ReviewRunFailed || run.Thread == nil || run.Thread.Mode != posemodel.ReviewThreadContinued {
		return false
	}
	// Without provenance a run counts as launched, as the group's own
	// predicate counts it (accepted limit L3).
	if run.Provenance != nil && run.Provenance.ExecutionState == "not-started" {
		return false
	}
	if run.ExitCode <= 0 || run.Interruption != nil || run.LimitOf != "" {
		return false
	}
	if run.Safety != nil && run.Safety.ExecutionCause != "" {
		return false
	}
	// A run whose cleanup is unconfirmed may have left a process or its
	// resources behind: the dispatch record forbids a respawn beside it
	// (batch round 15, groups RetryUnconfirmedCleanup).
	if run.Safety != nil && (len(run.Safety.Operation.Unconfirmed) > 0 || run.Safety.Operation.Outcome != posemodel.OutcomeCompleted) {
		return false
	}
	if draft, err := posemodel.ParseReviewDraft(run.Output); err != nil || draft != nil {
		return false
	}
	// A refusal is shown, not inferred from what is absent: the agent
	// answered with a message, and its events hold no error or usage limit
	// that a provider or engine failure would leave (batch round 27,
	// G44Refusal).
	events, err := (posemodel.DelegationActivity{Root: root}).ReadDelegationEvents(run)
	if err != nil {
		return false
	}
	// A plain stream records no typed events: its answer is its output.
	if len(events) == 0 {
		return strings.TrimSpace(run.Output) != ""
	}
	answered, expired := false, false
	for _, e := range events {
		switch e.Kind {
		case posemodel.DelegationEventError:
			// The provider saying the continued session is gone is the
			// expiry a fresh session answers, not a provider failure (batch
			// round 28, G45-TypedExpiry). Every event is read: any other
			// error is a failure, whichever comes first (batch round 30,
			// X47).
			if !continuedSessionExpired.MatchString(e.Text) {
				return false
			}
			expired = true
		case posemodel.DelegationEventUsageLimit:
			return false
		case posemodel.DelegationEventMessage, posemodel.DelegationEventFinal:
			answered = answered || strings.TrimSpace(e.Text) != ""
		}
	}
	return expired || answered
}

// noteEarlyResume says, on stderr, that a resume starts before the reset the
// stopped run recorded: stdout keeps the command's single document under
// --json (spec pose-delegate-resume-overrides-a-stale-reset R1; batch round
// 14, F1 and F2).
func noteEarlyResume(attempt posemodel.DelegationAttempt, target string, stderr io.Writer) {
	latest := attempt.Latest()
	if latest == nil || latest.RunID != target || latest.Interruption == nil {
		return
	}
	reset, err := time.Parse(time.RFC3339Nano, latest.Interruption.ResetAt)
	if err != nil || !reset.After(core.SystemClock().Now()) {
		return
	}
	render(io.Discard, stderr).Hint(tr("pose delegate: resuming before the recorded reset "+latest.Interruption.ResetAt+"; if the agent is still limited, the run stops again and `--wait-until-reset` waits for it", "pose delegate: retomando antes do reset registrado "+latest.Interruption.ResetAt+"; se o agente continua limitado, o run para de novo e `--wait-until-reset` espera por ele"))
}
