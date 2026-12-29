package federation

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
)

func TestTransferLockRollback(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	var log []string
	acquire := func(key string) (func(), error) {
		log = append(log, key)
		if key == "c" {
			return nil, errors.New("busy")
		}
		return func() { log = append(log, "-"+key) }, nil
	}
	keys := []string{"c", "a", "b", "a"}
	paths := []string{}
	refs := []Target{}
	for _, k := range keys {
		root := filepath.Join(base, k)
		if err := os.MkdirAll(filepath.Join(root, ".pose"), 0700); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, root)
		refs = append(refs, Target{base, k})
	}
	want := []string{"a", "b", "c", "-b", "-a"}
	if _, err := LockSpecs(refs, func(_, slug string) (func(), error) { return acquire(slug) }); err == nil || !slices.Equal(log, want) {
		t.Fatal(err, log)
	}
	log = nil
	if _, err := LockRoots(paths, func(string, string) bool { return true }, func(file *os.File) (func(), error) {
		root := filepath.Dir(filepath.Dir(filepath.Dir(file.Name())))
		return acquire(filepath.Base(root))
	}); err == nil || !slices.Equal(log, want) {
		t.Fatal(err, log)
	}
}

func TestGovernanceProofRejectsPartialInputs(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{"one": {Data: []byte("1")}, "two": {Data: []byte("2")}}
	src := GovernanceSource{Files: files, Validate: func(string) error { return nil }, Within: func(string) bool { return true }, SameRoot: func(p string) bool { return p == "." }, Digest: func(b []byte) string { return string(b) },
		Git: func(args ...string) ([]byte, error) {
			switch args[0] {
			case "rev-parse":
				if args[1] == "--show-toplevel" {
					return []byte("."), nil
				}
				return []byte("rev"), nil
			case "cat-file":
				return []byte("1"), nil
			case "show":
				return []byte("1"), nil
			}
			return nil, errors.New("unexpected call")
		}}
	if proof, err := src.CommittedInputs(".", []string{"one"}); err != nil || proof["one"] != "1" {
		t.Fatal(proof, err)
	}
	if proof, err := src.CommittedInputs(".", []string{"one", "two"}); err == nil || proof != nil {
		t.Fatal(proof, err)
	}
}
