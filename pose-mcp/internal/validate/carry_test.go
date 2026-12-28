package validate

import (
	"slices"
	"testing"
)

func TestCarryDeclaredBoundaries(t *testing.T) {
	exclude := []string{"docs", "cfg/sub", "cfg-other", "nested"}
	got := WithoutDeclaredDependencies(exclude, []Module{{Rel: "a"}, {Rel: "b"}}, func(m string) []string {
		if m == "a" {
			return []string{"cfg"}
		}
		return []string{"nested/child"}
	})
	if !slices.Equal(got, []string{"docs", "cfg-other"}) || exclude[1] != "cfg/sub" {
		t.Fatal(got, exclude)
	}
}
