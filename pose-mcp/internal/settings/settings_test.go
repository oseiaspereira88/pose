package settings

import (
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
