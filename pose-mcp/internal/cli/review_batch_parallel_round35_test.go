//go:build linux

package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 35, runs Proof10 and Slot10: a review process a lost dispatch
// left is released only once it confirmed its run's processes ended; an
// ended one without that confirmation, or a record that cannot be read,
// stays and stops admission.
func TestALeftShimIsReleasedOnlyWithItsCleanupConfirmed(t *testing.T) {
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	dead := gone.Process.Pid
	const parent = 424242
	write := func(dir string) string {
		raw, _ := json.Marshal(batchChildRecord{PID: dead, Start: "1", Parent: parent})
		path := filepath.Join(dir, strconv.Itoa(dead)+".json")
		os.WriteFile(path, raw, 0o644)
		return path
	}
	for name, tc := range map[string]struct {
		cleaned, garbage bool
		wantErr          string
	}{
		"unconfirmed": {wantErr: "without confirming"},
		"confirmed":   {cleaned: true},
		"unreadable":  {cleaned: true, garbage: true, wantErr: "cannot be read"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			r := &batchChildRegistry{cmds: map[*exec.Cmd]chan struct{}{}}
			r.reset(dir)
			path := write(dir)
			if tc.cleaned {
				os.WriteFile(filepath.Join(dir, posemodel.BatchShimCleanedName(dead)), []byte("cleaned\n"), 0o644)
			}
			if tc.garbage {
				path = filepath.Join(dir, "99.json")
				os.WriteFile(path, []byte("{"), 0o644)
			}
			err := r.awaitLeftProcesses(parent)
			if tc.wantErr == "" {
				if err != nil || r.hasUnresolved() {
					t.Fatalf("a confirmed shim was not released: %v", err)
				}
				if _, serr := os.Lstat(path); serr == nil {
					t.Fatal("the confirmed record stayed")
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || !r.hasUnresolved() {
				t.Fatalf("Proof10/Slot10: %s was released: %v", name, err)
			}
			if _, serr := os.Lstat(path); serr != nil {
				t.Fatal("Proof10: the unresolved record was removed")
			}
		})
	}
}
