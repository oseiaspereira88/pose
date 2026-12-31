package pose

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// POSE_TEST_NO_LINK_ROOT selects a real volume without hard links. The same
// cases run in ordinary CI with only the link-aside operation faulted.
func TestStorageProofNativeRecovery(t *testing.T) {
	if stage := os.Getenv("POSE_TEST_R2_STOP"); stage != "" {
		stop := func(at string) {
			if at == stage {
				os.Exit(73)
			}
		}
		PublishSyncHook = func(kind, path string) error { stop(kind); return nil }
		PublishFault = func(string) error { stop("install"); return nil }
		if stage == "replace" {
			dir, err := os.OpenRoot(".")
			if err != nil {
				t.Fatal(err)
			}
			PublishSyncHook = func(kind, path string) error {
				if kind == "dir" {
					stop("replace")
				}
				return nil
			}
			if err := publishInHeldDir(dir, "object", []byte("next"), 0600); err != nil {
				t.Fatal(err)
			}
			t.Fatal("missed replacement")
		}
		if err := publishPrivateProof("test", "object", []byte("original")); err != nil {
			t.Fatal(err)
		}
		stop("reference")
		t.Fatal("missed stop")
	}
	root := os.Getenv("POSE_TEST_NO_LINK_ROOT")
	if root == "" {
		root = t.TempDir()
		old := heldDirLinkAside
		heldDirLinkAside = func(*os.Root, string) (string, error) { return "", linkUnsupportedForTest() }
		defer func() { heldDirLinkAside = old }()
	} else {
		d, err := os.MkdirTemp(root, "proof-")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(d)
		root = d
		probe := filepath.Join(root, "probe")
		if err := os.WriteFile(probe, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(probe, probe+"-link"); !linkUnsupported(err) {
			t.Fatalf("hard link probe: %v", err)
		} else {
			t.Log(err)
		}
	}
	for _, stage := range []string{"file", "install", "dir", "reference", "replace"} {
		t.Run(stage, func(t *testing.T) {
			d := filepath.Join(root, stage)
			if err := os.Mkdir(d, 0700); err != nil {
				t.Fatal(err)
			}
			if stage == "replace" {
				if err := os.WriteFile(filepath.Join(d, "object"), []byte("previous"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(exe, "-test.run=^TestStorageProofNativeRecovery$")
			cmd.Dir = d
			cmd.Env = append(os.Environ(), "POSE_TEST_R2_STOP="+stage)
			raw, err := cmd.CombinedOutput()
			if err == nil || cmd.ProcessState.ExitCode() != 73 {
				t.Fatalf("%v %s", err, raw)
			}
			target := filepath.Join(d, "object")
			got, err := os.ReadFile(target)
			if stage == "replace" {
				if err != nil || string(got) != "next" {
					t.Fatal(string(got), err)
				}
				backups, err := filepath.Glob(filepath.Join(d, ".object.*.tmp"))
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, name := range backups {
					if raw, err := os.ReadFile(name); err == nil && string(raw) == "previous" {
						found = true
					}
				}
				if !found {
					t.Fatal("no recoverable predecessor")
				}
				if err := publishPrivateProof("retry", target, got); err != nil {
					t.Fatal(err)
				}
				return
			}
			if stage == "file" || stage == "install" {
				if !os.IsNotExist(err) {
					t.Fatal("early publication", err)
				}
			} else if err != nil || string(got) != "original" {
				t.Fatal("partial publication", err)
			}
			if err := publishPrivateProof("retry", target, []byte("original")); err != nil {
				t.Fatal(err)
			}
			if err := publishPrivateProof("other", target, []byte("conflict")); !errors.Is(err, ErrPublishConflict) {
				t.Fatal(err)
			}
		})
	}
	for _, stage := range []string{"file", "install", "dir", "corrupt", "success"} {
		t.Run("replace-"+stage, func(t *testing.T) {
			dir, err := os.OpenRoot(root)
			if err != nil {
				t.Fatal(err)
			}
			defer dir.Close()
			name := "result-" + stage
			target := filepath.Join(root, name)
			old := bytes.Repeat([]byte("prior"), 20000)
			if err := dir.WriteFile(name, old, 0600); err != nil {
				t.Fatal(err)
			}
			fault := func(kind string) error {
				if kind == stage {
					return errors.New("injected " + stage)
				}
				return nil
			}
			PublishSyncHook = func(kind, path string) error { return fault(kind) }
			PublishFault = func(string) error { return fault("install") }
			beforeHeldDirVerify = func(dir *os.Root, name string) {
				if stage == "corrupt" {
					if err := dir.WriteFile(name, []byte("damaged"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			defer func() { PublishFault = nil; PublishSyncHook = nil; beforeHeldDirVerify = nil }()
			data := []byte("updated")
			out, err := ValidationOutput(data, true).PromoteValidation(NativeFiles(), dir, target, data)
			if (stage == "success") != (err == nil) || out.Complete != (err == nil) {
				t.Fatal(out, err)
			}
			if stage == "success" {
				old = data
			}
			if got, err := dir.ReadFile(name); err != nil || !bytes.Equal(got, old) {
				t.Fatal("wrong generation", len(got), err)
			}
		})
	}
	for _, other := range []string{"first", "other"} {
		t.Run("race-"+other, func(t *testing.T) {
			target := filepath.Join(root, "winner-"+other)
			ready := make(chan struct{}, 2)
			start := make(chan struct{})
			PublishFault = func(string) error { ready <- struct{}{}; <-start; return nil }
			defer func() { PublishFault = nil }()
			results := make(chan error, 2)
			for _, v := range []string{"first", other} {
				go func() { results <- publishPrivateProof(v, target, []byte(v)) }()
			}
			for range 2 {
				select {
				case <-ready:
				case err := <-results:
					close(start)
					t.Fatal("not staged", err)
				}
			}
			close(start)
			a, b := <-results, <-results
			if other == "first" {
				if a != nil || b != nil {
					t.Fatal(a, b)
				}
			} else if (a == nil) == (b == nil) || !errors.Is(errors.Join(a, b), ErrPublishConflict) {
				t.Fatal(a, b)
			}
			if got, err := os.ReadFile(target); err != nil || string(got) != "first" && string(got) != other {
				t.Fatal(string(got), err)
			}
		})
	}
}

func TestStorageProofLastCheck(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "result")
	if err := os.WriteFile(target, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	PublishBeforeReplace = func(name string) {
		if err := os.Rename(name, name+".prior"); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte("new"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	defer func() { PublishBeforeReplace = nil }()
	out, err := publishProof(NativeFiles(), "test", target, []byte("ours"), ExpectBytes([]byte("old"), true))
	if !errors.Is(err, ErrPublishConflict) || out.Complete {
		t.Fatal(out, err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "new" {
		t.Fatal(string(got), err)
	}
}

func TestStorageProofRetrySync(t *testing.T) {
	target := filepath.Join(t.TempDir(), "record")
	raw := []byte("same")
	if err := publishPrivateProof("test", target, raw); err != nil {
		t.Fatal(err)
	}
	PublishSyncHook = func(kind, path string) error {
		if kind == "file" {
			return errors.New("cannot confirm existing proof")
		}
		return nil
	}
	defer func() { PublishSyncHook = nil }()
	if err := publishPrivateProof("test", target, raw); !errors.Is(err, ErrPublishUnsynced) {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, raw) {
		t.Fatal(got, err)
	}
}

func TestStorageProofPreview(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "proof")
	ref := filepath.Join(root, "ref")
	preview := NewPreviewFiles(time.Now())
	data := []byte("object")
	PublishSyncHook = func(kind, path string) error { t.Fatal("native sync during preview", kind, path); return nil }
	defer func() { PublishSyncHook = nil }()
	if _, err := publishProof(preview, "test", target, data, PublishExpectation{Mode: ExpectAbsent}); err != nil {
		t.Fatal(err)
	}
	var inputs proofInputs
	if err := inputs.pin(preview, target, data); err != nil {
		t.Fatal(err)
	}
	if _, err := publishProof(preview, "test", ref, []byte("proof"), inputs.bind(PublishExpectation{Mode: ExpectAbsent})); err != nil {
		t.Fatal(err)
	}
	if got, err := preview.ReadFile(ref); err != nil || string(got) != "proof" {
		t.Fatal(string(got), err)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatal("escaped preview", entries, err)
	}
}
