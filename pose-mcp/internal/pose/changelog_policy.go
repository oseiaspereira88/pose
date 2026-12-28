package pose

import (
	relcap "github.com/harne8/pose-mcp/internal/release"

	"encoding/json"
)

type ChangelogPolicy = relcap.ChangelogPolicy

func DefaultChangelogCategories() []string { return relcap.DefaultChangelogCategories() }

// LoadChangelogPolicy reads the policy, falling back to the defaults. A missing
// or unreadable file is not an error here: every caller wants the categories,
// and the gate that requires the file to exist is `pose check`.
func LoadChangelogPolicyIn(files Files, root string) ChangelogPolicy {
	policy := ChangelogPolicy{SchemaVersion: 1}
	raw, err := files.ReadFile(InstancePath(root, "policy/changelog.json"))
	if err == nil {
		_ = json.Unmarshal(raw, &policy)
	}
	if len(policy.Categories) == 0 {
		policy.Categories = DefaultChangelogCategories()
	}
	return policy
}

// LoadChangelogPolicy reads and writes the filesystem directly; LoadChangelogPolicyIn takes the
// operation's files.
func LoadChangelogPolicy(root string) ChangelogPolicy {
	return LoadChangelogPolicyIn(NativeFiles(), root)
}

func CategoryLabel(category string) string { return relcap.CategoryLabel(category) }
