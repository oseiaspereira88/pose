package pose

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ValidateReviewGroupName refuses a review group name that is not a slug.
func ValidateReviewGroupName(group string) error {
	if !reviewGroupNameRE.MatchString(group) {
		return fmt.Errorf("pose: review group name %q is not a slug", group)
	}
	return nil
}

// ReviewGroupMemberOf returns the place of the next bundle of a review group:
// the group's last completed review run, whose session the next member's
// first round continues, or no prior for the group's first member (spec
// pose-review-groups-share-a-session R3).
func (s Store) ReviewGroupMemberOf(group string) (*ReviewGroupMember, error) {
	if !reviewGroupNameRE.MatchString(group) {
		return nil, fmt.Errorf("pose: review group name %q is not a slug", group)
	}
	// The records are read without verifying every run's transcript: only
	// the chosen predecessor's is checked, so an unrelated damaged run never
	// blocks a group (review round 1, group-global-transcripts).
	runs, _, err := s.reviewRunRecords()
	if err != nil {
		return nil, err
	}
	members := []ReviewRun{}
	earlier := 0
	for _, run := range runs {
		if run.Group != group || run.Kind != ReviewBriefKindReview {
			continue
		}
		earlier++
		if run.Status == ReviewRunCompleted && run.SupersededBy == "" {
			members = append(members, run)
		}
	}
	member := &ReviewGroupMember{Group: group}
	if len(members) == 0 {
		if earlier > 0 {
			// The group has runs but none completed: the member starts a new
			// session and says why (review round 10).
			member.Unusable = fmt.Sprintf("none of the group's %d earlier runs completed", earlier)
		}
		return member, nil
	}
	// Ordered by the instant each run ended, not by its spelling: RFC 3339
	// with and without a fraction do not sort as text (review round 1,
	// group-latest-order).
	ended := func(r ReviewRun) time.Time {
		at, _ := time.Parse(time.RFC3339Nano, r.EndedAt)
		return at
	}
	sort.SliceStable(members, func(i, j int) bool {
		if a, b := ended(members[i]), ended(members[j]); !a.Equal(b) {
			return a.Before(b)
		}
		return members[i].RunID < members[j].RunID
	})
	last := members[len(members)-1]
	// The record must stand (its witness and attempt reservation verify)
	// before its session is reused (review round 3,
	// group-r2-unwitnessed-predecessor).
	if why := s.groupPredecessorVerified(last); why != "" {
		member.Unusable = "the group's last run " + last.RunID + " does not verify: " + why
		return member, nil
	}
	if why := s.checkReviewRunTranscript(last); why != "" {
		// Not an error: the member starts a new session and the run records
		// why (review round 2, N4).
		member.Unusable = "the group's last run " + last.RunID + " cannot be continued: " + why
		return member, nil
	}
	member.Prior = &last
	return member, nil
}

// ReviewGroupProposal is one proposed group of in-progress specs reviewed in
// one agent session, with the links that put each member in it and the
// command that runs each member, in order.
type ReviewGroupProposal struct {
	Name     string   `json:"name"`
	Members  []string `json:"members"`
	Links    []string `json:"links"`
	Commands []string `json:"commands"`
}

// ReviewGroupMaxMembers bounds a proposed group, so one session's context
// stays on a few related subjects.
const ReviewGroupMaxMembers = 6

// ProposeReviewGroups groups the in-progress specs given by correlation: a
// depends_on between two of them, or declared artifacts they share (Jaccard
// similarity of at least one quarter, ignoring paths that more than a third
// of the specs declare). Components larger than ReviewGroupMaxMembers are
// split in slug order; every spec is in exactly one group (spec
// pose-review-groups-share-a-session R1).
// A spec whose slug is not a valid slug is left out and returned in invalid,
// since its slug goes into a command line (review round 2, N1).
func ProposeReviewGroups(specs []Spec, claims []ArtifactClaim, prefix string) ([]ReviewGroupProposal, []string) {
	slugs := []string{}
	invalid := []string{}
	open := map[string]bool{}
	for _, sp := range specs {
		if sp.Status == "in-progress" && ValidateSlug(sp.Slug) != nil {
			invalid = append(invalid, fmt.Sprintf("%q", sp.Slug))
			continue
		}
		if sp.Status == "in-progress" && !open[sp.Slug] {
			open[sp.Slug] = true
			slugs = append(slugs, sp.Slug)
		}
	}
	sort.Strings(slugs)
	declared := map[string]map[string]bool{}
	frequency := map[string]int{}
	for _, c := range claims {
		if !open[c.Spec] {
			continue
		}
		for _, p := range []string{c.Path, c.OldPath, c.NewPath} {
			if p == "" {
				continue
			}
			if declared[c.Spec] == nil {
				declared[c.Spec] = map[string]bool{}
			}
			if !declared[c.Spec][p] {
				declared[c.Spec][p] = true
				frequency[p]++
			}
		}
	}
	// A path more than a third of the open specs declare links nothing
	// (D3), whatever their number (review round 1, group-small-batch-cutoff).
	isCommon := func(p string) bool { return frequency[p]*3 > len(slugs) }
	parent := map[string]string{}
	for _, s := range slugs {
		parent[s] = s
	}
	var find func(string) string
	find = func(s string) string {
		if parent[s] != s {
			parent[s] = find(parent[s])
		}
		return parent[s]
	}
	type pairLink struct{ a, b, why string }
	links := map[string][]pairLink{}
	link := func(a, b, why string) {
		links[a] = append(links[a], pairLink{a, b, why})
		links[b] = append(links[b], pairLink{a, b, why})
		ra, rb := find(a), find(b)
		if ra < rb {
			parent[rb] = ra
		} else if rb < ra {
			parent[ra] = rb
		}
	}
	for _, sp := range specs {
		if !open[sp.Slug] {
			continue
		}
		for _, dep := range sp.DependsOn {
			if open[dep] && dep != sp.Slug {
				link(sp.Slug, dep, sp.Slug+" depends on "+dep)
			}
		}
	}
	for i, a := range slugs {
		for _, b := range slugs[i+1:] {
			shared, union := 0, 0
			seen := map[string]bool{}
			for p := range declared[a] {
				if isCommon(p) {
					continue
				}
				seen[p] = true
				union++
				if declared[b][p] {
					shared++
				}
			}
			for p := range declared[b] {
				if !isCommon(p) && !seen[p] {
					union++
				}
			}
			if union > 0 && shared*4 >= union && shared > 0 {
				link(a, b, fmt.Sprintf("%s and %s share %d of %d declared artifacts", a, b, shared, union))
			}
		}
	}
	// A spec left alone joins the group it has most affinity with: declared
	// artifacts in common (the common ones included) and words of the slug in
	// common, while the group has room.
	affinity := func(a, b string) int {
		score := 0
		for p := range declared[a] {
			if declared[b][p] {
				score++
			}
		}
		return score + 2*slugWordsInCommon(a, b)
	}
	size := map[string]int{}
	for _, s := range slugs {
		size[find(s)]++
	}
	for _, s := range slugs {
		if size[find(s)] != 1 {
			continue
		}
		best, bestScore := "", 0
		for _, other := range slugs {
			r := find(other)
			if r == find(s) || size[r] >= ReviewGroupMaxMembers {
				continue
			}
			if score := affinity(s, other); score > bestScore {
				best, bestScore = other, score
			}
		}
		if best != "" {
			before := size[find(best)]
			link(s, best, fmt.Sprintf("%s has most affinity with %s (%d)", s, best, bestScore))
			size[find(s)] = before + 1
		}
	}
	components := map[string][]string{}
	roots := []string{}
	for _, s := range slugs {
		r := find(s)
		if components[r] == nil {
			roots = append(roots, r)
		}
		components[r] = append(components[r], s)
	}
	sort.Strings(roots)
	out := []ReviewGroupProposal{}
	for _, r := range roots {
		// Each group grows from an unassigned member through its own links,
		// up to the size of a group, so no group is a set of specs with no
		// link between them; a member stranded by full neighbours stays alone
		// (review rounds 6 and 7).
		members := components[r]
		adjacent := map[string][]string{}
		for _, m := range members {
			for _, l := range links[m] {
				other := l.a
				if other == m {
					other = l.b
				}
				adjacent[m] = append(adjacent[m], other)
			}
			sort.Strings(adjacent[m])
		}
		assigned := map[string]bool{}
		chunks := [][]string{}
		for _, seed := range members {
			if assigned[seed] {
				continue
			}
			chunk := []string{seed}
			assigned[seed] = true
			for i := 0; i < len(chunk) && len(chunk) < ReviewGroupMaxMembers; i++ {
				for _, next := range adjacent[chunk[i]] {
					if !assigned[next] && len(chunk) < ReviewGroupMaxMembers {
						assigned[next] = true
						chunk = append(chunk, next)
					}
				}
			}
			chunks = append(chunks, chunk)
		}
		for _, chunk := range chunks {
			sort.Strings(chunk)
			proposal := ReviewGroupProposal{Name: fmt.Sprintf("%s-%d", prefix, len(out)+1), Members: append([]string(nil), chunk...), Links: []string{}}
			// Only links between members of this group explain it; a link to a
			// spec a split put elsewhere does not (review round 2, N12).
			in := map[string]bool{}
			for _, m := range chunk {
				in[m] = true
			}
			why := map[string]bool{}
			for _, m := range chunk {
				for _, l := range links[m] {
					if in[l.a] && in[l.b] && !why[l.why] {
						why[l.why] = true
						proposal.Links = append(proposal.Links, l.why)
					}
				}
			}
			sort.Strings(proposal.Links)
			out = append(out, proposal)
		}
	}
	// A split can leave one spec alone: it joins the group with room it has
	// most affinity with.
	merged := []ReviewGroupProposal{}
	for i, g := range out {
		if len(g.Members) != 1 {
			continue
		}
		best, bestScore := -1, 0
		for j, other := range out {
			if j == i || len(other.Members) == 0 || len(other.Members) >= ReviewGroupMaxMembers {
				continue
			}
			for _, m := range other.Members {
				if score := affinity(g.Members[0], m); score > bestScore {
					best, bestScore = j, score
				}
			}
		}
		if best >= 0 {
			out[best].Members = append(out[best].Members, g.Members[0])
			sort.Strings(out[best].Members)
			out[best].Links = append(out[best].Links, fmt.Sprintf("%s was left alone by a split and has most affinity with this group (%d)", g.Members[0], bestScore))
			out[i].Members = nil
		}
	}
	for _, g := range out {
		g.Commands = nil
		if len(g.Members) > 0 {
			// The name is bound to the membership: another proposal with
			// other members never reuses it (review round 3,
			// group-r2-same-minute-collision).
			sort.Strings(g.Members)
			sum := sha256.Sum256([]byte(strings.Join(g.Members, "\n")))
			g.Name = fmt.Sprintf("%s-%x", prefix, sum[:8])
			for _, m := range g.Members {
				g.Commands = append(g.Commands, "pose delegate review spec:"+m+" --group "+g.Name)
			}
			merged = append(merged, g)
		}
	}
	return merged, invalid
}

// slugWordsInCommon counts the words two slugs share, leaving out words every
// slug carries and short words.
func slugWordsInCommon(a, b string) int {
	stop := map[string]bool{"pose": true, "spec": true, "with": true, "from": true, "into": true, "reads": true, "read": true, "their": true, "its": true, "own": true, "the": true, "and": true}
	words := map[string]bool{}
	for _, w := range strings.Split(a, "-") {
		if len(w) >= 4 && !stop[w] {
			words[w] = true
		}
	}
	n := 0
	for _, w := range strings.Split(b, "-") {
		if words[w] {
			n++
			delete(words, w)
		}
	}
	return n
}

// groupPredecessorVerified checks the selected run alone: its record agrees
// with its witness, and no ledger finding names it or its attempt. Other
// runs' losses do not concern it (review rounds 1 and 3).
func (s Store) groupPredecessorVerified(run ReviewRun) string {
	all, err := s.readReviewRunsMemo()
	if err != nil {
		return "the review runs could not be read: " + err.Error()
	}
	witnessed := false
	for _, w := range all.witnessed {
		if w.RunID == run.RunID {
			witnessed = true
			break
		}
	}
	if !witnessed {
		return "its record and witness do not agree"
	}
	for _, finding := range all.lost {
		if strings.Contains(finding, run.RunID) || run.AttemptID != "" && strings.Contains(finding, run.AttemptID) {
			return finding
		}
	}
	return ""
}
