package release

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

// ErrNoChangelogPolicy is an instance with no changelog policy: no spec owes a
// fragment there.
var ErrNoChangelogPolicy = errors.New("no changelog policy")

// FragmentFiles are the effects the ledger of pending fragments needs.
type FragmentFiles interface {
	ReadFile(string) ([]byte, error)
	Stat(string) (fs.FileInfo, error)
	MkdirAll(string, fs.FileMode) error
	WriteFile(string, []byte, fs.FileMode) error
}

// Fragments is the ledger of changelog fragments and of the specs that owe one.
type Fragments struct {
	Files FragmentFiles
	// Dir holds the released changelogs, and the pending fragments under it.
	Dir, Policy string
	Glob        func(pattern string) []string
	Specs       func() []string
	Frontmatter func(text string) map[string]string
	// Body is a fragment's text without frontmatter and comments.
	Body       func(text string) string
	Categories func() map[string]bool
}

// OwingSpec is a done spec that owes a changelog fragment.
type OwingSpec struct{ Slug, Path string }

// FragmentReport is what a pending fragment declares and what is wrong with it.
type FragmentReport struct {
	Name, Spec                 string
	InvalidCategory, EmptyBody bool
}

func (f Fragments) fields(path string) (string, map[string]string) {
	raw, err := f.Files.ReadFile(path)
	if err != nil {
		return "", map[string]string{}
	}
	return string(raw), f.Frontmatter(string(raw))
}

// Pending reports the pending fragments by name. A fragment names its spec in
// the spec field or, without one, by its file name.
func (f Fragments) Pending() []FragmentReport {
	valid := f.Categories()
	var out []FragmentReport
	for _, path := range f.Glob(filepath.Join(f.Dir, "unreleased", "*.md")) {
		if strings.EqualFold(filepath.Base(path), "README.md") {
			continue
		}
		text, fields := f.fields(path)
		report := FragmentReport{
			Name: filepath.Base(path), Spec: fields["spec"],
			InvalidCategory: !valid[fields["category"]], EmptyBody: strings.TrimSpace(f.Body(text)) == "",
		}
		if report.Spec == "" {
			report.Spec = strings.TrimSuffix(report.Name, ".md")
		}
		out = append(out, report)
	}
	return out
}

// Owing lists the done specs, completed on or after the policy's adoption and
// not marked `changelog: none`, that no fragment and no released changelog
// covers: the rule `pose check` warns on, which the close and `pose
// changelog-fill` satisfy (spec pose-check-warnings-are-real R1).
func (f Fragments) Owing() ([]OwingSpec, error) {
	raw, err := f.Files.ReadFile(f.Policy)
	if err != nil {
		return nil, ErrNoChangelogPolicy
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
	pending := map[string]bool{}
	for _, fragment := range f.Pending() {
		pending[fragment.Spec] = true
	}
	var released []string
	for _, path := range f.Glob(filepath.Join(f.Dir, "*.md")) {
		if raw, err := f.Files.ReadFile(path); err == nil {
			released = append(released, string(raw))
		}
	}
	out := []OwingSpec{}
	for _, path := range f.Specs() {
		_, fields := f.fields(path)
		slug := fields["slug"]
		if slug == "" {
			slug = filepath.Base(filepath.Dir(path))
		}
		if fields["status"] != "done" || fields["changelog"] == "none" || fields["completed_at"] < policy.AdoptedAt || pending[slug] || mentioned(released, slug) {
			continue
		}
		out = append(out, OwingSpec{Slug: slug, Path: path})
	}
	return out, nil
}

func mentioned(texts []string, slug string) bool {
	for _, text := range texts {
		if strings.Contains(text, slug) {
			return true
		}
	}
	return false
}

// Write writes the fragment a spec owes, never over an existing file, and
// returns its path. Its category comes from the task type and its entry from
// the spec's title, which names the change in one line; the slug when the spec
// has no title.
func (f Fragments) Write(spec OwingSpec) (string, error) {
	path := filepath.Join(f.Dir, "unreleased", spec.Slug+".md")
	if _, err := f.Files.Stat(path); err == nil {
		return "", fmt.Errorf("%s exists and does not name spec %s; fix its spec field or move it", path, spec.Slug)
	}
	if err := f.Files.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	text, fields := f.fields(spec.Path)
	if err := f.Files.WriteFile(path, WriteFragment(spec.Slug, fields["task_type"], []byte(text), f.Categories()), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// WriteClosed gives a spec the close just transitioned the fragment it owes,
// if it owes one; a fragment written before the close is kept (spec
// pose-check-warnings-are-real R1).
func (f Fragments) WriteClosed(slug string) (string, error) {
	owing, err := f.Owing()
	if errors.Is(err, ErrNoChangelogPolicy) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	for _, spec := range owing {
		if spec.Slug == slug {
			return f.Write(spec)
		}
	}
	return "", nil
}
