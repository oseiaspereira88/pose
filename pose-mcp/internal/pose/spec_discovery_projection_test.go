package pose

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestSpecDiscoveryProjectsCompleteSnapshot(t *testing.T) {
	root := t.TempDir()
	for _, state := range []string{"draft", "blocked", "in-progress", "done", "abandoned", "superseded"} {
		governanceWrite(t, root, state+".md", fmt.Sprintf("---\nslug: %s\nstatus: %s\ncreated_at: 2026-03-01\ncomponents: web\n---\n", state, state))
	}
	governanceWrite(t, root, "older.md", "---\nslug: older\nstatus: done\ncompleted_at: 2025-01-01\ncomponents: api\n---\n### Follow-ups\n- [ ] Outstanding\n")
	files := &governanceCountingFiles{Files: NativeFiles()}
	store := Store{Root: root, FS: files}.withSpecSnapshot()
	all, err := Specs(store).List("", "")
	if err != nil || len(all) != 7 {
		t.Fatal(all, err)
	}
	reads := files.reads
	views := map[string]string{"active": "blocked,draft,in-progress", "historical": "abandoned,done,superseded,older", "all": "abandoned,blocked,done,draft,in-progress,superseded,older"}
	for view, want := range views {
		for _, storage := range []string{"tree", "archived", "any"} {
			selection, err := (SpecSelection{Visibility: view, Storage: storage}).Resolve()
			if view == "active" && storage == "archived" {
				if err == nil || !strings.Contains(err.Error(), "selection-conflict") {
					t.Fatalf("missing conflict: %v", err)
				}
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			d, err := store.DiscoverSpecs(selection)
			if err != nil {
				t.Fatal(err)
			}
			var slugs []string
			for _, sp := range d.Specs {
				slugs = append(slugs, sp.Slug)
			}
			expected := want
			if storage == "archived" {
				expected = ""
			}
			if strings.Join(slugs, ",") != expected {
				t.Fatalf("%s/%s: %v expected %s", view, storage, slugs, expected)
			}
		}
	}
	q, err := (SpecSelection{Status: "done", Components: "API", Since: "2025-01-01", Recent: 1}).Resolve()
	if err != nil {
		t.Fatal(err)
	}
	d, err := store.DiscoverSpecs(q)
	if err != nil || len(d.Specs) != 1 || d.Specs[0].Slug != "older" || files.reads != reads {
		t.Fatalf("%+v %v reads %d -> %d", d, err, reads, files.reads)
	}
	old, err := Specs(store).Get("older")
	if err != nil || !strings.Contains(old.Body, "Outstanding") {
		t.Fatalf("history inaccessible: %v", err)
	}
}

func TestSpecDiscoveryConflictBeforeFilters(t *testing.T) {
	root := t.TempDir()
	governanceWrite(t, root, "a.md", "---\nslug: example\nstatus: draft\n---\n")
	governanceWrite(t, root, "z.md", "---\nslug: example\nstatus: done\n---\n")
	q, _ := (SpecSelection{Status: "draft", Components: "nonexistent"}).Resolve()
	_, err := (Store{Root: root}).DiscoverSpecs(q)
	var conflict SpecIdentityConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("hidden duplicate: %v", err)
	}
}
