package cli

import (
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPatchExternalPublication(t *testing.T) {
	for _, missing := range []bool{false, true} {
		root, _ := installFreshInstance(t)
		withCommitIdentity(t, root)
		groupGit(t, root, "add", "-A")
		groupGit(t, root, "commit", "--allow-empty", "-qm", "fixture", "-m", "POSE-Spec: alpha")
		dir := filepath.Join(t.TempDir(), "git")
		if !missing {
			if err := os.Mkdir(dir, 0755); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("XDG_CONFIG_HOME", filepath.Dir(dir))
		if code, out := runPose(t, root, "index"); code != 0 {
			t.Fatal(out)
		}
		store := posemodel.Store{Root: root}
		before := posemodel.IndexReads(store).ReadIndexGeneration()
		if before.Status != posemodel.IndexGenerationCurrent {
			t.Fatal(before.Status)
		}
		if _, out := runPose(t, root, "new-spec", "alpha"); !strings.Contains(out, "alpha") {
			t.Fatal(out)
		}
		touched := false
		saved := posemodel.IndexPublishFault
		t.Cleanup(func() { posemodel.IndexPublishFault = saved })
		posemodel.IndexPublishFault = func(phase string) error {
			if phase != "before-commit" {
				return nil
			}
			touched = true
			time.Sleep(15 * time.Millisecond)
			if err := os.MkdirAll(dir, 0755); err != nil {
				return err
			}
			attr := filepath.Join(dir, "attributes")
			if err := os.WriteFile(attr, []byte("* -diff\n"), 0644); err != nil {
				return err
			}
			if err := os.Remove(attr); err != nil {
				return err
			}
			if missing {
				return os.Remove(dir)
			}
			return nil
		}
		code, out := runPose(t, root, "index")
		posemodel.IndexPublishFault = saved
		after := posemodel.IndexReads(store).ReadIndexGeneration()
		if !touched || code == 0 || !strings.Contains(out, "attribute source") || after.Descriptor.GenerationID != before.Descriptor.GenerationID {
			t.Fatalf("missing=%v touched=%v code=%d %.850s", missing, touched, code, out)
		}
	}
}
