package cli

import (
	"bytes"
	"context"
	"errors"
	valcap "github.com/harne8/pose-mcp/internal/validate"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/pose"
)

func TestStorageProducerReport(t *testing.T) {
	t.Parallel()
	root := newGitRepo(t)
	run := func(extra ...string) int {
		return cmdReport(root, append([]string{"--task", "alpha", "--outcome", "pass", "--git-stage"}, extra...), io.Discard, io.Discard)
	}
	for _, bad := range []string{"NaN", "Inf", "-1", "bad"} {
		if run("--cost-usd", bad) != 2 {
			t.Fatal(bad)
		}
	}
	reports := pose.InstancePath(root, "reports")
	if _, err := os.Stat(reports); !os.IsNotExist(err) {
		t.Fatal("invalid request created an output", err)
	}
	for _, path := range []string{"reports/run.log", "reports/.part.tmp", "assessments/diagnostic.LOG", "state/.trace.probe", "results/log.tmp"} {
		rel := pose.InstanceRel(root, path)
		writeArtifactTestFile(t, root, rel, "local")
		if closeoutOutput(closeoutOutputs(root), rel) {
			t.Fatal("staging", rel)
		}
	}
	if run() != 0 || run() != 0 {
		t.Fatal("report")
	}
	history := pose.InstanceRel(root, "reports/history/standard-alpha.jsonl")
	if staged := artifactGit(t, root, "diff", "--cached", "--name-only"); staged != history {
		t.Fatal("staged", staged)
	}
	raw, err := os.ReadFile(filepath.Join(root, history))
	if err != nil || bytes.Count(raw, []byte("\n")) != 2 || !bytes.Contains(raw, []byte(`"sequence":2`)) {
		t.Fatal(string(raw), err)
	}
}

func TestStorageProducerExports(t *testing.T) {
	t.Parallel()
	root := resultFixture(t)
	canonical := ".pose/results/v.json"
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"results_path":".pose/results/v.json"}`)
	writeCloseoutCLIFile(t, root, canonical, "original")
	target := filepath.Join(root, canonical)
	if err := os.Link(target, filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{canonical, "alias"} {
		if err := prepareJSONOut(root, path); err == nil {
			t.Fatal("preflight", path)
		}
		if err := pose.StatsResult.Write(root, filepath.Join(root, path), []byte("stats")); err == nil {
			t.Fatal("stats", path)
		}
	}
	if raw, err := os.ReadFile(target); err != nil || string(raw) != "original" {
		t.Fatal(err, string(raw))
	}
	for name, write := range map[string]func(string, string, validationRunResult) error{"json": writeValidationJSON, "sarif": writeValidationSARIF, "junit": writeValidationJUnit} {
		path := filepath.Join(root, "nested", name)
		if err := write(root, path, validationRunResult{}); err != nil {
			t.Fatal(name, err)
		}
		if info, err := os.Stat(path); err != nil || info.Size() == 0 {
			t.Fatal(name, err)
		}
		if err := write(root, target, validationRunResult{}); err == nil {
			t.Fatal("canonical overwritten", name)
		}
	}
}

func TestStorageProducerScratch(t *testing.T) {
	t.Parallel()
	root := newGitRepo(t)
	v := publishValidationRecord(root)
	if v == nil {
		t.Fatal("no private record")
	}
	if _, err := v.Write([]byte("incident")); err != nil {
		t.Fatal(err)
	}
	if v.output.Size != 8 || v.output.Complete {
		t.Fatal(v.output)
	}
	name := v.finish(true)
	if name == "" || name != v.finish(false) || v.output.Class != "diagnostic" {
		t.Fatal(v.output)
	}
	// Never delete a successor at the former temporary name.
	s, err := newResultScratch(root, ".private-*", "test")
	if err != nil {
		t.Fatal(err)
	}
	path := s.file.Name()
	if _, err := s.file.WriteString("partial"); err != nil {
		t.Fatal(err)
	}
	if err := s.finish(io.ErrShortWrite); !errors.Is(err, io.ErrShortWrite) || s.output.Complete || s.output.Size != 7 {
		t.Fatal(err, s.output)
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if s.remove() == nil {
		t.Fatal("removed successor")
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "other" {
		t.Fatal(err)
	}
}

func TestStorageProducerRecords(t *testing.T) {
	root := t.TempDir()
	t.Setenv(valcap.TestRecordEnv, filepath.Join(root, "inherited"))
	script := `umask 077
 printf 'pose-validate-test-record 1\nTestA\nok  \tfixture/pkg\t0.01s\n' > "$POSE_VALIDATE_TEST_RECORD"`
	entry := func(script string) *valcap.Entry {
		return &valcap.Entry{Dir: root, Check: validationCheck{Program: "sh", Args: []string{"-c", script}, Env: map[string]string{valcap.TestRecordEnv: filepath.Join(root, "override")}}}
	}
	good, bad, failed := entry(script), entry("echo truncated > \"$POSE_VALIDATE_TEST_RECORD\""), entry(script+"\nexit 1")
	dispatchValidation(context.Background(), []*valcap.Entry{good, bad, failed}, 3, validationMatrix{}, nil)
	if !good.Record.Complete || good.Record.Size == 0 || good.Record.Class != "ephemeral" || good.Record.Recovery == "" {
		t.Fatal(good.Record, good.Result)
	}
	if bad.Record.Complete || failed.Record.Complete {
		t.Fatal("trusted failed or invalid check")
	}
	if good.RecordPath == bad.RecordPath || good.Record.Owner == bad.Record.Owner {
		t.Fatal("shared ownership")
	}
	for _, p := range []string{good.RecordPath, bad.RecordPath, failed.RecordPath, filepath.Dir(good.RecordPath), filepath.Join(root, "override"), filepath.Join(root, "inherited")} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatal("residue", p, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	stopped := entry(script)
	dispatchValidation(ctx, []*valcap.Entry{stopped}, 1, validationMatrix{}, nil)
	if stopped.Record.Complete || stopped.Result.LimitState != "cancelled" {
		t.Fatal(stopped.Result)
	}
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("pose-validate-test-record 1\nTestA\nok  \tfixture/pkg\t0.01s\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(root, "file"), filepath.Join(root, "second")); err != nil {
		t.Fatal(err)
	}
	held, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	for _, name := range []string{"second", "file"} {
		if _, _, ok := readExclusiveRecord(held, name, 1<<20); ok {
			t.Fatal(name)
		}
	}
	oversized := filepath.Join(root, "large")
	if err := os.WriteFile(oversized, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(oversized, (1<<20)+1); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := readExclusiveRecord(held, filepath.Base(oversized), 1<<20); ok {
		t.Fatal("oversized")
	}
}

func TestStorageProducerExternalListing(t *testing.T) {
	t.Parallel()
	script, err := os.ReadFile("../../../scripts/test-engine-go.sh")
	if err != nil {
		t.Fatal(err)
	}
	// Execute the runner's real function with a deterministic go test listing.
	_, body, ok := strings.Cut(string(script), "record_listing() {")
	if !ok {
		t.Fatal("missing record hook")
	}
	body, _, ok = strings.Cut(body, "\n}")
	if !ok {
		t.Fatal("missing end of record hook")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "record")
	run := func() {
		cmd := exec.Command("bash", "-c", `set -eu
 record="$1"
 ROOT=../../..
 go(){ printf 'TestA\nok  \tfixture/pkg\t0.01s\n'; }
 record_listing() {`+body+"\n}\nrecord_listing '' .*", "test", path)
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(raw), err)
		}
	}
	run()
	held, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	if raw, _, ok := readExclusiveRecord(held, filepath.Base(path), 1<<20); !ok || !valcap.ValidRecord(raw) {
		t.Fatal(string(raw))
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("not private", err)
	}
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	run()
	if got, err := os.ReadFile(path); err != nil || string(got) != "keep" {
		t.Fatal(string(got), err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
}

func TestStorageProducerLocalCache(t *testing.T) {
	t.Parallel()
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	for _, mode := range []os.FileMode{0644, 0600} {
		out, err := keepCarryEntry(dir, "check", []byte("{}"), mode)
		if (err == nil) != (mode == 0600) || out.Complete != (err == nil) || out.Class != "ephemeral" || out.Size != 2 || out.Recovery == "" || out.Owner != "validate-carry" {
			t.Fatal(err, out)
		}
	}
}

func TestStorageProducerRecordDirectoryReplacement(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	e := &valcap.Entry{Dir: root, Check: validationCheck{Program: "sh", Args: []string{"-c", `
 dir=$(dirname "$POSE_VALIDATE_TEST_RECORD")
 mv "$dir" "$dir-old" && mkdir "$dir" || exit 1
 printf 'pose-validate-test-record 1\nTestA\nok  \tfixture/pkg\t0.01s\n' > "$POSE_VALIDATE_TEST_RECORD"
 `}}}
	dispatchValidation(context.Background(), []*valcap.Entry{e}, 1, validationMatrix{}, nil)
	if e.Result.Outcome != "pass" || e.Record.Complete {
		t.Fatal(e.Result, e.Record)
	}
	if _, err := os.Stat(e.RecordPath); err != nil {
		t.Fatal("removed another directory's record", err)
	}
}

// An abrupt exit skips defers. A later successful run may clean only
// its own scratch, never the interrupted producer's unsealed segments.
func TestStorageProducerInterruption(t *testing.T) {
	t.Parallel()
	const key = "POSE_TEST_R1_INTERRUPTED_PUBLISH"
	if root := os.Getenv(key); root != "" {
		v := publishValidationRecord(root)
		if v == nil {
			t.Fatal("missing scratch")
		}
		if _, err := v.Write(bytes.Repeat([]byte("x"), validationSegmentBytes+5)); err != nil {
			t.Fatal(err)
		}
		os.Exit(71)
	}
	root := newGitRepo(t)
	child := exec.Command(os.Args[0], "-test.run=^TestStorageProducerInterruption$")
	child.Env = append(os.Environ(), key+"="+root)
	raw, err := child.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 71 {
		t.Fatal(err, string(raw))
	}
	next := publishValidationRecord(root)
	if next == nil {
		t.Fatal("no recovery")
	}
	if _, err := next.Write([]byte("next")); err != nil {
		t.Fatal(err)
	}
	next.finish(false)
	entries, err := os.ReadDir(next.folder)
	if err != nil || len(entries) != 2 {
		t.Fatal("missing or adopted segments", entries, err)
	}
	var size int64
	for _, item := range entries {
		info, err := item.Info()
		if err != nil || info.Mode().Perm()&0077 != 0 || !strings.HasPrefix(item.Name(), "validation-") {
			t.Fatal(item, err)
		}
		size += info.Size()
	}
	if size != validationSegmentBytes+5 || artifactGit(t, root, "status", "--porcelain") != "" {
		t.Fatal("interruption changed the worktree or lost bytes", size)
	}
}
