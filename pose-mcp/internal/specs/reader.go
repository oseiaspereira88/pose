package specs

import (
	"fmt"
	"github.com/harne8/pose-mcp/internal/core"
	"reflect"
	"sort"
)

// Catalogue opens a fresh binding on every call, including saved method values.
type Catalogue struct{ Open func() (View, error) }
type Scan func(func(Spec)) ([32]byte, error)
type Snapshot struct {
	Entries  []Spec
	BySlug   map[string]int
	Fallback bool
	Digest   [32]byte
	Err      error
}
type View struct {
	Reader     ListedReader
	Scan       Scan
	Changed    error
	ReviewSpec func(string, *string) (*Spec, bool, error)
	ReviewList func(string, string) ([]Spec, bool, error)
	Snapshot   func() *Snapshot
	Served     func(int)
}

func (c Catalogue) Get(slug string) (*Spec, error) { return c.GetSource(slug, nil) }

// GetSource returns the precise bytes read for this identity to a resolver.
func (c Catalogue) GetSource(slug string, source *string) (*Spec, error) {
	if err := core.ValidateSlug(slug); err != nil {
		return nil, err
	}
	v, err := c.Open()
	if err != nil {
		return nil, err
	}
	if sp, handled, err := v.ReviewSpec(slug, source); handled {
		return sp, err
	}
	return v.Lookup(slug, source, v.Snapshot())
}

func (v View) Lookup(slug string, source *string, c *Snapshot) (*Spec, error) {
	var match Spec
	count := 0
	if c != nil && c.BySlug[slug] < 0 {
		return nil, SpecIdentityConflictError{Slug: slug}
	}
	if c != nil && c.Err != nil {
		return nil, c.Err
	}
	if c == nil || c.Fallback {
		digest, err := v.Scan(func(sp Spec) {
			if sp.Slug == slug {
				match = sp
				count++
			}
		})
		if c != nil && c.Digest != digest {
			return nil, fmt.Errorf("pose: inputs-changed: %w", v.Changed)
		}
		if count > 1 {
			return nil, SpecIdentityConflictError{Slug: slug}
		}
		if err != nil {
			return nil, err
		}
	} else if i, ok := c.BySlug[slug]; ok {
		match, count = Clone(c.Entries[i]), 1
	}
	if count == 0 {
		return nil, fmt.Errorf("pose: spec %q not found", slug)
	}
	full, err := v.Reader.Read(match, source)
	if err != nil {
		return nil, err
	}
	metadata := *full
	metadata.Body = ""
	if !reflect.DeepEqual(match, metadata) {
		return nil, fmt.Errorf("pose: inputs-changed: %s: %w", slug, v.Changed)
	}
	return full, nil
}

// Visit always takes a fresh scan, independent of any advisory snapshot.
func (c Catalogue) Visit(visit func(Spec) error) ([]Spec, error) {
	v, err := c.Open()
	if err != nil {
		return nil, err
	}
	return v.Reader.Visit(func() ([]Spec, error) { return ScanList(v.Scan, "", "", nil, v.Changed) }, visit)
}

func matches(status, components []string, sp Spec) bool {
	return (len(status) == 0 || StatusMatchesAny(sp.Status, status)) && (len(components) == 0 || ComponentsMatchAny(sp.Components, components))
}

func (c Catalogue) List(status, components string) ([]Spec, error) {
	v, err := c.Open()
	if err != nil {
		return nil, err
	}
	if items, handled, err := v.ReviewList(status, components); handled {
		return items, err
	}
	snap := v.Snapshot()
	if snap == nil {
		return ScanList(v.Scan, status, components, nil, v.Changed)
	}
	if snap.Err != nil {
		return nil, snap.Err
	}
	if snap.Fallback {
		return ScanList(v.Scan, status, components, &snap.Digest, v.Changed)
	}
	v.Served(len(snap.Entries))
	statuses, tags := SplitCommaFilter(status), SplitCommaFilter(components)
	out := []Spec{}
	for _, sp := range snap.Entries {
		if matches(statuses, tags, sp) {
			out = append(out, Clone(sp))
		}
	}
	return out, nil
}

func ScanList(scan Scan, status, components string, expected *[32]byte, changed error) ([]Spec, error) {
	statuses, tags := SplitCommaFilter(status), SplitCommaFilter(components)
	out := []Spec{}
	digest, err := scan(func(sp Spec) {
		if matches(statuses, tags, sp) {
			out = append(out, sp)
		}
	})
	if err != nil {
		return nil, err
	}
	if expected != nil && digest != *expected {
		return nil, fmt.Errorf("pose: inputs-changed: %w", changed)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}
