package pose

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 32, Reason6: a declined carry-over says its own cause: a
// shallow history is said as such, and a full history that fails a later
// step is not blamed on the history, nor either on the scope's movement.
func TestADeclinedCarryOverSaysItsCause(t *testing.T) {
	root, git := specNeedRepo(t)
	head := git("rev-parse", "HEAD")
	bundle := ReviewBundle{BundleID: "rvb-0000000000000001", Payload: ReviewBundlePayload{
		Scope:   ReviewBundleScope{Ref: "spec:alpha"},
		Subject: ReviewBundleSubject{Head: head, Attribution: []ReviewBundlePathAttribution{{Path: "lib/a.go"}}},
	}}
	shallow := filepath.Join(t.TempDir(), "shallow")
	if out, err := exec.Command("git", "clone", "-q", "--depth", "1", "file://"+root, shallow).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v %s", err, out)
	}
	ok, why := approvalEvidenceFor((ProjectRead{Root: shallow})).approvalCarriesHereWhy(bundle, bundle, "")
	if ok || !strings.Contains(why, "shallow") {
		t.Fatalf("Reason6: a shallow history was not named: %v %q", ok, why)
	}
	ok, why = approvalEvidenceFor((ProjectRead{Root: root})).approvalCarriesHereWhy(bundle, bundle, "")
	if ok || why == "" || strings.Contains(why, "shallow") || strings.Contains(why, "moved since") {
		t.Fatalf("Reason6: a full history's refusal was misattributed: %v %q", ok, why)
	}
}
