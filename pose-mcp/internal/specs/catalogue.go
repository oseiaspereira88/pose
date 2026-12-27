package specs

import (
	"sort"
	"strings"
)

func BuildIndex(entries []Spec) map[string]int {
	var bySlug map[string]int
	sort.Slice(entries, func(i, j int) bool { return entries[i].Slug < entries[j].Slug })
	bySlug = make(map[string]int, len(entries))
	for i, sp := range entries {
		if _, seen := bySlug[sp.Slug]; seen {
			bySlug[sp.Slug] = -1
		} else {
			bySlug[sp.Slug] = i
		}
	}
	return bySlug
}
func Clone(sp Spec) Spec {
	clone := func(values []string) []string {
		if values == nil {
			return nil
		}
		return append(make([]string, 0, len(values)), values...)
	}
	sp.DependsOn = clone(sp.DependsOn)
	sp.Remediates = clone(sp.Remediates)
	sp.Components = clone(sp.Components)
	sp.Delivers = clone(sp.Delivers)
	if sp.Priority != nil {
		priority := *sp.Priority
		sp.Priority = &priority
	}
	return sp
}
func SplitCommaFilter(value string) []string {
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	wanted := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			wanted = append(wanted, p)
		}
	}
	return wanted
}
func CaseInsensitiveMatchesAny(value string, wanted []string) bool {
	for _, w := range wanted {
		if strings.EqualFold(value, w) {
			return true
		}
	}
	return false
}
func StatusMatchesAny(specStatus string, wanted []string) bool {
	return CaseInsensitiveMatchesAny(specStatus, wanted)
}
func ComponentsMatchAny(specComponents []string, wanted []string) bool {
	for _, c := range specComponents {
		if CaseInsensitiveMatchesAny(c, wanted) {
			return true
		}
	}
	return false
}
