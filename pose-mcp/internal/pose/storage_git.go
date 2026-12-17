package pose

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type StorageBytes struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

func (b *StorageBytes) add(n int64) { b.Files++; b.Bytes += n }

type StorageTree struct {
	Commit string `json:"commit"`
	StorageBytes
}

type StorageGit struct {
	Head    StorageTree  `json:"head"`
	Compare *StorageTree `json:"compare,omitempty"`
	Changed StorageBytes `json:"changed_local"`
	Ignored StorageBytes `json:"ignored_local"`
	Deleted int          `json:"deleted_paths"`
}

var storageCommitID = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

func storageGitRead(ctx context.Context, root string, args ...string) ([]byte, error) {
	// Keep reads local in partial clones. Never invoke the repository's
	// filesystem monitor or update the index during a status request.
	args = append([]string{"--no-lazy-fetch", "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false"}, args...)
	return runGovernanceGitCommandContext(ctx, nil, root, args, 32<<20)
}

func storageHead(ctx context.Context, root string) string {
	b, err := storageGitRead(ctx, root, "rev-parse", "--show-prefix", "HEAD")
	if err != nil || !bytes.HasPrefix(b, []byte("\n")) {
		return ""
	}
	id := strings.TrimSpace(string(b))
	if !storageCommitID.MatchString(id) {
		return ""
	}
	return id
}

func storageTree(ctx context.Context, root, ref string) (*StorageTree, error) {
	if !storageCommitID.MatchString(ref) {
		return nil, fmt.Errorf("invalid commit")
	}
	raw, err := storageGitRead(ctx, root, "ls-tree", "-rlz", ref+"^{commit}", "--", storageRoot)
	if err != nil {
		return nil, err
	}
	tree := &StorageTree{Commit: ref}
	for len(raw) > 0 {
		record, rest, ok := bytes.Cut(raw, []byte{0})
		meta, _, hasName := bytes.Cut(record, []byte{'\t'})
		fields := strings.Fields(string(meta))
		if !ok || !hasName || len(fields) != 4 || tree.Files >= storageMaxEntries {
			return nil, fmt.Errorf("incomplete tree")
		}
		if fields[0] == "100644" || fields[0] == "100755" {
			size, err := strconv.ParseInt(fields[3], 10, 64)
			if err != nil || size < 0 {
				return nil, fmt.Errorf("invalid object size")
			}
			tree.add(size)
		}
		raw = rest
	}
	return tree, nil
}

func (s *storageScan) readGit(ctx context.Context, root, compare string) {
	head := storageHead(ctx, root)
	if head == "" {
		s.issue("git-unavailable")
		return
	}
	tree, err := storageTree(ctx, root, head)
	if err != nil {
		s.issue("git-tree")
		return
	}
	g := &StorageGit{Head: *tree}
	s.report.Git = g
	if compare != "" {
		g.Compare, err = storageTree(ctx, root, compare)
		if err != nil {
			s.issue("comparison-unavailable")
		}
	}
	raw, err := storageGitRead(ctx, root, "status", "--porcelain=v1", "-z", "--no-renames", "--untracked-files=all", "--ignored=traditional", "--ignore-submodules=all", "--", storageRoot)
	if err != nil {
		s.issue("git-status")
		return
	}
	for count := 0; len(raw) > 0; count++ {
		line, rest, ok := bytes.Cut(raw, []byte{0})
		if !ok || len(line) < 4 || line[2] != ' ' || count >= storageMaxEntries {
			s.issue("git-status")
			return
		}
		raw = rest
		if f, ok := s.files[string(line[3:])]; ok {
			if string(line[:2]) == "!!" {
				g.Ignored.add(f.size)
			} else {
				g.Changed.add(f.size)
			}
		} else if line[0] == 'D' || line[1] == 'D' {
			g.Deleted++
		}
	}
	if storageHead(ctx, root) != head {
		s.issue("concurrent-change")
	}
}
