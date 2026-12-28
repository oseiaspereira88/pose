package index

import (
	"errors"
	"reflect"
	"testing"
)

func TestPublishCaptured(t *testing.T) {
	pre := Preflight{Projects: []string{"one"}, ReferencedProjects: []string{"external"}}
	bad := errors.New("audit failed")
	published := 0
	publish := func(raw map[string][]byte, inputs map[string]string) (string, error) {
		published++
		if string(raw["file"]) != "bytes" || inputs["key"] != "value" {
			t.Fatal("mixed generation")
		}
		return "committed", bad
	}
	_, _, err := PublishCaptured(pre, func() (Build, error) { return Build{}, bad }, publish)
	if err != bad || published != 0 {
		t.Fatal(err, published)
	}
	b := Build{Projects: []string{"external", "two", "one"}, ReferencedProjects: []string{"two", "one", "external"}}
	capture := func() (Build, error) { return b, nil }
	_, _, err = PublishCaptured(pre, capture, publish)
	var fail *BuildFailure
	if published != 0 || !errors.As(err, &fail) || fail.Code != "index-material-expanded" || fail.Message != "federated index material expanded after root preflight (external, one, two); nothing was written, rerun `pose index`" {
		t.Fatal(err, published)
	}
	b = Build{Projects: pre.Projects, ReferencedProjects: pre.ReferencedProjects, Encoded: map[string][]byte{"file": []byte("bytes")}, Inputs: map[string]string{"key": "value"}}
	built, receipt, err := PublishCaptured(pre, capture, publish)
	var failure *PublishError
	if !errors.As(err, &failure) || !errors.Is(err, bad) || receipt != "committed" || published != 1 || !reflect.DeepEqual(built, b) {
		t.Fatal(receipt, err)
	}
}

type compactFixture struct{ err error }

func (f compactFixture) IndexJSON() ([]byte, error) { return []byte(`{"compact":true}`), f.err }

func TestIndexGenerationEncoding(t *testing.T) {
	defaults := map[string]string{"owner": "team"}
	modules := []Module{{Path: "web"}, {Path: "services/api"}, {Path: "lib"}}
	repo, services, packages := RepositoryMap(modules, nil, nil, nil, nil, defaults, map[string]map[string]string{"lib": {"owner": "other"}}, "metadata")
	if len(services) != 1 || len(packages) != 1 || services[0].Owner != "team" || packages[0].Owner != "other" || defaults["owner"] != "team" || modules[0].Metadata != nil {
		t.Fatal(repo)
	}
	raw, err := Encode(repo, services, packages, nil, nil, compactFixture{}, nil)
	if err != nil || len(raw) != 7 || string(raw["delivery-integrity.json"]) != "{\"compact\":true}\n" {
		t.Fatal(err)
	}
	for _, name := range []string{"spec-graph.json", "roadmaps.json", "services.json", "repo-map.json", "packages.json", "releases.json"} {
		if data := raw[name]; len(data) == 0 || data[len(data)-1] != '\n' {
			t.Fatal(name)
		}
	}
	raw, err = Encode(repo, services, packages, nil, nil, compactFixture{errors.New("invalid graph")}, nil)
	var f *BuildFailure
	if raw != nil || !errors.As(err, &f) || f.Code != "encode" {
		t.Fatal(err)
	}
}
