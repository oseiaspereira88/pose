package index

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCollectorOnePass(t *testing.T) {
	t.Parallel()
	identity := func(s string) string { return s }
	calls := 0
	specs, roadmaps := []string{"z", "a"}, []string{"program", "another"}
	c := Collector[string, string, string, string]{
		Project: "local", Available: func(id string) bool { return id == "remote" },
		Specs:    func() ([]string, error) { return specs, nil },
		Roadmaps: func() ([]string, error) { return roadmaps, nil },
		SpecID:   identity, RoadmapID: identity,
		Dependencies:      func(id string) []string { return []string{id} },
		Resolve:           func(s string) string { calls++; return s + "-source" },
		Semantic:          func(s string) (string, string) { return s + "-semantic", "remote" },
		Accept:            func(string) (string, error) { return "unavailable", nil },
		ProjectAcceptance: identity, VisitProjects: func(project string, add func(string)) { add(project) },
	}
	m, err := c.Collect()
	if err != nil || calls != 2 || !slices.Equal(m.Projects, []string{"remote"}) || !slices.Equal(m.ReferencedProjects, []string{"remote", "unavailable"}) {
		t.Fatalf("collection %+v, %v", m, err)
	}
	if !slices.Equal(specs, []string{"z", "a"}) || !slices.Equal(roadmaps, []string{"program", "another"}) || !slices.IsSorted(m.Specs) || !slices.IsSorted(m.Roadmaps) {
		t.Fatal("collection changed catalogue order or produced unsorted output")
	}
	if m.SpecDependencyResolutions["a"][0] != "a-source" || m.Projection.Specs[0].DependencyResolutions[0] != "a-source-semantic" {
		t.Fatal("source and projection diverged")
	}
	failure := errors.New("acceptance lost")
	c.Accept = func(id string) (string, error) {
		if id == "program" {
			return "", failure
		}
		return "remote", nil
	}
	partial, err := c.Collect()
	if !errors.Is(err, failure) || len(partial.Projection.Roadmaps) > 0 || len(partial.Projects) > 0 || specs[0] != "z" || roadmaps[0] != "program" {
		t.Fatal("partial capture escaped", partial, err)
	}
}

type diskFiles struct{}

func (diskFiles) ReadFile(p string) ([]byte, error)   { return os.ReadFile(p) }
func (diskFiles) Lstat(p string) (os.FileInfo, error) { return os.Lstat(p) }

func TestPublisherRechecksBeforeCommit(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	outputs := map[string][]byte{}
	for _, name := range IndexGenerationFiles {
		outputs[name] = []byte(name)
	}
	d, err := NewIndexGenerationDescriptor(outputs, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := Publisher{Reader: Reader{Dir: dir, Files: diskFiles{}}, Fault: func(string) error { return nil },
		EnsureOwned: func() error { return os.MkdirAll(filepath.Join(dir, GenerationsDir, d.GenerationID), 0700) },
		Write:       func(path string, b []byte, exclusive bool) error { return os.WriteFile(path, b, 0600) },
		Commit:      func(string, []byte, []byte, bool) error { t.Fatal("committed after audit failure"); return nil }}
	stale := errors.New("changed")
	receipt, err := p.PublishLocked(d, outputs, nil, func() error { return stale })
	if !errors.Is(err, stale) || receipt.Committed || p.ReadIndexGeneration().Status != IndexGenerationUnavailable {
		t.Fatalf("interruption %+v, %v", receipt, err)
	}
	raw, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, DescriptorName), append(raw, '{', '}'), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, exists, err := p.Descriptor(); !exists || err == nil {
		t.Fatal("trailing JSON accepted")
	}
}
