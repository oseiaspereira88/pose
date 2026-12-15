package cli

import (
	"errors"
	"strings"
	"testing"
)

// TestDoctorSaysWhoElseMayWriteInTheInstance covers batch round 47,
// relocation Win26: where another account may write in .pose/, which the
// Windows publication trusts no one does, pose doctor warns and names it;
// where no one may, it says nothing.
func TestDoctorSaysWhoElseMayWriteInTheInstance(t *testing.T) {
	root := closeoutPolicyCLIFixture(t, "always", "never")
	orig := instanceWritableByOthers
	t.Cleanup(func() { instanceWritableByOthers = orig })
	instanceWritableByOthers = func(string) (string, error) { return "S-1-5-11", nil }
	if _, out := runPose(t, root, "doctor"); !strings.Contains(out, ".pose/ is writable by S-1-5-11") {
		t.Fatalf("Win26: another writer was not said: %s", out)
	}
	instanceWritableByOthers = func(string) (string, error) { return "", errors.New("access denied") }
	if _, out := runPose(t, root, "doctor"); !strings.Contains(out, "who may write in .pose/ cannot be read: access denied") {
		t.Fatalf("Win26: an unreadable DACL was not said: %s", out)
	}
	instanceWritableByOthers = func(string) (string, error) { return "", nil }
	if _, out := runPose(t, root, "doctor"); strings.Contains(out, "instance.write-access") || strings.Contains(out, "is writable by") {
		t.Fatalf("Win26: a private instance was warned about: %s", out)
	}
}
