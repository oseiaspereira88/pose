package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// migrateTransferFixture moves a layout-1 fixture to layout 2 and commits it.
func migrateTransferFixture(t *testing.T, root, projectID string) {
	t.Helper()
	moves := []string{"specs", "roadmaps", "policy"}
	targets := make([]string, len(moves))
	for i, name := range moves {
		targets[i] = InstanceSpellings(name)[1]
	}
	project := `{"schema_version":2,"project_id":"` + projectID + `","layout_version":2}` + "\n"
	for i, name := range moves {
		to := filepath.Join(root, filepath.FromSlash(targets[i]))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(root, ".pose", name), to); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".pose/project.json"), []byte(project), 0o644); err != nil {
		t.Fatal(err)
	}
	runTransferGit(t, root, "add", "-A")
	runTransferGit(t, root, "commit", "-q", "-m", "layout 2")
}

// A plan names each project's paths in that project's own layout, so a
// transfer applies, is interrupted and resumes where any of them is on
// layout 2, and leaves nothing behind in the layout-1 directories.
func TestSpecTransferAppliesInEveryLayout(t *testing.T) {
	t.Setenv("POSE_DEFAULT_PROJECT_ID", "")
	t.Setenv("POSE_PROJECT_ROOTS", "")
	for name, migrated := range map[string][]string{
		"all":         {"proj.source", "proj.destination", "proj.consumer"},
		"source":      {"proj.source"},
		"destination": {"proj.destination"},
		"consumer":    {"proj.consumer"},
	} {
		for _, existing := range []bool{true, false} {
			for _, interrupt := range []string{"", "planned", "prepared", "source-retired"} {
				label := name + "/new/" + interrupt
				if existing {
					label = name + "/existing/" + interrupt
				}
				t.Run(label, func(t *testing.T) {
					resolver, source, destination, consumer, _ := setupSiblingTransferFixture(t)
					roots := map[string]string{"proj.source": source, "proj.destination": destination, "proj.consumer": consumer}
					roadmap := "---\nslug: consumer-roadmap\nstatus: active\n---\n## Milestone: build\n- specs: xref:proj.source/spec:source-task\n"
					if err := os.WriteFile(filepath.Join(consumer, ".pose/roadmaps/consumer-roadmap.md"), []byte(roadmap), 0o644); err != nil {
						t.Fatal(err)
					}
					runTransferGit(t, consumer, "add", "-A")
					runTransferGit(t, consumer, "commit", "-q", "-m", "roadmap")
					for _, id := range migrated {
						migrateTransferFixture(t, roots[id], id)
					}
					plan, err := PreviewSpecTransfer(resolver, transferRequest(existing), "2026-09-24")
					if err != nil || len(plan.Blockers) != 0 || len(plan.ImpactedReferences) != 2 {
						t.Fatalf("preview = %+v, %v", plan, err)
					}
					permissions := map[string]bool{"proj.source": true, "proj.destination": true, "proj.consumer": true}
					var hook SpecTransferFailureHook
					if interrupt != "" {
						hook = func(phase string) error {
							if phase == interrupt {
								return specTransferError("injected-interruption")
							}
							return nil
						}
					}
					status, err := ApplySpecTransfer(resolver, plan, plan.Digest, permissions, hook)
					if interrupt != "" {
						if err == nil || !strings.Contains(err.Error(), "injected-interruption") {
							t.Fatalf("interruption = %v", err)
						}
						status, err = ResumeSpecTransfer(resolver, "proj.consumer", plan.OperationID, permissions, nil)
					}
					if err != nil || status.Phase != "activated" {
						t.Fatalf("status = %+v, %v", status, err)
					}
					resolved := resolver.Resolve("proj.source", plan.Source.String())
					if !resolved.Resolved || !resolved.Redirected || *resolved.CanonicalIdentity != plan.Destination {
						t.Fatalf("redirect = %+v", resolved)
					}
					for _, id := range migrated {
						for _, old := range []string{"specs", "roadmaps", "transfers"} {
							if _, err := os.Lstat(filepath.Join(roots[id], ".pose", old)); !os.IsNotExist(err) {
								t.Fatalf("%s left a layout-1 %s: %v", id, old, err)
							}
						}
					}
				})
			}
		}
	}
}

// A resumed transfer accepts the destination it created, and no other file
// that took the identity meanwhile.
func TestSpecTransferResumeRefusesAForeignDestination(t *testing.T) {
	t.Setenv("POSE_DEFAULT_PROJECT_ID", "")
	t.Setenv("POSE_PROJECT_ROOTS", "")
	for name, change := range map[string]func(path string) error{
		"edited": func(path string) error {
			return os.WriteFile(path, []byte("---\nslug: new-task\nstatus: draft\n---\n"), 0o644)
		},
		"second": func(path string) error {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(filepath.Dir(path), "2026-09-25-new-task.md"), raw, 0o644)
		},
	} {
		t.Run(name, func(t *testing.T) {
			resolver, source, destination, _, _ := setupSiblingTransferFixture(t)
			plan, err := PreviewSpecTransfer(resolver, transferRequest(false), "2026-09-24")
			if err != nil {
				t.Fatal(err)
			}
			permissions := map[string]bool{"proj.source": true, "proj.destination": true, "proj.consumer": true}
			if _, err := ApplySpecTransfer(resolver, plan, plan.Digest, permissions, func(phase string) error {
				if phase == "prepared" {
					return specTransferError("injected-interruption")
				}
				return nil
			}); err == nil {
				t.Fatal("expected the injected interruption")
			}
			if err := change(filepath.Join(destination, filepath.FromSlash(plan.DestinationPath))); err != nil {
				t.Fatal(err)
			}
			if _, err := ResumeSpecTransfer(resolver, "proj.source", plan.OperationID, permissions, nil); err == nil || !strings.Contains(err.Error(), "destination-identity-conflict") {
				t.Fatalf("resume = %v", err)
			}
			raw, err := os.ReadFile(filepath.Join(source, filepath.FromSlash(plan.SourcePath)))
			if err != nil || digestHex(raw) != plan.SourceDigest {
				t.Fatalf("the source changed: %v", err)
			}
		})
	}
}
