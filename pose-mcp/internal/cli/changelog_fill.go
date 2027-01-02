package cli

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"

	pose "github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/release"
)

// changelogFragments composes the fragment ledger of root over an operation's
// files.
func changelogFragments(files pose.Files, root string) release.Fragments {
	return release.Fragments{
		Files: files, Dir: pose.InstancePath(root, "changelogs"), Policy: pose.InstancePath(root, "policy/changelog.json"),
		Glob:        func(pattern string) []string { paths, _ := pose.GlobIn(files, pattern); return paths },
		Specs:       func() []string { return findSpecFilesIn(files, root) },
		Frontmatter: frontmatterFromText,
		Body:        func(text string) string { return stripHTMLComments(frontmatterBodyOf(text)) },
		Categories:  func() map[string]bool { return pose.LoadChangelogPolicyIn(files, root).ValidCategories() },
	}
}

// cmdChangelogFill lists the done specs that owe a fragment and, with
// --apply, writes each one (spec pose-check-warnings-are-real R2).
func cmdChangelogFill(root string, args []string, stdout, stderr io.Writer) int {
	apply := false
	for _, arg := range args {
		switch arg {
		case "--apply":
			apply = true
		default:
			return usageError(stderr, "Usage: pose changelog-fill [--apply]")
		}
	}
	r := render(stdout, stderr)
	fragments := changelogFragments(pose.NativeFiles(), root)
	owing, err := fragments.Owing()
	if errors.Is(err, release.ErrNoChangelogPolicy) {
		r.ContractLine("changelog_fill.owing=0 (no changelog policy)")
		return 0
	}
	if err != nil {
		r.Failure("pose changelog-fill: " + err.Error())
		return 1
	}
	r.ContractLine(fmt.Sprintf("changelog_fill.owing=%d", len(owing)))
	for _, spec := range owing {
		if !apply {
			r.ContractLine("changelog_fill.would_write=" + spec.Slug)
			continue
		}
		path, err := fragments.Write(spec)
		if err != nil {
			r.Failure("pose changelog-fill: " + err.Error())
			return 1
		}
		if rel, err := filepath.Rel(root, path); err == nil {
			path = rel
		}
		r.ContractLine("changelog_fill.wrote=" + filepath.ToSlash(path))
	}
	if !apply && len(owing) > 0 {
		r.ContractLine("changelog_fill.next=pose changelog-fill --apply")
	}
	return 0
}
