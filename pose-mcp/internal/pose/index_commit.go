package pose

import (
	"encoding/json"
	"fmt"
	"strings"
)

// IndexTrailerKey is the trailer of a commit of the regenerated index set:
// derived data that belongs to no spec (ADR
// 2026-12-15-an-index-commit-carries-pose-index-not-a-spec; spec
// pose-index-commits-carry-pose-index).
const IndexTrailerKey = "POSE-Index"

// IndexCommitMessage is the message of an index commit: its subject, then
// the trailer naming the generation the commit's descriptor publishes.
func IndexCommitMessage(subject, generationID string) string {
	return subject + "\n\n" + IndexTrailerKey + ": " + generationID + "\n"
}

// IndexCommitTrailers reads a commit body: the generation each POSE-Index
// line names, and whether a POSE-Spec line is there too.
func IndexCommitTrailers(body string) (generations []string, specToo bool) {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if id, ok := strings.CutPrefix(line, IndexTrailerKey+":"); ok {
			generations = append(generations, strings.TrimSpace(id))
		}
		if spec, ok := strings.CutPrefix(line, "POSE-Spec:"); ok && strings.TrimSpace(spec) != "" {
			specToo = true
		}
	}
	return generations, specToo
}

// IsIndexCommitPath reports whether p, as a commit names it, is a file of the
// index set, as the index generates it (IndexGeneratedPath): in the index
// directory of this instance's layout, or of layout 1, which a history from
// before a migration spells. Material files of the same directory, such as
// the validation matrix, are not.
func IsIndexCommitPath(root, p string) bool {
	return IndexGeneratedPath(root, p) || indexGeneratedPathIn(func(rel string) string { return LayoutV1Path(InstanceRel(root, rel)) }, p)
}

// IndexCommitInadmissible says why a commit that carries POSE-Index is not an
// index commit, or "" when it is one: it carries one POSE-Index line and no
// POSE-Spec line, touches only the index set, the descriptor included, and
// names the generation that descriptor publishes. descriptorAt reads a path
// as the commit holds it.
func IndexCommitInadmissible(root string, paths []string, body string, descriptorAt func(path string) ([]byte, error)) string {
	generations, specToo := IndexCommitTrailers(body)
	switch {
	case len(generations) == 0:
		return ""
	case specToo:
		return "it carries both " + IndexTrailerKey + " and POSE-Spec"
	case len(generations) > 1:
		return "it carries more than one " + IndexTrailerKey + " line"
	}
	descriptor := ""
	for _, p := range paths {
		if !IsIndexCommitPath(root, p) {
			return "it touches " + p + ", which is not a file of the index set"
		}
		if strings.HasSuffix(p, "/"+indexDescriptorName) {
			descriptor = p
		}
	}
	if descriptor == "" {
		return "it does not change the index descriptor, so it publishes no generation"
	}
	raw, err := descriptorAt(descriptor)
	if err != nil {
		return "its descriptor cannot be read: " + err.Error()
	}
	var doc struct {
		GenerationID string `json:"generation_id"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "its descriptor is not JSON: " + err.Error()
	}
	if doc.GenerationID != generations[0] {
		return fmt.Sprintf("it names generation %q, but its descriptor publishes %q", generations[0], doc.GenerationID)
	}
	return ""
}

// CurrentIndexGenerationID is the generation the index descriptor in the
// working tree publishes, for the producers that commit it.
func CurrentIndexGenerationID(root string) (string, error) {
	view := Store{Root: root}.ReadIndexGeneration()
	if view.Descriptor.GenerationID == "" {
		return "", fmt.Errorf("pose: no index generation is published: %s", view.Reason)
	}
	return view.Descriptor.GenerationID, nil
}
