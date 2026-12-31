package cli

import (
	"bufio"
	"bytes"
	"fmt"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	valcap "github.com/harne8/pose-mcp/internal/validate"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// validateTestRecordEnv names the file a check that runs a slice of the Go
// tests writes the tests it ran to: the listing of go test -list with the
// slice's own selection and packages. validate sets it for every check that
// is not go itself; a check that does not know it ignores it (spec
// pose-validate-derives-integration-checks R1).
const validateTestRecordEnv = valcap.TestRecordEnv

// testRecordMaxBytes bounds a record: a listing of every test of a package
// is far shorter.
const testRecordMaxBytes = 8 << 20

// testRecord is what one slice ran: for each package, by import path, the
// names of its tests, fuzz targets and examples. shardN is 0 for a slice that
// ran whole packages, and otherwise the slice is shardK of shardN of its one
// package.
type testRecord struct {
	shardK, shardN int
	packages       map[string][]string
}

// plainGoPackage is a package of the module named by its relative path.
var plainGoPackage = regexp.MustCompile(`^\./[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*$`)

var (
	testRecordName    = regexp.MustCompile(`^(Test|Fuzz|Example)[^\s]*$`)
	testRecordPackage = regexp.MustCompile(`^ok  \t(\S+)\t([0-9.]+s|\(cached\))$`)
	testRecordNoFiles = regexp.MustCompile(`^\?   \t(\S+)\t\[no test files\]$`)
	testRecordShard   = regexp.MustCompile(`^shard ([0-9]{1,3}) ([0-9]{1,3})$`)
)

// parseTestRecord reads a record; any line that is not the header, the
// shard, a name or a package line makes it unusable.
func parseTestRecord(raw []byte) (testRecord, bool) {
	record := testRecord{packages: map[string][]string{}}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 0, 4096), 1<<20)
	pending := []string{}
	first := true
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if first {
			if line != "pose-validate-test-record 1" {
				return testRecord{}, false
			}
			first = false
			continue
		}
		if m := testRecordShard.FindStringSubmatch(line); m != nil && record.shardN == 0 && len(record.packages) == 0 && len(pending) == 0 {
			k, _ := strconv.Atoi(m[1])
			n, _ := strconv.Atoi(m[2])
			if n < 1 || k >= n {
				return testRecord{}, false
			}
			record.shardK, record.shardN = k, n
			continue
		}
		switch {
		case testRecordName.MatchString(line):
			pending = append(pending, line)
		case testRecordPackage.MatchString(line):
			pkg := testRecordPackage.FindStringSubmatch(line)[1]
			if _, seen := record.packages[pkg]; seen {
				return testRecord{}, false
			}
			record.packages[pkg] = pending
			pending = []string{}
		case testRecordNoFiles.MatchString(line):
			pkg := testRecordNoFiles.FindStringSubmatch(line)[1]
			if len(pending) > 0 {
				return testRecord{}, false
			}
			record.packages[pkg] = []string{}
		default:
			return testRecord{}, false
		}
	}
	if scanner.Err() != nil || first || len(pending) > 0 || len(record.packages) == 0 {
		return testRecord{}, false
	}
	if record.shardN > 0 && len(record.packages) != 1 {
		return testRecord{}, false
	}
	return record, true
}

// readTestRecord reads the record a check left at path, if it left one.
func readTestRecord(dir *os.Root, path string, out *posemodel.ProducerOutput) (testRecord, bool) {
	out.Complete = false
	if dir == nil {
		return testRecord{}, false
	}
	f, info, exists, err := posemodel.OpenRegularIn(dir, filepath.Base(path), testRecordMaxBytes)
	if err != nil || !exists {
		return testRecord{}, false
	}
	defer f.Close()
	out.Size = info.Size()
	if !posemodel.ExclusiveResidueFile(f) {
		return testRecord{}, false
	}
	raw, err := io.ReadAll(io.LimitReader(f, testRecordMaxBytes+1))
	if err != nil || int64(len(raw)) != out.Size || !bytes.HasSuffix(raw, []byte("\n")) {
		return testRecord{}, false
	}
	record, ok := parseTestRecord(raw)
	out.Complete = ok
	return record, ok
}

// testCoverage is, for each package whose every test passed in this run, the
// names of its tests and the checks that ran them.
type testCoverage map[string]struct {
	names   map[string]bool
	sources []string
}

// coverageOf assembles the packages whose tests all ran and passed: one a
// passing check ran whole, or one every slice of which passed (R2).
func coverageOf(entries []*validationEntry) testCoverage {
	type shardSet struct {
		n       int
		seen    map[int]bool
		names   map[string]bool
		sources []string
		mixed   bool
	}
	whole := testCoverage{}
	shards := map[string]*shardSet{}
	for _, entry := range entries {
		if entry.record == nil || entry.result.Outcome != "pass" {
			continue
		}
		record := entry.record
		for pkg, names := range record.packages {
			if record.shardN == 0 {
				set := whole[pkg]
				if set.names == nil {
					set.names = map[string]bool{}
				}
				for _, name := range names {
					set.names[name] = true
				}
				set.sources = append(set.sources, entry.result.ID)
				whole[pkg] = set
				continue
			}
			set := shards[pkg]
			if set == nil {
				set = &shardSet{n: record.shardN, seen: map[int]bool{}, names: map[string]bool{}}
				shards[pkg] = set
			}
			if set.n != record.shardN {
				set.mixed = true
				continue
			}
			set.seen[record.shardK] = true
			for _, name := range names {
				set.names[name] = true
			}
			set.sources = append(set.sources, entry.result.ID)
		}
	}
	for pkg, set := range shards {
		if _, ok := whole[pkg]; ok || set.mixed || len(set.seen) != set.n {
			continue
		}
		whole[pkg] = struct {
			names   map[string]bool
			sources []string
		}{set.names, set.sources}
	}
	return whole
}

// plainGoTestSelection reads a check that is go test of named packages of
// its module with -run and -count=1 and nothing else: no other flag, no
// environment of its own, no GOFLAGS, no subtest selection. Only such a
// check runs exactly what a slice of the same packages ran (R3).
func plainGoTestSelection(check validationCheck, getenv func(string) string) (packages []string, pattern *regexp.Regexp, ok bool) {
	if check.Program != "go" || len(check.Args) < 4 || check.Args[0] != "test" || len(check.Env) > 0 || check.Exclusive || getenv("GOFLAGS") != "" {
		return nil, nil, false
	}
	run, count := "", false
	args := check.Args[1:]
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case !strings.HasPrefix(arg, "-"):
			if run != "" || count || !plainGoPackage.MatchString(arg) {
				return nil, nil, false
			}
			packages = append(packages, arg)
		case arg == "-run" || arg == "--run":
			if run != "" || i+1 >= len(args) {
				return nil, nil, false
			}
			i++
			run = args[i]
		case strings.HasPrefix(arg, "-run=") || strings.HasPrefix(arg, "--run="):
			if run != "" {
				return nil, nil, false
			}
			_, run, _ = strings.Cut(arg, "=")
		case arg == "-count=1" || arg == "--count=1":
			if count {
				return nil, nil, false
			}
			count = true
		default:
			return nil, nil, false
		}
	}
	if len(packages) == 0 || run == "" || !count || strings.Contains(run, "/") {
		return nil, nil, false
	}
	compiled, err := regexp.Compile(run)
	if err != nil {
		return nil, nil, false
	}
	return packages, compiled, true
}

// goModulePath is the module path go.mod in dir declares.
func goModulePath(dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`)
		}
	}
	return ""
}

// deriveFromSlices answers a plain go test check from the slices of the
// same run: it passes when every package it names was run whole by passing
// slices and at least one test the pattern selects was among them; the
// result names the slices. Otherwise the check runs (R4).
func deriveFromSlices(entry *validationEntry, coverage testCoverage, getenv func(string) string) bool {
	packages, pattern, ok := plainGoTestSelection(entry.check, getenv)
	if !ok {
		return false
	}
	module := goModulePath(entry.moduleDir)
	if module == "" {
		return false
	}
	selected := 0
	sources := map[string]bool{}
	for _, pkg := range packages {
		covered, ok := coverage[module+"/"+strings.TrimPrefix(pkg, "./")]
		if !ok {
			return false
		}
		for name := range covered.names {
			if pattern.MatchString(name) {
				selected++
			}
		}
		for _, source := range covered.sources {
			sources[source] = true
		}
	}
	if selected == 0 {
		return false
	}
	from := make([]string, 0, len(sources))
	for source := range sources {
		from = append(from, source)
	}
	sort.Strings(from)
	entry.result.Outcome = "pass"
	entry.result.DerivedFrom = from
	entry.result.Output = fmt.Sprintf("derived: the %d tests -run %s selects in %s passed in this run's slices %s", selected, pattern, strings.Join(packages, " "), strings.Join(from, ", "))
	return true
}
