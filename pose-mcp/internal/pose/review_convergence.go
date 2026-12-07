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
	switch blocks {
	case ConvergenceBlocksHigh:
		b.WriteString("- Only a high finding is disposed `blocker`; every other finding is a `follow-up` with `action`, `owner` and `review_by`.\n")
	case ConvergenceBlocksHighOrContract:
		b.WriteString("- A finding is disposed `blocker` only when it is high, or medium and breaks a stated requirement (cite its R-id) or a public contract (name it); every other finding, low ones always, is a `follow-up` with `action`, `owner` and `review_by`.\n")
	default:
		b.WriteString("- Dispose each finding as its severity and impact call for; a low finding is still a `follow-up`, never a `blocker`.\n")
	}
	if c.confirms(round) {
		fmt.Fprintf(&b, "- This is a confirmation round (round %d; the policy confirms from round %d on): state what became of each blocker of the previous round, and block only on a high finding or on a regression of the latest fixes (say which change introduced it). A finding raised and deferred before stays a follow-up.\n", round, c.ConfirmationAfterRound)
	}
	return b.String(), nil
}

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
		case blocks == ConvergenceBlocksHigh:
			out = append(out, fmt.Sprintf("%s is a %s blocker; the policy blocks only on high findings", f.ID, severity))
		case confirming && !regression:
			out = append(out, fmt.Sprintf("%s is a %s blocker in a confirmation round and does not say it is a regression of the latest fixes", f.ID, severity))
		case blocks == ConvergenceBlocksHighOrContract && !cites:
			out = append(out, fmt.Sprintf("%s is a %s blocker that cites no requirement (R-id) or contract it breaks", f.ID, severity))
		}
	}
	return out
}
