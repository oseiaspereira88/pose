package settings

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestSettingsImportBoundary(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	for _, file := range files {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"pose", "cli"} {
				if strings.Contains(path+"/", "/internal/"+name+"/") {
					t.Errorf("%s imports %s", file, path)
				}
			}
		}
	}
}

func TestSettingsDefaultRoundtrip(t *testing.T) {
	for _, def := range SettingDefinitions() {
		raw, err := ParseSettingValue(def, def.Default)
		if err != nil {
			t.Errorf("%s: %v", def.Key, err)
			continue
		}
		v, err := (ProjectSettings{}).WithValue(def.Key, raw).Resolve(def.Key)
		if err != nil || v.Value != def.Default {
			t.Errorf("%s %v %v", def.Key, v, err)
		}
	}
}

func TestSettingsDeferredReadBoundary(t *testing.T) {
	calls := 0
	read := func() ([]Member, bool, error) {
		calls++
		return []Member{{"a", "2026-01-02"}, {"z", "2026-01-01"}, {"b", "2026-01-01"}}, true, nil
	}
	cfg, err := Decode([]byte(`{"schema_version":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DeferredGates(cfg, 6, read); err != nil || calls != 0 || got.Review != nil {
		t.Fatal(got, err, calls)
	}
	cfg, err = Decode([]byte(`{"schema_version":1,"values":{"gates.mode":"deferred","gates.batch_ceiling":2,"review.deferred_mode":"batch","review.batch_grouping":"accumulation"}}`))
	if err != nil {
		t.Fatal(err)
	}
	got, err := DeferredGates(cfg, 6, read)
	if err != nil || calls != 1 || !got.Due || strings.Join(got.Waiting, ",") != "a,b,z" || got.Review == nil || len(got.Review.Groups) != 1 || strings.Join(got.Review.Groups[0], ",") != "b,z" {
		t.Fatal(got, err, calls)
	}
}

// The pose adapter binds layout, snapshots and publication. Operations on
// the resulting Reader or Disk belong here, even for test fixtures.
func TestSettingsAdapterSurface(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("../pose/*.go")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	set := token.NewFileSet()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(set, file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil {
				continue
			}
			switch fn.Name.Name {
			case "LoadProjectSettings", "LoadProjectSettingsIn", "UpdateProjectSettings", "WriteProjectSettings", "ReviewBatchGroupMaxMembers", "ReviewBatchGroupMaxMembersChecked", "MachineJobs", "MachineJobsIn":
				t.Errorf("%s reintroduces settings wrapper %s", file, fn.Name)
			}
		}
	}
}
