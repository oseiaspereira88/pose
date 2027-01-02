package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os/exec"
	"path/filepath"
	"testing"

	pose "github.com/harne8/pose-mcp/internal/pose"
)

func TestEstimatePrevious(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--previous-json", "null"}, {"--previous-json", "{"}, {"project", "other"}} {
		if cmdEstimate(t.TempDir(), args, io.Discard, io.Discard) != 2 {
			t.Fatal(args)
		}
	}
}

func TestEstimateCalibrateFlag(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".pose/specs/2026-01-01-work.md"), "---\nslug: work\nstatus: in-progress\n---\n# Spec: work\n")
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=F", "-c", "user.email=f@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "work"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	for _, on := range []bool{false, true} {
		args := []string{"project", "--json"}
		if on {
			args = append(args, "--calibrate")
		}
		var out, errs bytes.Buffer
		if code := cmdEstimate(root, args, &out, &errs); code != 0 {
			t.Fatal(code, errs.String())
		}
		var e pose.Estimate
		if err := json.Unmarshal(out.Bytes(), &e); err != nil || (e.Calibration != nil) != on {
			t.Fatal(on, err, out.String())
		}
		if on && (len(e.Calibration.Origins) != 12 || e.Calibration.Origins[0].Unavailable == "") {
			t.Fatal(out.String())
		}
	}
}

func TestEstimateCapacityFlags(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, args := range [][]string{{"--implementers"}, {"--implementers", "0"}, {"--reviewers", "x"}, {"--reviewers", "1", "--reviewers", "2"}, {"--reduce-by", "100%"}, {"--reduce-by", "-5"}, {"--implementers", "1001"}} {
		if cmdEstimate(root, args, io.Discard, io.Discard) != 2 {
			t.Fatal(args)
		}
	}
	mustWrite(t, filepath.Join(root, ".pose/specs/2026-01-01-work.md"), "---\nslug: work\nstatus: in-progress\n---\n# Spec: work\n")
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=F", "-c", "user.email=f@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "work"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	// A project without history gets no date, and the answer says why.
	var out, errs bytes.Buffer
	if code := cmdEstimate(root, []string{"--implementers", "2", "--reduce-by", "30%", "--json"}, &out, &errs); code != 0 {
		t.Fatal(code, errs.String())
	}
	var e pose.Estimate
	if err := json.Unmarshal(out.Bytes(), &e); err != nil || e.Capacity == nil {
		t.Fatal(err, out.String())
	}
	if c := e.Capacity; c.Kind != pose.CapacityScenario || c.Implementers != 2 || c.Reviewers != 1 || c.ReduceBy != 30 || c.Policy != "sequential" || c.Unavailable == "" || c.Acceptance.P50 != nil {
		t.Fatal(out.String())
	}
	out.Reset()
	if code := cmdEstimate(root, []string{"--reviewers", "2"}, &out, &errs); code != 0 || !bytes.Contains(out.Bytes(), []byte("capacity unavailable=")) {
		t.Fatal(code, out.String(), errs.String())
	}
}
