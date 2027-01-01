package pose

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// sourceBytes digests every file, mode and link of a project, .git included.
func sourceBytes(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		content := ""
		if info.Mode().IsRegular() {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			content = fmt.Sprintf("%x", sha256.Sum256(raw))
		}
		rel, _ := filepath.Rel(root, path)
		out[rel] = info.Mode().String() + " " + content
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// Proving a source runs the source's own closeout reader, whose types also
// write. Nothing it does may leave a trace in the other project, a dead
// delegated run that a local reader would record as stalled included.
func TestFederatedAcceptanceLeavesTheSourceUntouched(t *testing.T) {
	parent := t.TempDir()
	source, trust := federatedTestComposedRoadmapSource(t, "source")
	federatedTestWrite(t, parent, ".pose/roadmaps/program.md", "---\nslug: program\nstatus: active\nconsumes: xref:source/roadmap:component\n---\n")
	raw, err := json.Marshal(FederatedRoadmapPolicy{SchemaVersion: FederatedRoadmapPolicySchemaVersion, Enabled: true, AdoptedAt: "2026-09-24", TrustedProjects: map[string]FederatedProjectTrust{"source": trust}})
	if err != nil {
		t.Fatal(err)
	}
	federatedTestWrite(t, parent, ".pose/policy/federation.json", string(raw))
	plantDeadDelegation(t, source)
	before := sourceBytes(t, source)
	resolver := federatedTestResolver("coordinator", "source", parent, source)
	store := ProjectRead{Root: parent}
	if report, err := AcceptanceFor(store).FederatedRoadmapAcceptance("coordinator", "program", resolver); err != nil || !report.Ready {
		t.Fatalf("report = %+v, %v", report, err)
	}
	if _, err := Closeouts(store).GetCloseoutStateWithFederatedAcceptance("roadmap:program", "coordinator", resolver); err != nil {
		t.Fatal(err)
	}
	consumed := resolver.Resolve("coordinator", "xref:source/roadmap:component")
	if closed, reason := AggregateFor(store).AggregateDependencyClosed(resolver, "coordinator", consumed); !closed {
		t.Fatal(reason)
	}
	after := sourceBytes(t, source)
	if !maps.Equal(before, after) {
		for path, state := range after {
			if before[path] != state {
				t.Errorf("the source changed at %s", path)
			}
		}
		for path := range before {
			if _, kept := after[path]; !kept {
				t.Errorf("the source lost %s", path)
			}
		}
	}
	// The same marker does make a local listing write, so the comparison is
	// able to see it.
	if runs, _, err := (DelegationActivity{Root: source}).ListDelegationActive(); err != nil || len(runs) != 1 || runs[0].StalledAt == "" {
		t.Fatalf("the planted run is not a stalled one: %+v, %v", runs, err)
	}
	if maps.Equal(after, sourceBytes(t, source)) {
		t.Fatal("the local listing recorded nothing")
	}
}

func plantDeadDelegation(t *testing.T, root string) {
	t.Helper()
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Skip(err)
	}
	owner := StartLockOwner{SchemaVersion: StartLockOwnerSchemaVersion, Resource: "delegate:x", Worktree: root, Operation: "pose delegate review", PID: os.Getpid()}
	owner.Host, _ = os.Hostname()
	identifyStartLockProcess(&owner)
	owner.PID = dead.Process.Pid
	old := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
	marker := DelegationActiveRun{SchemaVersion: 1, AttemptID: "rat-" + strings.Repeat("e", 64), RunToken: strings.Repeat("f", 32), Purpose: DelegationPurposeReview, Agent: "fake", Scope: "spec:provider", BundleID: "rvb-00000000000000a3", StartedAt: old, Owner: owner, HeartbeatAt: old, HeartbeatEvery: 10}
	dir, err := resolveDelegationActiveDir(root, true)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(marker)
	if err := os.WriteFile(filepath.Join(dir, marker.AttemptID+".json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}
