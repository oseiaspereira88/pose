package pose

import "github.com/harne8/pose-mcp/internal/core"

type ResidualDimensions = core.ResidualDimensions

// ResidualGroups indexes observations without adding a second obligation.
// A routed item is never counted as an open implementation request.
type ResidualGroups struct {
	ByNature          map[string][]string `json:"by_nature"`
	Intentions        map[string][]string `json:"intentions,omitempty"`
	RoutedCommitments int                 `json:"routed_commitments"`
	RoutingCandidates int                 `json:"routing_candidates"`
	OpenFollowups     int                 `json:"open_followups"`
	Findings          int                 `json:"findings"`
}

func (g *ResidualGroups) add(id string, d ResidualDimensions, identity *ResidualIdentity) {
	if g.ByNature == nil {
		g.ByNature = map[string][]string{}
	}
	g.ByNature[d.Nature] = append(g.ByNature[d.Nature], id)
	if identity == nil {
		g.Findings++
		return
	}
	if identity.TrackedID != "" {
		if g.Intentions == nil {
			g.Intentions = map[string][]string{}
		}
		g.Intentions[identity.TrackedID] = append(g.Intentions[identity.TrackedID], id)
	}
	if d.Route != nil && !d.Route.Candidate {
		g.RoutedCommitments++
	} else if d.Route != nil {
		g.RoutingCandidates++
	} else {
		g.OpenFollowups++
	}
}
