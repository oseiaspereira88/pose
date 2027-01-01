package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// The pre-optimization scoring rule, retained as a test oracle. It normalizes
// each pair and does not call either prepared production helper.
func governanceLegacySimilarity(left, right string) float64 {
	left, right = normalizeFollowup(left), normalizeFollowup(right)
	leftTokens, rightTokens := followupTokens(left), followupTokens(right)
	intersection, union := 0, len(leftTokens)
	for token := range rightTokens {
		if leftTokens[token] {
			intersection++
		} else {
			union++
		}
	}
	jaccard := 0.0
	if union > 0 {
		jaccard = float64(intersection) / float64(union)
	}
	sequence := ratcliffRatio([]rune(left), []rune(right))
	if sequence > jaccard {
		return sequence
	}
	return jaccard
}

func governanceLegacyClusters(entries []followup, threshold float64) []nearDuplicateCandidate {
	parents := make([]int, len(entries))
	for i := range parents {
		parents[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if parents[i] != i {
			parents[i] = find(parents[i])
		}
		return parents[i]
	}
	for left := range entries {
		for right := left + 1; right < len(entries); right++ {
			if entries[left].Spec != entries[right].Spec && governanceLegacySimilarity(entries[left].Text, entries[right].Text) >= threshold {
				parents[find(left)] = find(right)
			}
		}
	}
	groups := map[int][]followup{}
	for i, entry := range entries {
		groups[find(i)] = append(groups[find(i)], entry)
	}
	keys := []int{}
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Ints(keys)
	result := []nearDuplicateCandidate{}
	for _, key := range keys {
		specs := map[string]bool{}
		for _, entry := range groups[key] {
			specs[entry.Spec] = true
		}
		if len(specs) < 2 {
			continue
		}
		candidate := nearDuplicateCandidate{}
		for _, entry := range groups[key] {
			disposition := entry.RawDisposition
			if disposition == "" {
				disposition = "open"
			}
			candidate.Members = append(candidate.Members, nearDuplicateMember{entry.Spec, entry.Text, disposition})
		}
		for spec := range specs {
			candidate.Specs = append(candidate.Specs, spec)
		}
		sort.Strings(candidate.Specs)
		result = append(result, candidate)
	}
	return result
}

func TestGovernanceOperationPerformanceClustering(t *testing.T) {
	texts := []string{"", "!!!", "the and para", "Árvore `ação` 123", "árvore ação 123", "audit the release gate", "audit release gate", "release audit before publication", "aabcc abcab"}
	entries := []followup{}
	for i, text := range texts {
		entries = append(entries, followup{Spec: fmt.Sprintf("sample-%d", i%4), Text: text})
		for _, right := range texts {
			got := preparedFollowupSimilarity(prepareFollowupSimilarity(text), prepareFollowupSimilarity(right))
			if got != governanceLegacySimilarity(text, right) {
				t.Fatalf("changed score %q %q: %g", text, right, got)
			}
		}
	}
	for _, threshold := range []float64{0, 0.2, 0.6, 0.8, 1} {
		got, want := clusterFollowups(entries, threshold), governanceLegacyClusters(entries, threshold)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("changed clusters/order at %g:\n%+v\n%+v", threshold, got, want)
		}
	}
	// Punctuation exceeds the budget while normalizing to an empty sequence,
	// keeping the real fallback pair comparisons fast. Ordinary members still
	// produce candidates and must not be truncated or reordered.
	large := []followup{{Spec: "padding", Text: strings.Repeat("!", 1024*1024+1)},
		{Spec: "one", Text: "audit release gate"}, {Spec: "two", Text: "audit the release gate"},
		{Spec: "two", Text: "audit release gate"}}
	for _, threshold := range []float64{0, 0.2, 0.6, 0.8, 1} {
		if got, want := clusterFollowups(large, threshold), governanceLegacyClusters(large, threshold); !reflect.DeepEqual(got, want) {
			t.Fatalf("fallback changed candidates at %g: %+v %+v", threshold, got, want)
		}
	}
}

func BenchmarkGovernanceOperationPerformanceClustering(b *testing.B) {
	for _, count := range []int{8, 32} {
		for _, length := range []int{32, 128} {
			entries := make([]followup, count)
			for i := range entries {
				entries[i] = followup{Spec: fmt.Sprintf("spec-%d", i), Text: strings.Repeat("audit gate ", length/11) + fmt.Sprint(i)}
			}
			for _, implementation := range []string{"legacy", "prepared"} {
				b.Run(fmt.Sprintf("N%d-L%d/%s", count, length, implementation), func(b *testing.B) {
					b.ReportAllocs()
					for i := 0; i < b.N; i++ {
						if implementation == "legacy" {
							governanceLegacyClusters(entries, 0.6)
						} else {
							clusterFollowups(entries, 0.6)
						}
					}
				})
			}
		}
	}
}

func BenchmarkGovernanceOperationPerformanceGraphOutput(b *testing.B) {
	for _, count := range []int{16, 128} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			graph := posemodel.DeliveryIntegrityGraph{SchemaVersion: posemodel.DeliveryIntegritySchemaVersion, InputDigest: "sha256:fixture", Reverse: map[string][]string{}}
			for i := 0; i < count; i++ {
				slug := fmt.Sprintf("spec-%d", i)
				path := fmt.Sprintf("internal/file-%d.go", i)
				graph.Claims = append(graph.Claims, posemodel.ArtifactClaim{Spec: slug, Action: "modified", Path: path})
				graph.Reverse[path] = []string{slug}
			}
			sample, err := graph.IndexJSON()
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				raw, err := graph.IndexJSON()
				if err != nil || len(raw) != len(sample) {
					b.Fatalf("output changed: %d %v", len(raw), err)
				}
			}
			b.StopTimer()
			b.ReportMetric(float64(len(sample)), "output_bytes/op")
		})
	}
}

func TestGovernanceOperationPerformanceBenchmark(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	_, source, _, _ := runtime.Caller(0)
	script := filepath.Join(filepath.Dir(source), "../../..", "scripts", "bench_governance.py")
	for _, outcome := range []string{"success", "failure", "timeout", "version-timeout", "setup-timeout", "setup-error", "missing-matrix", "shared"} {
		t.Run(outcome, func(t *testing.T) {
			wantValid := outcome == "success" || outcome == "shared"
			root := t.TempDir()
			artifactGit(t, root, "init", "-q")
			artifactGit(t, root, "config", "user.name", "Fixture")
			artifactGit(t, root, "config", "user.email", "fixture@example.invalid")
			artifactGit(t, root, "config", "core.hooksPath", "/dev/null")
			if outcome != "missing-matrix" {
				writeArtifactTestFile(t, root, ".pose/indexes/validation-matrix.json", "{}\n")
			}
			writeArtifactTestFile(t, root, ".pose/state/owned", "committed\n")
			artifactGit(t, root, "add", ".")
			artifactGit(t, root, "commit", "-q", "-m", "synthetic corpus")
			provider := ""
			if outcome == "shared" {
				provider = root
				root = filepath.Join(t.TempDir(), "shared-source")
				artifactGit(t, provider, "clone", "--shared", "-q", provider, root)
			}
			writeArtifactTestFile(t, root, ".pose/state/owned", "operator change\n")
			// An ambient global post-checkout hook must not escape isolation.
			xdg, hooks := t.TempDir(), t.TempDir()
			if err := os.MkdirAll(filepath.Join(xdg, "git"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(xdg, "git/config"), []byte("[core]\n hooksPath = "+hooks+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			hook := "#!/bin/sh\nprintf 'hook changed source\\n' > " + shellQuote(filepath.Join(root, ".pose/state/owned")) + "\n"
			if err := os.WriteFile(filepath.Join(hooks, "post-checkout"), []byte(hook), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("XDG_CONFIG_HOME", xdg)
			if strings.HasPrefix(outcome, "setup-") {
				realGit, err := exec.LookPath("git")
				if err != nil {
					t.Fatal(err)
				}
				bin := t.TempDir()
				failure := "echo clone failure >&2; exit 9"
				if outcome == "setup-timeout" {
					failure = "echo clone started >&2; exec sleep 30"
				}
				wrapper := "#!/bin/sh\nfor arg do\n if [ \"$arg\" = clone ]; then " + failure + "; fi\ndone\nexec " + shellQuote(realGit) + " \"$@\"\n"
				if err := os.WriteFile(filepath.Join(bin, "git"), []byte(wrapper), 0o700); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			}
			binary := filepath.Join(t.TempDir(), "fake-pose")
			behavior := "exit 0\n"
			if outcome == "failure" {
				behavior = "echo rejected >&2\nexit 7\n"
			}
			if outcome == "timeout" {
				behavior = "sleep 30\n"
			}
			version := "echo fixture; exit 0"
			if outcome == "version-timeout" {
				version = "sleep 30; exit 0"
			}
			fake := "#!/bin/sh\nif [ \"$1\" = version ]; then " + version + "; fi\nprintf 'generated\\n' > .pose/state/owned\n" + behavior
			if err := os.WriteFile(binary, []byte(fake), 0o700); err != nil {
				t.Fatal(err)
			}
			output := filepath.Join(t.TempDir(), "report")
			cmd := exec.Command("python3", script, "--root", root, "--binary", binary, "--runs", "1", "--operation", "index", "--timeout", "2", "--output-dir", output)
			log, runErr := cmd.CombinedOutput()
			if (runErr == nil) != wantValid {
				t.Fatalf("unexpected exit %v: %s", runErr, log)
			}
			data, err := os.ReadFile(filepath.Join(output, "report.json"))
			if err != nil {
				t.Fatalf("missing report: %v: %s", err, log)
			}
			var report struct {
				VersionTimeout bool `json:"engine_version_timeout"`
				Setup          []struct {
					Phase    string
					ExitCode int `json:"exit_code"`
					Timeout  bool
					Stderr   string
				}
				Samples []struct {
					Valid    bool
					Timeout  bool
					ExitCode int `json:"exit_code"`
				}
				Summary map[string]struct {
					ValidSamples int      `json:"valid_samples"`
					Median       *float64 `json:"median_ms"`
				}
			}
			if err := json.Unmarshal(data, &report); err != nil {
				t.Fatal(err)
			}
			owned, err := os.ReadFile(filepath.Join(root, ".pose/state/owned"))
			if err != nil || string(owned) != "operator change\n" {
				t.Fatalf("operator files changed: %q %v", owned, err)
			}
			if strings.HasPrefix(outcome, "setup-") || outcome == "missing-matrix" {
				if len(report.Samples) != 0 || len(report.Setup) < 1 {
					t.Fatalf("invalid setup became measured operation: %s", data)
				}
				setup := report.Setup[len(report.Setup)-1]
				phase := "clone"
				if outcome == "missing-matrix" {
					phase = "matrix"
				}
				if setup.Phase != phase || setup.Timeout != (outcome == "setup-timeout") || (outcome == "setup-error" && setup.ExitCode != 9) || (outcome == "missing-matrix" && setup.ExitCode != 128) {
					t.Fatalf("lost setup error: %s", data)
				}
				raw, err := os.ReadFile(setup.Stderr)
				if err != nil || len(raw) == 0 {
					t.Fatalf("lost raw setup stderr: %q %v", raw, err)
				}
				return
			}
			if len(report.Samples) != 1 {
				t.Fatalf("missing raw sample: %s", data)
			}
			sample := report.Samples[0]
			if report.VersionTimeout != (outcome == "version-timeout") {
				t.Fatalf("lost version timeout: %s", data)
			}
			if sample.Valid != wantValid || sample.Timeout != (outcome == "timeout") {
				t.Fatalf("wrong sample disposition: %s", data)
			}
			if outcome == "failure" && sample.ExitCode != 7 {
				t.Fatalf("lost exit code: %s", data)
			}
			if (report.Summary["index"].Median != nil) != wantValid {
				t.Fatalf("invalid sample included in median: %s", data)
			}
			if provider != "" {
				if _, err := os.Stat(filepath.Join(output, "corpus.git/objects/info/alternates")); !os.IsNotExist(err) {
					t.Fatalf("mirror still borrows objects: %v", err)
				}
				if err := os.Rename(provider, filepath.Join(t.TempDir(), "moved-provider")); err != nil {
					t.Fatal(err)
				}
				artifactGit(t, filepath.Join(output, "corpus.git"), "cat-file", "-e", "HEAD")
			}
		})
	}
}

func TestGovernanceOperationPerformanceCaptureRejectsLinksAndSpecialFiles(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	_, source, _, _ := runtime.Caller(0)
	script := filepath.Join(filepath.Dir(source), "../../..", "scripts", "bench_governance.py")
	for _, kind := range []string{"regular", "file-link", "indexes-link", "pose-link", "directory", "fifo"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			outside := t.TempDir()
			target := filepath.Join(t.TempDir(), "captured")
			writeArtifactTestFile(t, outside, "repo-map.json", "external sentinel\n")
			writeArtifactTestFile(t, root, ".pose/indexes/repo-map.json", "generated index\n")
			path := filepath.Join(root, ".pose/indexes/repo-map.json")
			switch kind {
			case "file-link":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(outside, "repo-map.json"), path); err != nil {
					t.Fatal(err)
				}
			case "indexes-link":
				if err := os.RemoveAll(filepath.Dir(path)); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, filepath.Dir(path)); err != nil {
					t.Fatal(err)
				}
			case "pose-link":
				writeArtifactTestFile(t, outside, "indexes/repo-map.json", "external sentinel\n")
				if err := os.RemoveAll(filepath.Join(root, ".pose")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, filepath.Join(root, ".pose")); err != nil {
					t.Fatal(err)
				}
			case "directory":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(path, 0o700); err != nil {
					t.Fatal(err)
				}
			case "fifo":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			code := "import importlib.util,sys,os;from pathlib import Path;s=importlib.util.spec_from_file_location('bench',sys.argv[1]);m=importlib.util.module_from_spec(s);s.loader.exec_module(m);"
			if kind == "fifo" {
				code += "os.mkfifo(str(Path(sys.argv[2])/'.pose/indexes/repo-map.json'));"
			}
			code += "m.capture_indexes(Path(sys.argv[2]),Path(sys.argv[3]))"
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, "python3", "-B", "-c", code, script, root, target).CombinedOutput()
			if (err == nil) != (kind == "regular") || ctx.Err() != nil {
				t.Fatalf("capture kind=%s err=%v context=%v out=%s", kind, err, ctx.Err(), out)
			}
			captured, readErr := os.ReadFile(filepath.Join(target, "repo-map.json"))
			if kind == "regular" {
				if readErr != nil || string(captured) != "generated index\n" {
					t.Fatalf("regular output lost: %q %v", captured, readErr)
				}
			} else if !os.IsNotExist(readErr) {
				t.Fatalf("unsupported source was copied: %q %v", captured, readErr)
			}
		})
	}
}

type governanceMutatingHeaderFiles struct {
	posemodel.Files
	path    string
	once    sync.Once
	changed bool
}

func (f *governanceMutatingHeaderFiles) Open(path string) (fs.File, error) {
	file, err := f.Files.Open(path)
	if err != nil || path != f.path {
		return file, err
	}
	return &governanceMutatingHeaderOpenFile{File: file, afterRead: func() {
		raw, readErr := f.Files.ReadFile(path)
		if readErr == nil {
			if writeErr := f.Files.WriteFile(path, bytes.ReplaceAll(raw, []byte("other"), []byte("owned")), 0o644); writeErr == nil {
				f.changed = true
			}
		}
	}}, nil
}

type governanceMutatingHeaderOpenFile struct {
	fs.File
	afterRead func()
	once      sync.Once
}

func (f *governanceMutatingHeaderOpenFile) Read(p []byte) (int, error) {
	n, err := f.File.Read(p)
	if n > 0 && f.afterRead != nil {
		f.once.Do(f.afterRead)
	}
	return n, err
}

func TestGovernanceOperationPerformanceCheckFinalizesReviewView(t *testing.T) {
	root := closeoutCLIFixture(t)
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{"schema_version":2,"enabled":true,"adopted_at":"2026-08-02","review_bundles":true,"review_bundles_adopted_at":"2026-08-02","profiles":{"spec":"spec-closeout@1"}}`)
	path := filepath.Join(root, ".pose/specs/alpha/spec.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.ReplaceAll(raw, []byte("status: in-progress"), []byte("status: done"))
	raw = bytes.ReplaceAll(raw, []byte("completed_at:\n"), []byte("completed_at: 2026-11-03\n"))
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	header := filepath.Join(root, ".pose/review-bundles/rvb-0000000000000000.json")
	writeCloseoutCLIFile(t, root, ".pose/review-bundles/rvb-0000000000000000.json", `{"payload":{"scope":{"ref":"spec:other"}}}`)
	files := &governanceMutatingHeaderFiles{Files: posemodel.NativeFiles(), path: header}
	var stdout, stderr bytes.Buffer
	checker := &nativeChecker{root: root, files: files, mode: "strict", stdout: &stdout, out: render(&stdout, &stderr)}
	checker.checkReviewCloseout()
	if !files.changed || checker.errors == 0 || !strings.Contains(stdout.String()+stderr.String(), "review inputs changed during operation") {
		t.Fatalf("native check ignored final view audit: changed=%v errors=%d out=%s err=%s", files.changed, checker.errors, stdout.String(), stderr.String())
	}
}
