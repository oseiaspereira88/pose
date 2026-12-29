package cli

import (
	"github.com/harne8/pose-mcp/internal/core"

	"fmt"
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
		if a == "--json" {
			jsonOut = true
		}
	}
	for _, a := range args {
		if a != "--json" {
			// A machine caller gets its document for a usage error too
			// (review round 3, group-r2-json-usage).
			if jsonOut {
				writeDelegateJSON(stdout, map[string]any{"schema": "pose.review.groups/v1", "groups": []any{}, "error": "unknown argument " + a, "usage": "pose review groups [--json]"})
				return 2
			}
			return usageError(stderr, tr("Usage: pose review groups [--json]", "Uso: pose review groups [--json]"))
		}
	}
	store := posemodel.Store{Root: root}
	policy, err := posemodel.LoadArtifactPolicy(root)
	if err != nil {
		return reviewGroupsFailure(stdout, stderr, jsonOut, err)
	}
	claims := []posemodel.ArtifactClaim{}
	problems := []string{}
	excluded := map[string]bool{}
	specs, err := posemodel.Specs(store).Visit(func(full posemodel.Spec) error {
		if full.Status != "in-progress" {
			return nil
		}
		parsed, _, perr := posemodel.ParseArtifactClaims(full, policy)
		if perr != nil {
			// Correlation from incomplete inputs is reported, not silently
			// computed, and the spec is left out of every group (review
			// rounds 1 and 3, group-artifact-errors).
			problems = append(problems, "spec:"+full.Slug+": "+perr.Error())
			excluded[full.Slug] = true
			return nil
		}
		claims = append(claims, parsed...)
		return nil
	})
	if err != nil {
		return reviewGroupsFailure(stdout, stderr, jsonOut, err)
	}
	// Names carry the day they were proposed, so a later proposal never
	// reopens an earlier batch's session (review round 1, group-reused-names).
	kept := specs[:0:0]
	for _, sp := range specs {
		if !excluded[sp.Slug] {
			kept = append(kept, sp)
		}
	}
	// Names carry the day and a digest of the membership (review rounds 2
	// and 3).
	// The repository's identity comes from the shared resolver (a root
	// binding, the declared project file, or the derived name); an identity
	// that cannot be resolved stops the proposal (review round 21).
	_, local, idErr := posemodel.EnvironmentArtifactResolver(root, "")
	if idErr == nil && local == "" {
		local, idErr = posemodel.ResolveDefaultProjectID(root)
	}
	if idErr != nil {
		return reviewGroupsFailure(stdout, stderr, jsonOut, fmt.Errorf("the project identity cannot be resolved: %w", idErr))
	}
	// A member cap that cannot be used is reported, never taken silently
	// for the default (batch round 28, F3).
	maxMembers, capErr := posemodel.SettingsReader(posemodel.Store{Root: root}).ReviewGroupLimit()
	if capErr != nil {
		problems = append(problems, fmt.Sprintf("the group member cap: %v; the default %d is used", capErr, posemodel.ReviewGroupMaxMembers))
	}
	groups, invalid := posemodel.ProposeReviewGroupsOf(maxMembers, kept, claims, "review-"+core.SystemClock().Now().UTC().Format("20060102"), local)
	for _, slug := range invalid {
		problems = append(problems, "spec "+slug+": the slug is not valid and cannot name a command")
	}
	code := 0
	if len(problems) > 0 {
		code = 1
	}
	if jsonOut {
		writeDelegateJSON(stdout, map[string]any{"schema": "pose.review.groups/v1", "groups": groups, "problems": problems})
		return code
	}
	out := render(stdout, stderr)
	for _, p := range problems {
		if strings.HasPrefix(p, "spec ") {
			p += "; the proposal leaves it out"
		}
		out.Failure("pose review groups: " + p)
	}
	if len(groups) == 0 {
		out.Hint(tr("no in-progress spec to group", "nenhuma spec em andamento para agrupar"))
		return code
	}
	for _, g := range groups {
		out.Field("review_groups."+g.Name, strings.Join(g.Members, " "))
		for _, l := range g.Links {
			out.Field("review_groups."+g.Name+".link", l)
		}
		for _, command := range g.Commands {
			out.Field("review_groups."+g.Name+".run", command)
		}
	}
	out.Hint(tr("seal each member's bundle with validation evidence it can attribute — either validate once at the batch head and pass --batch-head, so every member is reviewed there, or validate after each member's last commit and run without it — then run each group with its command: one process reviews the members in order, and from the second on each member, in any round, continues the session of the member before it when the agent is the same and the session can be resumed, otherwise it starts a new one and the run says why. A member run on its own with --group records the group and opens its own session. Sessions belong to the invocation, not to the name: each run of the group's command is its own, so a new invocation needs no new name; another --group name only labels a distinct group in the records",
		"sele o bundle de cada membro com evidência de validação que ele consiga atribuir — valide uma vez no HEAD do lote e passe --batch-head, para cada membro ser revisado ali, ou valide depois do último commit de cada membro e rode sem ele — e rode cada grupo com o seu comando: um processo revisa os membros em ordem, e a partir do segundo cada membro, em qualquer rodada, continua a sessão do membro anterior quando o agente é o mesmo e a sessão pode ser retomada; senão abre uma nova e o run diz por quê. Um membro rodado sozinho com --group registra o grupo e abre a própria sessão. As sessões pertencem à invocação, não ao nome: cada execução do comando do grupo é própria, então uma nova invocação não precisa de outro nome; outro nome em --group só identifica um grupo distinto nos registros"))
	return code
}

// reviewGroupsFailure reports a failure that stops the proposal, as a
// pose.review.groups/v1 document under --json (review round 2, N11).
func reviewGroupsFailure(stdout, stderr io.Writer, jsonOut bool, err error) int {
	if jsonOut {
		writeDelegateJSON(stdout, map[string]any{"schema": "pose.review.groups/v1", "groups": []any{}, "error": err.Error()})
		return 1
	}
	render(stdout, stderr).Failure("pose review groups: " + err.Error())
	return 1
}
