package delivery

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// materialSetDigestAt reads the head tree entries of every path a change set
// names, and the validation matrix, and digests them (ADR
// validation-evidence-binds-to-validated-material). Empty when the tree cannot
// be read or the checkout is shallow: the set then carries the unreadable
// marker and evidence is refused for it.
func (r Repository) materialSetDigestAt(gitOutput gitOutput, head string, in MaterialInputs) string {
	return r.materialSetDigestFromBatch(gitOutput, head, in, nil)
}

func (r Repository) materialSetDigestFromBatch(gitOutput gitOutput, head string, in MaterialInputs, batch *indexRevisionBatch) string {
	unreadable := MaterialDigestUnreadable
	if shallow, err := repositoryIsShallow(gitOutput, r.Root); err != nil || shallow {
		return unreadable
	}
	names := in.Names
	if batch != nil && batch.tree != nil && head == "HEAD" {
		for _, name := range names {
			if strings.ContainsAny(name, "\n\x00") {
				return unreadable
			}
		}
		return r.Host.Material(in, batch.tree)
	}
	tree := map[string]TreeEntry{}
	for start := 0; start < len(names); start += 256 {
		end := min(start+256, len(names))
		args := []string{"ls-tree", "-z", head, "--"}
		for _, name := range names[start:end] {
			if strings.ContainsAny(name, "\n\x00") {
				return unreadable
			}
			args = append(args, ":(literal)"+name)
		}
		out, err := gitOutput(8*1024*1024, args...)
		if err != nil {
			return unreadable
		}
		for _, record := range strings.Split(string(out), "\x00") {
			if record == "" {
				continue
			}
			meta, name, ok := strings.Cut(record, "\t")
			fields := strings.Fields(meta)
			if !ok || len(fields) != 3 {
				return unreadable
			}
			tree[name] = TreeEntry{Mode: fields[0], Blob: fields[2]}
		}
	}
	return r.Host.Material(in, tree)
}

var (
	shallowMu    sync.Mutex
	shallowCache = map[string]shallowEntry{}
)

type shallowEntry struct {
	shallow bool
	marker  string
}

// shallowMarker identifies the state of the shallow file of a plain checkout, so
// a cached answer is dropped when the checkout is unshallowed or becomes shallow.
// It is empty for a checkout whose .git is not a directory (a linked worktree):
// that one is asked every time.
func shallowMarker(root string) string {
	dir := filepath.Join(root, ".git")
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return ""
	}
	info, err := os.Stat(filepath.Join(dir, "shallow"))
	if err != nil {
		return "none"
	}
	return fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
}

// repositoryIsShallow reports whether the checkout lacks history. A shallow
// checkout cannot establish that the head tree and the attributed commits
// describe the same material, so it never binds evidence. The answer is reused
// per root only while the checkout's shallow file is unchanged.
func repositoryIsShallow(gitOutput func(int, ...string) ([]byte, error), root string) (bool, error) {
	marker := shallowMarker(root)
	shallowMu.Lock()
	defer shallowMu.Unlock()
	if entry, ok := shallowCache[root]; ok && marker != "" && entry.marker == marker {
		return entry.shallow, nil
	}
	out, err := gitOutput(64, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return false, err
	}
	value := strings.TrimSpace(string(out)) != "false"
	if marker != "" {
		shallowCache[root] = shallowEntry{shallow: value, marker: marker}
	}
	return value, nil
}

// materialGraphReader binds every lookup to the already resolved commit.
// Keep the union local to this traversal and build it lazily on a miss.
// A failed batch is never an answer, even for a path Git did return.
func (r Repository) materialGraphReader(git gitOutput, head string, sets []ChangeSet) func(MaterialInputs) string {
	var tree map[string]TreeEntry
	tried := false
	return func(in MaterialInputs) string {
		if shallow, err := repositoryIsShallow(git, r.Root); err != nil || shallow {
			return MaterialDigestUnreadable
		}
		if !tried {
			tried = true
			tree = materialGraphTree(git, head, sets)
		}
		if tree == nil {
			return r.materialSetDigestAt(git, head, in)
		}
		return r.Host.Material(in, tree)
	}
}

func materialGraphTree(git gitOutput, head string, sets []ChangeSet) map[string]TreeEntry {
	args := []string{"ls-tree", "-z", head, "--"}
	wanted := map[string]bool{}
	size := 0
	for _, set := range sets {
		if set.MaterialInputs == nil || set.MaterialDigest == "" || set.MaterialDigest == MaterialDigestUnreadable {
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
	tree := make(map[string]TreeEntry, len(wanted))
	for rest := string(raw); rest != ""; {
		record, tail, terminated := strings.Cut(rest, "\x00")
		meta, name, ok := strings.Cut(record, "\t")
		fields := strings.Fields(meta)
		if !terminated || !ok || !wanted[name] || len(fields) != 3 {
			return nil
		}
		delete(wanted, name)
		tree[name] = TreeEntry{Mode: fields[0], Blob: fields[2]}
		rest = tail
	}
	return tree
}

// MaterialHead is the commit whose tree evidence binds to, or "" when the
// checkout has none. A shallow checkout has no commit-bound material: it reads
// HEAD uncached, and is unreadable (review round 1, F1).
func (r Repository) MaterialHead() string {
	if shallow, err := repositoryIsShallow(r.output, r.Root); err != nil || shallow {
		return ""
	}
	out, err := r.output(1024, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// MaterialAt digests one change set's material at head.
func (r Repository) MaterialAt(head string, in MaterialInputs) string {
	return r.materialSetDigestAt(r.output, head, in)
}

// MaterialReader digests the material of many change sets at head with one
// tree read.
func (r Repository) MaterialReader(head string, sets []ChangeSet) func(MaterialInputs) string {
	return r.materialGraphReader(r.output, head, sets)
}
