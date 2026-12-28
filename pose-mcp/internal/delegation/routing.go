package delegation

import (
	"strings"
	"time"
)

// ReviewBundleImplementation is the identity recorded in a sealed bundle.
// ExecutionDigest binds the sealing session's reference without storing it.
type ReviewBundleImplementation struct {
	Principal       string `json:"principal,omitempty"`
	Vendor          string `json:"vendor"`
	Model           string `json:"model"`
	ExecutionDigest string `json:"execution_digest,omitempty"`
	Source          string `json:"source"`
	// Replaces names the bundle of the same content whose identity this seal
	// replaced, so the replacement governs whatever the seal instants say
	// (spec pose-delegation-routing D3).
	Replaces string `json:"replaces,omitempty"`
}

// Routing defaults (spec pose-delegation-routing R5, R7).
const (
	DelegationPreferOpposite = "opposite-vendor-of-implementation"
	DelegationPreferAny      = "any"
	DelegationStepOtherModel = "same-vendor-other-model"
	DelegationStepWait       = "wait"
	DelegationStepSameModel  = "same-model"
)

// Availability states of an agent (R6).
const (
	DelegationAgentAvailable   = "available"
	DelegationAgentLimited     = "limited"
	DelegationAgentMissing     = "missing"
	DelegationAgentProbeFailed = "probe-failed"
	DelegationAgentIneligible  = "ineligible"
	// DelegationAgentUnknown means the run history could not be read whole:
	// a run that cannot be read may be the limit that blocks the agent.
	DelegationAgentUnknown = "unknown"
)

// DelegationStepPreferred and DelegationStepExplicit name how a run's agent
// was chosen besides the fallback steps.
const (
	DelegationStepPreferred = "preferred"
	DelegationStepExplicit  = "explicit"
)

// DelegationAvailability is what routing knows of an agent now.
type DelegationAvailability struct {
	Agent  string `json:"agent"`
	CLI    string `json:"cli"`
	OnPath bool   `json:"on_path"`
	// LimitResetAt is the reset of the last recorded usage limit; State is
	// limited only while the agent's last run is that limit and it is ahead.
	LimitResetAt string `json:"limit_reset_at,omitempty"`
	State        string `json:"state"`
	LimitedUntil string `json:"limited_until,omitempty"`
	Detail       string `json:"detail,omitempty"`
}

// DelegationRoutingCandidate is one agent routing considered.
type DelegationRoutingCandidate struct {
	Agent   string `json:"agent"`
	Vendor  string `json:"vendor"`
	Model   string `json:"model"`
	Group   string `json:"group"`
	State   string `json:"state"`
	Skipped string `json:"skipped,omitempty"`
}

// DelegationRoutingRecord is the routing decision a run records (R8).
type DelegationRoutingRecord struct {
	Requested string `json:"requested"`
	Prefer    string `json:"prefer,omitempty"`
	// Implementation is the identity the run was routed against, and From
	// where it was read: the sealed bundle, the policy (a bundle sealed before
	// bundles recorded it), --lead, or none.
	Implementation     ReviewBundleImplementation   `json:"implementation"`
	ImplementationFrom string                       `json:"implementation_from"`
	Candidates         []DelegationRoutingCandidate `json:"candidates,omitempty"`
	Step               string                       `json:"step"`
	WaitUntil          string                       `json:"wait_until,omitempty"`
}

// Where a routing implementation was read.
const (
	ImplementationFromBundle = "bundle"
	ImplementationFromPolicy = "policy"
	ImplementationFromLead   = "lead"
	ImplementationFromNone   = "none"
	// ImplementationFromSession is the launching session, the implementation
	// a task is routed against (spec pose-delegation-task R10).
	ImplementationFromSession = "session"
)

// ErrNoDelegationAgentAvailable means routing found no agent it may start.
type ErrNoDelegationAgentAvailable struct{ Record DelegationRoutingRecord }

func (e *ErrNoDelegationAgentAvailable) Error() string {
	reasons := make([]string, 0, len(e.Record.Candidates))
	for _, c := range e.Record.Candidates {
		reasons = append(reasons, c.Agent+": "+c.Skipped)
	}
	return "pose: no agent is available for this run (" + strings.Join(reasons, "; ") + ")"
}

type Agent struct{ Vendor, Model string }
type Routing struct {
	Order   []string
	Agents  map[string]Agent
	Prefer  string
	Steps   []string
	MaxWait time.Duration
}

func normalizeIdentityPart(v string) string { return strings.ToLower(strings.TrimSpace(v)) }
func knownIdentityPart(v string) bool       { return v != "" && v != "unknown" }

// RouteDelegation picks the agent of a run among eligible, in the policy's
// declared order (R5, R7). The record lists every candidate it considered and
// why it skipped it.
func RouteDelegation(policy Routing, eligible []string, impl ReviewBundleImplementation, from string, avail map[string]DelegationAvailability, now time.Time) (string, DelegationRoutingRecord, error) {
	record := DelegationRoutingRecord{Requested: "auto", Prefer: policy.Prefer, Implementation: impl, ImplementationFrom: from}
	isEligible := map[string]bool{}
	for _, name := range eligible {
		isEligible[name] = true
	}
	impl.Vendor, impl.Model = normalizeIdentityPart(impl.Vendor), normalizeIdentityPart(impl.Model)
	knownVendor := knownIdentityPart(impl.Vendor)
	groups := map[string][]string{}
	for _, name := range policy.Order {
		if !isEligible[name] {
			continue
		}
		agent := policy.Agents[name]
		vendor, model := normalizeIdentityPart(agent.Vendor), normalizeIdentityPart(agent.Model)
		// A difference is proved only between identities both known: an agent
		// whose vendor is unknown is not the opposite vendor, and one whose
		// model is unknown is not another model (D2); it waits for the last
		// step.
		group := DelegationStepPreferred
		if record.Prefer == DelegationPreferOpposite && knownVendor {
			switch {
			case !knownIdentityPart(vendor):
				group = DelegationStepSameModel
			case vendor == impl.Vendor:
				group = DelegationStepSameModel
				if knownIdentityPart(impl.Model) && knownIdentityPart(model) && model != impl.Model {
					group = DelegationStepOtherModel
				}
			}
		}
		groups[group] = append(groups[group], name)
	}
	considered := []string{}
	consider := func(group string) string {
		for _, name := range groups[group] {
			agent, a := policy.Agents[name], avail[name]
			c := DelegationRoutingCandidate{Agent: name, Vendor: agent.Vendor, Model: agent.Model, Group: group, State: a.State}
			if a.State != DelegationAgentIneligible {
				considered = append(considered, name)
			}
			if a.State == DelegationAgentAvailable {
				record.Candidates = append(record.Candidates, c)
				return name
			}
			c.Skipped = a.Detail
			if c.Skipped == "" {
				c.Skipped = a.State
			}
			record.Candidates = append(record.Candidates, c)
		}
		return ""
	}
	if name := consider(DelegationStepPreferred); name != "" {
		record.Step = DelegationStepPreferred
		return name, record, nil
	}
	for _, step := range policy.Steps {
		if step == DelegationStepWait {
			if name, until, ok := WaitCandidate(considered, avail, now, policy.MaxWait); ok {
				record.Step, record.WaitUntil = DelegationStepWait, until
				return name, record, nil
			}
			continue
		}
		if name := consider(step); name != "" {
			record.Step = step
			return name, record, nil
		}
	}
	return "", record, &ErrNoDelegationAgentAvailable{Record: record}
}

// WaitCandidate applies the wait step only when every earlier
// candidate is limited with a known reset within maxWait, and picks the one
// that resets first.
func WaitCandidate(considered []string, avail map[string]DelegationAvailability, now time.Time, maxWait time.Duration) (string, string, bool) {
	if len(considered) == 0 {
		return "", "", false
	}
	best, bestAt := "", time.Time{}
	for _, name := range considered {
		a := avail[name]
		at, err := time.Parse(time.RFC3339Nano, a.LimitedUntil)
		if a.State != DelegationAgentLimited || err != nil || at.Sub(now) > maxWait {
			return "", "", false
		}
		if best == "" || at.Before(bestAt) {
			best, bestAt = name, at
		}
	}
	return best, bestAt.UTC().Format(time.RFC3339Nano), true
}

// ExplicitDelegationRoute records an agent named with --agent (R9).
func ExplicitDelegationRoute(name string, impl ReviewBundleImplementation, from string) DelegationRoutingRecord {
	return DelegationRoutingRecord{Requested: name, Implementation: impl, ImplementationFrom: from, Step: DelegationStepExplicit}
}
