package federation

import (
	"errors"
	"testing"
)

func TestRevisionScope(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		id, path string
		want     bool
	}{
		{"local", "", true}, {"remote", "main", true}, {"remote", "main/child", true}, {"remote", "main-other", false}, {"remote", "unavailable", false}, {"remote", "broken", true},
	} {
		d := FederatedDependency{SourceDigest: "digest", SourceRevision: "revision"}
		d.Identity.Project = tc.id
		var report FederatedRoadmapAcceptanceReport
		report.Manifest.Dependencies = []FederatedDependency{d}
		got := RequiresPrimaryRevision(map[string]FederatedRoadmapAcceptanceReport{"plan": report}, "local", "main", func() bool {
			if tc.id == "local" {
				t.Fatal("local source consulted git")
			}
			return true
		}, func(id string) (string, error) {
			if tc.path == "unavailable" {
				return "", errors.New("unavailable")
			}
			return tc.path, nil
		}, func(path string) (string, error) {
			if path == "broken" {
				return "", errors.New("cannot resolve")
			}
			return path, nil
		})
		if got != tc.want {
			t.Fatal(tc, got)
		}
	}
}
