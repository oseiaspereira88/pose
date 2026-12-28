package validate

import (
	"strings"
	"testing"
)

// goTestSelection reads arguments as go test does; a mode whose success says
// nothing about tests is not judged.
func TestGoTestSelection(t *testing.T) {
	t.Setenv("GOFLAGS", "")
	for _, c := range []struct {
		args    []string
		pattern string
		ok      bool
	}{
		{[]string{"test", "./...", "-run", "X"}, "X", true},
		{[]string{"test", "./...", "--run=X"}, "X", true},
		{[]string{"test", "./...", "-test.run", "X"}, "X", true},
		{[]string{"test", "./...", "-run=A", "-run=B"}, "B", true},
		{[]string{"test", "./...", "-run="}, `""`, true},
		{[]string{"test", "./..."}, "", false},
		{[]string{"test", "./...", "--", "-run=X"}, "", false},
		{[]string{"test", "./...", "-run=X", "--", "y"}, "", false},
		{[]string{"test", "./...", "-args", "-run=X"}, "", false},
		{[]string{"test", "./...", "-run=X", "-args", "-test.run=Y"}, "", false},
		{[]string{"test", "./...", "-run=X", "-outputdir", "-bench"}, "X", true},
		{[]string{"test", "./...", "-outputdir", "-run=X"}, "", false},
		{[]string{"test", "./...", "-v", "-race", "-cover", "-count=1", "-timeout", "5s", "-run=X"}, "X", true},
		{[]string{"test", "./...", "-skip", "X"}, "X", true},
		{[]string{"test", "-race", "./a", "./b", "-run", "X", "-count=1"}, "X", true},
		{[]string{"test", "./a", "-count=1", "positional", "-run=X"}, "", false},
		{[]string{"test", "./a", "-run=X", "positional"}, "", false},
		{[]string{"test", "./a", "-run=X", "-buildvcs"}, "", false},
		{[]string{"test", "./a", "-run=X", "-test.tags"}, "", false},
		{[]string{"test", "./a", "-run=X", "-test.race"}, "", false},
		{[]string{"test", "./a", "-run=X", "---short"}, "", false},
		{[]string{"test", "./a", "---run=X"}, "", false},
		{[]string{"test", "./a", "-run=X", "-count"}, "", false},
		{[]string{"test", "./a", "-run"}, "", false},
		{[]string{"test", "./a", "-run=X", "-v=test2json"}, "", false},
		{[]string{"test", "./a", "-run=X", "-test.v", "-test.count=1", "--short"}, "X", true},
		{[]string{"test", "./a", "-run=X", "-race=false"}, "X", true},
		{[]string{"test", "./...", "-run=X", "-c"}, "", false},
		{[]string{"test", "./...", "-run=X", "-exec=true"}, "", false},
		{[]string{"test", "-json", "./...", "-run=X"}, "", false},
		{[]string{"vet", "./...", "-run=X"}, "", false},
	} {
		_, pattern, ok := goTestSelection(Check{Program: "go", Args: c.args})
		if pattern != c.pattern || ok != c.ok {
			t.Errorf("%v: %q %v, want %q %v", c.args, pattern, ok, c.pattern, c.ok)
		}
	}
	if _, _, ok := goTestSelection(Check{Program: "sh", Args: []string{"test", "-run=X"}}); ok {
		t.Error("a non-Go check was read")
	}
	if flag, _, _ := goTestSelection(Check{Program: "go", Args: []string{"test", "-skip=X"}}); flag != "-skip" {
		t.Errorf("the selecting flag: %q", flag)
	}
	for _, env := range []string{"'-run=X'", `"-run=X"`} {
		if _, _, ok := goTestSelection(Check{Program: "go", Args: []string{"test", "./..."}, Env: map[string]string{"GOFLAGS": env}}); ok {
			t.Errorf("quoted GOFLAGS %s was judged", env)
		}
	}
	if _, pattern, ok := goTestSelection(Check{Program: "go", Args: []string{"test", "./...", "-run=B"}, Env: map[string]string{"GOFLAGS": "-run=A -count=1"}}); !ok || pattern != "B" {
		t.Errorf("GOFLAGS then arguments: %q %v", pattern, ok)
	}
}

// A line split across writes is read whole, and an endless line costs nothing.
func TestGoTestPackagesReadsLinesInBoundedMemory(t *testing.T) {
	var p goTestPackages
	for _, part := range []string{"ok  \tx\t0.1", "s [no tests", " to run]\r\n"} {
		p.Write([]byte(part))
	}
	if !p.ranNone() {
		t.Fatalf("a split line: %+v", p)
	}
	p.Write([]byte(strings.Repeat("x", 3*goTestLineLimit)))
	p.Write([]byte(strings.Repeat("y", 3*goTestLineLimit) + "\n"))
	if len(p.partial) != 0 {
		t.Fatalf("kept %d bytes", len(p.partial))
	}
	p.Write([]byte("ok  \ty\t0.2s\n"))
	if p.ranNone() {
		t.Fatalf("a package ran tests: %+v", p)
	}
}
