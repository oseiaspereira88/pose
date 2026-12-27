package pose

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
)

// TraceMutation is an optional literal replacement bound to a test on
// the same trace line. It cannot supply a command or arguments.
type TraceMutation struct {
	File        string `json:"file"`
	Original    string `json:"original"`
	Replacement string `json:"replacement"`
	Test        string `json:"test"`
}

func parseTraceMutations(payload string, refs []string) ([]TraceMutation, error) {
	var fields []map[string]*string
	if err := json.Unmarshal([]byte(payload), &fields); err != nil {
		return nil, fmt.Errorf("expected mutation string fields")
	}
	for _, item := range fields {
		if item["replacement"] == nil {
			return nil, fmt.Errorf("mutation requires an explicit replacement")
		}
	}
	var mutations []TraceMutation
	dec := json.NewDecoder(strings.NewReader(payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&mutations); err != nil || dec.Decode(new(any)) != io.EOF || len(mutations) == 0 {
		return nil, fmt.Errorf("expected a non-empty mutants JSON array")
	}
	for _, m := range mutations {
		if m.File == "." || !fs.ValidPath(m.File) || !filepath.IsLocal(m.File) || strings.ContainsAny(m.File, "\\:\x00") {
			return nil, fmt.Errorf("invalid mutation path")
		}
		for _, part := range strings.Split(m.File, "/") {
			if strings.EqualFold(part, ".git") {
				return nil, fmt.Errorf("mutation in Git metadata")
			}
		}
		if m.Original == "" || m.Original == m.Replacement {
			return nil, fmt.Errorf("mutation requires a distinct replacement and nonempty original")
		}
		if m.Test == "" || strings.HasPrefix(m.Test, "-") || !slices.Contains(refs, "test:"+m.Test) {
			return nil, fmt.Errorf("mutation must name a test on this trace line")
		}
	}
	return mutations, nil
}
