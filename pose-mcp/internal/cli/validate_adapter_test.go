package cli

import (
	"context"
	"os"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	valcap "github.com/harne8/pose-mcp/internal/validate"
)

// These reach the validation package through the ports production uses.

func dispatchValidation(ctx context.Context, entries []*valcap.Entry, jobs int, matrix validationMatrix, progress *validationProgress) {
	worker := valcap.Worker[mutationTest, posemodel.DeliveryProfile]{Runner: validationRunner(), Matrix: matrix, ReadRecord: readExclusiveRecord, Getenv: os.Getenv}
	if progress != nil {
		worker.Runner.Progress = progress.start
	}
	worker.Dispatch(ctx, entries, jobs)
}

func keepForCarry(root string, run validationRunResult) { validationCache(root).Keep(run) }

func keptValidation(cache *os.Root, head, mode string) (validationRunResult, bool) {
	return valcap.ReadKept(cache, head, mode, validationResultSchema)
}

func carryPlanOf(root, results, mode, matrixSHA, head string, matrix validationMatrix, modules []validationModule) valcap.CarryPlan {
	project := validationProject(root, posemodel.SettingsReader(cliGovernedStore(root)))
	return project.PlanCarry(valcap.Request{Mode: mode, Results: results}, matrix, matrixSHA, head, modules)
}

func withoutDeclared(exclude []string, modules []validationModule, meta valcap.ModuleMetadata) []string {
	return valcap.WithoutDeclaredDependencies(exclude, modules, func(rel string) []string { return meta.Modules[rel].DependsOn })
}
