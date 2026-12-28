package federation

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
)

const MaxGovernanceInputBytes = 2 << 20

type GovernanceSource struct {
	Files            fs.StatFS
	Validate         func(string) error
	Within, SameRoot func(string) bool
	Git              func(...string) ([]byte, error)
	Digest           func([]byte) string
}

// CommittedInputs returns no partial proof if any input is outside the
// project, exceeds the size bound or differs from its committed blob.
func (source GovernanceSource) CommittedInputs(root string, paths []string) (map[string]string, error) {
	inputs := make(map[string]string, len(paths))
	for _, rel := range paths {
		if err := source.Validate(rel); err != nil {
			return nil, fmt.Errorf("pose: invalid-federated-governance-input")
		}
		absolute := filepath.Join(root, filepath.FromSlash(rel))
		info, err := source.Files.Stat(absolute)
		if err != nil {
			return nil, fmt.Errorf("pose: missing-federated-governance-input")
		}
		if !info.Mode().IsRegular() || info.Size() > MaxGovernanceInputBytes {
			return nil, fmt.Errorf("pose: invalid-federated-governance-input")
		}
		if !source.Within(absolute) {
			return nil, fmt.Errorf("pose: invalid-federated-governance-input")
		}
		file, err := source.Files.Open(absolute)
		if err != nil {
			return nil, fmt.Errorf("pose: missing-federated-governance-input")
		}
		working, readErr := io.ReadAll(io.LimitReader(file, MaxGovernanceInputBytes+1))
		closeErr := file.Close()
		if readErr != nil || closeErr != nil || len(working) > MaxGovernanceInputBytes {
			return nil, fmt.Errorf("pose: invalid-federated-governance-input")
		}
		top, err := source.Git("rev-parse", "--show-toplevel")
		if err != nil || !source.SameRoot(strings.TrimSpace(string(top))) {
			return nil, fmt.Errorf("pose: federated-project-revision-unavailable")
		}
		revision, err := source.Git("rev-parse", "--verify", "HEAD")
		if err != nil {
			return nil, fmt.Errorf("pose: federated-project-revision-unavailable")
		}
		object := strings.TrimSpace(string(revision)) + ":" + filepath.ToSlash(rel)
		blobSize, err := source.Git("cat-file", "-s", object)
		if err != nil {
			return nil, fmt.Errorf("pose: federated-project-revision-unavailable")
		}
		var committedSize int64
		if _, err := fmt.Sscan(strings.TrimSpace(string(blobSize)), &committedSize); err != nil || committedSize < 0 || committedSize > MaxGovernanceInputBytes {
			return nil, fmt.Errorf("pose: invalid-federated-governance-input")
		}
		head, err := source.Git("show", object)
		if err != nil || !bytes.Equal(working, head) {
			return nil, fmt.Errorf("pose: federated-governance-input-not-committed")
		}
		inputs[rel] = source.Digest(working)
	}
	return inputs, nil
}
