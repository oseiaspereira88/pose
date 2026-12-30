package pose

import (
	"bytes"
	"fmt"
	"strings"
)

// The graph normalizes both layouts to one vocabulary. A new review, unlike
// a historical lookup, must name the file that the attributed commits edited.
// Only restore the matrix spelling when every observer proves the same edit
// location. Neither a range diff nor the file's presence proves attribution.
func (s reviewMaterial) reviewMatrixLocation(sets []ChangeSet) (string, error) {
	current := ResolveInstanceRef(s.root, validationMatrixPath)
	if current == validationMatrixPath {
		return validationMatrixPath, nil
	}
	files := s.files
	producer := governanceProducerFromFiles(files, "review")
	left := reviewAttributionMaxCommits
	found := false
	for _, set := range sets {
		observes := false
		for _, p := range set.Paths {
			if p.NewPath == validationMatrixPath || p.OldPath == validationMatrixPath {
				return validationMatrixPath, nil
			}
			if p.Path == validationMatrixPath {
				if p.Action != "modified" {
					return validationMatrixPath, nil
				}
				observes = true
			}
		}
		if !observes {
			continue
		}
		if len(set.Commits) == 0 || len(set.Commits) > left {
			return validationMatrixPath, nil
		}
		left -= len(set.Commits)
		args := []string{"--literal-pathspecs", "log", "--no-walk", "-m", "--no-renames", "--format=", "--raw", "--no-abbrev", "-z"}
		for _, rev := range set.Commits {
			if !isGitRevision(rev) {
				return validationMatrixPath, nil
			}
			args = append(args, rev)
		}
		args = append(args, "--", validationMatrixPath, current)
		raw, err := CaptureGovernanceRawHistoryGitIn(files, s.root, producer, 2<<20, args...)
		if err != nil || !onlyMatrixEdits(raw, current) {
			return validationMatrixPath, nil
		}
		found = true
	}
	if !found {
		return validationMatrixPath, nil
	}

	// Verify the recorded file at the revision on which it moved. A later
	// edit is a separate Git input, never a substitute for the original.
	dest, err := s.resolveWritable(validationMatrixPath)
	if err != nil {
		return "", err
	}
	if dest != current {
		return "", fmt.Errorf("matrix moved to unexpected destination %s", dest)
	}
	moves, err := s.readRelocations()
	if err != nil {
		return "", err
	}
	for _, m := range moves {
		if m.From != validationMatrixPath {
			continue
		}
		if m.Operation != "layout-migration" || m.Kind != "" || m.To != current || !isGitRevision(m.Commit) {
			return "", fmt.Errorf("unverified matrix migration to %s", current)
		}
		original, err := CaptureGovernanceRawHistoryGitIn(files, s.root, producer, relocationContentMaxBytes, "cat-file", "blob", m.Commit+":"+m.From)
		if err != nil || relocationDigest(original) != m.Digest {
			return "", fmt.Errorf("matrix migration digest unavailable or inconsistent at %s", m.Commit)
		}
	}
	// A status query can omit assume-unchanged files. Compare the bounded
	// regular file with the selected checkout as well.
	working, err := digestConfined(files, s.root, current)
	if err != nil {
		return "", err
	}
	committed, err := CaptureGovernanceRawHistoryGitIn(files, s.root, producer, relocationContentMaxBytes, "cat-file", "blob", "HEAD:"+current)
	if err != nil || working != relocationDigest(committed) {
		return "", fmt.Errorf("%s is not the committed validation matrix", current)
	}
	return current, nil
}

// Git --raw -z emits a header and path per change with rename detection off.
func onlyMatrixEdits(raw []byte, current string) bool {
	if len(raw) == 0 {
		return false
	}
	for len(raw) > 0 {
		header, rest, ok := bytes.Cut(raw, []byte{0})
		if !ok {
			return false
		}
		path, next, ok := bytes.Cut(rest, []byte{0})
		fields := strings.Fields(string(header))
		if !ok || string(path) != current || len(fields) != 5 || fields[4] != "M" ||
			!strings.HasPrefix(fields[0], ":") || !regularMode(fields[0][1:]) || !regularMode(fields[1]) ||
			!isGitRevision(fields[2]) || !isGitRevision(fields[3]) {
			return false
		}
		raw = next
	}
	return true
}

// A sealed file requires content-bound relocation. The editable matrix
// uses its writable location and the history of the move.
type reviewMaterial struct {
	root            string
	files           Files
	resolve         func(string) (string, error)
	resolveWritable func(string) (string, error)
	readRelocations func() ([]RelocationEntry, error)
}

func reviewMaterialFor(s ProjectRead) reviewMaterial {
	ledger := Evidence(s)
	return reviewMaterial{
		root: s.Root, files: FilesOrNative(s.FS),
		resolve:         ledger.ResolveRelocatedPath,
		resolveWritable: ledger.ResolveRelocatedWritablePath,
		readRelocations: ledger.ReadRelocations,
	}
}
