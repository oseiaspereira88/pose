package delivery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
)

// removalCommitRE is a commit as change sets must name it: a full object
// name, never a revision expression or anything Git could read as an option
// (review round 1, LR-R1-11).
// diffStatusRE is a status of git diff-tree --name-status: a letter, and a
// score for a rename or a copy (LR-R3-04).
var diffStatusRE = regexp.MustCompile(`^([ADMTUX]|[RC][0-9]{1,3})$`)

var removalCommitRE = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// removalHistory reads the Git facts a later removal is judged on, with every
// path literal (never a pathspec, LR-R1-08) and every commit an immutable
// object name; each answer is kept, and an error is an error, never a
// negative answer (LR-R1-04, LR-R1-09).
type removalHistory struct {
	repo    Repository
	shallow map[string]bool
	entries map[string]string
	parents map[string][]string
	renames map[string]map[string]bool
	ancest  map[string]bool
}

// command runs Git on raw object history: replace refs and grafts do not
// change what a removal is judged on (LR-R2-06).
func (h *removalHistory) command(args ...string) *exec.Cmd {
	return h.repo.direct().history(context.Background(), append([]string{"--literal-pathspecs"}, args...)...)
}

func (h *removalHistory) git(limit int, args ...string) ([]byte, error) {
	if h.repo.Reads != nil {
		return h.repo.output(limit, append([]string{"--literal-pathspecs"}, args...)...)
	}
	cmd := h.command(args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &core.LimitedBuffer{Buf: &stdout, Limit: limit}
	cmd.Stderr = &core.LimitedBuffer{Buf: &stderr, Limit: 64 * 1024}
	if err := core.SystemProcesses().Run(cmd); err != nil {
		return nil, fmt.Errorf("git %s: %v: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

// entry is the tree entry of path at commit — mode, type and object — or ""
// when the path is absent there.
func (h *removalHistory) entry(commit, path string) (string, error) {
	key := commit + "\x00" + path
	if v, ok := h.entries[key]; ok {
		return v, nil
	}
	out, err := h.git(64*1024, "ls-tree", "-z", "--full-tree", commit, "--", path)
	if err != nil {
		return "", err
	}
	v := ""
	for _, rec := range strings.Split(string(out), "\x00") {
		if meta, name, ok := strings.Cut(rec, "\t"); ok && name == path {
			v = meta
		}
	}
	h.entries[key] = v
	return v, nil
}

// parentsOf reads a commit's parents from the commit object itself; a commit
// at a shallow boundary, whose parents the repository does not hold, is an
// error, never a root (LR-R2-02).
func (h *removalHistory) parentsOf(commit string) ([]string, error) {
	if v, ok := h.parents[commit]; ok {
		return v, nil
	}
	if h.shallow == nil {
		h.shallow = map[string]bool{}
		out, err := h.git(4*1024, "rev-parse", "--git-path", "shallow")
		if err != nil {
			return nil, err
		}
		path := strings.TrimSpace(string(out))
		if !filepath.IsAbs(path) {
			path = filepath.Join(h.repo.Root, path)
		}
		raw, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		for _, line := range strings.Fields(string(raw)) {
			h.shallow[line] = true
		}
	}
	if h.shallow[commit] {
		return nil, fmt.Errorf("the history is shallow at %s", commit)
	}
	kind, err := h.git(64, "cat-file", "-t", commit)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(kind)) != "commit" {
		return nil, fmt.Errorf("%s is a %s, not a commit", commit, strings.TrimSpace(string(kind)))
	}
	out, err := h.git(1024*1024, "cat-file", "commit", commit)
	if err != nil {
		return nil, err
	}
	header, _, _ := strings.Cut(string(out), "\n\n")
	parents := []string{}
	for _, line := range strings.Split(header, "\n") {
		if parent, ok := strings.CutPrefix(line, "parent "); ok {
			parents = append(parents, parent)
		}
	}
	h.parents[commit] = parents
	return parents, nil
}

// renamedAway reports whether commit, against parent, renames path away.
func (h *removalHistory) renamedAway(parent, commit, path string) (bool, error) {
	key := parent + "\x00" + commit
	if set, ok := h.renames[key]; ok {
		return set[path], nil
	}
	out, err := h.git(8*1024*1024, "diff-tree", "-r", "-M", "-z", "--name-status", "--no-commit-id", parent, commit)
	if err != nil {
		return false, err
	}
	set, err := renamedAwayPaths(out)
	if err != nil {
		return false, err
	}
	h.renames[key] = set
	return set[path], nil
}

// renamedAwayPaths reads the sources of the renames in a git diff-tree -z
// --name-status stream.
func renamedAwayPaths(out []byte) (map[string]bool, error) {
	// Records are a status and its paths: two for a rename or a copy, one
	// otherwise; a path is never read as a status (LR-R2-01).
	set := map[string]bool{}
	if len(out) > 0 && out[len(out)-1] != 0 {
		return nil, errors.New("git diff-tree: unterminated output")
	}
	fields := strings.Split(string(out), "\x00")
	fields = fields[:len(fields)-1]
	for i := 0; i < len(fields); {
		status := fields[i]
		arity := 1
		if diffStatusRE.MatchString(status) && (status[0] == 'R' || status[0] == 'C') {
			arity = 2
		}
		if !diffStatusRE.MatchString(status) || i+arity >= len(fields) {
			return nil, fmt.Errorf("git diff-tree: malformed record %q", status)
		}
		for _, path := range fields[i+1 : i+1+arity] {
			if path == "" {
				return nil, fmt.Errorf("git diff-tree: record %q without a path", status)
			}
		}
		if status[0] == 'R' {
			set[fields[i+1]] = true
		}
		i += 1 + arity
	}
	return set, nil
}

// ancestor reports whether a is an ancestor of b; Git's exit 1 is "no", any
// other failure an error (LR-R1-04).
func (h *removalHistory) ancestor(a, b string) (bool, error) {
	key := a + "\x00" + b
	if v, ok := h.ancest[key]; ok {
		return v, nil
	}
	cmd := h.command("merge-base", "--is-ancestor", a, b)
	var stderr bytes.Buffer
	cmd.Stderr = &core.LimitedBuffer{Buf: &stderr, Limit: 64 * 1024}
	err := core.SystemProcesses().Run(cmd)
	var exit *exec.ExitError
	switch {
	case err == nil:
		h.ancest[key] = true
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		h.ancest[key] = false
	default:
		return false, fmt.Errorf("git merge-base --is-ancestor: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return h.ancest[key], nil
}

// touches reports whether commit changes path's entry against any of its
// parents — a root commit against nothing — so a creation, a modification, a
// type change, a deletion, a rename and a merge that changes it all count
// (LR-R1-02, LR-R1-03).
func (h *removalHistory) touches(commit, path string) (bool, error) {
	here, err := h.entry(commit, path)
	if err != nil {
		return false, err
	}
	parents, err := h.parentsOf(commit)
	if err != nil {
		return false, err
	}
	if len(parents) == 0 {
		return here != "", nil
	}
	for _, parent := range parents {
		there, err := h.entry(parent, path)
		if err != nil {
			return false, err
		}
		if there != here {
			return true, nil
		}
	}
	return false, nil
}

// deletes reports whether commit removes path: absent there, present in a
// parent that does not rename it away (a rename is not a removal, LR-R1-07).
func (h *removalHistory) deletes(commit, path string) (bool, error) {
	here, err := h.entry(commit, path)
	if err != nil || here != "" {
		return false, err
	}
	parents, err := h.parentsOf(commit)
	if err != nil {
		return false, err
	}
	for _, parent := range parents {
		there, err := h.entry(parent, path)
		if err != nil {
			return false, err
		}
		if there == "" {
			continue
		}
		renamed, err := h.renamedAway(parent, commit, path)
		if err != nil {
			return false, err
		}
		if !renamed {
			return true, nil
		}
	}
	return false, nil
}

func (r Repository) Removals(claims []ArtifactClaim, sets []ChangeSet, tracked []string, gaps map[string]string, overrides ...ChangeSet) []ArtifactRemoval {
	present := map[string]bool{}
	for _, path := range tracked {
		present[filepath.ToSlash(path)] = true
	}
	replaced := map[string]bool{}
	for _, set := range overrides {
		replaced[set.Spec] = true
	}
	commitsOf := map[string][]string{}
	invalid := map[string]string{}
	seen := map[string]bool{}
	judged := append([]ChangeSet{}, overrides...)
	for _, set := range sets {
		if !replaced[set.Spec] {
			judged = append(judged, set)
		}
	}
	for spec, why := range gaps {
		if spec != "" && !replaced[spec] {
			invalid[spec] = why
		}
	}
	for _, set := range judged {
		for _, commit := range set.Commits {
			if !removalCommitRE.MatchString(commit) {
				invalid[set.Spec] = "its change set names " + strconv.Quote(commit) + ", which is not an immutable commit"
				continue
			}
			if !seen[set.Spec+"\x00"+commit] {
				seen[set.Spec+"\x00"+commit] = true
				commitsOf[set.Spec] = append(commitsOf[set.Spec], commit)
			}
		}
	}
	for spec := range commitsOf {
		sort.Strings(commitsOf[spec])
	}
	h := &removalHistory{repo: r, entries: map[string]string{}, parents: map[string][]string{}, renames: map[string]map[string]bool{}, ancest: map[string]bool{}}
	var removals []ArtifactRemoval
	for _, removed := range claims {
		if removed.Action != "removed" || present[removed.Path] {
			continue
		}
		r := ArtifactRemoval{Spec: removed.Spec, Path: removed.Path, Supersedes: map[string]string{}, Refusals: map[string]string{}}
		var deletions []string
		var unreadable error
		if why := gaps[""]; why != "" {
			unreadable = errors.New(why)
		} else if why := invalid[removed.Spec]; why != "" {
			unreadable = errors.New("spec " + removed.Spec + ": " + why)
		}
		for _, commit := range commitsOf[removed.Spec] {
			if unreadable != nil {
				break
			}
			deleted, err := h.deletes(commit, removed.Path)
			if err != nil {
				unreadable = err
			} else if deleted {
				deletions = append(deletions, commit)
			}
		}
		if len(deletions) > 0 {
			r.Commit = deletions[0]
		}
		for _, declared := range claims {
			if declared.Path != removed.Path || declared.Spec == removed.Spec || (declared.Action != "created" && declared.Action != "modified") {
				continue
			}
			if unreadable != nil {
				r.Refusals[declared.Spec] = "the history could not be read: " + unreadable.Error()
				continue
			}
			if len(deletions) == 0 {
				continue
			}
			if why := invalid[declared.Spec]; why != "" {
				r.Refusals[declared.Spec] = why
				continue
			}
			via, why := precedingDeletion(h, commitsOf[declared.Spec], declared.Path, deletions)
			if via != "" {
				r.Supersedes[declared.Spec] = via
			} else {
				r.Refusals[declared.Spec] = why
			}
		}
		if len(r.Supersedes) == 0 {
			r.Supersedes = nil
		}
		if len(r.Refusals) == 0 {
			r.Refusals = nil
		}
		removals = append(removals, r)
	}
	return removals
}

// precedingDeletion is the first of deletions that every commit of commits
// touching path is an ancestor of, or why none is.
func precedingDeletion(h *removalHistory, commits []string, path string, deletions []string) (string, string) {
	var touched []string
	for _, commit := range commits {
		ok, err := h.touches(commit, path)
		if err != nil {
			return "", "the history could not be read: " + err.Error()
		}
		if ok {
			touched = append(touched, commit)
		}
	}
	if len(touched) == 0 {
		return "", "this spec's change to it is not in its attributed change set"
	}
	for _, deletion := range deletions {
		all := true
		for _, commit := range touched {
			if commit == deletion {
				all = false
				break
			}
			ok, err := h.ancestor(commit, deletion)
			if err != nil {
				return "", "the history could not be read: " + err.Error()
			}
			if !ok {
				all = false
				break
			}
		}
		if all {
			return deletion, ""
		}
	}
	return "", "this spec's change to it does not precede the removal"
}
