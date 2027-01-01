package specs

import (
	"fmt"
	"path/filepath"
	"strings"
)

// SectionReader uses the caller's captured files in the order supplied.
type SectionReader interface{ ReadFile(string) ([]byte, error) }

// SplitSectionFiles are the files of a split spec, in reading order.
var SplitSectionFiles = []string{
	"intent.md",
	"requirements.md",
	"technical-plan.md",
	"tasks.md",
	"decisions.md",
	"validation.md",
	"final-report.md",
	"STATUS.md",
}

func ParseSplit(fsys SectionReader, dir, slug string, files []string, includeBody bool) (*Spec, error) {
	body, status, err := splitSpecContent(fsys, files)
	if err != nil {
		return nil, err
	}
	sp := &Spec{
		Slug:   slug,
		Status: status,
		Title:  strings.Clone(FirstHeading(body)),
		Path:   dir,
	}
	if includeBody {
		sp.Body = body
	}
	return sp, nil
}

func ReadSplitBody(fsys SectionReader, files []string) (string, error) {
	body, _, err := splitSpecContent(fsys, files)
	return body, err
}

func splitSpecContent(fsys SectionReader, files []string) (string, string, error) {
	var status string
	sections := make([]string, 0, len(files))
	for _, path := range files {
		raw, err := fsys.ReadFile(path)
		if err != nil {
			return "", "", fmt.Errorf("pose: reading split spec section: %w", err)
		}
		if strings.EqualFold(filepath.Base(path), "STATUS.md") {
			status = splitStatusFromBytes(raw)
		}
		section := strings.TrimSpace(string(raw))
		if section != "" {
			sections = append(sections, section)
		}
	}
	return strings.Join(sections, "\n\n"), status, nil
}

func SplitStatus(fsys SectionReader, files []string) string {
	for _, path := range files {
		if !strings.EqualFold(filepath.Base(path), "STATUS.md") {
			continue
		}
		raw, err := fsys.ReadFile(path)
		if err != nil {
			return ""
		}
		return splitStatusFromBytes(raw)
	}
	return ""
}

func splitStatusFromBytes(raw []byte) string {
	content := strings.ToLower(string(raw))
	for _, status := range []string{"done", "in-progress", "draft", "blocked"} {
		if strings.Contains(content, status) {
			return status
		}
	}
	return ""
}
