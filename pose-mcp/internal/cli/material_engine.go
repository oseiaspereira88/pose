package cli

import (
	"io/fs"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/version"
)

func init() {
	posemodel.SetEngineVersion(version.Version)
	posemodel.SetCurrentMaterialAt(func(root string) string {
		// A shallow checkout has no commit-bound material: it reads HEAD
		// uncached, and is unreadable (review round 1, F1).
		git := func(limit int, args ...string) ([]byte, error) { return gitOutputBounded(root, limit, args...) }
		if shallow, err := repositoryIsShallow(git, root); err != nil || shallow {
			return ""
		}
		out, err := gitOutputBounded(root, 1024, "rev-parse", "--verify", "HEAD")
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}, func(root, head string, in posemodel.MaterialInputs) string {
		git := func(limit int, args ...string) ([]byte, error) { return gitOutputBounded(root, limit, args...) }
		return materialSetDigestAt(git, root, head, in)
	})
	posemodel.SetCurrentMaterialBatch(func(root, head string, sets []posemodel.ChangeSet) func(posemodel.MaterialInputs) string {
		git := func(limit int, args ...string) ([]byte, error) { return gitOutputBounded(root, limit, args...) }
		return materialGraphReader(git, root, head, sets)
	})
}

// materialGraphReader binds every lookup to the already resolved commit.
// Keep the union local to this traversal and build it lazily on a miss.
// A failed batch is never an answer, even for a path Git did return.
func materialGraphReader(git func(int, ...string) ([]byte, error), root, head string, sets []posemodel.ChangeSet) func(posemodel.MaterialInputs) string {
	var tree map[string]posemodel.TreeEntry
	tried := false
	return func(in posemodel.MaterialInputs) string {
		if shallow, err := repositoryIsShallow(git, root); err != nil || shallow {
			return posemodel.MaterialDigestUnreadable
		}
		if !tried {
			tried = true
			tree = materialGraphTree(git, head, sets)
		}
		if tree == nil {
			return materialSetDigestAt(git, root, head, in)
		}
		return posemodel.MaterialSetDigestIn(posemodel.InstanceLayoutVersion(root), in, tree)
	}
}

func materialGraphTree(git func(int, ...string) ([]byte, error), head string, sets []posemodel.ChangeSet) map[string]posemodel.TreeEntry {
	args := []string{"ls-tree", "-z", head, "--"}
	wanted := map[string]bool{}
	size := 0
	for _, set := range sets {
		if set.MaterialInputs == nil || set.MaterialDigest == "" || set.MaterialDigest == posemodel.MaterialDigestUnreadable {
			continue
		}
		for _, name := range set.MaterialInputs.Names {
			if wanted[name] {
				continue
			}
			if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "\n\x00") {
				return nil
			}
			arg := ":(literal)" + name
			size += len(arg) + 1
			if size > 128<<10 || len(wanted) >= 4096 {
				return nil
			}
			args = append(args, arg)
			wanted[name] = true
		}
	}
	if len(wanted) == 0 {
		return nil
	}
	// A path paired with a descendant changes how ls-tree descends.
	for name := range wanted {
		for i := range name {
			if name[i] == '/' && wanted[name[:i]] {
				return nil
			}
		}
	}
	// One union under the individual cap also bounds each subset.
	raw, err := git(8<<20, args...)
	if err != nil {
		return nil
	}
	tree := make(map[string]posemodel.TreeEntry, len(wanted))
	for rest := string(raw); rest != ""; {
		record, tail, terminated := strings.Cut(rest, "\x00")
		meta, name, ok := strings.Cut(record, "\t")
		fields := strings.Fields(meta)
		if !terminated || !ok || !wanted[name] || len(fields) != 3 {
			return nil
		}
		delete(wanted, name)
		tree[name] = posemodel.TreeEntry{Mode: fields[0], Blob: fields[2]}
		rest = tail
	}
	return tree
}
