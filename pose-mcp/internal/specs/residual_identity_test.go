package specs

import (
	"testing"
)

func TestResidualIdentityAliases(t *testing.T) {
	read := func(complete bool, decls ...string) []Followup {
		var items []Followup
		for i, d := range decls {
			id, _ := parseResidualPrefix("a", d+" issue")
			items = append(items, Followup{ResidualIdentity: id, Ordinal: i + 1})
		}
		resolveResiduals(items, complete)
		return items
	}
	old := "@id(now) @from(spec:old#then)"
	if got := read(true, old)[0]; got.Alias != "spec:old#then" || got.TrackedID != "spec:a#now" {
		t.Fatal(got)
	}
	for _, items := range [][]Followup{read(false, old), read(true, old, old), read(true, old, "@id(new) @from(spec:old#then)"), read(true, "@id(x) @from(spec:a#y)", "@id(y) @from(spec:a#x)"), read(true, "@id(x) @from(spec:a#x)"), read(true, "@id(!)"), read(true, "legacy")} {
		for _, f := range items {
			if f.IdentityLimit == "" || f.Alias != "" {
				t.Fatal(items)
			}
		}
	}
}
