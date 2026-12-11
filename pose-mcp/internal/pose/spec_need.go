package pose

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Spec need levels (spec pose-spec-need-is-measured R2).
const (
	SpecNeedSpec   = "spec"
	SpecNeedReuse  = "reuse"
	SpecNeedClosed = "closed"
	SpecNeedNone   = "none"
	SpecNeedChoose = "choose"
)

// SettingWorkContractSurfaces holds the globs of the instance's contract
// surfaces (spec pose-spec-need-is-measured R3).
const SettingWorkContractSurfaces = "work.contract_surfaces"

// SpecNeedPath is what one touched path says about the need for a spec.
type SpecNeedPath struct {
	Path       string   `json:"path"`
	InProgress []string `json:"in_progress,omitempty"`
	Closed     []string `json:"closed,omitempty"`
	// Contract names why the path is a contract surface: the declared glob
	// it matches or the provider a detector found in it; empty when it is
	// none.
	Contract string `json:"contract,omitempty"`
}

// SpecNeed is the measured recommendation for a set of touched paths.
type SpecNeed struct {
	Source string         `json:"source"`
	Paths  []SpecNeedPath `json:"paths"`
	// Level is spec, reuse, closed, none or choose; Spec names the spec of
	// reuse and closed, Candidates the specs of choose (and every closed
	// spec of closed).
	Level      string   `json:"level"`
	Spec       string   `json:"spec,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
	// Questions are the judgment questions, listed for every level but
	// spec: the declarations measure who owns a path, not whether the
	// change adds a requirement.
	Questions []string `json:"questions,omitempty"`
}

// SpecNeedQuestions are the judgment questions no declaration answers.
var SpecNeedQuestions = []string{
	"Does the change add or alter a requirement?",
	"Does it change a public contract or an architectural decision?",
	"Does it have a security impact or contradict a requirement of a closed spec?",
}

// ChangedPaths lists the paths a change touches: the working tree against
// HEAD (tracked changes and untracked files that are not ignored) when
// rangeSpec is empty, otherwise the paths of the commits of the range, read
// with the history reader the index uses.
func ChangedPaths(root, rangeSpec string) ([]string, error) {
	seen := map[string]bool{}
	add := func(out []byte) {
		for _, p := range bytes.Split(out, []byte{0}) {
			if s := string(p); s != "" {
				seen[s] = true
			}
		}
	}
	run := func(args ...string) ([]byte, error) {
		out, err := RawHistoryGit(root, append([]string{"-c", "core.quotePath=false"}, args...)...).Output()
		if err != nil {
			return nil, fmt.Errorf("pose: git %s: %w", strings.Join(args, " "), gitStderr(err))
		}
		return out, nil
	}
	if rangeSpec == "" {
		out, err := run("diff", "--name-only", "-z", "HEAD")
		if err != nil {
			return nil, err
		}
		add(out)
		if out, err = run("ls-files", "--others", "--exclude-standard", "-z"); err != nil {
			return nil, err
		}
		add(out)
	} else {
		if strings.HasPrefix(rangeSpec, "-") {
			return nil, fmt.Errorf("pose: %q is not a revision range", rangeSpec)
		}
		out, err := run("log", "--no-merges", "--format=", "--name-only", "-z", rangeSpec, "--")
		if err != nil {
			return nil, err
		}
		add(out)
	}
	paths := make([]string, 0, len(seen))
	for p := range seen {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths, nil
}

func gitStderr(err error) error {
	if exit, ok := err.(interface{ Stderr() []byte }); ok && len(exit.Stderr()) > 0 {
		return fmt.Errorf("%s", strings.TrimSpace(string(exit.Stderr())))
	}
	return err
}

// ContractSurfaceGlobs reads work.contract_surfaces.
func (s Store) ContractSurfaceGlobs() ([]string, error) {
	settings, err := LoadProjectSettings(s.Root)
	if err != nil {
		return nil, err
	}
	value, err := settings.Resolve(SettingWorkContractSurfaces)
	if err != nil {
		return nil, err
	}
	return ParseSurfaceGlobs(value.Value)
}

// MatchSurfaceGlob matches a slash path against a glob whose `**` segment
// spans any number of segments and whose other segments follow path.Match.
func MatchSurfaceGlob(glob, name string) bool {
	return matchGlobSegments(strings.Split(glob, "/"), strings.Split(name, "/"))
}

func matchGlobSegments(glob, name []string) bool {
	for len(glob) > 0 {
		if glob[0] == "**" {
			for i := 0; i <= len(name); i++ {
				if matchGlobSegments(glob[1:], name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		if ok, err := path.Match(glob[0], name[0]); err != nil || !ok {
			return false
		}
		glob, name = glob[1:], name[1:]
	}
	return len(name) == 0
}

// ContractSurfaceOf says why path is a contract surface: the first declared
// glob it matches, or else a provider the integration detectors find in its
// content. "" when it is none.
func (s Store) ContractSurfaceOf(globs []string, rel string) string {
	for _, glob := range globs {
		if MatchSurfaceGlob(glob, rel) {
			return "declared:" + glob
		}
	}
	if isIntegrationTestFile(rel) {
		return ""
	}
	abs := filepath.Join(s.Root, filepath.FromSlash(rel))
	info, err := os.Lstat(abs)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return ""
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return ""
	}
	file := assessmentFile{RelPath: rel, AbsPath: abs, Ext: strings.ToLower(filepath.Ext(rel)), Content: string(raw)}
	observations := map[string]*integrationObservation{}
	protoProviderObservation(file, observations)
	routeObservations(file, observations)
	openAPIObservations(file, observations)
	topicObservations(file, observations)
	mcpProviderObservations(file, observations)
	protocols := []string{}
	for _, o := range observations {
		if o.ProviderFiles[rel] {
			protocols = append(protocols, o.Protocol)
		}
	}
	if len(protocols) == 0 {
		return ""
	}
	sort.Strings(protocols)
	return "provider:" + protocols[0]
}

// SpecNeedFor measures the paths: which in-progress and closed specs declare
// each one in ### Artifacts, which are contract surfaces, and the level that
// follows (spec pose-spec-need-is-measured R2).
func (s Store) SpecNeedFor(source string, paths []string) (SpecNeed, error) {
	globs, err := s.ContractSurfaceGlobs()
	if err != nil {
		return SpecNeed{}, err
	}
	policy, err := LoadArtifactPolicy(s.Root)
	if err != nil {
		return SpecNeed{}, err
	}
	specs, err := s.ListSpecs("", "")
	if err != nil {
		return SpecNeed{}, err
	}
	declared := map[string]map[string]string{} // path -> slug -> status
	for _, sp := range specs {
		if sp.Status != "in-progress" && sp.Status != "done" {
			continue
		}
		if sp.Body == "" {
			full, err := s.GetSpec(sp.Slug)
			if err != nil || full == nil {
				continue
			}
			sp = *full
		}
		claims, _, _ := ParseArtifactClaims(sp, policy)
		for _, c := range claims {
			for _, p := range []string{c.Path, c.OldPath, c.NewPath} {
				if p == "" {
					continue
				}
				if declared[p] == nil {
					declared[p] = map[string]string{}
				}
				declared[p][sp.Slug] = sp.Status
			}
		}
	}
	need := SpecNeed{Source: source, Paths: []SpecNeedPath{}}
	inProgress, closed, contract := map[string]bool{}, map[string]bool{}, false
	for _, p := range paths {
		entry := SpecNeedPath{Path: p, Contract: s.ContractSurfaceOf(globs, p)}
		for slug, status := range declared[p] {
			if status == "done" {
				entry.Closed = append(entry.Closed, slug)
				closed[slug] = true
			} else {
				entry.InProgress = append(entry.InProgress, slug)
				inProgress[slug] = true
			}
		}
		sort.Strings(entry.InProgress)
		sort.Strings(entry.Closed)
		contract = contract || entry.Contract != ""
		need.Paths = append(need.Paths, entry)
	}
	keys := func(m map[string]bool) []string {
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	switch {
	case contract:
		need.Level = SpecNeedSpec
		need.Candidates = keys(inProgress)
	case len(inProgress) == 1:
		need.Level, need.Spec = SpecNeedReuse, keys(inProgress)[0]
	case len(inProgress) > 1:
		need.Level, need.Candidates = SpecNeedChoose, keys(inProgress)
	case len(closed) > 0:
		all := keys(closed)
		need.Level, need.Spec = SpecNeedClosed, all[0]
		if len(all) > 1 {
			need.Candidates = all
		}
	default:
		need.Level = SpecNeedNone
	}
	if need.Level != SpecNeedSpec {
		need.Questions = SpecNeedQuestions
	}
	return need, nil
}

// SettingKindGlobs is a JSON array of path globs.
const SettingKindGlobs = "globs"

// ParseSurfaceGlobs reads a JSON array of relative slash path globs: at most
// 256, each at most 256 bytes, with no `..` segment and valid path.Match
// segments.
func ParseSurfaceGlobs(text string) ([]string, error) {
	var globs []string
	if err := json.Unmarshal([]byte(text), &globs); err != nil || globs == nil {
		return nil, fmt.Errorf("must be a JSON array of path globs")
	}
	if len(globs) > 256 {
		return nil, fmt.Errorf("holds %d globs, more than 256", len(globs))
	}
	for _, glob := range globs {
		if glob == "" || len(glob) > 256 || strings.HasPrefix(glob, "/") || strings.Contains(glob, `\`) {
			return nil, fmt.Errorf("%q is not a relative slash path glob of at most 256 bytes", boundedSettingText(glob))
		}
		for _, seg := range strings.Split(glob, "/") {
			if seg == "" || seg == "." || seg == ".." {
				return nil, fmt.Errorf("%q has an empty, . or .. segment", boundedSettingText(glob))
			}
			if seg == "**" {
				continue
			}
			if _, err := path.Match(seg, ""); err != nil {
				return nil, fmt.Errorf("%q is not a valid glob: %v", boundedSettingText(glob), err)
			}
		}
	}
	return globs, nil
}

// TrailerAuditCommit is a commit the trailer audit names.
type TrailerAuditCommit struct {
	Commit string `json:"commit"`
	// Date is the committer date, RFC 3339.
	Date    string   `json:"date"`
	Subject string   `json:"subject"`
	Spec    string   `json:"spec,omitempty"`
	Paths   []string `json:"paths,omitempty"`
}

// SpecTrailerAudit reads the commits since the last release tag (spec
// pose-spec-need-is-measured R4): those with no POSE-Spec line that touch a
// declared contract surface, and those carrying the trailer of a spec that
// was already done in the commit's parent, other than a commit of derived
// outputs only (the index a closeout regenerates after closing). base is the
// tag; with no tag the audit reads nothing.
func (s Store) SpecTrailerAudit() (untrailed, closed []TrailerAuditCommit, base string, err error) {
	globs, err := s.ContractSurfaceGlobs()
	if err != nil {
		return nil, nil, "", err
	}
	git := func(args ...string) ([]byte, error) {
		return RawHistoryGit(s.Root, append([]string{"-c", "core.quotePath=false"}, args...)...).Output()
	}
	tag, terr := git("describe", "--tags", "--abbrev=0", "HEAD")
	if terr != nil {
		return nil, nil, "", nil
	}
	base = strings.TrimSpace(string(tag))
	out, err := git("log", "--no-merges", "--format=%x1e%H%x1f%cI%x1f%s%x1f%B%x1f", "--name-only", base+"..HEAD", "--")
	if err != nil {
		return nil, nil, base, fmt.Errorf("pose: commits since %s: %w", base, gitStderr(err))
	}
	type commit struct {
		TrailerAuditCommit
		specs []string
	}
	var commits []commit
	for _, rec := range strings.Split(string(out), "\x1e") {
		parts := strings.SplitN(rec, "\x1f", 5)
		if len(parts) < 5 {
			continue
		}
		c := commit{TrailerAuditCommit: TrailerAuditCommit{Commit: parts[0], Date: parts[1], Subject: parts[2]}}
		parts = parts[1:]
		for _, line := range strings.Split(parts[2], "\n") {
			if slug, ok := strings.CutPrefix(strings.TrimSpace(line), "POSE-Spec:"); ok && strings.TrimSpace(slug) != "" {
				c.specs = append(c.specs, strings.TrimSpace(slug))
			}
		}
		for _, p := range strings.Split(parts[3], "\n") {
			if p = strings.TrimSpace(p); p != "" {
				c.Paths = append(c.Paths, p)
			}
		}
		commits = append(commits, c)
	}
	specPath := map[string]string{}
	if specs, lerr := s.ListSpecs("done", ""); lerr == nil {
		for _, sp := range specs {
			rel := sp.Path
			if filepath.IsAbs(rel) {
				if r, rerr := filepath.Rel(s.Root, rel); rerr == nil {
					rel = r
				}
			}
			if rel != "" && !filepath.IsAbs(rel) {
				specPath[sp.Slug] = filepath.ToSlash(rel)
			}
		}
	}
	for _, c := range commits {
		if len(c.specs) == 0 {
			var touched []string
			for _, p := range c.Paths {
				for _, glob := range globs {
					if MatchSurfaceGlob(glob, p) {
						touched = append(touched, p)
						break
					}
				}
			}
			if len(touched) > 0 {
				u := c.TrailerAuditCommit
				u.Paths = touched
				untrailed = append(untrailed, u)
			}
			continue
		}
		// The index the closeout regenerates after closing carries the
		// closed spec's trailer by design: a commit of derived outputs only
		// is not a later change of the spec.
		derived := len(c.Paths) > 0
		for _, p := range c.Paths {
			derived = derived && IsDerivedRegeneration(p, true)
		}
		if derived {
			continue
		}
		for _, slug := range c.specs {
			rel := specPath[slug]
			if rel == "" {
				continue
			}
			parent, perr := git("show", c.Commit+"^:"+rel)
			if perr != nil || !specTextIsDone(parent) {
				continue
			}
			found := c.TrailerAuditCommit
			found.Spec, found.Paths = slug, nil
			closed = append(closed, found)
		}
	}
	return untrailed, closed, base, nil
}

// specTextIsDone reads status: done from a spec's frontmatter.
func specTextIsDone(raw []byte) bool {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return false
	}
	end := strings.Index(text[4:], "\n---")
	if end < 0 {
		return false
	}
	for _, line := range strings.Split(text[4:4+end], "\n") {
		if v, ok := strings.CutPrefix(line, "status:"); ok {
			return strings.TrimSpace(v) == "done"
		}
	}
	return false
}

// SpecTrailerRuleAdoptedAt is the day the closed-trailer rule was adopted
// (spec pose-spec-need-is-measured R4): a commit from that day on that
// carries a closed spec's trailer is an error; one before it predates the
// rule and is only counted.
const SpecTrailerRuleAdoptedAt = "2026-12-11"

// AfterSpecTrailerRule reports whether a committer date falls on or after
// the rule's adoption.
func AfterSpecTrailerRule(date string) bool {
	return len(date) >= 10 && date[:10] >= SpecTrailerRuleAdoptedAt
}
