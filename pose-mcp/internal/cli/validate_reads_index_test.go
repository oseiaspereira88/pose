package cli

import (
	"bytes"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	valcap "github.com/harne8/pose-mcp/internal/validate"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// staleIndexRepo is a repository whose index holds a stale stat cache for a
// file whose content did not change, so any read that refreshes the index
// would write it back.
func staleIndexRepo(t *testing.T) (string, []byte) {
	t.Helper()
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	if err := os.MkdirAll(filepath.Join(root, ".pose", "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"a.txt", ".pose/specs/2026-11-26-alpha.md"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "-A")
	git("commit", "-q", "-m", "init")
	later := time.Now().Add(2 * time.Second)
	for _, f := range []string{"a.txt", ".pose/specs/2026-11-26-alpha.md"} {
		if err := os.Chtimes(filepath.Join(root, f), later, later); err != nil {
			t.Fatal(err)
		}
	}
	index, err := os.ReadFile(filepath.Join(root, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	return root, index
}

// Spec pose-validate-reads-leave-the-index-alone R1, R2: the reads validate,
// check and report make leave a stale index byte-identical, and still answer
// that nothing changed.
func TestValidationReadsLeaveTheIndexAlone(t *testing.T) {
	t.Parallel()
	root, before := staleIndexRepo(t)
	if !validationCheckout(root).Clean() {
		t.Fatal("a stat-only change made the work tree dirty")
	}
	sel, err := validationCheckout(root).ChangedScopeWith("HEAD", "", nil, valcap.ModuleMetadata{})
	if err != nil || len(sel.Changed) != 0 {
		t.Fatalf("the scope diff against the work tree: %v %v", sel.Changed, err)
	}
	if files, err := reportChangedFiles(root, "HEAD"); err != nil || len(files) != 0 {
		t.Fatalf("report listed a stat-only change: %v", files)
	}
	if got := (&nativeChecker{root: root}).readyTransitionCandidates(); len(got) != 0 {
		t.Fatalf("the ready transition read listed a stat-only change: %v", got)
	}
	after, err := os.ReadFile(filepath.Join(root, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("a validation read rewrote .git/index")
	}
}

// Spec pose-validate-reads-leave-the-index-alone R3: while those reads run
// concurrently, a reader watching .git/index never sees it change.
func TestConcurrentValidationReadsNeverChangeTheIndex(t *testing.T) {
	t.Parallel()
	root, before := staleIndexRepo(t)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				validationCheckout(root).Clean()
				_, _ = validationCheckout(root).ChangedScopeWith("HEAD", "", nil, valcap.ModuleMetadata{})
				_, _ = reportChangedFiles(root, "HEAD")
				(&nativeChecker{root: root}).readyTransitionCandidates()
				// The review history reader runs concurrently too (review
				// round 1, N5).
				_, _ = posemodel.ReviewRuns(posemodel.Store{Root: root}).ReviewRunHistoryFindings()
			}
		}()
	}
	changed := make(chan string, 1)
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			now, err := os.ReadFile(filepath.Join(root, ".git", "index"))
			if err == nil && !bytes.Equal(before, now) {
				changed <- "the index changed while validation reads ran"
				return
			}
			if _, err := os.Lstat(filepath.Join(root, ".git", "index.lock")); err == nil {
				changed <- "a validation read took the index lock"
				return
			}
		}
	}()
	wg.Wait()
	close(stop)
	select {
	case why := <-changed:
		t.Fatal(why)
	default:
	}
}

// Review round 2, N11: without an index file the reads still answer: the
// untracked spec is a ready-transition candidate and the report lists it.
func TestValidationReadsAnswerWithoutAnIndex(t *testing.T) {
	t.Parallel()
	root, _ := staleIndexRepo(t)
	if err := os.Remove(filepath.Join(root, ".git", "index")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "specs", "2026-11-26-beta.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range (&nativeChecker{root: root}).readyTransitionCandidates() {
		if strings.HasSuffix(c, "2026-11-26-beta.md") {
			found = true
		}
	}
	if !found {
		t.Fatal("the ready transition read lost the new spec without an index")
	}
	if files, err := reportChangedFiles(root, ""); err != nil || len(files) == 0 {
		t.Fatal("report listed nothing without an index")
	}
	if _, err := validationCheckout(root).ChangedScopeWith("HEAD", "", nil, valcap.ModuleMetadata{}); err != nil {
		t.Fatalf("scope selection failed without an index: %v", err)
	}
}

// Spec pose-validate-read-only-index-followups R2: a failed index read is
// reported with its cause by the check, scope selection and the report.
func TestAFailedIndexReadIsReported(t *testing.T) {
	t.Parallel()
	root, _ := staleIndexRepo(t)
	index := filepath.Join(root, ".git", "index")
	if err := os.Remove(index); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(index, 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	checker := &nativeChecker{root: root, mode: "strict", locale: localeEN, stdout: &out}
	checker.readyTransitionCandidates()
	if checker.errors == 0 || !strings.Contains(out.String(), "cannot be listed") {
		t.Fatalf("the check dropped a failed index read: %d %s", checker.errors, out.String())
	}
	_, err := validationCheckout(root).ChangedScopeWith("HEAD", "", nil, valcap.ModuleMetadata{})
	if err == nil || strings.Contains(err.Error(), "revision unknown?") || !strings.Contains(err.Error(), "index") {
		t.Fatalf("scope selection mislabelled a failed index read: %v", err)
	}
	if _, err := reportChangedFiles(root, "HEAD"); err == nil {
		t.Fatal("report hid a failed index read")
	}
}

// Review round 1, N1–N2 of spec pose-validate-read-only-index-followups: a
// corrupt index, which git itself refuses, is reported as an index failure
// with what git said, not as an unknown revision.
func TestACorruptIndexIsReportedWithItsCause(t *testing.T) {
	t.Parallel()
	root, _ := staleIndexRepo(t)
	if err := os.WriteFile(filepath.Join(root, ".git", "index"), []byte("not an index at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	checker := &nativeChecker{root: root, mode: "strict", locale: localeEN, stdout: &out}
	checker.readyTransitionCandidates()
	if checker.errors == 0 || !strings.Contains(out.String(), "index") {
		t.Fatalf("the check did not name the corrupt index: %d %s", checker.errors, out.String())
	}
	_, err := validationCheckout(root).ChangedScopeWith("HEAD", "", nil, valcap.ModuleMetadata{})
	if err == nil || strings.Contains(err.Error(), "revision unknown?") || !strings.Contains(err.Error(), "index") {
		t.Fatalf("scope selection mislabelled a corrupt index: %v", err)
	}
	if _, err := reportChangedFiles(root, "HEAD"); err == nil || !strings.Contains(err.Error(), "index") {
		t.Fatalf("report did not name the corrupt index: %v", err)
	}
}

// Review round 2 of spec pose-validate-read-only-index-followups, N12–N16:
// index failures are named in any locale, a revision named after the index
// stays a revision failure, the report states a failure on one line and stays
// silent only outside a repository.
func TestIndexFailuresAreNamedInAnyLocale(t *testing.T) {
	t.Setenv("LC_ALL", "pt_BR.UTF-8")
	t.Setenv("LANGUAGE", "pt_BR")
	root, _ := staleIndexRepo(t)
	if err := os.WriteFile(filepath.Join(root, ".git", "index"), []byte("not an index at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := reportChangedFilesNoted(root, "", localeEN)
	if err == nil || !strings.Contains(err.Error(), "index file") {
		t.Fatalf("a corrupt index in another locale was not named in Git's English words: %v", err)
	}
	if len(files) != 1 || !strings.HasPrefix(files[0], "_The changed files could not be listed") || strings.Contains(files[0], "\n") || strings.Contains(files[0], root) {
		t.Fatalf("the report did not state the failure on one line: %q", files)
	}
	clean, _ := staleIndexRepo(t)
	if _, err := validationCheckout(clean).ChangedScopeWith("feature/index-rework", "", nil, valcap.ModuleMetadata{}); err == nil || !strings.Contains(err.Error(), "revision unknown?") {
		t.Fatalf("a revision named after the index was taken for an index failure: %v", err)
	}
	outside := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(outside))
	if files, err := reportChangedFilesNoted(outside, "", localeEN); err != nil || len(files) != 0 {
		t.Fatalf("a plain report outside a repository was not silent: %q %v", files, err)
	}
	// A failure naming the checkout reaches the versioned report without its
	// absolute path (review round 3, N22).
	if files, err := reportChangedFilesNoted(outside, "HEAD", localeEN); err == nil || len(files) != 1 || strings.Contains(files[0], outside) || !strings.Contains(files[0], "could not be listed") {
		t.Fatalf("the report kept the checkout's path: %q %v", files, err)
	}
}

// Review round 3, N17–N18: a corrupt index is not taken for an unknown
// revision, whatever Git says first, and an unknown revision is found by
// resolving it.
func TestScopeSelectionTellsRevisionsFromIndexFailures(t *testing.T) {
	t.Parallel()
	root, _ := staleIndexRepo(t)
	cmd := exec.Command("git", "-C", root, "config", "diff.dirstat", "bogus")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "index"), []byte("not an index at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := validationCheckout(root).ChangedScopeWith("HEAD", "", nil, valcap.ModuleMetadata{})
	if err == nil || strings.Contains(err.Error(), "revision unknown?") || !strings.Contains(err.Error(), "index file") {
		t.Fatalf("a corrupt index behind a configuration warning: %v", err)
	}
	// A healthy range whose read fails on the index is not an unknown
	// revision: its ends are resolved one by one.
	ranged, _ := staleIndexRepo(t)
	rangedIndex := filepath.Join(ranged, ".git", "index")
	if err := os.Remove(rangedIndex); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(rangedIndex, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := validationCheckout(ranged).ChangedScopeWith("HEAD..HEAD", "", nil, valcap.ModuleMetadata{}); err == nil || strings.Contains(err.Error(), "revision unknown?") {
		t.Fatalf("a healthy range was taken for an unknown revision: %v", err)
	}
	if _, err := validationCheckout(root).ChangedScopeWith("HEAD..nonexistent", "", nil, valcap.ModuleMetadata{}); err == nil || !strings.Contains(err.Error(), "revision unknown?") {
		t.Fatalf("an unknown revision in a range: %v", err)
	}
}

// Review round 4 of spec pose-validate-read-only-index-followups, N23–N27:
// revisions the diff accepts keep their answer, a repository failure keeps
// Git's cause, healthy ranges select, and the report keeps relative names.
func TestScopeSelectionKeepsWhatTheDiffAccepts(t *testing.T) {
	t.Parallel()
	root, _ := staleIndexRepo(t)
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatal(args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	if err := os.WriteFile(filepath.Join(root, "b.txt"), []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "b.txt")
	git("commit", "-q", "-m", "two")
	for _, c := range []struct{ base, head string }{
		{"4b825dc642cb6eb9a060e54bf8d69288fbee4904", "HEAD"},
		{"HEAD^-", ""},
		{"HEAD~1..HEAD", ""},
		{"HEAD~1...HEAD", ""},
	} {
		sel, err := validationCheckout(root).ChangedScopeWith(c.base, c.head, nil, valcap.ModuleMetadata{})
		if err != nil || len(sel.Changed) == 0 {
			t.Fatalf("%s %s: %v %v", c.base, c.head, sel.Changed, err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte("[bad\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := validationCheckout(root).ChangedScopeWith("HEAD", "", nil, valcap.ModuleMetadata{})
	if err == nil || strings.Contains(err.Error(), "revision unknown?") || !strings.Contains(err.Error(), "bad config") {
		t.Fatalf("a broken config lost its cause: %v", err)
	}
}
