package cli

// The ports internal/validate runs through in this process (spec
// pose-validate-leaves-the-cli): Git, processes, locks and the delivery
// evidence. Nothing here decides what a run executes or carries.

import (
	cfg "github.com/harne8/pose-mcp/internal/settings"
	"io"
	"os"
	"os/exec"

	"github.com/harne8/pose-mcp/internal/core"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	valcap "github.com/harne8/pose-mcp/internal/validate"
	"github.com/harne8/pose-mcp/internal/version"
)

func validationCheckout(root string) valcap.Checkout {
	return valcap.Checkout{
		Root: root, Metadata: posemodel.InstanceRel(root, "indexes/module-metadata.json"), Specs: posemodel.InstanceRel(root, "specs"),
		Processes:      core.SystemProcesses(),
		Git:            posemodel.RawGit,
		Bounded:        func(limit int, args ...string) ([]byte, error) { return gitOutputBounded(root, limit, args...) },
		Diff:           func(args ...string) ([]byte, error) { return posemodel.RawGitDiffReadOnly(root, args...) },
		GitError:       posemodel.GitReadError,
		Administrative: func(path string) bool { return posemodel.IsAdministrativePathAt(root, path) },
		MayHoldRecord:  func(path string) bool { return posemodel.MayHoldAdministrativeRecord(root, path) },
	}
}

func validationRunner() valcap.Runner {
	return valcap.Runner{Processes: core.SystemProcesses(), Configure: func(cmd *exec.Cmd) {
		setProcessGroup(cmd)
		cmd.Cancel = func() error { return killProcessGroup(cmd) }
	}}
}

func validationProject(root string, settings cfg.Reader) valcap.Project[mutationTest, posemodel.DeliveryProfile] {
	return valcap.Project[mutationTest, posemodel.DeliveryProfile]{
		Checkout: validationCheckout(root), MatrixPath: posemodel.InstancePath(root, "indexes/validation-matrix.json"), Schema: validationResultSchema,
		Contract: validateDeliveryMatrixContract,
		Discover: func() ([]validationModule, error) { return discoverValidationModules(root) },
		Workspace: func(modules []validationModule, name string) (string, bool) {
			return resolveWorkspaceModulePath(root, modules, name)
		},
		Engine: valcap.Build{Version: version.Version, Development: version.IsDevelopment()},
		Bind:   func(run *validationRunResult, clean func() bool) { bindDeliveryEvidence(root, run, clean) }, Unavailable: posemodel.MaterialBindingUnavailable,
		MachineJobs: func() valcap.JobChoice {
			choice := settings.MachineJobs()
			return valcap.JobChoice{Mode: choice.Mode, N: choice.N, Source: choice.Source, Invalid: choice.Problem != "", FileUnreadable: choice.FileUnreadable}
		},
		Runner: validationRunner(), ReadRecord: readExclusiveRecord, Getenv: os.Getenv,
		Cache: validationCache(root),
	}
}

// bindDeliveryEvidence records the delivery graph the run covers.
func bindDeliveryEvidence(root string, run *validationRunResult, clean func() bool) {
	graph, err := buildCurrentDeliveryGraph(root)
	if err != nil {
		return
	}
	run.ProvenanceDigest = graph.ProvenanceDigest
	run.ScopeProvenance = map[string]string{}
	specs := map[string]bool{}
	for _, set := range graph.ChangeSets {
		if set.Spec != "" {
			specs[set.Spec] = true
		}
	}
	// The binding names the committed tree. Checks run on the working copy, so a
	// working copy that differs from it in any material path validated something
	// else: the run then records the binding as unavailable.
	committed := clean()
	for spec := range specs {
		run.ScopeProvenance[spec] = posemodel.ScopedDeliveryProvenanceDigest(graph, spec)
		material, ok := posemodel.MaterialBindingUnavailable, true
		if committed {
			material, ok = posemodel.MaterialBinding(graph, spec)
		}
		if ok {
			if run.MaterialProvenance == nil {
				run.MaterialProvenance = map[string]string{}
			}
			run.MaterialProvenance[spec] = material
		}
	}
}

// readExclusiveRecord reads a regular file this run alone holds.
func readExclusiveRecord(dir *os.Root, name string, limit int64) ([]byte, int64, bool) {
	f, info, exists, err := posemodel.OpenRegularIn(dir, name, limit)
	if err != nil || !exists {
		return nil, 0, false
	}
	defer f.Close()
	if !posemodel.ExclusiveResidueFile(f) {
		return nil, info.Size(), false
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	return raw, info.Size(), err == nil
}

// beforeCarryList lets a test act once a keep published its entry, before
// it lists the cache.
var beforeCarryList func()

// betweenCarryListAndPrune lets a test act while a keep holds the cache lock,
// between listing the entries and pruning them.
var betweenCarryListAndPrune func()

func validationCache(root string) valcap.Cache {
	return valcap.Cache{
		Schema:  validationResultSchema,
		Lock:    func(path string) (func(), error) { return posemodel.LockFileAt(path, "the validation cache lock") },
		Publish: publishCarryEntry, WriteOrder: posemodel.WriteFileAtomic, ReadOrder: posemodel.ReadRegularFileBounded,
		BeforeList: beforeCarryList, BeforePrune: betweenCarryListAndPrune,
	}.Place(validationCheckout(root))
}

// seedValidationCarry publishes a kept run as root's results, as validate
// publishes its own: the policy is read again under the governance guard and
// the file replaced whole, never through a link (batch round 30, N1).
func seedValidationCarry(root, resultsPath, mode string) string {
	return validationCheckout(root).Seed(resultsPath, mode, validationResultSchema, func(run validationRunResult) error {
		return publishCanonicalValidationJSON(root, resultsPath, normalizeValidationOutputPath(resultsPath), run)
	})
}

// A carried copy is disposable even when its source is proof. Its bytes
// and publication order are private to the existing per-project cache.
func publishCarryEntry(dir *os.Root, name string, data []byte, mode os.FileMode) error {
	_, err := keepCarryEntry(dir, name, data, mode)
	return err
}

func keepCarryEntry(dir *os.Root, name string, data []byte, mode os.FileMode) (posemodel.ProducerOutput, error) {
	out := posemodel.ProducerOutput{Class: "ephemeral", Owner: "validate-carry", Size: int64(len(data)), Recovery: "run-validation"}
	if out.Size > valcap.CacheMaxBytes || mode != 0600 {
		return out, os.ErrInvalid
	}
	err := posemodel.PublishIn(dir, name, data, mode)
	out.Complete = err == nil
	return out, err
}
