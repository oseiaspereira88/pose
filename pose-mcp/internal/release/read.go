package release

import (
	"fmt"
	"github.com/harne8/pose-mcp/internal/core"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// ChangelogFiles grants only the two reads the changelog needs.
type ChangelogFiles interface {
	ReadFile(string) ([]byte, error)
	ReadDir(string) ([]fs.DirEntry, error)
}

// GetChangelog returns the unreleased fragments and known releases; a
// non-empty version also loads that release's consolidated body.
func GetChangelog(files ChangelogFiles, dir, version string, split func(string) (map[string]string, string)) (*Changelog, error) {
	out := &Changelog{Unreleased: []ChangelogFragment{}, Releases: []string{}}
	unreleasedDir := filepath.Join(dir, "unreleased")
	if entries, err := files.ReadDir(unreleasedDir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || strings.EqualFold(e.Name(), "README.md") {
				continue
			}
			path := filepath.Join(unreleasedDir, e.Name())
			raw, readErr := files.ReadFile(path)
			if readErr != nil {
				continue
			}
			fm, body := split(string(raw))
			out.Unreleased = append(out.Unreleased, ReadFragment(fm, body, path))
		}
	}
	sort.Slice(out.Unreleased, func(i, j int) bool { return out.Unreleased[i].Spec < out.Unreleased[j].Spec })
	if entries, err := files.ReadDir(dir); err == nil {
		for _, e := range entries {
			name := ""
			switch {
			case e.IsDir() && validVersionName(e.Name()) && strings.HasPrefix(e.Name(), "v"):
				name = e.Name()
			case !e.IsDir() && strings.HasSuffix(e.Name(), ".md") && !strings.EqualFold(e.Name(), "README.md"):
				name = strings.TrimSuffix(e.Name(), ".md")
			}
			if name != "" && !slices.Contains(out.Releases, name) {
				out.Releases = append(out.Releases, name)
			}
		}
	}
	sort.Strings(out.Releases)
	if version != "" {
		if err := core.ValidateSlug(strings.TrimPrefix(version, "v")); err != nil && !validVersionName(version) {
			return nil, fmt.Errorf("pose: invalid changelog version %q", version)
		}
		// Defense in depth against a path-traversal-shaped version value:
		// require the name is exactly one path component (no separator
		// survives Base unless the input already had none), then resolve
		// the final path and confirm it is still confined under
		// changelogsDir() before ever reading it — confinement by
		// construction, not solely the substring checks above.
		if filepath.Base(version) != version {
			return nil, fmt.Errorf("pose: invalid changelog version %q", version)
		}
		changelogPath := filepath.Join(dir, version+".md")
		if rel, relErr := filepath.Rel(dir, changelogPath); relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("pose: invalid changelog version %q", version)
		}
		raw, err := files.ReadFile(changelogPath)
		if err != nil {
			return nil, fmt.Errorf("pose: changelog version %q not found", version)
		}
		out.Version = version
		out.VersionBody = string(raw)
	}
	return out, nil
}

// validVersionName accepts vX.Y.Z-ish names without path separators.
func validVersionName(v string) bool {
	if v == "" || strings.ContainsAny(v, "/\\") || strings.Contains(v, "..") {
		return false
	}
	return true
}
