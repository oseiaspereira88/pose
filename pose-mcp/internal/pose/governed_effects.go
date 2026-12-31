package pose

import "fmt"

// AgencyReadinessPolicyVersion adopts governed effects (spec
// pose-governed-effect-enforcement): once adopted, an unsatisfied action
// request that restricts start, closeout or release refuses that transition
// at the domain write point, whichever surface calls it. An instance that
// does not adopt keeps its documented behaviour; an engine update never adds
// the gate on its own.
const AgencyReadinessPolicyVersion = 1

// AgencyReadinessAdopted reads the review policy's capability.
func (s ReviewSettings) AgencyReadinessAdopted() (bool, error) {
	policy, err := s.GetReviewPolicy()
	if err != nil {
		return false, err
	}
	return policy.AgencyReadinessVersion == AgencyReadinessPolicyVersion, nil
}

type EffectReader struct {
	list   func(string, string) ([]Spec, error)
	source func() func([]Spec) ([]Obligation, error)
}

func EffectsFor[S readInput](input S) EffectReader {
	return effectsInWalk(projectRead(input), proofWalk{})
}

func effectsInWalk(s ProjectRead, walk proofWalk) EffectReader {
	return EffectReader{
		list: Specs(s).List,
		source: func() func([]Spec) ([]Obligation, error) {
			read := actionRequestObligationSource
			if read == nil {
				return nil
			}
			return func(specs []Spec) ([]Obligation, error) {
				project := obligationsInWalk(s, walk).CurrentObligationSnapshot().Project
				return read(actionProjectionInWalk(s, walk), project, specs, false, nil, actionObservation{})
			}
		},
	}
}

// GovernedEffectRestrictions returns the action-request obligations that
// restrict phase for the given specs (all specs when slugs is empty). It is
// recomputed at every call: a write gate never trusts an earlier read.
//
// Only action requests are enforced here. Dependencies, review and evidence
// already have their own gates at these points, and the projection is not a
// second policy engine on top of them.
func (s EffectReader) GovernedEffectRestrictions(phase string, slugs []string) ([]Obligation, error) {
	actions := s.source()
	if actions == nil {
		return nil, nil
	}
	all, err := s.list("", "")
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, slug := range slugs {
		want[slug] = true
	}
	var specs []Spec
	for _, sp := range all {
		if len(slugs) == 0 || want[sp.Slug] {
			specs = append(specs, sp)
		}
	}
	obligations, err := actions(specs)
	if err != nil {
		return nil, err
	}
	var out []Obligation
	for _, o := range obligations {
		if o.Restricts(phase) {
			out = append(out, o)
		}
	}
	return out, nil
}

// governedEffectDiagnostic renders one restriction as the typed cause the
// refusing surface reports.
func governedEffectDiagnostic(o Obligation, phase, ref string) Diagnostic {
	d := NewDiagnostic("action-request-pending", fmt.Sprintf("%s restricts %s: %s", o.Source.Detail, phase, o.Message), ref, o.Source.Detail)
	d.NextStep = cloneActionNextStep(o.NextStep)
	if d.NextStep != nil {
		d.Condition = d.NextStep.Reason
	}
	return d
}

// ReleaseGovernedRefusal is the refusal a release write reports when an
// adopted, unsatisfied action request restricts the release of one of its
// specs. Empty when the capability is not adopted or nothing restricts.
func (s ReleasePlanner) ReleaseGovernedRefusal(specs []string) ([]Diagnostic, error) {
	adopted, err := s.adopted()
	if err != nil || !adopted {
		return nil, err
	}
	restrictions, err := s.restrictions(PhaseRelease, specs)
	if err != nil {
		return nil, err
	}
	var out []Diagnostic
	for _, o := range restrictions {
		out = append(out, governedEffectDiagnostic(o, PhaseRelease, "release"))
	}
	return out, nil
}
