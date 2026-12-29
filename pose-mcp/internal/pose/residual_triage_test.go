package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResidualTriagePreview(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		file := filepath.Join(root, ".pose", rel)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	const corpus = "results/f05.json"
	snap := triageSnapshot{Version: 1, Revision: strings.Repeat("a", 40)}
	for _, text := range []string{"same", "missing", "rewritten", "duplicate"} {
		n := len(snap.Rows) + 1
		row := TriageOrigin{Number: n, Source: "spec:work", Spec: "work", Text: text, Disposition: "open", Owner: "unowned", Status: "done"}
		if n == 3 {
			row.TrackedID = "spec:work#old"
		}
		snap.Rows = append(snap.Rows, row)
	}
	snap.Inventory.Open = len(snap.Rows)
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	write(corpus, string(raw))
	const body = "---\nslug: work\nstatus: done\n---\n## 7. Final Report\n### Follow-ups\n- [open] same\n- [covered: finished] @id(new) @from(spec:work#old) changed\n- [open] duplicate\n- [open] duplicate\n"
	write("specs/work/spec.md", body)
	write("specs/2026-10-01-finished.md", "---\nslug: finished\nstatus: done\n---\n")
	store := Store{Root: root}
	read := func() TriagePreview {
		t.Helper()
		p, err := TriageFor(store).PreviewResidualTriage("f05.json")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := read()
	if !p.Complete || p.Open != 3 || len(p.Historical) != 4 || len(p.Current) != 4 || p.Matches["text-candidate"] != 1 || p.Matches["alias"] != 1 || p.Matches["ambiguous"] != 1 || p.Matches["not-observed"] != 1 {
		t.Fatalf("%+v", p)
	}
	if p.Digest != read().Digest || p.Current[1].Reason != "routing needs reconciliation" || p.Current[1].After != "covered" {
		t.Fatal(p)
	}
	for _, o := range p.Current {
		if o.Before != o.After || o.Applicable || o.Authority != "not-evaluated" {
			t.Fatal(o)
		}
	}
	if got, err := os.ReadFile(filepath.Join(root, ".pose/specs/work/spec.md")); err != nil || string(got) != body {
		t.Fatal(err, string(got))
	}
	write("specs/work/spec.md", body+"- [open] new\n")
	if q := read(); q.Digest == p.Digest || q.CurrentDigest == p.CurrentDigest || q.CorpusDigest != p.CorpusDigest {
		t.Fatal(q)
	}
	if err := os.Symlink("absent", filepath.Join(root, ".pose/specs/lost.md")); err != nil {
		t.Fatal(err)
	}
	if q := read(); q.Complete || q.Historical[1].Match != "not-observed" || q.Historical[2].Match != "unknown" || q.Matches["alias"] != 0 {
		t.Fatal(q)
	}
	for _, name := range []string{"../f05.json", "/tmp/f05.json", "other/f05.json", ""} {
		if _, err := TriageFor(store).PreviewResidualTriage(name); err == nil {
			t.Fatal(name)
		}
	}
	write(corpus, strings.Replace(string(raw), `"open":4`, `"open":3`, 1))
	if _, err := TriageFor(store).PreviewResidualTriage("f05.json"); err == nil {
		t.Fatal("accepted inconsistent counts")
	}
}

func TestResidualTriageDuplicateOrigins(t *testing.T) {
	p := TriagePreview{Matches: map[string]int{}, Current: []TriageObservation{{Spec: "a", Text: "same"}}}
	row := TriageOrigin{Spec: "a", Text: "same"}
	p.reconcile([]TriageOrigin{row, row})
	if p.Matches["ambiguous"] != 2 {
		t.Fatal(p)
	}
}
