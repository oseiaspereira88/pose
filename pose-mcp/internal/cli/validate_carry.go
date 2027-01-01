package cli

import (
	"os"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	valcap "github.com/harne8/pose-mcp/internal/validate"
)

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
