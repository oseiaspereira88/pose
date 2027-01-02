package delivery

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestGovernanceOperationPerformanceRejectsMalformedPathFraming(t *testing.T) {
	for _, raw := range [][]byte{[]byte("A\x00x"), []byte("\x00x\x00"), []byte("A\x00\x00"), []byte("R100\x00old\x00"), []byte("R101\x00old\x00new\x00"), []byte("R+1\x00old\x00new\x00"), []byte("R0000\x00old\x00new\x00"), []byte("C100\x00old\x00new\x00"), []byte("A\x00x\x00junk\x00"), {'A', 0, 0xff, 0}} {
		if paths, err := ParseGitNameStatusNUL(raw); err == nil || paths != nil {
			t.Fatalf("malformed/unsupported record accepted: %q %+v %v", raw, paths, err)
		}
	}
	if paths, err := ParseGitNameStatusNUL(nil); err != nil || len(paths) != 0 {
		t.Fatalf("empty diff rejected: %+v %v", paths, err)
	}
}

func TestGovernanceOperationPerformanceGitTimeoutAndByteLimit(t *testing.T) {
	bin := t.TempDir()
	path := filepath.Join(bin, "git")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexec sleep 30\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	shortGitTimeout(t)
	out, err := DirectOutput(t.TempDir(), 10, "log")
	if !errors.Is(err, context.DeadlineExceeded) || out != nil {
		t.Fatalf("Git timeout became output: %q %v", out, err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf 'too many bytes for this limit'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	gitReadTimeout = time.Minute
	out, err = DirectOutput(t.TempDir(), 5, "log")
	if err == nil || out != nil {
		t.Fatalf("bounded partial output became success: %q %v", out, err)
	}
}

func TestGovernanceOperationPerformanceTrackedPathFraming(t *testing.T) {
	bin := t.TempDir()
	path := filepath.Join(bin, "git")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, fixture := range []struct {
		name, program string
		want          []string
		valid         bool
	}{
		{"empty", "exit 0", []string{}, true},
		{"complete", "printf 'one\\000two\\000'", []string{"one", "two"}, true},
		{"partial", "printf 'complete\\000partial'", nil, false},
		{"empty-record", "printf 'complete\\000\\000'", nil, false},
		{"invalid-utf8", "printf '\\377\\000'", nil, false},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte("#!/bin/sh\n"+fixture.program+"\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			got, err := at(t.TempDir()).TrackedPaths()
			if (err == nil) != fixture.valid || !reflect.DeepEqual(got, fixture.want) {
				t.Fatalf("framing disposition changed: got=%q err=%v want=%q valid=%v", got, err, fixture.want, fixture.valid)
			}
		})
	}
}

func TestGovernanceOperationPerformanceRootProofNeedsSuccessfulExit(t *testing.T) {
	bin := t.TempDir()
	path := filepath.Join(bin, "git")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, fixture := range []struct {
		name, body string
		root       bool
		valid      bool
	}{
		{"root", "printf 'tree aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\\n\\nmessage\\n'\nexit 0\n", true, true},
		{"partial-exit", "printf 'tree aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\\n\\n'\necho rejected >&2\nexit 7\n", false, false},
		{"parent", "printf 'tree aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\\nparent bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb\\n\\nmessage\\n'\nexit 0\n", false, true},
		{"truncated-header", "printf 'tree aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\\n'\nexit 0\n", false, false},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte("#!/bin/sh\n"+fixture.body), 0o700); err != nil {
				t.Fatal(err)
			}
			root, err := at(t.TempDir()).commitHasNoParent(strings.Repeat("a", 40))
			if root != fixture.root || (err == nil) != fixture.valid {
				t.Fatalf("root proof=%v err=%v expected root=%v valid=%v", root, err, fixture.root, fixture.valid)
			}
		})
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexec sleep 30\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	shortGitTimeout(t)
	root, err := at(t.TempDir()).commitHasNoParent(strings.Repeat("a", 40))
	if root || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unbounded root proof: %v %v", root, err)
	}
}

func shortGitTimeout(t *testing.T) {
	t.Helper()
	old := gitReadTimeout
	t.Cleanup(func() { gitReadTimeout = old })
	gitReadTimeout = 20 * time.Millisecond
}
