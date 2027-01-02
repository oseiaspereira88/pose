//go:build linux

package cli

import (
	"encoding/json"
	"errors"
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
	t.Parallel()
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	dead := gone.Process.Pid
	const parent = 424242
	write := func(dir string) string {
		raw, _ := json.Marshal(batchChildRecord{PID: dead, Start: "1", Parent: parent, Shim: boolRef(true)})
		path := filepath.Join(dir, strconv.Itoa(dead)+".json")
		os.WriteFile(path, raw, 0o644)
		return path
	}
	for name, tc := range map[string]struct {
		cleaned, garbage, stale bool
		wantErr                 string
	}{
		"unconfirmed": {wantErr: "without confirming"},
		"confirmed":   {cleaned: true},
		"unreadable":  {cleaned: true, garbage: true, wantErr: "cannot be read"},
		// Batch round 36, runs Reuse11: a confirmation of another life of
		// the PID proves nothing.
		"stale": {stale: true, wantErr: "without confirming"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			r := &batchChildRegistry{cmds: map[*exec.Cmd]chan struct{}{}}
			r.reset(dir)
			path := write(dir)
			if tc.cleaned {
				os.WriteFile(filepath.Join(dir, posemodel.BatchShimCleanedName(dead)), []byte("cleaned start=1\n"), 0o644)
			}
			if tc.stale {
				os.WriteFile(filepath.Join(dir, posemodel.BatchShimCleanedName(dead)), []byte("cleaned start=0\n"), 0o644)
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

// Batch round 36, runs Unresolved11: a pass whose dispatch left processes it
// could not verify ended returns its own error, so nothing is settled over
// them.
func TestAnUnresolvedPassIsNotSettled(t *testing.T) {
	oldDispatch := batchDispatchChild
	t.Cleanup(func() { batchDispatchChild = oldDispatch })
	root, b, jobs := scheduleBatch(t, "g1")
	batchDispatchChild = func(_, _ string, args ...string) (int, string, string) {
		batchChildren.markUnresolved()
		return 0, `{"members":[]}`, ""
	}
	_, err := dispatchGroupsInParallel(root, root, b, jobs, 2, &hints{})
	if !errors.Is(err, errBatchUnresolved) {
		t.Fatalf("Unresolved11: the pass ended with %v", err)
	}
}

// Batch round 37, runs Proof12: a survivor that already has its own record,
// such as a review shim, keeps it whole.
func TestASurvivorKeepsItsOwnRecord(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	h := processHandle{pid: cmd.Process.Pid, start: processStartTime(cmd.Process.Pid)}
	if err := writeBatchChildRecordValue(dir, batchChildRecord{PID: h.pid, Start: h.start, Parent: 7, Shim: boolRef(true)}); err != nil {
		t.Fatal(err)
	}
	r := &batchChildRegistry{dir: dir}
	if r.recordSurvivors([]processHandle{h}) {
		t.Fatal("fixture: the survivor was not alive")
	}
	raw, _ := os.ReadFile(filepath.Join(dir, strconv.Itoa(h.pid)+".json"))
	var rec batchChildRecord
	if json.Unmarshal(raw, &rec) != nil || rec.Shim == nil || !*rec.Shim || rec.Parent != 7 {
		t.Fatalf("Proof12: the survivor's own record was replaced: %s", raw)
	}
}

func boolRef(b bool) *bool { return &b }
