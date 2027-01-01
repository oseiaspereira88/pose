package core

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const SlugPattern = `^[a-z0-9][a-z0-9._-]*$`

var slugPattern = regexp.MustCompile(SlugPattern)

// ValidateSlug rejects anything that could escape .pose/specs (path
// traversal) or that does not look like a POSE slug.
func ValidateSlug(slug string) error {
	if slug == "" || strings.Contains(slug, "..") || !slugPattern.MatchString(slug) {
		return fmt.Errorf("pose: invalid spec slug %q", slug)
	}
	return nil
}

// ArtifactRef is identity, not evidence. Project is empty only for an unbound
// local reference. Milestone identities retain their owning roadmap.
type ArtifactRef struct {
	Project   string `json:"project_id,omitempty"`
	Kind      string `json:"kind"`
	Slug      string `json:"slug"`
	Milestone string `json:"milestone,omitempty"`
}

func (r ArtifactRef) String() string {
	local := r.Kind + ":" + r.Slug
	if r.Milestone != "" {
		local += "/" + r.Milestone
	}
	if r.Project != "" {
		return "xref:" + r.Project + "/" + local
	}
	return local
}

// ParseArtifactRef is the shared grammar for dependency and projection readers.
// Never clean a path-like input: rejecting traversal is part of the contract.
func ParseArtifactRef(raw string) (ArtifactRef, error) {
	r := ArtifactRef{Kind: "spec"}
	bad := func() (ArtifactRef, error) { return ArtifactRef{}, errors.New("invalid-artifact-reference") }
	if len(raw) == 0 || len(raw) > 1024 || strings.TrimSpace(raw) != raw {
		return bad()
	}
	if strings.HasPrefix(raw, "xref:") {
		var ok bool
		r.Project, raw, ok = strings.Cut(strings.TrimPrefix(raw, "xref:"), "/")
		if !ok || ValidateSlug(r.Project) != nil {
			return bad()
		}
	}
	if kind, rest, ok := strings.Cut(raw, ":"); ok {
		r.Kind, raw = kind, rest
	}
	switch r.Kind {
	case "spec", "roadmap":
		r.Slug = raw
	case "project":
		// The project itself, for obligations no spec owns (spec
		// pose-attention-projects-every-source).
		r.Slug = raw
	case "milestone":
		var ok bool
		r.Slug, r.Milestone, ok = strings.Cut(raw, "/")
		if !ok || ValidateSlug(r.Milestone) != nil {
			return bad()
		}
	default:
		return bad()
	}
	if ValidateSlug(r.Slug) != nil {
		return bad()
	}
	return r, nil
}

func DigestHex(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }

var datedSpecName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}[-_]`)

// SpecFileSlug is the slug a spec's file or directory name carries: the name
// without its creation date.
func SpecFileSlug(name string) string { return datedSpecName.ReplaceAllString(name, "") }
