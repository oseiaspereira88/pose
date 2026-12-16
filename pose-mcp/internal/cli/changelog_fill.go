package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	pose "github.com/harne8/pose-mcp/internal/pose"
)

// errChangelogPolicyMissing is an instance with no changelog policy: no spec
// owes a fragment there.
var errChangelogPolicyMissing = errors.New("no changelog policy")

// owingSpec is a done spec that owes a changelog fragment.
type owingSpec struct {
	slug, path string
}

// specsOwingAFragment lists the done specs, completed on or after the
// policy's adoption and not marked `changelog: none`, that no fragment and
// no released changelog covers: the rule `pose check` warns on, which the
// close and `pose changelog-fill` satisfy (spec
// pose-check-warnings-are-real R1). covered is the coverage the caller read;
// nil reads it.
func specsOwingAFragment(files pose.Files, root string, covered map[string]bool) ([]owingSpec, error) {
	raw, err := files.ReadFile(pose.InstancePath(root, "policy/changelog.json"))
	if err != nil {
		return nil, errChangelogPolicyMissing
	}
	var policy struct {
		AdoptedAt string `json:"adopted_at"`
	}
	if err := json.Unmarshal(raw, &policy); err != nil {
		return nil, fmt.Errorf("the changelog policy is invalid: %w", err)
	}
	// An empty date is a decision, not a malformed file: the contract is not
	// adopted, and no spec is held to it. `pose install` and `pose update`
	// stamp the day this instance received the policy, so this is reached
	// only where someone deliberately cleared it (spec
	// pose-changelog-adoption-is-the-instances).
	if strings.TrimSpace(policy.AdoptedAt) == "" {
		return nil, nil
	}
	if covered == nil {
		covered = changelogCoverage(files, root)
	}
	out := []owingSpec{}
	for _, path := range findSpecFilesIn(files, root) {
		fields := simpleFrontmatterIn(files, path)
		slug := fields["slug"]
		if slug == "" {
			slug = filepath.Base(filepath.Dir(path))
		}
		if fields["status"] == "done" && fields["changelog"] != "none" && fields["completed_at"] >= policy.AdoptedAt && !covered[slug] {
			out = append(out, owingSpec{slug: slug, path: path})
		}
	}
	return out, nil
}

// changelogCoverage is the set of specs a pending fragment names, by its
// spec field or its file name, or a released changelog mentions.
func changelogCoverage(files pose.Files, root string) map[string]bool {
	covered := map[string]bool{}
	pending, _ := pose.GlobIn(files, pose.InstancePath(root, "changelogs/unreleased/*.md"))
	for _, path := range pending {
		if strings.EqualFold(filepath.Base(path), "README.md") {
			continue
		}
		slug := strings.TrimSuffix(filepath.Base(path), ".md")
		if spec := simpleFrontmatterIn(files, path)["spec"]; spec != "" {
			slug = spec
		}
		covered[slug] = true
	}
	released, _ := pose.GlobIn(files, pose.InstancePath(root, "changelogs/*.md"))
	if len(released) == 0 {
		return covered
	}
	texts := make([]string, 0, len(released))
	for _, path := range released {
		if raw, err := files.ReadFile(path); err == nil {
			texts = append(texts, string(raw))
		}
	}
	for _, path := range findSpecFilesIn(files, root) {
		slug := simpleFrontmatterIn(files, path)["slug"]
		if slug == "" {
			slug = filepath.Base(filepath.Dir(path))
		}
		for _, text := range texts {
			if strings.Contains(text, slug) {
				covered[slug] = true
				break
			}
		}
	}
	return covered
}

// changelogCategoryOf maps a spec's task_type to the fragment category the
// policy accepts: a feature is added, a fix fixed, anything else changed.
func changelogCategoryOf(taskType string, valid map[string]bool) string {
	category := "changed"
	switch taskType {
	case "feature":
		category = "added"
	case "bugfix", "fix":
		category = "fixed"
	case "security":
		category = "security"
	}
	if !valid[category] {
		for _, fallback := range []string{"changed", "added", "fixed"} {
			if valid[fallback] {
				return fallback
			}
		}
	}
	return category
}

var specTitleLine = regexp.MustCompile(`(?m)^# Spec:\s*(.+?)\s*$`)

// changelogFragmentOf is the fragment a closed spec gets: its category from
// the task type and, as the entry, the spec's title, which names the change
// in one line; the slug when the spec has no title.
func changelogFragmentOf(files pose.Files, root, slug, specPath string) []byte {
	fields := simpleFrontmatterIn(files, specPath)
	entry := slug
	if raw, err := files.ReadFile(specPath); err == nil {
		if m := specTitleLine.FindSubmatch(raw); m != nil && strings.TrimSpace(string(m[1])) != "" {
			entry = strings.TrimSpace(string(m[1]))
		}
	}
	category := changelogCategoryOf(fields["task_type"], pose.LoadChangelogPolicyIn(files, root).ValidCategories())
	return []byte("---\nspec: " + slug + "\ncategory: " + category + "\nbreaking: false\n---\n" + entry + "\n")
}

// writeOwedFragment writes the fragment a spec owes at
// changelogs/unreleased/<slug>.md, never over an existing file, and returns
// its path relative to root.
func writeOwedFragment(files pose.Files, root string, spec owingSpec) (string, error) {
	path := filepath.Join(pose.InstancePath(root, "changelogs/unreleased"), spec.slug+".md")
	if _, err := files.Stat(path); err == nil {
		return "", fmt.Errorf("%s exists and does not name spec %s; fix its spec field or move it", path, spec.slug)
	}
	if err := files.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := files.WriteFile(path, changelogFragmentOf(files, root, spec.slug, spec.path), 0o644); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

// writeClosedSpecFragment gives a spec the close just transitioned the
// fragment it owes, if it owes one; a fragment written before the close is
// kept (spec pose-check-warnings-are-real R1).
func writeClosedSpecFragment(root, slug string) (string, error) {
	files := pose.NativeFiles()
	owing, err := specsOwingAFragment(files, root, nil)
	if err != nil {
		if errors.Is(err, errChangelogPolicyMissing) {
			return "", nil
		}
		return "", err
	}
	for _, spec := range owing {
		if spec.slug == slug {
			return writeOwedFragment(files, root, spec)
		}
	}
	return "", nil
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
	files := pose.NativeFiles()
	owing, err := specsOwingAFragment(files, root, nil)
	if errors.Is(err, errChangelogPolicyMissing) {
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
			r.ContractLine("changelog_fill.would_write=" + spec.slug)
			continue
		}
		rel, err := writeOwedFragment(files, root, spec)
		if err != nil {
			r.Failure("pose changelog-fill: " + err.Error())
			return 1
		}
		r.ContractLine("changelog_fill.wrote=" + rel)
	}
	if !apply && len(owing) > 0 {
		r.ContractLine("changelog_fill.next=pose changelog-fill --apply")
	}
	return 0
}
