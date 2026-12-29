package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 31, Timing and Lookup: the open-batch advice comes before the
// settings are written, so a write that fails still carries it, and an
// unreadable batch record is reported as an unknown state, in text and JSON.
func TestTheOpenBatchAdviceComesBeforeTheWrite(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root writes through a read-only directory")
	}
	root := settingsBatchFixture(t)
	if err := saveBatch(root, &reviewBatch{Schema: reviewBatchSchema, ID: "b1", State: "open"}); err != nil {
		t.Fatal(err)
	}
	policy := filepath.Join(root, ".pose", "policy")
	os.Chmod(policy, 0o555)
	t.Cleanup(func() { os.Chmod(policy, 0o755) })
	code, out := invokeBatchSettings(t, root, "set", "work.max_parallel_specs", "3", "--apply")
	if code == 0 || !strings.Contains(out, "review batch b1 is open") {
		t.Fatalf("Timing: the advice did not precede the failed write: %d %s", code, out)
	}
	os.Chmod(policy, 0o755)
	dir, _ := batchGitDir(root)
	os.WriteFile(batchRecordPath(dir, "b1"), []byte("{not a record"), 0o644)
	code, out = invokeBatchSettings(t, root, "set", "work.max_parallel_specs", "3", "--apply", "--json")
	if code != 0 || !strings.Contains(out, `"warning"`) || !strings.Contains(out, "is unknown") {
		t.Fatalf("Lookup: an unreadable batch record was not reported: %d %s", code, out)
	}
}

// Batch round 31, Policy: adding or removing an identity writes
// actions.json, which is in the policy an open batch's runs were dispatched
// under, so it says what that costs the batch.
func TestAnIdentityChangeWarnsAboutAnOpenBatch(t *testing.T) {
	keygen := sshKeygenOrSkip(t)
	root := identityFixture(t)
	key := newSSHKeyFile(t, keygen)
	if err := saveBatch(root, &reviewBatch{Schema: reviewBatchSchema, ID: "b1", State: "open"}); err != nil {
		t.Fatal(err)
	}
	code, out := runPose(t, root, "identity", "add", "--key", key+".pub", "--role", "maintainer", "--apply")
	if code != 0 || !strings.Contains(out, "review batch b1 is open") {
		t.Fatalf("Policy: identity add: %d %s", code, out)
	}
	code, out = runPose(t, root, "identity", "remove", "human:ada.lovelace", "--apply")
	if !strings.Contains(out, "review batch b1 is open") {
		t.Fatalf("Policy: identity remove: %d %s", code, out)
	}
}
