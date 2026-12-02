package cli

import (
	"fmt"
	"io"
	"path"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// updateInstanceLayoutIn applies the layout migration from pose update when
// the engine writes a newer layout than the instance declares. The plan is
// applied only when it has no unknown entry and no conflict and the
// instance directory has no uncommitted change; a preview reports it.
// Anything else stops the update with the command that resolves it.
func updateInstanceLayoutIn(files posemodel.Files, root string, stdout, stderr io.Writer, text func(string, string) string) int {
	target := posemodel.NewInstanceLayoutVersion()
	if posemodel.InstanceLayoutVersion(root) >= target {
		return 0
	}
	store := posemodel.Store{Root: root}
	plan, err := store.PlanLayoutMigration()
	if err != nil {
		render(stdout, stderr).Failure(fmt.Sprintf(text("pose update: planning the layout migration: %v", "pose update: planejando a migração de layout: %v"), err))
		return 1
	}
	if files.Preview() != nil {
		render(stdout, stderr).ContractLine(fmt.Sprintf(text("[INFO] layout migration: v%d -> v%d, %d move(s), %d unknown, %d conflict(s) (plan %s)", "[INFO] migração de layout: v%d -> v%d, %d movimento(s), %d desconhecido(s), %d conflito(s) (plano %s)"), plan.FromVersion, plan.ToVersion, len(plan.Moves), len(plan.Unknown), len(plan.Conflicts), plan.Digest))
		return 0
	}
	blockers := []string{}
	if len(plan.Unknown) > 0 {
		blockers = append(blockers, text("entries outside the layout convention: ", "entradas fora da convenção de layout: ")+strings.Join(plan.Unknown, ", "))
	}
	if len(plan.Conflicts) > 0 {
		blockers = append(blockers, text("conflicts: ", "conflitos: ")+strings.Join(plan.Conflicts, ", "))
	}
	if out, err := gitOutputBoundedIn(files, root, 1024*1024, "status", "--porcelain", "--", instanceDirRel(root)); err != nil {
		blockers = append(blockers, text("the Git status of the instance directory could not be read: ", "o status Git do diretório da instância não pôde ser lido: ")+err.Error())
	} else if strings.TrimSpace(string(out)) != "" {
		blockers = append(blockers, text("the instance directory has uncommitted changes; commit them first", "o diretório da instância tem mudanças não commitadas; commite-as antes"))
	}
	if len(blockers) > 0 {
		render(stdout, stderr).Failure(fmt.Sprintf(text("pose update: the layout migration to v%d is not unambiguous: %s. Resolve it, then run `pose migrate layout --dry-run` and `pose migrate layout --apply --plan-digest <digest>`, or run pose update again.", "pose update: a migração para o layout v%d não é inequívoca: %s. Resolva, depois rode `pose migrate layout --dry-run` e `pose migrate layout --apply --plan-digest <digest>`, ou rode pose update de novo."), plan.ToVersion, strings.Join(blockers, "; ")))
		return 1
	}
	if _, err := store.ApplyLayoutMigration(plan.Digest); err != nil {
		render(stdout, stderr).Failure(fmt.Sprintf(text("pose update: applying the layout migration: %v; resume with `pose migrate layout --apply --plan-digest %s`", "pose update: aplicando a migração de layout: %v; retome com `pose migrate layout --apply --plan-digest %s`"), err, plan.Digest))
		return 1
	}
	render(stdout, stderr).ContractLine(fmt.Sprintf(text("[INFO] layout migration: v%d -> v%d applied, %d move(s) recorded in the relocation journal", "[INFO] migração de layout: v%d -> v%d aplicada, %d movimento(s) registrados no journal de realocação"), plan.FromVersion, plan.ToVersion, len(plan.Moves)))
	return 0
}

// instanceDirRel is the instance directory, relative to root: the directory
// of the project file, which stays at its root in every layout.
func instanceDirRel(root string) string {
	return path.Dir(posemodel.InstanceRel(root, "project.json"))
}
