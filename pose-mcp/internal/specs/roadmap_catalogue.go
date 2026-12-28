package specs

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type RoadmapFiles interface {
	ReadFile(string) ([]byte, error)
	ReadDir(string) ([]fs.DirEntry, error)
}
type RoadmapCatalogue struct {
	Files        RoadmapFiles
	Dir          string
	ValidateSlug func(string) error
}

// Get returns one roadmap by slug, body included.
func (c RoadmapCatalogue) Get(slug string) (*Roadmap, error) {
	if err := c.ValidateSlug(slug); err != nil {
		return nil, fmt.Errorf("pose: invalid roadmap slug %q", slug)
	}
	path := filepath.Join(c.Dir, slug+".md")
	rm, err := ReadRoadmap(c.Files, path, slug, true)
	if err != nil {
		return nil, fmt.Errorf("pose: roadmap %q not found", slug)
	}
	return rm, nil
}

// List returns every roadmap (no body), sorted by slug.
func (c RoadmapCatalogue) List() ([]Roadmap, error) {
	entries, err := c.Files.ReadDir(c.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []Roadmap{}, nil
		}
		return nil, fmt.Errorf("pose: reading roadmaps dir: %w", err)
	}
	roadmaps := []Roadmap{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || strings.EqualFold(e.Name(), "README.md") {
			continue
		}
		slug := strings.TrimSuffix(e.Name(), ".md")
		rm, err := ReadRoadmap(c.Files, filepath.Join(c.Dir, e.Name()), slug, false)
		if err != nil {
			continue // um artefato quebrado não derruba a listagem
		}
		roadmaps = append(roadmaps, *rm)
	}
	sort.Slice(roadmaps, func(i, j int) bool { return roadmaps[i].Slug < roadmaps[j].Slug })
	return roadmaps, nil
}

func ReadRoadmap(files RoadmapFiles, path, slug string, includeBody bool) (*Roadmap, error) {
	raw, err := files.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseRoadmap(raw, path, slug, includeBody)
}

// MembersTerminal also reports that a milestone has spec as a member,
// when one is named.
func MembersTerminal(milestone Milestone, statuses map[string]string, spec string, canonical func(string) (string, bool), done func(string) bool, terminal map[string]bool) bool {
	member := spec == ""
	for _, raw := range milestone.Specs {
		slug, external := canonical(raw)
		if external && !done(raw) {
			return false
		}
		if !external {
			slug = strings.TrimPrefix(slug, "spec:")
			if !terminal[statuses[slug]] {
				return false
			}
			member = member || slug == spec
		}
	}
	return member && len(milestone.Specs) > 0
}
