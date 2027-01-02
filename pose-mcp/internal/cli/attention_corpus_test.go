package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// TestAttentionHarne8 compares two prebuilt CLIs on the same checkout.
// Opt in with absolute paths. No builds, tracing or JSON decoding are timed.
func TestAttentionHarne8(t *testing.T) {
	t.Parallel()
	root := os.Getenv("POSE_ATTENTION_HARNE8")
	if root == "" {
		t.Skip("requires the Harne8 corpus and two prebuilt CLIs")
	}
	base, candidate := os.Getenv("POSE_ATTENTION_BASE"), os.Getenv("POSE_ATTENTION_CANDIDATE")
	if !filepath.IsAbs(root) || !filepath.IsAbs(base) || !filepath.IsAbs(candidate) {
		t.Fatal("set POSE_ATTENTION_HARNE8, POSE_ATTENTION_BASE and POSE_ATTENTION_CANDIDATE to absolute paths")
	}
	head, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil || string(bytes.TrimSpace(head)) != "1a523ef55d76f7aabae4348d81df1539d31a2480" {
		t.Fatal("expected the 07.03.R2 corpus at 1a523ef5")
	}
	var reference []byte
	for _, exe := range []string{base, candidate} {
		var warm []time.Duration
		for i := range 6 {
			cmd := exec.Command(exe, "state", "--attention", "--json")
			cmd.Dir = root
			start := time.Now()
			raw, err := cmd.Output()
			elapsed := time.Since(start)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s run %d: %s", filepath.Base(exe), i, elapsed)
			if i > 0 {
				warm = append(warm, elapsed)
			}
			var report map[string]any
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.UseNumber()
			if !json.Valid(raw) || dec.Decode(&report) != nil {
				t.Fatal("invalid attention JSON")
			}
			if items, ok := report["obligations"].([]any); !ok || len(items) != 881 {
				t.Fatal("expected 881 obligations")
			}
			stripAttentionTimes(report)
			normalized, err := json.Marshal(report)
			if err != nil {
				t.Fatal(err)
			}
			if reference == nil {
				reference = normalized
			}
			if !bytes.Equal(reference, normalized) {
				t.Fatalf("projection changed for %s at run %d", exe, i)
			}
		}
		slices.Sort(warm)
		median := warm[len(warm)/2]
		t.Logf("%s warm median: %s", filepath.Base(exe), median)
		if exe == candidate && median >= 3*time.Second {
			t.Fatalf("warm median %s must be below 3s", median)
		}
	}
}

func stripAttentionTimes(value any) {
	switch v := value.(type) {
	case map[string]any:
		for _, key := range []string{"generated_at", "observed_at", "age_seconds", "producer_seconds"} {
			delete(v, key)
		}
		for _, child := range v {
			stripAttentionTimes(child)
		}
	case []any:
		for _, child := range v {
			stripAttentionTimes(child)
		}
	}
}
