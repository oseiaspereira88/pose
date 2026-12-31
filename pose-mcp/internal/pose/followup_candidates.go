package pose

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// FollowupCandidate is an open follow-up the engine has a reason to bring to
// a person's attention for reconciliation (spec
// pose-followup-reconciliation-candidates). A candidate is never a
// disposition: a done target or an existing test suggests the item may be
// settled, it does not show the follow-up's intent was met.
type FollowupCandidate struct {
	Dimensions ResidualDimensions `json:"dimensions"`
	Route      *FollowupRoute     `json:"route,omitempty"`
	ResidualIdentity
	Spec     string   `json:"spec"`
	Ordinal  int      `json:"ordinal"`
	Text     string   `json:"text"`
	Kinds    []string `json:"kinds"`
	Evidence []string `json:"evidence"`
	Limits   string   `json:"limits"`
}

// Candidate kinds.
const (
	CandidateTargetTerminal  = "target-terminal"
	CandidateEvidencePresent = "evidence-present"
	CandidateOverdue         = "overdue"
)

var (
	followupSpecRef  = regexp.MustCompile("(?:spec:|`)([a-z0-9][a-z0-9-]{3,})`?")
	followupTestName = regexp.MustCompile(`\bTest[A-Z][A-Za-z0-9_]+`)
)

const followupCandidateLimits = "the engine matched names and dates only; whether the follow-up's intent is met needs a person's or an agent's judgment, and the disposition is written in the spec"

// FollowupCandidatesResult is the candidates and what the read could not see.
type FollowupCandidatesResult struct {
	Candidates []FollowupCandidate
	Coverage   SourceCoverage
}

// FollowupCandidates lists unresolved follow-ups with a reconciliation reason. It
// drops what could not be read; ReadFollowupCandidates reports it.
func (s FollowupReader) FollowupCandidates(today string) ([]FollowupCandidate, error) {
	result, err := s.ReadFollowupCandidates(today)
	return result.Candidates, err
}

// ReadFollowupCandidates lists unresolved follow-ups with a reconciliation reason,
// and the specs and test files it could not read: a candidate that depends on an
// unread spec or test may be missing, and the answer says so.
func (s FollowupReader) ReadFollowupCandidates(today string) (FollowupCandidatesResult, error) {
	if today == "" {
		today = engineEffects().Now().UTC().Format(time.DateOnly)
	}
	var catalogue SourceCoverage
	specs, err := s.discover(&catalogue)
	if err != nil {
		return FollowupCandidatesResult{}, err
	}
	status := map[string]string{}
	for _, sp := range specs {
		status[sp.Slug] = sp.Status
	}
	tests, testLosses := testNamesRead(s.root, s.files)
	read := ReadSpecFollowupsIn(s.files, s.root)
	coverage := read.Coverage
	// An unreadable flat file can be reported by both readers.
	reported := map[string]bool{}
	for _, loss := range coverage.Losses {
		reported[loss.Artifact] = true
	}
	for _, loss := range catalogue.Losses {
		if !reported[loss.Artifact] {
			coverage.Add(loss)
		}
	}
	for _, loss := range testLosses {
		coverage.Add(loss)
	}
	coverage.Normalize()
	var out []FollowupCandidate
	for _, item := range read.Items {
		if !item.Unresolved() && (item.Route == nil || !item.Route.Candidate) {
			continue
		}
		candidate := FollowupCandidate{Dimensions: item.Dimensions, ResidualIdentity: item.ResidualIdentity, Spec: item.Spec, Ordinal: item.Ordinal, Text: item.Text, Limits: followupCandidateLimits}
		if !item.Unresolved() {
			candidate.Route = item.Route
			candidate.Kinds = []string{"routing"}
			candidate.Evidence = []string{item.Target + " " + item.Route.Reason}
			out = append(out, candidate)
			continue
		}
		seen := map[string]bool{}
		for _, m := range followupSpecRef.FindAllStringSubmatch(item.Text, -1) {
			slug := m[1]
			if slug == item.Spec || seen[slug] {
				continue
			}
			seen[slug] = true
			if st, ok := status[slug]; ok && (st == "done" || st == "superseded" || st == "abandoned") {
				candidate.Kinds = appendCandidateKind(candidate.Kinds, CandidateTargetTerminal)
				candidate.Evidence = append(candidate.Evidence, "spec:"+slug+" is "+st)
			}
		}
		for _, name := range followupTestName.FindAllString(item.Text, -1) {
			if tests[name] {
				candidate.Kinds = appendCandidateKind(candidate.Kinds, CandidateEvidencePresent)
				candidate.Evidence = append(candidate.Evidence, "test:"+name+" exists")
			}
		}
		if ReviewOverdue(item.Review, today) {
			candidate.Kinds = appendCandidateKind(candidate.Kinds, CandidateOverdue)
			candidate.Evidence = append(candidate.Evidence, "review date "+item.Review+" passed")
		}
		if len(candidate.Kinds) > 0 {
			sort.Strings(candidate.Kinds)
			out = append(out, candidate)
		}
	}
	return FollowupCandidatesResult{Candidates: out, Coverage: coverage}, nil
}

// testNames collects Go test function names in the project, bounded to
// *_test.go files outside vendored and hidden trees.
func testNames(projectRoot string, sourceFS Files) map[string]bool {
	names, _ := testNamesRead(projectRoot, sourceFS)
	return names
}

// testNamesRead is testNames and the directories and test files it could not read.
func testNamesRead(projectRoot string, sourceFS Files) (map[string]bool, []SourceLoss) {
	names := map[string]bool{}
	losses := []SourceLoss{}
	declaration := regexp.MustCompile(`(?m)^func (Test[A-Z][A-Za-z0-9_]+)\(`)
	_ = WalkDirIn(sourceFS, projectRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			rel, relErr := filepath.Rel(projectRoot, path)
			if relErr != nil {
				rel = path
			}
			losses = append(losses, SourceLoss{Producer: "followups", Artifact: filepath.ToSlash(rel), Kind: LossScanIncomplete, Detail: "test names under it were not scanned: " + err.Error()})
			return nil
		}
		if d.IsDir() {
			base := d.Name()
			if base == "node_modules" || base == "vendor" || (strings.HasPrefix(base, ".") && path != projectRoot) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, err := sourceFS.ReadFile(path)
		if err != nil {
			rel, relErr := filepath.Rel(projectRoot, path)
			if relErr != nil {
				rel = path
			}
			losses = append(losses, SourceLoss{Producer: "followups", Artifact: filepath.ToSlash(rel), Kind: LossReadError, Detail: err.Error()})
			return nil
		}
		for _, m := range declaration.FindAllStringSubmatch(string(raw), -1) {
			names[m[1]] = true
		}
		return nil
	})
	return names, losses
}

func appendCandidateKind(values []string, value string) []string {
	for _, v := range values {
		if v == value {
			return values
		}
	}
	return append(values, value)
}

type FollowupReader struct {
	root     string
	files    Files
	discover func(*SourceCoverage) ([]Spec, error)
}

func Followups[S readInput](input S) FollowupReader {
	s := projectRead(input)
	return FollowupReader{root: s.Root, files: FilesOrNative(s.FS), discover: SpecDiscoveryFor(s).discoverSpecs}
}
