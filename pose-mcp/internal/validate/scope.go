package validate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// safeRevision rejects revisions that could be parsed as options or escape
// expected forms (confinement: never pass untrusted flags to git).
var safeRevision = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/~^-]*$`)

type ModulePolicy struct {
	Criticality string   `json:"criticality"`
	DependsOn   []string `json:"dependsOn"`
	// SelfContained declares that the module's checks read only its own
	// directory and its declared dependencies, so a change outside every
	// module does not select it (spec pose-validate-carries-unchanged-checks R6).
	SelfContained bool `json:"selfContained"`
}

type ModuleMetadata struct {
	Modules map[string]ModulePolicy `json:"modules"`
	// carry is a selection for validate --carry: a high- or
	// critical-criticality module nothing changed in carries its prior
	// result, which ran the same checks over the same files with the same
	// engine, instead of running again (decided by the maintainer,
	// 2026-12-15; spec pose-validation-and-review-cost-less R6).
	carry bool
}

// workingMetadata reads the module metadata. An absent file is empty
// metadata; a file that does not decode is an error, never a partial
// reading that could keep an exemption and drop a dependency (review round
// 3, N6).
func (c Checkout) workingMetadata() (ModuleMetadata, error) {
	var meta ModuleMetadata
	raw, err := os.ReadFile(filepath.Join(c.Root, filepath.FromSlash(c.Metadata)))
	if errors.Is(err, os.ErrNotExist) {
		return meta, nil
	}
	if err != nil {
		return meta, fmt.Errorf("module metadata is unreadable: %v", err)
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return ModuleMetadata{}, fmt.Errorf("module metadata does not decode: %v", err)
	}
	return meta, nil
}

// MetadataAt reads the module metadata of commit head: absent is empty,
// undecodable is an error.
func (c Checkout) MetadataAt(head string) (ModuleMetadata, error) {
	var meta ModuleMetadata
	rel := c.Metadata
	// Absence is read from the pinned tree; a listed blob that cannot be read
	// is an error, never an empty policy (review round 18, N52).
	present, err := c.inTree(head, rel)
	if err != nil {
		return meta, err
	}
	if !present {
		return meta, nil
	}
	raw, err := c.Processes.Output(c.Git("-C", c.Root, "show", head+":./"+rel))
	if err != nil {
		return meta, fmt.Errorf("module metadata at %s is unreadable: %v", head, err)
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return ModuleMetadata{}, fmt.Errorf("module metadata does not decode: %v", err)
	}
	return meta, nil
}

// ScopeSelection maps selected module → deterministic selection reason.
type ScopeSelection struct {
	Base, Head string
	Changed    []string
	Selected   map[string]string
}

func (s ScopeSelection) Range() string {
	if s.Head == "" {
		return s.Base + "..worktree"
	}
	return s.Base + ".." + s.Head
}

// ChangedScope resolves the selection. Modules are selected when they
// contain changed files, depend (transitively) on a changed module, or policy
// widens them (criticality high or critical). A change outside every module selects
// every module that does not declare itself self-contained — uncertainty
// prefers safe execution. Excluded paths (the run's own canonical result) are
// not changes.
func (c Checkout) ChangedScope(base, head string, modules []Module, exclude ...string) (ScopeSelection, error) {
	meta, err := c.workingMetadata()
	if err != nil {
		return ScopeSelection{Base: base, Head: head, Selected: map[string]string{}}, err
	}
	return c.ChangedScopeWith(base, head, modules, meta, exclude...)
}

// ChangedScopeWith selects with the given metadata snapshot, so a
// caller that verified one snapshot selects with exactly it (review round 17,
// N50).
func (c Checkout) ChangedScopeWith(base, head string, modules []Module, meta ModuleMetadata, exclude ...string) (ScopeSelection, error) {
	sel := ScopeSelection{Base: base, Head: head, Selected: map[string]string{}}
	for _, rev := range []string{base, head} {
		if rev != "" && !safeRevision.MatchString(rev) {
			return sel, fmt.Errorf("unsafe git revision: %q", rev)
		}
	}
	// NUL-delimited and without rename pairing: a quoted or multi-line name
	// keeps its owner, and a rename names both its source and its destination
	// (review round 2, N1 and N3).
	// Configuration never hides a changed gitlink (review round 8, N23).
	// diff.relative=false: the names are read as top-relative below
	// (review round 3, N1).
	gitArgs := []string{"-C", c.Root, "-c", "diff.ignoreSubmodules=none", "-c", "diff.relative=false", "diff", "--ignore-submodules=none", "--name-only", "-z", "--no-renames", base}
	if head != "" {
		gitArgs = append(gitArgs, head)
	}
	gitArgs = append(gitArgs, "--")
	// The diff reads the index without writing it (spec
	// pose-validate-reads-leave-the-index-alone R1).
	out, err := c.Diff(gitArgs...)
	if err != nil {
		return sel, c.scopeDiffError(base, head, sel.Range(), err)
	}
	// Git names changes from the repository top. With the c.Root below it, a
	// change inside the c.Root is named from the c.Root, so its module owns it,
	// and one outside stays a change outside every module, which selects the
	// c.Root, never nothing (review rounds 1 N7, 2 N1).
	prefix, err := c.RootPrefix()
	if err != nil {
		return sel, fmt.Errorf("scope selection over %s: %v", sel.Range(), err)
	}
	for _, name := range strings.Split(string(out), "\x00") {
		if name != "" {
			sel.Changed = append(sel.Changed, RootRelative(prefix, filepath.ToSlash(name)))
		}
	}
	if head == "" {
		// Worktree comparisons must also see untracked files — invisible new
		// code must never silently narrow validation (safe execution wins).
		// A failed listing fails the selection: untracked files never leave
		// it silently (spec pose-validate-index-reads-residuals R4).
		// From the whole repository, named from its top, then from the c.Root
		// as the diff's names are: below the top an untracked file outside
		// the c.Root selects the c.Root, as a tracked change there does (spec
		// pose-residuals-after-2026-11-28 R1).
		lsCmd := c.Git("-C", c.Root, "ls-files", "-z", "--others", "--exclude-standard", "--full-name", "--", ":/")
		english(lsCmd)
		var lsErr bytes.Buffer
		lsCmd.Stderr = &lsErr
		untracked, err := c.Processes.Output(lsCmd)
		if err != nil {
			return sel, fmt.Errorf("scope selection over %s: %v", sel.Range(), c.GitError("git ls-files", err, lsErr.Bytes()))
		}
		for _, name := range strings.Split(string(untracked), "\x00") {
			if name != "" {
				sel.Changed = append(sel.Changed, RootRelative(prefix, filepath.ToSlash(name)))
			}
		}
	}
	if len(exclude) > 0 {
		excluded := map[string]bool{}
		for _, path := range exclude {
			excluded[filepath.ToSlash(filepath.Clean(path))] = true
		}
		kept := sel.Changed[:0]
		for _, file := range sel.Changed {
			if !excluded[file] {
				kept = append(kept, file)
			}
		}
		sel.Changed = kept
	}
	sort.Strings(sel.Changed)

	moduleOf := func(file string) string {
		match := ""
		for _, m := range modules {
			if file == m.Rel || strings.HasPrefix(file, m.Rel+"/") {
				if len(m.Rel) > len(match) {
					match = m.Rel
				}
			}
		}
		return match
	}
	// Every changed file selects, independently of one another (review rounds
	// 2–4, N2, N5, N7, N8):
	//   - its most specific owning module;
	//   - every module under it (a gitlink or a replaced directory changes what
	//     lies beneath);
	//   - every module whose declared dependsOn contains it, lies under it, or
	//     is the project c.Root ".", whether or not the dependency is discovered;
	//   - when no module owns it: the c.Root module and every module that does
	//     not declare itself self-contained (safe execution wins).
	selectModule := func(rel, reason string) {
		if _, ok := sel.Selected[rel]; !ok {
			sel.Selected[rel] = reason
		}
	}
	for _, file := range sel.Changed {
		owner := moduleOf(file)
		if owner != "" {
			selectModule(owner, "contains changed file: "+file)
			// An enclosing module's checks may read inside the modules nested
			// in its directory, and the c.Root module encloses them all (review
			// round 9, N25).
			for _, m := range modules {
				if m.Rel != owner && (m.Rel == "." || strings.HasPrefix(owner, m.Rel+"/")) {
					selectModule(m.Rel, "changed file in nested module "+owner+": "+file)
				}
			}
		}
		for _, m := range modules {
			if m.Rel != "." && strings.HasPrefix(m.Rel, file+"/") {
				selectModule(m.Rel, "changed path above the module: "+file)
			}
			// Every eligible dependency counts, whatever its order (review
			// round 5, N11).
			// A dependency that is the file's own owner reaches its dependents
			// through the transitive widening; any other one, discovered or not,
			// selects here (review round 6, N15).
			for _, dep := range DeclaredDependencyHits(file, meta.Modules[m.Rel].DependsOn) {
				if dep != owner {
					selectModule(m.Rel, "declared dependency "+dep+" changed: "+file)
					break
				}
			}
			if owner == "" && (m.Rel == "." || !meta.Modules[m.Rel].SelfContained) {
				selectModule(m.Rel, "root-level change outside any module: "+file)
			}
		}
	}
	// Policy widening: high- and critical-criticality modules always run. A
	// critical module ranks above a high one, as the review bands read it
	// (spec pose-validate-scope-runs-critical-modules).
	for _, m := range modules {
		level := strings.ToLower(strings.TrimSpace(meta.Modules[m.Rel].Criticality))
		if !meta.carry && (level == "high" || level == "critical") {
			if _, ok := sel.Selected[m.Rel]; !ok {
				sel.Selected[m.Rel] = "policy: criticality " + level + " always runs"
			}
		}
	}
	// In a carry, a module whose declared dependency can reach an
	// administrative record runs, and its dependents with it below: the base
	// validation's cleanliness leaves such records out, so a local edit of
	// one could have made the base pass with content no commit holds (batch
	// rounds 51 and 52, cost N1 and N2).
	for _, m := range modules {
		if _, ok := sel.Selected[m.Rel]; ok || !meta.carry {
			continue
		}
		for _, dep := range meta.Modules[m.Rel].DependsOn {
			if c.MayHoldRecord(dep) {
				sel.Selected[m.Rel] = "carry: depends on " + filepath.ToSlash(filepath.Clean(dep)) + ", which can hold an administrative record whose content at the base no commit proves"
				break
			}
		}
	}
	// Transitive dependents of selected modules (declared edges only).
	for changed := true; changed; {
		changed = false
		for _, m := range modules {
			if _, ok := sel.Selected[m.Rel]; ok {
				continue
			}
			for _, dep := range meta.Modules[m.Rel].DependsOn {
				if reason, ok := sel.Selected[filepath.ToSlash(filepath.Clean(dep))]; ok {
					sel.Selected[m.Rel] = "depends on selected module " + dep + " (" + firstScopeReason(reason) + ")"
					changed = true
					break
				}
			}
		}
	}
	return sel, nil
}

// firstScopeReason keeps chained dependency reasons short and readable.
func firstScopeReason(reason string) string {
	if i := strings.Index(reason, " ("); i > 0 {
		return reason[:i]
	}
	return reason
}

// scopeDiffError names why a scope diff failed. The diff runs first, so
// every revision it accepts (a tree, HEAD^-, a range) keeps its answer; only
// after a failure is each revision resolved, never Git's message read
// (review rounds 2 N13, 3 N17–N18, 4 N23–N24). A revision Git cannot find
// (rev-parse --verify --quiet exits 1 and says nothing) is "revision
// unknown?"; a rev-parse that fails otherwise (no repository, a broken
// config, dubious ownership) is reported with its own words; when every
// revision resolves, the diff's own failure is.
func (c Checkout) scopeDiffError(base, head, label string, diffErr error) error {
	for _, rev := range scopeRevisions(base, head) {
		cmd := c.Git("-C", c.Root, "rev-parse", "--verify", "--quiet", rev)
		english(cmd)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		err := c.Processes.Run(cmd)
		if err == nil {
			continue
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 && strings.TrimSpace(stderr.String()) == "" {
			return fmt.Errorf("git diff %s failed (revision unknown?): %s does not resolve", label, rev)
		}
		return fmt.Errorf("scope selection over %s: %v", label, c.GitError("git rev-parse "+rev, err, stderr.Bytes()))
	}
	return fmt.Errorf("scope selection over %s: %v", label, diffErr)
}

// scopeRevisions are the revisions a scope diff names: base and head, the
// ends of a range written A..B or A...B, and X for X^-.
func scopeRevisions(base, head string) []string {
	var revs []string
	for _, r := range []string{base, head} {
		if r == "" {
			continue
		}
		if k := strings.Index(r, "^-"); k > 0 {
			r = r[:k]
		}
		sep := ".."
		if strings.Contains(r, "...") {
			sep = "..."
		}
		for _, part := range strings.Split(r, sep) {
			if part == "" {
				part = "HEAD"
			}
			revs = append(revs, part)
		}
	}
	return revs
}

// RootPrefix is the root's path from the repository top, with a trailing
// slash, or "" at the top. Only the newline Git ends it with is removed, so a
// directory named with spaces keeps them; a failure fails the selection
// rather than misnaming every change (review round 3, N2).
func (c Checkout) RootPrefix() (string, error) {
	cmd := c.Git("-C", c.Root, "rev-parse", "--show-prefix")
	english(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := c.Processes.Output(cmd)
	if err != nil {
		return "", c.GitError("git rev-parse --show-prefix", err, stderr.Bytes())
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

// RootRelative names a top-relative path from the root: inside it
// without the prefix; outside it as the relative path from the root (../ as
// many times as the root is deep), a change outside every module of the
// root, which selects the root (review rounds 2 N1, 3 N3).
func RootRelative(prefix, name string) string {
	if prefix == "" {
		return name
	}
	if rest, ok := strings.CutPrefix(name, prefix); ok {
		return rest
	}
	rel, err := filepath.Rel(filepath.FromSlash(strings.TrimSuffix(prefix, "/")), filepath.FromSlash(name))
	if err != nil {
		return "../" + name
	}
	return filepath.ToSlash(rel)
}
