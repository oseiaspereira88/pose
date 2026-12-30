package pose

// Routing of delegated runs (spec pose-delegation-routing R5–R9). --agent auto
// orders the agents that can run a purpose by routing.prefer, then by the steps
// of routing.on_unavailable, and takes the first available one. Availability is
// read from the path and from the recorded runs; only a configured probe runs
// anything, so routing never spends a run to discover a blocked vendor. Every
// run records the decision and the independence it achieved.

import (
	"github.com/harne8/pose-mcp/internal/delegation"

	"context"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
)

type DelegationAvailability = delegation.DelegationAvailability
type DelegationRoutingCandidate = delegation.DelegationRoutingCandidate
type DelegationRoutingRecord = delegation.DelegationRoutingRecord
type ErrNoDelegationAgentAvailable = delegation.ErrNoDelegationAgentAvailable

const DelegationAgentAvailable = delegation.DelegationAgentAvailable
const DelegationAgentLimited = delegation.DelegationAgentLimited
const DelegationAgentMissing = delegation.DelegationAgentMissing
const DelegationAgentProbeFailed = delegation.DelegationAgentProbeFailed
const DelegationAgentIneligible = delegation.DelegationAgentIneligible
const DelegationAgentUnknown = delegation.DelegationAgentUnknown
const DelegationStepPreferred = delegation.DelegationStepPreferred
const DelegationStepExplicit = delegation.DelegationStepExplicit
const ImplementationFromBundle = delegation.ImplementationFromBundle
const ImplementationFromPolicy = delegation.ImplementationFromPolicy
const ImplementationFromLead = delegation.ImplementationFromLead
const ImplementationFromNone = delegation.ImplementationFromNone
const ImplementationFromSession = delegation.ImplementationFromSession

// DeclaredAgentNames lists the agents in the order the policy file declares
// them; a policy converted from schema 1 has them in name order.
func (p DelegationPolicy) DeclaredAgentNames() []string {
	if len(p.agentOrder) == len(p.Agents) {
		ok := true
		for _, name := range p.agentOrder {
			if _, found := p.Agents[name]; !found {
				ok = false
			}
		}
		if ok {
			return append([]string{}, p.agentOrder...)
		}
	}
	return p.AgentNames()
}

// RoutingImplementation is the identity a run of bundle is routed against
// (R1, R4): the bundle's, the policy's for a bundle sealed before bundles
// recorded it, the --lead given, or none.
func (s DelegationSettings) RoutingImplementation(bundle ReviewBundle, policy DelegationPolicy, lead string) (ReviewBundleImplementation, string, error) {
	if impl := bundle.Payload.Implementation; impl != nil {
		return *impl, ImplementationFromBundle, nil
	}
	if p := policy.Provenance; p != nil && p.Implementation != (ModelIdentity{}) {
		id, err := normalizeModelIdentity(p.Implementation)
		if err == nil {
			out := ReviewBundleImplementation{Principal: id.Principal, Vendor: id.Vendor, Model: id.Model, Source: ImplementationDeclared}
			if id.Execution != "" {
				out.ExecutionDigest = digestBytes([]byte(id.Execution))
			}
			return out, ImplementationFromPolicy, nil
		}
	}
	if lead != "" {
		var leadModels map[string]string
		if policy.Routing != nil {
			leadModels = policy.Routing.LeadModels
		}
		id, _, err := SessionIdentity(func(string) string { return "" }, lead, leadModels)
		if err != nil {
			return ReviewBundleImplementation{}, "", err
		}
		return id, ImplementationFromLead, nil
	}
	return ReviewBundleImplementation{Vendor: ImplementationUnknown, Model: ImplementationUnknown, Source: ImplementationDetected}, ImplementationFromNone, nil
}

// DelegationAvailabilityOf reads every agent's availability (R6). probe runs
// the configured probes of agents that are otherwise available.
func (s DelegationHistory) DelegationAvailabilityOf(policy DelegationPolicy, now time.Time, probe bool) map[string]DelegationAvailability {
	return s.DelegationAvailabilityOfContext(context.Background(), policy, now, probe)
}

// DelegationAvailabilityOfContext stops probing when the routing caller leaves.
func (s DelegationHistory) DelegationAvailabilityOfContext(ctx context.Context, policy DelegationPolicy, now time.Time, probe bool) map[string]DelegationAvailability {
	lastRun := map[string]ReviewRun{}
	lastLimit := map[string]string{}
	runs, lost, err := s.readRuns("")
	historyLoss := ""
	switch {
	case err != nil:
		historyLoss = err.Error()
	case len(lost) > 0:
		historyLoss = strings.Join(lost, "; ")
	default:
		// By the instants the runs started, not by their spelling: fractions of
		// a second are written with as many digits as they need.
		sort.SliceStable(runs, func(i, j int) bool {
			a, errA := time.Parse(time.RFC3339Nano, runs[i].StartedAt)
			b, errB := time.Parse(time.RFC3339Nano, runs[j].StartedAt)
			return errA == nil && errB == nil && a.Before(b)
		})
		for _, run := range runs {
			lastRun[run.Adapter] = run
			if run.Interruption != nil && run.Interruption.Cause == "usage-limit" {
				lastLimit[run.Adapter] = run.Interruption.ResetAt
			}
		}
	}
	out := map[string]DelegationAvailability{}
	for _, name := range policy.DeclaredAgentNames() {
		agent := policy.Agents[name]
		a := DelegationAvailability{Agent: name, CLI: delegationAgentCLI(agent), LimitResetAt: lastLimit[name], State: DelegationAgentAvailable}
		_, lookErr := exec.LookPath(a.CLI)
		a.OnPath = lookErr == nil
		last, ran := lastRun[name]
		switch {
		case !a.OnPath:
			a.State, a.Detail = DelegationAgentMissing, "its CLI "+a.CLI+" is not on the path"
		case historyLoss != "":
			a.State, a.Detail = DelegationAgentUnknown, "the run history could not be read whole: "+historyLoss
		case ran && last.Interruption != nil && last.Interruption.Cause == "usage-limit":
			if at, err := time.Parse(time.RFC3339Nano, last.Interruption.ResetAt); err == nil && at.After(now) {
				a.State, a.LimitedUntil = DelegationAgentLimited, at.UTC().Format(time.RFC3339Nano)
				a.Detail = "limited until " + a.LimitedUntil
			} else if err != nil {
				// A limit with no known reset blocks the agent without a wait.
				a.State, a.Detail = DelegationAgentLimited, "its last run hit a usage limit with no known reset"
			}
		}
		if probe && a.State == DelegationAgentAvailable && agent.Probe != nil {
			if err := runDelegationProbe(ctx, *agent.Probe, policy.EnvUnset); err != nil {
				a.State, a.Detail = DelegationAgentProbeFailed, "its probe failed: "+err.Error()
			}
		}
		out[name] = a
	}
	return out
}

func delegationAgentCLI(agent DelegationAgent) string {
	if agent.CLI != "" {
		return agent.CLI
	}
	for _, access := range delegationAccessLevels {
		if argv := agent.Commands[access]; len(argv) > 0 {
			return argv[0]
		}
	}
	return ""
}

// runDelegationProbe runs a probe within its bound, without the parent
// agent's session variables, discarding its output.
func runDelegationProbe(parent context.Context, probe DelegationProbe, envUnset []string) error {
	bound := delegationProbeDefaultBound
	if probe.Timeout != "" {
		if d, err := time.ParseDuration(probe.Timeout); err == nil && d > 0 {
			bound = d
		}
	}
	ctx, cancel := context.WithTimeout(parent, bound)
	defer cancel()
	cmd := engineEffects().NewProcessContext(ctx, probe.Command[0], probe.Command[1:]...)
	cmd.Env, _ = withoutParentSession(os.Environ(), envUnset)
	cmd.WaitDelay = time.Second
	err := engineEffects().Run(cmd)
	if parent.Err() != nil {
		return parent.Err()
	}
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("no answer within %s", bound)
	}
	return err
}

// RouteDelegation picks the agent of a run among eligible, in the policy's
// declared order (R5, R7). The record lists every candidate it considered and
// why it skipped it.
func RouteDelegation(policy DelegationPolicy, eligible []string, impl ReviewBundleImplementation, from string, avail map[string]DelegationAvailability, now time.Time) (string, DelegationRoutingRecord, error) {
	r := delegation.Routing{Order: policy.DeclaredAgentNames(), Agents: make(map[string]delegation.Agent, len(policy.Agents)), Prefer: policy.Routing.RoutingPrefer(), Steps: policy.Routing.RoutingSteps(), MaxWait: policy.Routing.RoutingMaxWait()}
	for name, a := range policy.Agents {
		r.Agents[name] = delegation.Agent{Vendor: a.Vendor, Model: a.Model}
	}
	return delegation.RouteDelegation(r, eligible, impl, from, avail, now)
}
func delegationWaitCandidate(considered []string, avail map[string]DelegationAvailability, now time.Time, maxWait time.Duration) (string, string, bool) {
	return delegation.WaitCandidate(considered, avail, now, maxWait)
}
func ExplicitDelegationRoute(name string, impl ReviewBundleImplementation, from string) DelegationRoutingRecord {
	return delegation.ExplicitDelegationRoute(name, impl, from)
}
