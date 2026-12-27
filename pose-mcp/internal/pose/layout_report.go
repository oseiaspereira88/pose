package pose

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func rootReportName(name string) bool {
	return filepath.IsLocal(name) && filepath.Base(name) == name && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, "/:\\*?[")
}

func rootReportDestination(name string) string {
	return path.Join(".pose", mapLayoutV2("results"), name)
}

// Only the policy's tracked root file can extend the inventory beyond
// .pose. The original policy stays intact and follows the journal.
func planRootReport(root string, plan *LayoutPlan) error {
	file := filepath.Join(root, ".pose/policy/delivery.json")
	if err := layoutAncestorsSafe(root, ".pose/policy/delivery.json"); err != nil {
		return err
	}
	info, err := os.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	raw, err := ReadRegularFileBounded(file, info, 1<<20)
	if err != nil {
		return err
	}
	var policy DeliveryPolicy
	if json.Unmarshal(raw, &policy) != nil || policy.SchemaVersion != DeliveryIntegritySchemaVersion {
		return nil
	}
	from := path.Clean(policy.ResultsPath)
	if from != policy.ResultsPath && "./"+from != policy.ResultsPath {
		return nil
	}
	if !rootReportName(from) {
		return nil
	}
	to := rootReportDestination(from)
	source := filepath.Join(root, from)
	info, err = os.Lstat(source)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("pose: restore the regular report %s or set results_path under .pose/results/ before migration", from)
	}
	if tracked, err := gitTracksAny(root, from); err != nil || !tracked {
		return fmt.Errorf("pose: track the report %s or set results_path under .pose/results/ before migration", from)
	}
	if err := layoutAncestorsSafe(root, to); err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(root, to)); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("pose: report destination %s is not free", to)
	}
	for _, m := range plan.Moves {
		if strings.HasPrefix(to, m.To+"/") {
			return fmt.Errorf("pose: move %s into .pose/results/ and update results_path before migrating that directory", from)
		}
	}
	input, err := layoutFingerprint(source, "")
	if err != nil {
		return err
	}
	plan.Moves = append(plan.Moves, LayoutMove{From: from, To: to, Input: input})
	return nil
}
