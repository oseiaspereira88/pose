package cli

import (
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/version"
)

func init() {
	posemodel.SetEngineVersion(version.Version)
	posemodel.SetCurrentMaterialAt(func(root string) string {
		return deliveryRepository(nil, root).MaterialHead()
	}, func(root, head string, in posemodel.MaterialInputs) string {
		return deliveryRepository(nil, root).MaterialAt(head, in)
	})
	posemodel.SetCurrentMaterialBatch(func(root, head string, sets []posemodel.ChangeSet) func(posemodel.MaterialInputs) string {
		return deliveryRepository(nil, root).MaterialReader(head, sets)
	})
}
