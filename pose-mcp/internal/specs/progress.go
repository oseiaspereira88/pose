package specs

import (
	"sort"
	"strings"
)

// Progress evaluates milestone membership and approval under the active policy.
type Progress struct {
	Roadmaps                                          RoadmapCatalogue
	Specs                                             Catalogue
	Adopted                                           func() (bool, error)
	Closed, Approved                                  func(string) (bool, error)
	Refused, ExternalDone, Historical, LocalMilestone func(string) bool
	Canonical, SoleMember                             func(string) (string, bool)
	Terminal                                          map[string]bool
}

// ReachedMilestones lists the scopes of the milestones of roadmaps not yet done
// whose members are all terminal and which hold no approval: the milestones
// `pose close` can be asked for (spec pose-milestone-closes-when-reached). A spec
// keeps the ones it is a member of. It runs the review of each one, so it is for a
// single close; a whole-repository read uses milestonesWithRecordedApproval.
func (p Progress) ReachedMilestones(spec string) ([]string, error) {
	candidates, err := p.MilestonesWithTerminalMembers(spec, "")
	if err != nil {
		return nil, err
	}
	reached := []string{}
	if adopted, err := p.Adopted(); err != nil {
		return reached, err
	} else if adopted {
		// Under an adopted closeout review policy, only the explicit close
		// makes a milestone terminal: reached means no receipt yet.
		for _, ref := range candidates {
			closed, err := p.Closed(ref)
			if err != nil {
				return reached, err
			}
			if !closed {
				reached = append(reached, ref)
			}
		}
		return reached, nil
	}
	for _, ref := range candidates {
		// Its only member has just closed, uncommitted, so its verification cannot
		// answer yet: only a refusal recorded on the milestone says it will not stand.
		if member, inherits := p.SoleMember(ref); inherits && member == spec && !p.Refused(ref) {
			continue
		}
		approved, err := p.Approved(ref)
		if err != nil {
			return reached, err
		}
		if !approved {
			reached = append(reached, ref)
		}
	}
	return reached, nil
}

// MilestonesWithTerminalMembers lists the milestones of roadmaps not yet done whose
// members are all terminal. A spec keeps the ones it is a member of; a scope, a
// milestone or a roadmap, keeps the ones inside it.
func (p Progress) MilestonesWithTerminalMembers(spec, scope string) ([]string, error) {
	roadmaps, err := p.Roadmaps.List()
	if err != nil {
		return nil, err
	}
	specs, err := p.Specs.List("", "")
	if err != nil {
		return nil, err
	}
	statuses := map[string]string{}
	for _, sp := range specs {
		statuses[sp.Slug] = sp.Status
	}
	adopted, _ := p.Adopted()
	found := []string{}
	for _, rm := range roadmaps {
		// Under an adopted closeout review policy a done roadmap closed by
		// its receipt keeps its milestones as candidates: they leave only
		// when the terminal projection stands. A roadmap closed before
		// adoption keeps the contract it was sealed under (review round 7,
		// N28); doctor reports one whose closure no longer verifies.
		if rm.Status == "done" && (!adopted || p.Historical(rm.Slug)) {
			continue
		}
		for _, milestone := range rm.Milestones {
			ref := "milestone:" + rm.Slug + "/" + milestone.ID
			if scope != "" && scope != ref && scope != "roadmap:"+rm.Slug {
				continue
			}
			if MembersTerminal(milestone, statuses, spec, p.Canonical, p.ExternalDone, p.Terminal) {
				found = append(found, ref)
			}
		}
	}
	return found, nil
}

// RoadmapsReachedBy lists the roadmaps a spec leaves with every milestone approved, which
// the close of a member names when its milestone inherits its approval.
func (p Progress) RoadmapsReachedBy(spec string) ([]string, error) {
	roadmaps, err := p.Roadmaps.List()
	if err != nil {
		return nil, err
	}
	found := []string{}
	if adopted, err := p.Adopted(); err != nil || adopted {
		// Adopted: a member's close leaves its milestone reached, never closed.
		return found, err
	}
	for _, rm := range roadmaps {
		for _, milestone := range rm.Milestones {
			if member, ok := p.SoleMember("milestone:" + rm.Slug + "/" + milestone.ID); ok && member == spec {
				if !p.Refused("milestone:"+rm.Slug+"/"+milestone.ID) && p.roadmapReachedApartFrom(rm.Slug, milestone.ID) {
					found = append(found, rm.Slug)
				}
				break
			}
		}
	}
	return found, nil
}

// RoadmapReached reports that every milestone of a roadmap not yet done is approved, so
// `pose close roadmap:` is the next step.
func (p Progress) RoadmapReached(slug string) bool {
	return p.roadmapReachedApartFrom(slug, "")
}

// roadmapReachedApartFrom leaves out one milestone: the close of its only member has
// just run and is not committed, so its verification cannot answer yet.
func (p Progress) roadmapReachedApartFrom(slug, closing string) bool {
	rm, err := p.Roadmaps.Get(slug)
	if err != nil || rm.Status == "done" || len(rm.Milestones) == 0 {
		return false
	}
	adopted, err := p.Adopted()
	if err != nil {
		return false
	}
	for _, milestone := range rm.Milestones {
		if milestone.ID == closing {
			continue
		}
		if adopted {
			if closed, err := p.Closed("milestone:" + slug + "/" + milestone.ID); err != nil || !closed {
				return false
			}
			continue
		}
		if approved, err := p.Approved("milestone:" + slug + "/" + milestone.ID); err != nil || !approved {
			return false
		}
	}
	return true
}

// StartWarnings reports the milestones named in the after: of the milestones a spec
// belongs to that hold no approval. Other forms of after: are not milestones of this
// roadmap, and readiness answers for them. A warning never refuses, so what cannot be
// read is a warning too.
func (p Progress) StartWarnings(spec string) []string {
	roadmaps, err := p.Roadmaps.List()
	if err != nil {
		return []string{"the milestones before this spec could not be read: " + err.Error()}
	}
	found := map[string]string{}
	for _, rm := range roadmaps {
		for _, milestone := range rm.Milestones {
			member := false
			for _, raw := range milestone.Specs {
				slug, external := p.Canonical(raw)
				member = member || !external && strings.TrimPrefix(slug, "spec:") == spec
			}
			if !member {
				continue
			}
			for _, after := range milestone.After {
				if !strings.Contains(after, ":") {
					after = "milestone:" + rm.Slug + "/" + after
				}
				if !p.LocalMilestone(after) {
					continue
				}
				approved, err := p.Approved(after)
				// Under an adopted closeout review policy a predecessor is
				// closed by its explicit close, not by its approval or its
				// exemption (review round 10, N35).
				if adopted, adoptErr := p.Adopted(); err == nil && adoptErr == nil && adopted {
					approved, err = p.Closed(after)
				}
				if err != nil {
					found[after] = after + " comes before this spec and its approval could not be read: " + err.Error()
				} else if !approved {
					found[after] = after + " comes before this spec and is not closed: pose close " + after
				}
			}
		}
	}
	out := make([]string, 0, len(found))
	for _, warning := range found {
		out = append(out, warning)
	}
	sort.Strings(out)
	return out
}
