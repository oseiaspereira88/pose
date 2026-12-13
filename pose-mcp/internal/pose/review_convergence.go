package pose

import (
	"fmt"
	"regexp"
	"strings"
)

// ReviewConvergence is the review policy's convergence rule (spec
// pose-review-convergence-is-policy R1): what blocks an approval, and from
// which round a review only confirms the previous round's blockers.
type ReviewConvergence struct {
	// Blocks is "high" (only a high finding blocks), "high-or-contract" (a
	// high finding, or a medium that breaks a stated requirement or a public
	// contract; the default) or "any" (every blocker the reviewer states).
	Blocks string `json:"blocks,omitempty"`
	// ConfirmationAfterRound makes every round from this one on a
	// confirmation round; 0 never confirms.
	ConfirmationAfterRound int `json:"confirmation_after_round,omitempty"`
}

const (
	ConvergenceBlocksHigh           = "high"
	ConvergenceBlocksHighOrContract = "high-or-contract"
	ConvergenceBlocksAny            = "any"
)

func (c ReviewConvergence) blocks() (string, error) {
	if c.ConfirmationAfterRound < 0 {
		return "", fmt.Errorf("pose: review policy convergence.confirmation_after_round is %d; use a round number, or 0 to never confirm", c.ConfirmationAfterRound)
	}
	switch c.Blocks {
	case "":
		return ConvergenceBlocksHighOrContract, nil
	case ConvergenceBlocksHigh, ConvergenceBlocksHighOrContract, ConvergenceBlocksAny:
		return c.Blocks, nil
	}
	return "", fmt.Errorf("pose: review policy convergence.blocks is %q; use %s, %s or %s", c.Blocks, ConvergenceBlocksHigh, ConvergenceBlocksHighOrContract, ConvergenceBlocksAny)
}

func (c ReviewConvergence) confirms(round int) bool {
	return c.ConfirmationAfterRound > 0 && round >= c.ConfirmationAfterRound
}

// ReviewConvergenceNote is the rule as the reviewer reads it in the run's
// brief notes (R2). The notes are recorded in the run, so the brief a run was
// given is verified as given, whatever the policy says later.
func ReviewConvergenceNote(c *ReviewConvergence, round int) (string, error) {
	if c == nil {
		return "", nil
	}
	blocks, err := c.blocks()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("Convergence rule (from the project's review policy, not from the implementer):\n")
	// A confirmation round has one rule, which replaces the ordinary one
	// (batch round 14, F4).
	if c.confirms(round) {
		fmt.Fprintf(&b, "- This is a confirmation round (round %d; the policy confirms from round %d on), and this rule replaces the ordinary one: state what became of each blocker of the previous round, and dispose as `blocker` only a high finding or a regression of the latest fixes, of any severity but low (say which change introduced it). Every other finding, and one raised and deferred before, is a `follow-up` with `action`, `owner` and `review_by`.\n", round, c.ConfirmationAfterRound)
		b.WriteString(convergenceMeritLine)
		return b.String(), nil
	}
	switch blocks {
	case ConvergenceBlocksHigh:
		b.WriteString("- Only a high finding is disposed `blocker`; every other finding is a `follow-up` with `action`, `owner` and `review_by`.\n")
	case ConvergenceBlocksHighOrContract:
		// The citation comes with the scenario that breaks it: a bare R-id
		// is no reason to block (batch round 32, Flow4).
		b.WriteString("- A finding is disposed `blocker` only when it is high, or medium and breaks a stated requirement (cite its R-id) or a public contract (name it), with the concrete scenario that breaks it; every other finding, low ones always, is a `follow-up` with `action`, `owner` and `review_by`.\n")
	default:
		b.WriteString("- Dispose each finding as its severity and impact call for; a low finding is still a `follow-up`, never a `blocker`.\n")
	}
	if c.ConfirmationAfterRound > 0 {
		fmt.Fprintf(&b, "- From round %d on, a review only confirms (this is round %d).\n", c.ConfirmationAfterRound, round)
	}
	b.WriteString(convergenceMeritLine)
	return b.String(), nil
}

// convergenceMeritLine asks the reviewer what the lead needs to judge each
// follow-up on its merit (spec pose-review-convergence-rule-in-the-flow R2):
// a follow-up does not block, and it is still fixed now when it is worth it.
const convergenceMeritLine = "- For each `follow-up`, say in its `action` the change you suggest and whether it is small and within this scope: the lead judges every follow-up on its merit and fixes now the ones worth it, whatever their severity.\n"

var convergenceRequirementRef = regexp.MustCompile(`\bR\d+\b`)

// ReviewConvergenceAdvisories names the blockers of a draft that the rule
// says are follow-ups (R3). They advise the reviewer; the conclusion step
// does not refuse on them: severity and disposition stay the reviewer's.
func ReviewConvergenceAdvisories(c *ReviewConvergence, round int, draft *ReviewDraft) []string {
	if c == nil || draft == nil {
		return nil
	}
	blocks, err := c.blocks()
	if err != nil {
		return []string{strings.TrimPrefix(err.Error(), "pose: ")}
	}
	confirming := c.confirms(round)
	var out []string
	for _, f := range draft.Findings {
		if f.Disposition != "blocker" {
			continue
		}
		severity := strings.ToLower(f.Severity)
		text := strings.ToLower(f.Summary)
		cites := convergenceRequirementRef.MatchString(f.Summary) || strings.Contains(text, "contract")
		regression := strings.Contains(text, "regression") || strings.Contains(text, "regressão")
		switch {
		case severity == "low" || severity == "info":
			out = append(out, fmt.Sprintf("%s is a %s blocker; the policy's convergence rule makes it a follow-up", f.ID, severity))
		case severity == "high" || severity == "critical":
		// A confirmation round's rule replaces the ordinary one: a regression
		// of the latest fixes blocks whatever the ordinary rule says.
		case confirming && regression:
		case confirming:
			out = append(out, fmt.Sprintf("%s is a %s blocker in a confirmation round and does not say it is a regression of the latest fixes", f.ID, severity))
		case blocks == ConvergenceBlocksHigh:
			out = append(out, fmt.Sprintf("%s is a %s blocker; the policy blocks only on high findings", f.ID, severity))
		case blocks == ConvergenceBlocksHighOrContract && !cites:
			out = append(out, fmt.Sprintf("%s is a %s blocker that cites no requirement (R-id) or contract it breaks", f.ID, severity))
		}
	}
	return out
}

// ReviewConvergenceContradiction says how a policy's convergence rule and
// its accepted risk severities contradict each other, "" when they agree
// (spec pose-review-convergence-rule-in-the-flow R1). A rule that lets a
// finding be a follow-up needs that finding's severity accepted as risk, or
// an approval with it open could never close: high-or-contract makes medium
// findings follow-ups, and high makes medium and low ones follow-ups. A
// policy without the rule declares nothing to contradict.
func ReviewConvergenceContradiction(p ReviewPolicy) string {
	if p.Convergence == nil {
		return ""
	}
	blocks, err := p.Convergence.blocks()
	if err != nil {
		return strings.TrimPrefix(err.Error(), "pose: ")
	}
	accepted := map[string]bool{}
	for _, s := range p.AcceptedRiskSeverities {
		accepted[s] = true
	}
	// Under any rule a low finding is a follow-up, never a blocker (batch
	// round 32, Flow3).
	need := []string{"low"}
	// A confirmation round makes every medium that is no regression a
	// follow-up, whatever the rule: once confirmation can begin, medium is
	// accepted as risk under any rule (batch round 33, N1).
	confirming := p.Convergence.ConfirmationAfterRound > 0
	if blocks == ConvergenceBlocksHighOrContract || blocks == ConvergenceBlocksHigh || confirming {
		need = []string{"low", "medium"}
	}
	var missing []string
	for _, s := range need {
		if !accepted[s] {
			missing = append(missing, s)
		}
	}
	if len(missing) == 0 {
		return ""
	}
	// Only a remedy that clears the contradiction is offered: any still
	// needs low accepted.
	remedy := "add " + strings.Join(missing, " and ") + " to accepted_risk_severities"
	if blocks != ConvergenceBlocksAny && accepted["low"] && !confirming {
		remedy += ", or set convergence.blocks to any"
	}
	rule := "convergence.blocks is " + blocks
	if confirming {
		rule += fmt.Sprintf(" with confirmation from round %d", p.Convergence.ConfirmationAfterRound)
	}
	return fmt.Sprintf("review policy %s, which makes %s findings follow-ups, but accepted_risk_severities does not accept %s: an approval with one open could not close; %s", rule, strings.Join(need, " and "), strings.Join(missing, " or "), remedy)
}
