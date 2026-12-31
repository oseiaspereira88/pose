package pose

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestReviewPrivatePlacement(t *testing.T) {
	root := layoutFixture(t)
	s := ProjectRead{Root: root}
	git := func(args ...string) string { return runStateTestGit(t, root, args...) }
	for _, name := range []string{".gitignore", ".gitattributes"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), raw, 0644); err != nil {
			t.Fatal(err)
		}
	}
	const secret = "synthetic-private-reference"
	digest, err := saveReviewSession(s.Root, secret)
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(root, reviewPrivateDir, digest[7:]+".session")
	before, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	private := []string{"private-evidence/local-log", ".locks/current", "keys/local.key", "runtime/one.pem", "runtime/one.lock"}
	for _, rel := range private[:2] {
		storageFixture(t, root, rel, secret)
	}
	git("add", ".")
	if out := git("ls-files", "--", reviewPrivateDir, ".pose/private-evidence", ".pose/.locks", ".pose/keys", ".pose/runtime"); out != "" {
		t.Fatal("private files staged")
	}
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "test")
	other := filepath.Join(t.TempDir(), "other")
	git("worktree", "add", "-q", "--detach", other, "HEAD")
	if _, err := readReviewSession(other, digest); err == nil {
		t.Fatal("worktree inherited a session")
	}
	if _, err := os.Stat(filepath.Join(other, reviewPrivateDir)); !os.IsNotExist(err) {
		t.Fatal("read populated private state")
	}
	plan, err := LayoutFor(s).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LayoutFor(s).ApplyLayoutMigration(plan.Digest); err != nil {
		t.Fatal(err)
	}
	if got, err := readReviewSession(s.Root, digest); err != nil || got != secret {
		t.Fatal("lost original session", err)
	}
	after, err := os.Stat(name)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("session moved or rewritten")
	}
	for _, rel := range private[2:] {
		storageFixture(t, root, rel, secret)
	}
	if out := git("ls-files", "--others", "--exclude-standard", "--", ".pose/keys", ".pose/runtime"); out != "" {
		t.Fatal("secrets or locks not ignored")
	}
	report, err := InventoryStorage(t.Context(), root, StorageOptions{Analyze: true})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal([]any{plan, report})
	if err != nil || strings.Contains(string(raw), secret) || strings.Contains(string(raw), digest[7:]) || strings.Contains(string(raw), "local-log") {
		t.Fatal("private data in report")
	}
	git("add", "-f", "--", reviewPrivateDir, ".pose/private-evidence", ".pose/.locks", ".pose/keys", ".pose/runtime")
	if _, err := readReviewSession(s.Root, digest); !errors.Is(err, errReviewPrivate) {
		t.Fatal("accepted tracked session")
	}
	archive := git("archive", strings.TrimSpace(git("write-tree")))
	if strings.Contains(archive, secret) || strings.Contains(archive, "local-log") || strings.Contains(archive, digest[7:]) {
		t.Fatal("private state exported")
	}
	for _, rel := range append(private, "review-private/local-log") {
		for _, obs := range []ObservedPath{{Path: ".pose/" + rel}, {Action: "renamed", OldPath: ".pose/" + rel, NewPath: "public"}} {
			graph := DeliveryIntegrityGraph{ChangeSets: []ChangeSet{{Spec: "test", Paths: []ObservedPath{obs}}}}
			subject, excluded, blockers, err := bundleViewFor(s).reviewBundleSubject(ScopeRef{Kind: "spec", Slug: "test"}, []ReviewPlanComponent{{}}, graph, nil)
			if !errors.Is(err, errReviewPrivate) || len(subject.Entries)+len(excluded)+len(blockers) != 0 {
				t.Fatal("private review input disclosed", rel)
			}
		}
	}
}

func TestReviewPrivatePlacementAccess(t *testing.T) {
	for _, problem := range []string{"mode", "directory", "ignore", "alias", "symlink", "swap"} {
		t.Run(problem, func(t *testing.T) {
			s := ProjectRead{Root: t.TempDir()}
			digest, err := saveReviewSession(s.Root, "synthetic")
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(s.Root, reviewPrivateDir)
			name := filepath.Join(dir, digest[7:]+".session")
			switch problem {
			case "mode", "directory":
				if runtime.GOOS == "windows" {
					t.Skip("Unix modes")
				}
				if problem == "mode" {
					err = os.Chmod(name, 0644)
				} else {
					err = os.Chmod(dir, 0755)
				}
			case "alias":
				if runtime.GOOS == "windows" {
					t.Skip("Unix link count")
				}
				err = os.Link(name, filepath.Join(s.Root, "alias"))
			case "symlink":
				if err = os.Rename(name, name+".original"); err == nil {
					err = os.Symlink(name+".original", name)
				}
			case "ignore":
				err = os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("!\n"), 0600)
			case "swap":
				restore := InterleaveInstanceDirCheck(func(comp string) {
					if comp == "review-private" {
						if err := os.Rename(dir, dir+".original"); err != nil {
							t.Fatal(err)
						}
						if err := os.Symlink(dir+".original", dir); err != nil {
							t.Fatal(err)
						}
					}
				})
				defer restore()
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := readReviewSession(s.Root, digest); !errors.Is(err, errReviewPrivate) {
				t.Fatal("unsafe resume", err)
			}
			if _, err := saveReviewSession(s.Root, "synthetic"); !errors.Is(err, errReviewPrivate) {
				t.Fatal("unsafe overwrite", err)
			}
		})
	}
}

func TestReviewPrivatePlacementConcurrent(t *testing.T) {
	s := ProjectRead{Root: t.TempDir()}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := saveReviewSession(s.Root, "synthetic"); err != nil && !errors.Is(err, errReviewPrivate) {
				t.Error(err)
			}
			if _, err := (DelegationActivity{Root: s.Root}).DelegationPrivateDir("supervisors"); err != nil && !errors.Is(err, errReviewPrivate) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got, err := readReviewSession(s.Root, digestBytes([]byte("synthetic"))); err != nil || got != "synthetic" {
		t.Fatal("no intact session after concurrent creation", err)
	}
	if _, err := (DelegationActivity{Root: s.Root}).DelegationPrivateDir("../outside"); err == nil {
		t.Fatal("unconfined subdirectory")
	}
}
