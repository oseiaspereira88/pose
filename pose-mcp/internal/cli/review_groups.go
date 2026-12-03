package cli

import (
	"io"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// cmdReviewGroups proposes groups of correlated in-progress specs whose
// reviews share one agent session, and the commands that run each group
// (spec pose-review-groups-share-a-session R1).
func cmdReviewGroups(root string, args []string, stdout, stderr io.Writer) int {
	jsonOut := false
	for _, a := range args {
		switch a {
		case "--json":
			jsonOut = true
		default:
			return usageError(stderr, tr("Usage: pose review groups [--json]", "Uso: pose review groups [--json]"))
		}
	}
	store := posemodel.Store{Root: root}
	policy, err := posemodel.LoadArtifactPolicy(root)
	if err != nil {
		render(stdout, stderr).Failure("pose review groups: " + err.Error())
		return 1
	}
	claims := []posemodel.ArtifactClaim{}
	specs, err := store.VisitSpecs(func(full posemodel.Spec) error {
		if full.Status != "in-progress" {
			return nil
		}
		parsed, _, perr := posemodel.ParseArtifactClaims(full, policy)
		if perr == nil {
			claims = append(claims, parsed...)
		}
		return nil
	})
	if err != nil {
		render(stdout, stderr).Failure("pose review groups: " + err.Error())
		return 1
	}
	groups := posemodel.ProposeReviewGroups(specs, claims)
	if jsonOut {
		writeDelegateJSON(stdout, map[string]any{"schema": "pose.review.groups/v1", "groups": groups})
		return 0
	}
	out := render(stdout, stderr)
	if len(groups) == 0 {
		out.Hint(tr("no in-progress spec to group", "nenhuma spec em andamento para agrupar"))
		return 0
	}
	for _, g := range groups {
		out.Field("review_groups."+g.Name, strings.Join(g.Members, " "))
		for _, l := range g.Links {
			out.Field("review_groups."+g.Name+".link", l)
		}
		for _, m := range g.Members {
			out.Field("review_groups."+g.Name+".run", "pose delegate review spec:"+m+" --group "+g.Name)
		}
	}
	out.Hint(tr("seal every member's bundle on the same commit, then run each group's members in order: from the second on, each continues the group's session",
		"sele o bundle de cada membro no mesmo commit e rode os membros de cada grupo em ordem: a partir do segundo, cada um continua a sessão do grupo"))
	return 0
}
