package pose

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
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
	// Incomplete names the specs whose declarations could not be read: the
	// ownership measured without them may be missing an owner.
	Incomplete []string `json:"incomplete,omitempty"`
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
		// Both endpoints of a rename are paths the change touches (batch
		// round 28, rename-source-omitted).
		out, err := run("diff", "--no-renames", "--name-only", "-z", "HEAD")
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
		// A merge's paths are its change against its first parent, and a
		// rename names both endpoints (batch round 28, merge-commits-omitted,
		// rename-source-omitted).
		out, err := run("log", "--format=", "--name-only", "-z", "--no-renames", "--diff-merges=first-parent", rangeSpec, "--")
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

// gitStderr is Git's own explanation of a failed command: exec.ExitError
// holds it in a field, not a method (batch round 28,
// git-error-missing-detail).
func gitStderr(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(bytes.TrimSpace(exit.Stderr)) > 0 {
		return fmt.Errorf("%s (%v)", strings.TrimSpace(string(exit.Stderr)), exit)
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

// matchGlobSegments memoizes each (glob, name) suffix pair it settled, so
// several globstars cost at most len(glob)*len(name) states (batch round
// 28, glob-match-work).
func matchGlobSegments(glob, name []string) bool {
	failed := map[[2]int]bool{}
	var match func(g, n int) bool
	match = func(g, n int) bool {
		if failed[[2]int{g, n}] {
			return false
		}
		ok := matchGlobFrom(glob, name, g, n, match)
		if !ok {
			failed[[2]int{g, n}] = true
		}
		return ok
	}
	return match(0, 0)
}

func matchGlobFrom(globAll, nameAll []string, g, n int, match func(g, n int) bool) bool {
	glob, name := globAll[g:], nameAll[n:]
	for len(glob) > 0 {
		if glob[0] == "**" {
			for i := 0; i <= len(name); i++ {
				if match(len(globAll)-len(glob)+1, len(nameAll)-len(name)+i) {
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
	surface, _ := s.contractSurfaceOf(globs, rel, nil)
	return surface
}

// contractSurfaceOf is ContractSurfaceOf over the file in the checkout and
// the historical versions given: a provider deleted or changed in the range
// is still one (batch round 28, provider-version-mismatch).
func (s Store) contractSurfaceOf(globs []string, rel string, history [][]byte) (string, []string) {
	for _, glob := range globs {
		if MatchSurfaceGlob(glob, rel) {
			return "declared:" + glob, nil
		}
	}
	if isIntegrationTestFile(rel) || !assessmentPathEligible(rel) {
		return "", nil
	}
	var problems []string
	materials := append([][]byte{}, history...)
	if raw, ok, problem := s.readConfinedProvider(rel); ok {
		materials = append(materials, raw)
	} else if problem != "" {
		problems = append(problems, problem)
	}
	protocols := map[string]bool{}
	for _, raw := range materials {
		if len(raw) > maxAssessmentFileSize || hasGeneratedAssessmentHeader(raw) {
			continue
		}
		for _, p := range providerProtocols(filepath.Join(s.Root, filepath.FromSlash(rel)), rel, raw) {
			protocols[p] = true
		}
	}
	if len(protocols) == 0 {
		return "", problems
	}
	names := make([]string, 0, len(protocols))
	for p := range protocols {
		names = append(names, p)
	}
	sort.Strings(names)
	return "provider:" + names[0], problems
}

// assessmentPathEligible applies the assessment scan's directory rules to a
// relative path.
func assessmentPathEligible(rel string) bool {
	parts := strings.Split(rel, "/")
	for _, dir := range parts[:len(parts)-1] {
		if shouldSkipAssessmentDir(dir) {
			return false
		}
	}
	return true
}

// readConfinedProvider reads rel inside the project root only, every
// ancestor included, within the assessment's file bound (batch round 28,
// provider-reads-outside-root). A file that is absent, or is no regular
// file, is no provider; one that exists and cannot be read is a problem
// said, never dropped as if absent (batch round 34, spec-need Read7).
func (s Store) readConfinedProvider(rel string) ([]byte, bool, string) {
	unknown := func(why string) ([]byte, bool, string) {
		return nil, false, rel + ": " + why + ", so its provider evidence is unknown"
	}
	root, err := os.OpenRoot(s.Root)
	if err != nil {
		return unknown("the project root cannot be opened")
	}
	defer root.Close()
	native := filepath.FromSlash(rel)
	info, err := root.Lstat(native)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, ""
	}
	if err != nil {
		return unknown("it cannot be inspected")
	}
	if !info.Mode().IsRegular() {
		return nil, false, ""
	}
	if info.Size() > maxAssessmentFileSize {
		return nil, false, fmt.Sprintf("%s: %d bytes, over the %d-byte assessment bound, so it was not inspected", rel, info.Size(), maxAssessmentFileSize)
	}
	f, err := root.OpenFile(native, os.O_RDONLY|openNonBlockFlag, 0)
	if err != nil {
		return unknown("it cannot be opened")
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return unknown("it changed while it was read")
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxAssessmentFileSize+1))
	if err != nil {
		return unknown("its content cannot be read")
	}
	if len(raw) > maxAssessmentFileSize {
		return nil, false, fmt.Sprintf("%s: over the %d-byte assessment bound, so it was not inspected", rel, maxAssessmentFileSize)
	}
	return raw, true, ""
}

// providerProtocols runs the integration detectors over one file's content.
func providerProtocols(abs, rel string, raw []byte) []string {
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
	return protocols
}

// rangeVersions reads, without touching the checkout, the versions of rel at
// the range's boundaries: the commits it starts from and the ones it reaches.
// Without a range the change is the working tree against HEAD, and HEAD's
// version is read: a deleted provider is still one (batch round 33, N1). A
// version that exists and cannot be read is reported, never dropped as if
// absent (N8).
func rangeVersions(root, rangeSpec, rel string) ([][]byte, []string) {
	revs := []string{"HEAD"}
	if rangeSpec != "" {
		out, err := RawHistoryGit(root, "rev-parse", rangeSpec).Output()
		if err != nil {
			return nil, []string{rel + ": the range " + rangeSpec + " cannot be resolved, so its versions were not read"}
		}
		revs = nil
		for _, line := range strings.Fields(string(out)) {
			rev := strings.TrimPrefix(line, "^")
			if len(rev) < 7 || strings.HasPrefix(rev, "-") {
				continue
			}
			revs = append(revs, rev)
		}
	} else if RawHistoryGit(root, "rev-parse", "--verify", "-q", "HEAD^{commit}").Run() != nil {
		return nil, nil // no commit yet: nothing to compare with
	}
	var versions [][]byte
	var problems []string
	for _, rev := range revs {
		// Absence is what Git lists as none; a probe that fails is a
		// problem said (batch round 34, spec-need Read7).
		listed, err := RawHistoryGit(root, "ls-tree", "-z", "--full-name", rev, "--", rel).Output()
		if err != nil {
			problems = append(problems, rel+" at "+rev+": its presence cannot be read, so its provider evidence is unknown")
			continue
		}
		if len(listed) == 0 {
			continue // absent at this boundary
		}
		size, err := RawHistoryGit(root, "cat-file", "-s", rev+":"+rel).Output()
		n, perr := strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64)
		if err != nil || perr != nil {
			problems = append(problems, rel+" at "+rev+": its size cannot be read, so its provider evidence is unknown")
			continue
		}
		if n > maxAssessmentFileSize {
			problems = append(problems, fmt.Sprintf("%s at %s: %d bytes, over the %d-byte assessment bound, so it was not inspected", rel, rev, n, maxAssessmentFileSize))
			continue
		}
		raw, err := RawHistoryGit(root, "cat-file", "blob", rev+":"+rel).Output()
		if err != nil {
			problems = append(problems, rel+" at "+rev+": its content cannot be read, so its provider evidence is unknown")
			continue
		}
		versions = append(versions, raw)
	}
	return versions, problems
}

// SpecNeedFor measures the paths: which in-progress and closed specs declare
// each one in ### Artifacts, which are contract surfaces, and the level that
// follows (spec pose-spec-need-is-measured R2).
func (s Store) SpecNeedFor(source string, paths []string) (SpecNeed, error) {
	return s.SpecNeedForRange(source, "", paths)
}

// SpecNeedForRange is SpecNeedFor over a commit range: a path's provider
// status is read from its versions at the range's boundaries as well as
// from the checkout.
func (s Store) SpecNeedForRange(source, rangeSpec string, paths []string) (SpecNeed, error) {
	// The catalogue is listed once for the measurement: each owner's body
	// is read without listing it again (batch round 31, Q11).
	s = s.withSpecSnapshot()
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
	// A spec file the catalogue could not read is not listed: its claims
	// are unknown, and that is said, never taken for no owner (batch round
	// 30, M12).
	incomplete := s.unlistedSpecEntries(specs)
	// Each owner's body is read through one lookup over the listing, not a
	// relisting and scan of the catalogue per owner (batch round 32, N11).
	lookup, lookupErr := s.SpecLookup()
	for _, sp := range specs {
		if sp.Status != "in-progress" && sp.Status != "done" {
			continue
		}
		// A spec whose body or declarations cannot be read makes the
		// ownership evidence incomplete, and that is said (batch round 28,
		// malformed-claims-ignored).
		if sp.Body == "" {
			full, err := (*Spec)(nil), lookupErr
			if lookupErr == nil {
				full, err = lookup(sp.Slug)
			}
			if err != nil || full == nil {
				why := "the spec cannot be read"
				if err != nil {
					why += ": " + err.Error()
				}
				incomplete = append(incomplete, sp.Slug+": "+why)
				continue
			}
			sp = *full
		}
		claims, _, cerr := ParseArtifactClaims(sp, policy)
		if cerr != nil {
			incomplete = append(incomplete, sp.Slug+": its ### Artifacts cannot be read: "+cerr.Error())
		}
		for _, c := range claims {
			for _, p := range []string{c.Path, c.OldPath, c.NewPath} {
				if p == "" {
					continue
				}
				// A claim and a changed path are compared in one spelling
				// of the instance's layout: .pose/specs/a.md and
				// .pose/project/specs/a.md are one file (batch round 30,
				// M9).
				p = LayoutV1Path(p)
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
		versions, problems := rangeVersions(s.Root, rangeSpec, p)
		incomplete = append(incomplete, problems...)
		surface, unread := s.contractSurfaceOf(globs, p, versions)
		incomplete = append(incomplete, unread...)
		entry := SpecNeedPath{Path: p, Contract: surface}
		for slug, status := range declared[LayoutV1Path(p)] {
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
	sort.Strings(incomplete)
	need.Incomplete = incomplete
	return need, nil
}

// unlistedSpecEntries names the spec artifacts in the specs directory the
// catalogue did not list: a file or folder it could not read.
func (s Store) unlistedSpecEntries(listed []Spec) []string {
	paths := map[string]bool{}
	for _, sp := range listed {
		paths[filepath.Clean(sp.Path)] = true
	}
	entries, err := s.fsys().ReadDir(s.specsDir())
	if err != nil {
		return []string{"the specs directory cannot be listed: " + err.Error()}
	}
	out := []string{}
	for _, e := range entries {
		entry := filepath.Join(s.specsDir(), e.Name())
		switch {
		case e.IsDir():
			spec := filepath.Join(entry, "spec.md")
			_, err := s.fsys().Lstat(spec)
			switch {
			case err == nil:
				if !paths[spec] && !paths[entry] {
					out = append(out, e.Name()+": the spec cannot be read")
				}
			case !errors.Is(err, fs.ErrNotExist):
				// A folder that cannot be searched, as one without the
				// execute permission, hides whatever spec it holds: that is
				// said, never taken for no owner (batch round 33, N9).
				if !paths[entry] {
					out = append(out, e.Name()+": the folder cannot be inspected: "+err.Error())
				}
			case len(splitSpecFiles(s.fsys(), entry)) > 0 && !paths[entry]:
				out = append(out, e.Name()+": the spec cannot be read")
			}
		case strings.HasSuffix(e.Name(), ".md") && !strings.EqualFold(e.Name(), "README.md"):
			if !paths[entry] {
				out = append(out, e.Name()+": the spec cannot be read")
			}
		}
	}
	return out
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
	// Reason says why an index commit is not admissible.
	Reason string `json:"reason,omitempty"`
}

// SpecTrailerAudit reads the commits since the last release tag (spec
// pose-spec-need-is-measured R4): those with no POSE-Spec line that touch a
// declared contract surface, and those carrying the trailer of a spec that
// was already done in the commit's parent, other than a commit of derived
// outputs only (the index a closeout regenerates after closing). base is the
// tag; with no tag the audit reads nothing.
func (s Store) SpecTrailerAudit() (untrailed, closed []TrailerAuditCommit, base string, err error) {
	audit, err := s.TrailerAudit()
	return audit.Untrailed, audit.Closed, audit.Base, err
}

// TrailerAuditResult is what the trailer audit finds since the last release
// tag: commits with no trailer that touch a contract surface, commits that
// attach a closed spec, and index commits that are not admissible (ADR
// 2026-12-15-an-index-commit-carries-pose-index-not-a-spec).
type TrailerAuditResult struct {
	Untrailed, Closed, IndexInadmissible []TrailerAuditCommit
	Base                                 string
}

// TrailerAudit is SpecTrailerAudit with the audit of POSE-Index commits: one
// that is admissible is no change of any spec and is never untrailed; one
// that is not is reported with its Reason.
func (s Store) TrailerAudit() (TrailerAuditResult, error) {
	untrailed, closed, index, base, err := s.trailerAudit()
	return TrailerAuditResult{Untrailed: untrailed, Closed: closed, IndexInadmissible: index, Base: base}, err
}

func (s Store) trailerAudit() (untrailed, closed, index []TrailerAuditCommit, base string, err error) {
	globs, err := s.ContractSurfaceGlobs()
	if err != nil {
		return nil, nil, nil, "", err
	}
	git := func(args ...string) ([]byte, error) {
		return RawHistoryGit(s.Root, append([]string{"-c", "core.quotePath=false"}, args...)...).Output()
	}
	// The baseline is the nearest release tag, not any reachable tag; a
	// repository with no release tag has no baseline, and a history that
	// cannot be read is an error (batch round 28, wrong-release-boundary).
	// A tag the glob takes that is no release name (v2preview) is excluded
	// by name, so the nearest validated release is the baseline and the
	// commits after it stay audited (batch round 30, M4).
	listed, lerr := git("tag", "--list", "v[0-9]*", "--merged", "HEAD")
	if lerr != nil {
		return nil, nil, nil, "", fmt.Errorf("pose: the release tags cannot be read: %w", gitStderr(lerr))
	}
	describe := []string{"describe", "--tags", "--abbrev=0", "--match", "v[0-9]*", "--exclude", "*-*"}
	releases := 0
	for _, name := range strings.Fields(string(listed)) {
		if releaseTagName(name) {
			releases++
		} else {
			describe = append(describe, "--exclude", name)
		}
	}
	if releases == 0 {
		return nil, nil, nil, "", nil
	}
	tag, terr := git(append(describe, "HEAD")...)
	if terr != nil {
		return nil, nil, nil, "", fmt.Errorf("pose: the last release tag cannot be resolved: %w", gitStderr(terr))
	}
	base = strings.TrimSpace(string(tag))
	// Paths are NUL records, kept byte for byte; a merge is read against its
	// first parent and a rename names both endpoints (batch round 28,
	// audit-path-quoting, merge-commits-omitted, rename-source-omitted).
	out, err := git("log", "-z", "--no-renames", "--diff-merges=first-parent", "--format=%x1e%H%x1f%cI%x1f%s%x1f%P%x1f%B%x1f", "--name-only", base+"..HEAD", "--")
	if err != nil {
		return nil, nil, nil, base, fmt.Errorf("pose: commits since %s: %w", base, gitStderr(err))
	}
	type commit struct {
		TrailerAuditCommit
		specs []string
		body  string
	}
	var commits []commit
	for _, rec := range strings.Split(string(out), "\x1e") {
		parts := strings.SplitN(rec, "\x1f", 6)
		if len(parts) < 6 {
			continue
		}
		merge := len(strings.Fields(parts[3])) > 1
		parts = append(parts[:3], parts[4:]...)
		c := commit{TrailerAuditCommit: TrailerAuditCommit{Commit: parts[0], Date: parts[1], Subject: parts[2]}, body: parts[3]}
		for _, line := range strings.Split(parts[3], "\n") {
			if slug, ok := strings.CutPrefix(strings.TrimSpace(line), "POSE-Spec:"); ok && strings.TrimSpace(slug) != "" {
				c.specs = append(c.specs, strings.TrimSpace(slug))
			}
		}
		names := strings.TrimPrefix(strings.TrimPrefix(parts[4], "\x00"), "\n")
		// A merge brings commits the walk reads one by one; what the merge
		// itself changes is only what differs from every parent, such as a
		// conflict's resolution (spec pose-check-warnings-are-real R3).
		if merge {
			own, derr := git("diff-tree", "-z", "--no-commit-id", "--name-only", "--cc", "--no-renames", c.Commit)
			if derr != nil {
				return nil, nil, nil, base, fmt.Errorf("pose: what merge %s changes itself cannot be read: %w", c.Commit, gitStderr(derr))
			}
			names = string(own)
		}
		for _, p := range strings.Split(names, "\x00") {
			if p != "" {
				c.Paths = append(c.Paths, p)
			}
		}
		commits = append(commits, c)
	}
	specPath := map[string]string{}
	if specs, lerr := s.ListSpecs("", ""); lerr == nil {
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
		// An index commit is judged by its own admission and is no change
		// of any spec (ADR 2026-12-15-an-index-commit-carries-pose-index-
		// not-a-spec).
		if generations, _ := IndexCommitTrailers(c.body); len(generations) > 0 {
			commit := c.Commit
			why := IndexCommitInadmissible(s.Root, c.Paths, c.body, func(p string) ([]byte, error) {
				return git("show", commit+":"+p)
			})
			if why != "" {
				found := c.TrailerAuditCommit
				found.Reason = why
				index = append(index, found)
			}
			continue
		}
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
			// The spec is resolved at the commit's parent, whatever its
			// layout and wherever it lives there: a spec relocated or
			// removed since is still judged (batch round 28,
			// closed-status-from-checkout).
			done, derr := s.specDoneAtParent(git, c.Commit, slug, specPath[slug])
			if derr != nil {
				return nil, nil, nil, base, derr
			}
			if !done {
				continue
			}
			found := c.TrailerAuditCommit
			found.Spec, found.Paths = slug, nil
			closed = append(closed, found)
		}
	}
	return untrailed, closed, index, base, nil
}

// releaseTagName reports a release tag: v, then digits and dots, with no
// pre-release suffix.
func releaseTagName(name string) bool {
	// The release lifecycle's own vX.Y.Z, stable only (batch round 34,
	// spec-need Tag7).
	return ValidateReleaseVersion(name) == nil && !strings.Contains(name, "-")
}

// specDoneAtParent reports whether spec slug was done in commit's parent:
// the path it has now, or any single-file or split layout of the slug in the
// parent's specs directory. A root commit has no parent; a history read that
// fails is an error.
func (s Store) specDoneAtParent(git func(...string) ([]byte, error), commit, slug, current string) (bool, error) {
	parent := commit + "^"
	if _, err := git("rev-parse", "--verify", "-q", parent+"^{commit}"); err != nil {
		return false, nil
	}
	specsDir := filepath.ToSlash(InstanceRel(s.Root, "specs"))
	listing, err := git("ls-tree", "-r", "--name-only", "-z", parent, "--", specsDir)
	if err != nil {
		return false, fmt.Errorf("pose: the specs of %s cannot be listed: %w", parent, gitStderr(err))
	}
	candidates := []string{}
	if current != "" {
		candidates = append(candidates, current)
	}
	// A spec is named as the catalogue names it: a flat file or a
	// directory whose name, without its date, is the slug, never one that
	// only ends with it (other-alpha is not alpha); a directory's spec.md
	// takes precedence over its STATUS.md (batch round 30, M6).
	listed := map[string]bool{}
	for _, p := range strings.Split(string(listing), "\x00") {
		listed[p] = p != ""
	}
	for _, p := range strings.Split(string(listing), "\x00") {
		if p == "" || p == current {
			continue
		}
		base, dirPath := path.Base(p), path.Dir(p)
		dir := path.Base(dirPath)
		inSpecsDir := dirPath == specsDir
		single := inSpecsDir && path.Ext(base) == ".md" && specFilenameSlug(strings.TrimSuffix(base, ".md")) == slug
		folder := path.Dir(dirPath) == specsDir && specFilenameSlug(dir) == slug
		split := folder && (base == "spec.md" || base == "STATUS.md" && !listed[path.Join(dirPath, "spec.md")])
		if single || split {
			candidates = append(candidates, p)
		}
	}
	for _, rel := range candidates {
		if path.Ext(rel) == "" {
			rel = path.Join(rel, "spec.md")
		}
		raw, err := git("show", parent+":"+rel)
		if err != nil {
			continue
		}
		// Only a split directory's STATUS.md is a status file, as the
		// catalogue reads it; a flat status.md is a spec like any other
		// (batch round 31, Q13).
		if path.Base(rel) == "STATUS.md" && path.Dir(rel) != specsDir {
			if strings.Contains(strings.ToLower(string(raw)), "done") {
				return true, nil
			}
			continue
		}
		if specTextSlug(raw, slug) && specTextIsDone(raw) {
			return true, nil
		}
	}
	return false, nil
}

// specFrontmatter reads a spec's terminated frontmatter as the catalogue
// does: comments and quotes cleaned (batch round 30, M7).
func specFrontmatter(raw []byte) (map[string]string, bool) {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	// The delimiters are read as SplitFrontmatter, the catalogue and lint
	// read them: a line of three dashes, surrounding spaces allowed (batch
	// round 35, spec-need Delimiter8).
	if !frontmatterTerminated(text) {
		return nil, false
	}
	fm, _ := SplitFrontmatter(text)
	return fm, true
}

// frontmatterTerminated reports whether text opens with a frontmatter
// delimiter line and closes it, as SplitFrontmatter reads them.
func frontmatterTerminated(text string) bool {
	first, rest, _ := strings.Cut(text, "\n")
	if strings.TrimSpace(first) != "---" {
		return false
	}
	for rest != "" {
		line, tail, _ := strings.Cut(rest, "\n")
		if strings.TrimSpace(line) == "---" {
			return true
		}
		rest = tail
	}
	return false
}

// specTextSlug reports whether a spec's frontmatter names slug, or names no
// slug at all.
func specTextSlug(raw []byte, slug string) bool {
	fm, ok := specFrontmatter(raw)
	if !ok {
		return false
	}
	declared, has := fm["slug"]
	return !has || declared == "" || declared == slug
}

// specTextIsDone reads status: done from a spec's frontmatter.
func specTextIsDone(raw []byte) bool {
	fm, ok := specFrontmatter(raw)
	return ok && fm["status"] == "done"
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
