package pose

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Spec pose-review-batch-groups-fit-the-workers R1: the setting bounds the
// groups of pose review groups and of accumulation; without it the bound is
// six.
func TestTheGroupSizeFollowsTheSetting(t *testing.T) {
	specs := []Spec{}
	claims := []ArtifactClaim{}
	ordered := []string{}
	for i := 0; i < 7; i++ {
		slug := fmt.Sprintf("s%d", i)
		specs = append(specs, Spec{Slug: slug, Status: "in-progress"})
		claims = append(claims, ArtifactClaim{Spec: slug, Path: "shared.go"}, ArtifactClaim{Spec: slug, Path: "own" + slug + ".go"})
		ordered = append(ordered, slug)
	}
	specs = append(specs, Spec{Slug: "other", Status: "in-progress"}, Spec{Slug: "another", Status: "in-progress"})
	claims = append(claims, ArtifactClaim{Spec: "other", Path: "o.go"}, ArtifactClaim{Spec: "another", Path: "a.go"})
	root := t.TempDir()
	if got := ReviewBatchGroupMaxMembers(root); got != ReviewGroupMaxMembers {
		t.Fatalf("default bound %d", got)
	}
	if err := os.MkdirAll(filepath.Dir(SettingsPath(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := UpdateProjectSettings(root, func(s ProjectSettings) ProjectSettings {
		if s.Values == nil {
			s.Values = map[string]json.RawMessage{}
		}
		s.Values[SettingReviewBatchGroupMaxMembers] = json.RawMessage(`3`)
		return s
	}); err != nil {
		t.Fatal(err)
	}
	limit := ReviewBatchGroupMaxMembers(root)
	if limit != 3 {
		t.Fatalf("the setting resolved to %d", limit)
	}
	groups, _ := ProposeReviewGroupsOf(limit, specs, claims, "g")
	for _, g := range groups {
		if len(g.Members) > 3 {
			t.Fatalf("R1: a proposed group of %d exceeds the setting: %v", len(g.Members), g.Members)
		}
	}
	for _, g := range accumulationGroups(ordered, 10, limit) {
		if len(g) > 3 {
			t.Fatalf("R1: an accumulation group of %d exceeds the setting", len(g))
		}
	}
}
