package specs

import (
	"fmt"
	"io/fs"
)

// ListedReader reads a catalog match through the same view that listed it.
// Check the spec and each selected section before reading the body, then
// bind the full document to the operation that consumed it.
type ListedReader struct {
	Files interface {
		SectionReader
		Stat(string) (fs.FileInfo, error)
	}
	Within   func(string) (bool, error)
	Sections func(string) []string
	Flat     func(string, string, *string) (*Spec, error)
	Observe  func(Spec, *Spec) error
}

func (r ListedReader) Read(match Spec, source *string) (*Spec, error) {
	if within, err := r.Within(match.Path); err != nil {
		return nil, fmt.Errorf("pose: spec containment unavailable: %s: %w", match.Slug, err)
	} else if !within {
		return nil, fmt.Errorf("pose: spec path escapes project: %s", match.Slug)
	}
	var full *Spec
	var err error
	if info, statErr := r.Files.Stat(match.Path); statErr == nil && info.IsDir() {
		paths := r.Sections(match.Path)
		for _, path := range paths {
			if within, err := r.Within(path); err != nil {
				return nil, fmt.Errorf("pose: split spec containment unavailable: %s: %w", match.Slug, err)
			} else if !within {
				return nil, fmt.Errorf("pose: split spec path escapes project: %s", match.Slug)
			}
		}
		full, err = ParseSplit(r.Files, match.Path, match.Slug, paths, true)
		if err == nil && source != nil {
			*source = full.Body
		}
	} else {
		full, err = r.Flat(match.Path, match.Slug, source)
	}
	if err != nil {
		return nil, err
	}
	if err = r.Observe(match, full); err != nil {
		return nil, err
	}
	return full, nil
}
