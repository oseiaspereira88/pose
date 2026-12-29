package delegation

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClaimContinuationReleasesOnlyUnrecordedOwner(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"unrecorded", "recorded", "replaced"} {
		dir := t.TempDir()
		path := filepath.Join(dir, "task.continued")
		release, err := ClaimContinuation(filepath.Join(dir, "task.json"), "task", "started", func(name string, data []byte) error { return os.WriteFile(name, data, 0600) })
		if err != nil {
			t.Fatal(err)
		}
		if mode == "replaced" {
			if err := os.WriteFile(path, []byte("new owner"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		release(mode == "recorded")
		raw, err := os.ReadFile(path)
		if mode == "unrecorded" {
			if !os.IsNotExist(err) {
				t.Fatalf("claim remains: %v", err)
			}
			continue
		}
		if err != nil || mode == "replaced" && string(raw) != "new owner" {
			t.Fatalf("%s: %s %v", mode, raw, err)
		}
	}
}

func TestReadHistoryOrdersAndKeepsLosses(t *testing.T) {
	t.Parallel()
	type record struct{ ID, Start, From, Dir string }
	dir := t.TempDir()
	for name, body := range map[string]string{"z.json": `{"ID":"z","Start":"1"}`, "a.json": `{"ID":"a","Start":"1","From":"z"}`, "b.json": `{"ID":"b","Start":"0"}`, "foreign.json": `{"ID":"other"}`, "partial.json": "{"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	runs, lost := ReadHistory([]func() (string, error){func() (string, error) { return "", os.ErrNotExist }, func() (string, error) { return dir, nil }},
		os.ReadFile, func(r record, name string) bool { return r.ID+".json" == name },
		func(r *record, path, dir string) { r.Dir = dir }, func(r record) (string, string) { return r.Start, r.ID })
	if len(lost) != 2 || len(runs) != 3 || runs[0].ID != "b" || runs[1].ID != "a" || runs[2].Dir != dir {
		t.Fatalf("history %+v, lost %v", runs, lost)
	}
	prior, existing := FindContinuation(runs, "z", func(r record) string { return r.ID }, func(r record) string { return r.From })
	if prior != &runs[2] || existing != &runs[1] {
		t.Fatal("missed an earlier recorded continuation")
	}
}
