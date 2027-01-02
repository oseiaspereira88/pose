package validate

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
)

// Checkout reads the working copy a run validates. Git makes a raw command
// that ignores replacement objects, Bounded limits what one answers, and Diff
// reads the index without writing it. Metadata and Specs are paths from Root.
type Checkout struct {
	Root, Metadata, Specs         string
	Processes                     core.Processes
	Git                           func(args ...string) *exec.Cmd
	Bounded                       func(limit int, args ...string) ([]byte, error)
	Diff                          func(args ...string) ([]byte, error)
	GitError                      func(what string, err error, stderr []byte) error
	Administrative, MayHoldRecord func(string) bool
}

// Head is the commit checked out, or "" when it cannot be read.
func (c Checkout) Head() string {
	head, err := c.Bounded(1024, "rev-parse", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(head))
}

// english makes Git answer in the C locale, whatever the operator's is.
func english(cmd *exec.Cmd) { cmd.Env = append(cmd.Env, "LC_ALL=C", "LANGUAGE=C") }

// Clean reports whether the working copy equals HEAD in every
// path outside the administrative classes, untracked files included. A status
// that cannot be read is not clean.
func (c Checkout) Clean() bool { return c.unchanged("all") }

func (c Checkout) unchanged(untracked string) bool {
	// Mode changes count whatever core.fileMode says (review round 13, N36).
	out, err := c.Bounded(16*1024*1024, "-c", "core.fileMode=true", "status", "--porcelain=v1", "-z", "--ignore-submodules=none", "--untracked-files="+untracked)
	if err != nil {
		return false
	}
	records := strings.Split(string(out), "\x00")
	var administrative []string
	for i := 0; i < len(records); i++ {
		record := records[i]
		if len(record) < 4 {
			continue
		}
		paths := []string{record[3:]}
		if record[0] == 'R' || record[0] == 'C' || record[1] == 'R' || record[1] == 'C' {
			// A rename or copy carries its source as the next record.
			if i+1 < len(records) {
				i++
				paths = append(paths, records[i])
			}
		}
		for _, p := range paths {
			if !c.Administrative(p) {
				return false
			}
			administrative = append(administrative, p)
		}
	}
	return c.recordsAreRegular(administrative)
}

// TrackedUnchanged reports whether no tracked file differs from HEAD
// outside the administrative records. Untracked files are not counted: checks
// leave build products behind, and those are not the material they ran over.
func (c Checkout) TrackedUnchanged() bool { return c.unchanged("no") }

// recordsAreRegular reports whether every changed administrative
// path is a regular file at HEAD (or new): editing a committed symlink or
// submodule inside a class is a material change, as in MaterialSetDigest.
func (c Checkout) recordsAreRegular(paths []string) bool {
	if len(paths) == 0 {
		return true
	}
	args := []string{"ls-tree", "-z", "HEAD", "--"}
	for _, p := range paths {
		if strings.ContainsAny(p, "\n\x00") {
			return false
		}
		// The working copy as well as HEAD: a regular record replaced by a link, or
		// a new link, is not a record.
		if info, err := os.Lstat(filepath.Join(c.Root, filepath.FromSlash(p))); err == nil && !info.Mode().IsRegular() {
			return false
		}
		args = append(args, ":(literal)"+p)
	}
	out, err := c.Bounded(8*1024*1024, args...)
	if err != nil {
		return false
	}
	for _, record := range strings.Split(string(out), "\x00") {
		meta, _, ok := strings.Cut(record, "\t")
		if !ok {
			continue
		}
		if fields := strings.Fields(meta); len(fields) == 3 && fields[0] != "100644" && fields[0] != "100755" {
			return false
		}
	}
	return true
}

// Validates is the full predicate a run must satisfy at its
// start and at its end to validate head (review rounds 8–14): no tracked or
// untracked unignored difference in status (mode changes included), no index
// entry hiding edits, and every submodule checked out at its recorded commit
// (an uninitialized one reads as clean to status).
func (c Checkout) Validates(head string) bool {
	if !c.Clean() {
		return false
	}
	if hidden, err := c.hiddenIndexEntries(head); err != nil || hidden != "" {
		return false
	}
	if c.MisplacedSubmodule(head) != "" {
		return false
	}
	// Nested submodules are neither witnessed nor checked: a run over them
	// cannot claim its recorded material (review round 16, N48).
	links, err := c.Gitlinks(c.Root, head)
	if err != nil {
		return false
	}
	for sub, commit := range links {
		nested, err := c.Gitlinks(filepath.Join(c.Root, filepath.FromSlash(sub)), commit)
		if err != nil || len(nested) > 0 {
			return false
		}
	}
	return true
}

// MovementWitness summarizes the reflog lengths of HEAD and of every
// checked-out submodule's HEAD; "" when any cannot be read, so the witness
// never passes by default.
func (c Checkout) MovementWitness(head string) string {
	parent := c.headReflogLength(c.Root)
	if parent < 0 || head == "" {
		return ""
	}
	parts := []string{fmt.Sprintf(".=%d", parent)}
	links, err := c.Gitlinks(c.Root, head)
	if err != nil {
		return ""
	}
	subs := make([]string, 0, len(links))
	for sub := range links {
		subs = append(subs, sub)
	}
	sort.Strings(subs)
	for _, sub := range subs {
		repo := filepath.Join(c.Root, filepath.FromSlash(sub))
		if _, err := os.Stat(filepath.Join(repo, ".git")); err != nil {
			parts = append(parts, sub+"=absent")
			continue
		}
		n := c.headReflogLength(repo)
		if n < 0 {
			return ""
		}
		parts = append(parts, fmt.Sprintf("%s=%d", sub, n))
	}
	return strings.Join(parts, ",")
}

// headReflogLength counts the entries of HEAD's reflog; -1 when it cannot be
// read or reflogs are disabled.
func (c Checkout) headReflogLength(root string) int {
	out, err := c.Processes.Output(c.Git("-C", root, "reflog", "show", "--format=%H", "HEAD", "--"))
	if err != nil {
		return -1
	}
	lines := strings.Count(string(out), "\n")
	if lines == 0 {
		return -1
	}
	return lines
}

// MisplacedSubmodule returns a gitlink of head whose working repository is
// missing or not at the recorded commit; "" when every one is.
func (c Checkout) MisplacedSubmodule(head string) string {
	links, err := c.Gitlinks(c.Root, head)
	if err != nil {
		return "(gitlinks unreadable)"
	}
	for sub, commit := range links {
		repo := filepath.Join(c.Root, filepath.FromSlash(sub))
		if _, err := os.Stat(filepath.Join(repo, ".git")); err != nil {
			return sub
		}
		out, err := c.Processes.Output(c.Git("-C", repo, "rev-parse", "HEAD"))
		if err != nil || strings.TrimSpace(string(out)) != commit {
			return sub
		}
	}
	return ""
}

// hiddenIndexEntries returns a tracked path, in the repository or in one of
// its checked-out submodules, whose index entry is marked assume-unchanged or
// skip-worktree: status cannot see edits to it.
func (c Checkout) hiddenIndexEntries(head string) (string, error) {
	check := func(repo, prefix string) (string, error) {
		out, err := c.Processes.Output(c.Git("-C", repo, "ls-files", "-v", "-z"))
		if err != nil {
			return "", err
		}
		for _, entry := range strings.Split(string(out), "\x00") {
			if len(entry) < 3 {
				continue
			}
			tag := entry[0]
			if (tag >= 'a' && tag <= 'z') || tag == 'S' {
				return path.Join(prefix, entry[2:]), nil
			}
		}
		return "", nil
	}
	if hidden, err := check(c.Root, ""); err != nil || hidden != "" {
		return hidden, err
	}
	links, err := c.Gitlinks(c.Root, head)
	if err != nil {
		return "", err
	}
	for sub := range links {
		repo := filepath.Join(c.Root, filepath.FromSlash(sub))
		if _, err := os.Stat(filepath.Join(repo, ".git")); err != nil {
			continue
		}
		if hidden, err := check(repo, sub); err != nil || hidden != "" {
			return hidden, err
		}
	}
	return "", nil
}

// Gitlinks lists the gitlinks of a tree: path and recorded commit.
func (c Checkout) Gitlinks(repo, commit string) (map[string]string, error) {
	out, err := c.Processes.Output(c.Git("-C", repo, "ls-tree", "-r", "-z", commit))
	if err != nil {
		return nil, err
	}
	links := map[string]string{}
	for _, entry := range strings.Split(string(out), "\x00") {
		if !strings.HasPrefix(entry, "160000 ") {
			continue
		}
		tab := strings.IndexByte(entry, '\t')
		fields := strings.Fields(entry[:max(tab, 0)])
		if tab < 0 || len(fields) != 3 {
			return nil, fmt.Errorf("unexpected tree entry %q", entry)
		}
		links[entry[tab+1:]] = fields[2]
	}
	return links, nil
}

// DiffersFrom reports whether rel in the working copy differs
// from its blob at head; absent on both sides is equal.
func (c Checkout) DiffersFrom(head, rel string) (bool, error) {
	present, err := c.inTree(head, rel)
	if err != nil {
		return true, err
	}
	working, werr := os.ReadFile(filepath.Join(c.Root, filepath.FromSlash(rel)))
	if !present {
		// Absent from the commit: equal only when absent from the copy too.
		return !errors.Is(werr, os.ErrNotExist), nil
	}
	// <head>:./<rel> names rel from the c.Root; <head>:<rel> would name it from
	// the repository top (R1).
	committed, cerr := c.Processes.Output(c.Git("-C", c.Root, "show", head+":./"+rel))
	if cerr != nil {
		return true, fmt.Errorf("%s at %s is unreadable: %v", rel, head, cerr)
	}
	if werr != nil {
		return true, nil
	}
	return !bytes.Equal(working, committed), nil
}

// inTree reports whether rel is an entry of head's tree, reading the tree,
// not the blob; a tree that cannot be read is an error.
func (c Checkout) inTree(head, rel string) (bool, error) {
	out, err := c.Processes.Output(c.Git("-C", c.Root, "ls-tree", "-z", head, "--", rel))
	if err != nil {
		return false, fmt.Errorf("the tree of %s is unreadable: %v", head, err)
	}
	return strings.TrimSpace(strings.TrimRight(string(out), "\x00")) != "", nil
}
