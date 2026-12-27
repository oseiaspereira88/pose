package cli

import (
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"regexp"
	"sort"
	"strings"
)

type indexRevisionBatch struct {
	resolved map[string]string
	tree     map[string]posemodel.TreeEntry
}

var indexFullCommit = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// Collect only immutable trailer endpoints. A missing parent (including
// the root and shallow boundaries) leaves its chunk to the normal resolver.
func readIndexRevisions(output batchedGitOutput, trailers map[string][]string) *indexRevisionBatch {
	b := &indexRevisionBatch{resolved: map[string]string{}}
	var revs []string
	seen := map[string]bool{}
	for _, ids := range trailers {
		if len(ids) == 0 {
			continue
		}
		for i, id := range []string{ids[0], ids[len(ids)-1]} {
			if !indexFullCommit.MatchString(id) {
				continue
			}
			if i == 0 {
				id += "^"
			}
			if !seen[id] {
				seen[id] = true
				revs = append(revs, id)
			}
		}
	}
	if len(revs) < 4 {
		return b
	}
	sort.Strings(revs)
	for _, chunk := range batchedChunks(revs) {
		args := []string{"rev-parse", "--revs-only", "--end-of-options"}
		for _, rev := range chunk {
			args = append(args, rev+"^{commit}")
		}
		raw, err := output(128*len(chunk), args...)
		ids := strings.Fields(string(raw))
		if err != nil || len(ids) != len(chunk) {
			continue
		}
		for i, id := range ids {
			if indexFullCommit.MatchString(id) {
				b.resolved[chunk[i]] = id
			}
		}
	}
	// The checkout tree is shared by every trailer set. Read trees too:
	// a former file may now name a directory.
	raw, err := output(8<<20, "ls-tree", "-r", "-t", "-z", "HEAD")
	if err != nil {
		return b
	}
	entries := map[string]posemodel.TreeEntry{}
	for _, row := range strings.Split(string(raw), "\x00") {
		if row == "" {
			continue
		}
		meta, path, ok := strings.Cut(row, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || !indexFullCommit.MatchString(fields[2]) {
			return b
		}
		entries[path] = posemodel.TreeEntry{Mode: fields[0], Blob: fields[2]}
	}
	b.tree = entries
	return b
}
