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
		// A layout-2 instance whose barrier for older engines is partial,
		// as an interrupted migration or one from before the barrier left
		// it, gets it completed (spec pose-instance-layout-switch R7, R9).
		if missing := posemodel.MissingLayoutBarrier(root); len(missing) > 0 {
			// One line in both modes: the preview's prefix says it is a
			// prediction, as for every other step (batch round 29, parity).
			render(stdout, stderr).ContractLine(text("[INFO] layout barrier (completed): ", "[INFO] barreira de layout (completada): ") + strings.Join(missing, ", ") + text("; commit them", "; comite-os"))
			if preview := files.Preview(); preview != nil {
				return 0
			}
			left, err := posemodel.RepairLayoutBarrier(root)
			if err != nil {
				render(stdout, stderr).Failure(text("pose update: the layout barrier for older engines: ", "pose update: a barreira de layout para motores anteriores: ") + err.Error())
				return 1
			}
			if len(left) > 0 {
				render(stdout, stderr).Failure(text("pose update: these layout-1 paths still hold content and got no barrier: ", "pose update: estes caminhos do layout 1 ainda têm conteúdo e ficaram sem barreira: ") + strings.Join(left, ", "))
				return 1
			}
		}
		return 0
	}
	store := posemodel.Store{Root: root}
	// An interrupted migration is resumed from its saved plan, never planned
	// again from a half-moved tree (batch review F10).
	if pending, err := posemodel.PendingLayoutMigration(root); err != nil {
		render(stdout, stderr).Failure(fmt.Sprintf(text("pose update: the layout migration checkpoint cannot be read: %v; inspect .pose/migrations/layout-2.json", "pose update: o checkpoint da migração de layout não pode ser lido: %v; inspecione .pose/migrations/layout-2.json"), err))
		return 1
	} else if pending != "" {
		if preview := files.Preview(); preview != nil {
			render(stdout, stderr).ContractLine(fmt.Sprintf(text("[INFO] layout migration: an interrupted migration (plan %s) would be resumed", "[INFO] migração de layout: uma migração interrompida (plano %s) seria retomada"), pending))
			preview.Incomplete("the layout migration is not staged in the preview; the steps after it are evaluated in the current layout")
			return 0
		}
		resumed, err := posemodel.LayoutFor(store).ApplyLayoutMigration(pending)
		if err != nil {
			render(stdout, stderr).Failure(fmt.Sprintf(text("pose update: resuming the interrupted layout migration: %v; resume with `pose migrate layout --apply --plan-digest %s`", "pose update: retomando a migração de layout interrompida: %v; retome com `pose migrate layout --apply --plan-digest %s`"), err, pending))
			return 1
		}
		render(stdout, stderr).ContractLine(fmt.Sprintf(text("[INFO] layout migration: the interrupted migration (plan %s) was resumed and applied", "[INFO] migração de layout: a migração interrompida (plano %s) foi retomada e aplicada"), pending))
		reportLayoutStaging(root, resumed.Moves, stdout, stderr, text)
		return 0
	}
	plan, err := posemodel.LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		render(stdout, stderr).Failure(fmt.Sprintf(text("pose update: planning the layout migration: %v", "pose update: planejando a migração de layout: %v"), err))
		return 1
	}
	blockers := []string{}
	if len(plan.Unknown) > 0 {
		blockers = append(blockers, text("entries outside the layout convention: ", "entradas fora da convenção de layout: ")+strings.Join(plan.Unknown, ", "))
	}
	if len(plan.Conflicts) > 0 {
		blockers = append(blockers, text("conflicts: ", "conflitos: ")+strings.Join(plan.Conflicts, ", "))
	}
	if err := layoutPathsClean(files, root, text); err != nil {
		blockers = append(blockers, err.Error())
	}
	// The preview evaluates the same preconditions as the apply, and says
	// that the steps after the migration are not evaluated in the new layout
	// (batch review F9).
	if preview := files.Preview(); preview != nil {
		verdict := text("would be applied", "seria aplicada")
		if len(blockers) > 0 {
			verdict = text("would stop: ", "pararia: ") + strings.Join(blockers, "; ")
		}
		render(stdout, stderr).ContractLine(fmt.Sprintf(text("[INFO] layout migration: v%d -> v%d, %d move(s) (plan %s) %s", "[INFO] migração de layout: v%d -> v%d, %d movimento(s) (plano %s) %s"), plan.FromVersion, plan.ToVersion, len(plan.Moves), plan.Digest, verdict))
		preview.Incomplete("the layout migration is not staged in the preview; the steps after it are evaluated in the current layout")
		return 0
	}
	if len(blockers) > 0 {
		render(stdout, stderr).Failure(fmt.Sprintf(text("pose update: the layout migration to v%d is not unambiguous: %s. Resolve it, then run `pose migrate layout --dry-run` and `pose migrate layout --apply --plan-digest <digest>`, or run pose update again.", "pose update: a migração para o layout v%d não é inequívoca: %s. Resolva, depois rode `pose migrate layout --dry-run` e `pose migrate layout --apply --plan-digest <digest>`, ou rode pose update de novo."), plan.ToVersion, strings.Join(blockers, "; ")))
		return 1
	}
	// The status is read again under the migration's writer lease (batch
	// round 16 of pose-instance-layout-migrator, N5).
	if _, err := posemodel.LayoutFor(store).ApplyLayoutMigrationUnder(plan.Digest, func() error { return layoutPathsClean(files, root, text) }); err != nil {
		// An error that asks for a new preview is not resumed with this
		// digest (batch round 26, N9ResumeAdvice).
		if strings.Contains(err.Error(), "preview again") {
			render(stdout, stderr).Failure(fmt.Sprintf(text("pose update: applying the layout migration: %v; then run pose update again, or `pose migrate layout --dry-run` and apply the new plan's digest", "pose update: aplicando a migração de layout: %v; depois rode pose update de novo, ou `pose migrate layout --dry-run` e aplique o digest do novo plano"), err))
			return 1
		}
		render(stdout, stderr).Failure(fmt.Sprintf(text("pose update: applying the layout migration: %v; resume with `pose migrate layout --apply --plan-digest %s`", "pose update: aplicando a migração de layout: %v; retome com `pose migrate layout --apply --plan-digest %s`"), err, plan.Digest))
		return 1
	}
	render(stdout, stderr).ContractLine(fmt.Sprintf(text("[INFO] layout migration: v%d -> v%d applied, %d move(s) recorded in the relocation journal", "[INFO] migração de layout: v%d -> v%d aplicada, %d movimento(s) registrados no journal de realocação"), plan.FromVersion, plan.ToVersion, len(plan.Moves)))
	reportLayoutStaging(root, plan.Moves, stdout, stderr, text)
	// The published index was generated over the layout-1 paths; every
	// review closeout reads it as unknown until it is regenerated (measured
	// on a Harne8 copy, spec pose-instance-layout-switch R6).
	render(stdout, stderr).ContractLine(text("[INFO] layout migration: regenerate the index (pose index) and commit it with the migration", "[INFO] migração de layout: regenere o índice (pose index) e comite-o com a migração"))
	return 0
}

// layoutPathsClean refuses uncommitted changes in what the migration
// rewrites: the instance directory and the root .gitignore (N5).
func layoutPathsClean(files posemodel.Files, root string, text func(string, string) string) error {
	out, err := posemodel.DeliveryGit(files, root, 1024*1024, "status", "--porcelain", "--untracked-files=all", "--", instanceDirRel(root), ".gitignore")
	if err != nil {
		return fmt.Errorf("%s%v", text("the Git status of the instance directory could not be read: ", "o status Git do diretório da instância não pôde ser lido: "), err)
	}
	if !onlyTheWriterLock(root, string(out)) {
		return fmt.Errorf("%s", text("the instance directory or .gitignore has uncommitted changes; commit them first", "o diretório da instância ou o .gitignore tem mudanças não commitadas; commite-as antes"))
	}
	return nil
}

// instanceDirRel is the instance directory, relative to root: the directory
// of the project file, which stays at its root in every layout.
func instanceDirRel(root string) string {
	return path.Dir(posemodel.InstanceRel(root, "project.json"))
}

// onlyTheWriterLock reports a status with nothing in it but the untracked
// lock file the migration's own write guard creates: an instance whose
// .gitignore does not name it is still clean (spec pose-instance-layout-switch
// R1).
func onlyTheWriterLock(root, status string) bool {
	lock := posemodel.InstanceRel(root, "transfers/.authority-transfer.lock")
	for _, line := range strings.Split(status, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || line == "?? "+lock || line == "?? .pose/transfers/.authority-transfer.lock" {
			continue
		}
		return false
	}
	return true
}

// reportLayoutStaging stages the applied moves in the Git index with the
// content Git already has, so a later `git add` does not encode them again
// (R6 follow-up of pose-instance-layout-switch), and says what it did. The
// migration is applied either way: a staging failure is a warning.
func reportLayoutStaging(root string, moves []posemodel.LayoutMove, stdout, stderr io.Writer, text func(string, string) string) {
	staged, err := posemodel.StageLayoutMoves(root, moves)
	switch {
	case err != nil:
		render(stdout, stderr).ContractLine(fmt.Sprintf(text("[WARNING] layout migration: the moves were applied but not staged (%v); a later git add may change line endings of the moved files", "[WARNING] migração de layout: os movimentos foram aplicados mas não preparados no índice (%v); um git add posterior pode mudar os fins de linha dos arquivos movidos"), err))
	case staged > 0:
		render(stdout, stderr).ContractLine(fmt.Sprintf(text("[INFO] layout migration: %d tracked file(s) staged at their new paths with their committed content", "[INFO] migração de layout: %d arquivo(s) rastreado(s) preparados no índice nos caminhos novos, com o conteúdo comitado"), staged))
	}
}
