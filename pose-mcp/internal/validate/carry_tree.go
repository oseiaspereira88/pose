package validate

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/harne8/pose-mcp/internal/core"
)

// inspectCarry refuses a tree whose changes cannot be attributed to modules by
// path, and otherwise answers the selection from a base to head.
func (c Checkout) inspectCarry(resultsPath, head string, modules []Module) (ChangedScope, string) {
	if !c.Clean() {
		return nil, "the working copy differs from HEAD in material paths"
	}
	// Selection is lexical: a module reached through a symlink aliases another
	// path, so its inputs cannot be told apart (review round 4, N9).
	// Two modules sharing one physical directory (a case alias on a
	// case-insensitive filesystem) alias each other too (review round 5, N13).
	if reason := AliasedModule(modules, filepath.EvalSymlinks, os.Stat); reason != "" {
		return nil, reason
	}
	// Lexical selection cannot see through aliases. Rather than chase every
	// alias form (review rounds 4–7, N9, N13, N16–N18), a carry needs a
	// case-sensitive filesystem and no tracked symlink that links a module
	// (other than the c.Root) or a declared dependency with any other path.
	// Module metadata is an administrative record, outside the cleanliness
	// check, so the selection policy must be the pinned head's (review round
	// 16, N46): the working copy must match it, and the one snapshot read from
	// the pinned commit is what every later step uses (review round 17, N50).
	if differs, err := c.DiffersFrom(head, c.Metadata); err != nil || differs {
		return nil, "the working module metadata differs from HEAD's, so the selection policy is not the pinned one"
	}
	meta, err := c.MetadataAt(head)
	if err != nil {
		return nil, fmt.Sprintf("changed-scope selection failed: %v", err)
	}
	// Symlinks inside a submodule hide behind its gitlink (review round 8,
	// N20): scan each checked-out submodule at its recorded commit, and refuse
	// when a module or a dependency lies in one that cannot be scanned.
	if reason, err := c.submoduleAliases(head, modules, meta); err != nil {
		return nil, fmt.Sprintf("submodules cannot be read: %v", err)
	} else if reason != "" {
		return nil, reason
	}
	if link, err := c.aliasingSymlink(head, modules, meta); err != nil {
		return nil, fmt.Sprintf("tracked symlinks cannot be read: %v", err)
	} else if link != "" {
		return nil, fmt.Sprintf("the tree tracks symlink %s into or out of a module or a declared dependency, so changes cannot be attributed", link)
	}
	// A declared dependency outside the repository changes without any change
	// the selection can see (review round 10, N28).
	for rel, module := range meta.Modules {
		for _, dep := range module.DependsOn {
			clean := filepath.ToSlash(filepath.Clean(dep))
			if filepath.IsAbs(dep) || path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
				return nil, fmt.Sprintf("dependency %s of module %s lies outside the repository, so its changes cannot be seen", dep, rel)
			}
			// A path that is not already clean can traverse a symlink before
			// its ".." is applied (review round 11, N30).
			if filepath.ToSlash(dep) != clean {
				return nil, fmt.Sprintf("dependency %s of module %s is not a clean path, so its physical identity cannot be established", dep, rel)
			}
			// Non-ASCII names can alias under Unicode normalization (review
			// round 11, N32).
			if !asciiPath(clean) {
				return nil, fmt.Sprintf("dependency %s of module %s is not an ASCII path, so normalization aliases cannot be ruled out", dep, rel)
			}
			// Its physical identity, through any symlink tracked or ignored,
			// must be its spelling (review round 12, N33).
			if !physicallyLexical(c.Root, clean) {
				return nil, fmt.Sprintf("dependency %s of module %s resolves through a symlink, so its changes cannot be attributed", dep, rel)
			}
		}
	}
	for _, m := range modules {
		if !asciiPath(m.Rel) {
			return nil, fmt.Sprintf("module %s is not an ASCII path, so normalization aliases cannot be ruled out", m.Rel)
		}
	}
	if sub := c.MisplacedSubmodule(head); sub != "" {
		return nil, fmt.Sprintf("submodule %s is not checked out at its recorded commit", sub)
	}
	// Index flags that hide tracked edits from status (review round 11, N31).
	if hidden, err := c.hiddenIndexEntries(head); err != nil {
		return nil, fmt.Sprintf("the index cannot be read: %v", err)
	} else if hidden != "" {
		return nil, fmt.Sprintf("%s is marked assume-unchanged or skip-worktree, so the working copy cannot be compared", hidden)
	}
	if FoldsCase(c.Root, os.Stat) {
		return nil, "the filesystem is case-insensitive, so changes cannot be attributed to modules"
	}
	// A case-folded directory inside a case-sensitive filesystem is an alias
	// too (review round 8, N22).
	for _, dir := range CarryRelevantDirs(c.Root, modules, meta) {
		if FoldedDirectory(dir, os.ReadDir, os.Lstat) {
			return nil, fmt.Sprintf("directory %s folds case, so changes cannot be attributed to modules", dir)
		}
	}
	return func(base string) (map[string]string, int, error) {
		meta.carry = true
		selection, err := c.ChangedScopeWith(base, head, modules, meta, withoutDeclared(c.CarryExclusions(base, head, resultsPath), modules, meta)...)
		return selection.Selected, len(selection.Changed), err
	}, ""
}

// withoutDeclaredkeeps out of the exclusions every path a
// module declares it depends on: an administrative record a module's checks
// read is a change for it, even when the carry treats such records as noise
// otherwise (batch round 50, cost N2).
func withoutDeclared(exclude []string, modules []Module, meta ModuleMetadata) []string {
	return WithoutDeclaredDependencies(exclude, modules, func(slug string) []string { return meta.Modules[slug].DependsOn })
}

// CarryExclusions are the changed paths that are not changes for the carry
// selection (R3): the canonical result itself and the derived administrative
// records of the engine's closed list (the same classes material bindings
// ignore) that are still regular files, or gone, at HEAD. A symlink,
// submodule or directory in a class stays a change.
func (c Checkout) CarryExclusions(base, head, resultsPath string) []string {
	exclude := []string{resultsPath}
	// Named from the c.Root, as the selection names its changes, so an
	// exclusion matches below the repository top too (spec
	// pose-residuals-after-2026-11-28 R1).
	out, err := c.Processes.Output(c.Git("-C", c.Root, "-c", "diff.ignoreSubmodules=none", "diff", "--relative", "--ignore-submodules=none", "--name-only", "-z", "--no-renames", base, head, "--"))
	if err != nil {
		return exclude
	}
	for _, file := range strings.Split(string(out), "\x00") {
		file = filepath.ToSlash(file)
		if c.specBodyEdit(base, head, file) {
			exclude = append(exclude, file)
			continue
		}
		if file == "" || !c.Administrative(file) {
			continue
		}
		entry, err := c.Processes.Output(c.Git("-C", c.Root, "ls-tree", "-z", head, "--", file))
		if err != nil {
			continue
		}
		fields := strings.Fields(string(entry))
		if len(fields) == 0 || fields[0] == "100644" || fields[0] == "100755" {
			exclude = append(exclude, file)
		}
	}
	return exclude
}

// Only ordinary edits to an existing spec body qualify. Keep changes to
// identity, file type, executable bits and declared dependencies material.
func (c Checkout) specBodyEdit(base, head, file string) bool {
	rel, ok := strings.CutPrefix(file, c.Specs+"/")
	if !ok {
		return false
	}
	if strings.HasSuffix(rel, "/spec.md") {
		rel = strings.TrimSuffix(rel, "/spec.md")
	} else if strings.HasSuffix(rel, ".md") {
		rel = strings.TrimSuffix(rel, ".md")
	} else {
		return false
	}
	if core.ValidateSlug(rel) != nil {
		return false
	}
	var header string
	for _, rev := range []string{base, head} {
		entry, err := c.Bounded(4096, "--literal-pathspecs", "ls-tree", "-z", rev, "--", file)
		if err != nil || !bytes.HasPrefix(entry, []byte("100644 blob ")) {
			return false
		}
		raw, err := c.Bounded(1<<20, "show", rev+":./"+file)
		if err != nil || bytes.IndexByte(raw, 0) >= 0 || !bytes.HasPrefix(raw, []byte("---\n")) {
			return false
		}
		prefix, _, ok := strings.Cut(string(raw), "\n---\n")
		if !ok || !strings.Contains(prefix, "\nslug: ") || header != "" && prefix != header {
			return false
		}
		header = prefix
	}
	return true
}

// aliasingSymlink returns a tracked symlink that could hide a change from the
// lexical selection: one whose path or target lies in a module other than the
// root, or intersects a declared dependency, or whose target leaves the
// repository. Symlinks between paths no module owns are harmless: a change on
// either side already selects the root module and every module that is not
// self-contained.
func (c Checkout) aliasingSymlink(head string, modules []Module, meta ModuleMetadata) (string, error) {
	return c.aliasingSymlinkIn(c.Root, head, "", modules, meta)
}

// aliasingSymlinkIn scans the tree of the repository at repo, at commit, whose
// paths sit under prefix in the project.
func (c Checkout) aliasingSymlinkIn(repo, commit, prefix string, modules []Module, meta ModuleMetadata) (string, error) {
	out, err := c.Processes.Output(c.Git("-C", repo, "ls-tree", "-r", "-z", commit))
	if err != nil {
		return "", err
	}
	var deps []string
	for _, module := range meta.Modules {
		for _, dep := range module.DependsOn {
			deps = append(deps, filepath.ToSlash(filepath.Clean(dep)))
		}
	}
	touches := func(p string) bool {
		for _, m := range modules {
			if m.Rel != "." && (p == m.Rel || strings.HasPrefix(p, m.Rel+"/") || strings.HasPrefix(m.Rel, p+"/")) {
				return true
			}
		}
		for _, dep := range deps {
			if dep == "." || p == dep || strings.HasPrefix(p, dep+"/") || strings.HasPrefix(dep, p+"/") {
				return true
			}
		}
		return false
	}
	for _, entry := range strings.Split(string(out), "\x00") {
		if !strings.HasPrefix(entry, "120000 ") {
			continue
		}
		tab := strings.IndexByte(entry, '\t')
		if tab < 0 {
			return "", fmt.Errorf("unexpected tree entry %q", entry)
		}
		fields := strings.Fields(entry[:tab])
		if len(fields) != 3 {
			return "", fmt.Errorf("unexpected tree entry %q", entry)
		}
		link := path.Join(prefix, entry[tab+1:])
		blob, err := c.Processes.Output(c.Git("-C", repo, "cat-file", "blob", fields[2]))
		if err != nil {
			return "", err
		}
		target := string(blob)
		resolved := path.Clean(path.Join(path.Dir(link), target))
		if path.IsAbs(target) || resolved == ".." || strings.HasPrefix(resolved, "../") || touches(link) || touches(resolved) {
			return link, nil
		}
	}
	return "", nil
}

// submoduleAliases names a submodule that could hide an alias: one that is
// not checked out at its recorded commit, or that itself has gitlinks, or
// whose tree tracks an aliasing symlink.
func (c Checkout) submoduleAliases(head string, modules []Module, meta ModuleMetadata) (string, error) {
	links, err := c.Gitlinks(c.Root, head)
	if err != nil {
		return "", err
	}
	// Every gitlink is scanned, not only those holding a module or a
	// dependency: one inside a module aliases its paths too (review round 9,
	// N24).
	for sub, commit := range links {
		repo := filepath.Join(c.Root, filepath.FromSlash(sub))
		if err := c.Processes.Run(c.Git("-C", repo, "cat-file", "-e", commit+"^{commit}")); err != nil {
			return fmt.Sprintf("submodule %s is not checked out at its recorded commit, so aliases in it cannot be ruled out", sub), nil
		}
		nested, err := c.Gitlinks(repo, commit)
		if err != nil {
			return "", err
		}
		if len(nested) > 0 {
			return fmt.Sprintf("submodule %s has nested submodules, so aliases in it cannot be ruled out", sub), nil
		}
		link, err := c.aliasingSymlinkIn(repo, commit, sub, modules, meta)
		if err != nil {
			return "", err
		}
		if link != "" {
			return fmt.Sprintf("the tree tracks symlink %s into or out of a module or a declared dependency, so changes cannot be attributed", link), nil
		}
	}
	return "", nil
}

// CarryRelevantDirs are the directories whose case behaviour decides whether
// lexical selection is sound: every existing directory on the path from the
// root to each module and to each declared dependency, ancestors included,
// since any of them can fold a lookup (review round 9, N26).
func CarryRelevantDirs(root string, modules []Module, meta ModuleMetadata) []string {
	seen := map[string]bool{}
	dirs := []string{}
	add := func(p string) {
		root := filepath.Clean(root)
		for p = filepath.Clean(p); ; p = filepath.Dir(p) {
			if p != root && !strings.HasPrefix(p, root+string(filepath.Separator)) {
				return
			}
			if info, err := os.Stat(p); err == nil && info.IsDir() && !seen[p] {
				seen[p] = true
				dirs = append(dirs, p)
			}
			if p == root {
				return
			}
		}
	}
	for _, m := range modules {
		add(m.Abs)
	}
	for _, module := range meta.Modules {
		for _, dep := range module.DependsOn {
			add(filepath.Join(root, filepath.FromSlash(filepath.ToSlash(filepath.Clean(dep)))))
		}
	}
	sort.Strings(dirs)
	return dirs
}

// FoldsCase reports whether root's filesystem folds case: the
// upper-case spelling of its .git entry names the same file.
func FoldsCase(root string, stat func(string) (os.FileInfo, error)) bool {
	lower, err := stat(filepath.Join(root, ".git"))
	if err != nil {
		return true
	}
	upper, err := stat(filepath.Join(root, ".GIT"))
	return err == nil && os.SameFile(lower, upper)
}

// FoldedDirectory reports whether dir looks names up without case: an
// entry spelled with its letters' case swapped names the same file.
func FoldedDirectory(dir string, readDir func(string) ([]os.DirEntry, error), stat func(string) (os.FileInfo, error)) bool {
	// An unreadable directory cannot be shown not to fold. Entries are probed
	// without following links, and an unusable one is skipped, not taken as
	// proof (review round 10, N27).
	entries, err := readDir(dir)
	if err != nil {
		return true
	}
	// Only ASCII letters swap case without Unicode folding subtleties, such
	// as dotless i (review round 12, N35); a directory with no such entry
	// cannot be shown not to fold.
	for _, entry := range entries {
		name := entry.Name()
		if !asciiPath(name) || !strings.ContainsAny(name, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") {
			continue
		}
		swapped := swapCase(name)
		original, err := stat(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		// The first usable entry decides: its swapped spelling names the same
		// file only where lookups fold case.
		other, err := stat(filepath.Join(dir, swapped))
		return err == nil && os.SameFile(original, other)
	}
	return true
}

func swapCase(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsUpper(r):
			return unicode.ToLower(r)
		case unicode.IsLower(r):
			return unicode.ToUpper(r)
		}
		return r
	}, s)
}

// asciiPath reports whether p is plain ASCII.
func asciiPath(p string) bool {
	for i := 0; i < len(p); i++ {
		if p[i] >= 0x80 {
			return false
		}
	}
	return true
}

// physicallyLexical reports whether rel, and every existing ancestor of it,
// resolves to its own spelling: no symlink, tracked or not, on the way.
func physicallyLexical(root, rel string) bool {
	root = filepath.Clean(root)
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	p := filepath.Join(root, filepath.FromSlash(rel))
	for ; p != root && strings.HasPrefix(p, root+string(filepath.Separator)); p = filepath.Dir(p) {
		if _, err := os.Lstat(p); err != nil {
			continue
		}
		resolved, err := filepath.EvalSymlinks(p)
		if err != nil {
			return false
		}
		want := filepath.Join(resolvedRoot, strings.TrimPrefix(p, root+string(filepath.Separator)))
		if filepath.Clean(resolved) != filepath.Clean(want) {
			return false
		}
	}
	return true
}
