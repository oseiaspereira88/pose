package pose

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"
)

// ValidateReviewGroupName refuses a review group name that is not a slug.
func ValidateReviewGroupName(group string) error {
	if !reviewGroupNameRE.MatchString(group) {
		return fmt.Errorf("pose: review group name %q is not a slug", group)
	}
	return nil
}

// ReviewGroupProposal is one proposed group of in-progress specs reviewed in
// one agent session, with the links that put each member in it and the
// command that runs the group, its members in order, in one process.
type ReviewGroupProposal struct {
	Name    string   `json:"name"`
	Members []string `json:"members"`
	Links   []string `json:"links"`
	// Edges are the links between members as pairs, so a group split to
	// fit the workers can keep each part linked (batch round 28,
	// pose-review-batch-groups-fit-the-workers F2).
	Edges    [][2]string `json:"edges,omitempty"`
	Commands []string    `json:"commands"`
}

// ReviewGroupMaxMembers is the default bound of a proposed group, so one
// session's context stays on a few related subjects; the setting
// review.batch_group_max_members replaces it (spec
// pose-review-batch-groups-fit-the-workers R1).
const ReviewGroupMaxMembers = 6

// ProposeReviewGroups groups the specs with the default bound.
func ProposeReviewGroups(specs []Spec, claims []ArtifactClaim, prefix string, localProject ...string) ([]ReviewGroupProposal, []string) {
	return ProposeReviewGroupsOf(ReviewGroupMaxMembers, specs, claims, prefix, localProject...)
}

// ProposeReviewGroupsOf groups the in-progress specs given by correlation: a
// depends_on between two of them, or declared artifacts they share (Jaccard
// similarity of at least one quarter, ignoring paths that more than a third
// of the specs declare). Components larger than maxMembers are
// split in slug order; every spec is in exactly one group (spec
// pose-review-groups-share-a-session R1).
// A spec whose slug is not a valid slug is left out and returned in invalid,
// since its slug goes into a command line (review round 2, N1).
func ProposeReviewGroupsOf(maxMembers int, specs []Spec, claims []ArtifactClaim, prefix string, localProject ...string) ([]ReviewGroupProposal, []string) {
	if maxMembers < 1 {
		maxMembers = ReviewGroupMaxMembers
	}
	local := ""
	if len(localProject) > 0 {
		local = localProject[0]
	}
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
			// A dependency is read with the shared reference grammar: a
			// bare slug, spec:<slug>, or xref:<project>/spec:<slug> of this
			// project; another project's spec never links (review rounds 19
			// and 20).
			ref, rerr := ParseArtifactRef(strings.TrimSpace(dep))
			if rerr != nil || ref.Kind != "spec" || ref.Project != "" && ref.Project != local {
				continue
			}
			dep = ref.Slug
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
	// A spec left alone, isolated or by a split, joins the group it has most
	// affinity with once every group is split, so a group with room counts:
	// declared artifacts in common (the common ones included) and words of the
	// slug in common (D3; review round 26).
	affinity := func(a, b string) int {
		score := 0
		for p := range declared[a] {
			if declared[b][p] {
				score++
			}
		}
		return score + 2*slugWordsInCommon(a, b)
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
			for i := 0; i < len(chunk) && len(chunk) < maxMembers; i++ {
				for _, next := range adjacent[chunk[i]] {
					if !assigned[next] && len(chunk) < maxMembers {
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
						proposal.Edges = append(proposal.Edges, [2]string{l.a, l.b})
					}
				}
			}
			sort.Strings(proposal.Links)
			out = append(out, proposal)
		}
	}
	merged := []ReviewGroupProposal{}
	// Strongest pair first, over every spec left alone and every group with
	// room, until none has affinity: the order of the groups never decides
	// where a spec goes (D3; review rounds 26 and 27).
	for {
		from, to, bestScore := -1, -1, 0
		for i, g := range out {
			if len(g.Members) != 1 {
				continue
			}
			for j, other := range out {
				if j == i || len(other.Members) == 0 || len(other.Members) >= maxMembers {
					continue
				}
				for _, m := range other.Members {
					if score := affinity(g.Members[0], m); score > bestScore {
						from, to, bestScore = i, j, score
					}
				}
			}
		}
		if from < 0 {
			break
		}
		spec := out[from].Members[0]
		// The member it has most affinity with is its edge in the group.
		partner, partnerScore := "", 0
		for _, m := range out[to].Members {
			if score := affinity(spec, m); score > partnerScore {
				partner, partnerScore = m, score
			}
		}
		out[to].Edges = append(out[to].Edges, [2]string{partner, spec})
		out[to].Members = append(out[to].Members, spec)
		sort.Strings(out[to].Members)
		out[to].Links = append(out[to].Links, fmt.Sprintf("%s has most affinity with this group (%d)", spec, bestScore))
		out[from].Members = nil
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
			// One command runs the whole group in one process, its members in
			// order (D16).
			scopes := make([]string, 0, len(g.Members))
			for _, m := range g.Members {
				scopes = append(scopes, "spec:"+m)
			}
			g.Commands = []string{"pose delegate review --group " + g.Name + " " + strings.Join(scopes, " ")}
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
