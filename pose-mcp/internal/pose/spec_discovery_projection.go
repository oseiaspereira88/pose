package pose

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

const SpecDiscoveryV2 = "spec-discovery/v2"

// SpecSelection applies only to discovery. Reference and gate readers keep
// using the complete identity universe.
type SpecSelection struct {
	Visibility string `json:"visibility"`
	Storage    string `json:"storage"`
	Status     string `json:"status,omitempty"`
	Components string `json:"components,omitempty"`
	Sort       string `json:"sort"`
	Since      string `json:"since,omitempty"`
	Recent     int    `json:"recent,omitempty"`
}

func discoveryState(status string) string {
	switch strings.ToLower(status) {
	case "done", "superseded", "abandoned":
		return "historical"
	case "draft", "in-progress", "blocked":
		return "active"
	}
	return ""
}

// Resolve validates explicit filters before opening any catalogue input.
func (q SpecSelection) Resolve() (SpecSelection, error) {
	switch q.Storage {
	case "":
		q.Storage = "any"
	case "any", "tree", "archived":
	default:
		return q, fmt.Errorf("storage must be any, tree or archived")
	}
	switch q.Visibility {
	case "", "active", "historical", "all":
	default:
		return q, fmt.Errorf("visibility must be active, historical or all")
	}
	if q.Recent < 0 {
		return q, fmt.Errorf("recent must be positive")
	}
	if q.Sort != "" && q.Sort != "date" && q.Sort != "slug" {
		return q, fmt.Errorf("sort must be date or slug")
	}
	if q.Sort == "" || q.Recent > 0 {
		q.Sort = "date"
	}
	if q.Since != "" {
		d, err := ParseSinceDate(q.Since)
		if err != nil {
			return q, err
		}
		// Preserve the existing timestamp cutoff for relative windows.
		// Stored dates denote midnight UTC. The first eligible date for
		// a cutoff later in the day is the next calendar day.
		if d.After(d.Truncate(24 * time.Hour)) {
			d = d.AddDate(0, 0, 1)
		}
		q.Since = d.Format(time.DateOnly)
	}
	inferred := ""
	if q.Status != "" {
		for _, value := range strings.Split(q.Status, ",") {
			state := discoveryState(strings.TrimSpace(value))
			if state == "" {
				return q, fmt.Errorf("unknown spec status %q", value)
			}
			if q.Visibility != "" && q.Visibility != "all" && q.Visibility != state {
				return q, fmt.Errorf("selection-conflict: %s excludes status %s, use visibility all", q.Visibility, value)
			}
			if inferred == "" {
				inferred = state
			} else if inferred != state {
				inferred = "all"
			}
		}
	}
	if q.Visibility == "" {
		switch {
		case inferred != "":
			q.Visibility = inferred
		case q.Storage == "archived":
			q.Visibility = "historical"
		case q.Recent > 0 || q.Since != "":
			q.Visibility = "all"
		default:
			q.Visibility = "active"
		}
	}
	if q.Visibility == "active" && q.Storage == "archived" {
		return q, fmt.Errorf("selection-conflict: active specs cannot be archived, use storage any")
	}
	return q, nil
}

type SpecDiscovery struct {
	Selection                 SpecSelection
	Specs                     []Spec
	Matched, ExcludedTerminal int
	Catalogue                 [32]byte
}

// DiscoverSpecs checks coverage and identity before projecting any rows.
// Reuse an operation snapshot when available, including its full input
// digest so a hidden change also invalidates a paginated query.
func (s Store) DiscoverSpecs(q SpecSelection) (SpecDiscovery, error) {
	var result SpecDiscovery
	s, err := s.prepareReviewOperationRead()
	if err != nil {
		return result, err
	}
	var all []Spec
	if s.reviewView != nil {
		all, err = Specs(s).List("", "")
		if err != nil {
			return result, err
		}
		result.Catalogue = s.reviewView.specDigest
	} else {
		if s.specs == nil {
			s = s.withSpecSnapshot()
		}
		c := snapshotCatalogue(s.Root, s.fsys(), s.specs, s.readSpecLocation)
		if c.err != nil {
			return result, c.err
		}
		result.Catalogue = c.digest
		all = c.entries
		if c.fallback {
			all, err = s.listCapturedSpecs("", "", &c.digest)
			if err != nil {
				return result, err
			}
		}
	}
	result.Selection = q
	result.Specs = []Spec{}
	statuses, components := splitStatusFilter(q.Status), splitCommaFilter(q.Components)
	for i, sp := range all {
		// Every complete provider returns slug order, including on overflow.
		if i > 0 && all[i-1].Slug == sp.Slug {
			return SpecDiscovery{}, SpecIdentityConflictError{Slug: sp.Slug}
		}
		state := discoveryState(sp.Status)
		if state == "" {
			return SpecDiscovery{}, &specCatalogueLoss{sp.Path, "unknown-status"}
		}
		if q.Visibility == "active" && state == "historical" {
			result.ExcludedTerminal++
		}
		// Only the tree provider is qualified. A non-empty reserved archive
		// already fails catalogue coverage before this intersection.
		if q.Storage == "archived" || q.Visibility != "all" && state != q.Visibility {
			continue
		}
		if len(statuses) > 0 && !statusMatchesAny(sp.Status, statuses) || len(components) > 0 && !componentsMatchAny(sp.Components, components) {
			continue
		}
		if q.Since != "" {
			date := sp.CreatedAt
			if date == "" {
				date = sp.CompletedAt
			}
			if _, err := time.Parse(time.DateOnly, date); err != nil || date < q.Since {
				continue
			}
		}
		result.Specs = append(result.Specs, cloneSpec(sp))
	}
	rows := result.Specs
	result.Matched = len(rows)
	if q.Sort == "date" {
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].CreatedAt > rows[j].CreatedAt })
	}
	if q.Recent > 0 && q.Recent < len(rows) {
		result.Specs = rows[:q.Recent]
	}
	return result, nil
}

// Envelope adds v2 metadata only after pagination. Plain CLI JSON and
// legacy MCP retain their original item shape.
func (d SpecDiscovery) Envelope(page []Spec) map[string]any {
	type item struct {
		Spec
		Storage struct {
			Archived bool `json:"archived"`
		} `json:"storage"`
	}
	items := make([]item, len(page))
	for i, sp := range page {
		items[i].Spec = sp
	}
	return map[string]any{
		"discovery_contract": SpecDiscoveryV2, "selection": d.Selection,
		"coverage": map[string]bool{"complete": true}, "count_basis": "exact",
		"excluded_terminal": d.ExcludedTerminal, "followups": "pose followups --open",
		"count": len(page), "total": len(d.Specs), "specs": items,
	}
}
