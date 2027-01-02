package cli

import "github.com/harne8/pose-mcp/internal/delegation"

// pose delegate handoff and the choices a stopped run offers (spec
// pose-delegation-handoff R1, R7–R9). A handoff continues a stopped run with
// another agent under the same attempt; --to auto routes among the agents
// that can run the purpose, the stopped one excluded and the unavailable ones
// skipped. A run that stops interrupted in a terminal offers waiting for the
// reset, handing off or stopping there; elsewhere, and in ls and wait with
// --json, it carries next_actions instead.

import (
	"github.com/harne8/pose-mcp/internal/core"

	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

const delegateHandoffUsage = "pose delegate handoff <run> --to <agent|auto> [--detach] [--dry-run] [--json]"

func (inv Invocation) cmdDelegateHandoff(root string, args []string, stdout, stderr io.Writer) int {
	f, problem := parseDelegateFlags(args, "--to", "--detach")
	inv.placeDelegateFiles(&f)
	if problem == "" && (len(f.positional) != 1 || f.to == "") {
		problem = tr("name the run and the agent to hand it to", "nomeie o run e o agente que o recebe")
	}
	if problem != "" {
		return delegateUsage(stdout, stderr, args, "handoff", problem+"\n"+tr("Usage: ", "Uso: ")+delegateHandoffUsage)
	}
	if f.detach && !f.dryRun && !delegateSupervised() {
		return detachDelegateRun(root, "handoff", args, f, stdout, stderr)
	}
	store := cliGovernedStore(root)
	attempts, lost, err := posemodel.Delegations(store).ListDelegationAttempts()
	if err != nil {
		return delegateFail(stdout, stderr, f.jsonOut, "handoff", 1, err)
	}
	if len(lost) > 0 {
		return delegateFail(stdout, stderr, f.jsonOut, "handoff", 1, withDelegationLosses(errors.New(tr("the run history could not be read whole", "o histórico de runs não pôde ser lido inteiro")), lost))
	}
	selector := f
	selector.agent = ""
	attempt, code, err := namedAttempt(attempts, selector)
	if err != nil {
		return delegateFail(stdout, stderr, f.jsonOut, "handoff", code, err)
	}
	if attempt.Active {
		return delegateFail(stdout, stderr, f.jsonOut, "handoff", 1, errors.New(tr("attempt "+attempt.AttemptID+" is still running", "a tentativa "+attempt.AttemptID+" ainda está rodando")))
	}
	latest := attempt.Latest()
	if latest == nil {
		return delegateFail(stdout, stderr, f.jsonOut, "handoff", 1, errors.New(tr("attempt "+attempt.AttemptID+" left no record to continue; start a new run", "a tentativa "+attempt.AttemptID+" não deixou registro a continuar; inicie um novo run")))
	}
	target := latest.RunID
	if containsString(attempt.Runs, f.positional[0]) {
		target = f.positional[0]
	}
	if attempt.Purpose == posemodel.DelegationPurposeTask {
		return cmdDelegateTaskHandoff(root, store, f, attempt, *latest, target, stdout, stderr)
	}
	agent := f.to
	var route *posemodel.DelegationRoutingRecord
	// A run already handed off is continued by that run's agent: repeating
	// the command with --to auto or that agent returns the recorded
	// continuation, and another agent is refused (F01).
	recorded := false
	if runs, rerr := posemodel.ReviewRuns(store).ListReviewRuns(""); rerr == nil {
		for _, r := range runs {
			if r.HandsOffFrom != target {
				continue
			}
			recorded = true
			if agent != "auto" && agent != r.Adapter {
				return delegateFail(stdout, stderr, f.jsonOut, "handoff", 1, fmt.Errorf(tr("run %s was already handed off to %s by run %s", "o run %s já foi repassado para %s pelo run %s"), target, r.Adapter, r.RunID))
			}
			agent = r.Adapter
		}
	}
	if agent == "auto" {
		chosen, record, err := routeHandoff(store, *latest)
		if err != nil {
			if record != nil && f.jsonOut {
				writeDelegateJSON(stdout, map[string]any{"schema": delegateErrorSchema, "command": "handoff", "error": strings.TrimPrefix(err.Error(), "pose: "), "routing": record, "reason_code": posemodel.DelegationReasonCode(err)})
				return 1
			}
			return delegateFail(stdout, stderr, f.jsonOut, "handoff", 1, err)
		}
		agent, route = chosen, record
	} else if !recorded {
		// A named agent is held to the floor and opt-in a routed one is,
		// before a new continuation is dispatched (batch round 26, N32).
		if err := handoffAgentReachesFloor(store.Root, posemodel.Evidence(store), *latest, agent); err != nil {
			return delegateFail(stdout, stderr, f.jsonOut, "handoff", 2, err)
		}
	}
	plan, err := posemodel.DispatchPlans(store).PlanReviewHandoff(target, agent)
	if err != nil {
		return delegateFail(stdout, stderr, f.jsonOut, "handoff", 1, err)
	}
	if plan.PendingContinuation != nil {
		return delegateFail(stdout, stderr, f.jsonOut, "handoff", 1, errors.New(tr("a continuation of "+target+" is pending ("+plan.PendingContinuation.ID+")",
			"uma continuação de "+target+" está pendente ("+plan.PendingContinuation.ID+")")))
	}
	if route != nil {
		plan.Routing = route
	}
	plan.Purpose = attempt.Purpose
	for _, warning := range plan.Warnings {
		render(stdout, stderr).Hint("pose delegate handoff: " + warning)
	}
	if f.dryRun {
		extra := map[string]any{"hands_off_from": target, "attempt": attempt.AttemptID, "label": attempt.Label, "routing": plan.Routing}
		if plan.Existing != nil {
			extra["recorded_continuation"] = plan.Existing.RunID
		}
		argv := redactArgv(delegation.ReviewerArgv(plan.Config.Command, "{output}", "", plan.Effort, plan.Config.Effort), plan.Config)
		return delegatePrintPlan(stdout, stderr, f.jsonOut, plan, argv, extra)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if delegateSupervised() {
		plan.OnStart = supervisorHandback()
	}
	run, err := posemodel.DispatchRuns(store).RunReviewDispatchContext(ctx, plan, core.SystemClock().Now)
	handBackExisting(run, err)
	concluded := delegateAutoConclude(store.Root, posemodel.Conclusions(store), run, err, stdout, stderr)
	delegateTerminalHook(store.Root, run, err, stdout, stderr, "handoff")
	code = delegatePrintRun(stdout, stderr, f.jsonOut, "handoff", run, err, concluded, delegateRunNextActions(store, run, err)...)
	if err == nil && !f.jsonOut {
		if next, chose := offerDelegateChoices(root, run, stdout, stderr); chose {
			return next
		}
	}
	return code
}

// handoffAgentReachesFloor refuses a named handoff agent that cannot reach
// the floor the prior dispatch's opt-in and the plan require.
func handoffAgentReachesFloor(root string, ledger posemodel.EvidenceLedger, prior posemodel.ReviewRun, agent string) error {
	policy, _, _, err := (posemodel.DelegationSettings{Root: root}).LoadDelegationPolicy()
	if err != nil {
		return err
	}
	bundle, err := ledger.LoadReviewBundle(prior.BundleID)
	if err != nil {
		return err
	}
	impl, _, err := (posemodel.DelegationSettings{Root: root}).RoutingImplementation(bundle, policy, prior.Lead)
	if err != nil {
		return err
	}
	if why := signedReviewExecutionMissing(bundle, runBriefKind(prior)); why != "" {
		return errors.New(why)
	}
	return handoffAgentCheck(root, bundle.Payload.Plan, impl, policy, prior.Independence, agent)
}

// handoffAgentCheck refuses agent for a handoff of plan when it cannot reach
// the floor, or reaches only a session level the run could not prove.
func handoffAgentCheck(root string, plan posemodel.ReviewBundlePlan, impl posemodel.ReviewBundleImplementation, policy posemodel.DelegationPolicy, accepted, agent string) error {
	_, floor, err := handoffRoutingBounds(root, plan, accepted)
	if err != nil {
		return err
	}
	if candidate, ok := policy.Agents[agent]; ok && !posemodel.AgentReachesLevel(floor, impl.Vendor, impl.Model, candidate.Vendor, candidate.Model) {
		return errors.New(tr("agent "+agent+" cannot reach the independence level "+floor+" this review requires", "o agente "+agent+" não alcança o nível de independência "+floor+" que esta revisão exige"))
	} else if ok && floor == settingapi.ReviewerLevelSession {
		// A session level the run could not prove is refused before the
		// handoff is planned, as for a named dispatch (batch round 31,
		// N804).
		if why := sessionLevelUnprovable(plan, impl, candidate); why != "" {
			return errors.New("agent " + agent + ": " + why)
		}
	}
	return nil
}

// handoffRoutingBounds is reviewRoutingBounds for a continuation: the
// predecessor's opt-in was validated when it was dispatched, so it is kept
// as a floor and not checked again against a default that rose since; the
// current default still leads the candidate preference (batch round 28,
// N507).
func handoffRoutingBounds(root string, plan posemodel.ReviewBundlePlan, accepted string) (string, string, error) {
	def, err := posemodel.ReviewerIndependenceDefault(root)
	if err != nil {
		return "", "", err
	}
	floor := posemodel.PlanReviewerFloor(plan)
	if accepted != "" {
		floor = posemodel.StrongerReviewerLevel(accepted, floor)
	}
	return posemodel.StrongerReviewerLevel(def, floor), floor, nil
}

// routeHandoff routes a handoff among the agents of the stopped run's purpose,
// the stopped agent excluded (R7).
func routeHandoff(store posemodel.ProjectRead, prior posemodel.ReviewRun) (string, *posemodel.DelegationRoutingRecord, error) {
	readers, found, err := posemodel.ReviewSettingsFor(store.Root, store.FS).LoadReviewersPolicyFor(prior.Kind)
	if err != nil {
		return "", nil, err
	}
	if !found {
		return "", nil, posemodel.ErrNoReviewerAdapter
	}
	policy, _, _, err := (posemodel.DelegationSettings{Root: store.Root}).LoadDelegationPolicy()
	if err != nil {
		return "", nil, err
	}
	bundle, err := posemodel.Evidence(store).LoadReviewBundle(prior.BundleID)
	if err != nil {
		return "", nil, err
	}
	impl, from, err := (posemodel.DelegationSettings{Root: store.Root}).RoutingImplementation(bundle, policy, prior.Lead)
	if err != nil {
		return "", nil, err
	}
	if why := signedReviewExecutionMissing(bundle, runBriefKind(prior)); why != "" {
		return "", nil, errors.New(why)
	}
	eligible := []string{}
	for name := range readers.Adapters {
		if name != prior.Adapter {
			eligible = append(eligible, name)
		}
	}
	avail := posemodel.Delegations(store).DelegationAvailabilityOf(policy, core.SystemClock().Now(), true)
	// The prior dispatch's opt-in still binds the handoff (batch round 24,
	// F10).
	start, floor, err := handoffRoutingBounds(store.Root, bundle.Payload.Plan, prior.Independence)
	if err != nil {
		return "", nil, err
	}
	agent, record, err := routeByIndependence(bundle.Payload.Plan, impl, policy, eligible, from, avail, core.SystemClock().Now(), start, floor)
	if err != nil {
		return "", &record, err
	}
	if record.Step == posemodel.DelegationStepWait {
		return "", &record, errors.New(tr("every other agent is limited until "+record.WaitUntil+"; hand off after the reset, or wait for this run's reset and resume it",
			"todos os outros agentes estão limitados até "+record.WaitUntil+"; faça o handoff depois do reset, ou espere o reset deste run e o retome"))
	}
	return agent, &record, nil
}

// delegateNextAction is one way forward for a stopped run (R9).
type delegateNextAction struct {
	Action    string `json:"action"`
	Command   string `json:"command,omitempty"`
	Available bool   `json:"available"`
	Why       string `json:"why,omitempty"`
}

// delegateCancelAction leaves the attempt stopped: it has no command because
// nothing runs to stop, nothing is spent, and a later command can still
// continue the run (R8, R9).
func delegateCancelAction() delegateNextAction {
	return delegateNextAction{Action: "cancel", Available: true, Why: tr("leave the run stopped; nothing runs and the attempt's budget is kept", "deixar o run parado; nada roda e o orçamento da tentativa é mantido")}
}

// delegateNextActions lists what a stopped attempt can do next, each judged by
// the same read-only planning its command runs, so an action offered as
// available is one its command would start (R9); nil for an attempt that runs
// or concluded.
func delegateNextActions(store posemodel.ProjectRead, a posemodel.DelegationAttempt) []delegateNextAction {
	latest := a.Latest()
	if a.Active || latest == nil || latest.Status == posemodel.ReviewRunCompleted || latest.Status == posemodel.ReviewRunStale {
		return nil
	}
	if latest.Purpose == posemodel.DelegationPurposeTask {
		return delegateTaskNextActions(store.Root, posemodel.Delegations(store), a, *latest)
	}
	reason := func(err error) string { return strings.TrimPrefix(err.Error(), "pose: ") }
	var actions []delegateNextAction
	if i := latest.Interruption; latest.Status == posemodel.ReviewRunInterrupted && i != nil {
		resume := delegateNextAction{Action: "resume", Command: "pose delegate resume " + a.AttemptID}
		plan, err := posemodel.DispatchPlans(store).PlanReviewResume(latest.RunID)
		switch {
		case !i.Resumable:
			resume.Why = tr("the stop is not resumable", "a parada não é retomável")
		case err != nil:
			resume.Why = reason(err)
		case plan.PendingContinuation != nil || plan.Existing != nil:
			resume.Why = tr("the run was already continued", "o run já foi continuado")
		}
		if resume.Why == "" {
			reset, resetErr := time.Parse(time.RFC3339Nano, i.ResetAt)
			if i.ResetAt != "" && resetErr == nil && reset.After(core.SystemClock().Now()) {
				wait := delegateNextAction{Action: "wait", Command: "pose delegate resume " + a.AttemptID + " --wait-until-reset"}
				if _, err := posemodel.ReviewResumeDelay(*latest, core.SystemClock().Now(), 24*time.Hour, 0); err != nil {
					wait.Why = reason(err)
				} else {
					wait.Available = true
				}
				actions = append(actions, wait)
				// The reset belongs to the account that hit the limit: after a
				// switch of account or a renewed limit, resuming now is right
				// (spec pose-delegate-resume-overrides-a-stale-reset R2).
				resume.Available = true
				resume.Why = staleResetNote(i.ResetAt)
			} else {
				resume.Available = true
			}
		}
		actions = append(actions, resume)
	}
	handoff := delegateNextAction{Action: "handoff", Command: "pose delegate handoff " + a.AttemptID + " --to auto"}
	if agent, record, err := routeHandoff(store, *latest); err != nil {
		handoff.Why = reason(err)
	} else if plan, err := posemodel.DispatchPlans(store).PlanReviewHandoff(latest.RunID, agent); err != nil {
		handoff.Why = reason(err)
	} else if plan.PendingContinuation != nil || plan.Existing != nil {
		handoff.Why = tr("the run was already continued", "o run já foi continuado")
	} else {
		handoff.Available = true
		// The action names the level the next agent reaches, down to the
		// floor, so an unavailable preferred reviewer is not only a wait
		// (spec pose-reviewer-independence-levels R6).
		if policy, _, _, perr := (posemodel.DelegationSettings{Root: store.Root}).LoadDelegationPolicy(); perr == nil {
			if candidate, ok := policy.Agents[agent]; ok {
				level := posemodel.ReachableReviewerLevel(record.Implementation.Vendor, record.Implementation.Model, candidate.Vendor, candidate.Model)
				handoff.Why = tr("hands the review to "+agent+" at independence level "+level+", the strongest the floor allows among available agents", "passa a revisão para "+agent+" no nível de independência "+level+", o mais forte que o piso permite entre os agentes disponíveis")
			}
		}
	}
	return append(actions, handoff, delegateCancelAction())
}

// delegateRunNextActions is the ways forward of the attempt run belongs to,
// for a run that just stopped (R9).
func delegateRunNextActions(store posemodel.ProjectRead, run posemodel.ReviewRun, err error) []delegateNextAction {
	if err != nil || run.AttemptID == "" || run.Status == posemodel.ReviewRunCompleted {
		return nil
	}
	attempts, _, lerr := posemodel.Delegations(store).ListDelegationAttempts()
	if lerr != nil {
		return nil
	}
	for _, a := range attempts {
		if a.AttemptID == run.AttemptID {
			return delegateNextActions(store, a)
		}
	}
	return nil
}

// offerDelegateChoices asks, in a terminal, what to do with a run that just
// stopped interrupted: wait for its reset and resume it, hand it off to the
// first available agent, or stop here; it does nothing until answered (R8).
func offerDelegateChoices(root string, run posemodel.ReviewRun, stdout, stderr io.Writer) (int, bool) {
	if run.Status != posemodel.ReviewRunInterrupted || run.AttemptID == "" || !delegateInteractive() {
		return 0, false
	}
	store := cliGovernedStore(root)
	attempts, _, err := posemodel.Delegations(store).ListDelegationAttempts()
	if err != nil {
		return 0, false
	}
	var attempt posemodel.DelegationAttempt
	for _, a := range attempts {
		if a.AttemptID == run.AttemptID {
			attempt = a
		}
	}
	actions := delegateNextActions(store, attempt)
	menu := render(io.Discard, stderr)
	keys := map[string]delegateNextAction{}
	for _, action := range actions {
		if !action.Available || action.Action == "cancel" {
			continue
		}
		key := action.Action[:1]
		keys[key] = action
		menu.Usage("[" + key + "] " + action.Command)
	}
	// Cancelling is always offered, even as the only choice.
	menu.Usage("[c] " + tr("cancel: leave the run stopped", "cancelar: deixar o run parado"))
	menu.Usage(tr("the run stopped; choose: ", "o run parou; escolha: "))
	answer, _ := bufio.NewReader(delegateStdin).ReadString('\n')
	chosen, ok := keys[strings.ToLower(strings.TrimSpace(answer))]
	if !ok {
		return 0, false
	}
	fields := strings.Fields(chosen.Command)[2:]
	switch fields[0] {
	case "resume":
		return processInvocation().cmdDelegateResume(root, fields[1:], stdout, stderr), true
	case "handoff":
		return processInvocation().cmdDelegateHandoff(root, fields[1:], stdout, stderr), true
	}
	return 0, false
}

// staleResetNote says a recorded reset may no longer hold: it was the limit
// of the account that hit it.
func staleResetNote(resetAt string) string {
	return tr("the agent was limited until "+resetAt+"; resume now only if it is available again (another account, a renewed limit), or wait", "o agente estava limitado até "+resetAt+"; retome já só se ele voltou a estar disponível (outra conta, limite renovado), ou espere")
}

// reviewerLevelsDoc is what pose delegate agents --json states about the
// levels (spec pose-reviewer-independence-levels R6).
func reviewerLevelsDoc(settings posemodel.ReviewSettings) (map[string]any, error) {
	def, err := posemodel.ReviewerIndependenceDefault(settings.Root)
	if err != nil {
		return nil, err
	}
	policy, err := settings.GetReviewPolicy()
	if err != nil {
		return nil, err
	}
	// The effective floor of every governed kind: a declared reviewer_floor
	// or the legacy independence it maps to (batch round 24, F7).
	floors := map[string]string{}
	for _, kind := range policy.GovernedReviewKinds() {
		if level := policy.PlannedReviewerFloor(kind); level != "" {
			floors[kind] = level
		}
	}
	return map[string]any{
		"levels":  posemodel.ReviewerLevels,
		"default": def,
		"floor":   floors,
		"note":    "routing tries the default first and descends one level at a time to the floor; another vendor is preferred, not required",
	}, nil
}

// reviewerLevelsLine states a plan's floor, the project's default and the
// levels in one line (R6).
func reviewerLevelsLine(root string, plan posemodel.ReviewBundlePlan) string {
	def, err := posemodel.ReviewerIndependenceDefault(root)
	if err != nil {
		def = "unreadable (" + err.Error() + ")"
	}
	return "floor:" + posemodel.PlanReviewerFloor(plan) + " default:" + def + " levels:" + strings.Join(posemodel.ReviewerLevels, ",") + " note:routing tries the default first and descends one level at a time to the floor; another vendor is preferred, not required"
}

// reviewRoutingBounds is the level routing starts at and the floor it stops
// at: the start is review.independence_default, or the --independence
// opt-in, which may not be weaker than the default and also raises the
// floor of the dispatch; the floor is the plan's, never lowered (spec
// pose-reviewer-independence-levels R2, R3).
func reviewRoutingBounds(root string, plan posemodel.ReviewBundlePlan, optIn string) (string, string, error) {
	def, err := posemodel.ReviewerIndependenceDefault(root)
	if err != nil {
		return "", "", err
	}
	floor := posemodel.PlanReviewerFloor(plan)
	if optIn == "" {
		return posemodel.StrongerReviewerLevel(def, floor), floor, nil
	}
	if posemodel.ReviewerLevelBelow(optIn, def) {
		return "", "", errors.New(tr("--independence "+optIn+" is weaker than the project's default "+def+"; it only raises the level (pose settings set "+settingapi.SettingReviewIndependence+" lowers the default, never below the floor)", "--independence "+optIn+" é mais fraco que o padrão do projeto "+def+"; ele só eleva o nível (pose settings set "+settingapi.SettingReviewIndependence+" baixa o padrão, nunca abaixo do piso)"))
	}
	floor = posemodel.StrongerReviewerLevel(optIn, floor)
	return floor, floor, nil
}

// runBriefKind is the brief kind of a run's purpose; a run recorded before
// runs named their purpose is a review when its kind says so.
func runBriefKind(run posemodel.ReviewRun) string {
	switch run.Purpose {
	case posemodel.DelegationPurposeReview:
		return posemodel.ReviewBriefKindReview
	case posemodel.DelegationPurposeAdjudicate:
		return posemodel.ReviewBriefKindAdjudication
	case posemodel.DelegationPurposeSmoke:
		return posemodel.ReviewBriefKindSmoke
	case "":
		return run.Kind
	}
	return run.Purpose
}

// signedReviewExecutionMissing says why a signed review of bundle could not
// be authorized, "" otherwise: a bundle sealed with a known lead and no
// implementing execution gives the review's authority claim no execution,
// which a plan that requires a separate execution or another actor refuses
// at the approval, whatever vendor or model the reviewer has. It is said
// before any agent is launched (batch round 32, N905).
func signedReviewExecutionMissing(bundle posemodel.ReviewBundle, kind string) string {
	// Only a review gives a signed authority claim: a smoke run or an
	// adjudication records its verdict without one, whatever the bundle's
	// execution (batch round 33, N1002).
	if kind != posemodel.ReviewBriefKindReview {
		return ""
	}
	impl := bundle.Payload.Implementation
	if impl == nil || impl.Vendor == "" || impl.Vendor == posemodel.ImplementationUnknown || impl.ExecutionDigest != "" {
		return ""
	}
	switch bundle.Payload.Plan.Independence {
	case "same-actor-separate-execution", "different-actor":
		return "the bundle records no implementing execution, which a signed review's authority claim requires under " + bundle.Payload.Plan.Independence + "; seal it again from the implementing session"
	}
	return ""
}

// sessionLevelUnprovable says why a candidate that reaches only the session
// level could not prove it, "" otherwise: verification proves that level
// from the sealing session and the reviewer's session, so a seal without
// its execution digest, or an agent that captures no session, is never
// selected for it where the plan declares a floor (batch round 30, N704
// and N708).
func sessionLevelUnprovable(plan posemodel.ReviewBundlePlan, impl posemodel.ReviewBundleImplementation, candidate posemodel.DelegationAgent) string {
	// Only a declared floor is verified by level; a legacy plan's session
	// fallback is not (reviewerLevelShortfall).
	if plan.ReviewerFloor == "" {
		return ""
	}
	if posemodel.AgentReachesLevel(settingapi.ReviewerLevelModel, impl.Vendor, impl.Model, candidate.Vendor, candidate.Model) {
		return ""
	}
	if impl.ExecutionDigest == "" {
		return "the session level is not provable: the bundle records no sealing session; seal it again from the implementing session"
	}
	if candidate.Session == nil {
		return "the session level is not provable: the agent captures no reviewer session"
	}
	return ""
}

// withoutWaitStep is policy with the wait step removed from its fallback.
func withoutWaitStep(policy posemodel.DelegationPolicy) posemodel.DelegationPolicy {
	routing := posemodel.DelegationRouting{}
	if policy.Routing != nil {
		routing = *policy.Routing
	}
	steps := []string{}
	for _, step := range policy.Routing.RoutingSteps() {
		if step != posemodel.DelegationStepWait {
			steps = append(steps, step)
		}
	}
	routing.OnUnavailable = steps
	policy.Routing = &routing
	return policy
}

// routeByIndependence routes among the agents reaching start, then one level
// lower at a time down to floor: an agent that cannot reach the floor is
// never dispatched (spec pose-reviewer-independence-levels R3).
func routeByIndependence(plan posemodel.ReviewBundlePlan, impl posemodel.ReviewBundleImplementation, policy posemodel.DelegationPolicy, eligible []string, from string, avail map[string]posemodel.DelegationAvailability, now time.Time, start, floor string) (string, posemodel.DelegationRoutingRecord, error) {
	var record posemodel.DelegationRoutingRecord
	err := error(&posemodel.ErrNoDelegationAgentAvailable{})
	// A wait at a stronger level is kept only when no weaker permitted level
	// has an agent available now (batch round 24, F4).
	var waitAgent string
	var waitRecord posemodel.DelegationRoutingRecord
	for _, level := range posemodel.ReviewerRoutingLevels(start, floor) {
		tier := make(map[string]posemodel.DelegationAvailability, len(avail))
		for name, a := range avail {
			tier[name] = a
		}
		for name, candidate := range policy.Agents {
			if !posemodel.AgentReachesLevel(level, impl.Vendor, impl.Model, candidate.Vendor, candidate.Model) {
				a := tier[name]
				a.State, a.Detail = posemodel.DelegationAgentIneligible, "cannot reach the independence level "+level
				tier[name] = a
			} else if why := sessionLevelUnprovable(plan, impl, candidate); why != "" {
				a := tier[name]
				a.State, a.Detail = posemodel.DelegationAgentIneligible, why
				tier[name] = a
			}
		}
		var agent string
		agent, record, err = posemodel.RouteDelegation(policy, eligible, impl, from, tier, now)
		if err == nil && record.Step != posemodel.DelegationStepWait {
			return agent, record, nil
		}
		// A wait the steps reach before a later one hides an agent of this
		// level available now: it is routed first (batch round 26, N31).
		if err == nil {
			if ready, readyRecord, rerr := posemodel.RouteDelegation(withoutWaitStep(policy), eligible, impl, from, tier, now); rerr == nil {
				return ready, readyRecord, nil
			}
		}
		if err == nil && waitAgent == "" {
			waitAgent, waitRecord = agent, record
		}
	}
	if waitAgent != "" {
		return waitAgent, waitRecord, nil
	}
	return "", record, err
}
