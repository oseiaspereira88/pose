package testgit

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Batch round 26, IsolationCoverage: every package of the module whose tests
// start git calls Isolate from its TestMain, so no fixture git runs against an
// inherited repository or the runner's configuration.
func TestEveryPackageThatRunsGitIsIsolated(t *testing.T) {
	runsGit := regexp.MustCompile(`exec\.Command(Context)?\((ctx, )?"git"`)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dirs := map[string][]string{}
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "testdata" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, "_test.go") {
			dirs[filepath.Dir(path)] = append(dirs[filepath.Dir(path)], path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for dir, files := range dirs {
		starts, isolates := false, false
		for _, f := range files {
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			starts = starts || runsGit.Match(raw)
			isolates = isolates || (strings.Contains(string(raw), "func TestMain(") && strings.Contains(string(raw), "Isolate()"))
		}
		if starts && !isolates {
			rel, _ := filepath.Rel(root, dir)
			t.Errorf("%s starts git in its tests but its TestMain does not call testgit.Isolate", rel)
		}
	}
}
