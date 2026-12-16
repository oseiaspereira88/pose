package version

import (
	"encoding/json"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch review round 6 (slice-matrix-cover, shard-matrix-exact-cover): the
// matrix runs the remaining packages and, for each sliced package, every
// slice K of one N exactly once.
func TestValidationMatrixSlicesCoverEachPackageExactlyOnce(t *testing.T) {
	// This repository's matrix, where its instance layout keeps it.
	raw, err := os.ReadFile(posemodel.InstancePath("../../..", "indexes/validation-matrix.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if problems := sliceCoverProblems(runnerModes(doc)); len(problems) > 0 {
		t.Fatalf("the matrix's engine slices: %v", problems)
	}
	// Controls: a missing and a duplicated slice are both found.
	if len(sliceCoverProblems([]string{"rest", "cli-0-of-2", "pose-0-of-1"})) == 0 || len(sliceCoverProblems([]string{"rest", "cli-0-of-1", "cli-0-of-1", "pose-0-of-1"})) == 0 {
		t.Fatal("the cover check misses a gap or a duplicate")
	}
}

// runnerModes is the mode argument of every test-engine-go.sh invocation.
func runnerModes(node any) []string {
	var out []string
	switch v := node.(type) {
	case map[string]any:
		if args, ok := v["args"].([]any); ok && len(args) == 2 {
			if script, _ := args[0].(string); strings.HasSuffix(script, "scripts/test-engine-go.sh") {
				mode, _ := args[1].(string)
				out = append(out, mode)
			}
		}
		for _, child := range v {
			out = append(out, runnerModes(child)...)
		}
	case []any:
		for _, child := range v {
			out = append(out, runnerModes(child)...)
		}
	}
	return out
}

var sliceMode = regexp.MustCompile(`^(cli|pose)-([0-9]+)-of-([0-9]+)$`)

func sliceCoverProblems(modes []string) []string {
	var problems []string
	rest := 0
	seen := map[string]map[int]int{}
	of := map[string]map[int]bool{}
	for _, mode := range modes {
		if mode == "rest" {
			rest++
			continue
		}
		m := sliceMode.FindStringSubmatch(mode)
		if m == nil {
			problems = append(problems, "unknown mode "+mode)
			continue
		}
		k, _ := strconv.Atoi(m[2])
		n, _ := strconv.Atoi(m[3])
		if seen[m[1]] == nil {
			seen[m[1]], of[m[1]] = map[int]int{}, map[int]bool{}
		}
		seen[m[1]][k]++
		of[m[1]][n] = true
	}
	if rest != 1 {
		problems = append(problems, "rest runs "+strconv.Itoa(rest)+" times")
	}
	for _, pkg := range []string{"cli", "pose"} {
		if len(of[pkg]) != 1 {
			problems = append(problems, pkg+" is not sliced by one N")
			continue
		}
		for n := range of[pkg] {
			for k := 0; k < n; k++ {
				if seen[pkg][k] != 1 {
					problems = append(problems, pkg+"-"+strconv.Itoa(k)+"-of-"+strconv.Itoa(n)+" runs "+strconv.Itoa(seen[pkg][k])+" times")
				}
			}
			if len(seen[pkg]) != n {
				problems = append(problems, pkg+" has a slice outside 0.."+strconv.Itoa(n-1))
			}
		}
	}
	return problems
}

// Batch review round 6, shard-parity-removal: both entrypoints run the engine
// suite; removing it from either is caught.
func TestBothEntrypointsRunTheEngineSuite(t *testing.T) {
	ci, err := os.ReadFile("../../../.github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	local, err := os.ReadFile("../../../scripts/verify.sh")
	if err != nil {
		t.Fatal(err)
	}
	if missing := engineSuiteMissing(string(ci), string(local)); len(missing) > 0 {
		t.Fatalf("the engine suite is missing from %v", missing)
	}
	strip := func(s string) string { return strings.ReplaceAll(s, "test-engine-go.sh", "removed.sh") }
	if len(engineSuiteMissing(strip(string(ci)), string(local))) != 1 || len(engineSuiteMissing(string(ci), strip(string(local)))) != 1 {
		t.Fatal("removing the engine suite from one entrypoint was not caught")
	}
}

func engineSuiteMissing(ci, local string) []string {
	var missing []string
	if !strings.Contains(ci, "scripts/test-engine-go.sh") {
		missing = append(missing, "ci.yml")
	}
	if !strings.Contains(local, "scripts/test-engine-go.sh") {
		missing = append(missing, "verify.sh")
	}
	return missing
}
