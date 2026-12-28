package specs

import (
	"fmt"
	"github.com/harne8/pose-mcp/internal/core"
	"strings"
)

func SetLifecycle(content, slug, status string) string {
	lines := strings.Split(content, "\n")
	inFrontmatter := false
	statusUpdated := false
	slugUpdated := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if i == 0 && trimmed == "---" {
			inFrontmatter = true
			continue
		}
		if inFrontmatter && trimmed == "---" {
			break
		}
		if !inFrontmatter {
			continue
		}
		if strings.HasPrefix(trimmed, "status:") {
			lines[i] = "status: " + status
			statusUpdated = true
		}
		if strings.HasPrefix(trimmed, "slug:") {
			lines[i] = "slug: " + slug
			slugUpdated = true
		}
	}
	if !statusUpdated || !slugUpdated {
		return content
	}
	return strings.Join(lines, "\n")
}

// TransitionStart resumes a recorded baseline. Only a matching source may
// move, and an already transitioned spec needs no second publication.
func TransitionStart(slug, beforeDigest, afterDigest string, read func() ([]byte, error), publish func([]byte) error, failAfter func(string) error) error {
	if failAfter != nil {
		if err := failAfter("baseline-recorded"); err != nil {
			return err
		}
	}
	raw, err := read()
	if err != nil {
		return err
	}
	switch core.DigestHex(raw) {
	case beforeDigest:
		after := []byte(SetLifecycle(string(raw), slug, "in-progress"))
		if core.DigestHex(after) != afterDigest {
			return fmt.Errorf("start: plan-digest-mismatch")
		}
		if err := publish(after); err != nil {
			return err
		}
	case afterDigest:
		// A previous run already moved the spec.
	default:
		return fmt.Errorf("start: compare-and-swap-conflict")
	}
	if failAfter != nil {
		if err := failAfter("transitioned"); err != nil {
			return err
		}
	}
	return nil
}
