package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"

	pose "github.com/harne8/pose-mcp/internal/pose"
)

type visionFront struct {
	ID       string   `json:"id"`
	Outcome  string   `json:"outcome"`
	Owner    string   `json:"owner"`
	Roadmaps []string `json:"roadmaps"`
	Evidence []struct {
		Observation string `json:"observation"`
		Source      string `json:"source"`
	} `json:"evidence"`
}
type projectVision struct {
	Version int           `json:"schema_version"`
	Fronts  []visionFront `json:"fronts"`
}

func readVision(files pose.Files, root string) (projectVision, error) {
	var doc projectVision
	for _, dir := range []string{filepath.Join(root, ".pose"), filepath.Join(root, ".pose", "project")} {
		info, err := files.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return doc, nil
		}
		if err != nil || !info.IsDir() {
			return doc, fmt.Errorf("invalid project directory")
		}
	}
	path := filepath.Join(root, ".pose", "project", "vision.json")
	info, err := files.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return doc, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return doc, fmt.Errorf("invalid vision file")
	}
	f, err := files.Open(path)
	if err != nil {
		return doc, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil || int64(len(raw)) != info.Size() {
		return doc, fmt.Errorf("vision read incomplete")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&doc) != nil || dec.Decode(new(any)) != io.EOF || doc.Version != 1 || len(doc.Fronts) == 0 {
		return doc, fmt.Errorf("invalid vision schema")
	}
	return doc, nil
}

func (c *nativeChecker) checkVision(roadmaps map[string]checkRoadmap) {
	doc, err := readVision(c.fsys(), c.root)
	if err != nil {
		c.failOrWarn("project/vision.json: " + err.Error())
		return
	}
	links := map[string]map[string]bool{}
	for _, front := range doc.Fronts {
		if pose.ValidateSlug(front.ID) != nil || links[front.ID] != nil || strings.TrimSpace(front.Outcome) == "" || strings.TrimSpace(front.Owner) == "" || len(front.Roadmaps) == 0 {
			c.failOrWarn("project/vision.json: invalid or duplicate front")
			continue
		}
		links[front.ID] = map[string]bool{}
		for _, slug := range front.Roadmaps {
			if _, ok := roadmaps[slug]; !ok || links[front.ID][slug] {
				c.failOrWarn("project/vision.json: unknown or duplicate roadmap in " + front.ID)
			}
			links[front.ID][slug] = true
		}
		for _, e := range front.Evidence {
			if strings.TrimSpace(e.Observation) == "" || strings.TrimSpace(e.Source) == "" {
				c.failOrWarn("project/vision.json: missing observation or source in " + front.ID)
			}
		}
	}
	for slug, rm := range roadmaps {
		if rm.front != "" && !links[rm.front][slug] {
			c.failOrWarn(fmt.Sprintf(c.message("roadmap %s: unknown or unlinked vision front %s", "roadmap %s: frente de visão inexistente ou sem vínculo %s"), slug, rm.front))
		}
	}
}
