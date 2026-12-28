package settings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingsPublicationConflict(t *testing.T) {
	for _, persistent := range []bool{false, true} {
		t.Run(map[bool]string{false: "retry", true: "bounded"}[persistent], func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, SettingsPolicyFile)
			changed := []byte(`{"schema_version":1,"values":{"machine.jobs":3}}`)
			conflict := errors.New("concurrent writer")
			locked := false
			attempts := 0
			d := Disk{Root: root, PolicyDir: func() string { return "." }, Conflict: conflict,
				Lock: func(root, name string) (func(), error) {
					if locked || name != "settings.lock" {
						t.Fatal(name)
					}
					locked = true
					return func() { locked = false }, nil
				},
				OpenDir: func(root, rel string, create bool) (*os.Root, error) {
					if !locked {
						t.Fatal("read outside lock")
					}
					return os.OpenRoot(root)
				},
				Read: func(dir *os.Root, name string, limit int64) ([]byte, fs.FileInfo, bool, error) {
					if name != SettingsPolicyFile || limit != MaxBytes {
						t.Fatal(name, limit)
					}
					info, err := dir.Stat(name)
					if os.IsNotExist(err) {
						return nil, nil, false, nil
					}
					if err != nil {
						return nil, nil, false, err
					}
					raw, err := dir.ReadFile(name)
					return raw, info, true, err
				},
				Publish: func(dir *os.Root, name string, data []byte, mode fs.FileMode, prior []byte, exists bool) error {
					attempts++
					if !locked || name != SettingsPolicyFile {
						t.Fatal("bad publication")
					}
					if attempts == 1 {
						if exists || len(prior) != 0 || mode != 0644 {
							t.Fatal("wrong creation expectation")
						}
						if err := dir.WriteFile(name, changed, 0600); err != nil {
							t.Fatal(err)
						}
						return conflict
					}
					info, err := dir.Stat(name)
					if err != nil || !exists || string(prior) != string(changed) || mode != info.Mode().Perm() {
						t.Fatal("stale retry", mode)
					}
					if persistent {
						return conflict
					}
					return dir.WriteFile(name, data, mode)
				},
			}
			err := d.Update(func(s ProjectSettings) ProjectSettings {
				return s.WithValue(SettingGatesMode, json.RawMessage(`"deferred"`))
			})
			if locked {
				t.Fatal("lock leaked")
			}
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if persistent {
				if attempts != 8 || err == nil || !strings.Contains(err.Error(), "kept changing") || string(raw) != string(changed) {
					t.Fatal(attempts, err, string(raw))
				}
				return
			}
			if attempts != 2 || err != nil {
				t.Fatal(attempts, err)
			}
			got, err := Decode(raw)
			if err != nil {
				t.Fatal(err)
			}
			for key, want := range map[string]string{SettingMachineJobs: "3", SettingGatesMode: "deferred"} {
				if value, err := got.Resolve(key); err != nil || value.Value != want {
					t.Fatal(value, err)
				}
			}
		})
	}
}
