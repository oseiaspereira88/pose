package specs

import (
	"regexp"
	"strings"
)

var specFileDatePrefixRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-`)

// SlugFromPath is the slug a spec path names: the folder of a folder-layout
// spec, the file name without its date prefix for a flat one. It is a best effort used
// to attribute a loss to a scope when the header cannot be read; the frontmatter slug,
// when readable, wins.
func SlugFromPath(path string) string {
	parts := strings.Split(strings.ReplaceAll(path, "\\", "/"), "/")
	base := parts[len(parts)-1]
	if base == "spec.md" && len(parts) >= 2 {
		return specFileDatePrefixRE.ReplaceAllString(parts[len(parts)-2], "")
	}
	return specFileDatePrefixRE.ReplaceAllString(strings.TrimSuffix(base, ".md"), "")
}
