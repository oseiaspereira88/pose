package delivery

import (
	"sort"

	"github.com/harne8/pose-mcp/internal/core"
)

type ChangeSet struct {
	ID           string         `json:"id"`
	Spec         string         `json:"spec,omitempty"`
	Selector     string         `json:"selector"`
	Base         string         `json:"base"`
	Head         string         `json:"head"`
	ResolvedBase string         `json:"resolved_base"`
	ResolvedHead string         `json:"resolved_head"`
	Commits      []string       `json:"commits,omitempty"`
	Paths        []ObservedPath `json:"paths"`
	DiffDigest   string         `json:"diff_digest"`
	// DiffRendering names how DiffDigest's patch was rendered; a published
	// digest is reused only under the same rendering.
	DiffRendering string `json:"diff_rendering,omitempty"`
	DiffOrigin    string `json:"diff_origin,omitempty"`
	// PreBaselinePaths are observed paths that only commits at or before the
	// history baseline changed: they are not judged for attribution.
	PreBaselinePaths []string `json:"pre_baseline_paths,omitempty"`
	// MaterialDigest digests the diffs of the commits that are not purely
	// administrative records (material_binding.go); empty when not computed.
	MaterialDigest string `json:"material_digest,omitempty"`
	// MaterialInputs are the names and rename destinations the digest was computed from.
	MaterialInputs *MaterialInputs `json:"material_inputs,omitempty"`
}

// TreeEntry is one entry of the validated head's tree.
type TreeEntry struct{ Mode, Blob string }

// MaterialInputs are what a material digest is computed from: the paths a change
// set names (both sides of a rename, and the validation matrix) and the
// destinations of renames. They are stored with the set so the digest can be
// recomputed against the current tree without the commits' own records.
type MaterialInputs struct {
	Names []string `json:"names"`
	Moved []string `json:"moved,omitempty"`
}

// MaterialInputsOf derives the inputs from per-commit path records. They must
// be unmerged: folding a create and a later rename into one creation would hide
// that the file moved into a class.
func MaterialInputsOf(paths []ObservedPath) MaterialInputs {
	names := map[string]bool{core.InstanceDirectory + "/indexes/validation-matrix.json": true}
	moved := map[string]bool{}
	for _, p := range paths {
		for _, name := range []string{p.Path, p.OldPath, p.NewPath} {
			if name != "" {
				names[name] = true
			}
		}
		// A rename destination is material whatever directory it lands in:
		// otherwise moving a source file into a class would hide its later edits.
		if p.OldPath != "" && p.NewPath != "" {
			moved[p.NewPath] = true
		}
	}
	in := MaterialInputs{}
	for name := range names {
		in.Names = append(in.Names, name)
	}
	for name := range moved {
		in.Moved = append(in.Moved, name)
	}
	sort.Strings(in.Names)
	sort.Strings(in.Moved)
	return in
}

// MaterialDigestUnreadable marks a change set whose head tree could not be read
// or whose checkout is not complete. It never binds evidence and never lets
// evidence recorded without it pass as current.
const MaterialDigestUnreadable = "unreadable"

// WithoutMaterialDigest copies change sets without the material digest, so the
// commit-bound digests keep the representation results were recorded against.
func WithoutMaterialDigest(sets []ChangeSet) []ChangeSet {
	out := make([]ChangeSet, len(sets))
	for i, set := range sets {
		set.MaterialDigest = ""
		set.MaterialInputs = nil
		out[i] = set
	}
	return out
}

const (
	gitEmptyTreeSHA1   = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
	gitEmptyTreeSHA256 = "6ef19b41225c5369f1c104d45d8d85efa9b057b53b14b4b9b939dd74decc5321"
)

// GitEmptyTree is the empty tree in commit's object format: the base of a change
// set that starts at a repository's first commit (spec
// pose-history-readers-read-raw R2, D2).
func GitEmptyTree(commit string) string {
	if len(commit) == len(gitEmptyTreeSHA256) {
		return gitEmptyTreeSHA256
	}
	return gitEmptyTreeSHA1
}

// IsGitEmptyTree says that revision is the base of such a change set.
func IsGitEmptyTree(revision string) bool {
	return revision == gitEmptyTreeSHA1 || revision == gitEmptyTreeSHA256
}

// ChangeSetRange is the revision range of a change set for rev-list and log.
func ChangeSetRange(base, head string) string {
	if IsGitEmptyTree(base) {
		return head
	}
	return base + ".." + head
}
