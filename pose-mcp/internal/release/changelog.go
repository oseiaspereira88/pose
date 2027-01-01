package release

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// ChangelogPolicy is `.pose/policy/changelog.json`
// (spec pose-changelog-and-dor-policy-types).
//
// `categories` shipped in that file from the start and nothing read it. The set
// of valid fragment categories was written out three times instead — in the
// fragment loader, in `pose check`, and implicitly in the notes renderer's
// order — so the file promised a setting it did not have and the three copies
// could disagree.
type ChangelogPolicy struct {
	SchemaVersion int      `json:"schema_version"`
	AdoptedAt     string   `json:"adopted_at"`
	Categories    []string `json:"categories,omitempty"`
}

// DefaultChangelogCategories is what applies when the policy is absent or
// declares none. It is also what the shipped policy contains, so an instance
// that never touches the file behaves exactly as before.
func DefaultChangelogCategories() []string {
	return []string{"added", "changed", "fixed", "removed", "deprecated", "security"}
}

// changelogRenderOrder is presentation, not configuration: the categories a
// reader most needs to see come first, which is not the order anyone would
// write them in a list. A category the policy adds is rendered after these,
// sorted, rather than dropped.
var changelogRenderOrder = []string{"security", "removed", "deprecated", "added", "changed", "fixed"}

var changelogLabels = map[string]string{
	"security": "Security", "removed": "Removed", "deprecated": "Deprecated",
	"added": "Added", "changed": "Changed", "fixed": "Fixed",
}

// ValidCategories reports the set a fragment may declare.
func (p ChangelogPolicy) ValidCategories() map[string]bool {
	valid := map[string]bool{}
	for _, category := range p.Categories {
		if category = strings.TrimSpace(category); category != "" {
			valid[category] = true
		}
	}
	if len(valid) == 0 {
		for _, category := range DefaultChangelogCategories() {
			valid[category] = true
		}
	}
	return valid
}

// CategoryList renders the accepted categories the way an error message needs
// them, in the order the policy declares.
func (p ChangelogPolicy) CategoryList() string {
	accepted := []string{}
	for _, category := range p.Categories {
		if category = strings.TrimSpace(category); category != "" {
			accepted = append(accepted, category)
		}
	}
	if len(accepted) == 0 {
		accepted = DefaultChangelogCategories()
	}
	return strings.Join(accepted, "|")
}

// RenderOrder returns the categories in the order the notes present them: the
// known ones first, then anything the policy adds, sorted so the output is
// stable.
func (p ChangelogPolicy) RenderOrder() []string {
	valid := p.ValidCategories()
	order := []string{}
	for _, category := range changelogRenderOrder {
		if valid[category] {
			order = append(order, category)
			delete(valid, category)
		}
	}
	extra := make([]string, 0, len(valid))
	for category := range valid {
		extra = append(extra, category)
	}
	sort.Strings(extra)
	return append(order, extra...)
}

// CategoryLabel is the heading for a category. One the policy adds gets its own
// name capitalised rather than being rendered under someone else's heading.
func CategoryLabel(category string) string {
	if label, ok := changelogLabels[category]; ok {
		return label
	}
	if category == "" {
		return ""
	}
	return strings.ToUpper(category[:1]) + category[1:]
}

// ChangelogFragment is one unreleased news fragment
// (pose-release-changelog): the user-facing record a spec earns at closeout,
// consolidated per release at cut time (conductor-release-cut).
type ChangelogFragment struct {
	Spec     string `json:"spec"`
	Category string `json:"category"`
	Breaking bool   `json:"breaking"`
	Refs     string `json:"refs,omitempty"`
	Body     string `json:"body"`
	Path     string `json:"path"`
}

// Changelog is the aggregate view: pending fragments plus consolidated
// release files (.pose/changelogs/<version>.md).
type Changelog struct {
	Unreleased []ChangelogFragment `json:"unreleased"`
	Releases   []string            `json:"releases"`
	// Version content when a specific version was requested.
	Version     string `json:"version,omitempty"`
	VersionBody string `json:"version_body,omitempty"`
}

func StripHTMLComments(s string) string {
	for {
		start := strings.Index(s, "<!--")
		if start < 0 {
			return s
		}
		end := strings.Index(s[start:], "-->")
		if end < 0 {
			return s[:start]
		}
		s = s[:start] + s[start+end+3:]
	}
}
func ReadFragment(fm map[string]string, body, path string) ChangelogFragment {
	return ChangelogFragment{
		Spec:     fm["spec"],
		Category: fm["category"],
		Breaking: fm["breaking"] == "true",
		Refs:     fm["refs"],
		Body:     strings.TrimSpace(StripHTMLComments(body)),
		Path:     path,
	}
}

// ChangelogCategoryOf maps a spec's task_type to the fragment category the
// policy accepts: a feature is added, a fix fixed, anything else changed.
func ChangelogCategoryOf(taskType string, valid map[string]bool) string {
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

func WriteFragment(slug, taskType string, raw []byte, valid map[string]bool) []byte {
	entry := slug
	if raw != nil {
		if m := specTitleLine.FindSubmatch(raw); m != nil && strings.TrimSpace(string(m[1])) != "" {
			entry = strings.TrimSpace(string(m[1]))
		}
	}
	category := ChangelogCategoryOf(taskType, valid)
	return []byte("---\nspec: " + slug + "\ncategory: " + category + "\nbreaking: false\n---\n" + entry + "\n")
}

// ParseChangelogPolicy decodes a changelog policy and holds it to its contract.
func ParseChangelogPolicy(raw []byte) (ChangelogPolicy, error) {
	policy := ChangelogPolicy{SchemaVersion: 1}
	if err := json.Unmarshal(raw, &policy); err != nil {
		return policy, fmt.Errorf("invalid changelog policy: %w", err)
	}
	if policy.SchemaVersion != 1 {
		return policy, fmt.Errorf("the changelog policy schema_version %d is not supported by this engine", policy.SchemaVersion)
	}
	if len(policy.Categories) == 0 {
		policy.Categories = DefaultChangelogCategories()
	}
	return policy, nil
}
