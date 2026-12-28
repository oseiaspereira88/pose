package index

import "sort"

// ProjectSet preserves references even when a foreign root cannot be opened.
// Publication checks both sets against the authorized snapshot.
type ProjectSet struct {
	Local                string
	Available            func(string) bool
	projects, references map[string]bool
}

func (p *ProjectSet) Add(id string) {
	if id == "" || id == p.Local {
		return
	}
	if p.references == nil {
		p.references = map[string]bool{}
		p.projects = map[string]bool{}
	}
	p.references[id] = true
	if p.Available(id) {
		p.projects[id] = true
	}
}
func (p *ProjectSet) Sorted() ([]string, []string) {
	collect := func(m map[string]bool) []string {
		out := make([]string, 0, len(m))
		for id := range m {
			out = append(out, id)
		}
		sort.Strings(out)
		return out
	}
	return collect(p.projects), collect(p.references)
}
