package cli

// Native lint-spec gate. It preserves the published lifecycle verdicts and
// stable machine metrics without an external runtime.

import (
	"github.com/harne8/pose-mcp/internal/core"

	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	posepkg "github.com/harne8/pose-mcp/internal/pose"
)

var (
	requiredSections = []string{"Intent", "Requirements", "Technical Plan", "Tasks", "Validation", "Final Report"}
	optionalSections = []string{"Decisions"}
	validStatus      = map[string]bool{"draft": true, "in-progress": true, "done": true, "blocked": true, "superseded": true, "abandoned": true}

	validDispositions       = posepkg.KnownFollowupDispositions
	dispositionNeedsTarget  = map[string]bool{"spawned": true, "covered": true, "duplicate": true, "wont-do": true}
	dispositionSlugTargeted = map[string]bool{"spawned": true, "covered": true, "duplicate": true}

	headingRE      = regexp.MustCompile(`^##\s+\d+\.\s+(.+?)\s*$`)
	subheadingRE   = regexp.MustCompile(`^###\s+(.+?)\s*$`)
	placeholderRE  = regexp.MustCompile(`^\s*<!--.*-->\s*$`)
	emptyBulletRE  = regexp.MustCompile(`^\s*-\s*$`)
	metaLineRE     = regexp.MustCompile(`^\s*-\s*[A-Za-zÀ-ÿ ]+:\s*$`)
	htmlCommentRE  = regexp.MustCompile(`(?s)<!--.*?-->`)
	bulletRE       = regexp.MustCompile(`^\s*-\s+(.*\S)\s*$`)
	dispositionRE  = regexp.MustCompile(`^\[\s*([a-z-]+)\s*(?::\s*(.+?))?\s*\]\s*(.*)$`)
	frontmatterRE  = regexp.MustCompile(`(?s)^---\s*\n(.*?)\n---\s*\n`)
	inlineCommRE   = regexp.MustCompile(`\s+#.*$`)
	acceptanceIDRE = regexp.MustCompile(`^\s*-\s*R(\d+)\s*(?:\[(\w+)\])?\s*[:—-]`)
	depSlugRE      = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
)

func lintParseFrontmatter(text string) map[string]string {
	m := frontmatterRE.FindStringSubmatch(text)
	fields := map[string]string{}
	if m == nil {
		return fields
	}
	for _, line := range strings.Split(m[1], "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") || !strings.Contains(line, ":") {
			continue
		}
		key, value, _ := strings.Cut(line, ":")
		value = strings.TrimSpace(inlineCommRE.ReplaceAllString(value, ""))
		fields[strings.TrimSpace(key)] = value
	}
	return fields
}

func isContentLine(line string) bool {
	stripped := strings.TrimSpace(line)
	switch {
	case stripped == "", stripped == "---":
		return false
	case placeholderRE.MatchString(line),
		emptyBulletRE.MatchString(line),
		subheadingRE.MatchString(line),
		metaLineRE.MatchString(line):
		return false
	}
	return true
}

func splitLintSections(text string) map[string][]string {
	sections := map[string][]string{}
	var name string
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if m := headingRE.FindStringSubmatch(line); m != nil {
			if name != "" {
				sections[name] = lines
			}
			name = strings.TrimSpace(m[1])
			lines = nil
			continue
		}
		lines = append(lines, line)
	}
	if name != "" {
		sections[name] = lines
	}
	return sections
}

func classifySection(lines []string) string {
	content, hasAny := 0, false
	for _, l := range lines {
		if isContentLine(l) {
			content++
		}
		if strings.TrimSpace(l) != "" {
			hasAny = true
		}
	}
	if content > 0 {
		return "filled"
	}
	if hasAny {
		return "skeleton"
	}
	return "empty"
}

// warnMisplacedFollowupMeta names the one format POSE reads for follow-up
// ownership, for an item that wrote it some other way.
func warnMisplacedFollowupMeta(stderr io.Writer, locale cliLocale, slug, content string) {
	snippet := content
	if len([]rune(snippet)) > 60 {
		snippet = string([]rune(snippet)[:60]) + "…"
	}
	fmt.Fprintf(stderr, cliText(locale,
		"[WARNING] %s: follow-up ownership is outside the trailing group and is ignored — end the bullet with '(owner:@alias crit:low|medium|high review:YYYY-MM-DD)' → \"%s\"\n",
		"[AVISO] %s: ownership do follow-up está fora do grupo final e é ignorado — termine o bullet com '(owner:@alias crit:low|medium|high review:YYYY-MM-DD)' → \"%s\"\n"),
		slug, snippet)
}

// extractFollowups returns each follow-up bullet with its continuation lines
// joined, the way `pose followups` reads it: a bullet runs until the next
// bullet, heading or blank line. Reading only the first line made the lint
// report a wrapped "(owner:… review:…)" group as unowned while `pose
// followups` read the same item as owned (spec pose-one-follow-up-format).
func extractFollowups(finalReport []string) []string {
	var bullets []string
	in := false
	current := -1
	for _, line := range finalReport {
		if m := subheadingRE.FindStringSubmatch(line); m != nil {
			in = strings.HasPrefix(strings.ToLower(strings.TrimSpace(m[1])), "follow-up")
			current = -1
			continue
		}
		if !in {
			continue
		}
		if m := bulletRE.FindStringSubmatch(line); m != nil {
			bullets = append(bullets, strings.TrimSpace(m[1]))
			current = len(bullets) - 1
			continue
		}
		if current >= 0 {
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				bullets[current] += " " + trimmed
			} else {
				current = -1
			}
		}
	}
	return bullets
}

func collectSpecSlugs(specsDir string) map[string]bool {
	slugs := map[string]bool{}
	if filepath.Base(specsDir) != "specs" {
		if _, err := os.Stat(posepkg.InstancePath(specsDir, "specs")); err == nil {
			specsDir = posepkg.InstancePath(specsDir, "specs")
		} else if _, err := os.Stat(filepath.Join(specsDir, "specs")); err == nil {
			specsDir = filepath.Join(specsDir, "specs")
		}
	}
	entries, err := os.ReadDir(specsDir)
	if err != nil {
		return slugs
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			specMD := filepath.Join(specsDir, name, "spec.md")
			if b, err := os.ReadFile(specMD); err == nil {
				if slug := lintParseFrontmatter(string(b))["slug"]; slug != "" {
					slugs[slug] = true
				} else {
					slugs[name] = true
				}
			}
		} else if strings.HasSuffix(name, ".md") && !strings.EqualFold(name, "README.md") {
			specMD := filepath.Join(specsDir, name)
			if b, err := os.ReadFile(specMD); err == nil {
				if slug := lintParseFrontmatter(string(b))["slug"]; slug != "" {
					slugs[slug] = true
				}
				base := strings.TrimSuffix(name, ".md")
				slugs[base] = true
				if m := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-(.*)$`).FindStringSubmatch(base); m != nil {
					slugs[m[1]] = true
				}
			}
		}
	}
	return slugs
}

func lintParseDependsOn(value string) []string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		value = value[1 : len(value)-1]
	}
	var out []string
	for _, item := range strings.Split(value, ",") {
		if t := strings.TrimSpace(item); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func siblingSpecContent(specsDir, slug string) (string, bool) {
	if filepath.Base(specsDir) != "specs" {
		if _, err := os.Stat(posepkg.InstancePath(specsDir, "specs")); err == nil {
			specsDir = posepkg.InstancePath(specsDir, "specs")
		} else if _, err := os.Stat(filepath.Join(specsDir, "specs")); err == nil {
			specsDir = filepath.Join(specsDir, "specs")
		}
	}
	if b, err := os.ReadFile(filepath.Join(specsDir, slug, "spec.md")); err == nil {
		return string(b), true
	}
	if b, err := os.ReadFile(filepath.Join(specsDir, slug+".md")); err == nil {
		return string(b), true
	}
	entries, err := os.ReadDir(specsDir)
	if err != nil {
		return "", false
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			if strings.HasSuffix(name, "-"+slug) || strings.HasSuffix(name, "_"+slug) {
				if b, err := os.ReadFile(filepath.Join(specsDir, name, "spec.md")); err == nil {
					fm := lintParseFrontmatter(string(b))
					if fm["slug"] == slug || fm["slug"] == "" {
						return string(b), true
					}
				}
			}
		} else if strings.HasSuffix(name, ".md") && !strings.EqualFold(name, "README.md") {
			base := strings.TrimSuffix(name, ".md")
			if base == slug || strings.HasSuffix(base, "-"+slug) || strings.HasSuffix(base, "_"+slug) {
				if b, err := os.ReadFile(filepath.Join(specsDir, name)); err == nil {
					fm := lintParseFrontmatter(string(b))
					if fm["slug"] == slug || fm["slug"] == "" {
						return string(b), true
					}
				}
			}
		}
	}
	for _, e := range entries {
		var path string
		if e.IsDir() {
			path = filepath.Join(specsDir, e.Name(), "spec.md")
		} else if strings.HasSuffix(e.Name(), ".md") && !strings.EqualFold(e.Name(), "README.md") {
			path = filepath.Join(specsDir, e.Name())
		}
		if path != "" {
			if b, err := os.ReadFile(path); err == nil {
				fm := lintParseFrontmatter(string(b))
				if fm["slug"] == slug {
					return string(b), true
				}
			}
		}
	}
	return "", false
}

func siblingSpecStatus(specsDir, slug string) string {
	if content, ok := siblingSpecContent(specsDir, slug); ok {
		return lintParseFrontmatter(content)["status"]
	}
	return ""
}

// lintFollowupDisposition mirrors lint_followup_disposition: returns the
// disposition ("" when absent) and an error message ("" when valid).
func lintFollowupDisposition(content string, knownSlugs map[string]bool, currentSlug string, locale cliLocale) (string, string) {
	m := dispositionRE.FindStringSubmatch(content)
	if m == nil {
		return "", cliText(locale, "missing disposition (expected [open|spawned|covered|duplicate|done|wont-do] prefix)", "sem disposição (esperado prefixo [open|spawned|covered|duplicate|done|wont-do])")
	}
	disposition, target := m[1], strings.TrimSpace(m[2])
	if !validDispositions[disposition] {
		return disposition, fmt.Sprintf(cliText(locale, "invalid disposition: [%s]", "disposição inválida: [%s]"), disposition)
	}
	if dispositionNeedsTarget[disposition] && target == "" {
		kind := "slug"
		if disposition == "wont-do" {
			kind = cliText(locale, "reason", "motivo")
		}
		return disposition, fmt.Sprintf(cliText(locale, "disposition [%s] requires a %s (use [%s: <%s>])", "disposição [%s] exige %s (use [%s: <%s>])"), disposition, kind, disposition, kind)
	}
	if knownSlugs != nil && dispositionSlugTargeted[disposition] && strings.HasPrefix(target, "xref:") {
		if reason := lintQualifiedFollowupTarget(target); reason != "" {
			return disposition, fmt.Sprintf(cliText(locale, "disposition [%s: %s] %s", "disposição [%s: %s] %s"), disposition, target, reason)
		}
		return disposition, ""
	}
	if knownSlugs != nil && dispositionSlugTargeted[disposition] {
		if currentSlug != "" && target == currentSlug {
			return disposition, fmt.Sprintf(cliText(locale, "disposition [%s] points to the current spec (%s)", "disposição [%s] aponta para a própria spec (%s)"), disposition, target)
		}
		if !knownSlugs[target] {
			return disposition, fmt.Sprintf(cliText(locale, "disposition [%s: %s] points to a missing spec", "disposição [%s: %s] aponta para spec inexistente"), disposition, target)
		}
	}
	return disposition, ""
}

// lintQualifiedFollowupTarget checks a disposition target in another project
// (spec pose-followup-dispositions-accept-qualified-refs). What can be checked
// is: a bound project must hold the spec. An unbound project is not evidence
// that the spec is missing — the other repository is simply not here — so the
// target is accepted, and verified wherever both projects are bound.
func lintQualifiedFollowupTarget(target string) string {
	ref, err := posepkg.ParseArtifactRef(target)
	if err != nil {
		return "is not a valid qualified reference (xref:<project>/spec:<slug>)"
	}
	if ref.Kind != "spec" {
		return "names a " + ref.Kind + "; only a spec can take over a follow-up"
	}
	root, err := projectRoot()
	if err != nil {
		return ""
	}
	resolver, project, err := posepkg.EnvironmentArtifactResolver(root, "")
	if err != nil {
		return "cannot be checked: " + err.Error()
	}
	resolution := resolver.Resolve(project, target)
	switch {
	case resolution.Resolved:
		return ""
	case resolution.State == "unknown-project" || resolution.State == "unavailable-project" || resolution.State == "unauthorized-project":
		return ""
	default:
		return "does not resolve: " + resolution.State
	}
}

type ridEntry struct {
	id   string
	crit string
}

func parseRequirementIDs(lines []string) []ridEntry {
	var ids []ridEntry
	for _, line := range lines {
		if m := acceptanceIDRE.FindStringSubmatch(line); m != nil {
			ids = append(ids, ridEntry{"R" + m[1], m[2]})
		}
	}
	return ids
}

func parseISOInstant(value string) (time.Time, bool) {
	value = strings.Trim(strings.TrimSpace(value), `"'`)
	if value == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, value); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// completedBeforeCreated reports whether a completion precedes its creation.
// Two bare dates carry no zone: POSE stamps them in UTC (`new-spec`, `close`)
// while a person filling one in writes their local date, and the two differ by
// at most one day. A spec created at 23:30 in UTC-3 is stamped with tomorrow's
// UTC date and closed the same evening with today's local one, so one day of
// apparent regression is that skew, not an error. Instants are compared exactly
// (spec calendar-dates-tolerate-utc-stamping).
func completedBeforeCreated(created, completed time.Time, bothDates bool) bool {
	if bothDates {
		return completed.Before(created.AddDate(0, 0, -1))
	}
	return completed.Before(created)
}

// lintOneSpec lints a single spec.md, printing the same machine lines and
// stderr diagnostics as the python engine. Returns 0/1 (2 on IO error).
// specFindings routes one spec's lint findings through the renderer. They are
// the command's result, so they belong on stdout: they used to go to stderr,
// where `pose lint-spec 2>/dev/null` dropped them silently while other commands
// kept theirs (spec pose-cli-output-rendering-system R4).
type specFindings struct {
	r    *cliout.Renderer
	slug string
}

func (f specFindings) finding(state cliout.State, code, message string) {
	f.r.Finding(cliout.Finding{State: state, Code: code, Path: f.slug, Message: message})
}

// sectionState reads the section's own requiredness: a missing required section
// is an error, an optional one a warning.
func sectionState(required bool) cliout.State {
	if required {
		return cliout.StateError
	}
	return cliout.StateWarning
}

// lintProjectRoot is the directory that holds the .pose tree of specPath:
// the nearest .pose whose specs directory holds the spec, so a folder spec
// named .pose is not taken for the instance (batch round 14, N11).
func lintProjectRoot(specPath string) string {
	// Layout 1 keeps specs in .pose/specs, layout 2 in .pose/project/specs:
	// both name the same project root (batch round 22, N601, LR3-PolicyRoot).
	child := filepath.Base(specPath)
	dir := filepath.Dir(specPath)
	grandchild := ""
	for {
		if filepath.Base(dir) == ".pose" && (child == "specs" || (child == "project" && grandchild == "specs")) {
			return filepath.Dir(dir)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return filepath.Dir(filepath.Dir(specPath))
		}
		grandchild, child, dir = child, filepath.Base(dir), parent
	}
}

func lintOneSpec(specPath string, requiredOnly, readyCheck bool, stdout, stderr io.Writer, designCheck ...bool) int {
	return lintOneSpecWith(newLintInputs(), render(stdout, stderr), true, specPath, requiredOnly, readyCheck, stderr, len(designCheck) > 0 && designCheck[0])
}

// lintInputs belongs to one serial lint invocation. Preserve nested Git
// roots by resolving each directory separately. Do not use the slug set as
// authority for identity resolution: it is just the follow-up spelling check.
type lintInputs struct {
	visiting *posepkg.Spec
	project  string
	roots    map[string]string
	slugs    map[string]map[string]bool
	cwd      func() (string, error)
}

// The serial visitor has already checked uniqueness and metadata. Only
// this body belongs to this iteration. Other roots and slugs still resolve
// independently. VisitSpecs audits the catalogue and bodies before success.
func (in *lintInputs) lookup(root string) func(string) (*posepkg.Spec, error) {
	return func(slug string) (*posepkg.Spec, error) {
		if in.visiting != nil && in.project == root && in.visiting.Slug == slug {
			sp := *in.visiting
			return &sp, nil
		}
		return lintCatalogFor(root).getSpec(slug)
	}
}

func newLintInputs() *lintInputs {
	return &lintInputs{roots: make(map[string]string), slugs: make(map[string]map[string]bool), cwd: sync.OnceValues(projectRoot)}
}

func (in *lintInputs) rootAt(dir string) (string, error) {
	if root, ok := in.roots[dir]; ok {
		return root, nil
	}
	root, err := projectRootAt(dir)
	if err == nil {
		in.roots[dir] = root
	}
	return root, err
}

func (in *lintInputs) followupSlugs(dir string) map[string]bool {
	if _, ok := in.slugs[dir]; !ok {
		in.slugs[dir] = collectSpecSlugs(dir)
	}
	return in.slugs[dir]
}

// lintOneSpecWith lints one spec through r. A caller that lints many specs into
// one machine document passes fields=false: the per-spec `spec.*` fields would
// collide in the document's field map, and every finding already names its spec.
func lintOneSpecWith(inputs *lintInputs, r *cliout.Renderer, fields bool, specPath string, requiredOnly, readyCheck bool, stderr io.Writer, checkDesign bool) int {
	field := func(name, value string) {
		if fields {
			r.Field(name, value)
		}
	}
	locale := cliLocaleValue()
	raw, err := os.ReadFile(specPath)
	if err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: spec not found: %s\n", "Erro: spec ausente: %s\n"), specPath)
		return 2
	}
	frontmatter := lintParseFrontmatter(string(raw))
	text := htmlCommentRE.ReplaceAllString(string(raw), "")
	sections := splitLintSections(text)
	// The identity the catalogue resolves: a slug that is only a template
	// comment is absent there, so it is here (batch review round 10, F2).
	// Read with the catalogue's own parser, so a frontmatter the two parsers
	// read differently (a leading space before the fence) names the same
	// spec (batch round 14, N9).
	catalogueFrontmatter, _ := posepkg.SplitFrontmatter(string(raw))
	slug := catalogueFrontmatter["slug"]
	if slug == "" {
		// The slug the index resolves for this path (batch review round 3
		// of pose-lint-spec-validates-delivery-profiles, F1).
		slug = posepkg.SpecSlugForPath(specPath)
	}
	lint := specFindings{r: r, slug: slug}
	if frontmatter["status"] == "superseded" {
		if canonical, ok := posepkg.VerifiedTransferStub(lintProjectRoot(specPath), slug, string(raw)); ok {
			// A verified redirect owns no requirements or lifecycle of its
			// own; the canonical task is linted where it lives.
			field("spec.redirect", canonical.String())
			return 0
		}
	}
	lineageFailures := 0
	if links := posepkg.RemediationValues(frontmatter["remediates"]); len(links) > 0 {
		root, lineageErr := inputs.rootAt(filepath.Dir(specPath))
		if lineageErr == nil {
			lineageErr = posepkg.Remediations(posepkg.Store{Root: root}).ValidateRemediationLineage(posepkg.Spec{Slug: slug, Remediates: links})
		}
		if lineageErr != nil {
			lint.finding(cliout.StateError, "remediation-lineage", lineageErr.Error())
			lineageFailures++
		}
		field("spec.remediation.links", strconv.Itoa(len(links)))
		field("spec.remediation.failures", strconv.Itoa(lineageFailures))
	}
	designFailures := 0
	emitDesignBasis := func() {
		if !checkDesign {
			return
		}
		root, rootErr := inputs.rootAt(filepath.Dir(specPath))
		if rootErr != nil {
			root = ""
		}
		report := posepkg.ValidateDesignBasis(string(raw), root)
		// Buffered so the fields follow the findings, as they always have.
		designFields := [][2]string{}
		designFields = append(designFields, [2]string{"spec.design_basis.present", strconv.FormatBool(report.HasSection)})
		designFields = append(designFields, [2]string{"spec.design_basis.assumptions", strconv.Itoa(len(report.Assumptions))})
		designFields = append(designFields, [2]string{"spec.design_basis.decisions", strconv.Itoa(len(report.Decisions))})
		designFields = append(designFields, [2]string{"spec.design_basis.diagnostics", strconv.Itoa(len(report.Diagnostics))})
		errors, warnings := 0, 0
		for _, diagnostic := range report.Diagnostics {
			state := cliout.StateWarning
			if diagnostic.Severity == "error" {
				state = cliout.StateError
				errors++
			} else {
				warnings++
			}
			message := fmt.Sprintf("design basis line %d: %s", diagnostic.Line, diagnostic.Message)
			lint.finding(state, "design-basis/"+diagnostic.Code, message)
		}
		designFailures = errors
		designFields = append(designFields, [2]string{"spec.design_basis.errors", strconv.Itoa(errors)})
		designFields = append(designFields, [2]string{"spec.design_basis.warnings", strconv.Itoa(warnings)})
		if report.Digest != "" {
			designFields = append(designFields, [2]string{"spec.design_basis.digest", report.Digest})
		}
		for _, f := range designFields {
			field(f[0], f[1])
		}
	}

	// The verdicts delegated adjudications recorded on this spec (spec
	// pose-delegated-verdict-destinations R1): a question the current bundle's
	// adjudication says does not hold fails the lint; one it cannot determine,
	// and a record that does not verify, are warned about.
	adjudicationFailures := 0
	if root, err := inputs.rootAt(filepath.Dir(specPath)); err == nil {
		if adjudications, err := posepkg.Verdicts(posepkg.Store{Root: root}).SpecAdjudications(slug); err == nil && len(adjudications) > 0 {
			for _, a := range adjudications {
				switch {
				case !a.Verified:
					lint.finding(cliout.StateWarning, "adjudication", fmt.Sprintf(cliText(locale, "%s does not verify: %s", "%s não verifica: %s"), a.Path, a.Why))
				case !a.Current:
					continue
				default:
					for _, q := range a.Record.Questions {
						switch q.Verdict {
						case posepkg.AdjudicationDoesNotHold:
							lint.finding(cliout.StateError, "adjudication", fmt.Sprintf(cliText(locale, "%s does not hold, adjudicated by %s: %s", "%s não se sustenta, adjudicado por %s: %s"), q.ID, a.Record.RunID, q.Rationale))
							adjudicationFailures++
						case posepkg.AdjudicationCannotDetermine:
							lint.finding(cliout.StateWarning, "adjudication", fmt.Sprintf(cliText(locale, "%s cannot be determined, adjudicated by %s: %s", "%s não pôde ser determinado, adjudicado por %s: %s"), q.ID, a.Record.RunID, q.Rationale))
						}
					}
				}
			}
			field("spec.adjudications", strconv.Itoa(len(adjudications)))
			field("spec.adjudications.failures", strconv.Itoa(adjudicationFailures))
		}
	}
	// A malformed accepted limit is not sealed: the review then judges the
	// spec as if the limit did not exist. The plain lint says so too, not
	// only the readiness check, since specs in progress are the ones a batch
	// seals (spec pose-engine-diagnoses-operating-pitfalls; batch round 29,
	// N12History: limits named L-harne8 and L-historical were never sealed).
	limitFailures := 0
	terminal := false
	switch strings.TrimSpace(strings.SplitN(frontmatter["status"], "#", 2)[0]) {
	case "done", "superseded", "abandoned":
		// A closed spec's limits were sealed, or not, when it was reviewed;
		// it takes no edit now.
		terminal = true
	}
	if !readyCheck && !terminal {
		if _, limitProblems := posepkg.ParseAcceptedLimits(string(raw)); len(limitProblems) > 0 {
			// Advisory in the plain lint, as every diagnostic that would
			// change a result accepted today starts (Intent); the readiness
			// check still refuses it (batch round 30, N8).
			for _, problem := range limitProblems {
				lint.finding(cliout.StateWarning, "limits", problem+" — the review does not see this limit")
			}
		}
	}
	if readyCheck {
		failures := 0
		for _, name := range []string{"Intent", "Requirements", "Technical Plan"} {
			lines, ok := sections[name]
			if !ok || classifySection(lines) != "filled" {
				lint.finding(cliout.StateError, "dor", fmt.Sprintf(cliText(locale, "DoR: section %s is missing, empty, or skeletal", "DoR: seção %s ausente/vazia/esquelética"), name))
				failures++
			}
		}
		if len(parseRequirementIDs(sections["Requirements"])) == 0 {
			lint.finding(cliout.StateError, "dor", cliText(locale, "DoR: no acceptance criterion has a stable ID (use '- R<N>: ...' bullets in Requirements)", "DoR: nenhum acceptance criterion com ID estável (use bullets '- R<N>: ...' em Requirements)"))
			failures++
		}
		for _, ref := range lintParseDependsOn(frontmatter["depends_on"]) {
			if _, err := posepkg.ParseArtifactRef(ref); err == nil {
				continue
			}
			lint.finding(cliout.StateError, "dor", fmt.Sprintf(cliText(locale, "DoR: invalid depends_on reference: '%s'", "DoR: ref inválida em depends_on: '%s'"), ref))
			failures++
		}
		// Accepted limits (spec pose-review-declared-threat-model R4): each
		// says why it is accepted, and an ADR that names the spec names each
		// limit, so the decision record carries what the review will treat as
		// out of scope.
		// The raw text, as the review plan reads it: text has its comments
		// stripped, which would hide a comment the plan refuses (spec
		// pose-review-declared-limits-followups, review round 1, N1).
		limits, limitProblems := posepkg.ParseAcceptedLimits(string(raw))
		for _, problem := range limitProblems {
			lint.finding(cliout.StateError, "dor", "DoR: "+problem)
			failures++
		}
		if len(limits) > 0 {
			for _, missing := range acceptedLimitsMissingFromADRs(lintProjectRoot(specPath), slug, limits) {
				lint.finding(cliout.StateError, "dor", missing)
				failures++
			}
		}
		// A trace the closeout will refuse is refused here, before a review
		// round is spent on it (spec pose-ready-check-refuses-duplicate-trace).
		// The raw document, as the closeout reads it: the parser strips
		// comments itself, and stripping them twice can assemble a comment
		// that hides an entry the closeout sees (batch review B1).
		readyTrace := posepkg.ParseRequirementTrace(string(raw))
		for _, msg := range readyTrace.Errors {
			// The parser's reason and requirement come first; the quoted
			// bullet after them is bounded and rendered without control
			// characters (batch review round 3, B1).
			lint.finding(cliout.StateError, "requirement-trace", fmt.Sprintf(cliText(locale, "requirement trace: %s", "requirement trace: %s"), boundedLintDiagnostic(msg)))
			failures++
		}
		for _, id := range readyTrace.Orphans {
			lint.finding(cliout.StateError, "requirement-trace", fmt.Sprintf(cliText(locale, "requirement trace: %s is traced but not declared in Requirements", "requirement trace: %s rastreado mas não declarado em Requirements"), id))
			failures++
		}
		// A target the index would refuse is refused before the readiness
		// verdict (batch review B1).
		for _, problem := range lintDeliveryTargetProblemsWith(lintProjectRoot(specPath), slug, inputs.lookup(lintProjectRoot(specPath))) {
			lint.finding(cliout.StateError, "delivery", problem)
			failures++
		}
		emitDesignBasis()
		failures += designFailures + lineageFailures
		ready := "true"
		if failures > 0 {
			ready = "false"
		}
		field("spec.ready", ready)
		field("spec.ready.failures", strconv.Itoa(failures))
		if failures > 0 {
			return 1
		}
		return 0
	}

	// A spec declares its surface (spec pose-progressive-spec-surface): a
	// minimal surface does not require the planner-local Tasks section. It
	// never relaxes the lifecycle gates below — trace, follow-ups and
	// amendments are checked the same way.
	required := posepkg.RequiredSpecSections(strings.TrimSpace(frontmatter["surface"]))
	targets := append([]string{}, required...)
	if !requiredOnly {
		targets = append(targets, optionalSections...)
		for _, name := range requiredSections {
			if !containsSection(targets, name) {
				targets = append(targets, name)
			}
		}
	}
	isRequired := map[string]bool{}
	for _, s := range required {
		isRequired[s] = true
	}

	total, filled, skeleton, empty, requiredMissing := 0, 0, 0, 0, 0
	for _, name := range targets {
		lines, ok := sections[name]
		if !ok {
			if isRequired[name] {
				lint.finding(cliout.StateError, "section", fmt.Sprintf(cliText(locale, "required section missing: %s", "seção obrigatória ausente: %s"), name))
				requiredMissing++
			} else {
				lint.finding(cliout.StateWarning, "section", fmt.Sprintf(cliText(locale, "optional section missing: %s", "seção opcional ausente: %s"), name))
			}
			continue
		}
		total++
		switch classifySection(lines) {
		case "filled":
			filled++
		case "skeleton":
			skeleton++
			lint.finding(sectionState(isRequired[name]), "section", fmt.Sprintf(cliText(locale, "%s: skeletal (placeholders or comments only)", "%s: esqueleto (apenas placeholders/comentários)"), name))
			if isRequired[name] {
				requiredMissing++
			}
		default:
			empty++
			lint.finding(sectionState(isRequired[name]), "section", fmt.Sprintf(cliText(locale, "%s: empty", "%s: vazia"), name))
			if isRequired[name] {
				requiredMissing++
			}
		}
	}

	specStatus := frontmatter["status"]
	if specStatus == "" {
		specStatus = "unset"
	}
	lifecycle := 0
	if specStatus != "unset" && !validStatus[specStatus] {
		lint.finding(cliout.StateError, "frontmatter", fmt.Sprintf(cliText(locale, "invalid frontmatter status: '%s' (use draft|in-progress|done|blocked|superseded|abandoned)", "status inválido no frontmatter: '%s' (use draft|in-progress|done|blocked|superseded|abandoned)"), specStatus))
		lifecycle++
	}
	// `blocked` is an operational condition, not an outcome (spec
	// pose-blocked-semantics-alignment). Without a declared prerequisite
	// nothing in the spec says what it waits on, so readiness can only report
	// `cause: unknown`. A warning, never a failure: legacy records stay valid.
	if specStatus == "blocked" && strings.TrimSpace(frontmatter["depends_on"]) == "" {
		lint.finding(cliout.StateWarning, "frontmatter", cliText(locale,
			"status: blocked records no cause (depends_on is empty), so readiness reports cause: unknown; declare the prerequisite in depends_on or describe the wait in Known gaps",
			"status: blocked não registra causa (depends_on vazio), então a readiness reporta cause: unknown; declare o pré-requisito em depends_on ou descreva a espera em Known gaps"))
	}

	// Lifecycle dates.
	parsed := map[string]time.Time{}
	dateOnly := map[string]bool{}
	for _, field := range []string{"created_at", "completed_at"} {
		value := strings.Trim(strings.TrimSpace(frontmatter[field]), `"'`)
		if value == "" {
			continue
		}
		if t, ok := parseISOInstant(value); ok {
			parsed[field] = t
			dateOnly[field] = len(value) == len("2006-01-02")
		} else {
			lint.finding(cliout.StateError, "frontmatter", fmt.Sprintf(cliText(locale, "%s must use ISO 8601: '%s'", "%s deve usar ISO 8601: '%s'"), field, value))
			lifecycle++
		}
	}
	if c, ok1 := parsed["created_at"]; ok1 {
		if d, ok2 := parsed["completed_at"]; ok2 && completedBeforeCreated(c, d, dateOnly["created_at"] && dateOnly["completed_at"]) {
			lint.finding(cliout.StateError, "frontmatter", cliText(locale, "completed_at is earlier than created_at", "completed_at anterior a created_at"))
			lifecycle++
		}
	}

	// Canonical heading uniqueness.
	nameCount := map[string]int{}
	followupHeadings := 0
	for _, line := range strings.Split(text, "\n") {
		if m := headingRE.FindStringSubmatch(line); m != nil {
			nameCount[strings.ToLower(strings.TrimSpace(m[1]))]++
		}
		if m := subheadingRE.FindStringSubmatch(line); m != nil &&
			strings.HasPrefix(strings.ToLower(strings.TrimSpace(m[1])), "follow-up") {
			followupHeadings++
		}
	}
	var dupNames []string
	for n, c := range nameCount {
		if c > 1 {
			dupNames = append(dupNames, n)
		}
	}
	sort.Strings(dupNames)
	for _, n := range dupNames {
		lint.finding(cliout.StateError, "heading", fmt.Sprintf(cliText(locale, "duplicate canonical heading: %s appears %d times", "heading canônico duplicado: %s aparece %d vezes"), n, nameCount[n]))
		lifecycle++
	}
	if followupHeadings > 1 {
		lint.finding(cliout.StateError, "heading", fmt.Sprintf(cliText(locale, "duplicate canonical heading: Follow-ups appears %d times", "heading canônico duplicado: Follow-ups aparece %d vezes"), followupHeadings))
		lifecycle++
	}

	specsDir := filepath.Dir(specPath)
	if filepath.Base(specsDir) != "specs" {
		specsDir = filepath.Dir(specsDir)
	}
	if specStatus == "in-progress" {
		for _, dep := range lintParseDependsOn(frontmatter["depends_on"]) {
			if strings.Contains(dep, ":") {
				continue
			}
			if st := siblingSpecStatus(specsDir, dep); st != "" && st != "done" {
				lint.finding(cliout.StateWarning, "dependency", fmt.Sprintf(cliText(locale, "in-progress with unsatisfied dependency: '%s' (status: %s)", "in-progress com dependência não satisfeita: '%s' (status: %s)"), dep, st))
			}
		}
	}

	// Duplicate R-IDs.
	ridFailures := 0
	seen := map[string]int{}
	for _, r := range parseRequirementIDs(sections["Requirements"]) {
		seen[r.id]++
	}
	var rids []string
	for id, c := range seen {
		if c > 1 {
			rids = append(rids, id)
		}
	}
	sort.Strings(rids)
	for _, id := range rids {
		lint.finding(cliout.StateError, "requirement", fmt.Sprintf(cliText(locale, "duplicate R-ID: %s appears %d times in Requirements", "R-ID duplicado: %s aparece %d vezes em Requirements"), id, seen[id]))
		ridFailures++
	}

	// Requirement-to-evidence trace (spec pose-requirement-evidence-traceability).
	// Malformed entries and orphans always fail; full coverage is enforced at
	// closeout when the section exists. Legacy done specs without the section
	// get a visible warning (additive migration — see the traceability ADR).
	trace := posepkg.ParseRequirementTrace(text)
	traceFailures := 0
	for _, msg := range trace.Errors {
		lint.finding(cliout.StateError, "requirement-trace", fmt.Sprintf(cliText(locale, "requirement trace: %s", "requirement trace: %s"), msg))
		traceFailures++
	}
	for _, id := range trace.Orphans {
		lint.finding(cliout.StateError, "requirement-trace", fmt.Sprintf(cliText(locale, "requirement trace: %s is traced but not declared in Requirements", "requirement trace: %s rastreado mas não declarado em Requirements"), id))
		traceFailures++
	}
	// A test: ref must name a test that exists (spec pose-trace-test-refs-resolve).
	// An unresolved ref blocks a spec that can still change, so an invented name
	// no longer closes; on a closed spec it is reported, because history is not
	// rewritten and the --all gate must not turn red on it. The root is the
	// spec's own repository, whatever the working directory.
	if root, err := inputs.rootAt(filepath.Dir(specPath)); err == nil {
		// Lint reads the worktree: a test file not yet added to Git names
		// its tests here; pose close still reads only tracked files.
		catalog, catalogErr := lintCatalogFor(root).worktreeTests()
		if catalogErr != nil {
			lint.finding(cliout.StateError, "requirement-trace", fmt.Sprintf(cliText(locale, "requirement trace: test references could not be verified (%v)", "requirement trace: as referências a testes não puderam ser verificadas (%v)"), catalogErr))
			traceFailures++
		}
		for _, ref := range posepkg.UnresolvedTestRefs(trace, catalog) {
			switch specStatus {
			case "done", "superseded", "abandoned":
				lint.finding(cliout.StateWarning, "requirement-trace", fmt.Sprintf(cliText(locale, "requirement trace: %s names no test in this repository or its submodules", "requirement trace: %s não nomeia nenhum teste deste repositório ou de seus submódulos"), ref))
			default:
				lint.finding(cliout.StateError, "requirement-trace", fmt.Sprintf(cliText(locale, "requirement trace: %s names no test in this repository or its submodules (cite the test function, subtest, test title or test file)", "requirement trace: %s não nomeia nenhum teste deste repositório ou de seus submódulos (cite a função de teste, o subteste, o título ou o arquivo de teste)"), ref))
				traceFailures++
			}
		}
	}
	traceEntries := 0
	for _, r := range trace.Requirements {
		if r.Entry != nil {
			traceEntries++
		}
	}
	if specStatus == "done" {
		if trace.HasSection {
			for _, id := range trace.Missing {
				lint.finding(cliout.StateError, "requirement-trace", fmt.Sprintf(cliText(locale, "requirement trace: %s has no trace entry (declare satisfied, waived or withdrawn)", "requirement trace: %s sem entrada de trace (declare satisfied, waived ou withdrawn)"), id))
				traceFailures++
			}
		} else if len(trace.Requirements) > 0 {
			// Was a warning while eleven pre-contract specs still lacked a
			// trace. They now have one, so a done spec with requirements and no
			// trace is a real gap rather than a legacy artefact
			// (spec pose-governance-gate-activation, R2).
			lint.finding(cliout.StateError, "requirement-trace", cliText(locale, "done without a '### Requirement trace' subsection in Validation (every done spec must trace its R-IDs)", "done sem subseção '### Requirement trace' em Validation (toda spec done deve rastrear seus R-IDs)"))
			traceFailures++
		}
	}
	// A list line the readers skip declares nothing: lint names it, as a
	// warning, so a spec that held one before still seals (spec
	// pose-engine-diagnoses-operating-pitfalls R8; batch round 31, Grammar
	// and Lists).
	for _, item := range posepkg.UnreadListItems(text) {
		section, line, _ := strings.Cut(item, "\x00")
		lint.finding(cliout.StateWarning, "list-item", fmt.Sprintf(cliText(locale, "%s: %q is not read as a declaration: write it as a `- ` item, or move it out of the section", "%s: %q não é lido como declaração: escreva-o como item `- `, ou tire-o da seção"), section, line))
	}
	if root := lintProjectRoot(specPath); root != "" {
		// The targets are checked by the code pose index runs, whatever the
		// delivery policy says, so an unknown profile, module or entrypoint is
		// found here, not after the spec is committed (spec
		// pose-lint-spec-validates-delivery-profiles; batch review B2, B4, B5).
		for _, problem := range lintDeliveryTargetProblemsWith(root, slug, inputs.lookup(root)) {
			lint.finding(cliout.StateError, "delivery", problem)
			traceFailures++
		}
		if deliveryPolicy, err := posepkg.LoadDeliveryPolicy(root); err != nil {
			lint.finding(cliout.StateError, "delivery", fmt.Sprintf("delivery policy: %v", err))
			traceFailures++
		} else if deliveryPolicy.Enabled {
			catalog := lintCatalogFor(root)
			if full, err := inputs.lookup(root)(slug); err == nil {
				if specStatus == "in-progress" {
					if undeclared := posepkg.UndeclaredDeliveryClaims(*full, deliveryPolicy); len(undeclared) > 0 {
						lint.finding(cliout.StateWarning, "delivery", undeclaredDeliveryWarning(undeclared, locale))
					}
				}
				targets, found, parseErr := posepkg.ParseDeliveryTargets(*full)
				if parseErr == nil && (found || len(full.Delivers) > 0) && specStatus == "done" {
					statuses := catalog.statuses()
					for _, message := range posepkg.ValidateDeliveryTrace(*full, targets, statuses) {
						lint.finding(cliout.StateError, "delivery", fmt.Sprintf("delivery trace: %s", message))
						traceFailures++
					}
				}
			}
		}
	}

	// Amendment history gate (spec pose-spec-amendment-history): when the
	// append-only event log exists, a started spec must acknowledge the current
	// requirement state — silent post-evidence rewrites are rejected before
	// validation and review are spent on them, not only at close.
	amendFailures, amendEvents := 0, 0
	events, findings, aerr := posepkg.Amendments(posepkg.Store{Root: lintProjectRoot(specPath)}).InspectAmendmentHistory(posepkg.Spec{Slug: slug, Path: specPath, Body: text})
	amendEvents = len(events)
	if aerr != nil {
		lint.finding(cliout.StateError, "amendments", "amendment history: "+aerr.Error())
		amendFailures++
	} else if specStatus == "done" || specStatus == "in-progress" {
		for _, finding := range findings {
			lint.finding(cliout.StateError, "amendments", "amendment history: "+finding)
			amendFailures++
		}
	}

	// The Artifacts section is parsed as index and roadmap-check parse it,
	// whatever the status: a duplicate or contradictory claim, which stops
	// both, is a lint error before the spec is done (and the done gate below
	// keeps its own requirement of a declaration).
	if specStatus != "done" && strings.Contains(text, "### Artifacts") {
		// A policy that cannot be loaded is reported, as index reports it,
		// never a reason to skip the check (batch round 20, lint-reads F2).
		if policy, err := posepkg.LoadArtifactPolicy(lintProjectRoot(specPath)); err != nil {
			lint.finding(cliout.StateError, "artifacts", fmt.Sprintf("artifact policy: %v", err))
			lifecycle++
		} else if _, found, err := posepkg.ParseArtifactClaims(posepkg.Spec{Slug: slug, Body: text}, policy); found && err != nil {
			lint.finding(cliout.StateError, "artifacts", strings.TrimPrefix(err.Error(), "pose: "))
			lifecycle++
		}
	}

	followups := extractFollowups(sections["Final Report"])
	followupsOpen := 0
	var knownSlugs map[string]bool
	if specStatus == "done" && len(followups) > 0 {
		knownSlugs = inputs.followupSlugs(specsDir)
	}

	if specStatus == "done" {
		if strings.TrimSpace(frontmatter["completed_at"]) == "" {
			lint.finding(cliout.StateError, "frontmatter", cliText(locale, "status: done requires populated 'completed_at' frontmatter", "status: done exige 'completed_at' preenchido no frontmatter"))
			lifecycle++
		}
		if root, err := inputs.cwd(); err == nil {
			if policy, err := posepkg.LoadArtifactPolicy(root); err != nil {
				lint.finding(cliout.StateError, "artifacts", fmt.Sprintf("artifact policy: %v", err))
				lifecycle++
			} else if policy.Enabled && strings.TrimSpace(frontmatter["completed_at"]) >= policy.AdoptedAt {
				claims, found, err := posepkg.ParseArtifactClaims(posepkg.Spec{Slug: slug, Body: text}, policy)
				if err != nil || !found || len(claims) == 0 {
					lint.finding(cliout.StateError, "artifacts", fmt.Sprintf("structured Artifacts declaration required after %s: %v", policy.AdoptedAt, err))
					lifecycle++
				}
			}
		}
		for _, content := range followups {
			disposition, errMsg := lintFollowupDisposition(content, knownSlugs, slug, locale)
			if errMsg != "" {
				snippet := content
				if len([]rune(snippet)) > 60 {
					snippet = string([]rune(snippet)[:60]) + "…"
				}
				lint.finding(cliout.StateError, "follow-up", fmt.Sprintf(cliText(locale, "follow-up lacks a valid disposition: %s → \"%s\"", "follow-up sem disposição válida: %s → \"%s\""), errMsg, snippet))
				lifecycle++
			} else if disposition == "open" {
				followupsOpen++
				// Ownership gate (spec pose-followup-ownership-sla): open
				// residual work on a done spec needs an owner, criticality
				// and review date. Legacy entries stay visible as unowned
				// warnings; malformed metadata is an error.
				_, owner, _, _, _, metaErr := parseFollowupMeta(content)
				if metaErr != "" {
					lint.finding(cliout.StateError, "follow-up", fmt.Sprintf(cliText(locale, "open follow-up ownership: %s", "ownership de follow-up aberto: %s"), metaErr))
					lifecycle++
				} else if followupMetaMisplaced(content) {
					warnMisplacedFollowupMeta(stderr, locale, slug, content)
				} else if owner == "unowned" {
					lint.finding(cliout.StateWarning, "follow-up", cliText(locale, "open follow-up is unowned (declare '(owner:@alias crit:low|medium|high review:YYYY-MM-DD)')", "follow-up aberto sem dono (declare '(owner:@alias crit:low|medium|high review:YYYY-MM-DD)')"))
				}
			} else if disposition == "covered" {
				m := dispositionRE.FindStringSubmatch(content)
				if m != nil {
					target := strings.TrimSpace(m[2])
					if target != "" && knownSlugs[target] {
						if targetContent, ok := siblingSpecContent(specsDir, target); ok {
							targetFM := lintParseFrontmatter(targetContent)
							hasAnchor := false
							for _, dep := range lintParseDependsOn(targetFM["depends_on"]) {
								if dep == slug {
									hasAnchor = true
									break
								}
							}
							if !hasAnchor && strings.Contains(targetContent, slug) {
								hasAnchor = true
							}
							if !hasAnchor {
								fmt.Fprintf(stderr, cliText(locale,
									"[WARNING] %s: follow-up [covered: %s] has no verifiable anchor (e.g. depends_on: %s or mention of '%s') in target spec %s\n",
									"[AVISO] %s: follow-up [covered: %s] não possui âncora verificável (ex.: depends_on: %s ou menção a '%s') na spec alvo %s\n",
								), slug, target, slug, slug, target)
							}
						}
					}
				}
			}
		}
	} else {
		for _, content := range followups {
			disposition, _ := lintFollowupDisposition(content, nil, "", locale)
			if disposition == "open" || disposition == "" {
				followupsOpen++
				// Before closeout an unowned item is not reported, but metadata
				// the parser ignores is: it was meant, and nothing reads it.
				if followupMetaMisplaced(content) {
					warnMisplacedFollowupMeta(stderr, locale, slug, content)
				}
			}
		}
	}

	field("spec.path", specPath)
	field("spec.status", specStatus)
	field("spec.sections.total", strconv.Itoa(total))
	field("spec.sections.filled", strconv.Itoa(filled))
	field("spec.sections.skeleton", strconv.Itoa(skeleton))
	field("spec.sections.empty", strconv.Itoa(empty))
	field("spec.required.missing", strconv.Itoa(requiredMissing))
	field("spec.followups.total", strconv.Itoa(len(followups)))
	field("spec.followups.open", strconv.Itoa(followupsOpen))
	field("spec.lifecycle.failures", strconv.Itoa(lifecycle))
	field("spec.requirements.ids", strconv.Itoa(len(parseRequirementIDs(sections["Requirements"]))))
	field("spec.requirements.duplicate_failures", strconv.Itoa(ridFailures))
	field("spec.trace.present", strconv.FormatBool(trace.HasSection))
	field("spec.trace.entries", strconv.Itoa(traceEntries))
	field("spec.trace.missing", strconv.Itoa(len(trace.Missing)))
	field("spec.trace.failures", strconv.Itoa(traceFailures))
	field("spec.amendments.events", strconv.Itoa(amendEvents))
	field("spec.amendments.failures", strconv.Itoa(amendFailures))
	emitDesignBasis()

	field("spec.limits.failures", strconv.Itoa(limitFailures))
	if requiredMissing > 0 || lifecycle > 0 || ridFailures > 0 || traceFailures > 0 || amendFailures > 0 || designFailures > 0 || lineageFailures > 0 || adjudicationFailures > 0 || limitFailures > 0 {
		return 1
	}
	return 0
}

func cmdLintSpec(args []string, stdout, stderr io.Writer) int {
	root, err := projectRoot()
	if err != nil {
		fmt.Fprintf(stderr, "pose lint-spec: %v\n", err)
		return 2
	}
	return cmdLintSpecInRoot(root, args, stdout, stderr)
}

func cmdLintSpecInRoot(root string, args []string, stdout, stderr io.Writer) int {
	locale := cliLocaleValue()
	mode := "strict"
	requiredOnly, readyCheck, designCheck := false, false, false
	asJSON, quiet := false, false
	jsonOut := ""
	colorMode := cliout.ColorAuto
	target := ""
	usage := cliText(locale, "Usage: pose lint-spec <slug>|--all [--strict|--tolerant] [--required-only] [--ready-check] [--design-check] [--json] [--json-out <path>] [--quiet] [--color auto|always|never]",
		"Uso: pose lint-spec <slug>|--all [--strict|--tolerant] [--required-only] [--ready-check] [--design-check] [--json] [--json-out <path>] [--quiet] [--color auto|always|never]")
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--strict":
			mode = "strict"
		case "--tolerant":
			mode = "tolerant"
		case "--required-only":
			requiredOnly = true
		case "--ready-check":
			readyCheck = true
		case "--design-check":
			designCheck = true
		case "--all":
			target = "--all"
		case "--json":
			asJSON = true
		case "--quiet":
			quiet = true
		case "--json-out":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") || !confinedRelativePath(args[i+1]) {
				render(stdout, stderr).Failure(cliText(locale, "--json-out requires a relative path inside the project", "--json-out exige um caminho relativo dentro do projeto"))
				return 2
			}
			i++
			jsonOut = args[i]
		case "--color":
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, cliText(locale, "Error: %s requires a value.\n", "Erro: %s exige um valor.\n"), a)
				return 2
			}
			i++
			parsed, ok := cliout.ParseColorMode(args[i])
			if !ok {
				render(stdout, stderr).UnknownToken(cliText(locale, "value", "valor"), args[i], []string{"auto", "always", "never"})
				return 2
			}
			colorMode = parsed
		case "-h", "--help":
			fmt.Fprintln(stdout, usage)
			return 0
		default:
			if strings.HasPrefix(a, "--") {
				fmt.Fprintf(stderr, cliText(locale, "Error: unknown option: %s\n", "Erro: opção desconhecida: %s\n"), a)
				return 2
			}
			if target != "" {
				fmt.Fprintf(stderr, cliText(locale, "Error: unexpected argument: %s\n", "Erro: argumento extra: %s\n"), a)
				return 2
			}
			target = a
		}
	}
	if target == "" {
		fmt.Fprintln(stderr, cliText(locale, "Error: provide <slug> or --all", "Erro: informe <slug> ou --all"))
		return 2
	}

	// out carries the result. With --json it records one document; the
	// per-spec lint writes into it, keeping its fields only for a single spec.
	// With --quiet the per-spec output is discarded and only the verdict line
	// is printed; progress and warnings on stderr are untouched.
	out := renderWithColor(stdout, stderr, colorMode)
	switch {
	case asJSON:
		out.RecordJSON("lint-spec")
	case jsonOut != "":
		out.RecordTee("lint-spec")
	}
	human := !asJSON && !quiet
	perSpec := out
	if quiet && !asJSON {
		perSpec = cliout.NewPlain(io.Discard, stderr)
	}
	result := stdout
	if !human {
		result = io.Discard
	}

	if target == "--all" {
		defer beginLintCatalogMemo()()
	}
	inputs := newLintInputs()
	totalLinted, totalFailed := 0, 0
	var failedSpecs []string
	lintOne := func(path string, slug string) {
		totalLinted++
		fmt.Fprintln(result, "---")
		if rc := lintOneSpecWith(inputs, perSpec, !asJSON || target != "--all", path, requiredOnly, readyCheck, stderr, designCheck); rc != 0 {
			totalFailed++
			if slug == "" {
				slug = strings.TrimSuffix(filepath.Base(path), ".md")
				if filepath.Base(path) == "spec.md" {
					slug = filepath.Base(filepath.Dir(path))
				}
			}
			failedSpecs = append(failedSpecs, slug)
		}
	}

	if target == "--all" {
		store := posepkg.Store{Root: root}
		inputs.project = root
		_, err := posepkg.Specs(store).Visit(func(sp posepkg.Spec) error {
			inputs.visiting = &sp
			defer func() { inputs.visiting = nil }()
			path := sp.Path
			if !filepath.IsAbs(path) {
				path = filepath.Join(root, filepath.FromSlash(path))
			}
			lintOne(path, sp.Slug)
			return nil
		})
		if err != nil {
			fmt.Fprintf(stderr, cliText(locale, "Error: reading specs: %s\n", "Erro: leitura das specs: %s\n"), err)
			return 2
		}
	}
	var closeoutHookErr error
	if target != "--all" {
		store := posepkg.Store{Root: root}
		sp, err := posepkg.Specs(store).Get(target)
		if err != nil {
			fmt.Fprintf(stderr, cliText(locale, "Error: spec not found: %s\n", "Erro: spec não encontrada: %s\n"), target)
			return 2
		}
		specMD := sp.Path
		if !filepath.IsAbs(specMD) {
			specMD = filepath.Join(root, filepath.FromSlash(specMD))
		}
		lintOne(specMD, sp.Slug)
		if totalFailed == 0 && mode == "strict" {
			if fm, err := readFlatFrontmatter(specMD); err == nil && fm["status"] == "done" {
				closeoutHookErr = EmitHook(root, HookEvent{Kind: "spec_closeout", Target: target, Commit: gitHeadCommit(root), At: core.SystemClock().Now().UTC()})
			}
		}
	}

	// The summary and verdict lines below are pinned contract lines; the
	// machine document carries the same facts as counts and a verdict.
	out.RecordCount("specs_checked", totalLinted)
	out.RecordCount("specs_failed", totalFailed)
	out.RecordField("mode", mode)
	defer func() {
		if jsonOut != "" {
			if err := writeJSONOut(out, root, jsonOut); err != nil {
				out.Failure(err.Error())
			}
		}
		_ = out.FlushJSON()
	}()
	fmt.Fprintln(result)
	fmt.Fprintf(result, "lint.specs.checked=%d\n", totalLinted)
	fmt.Fprintf(result, "lint.specs.failed=%d\n", totalFailed)
	verdict := func(state cliout.State, line, text string) {
		word := ""
		if state == cliout.StateWarning {
			word = "TOLERATED_FAILURE"
		}
		if asJSON {
			out.Verdict(cliout.Verdict{State: state, Word: word, Text: text})
			return
		}
		out.RecordVerdict(cliout.Verdict{State: state, Word: word, Text: text})
		fmt.Fprintln(stdout, line)
	}
	if totalFailed > 0 {
		findings := make([]usageFinding, 0, len(failedSpecs))
		for _, slug := range failedSpecs {
			findings = append(findings, usageFinding{ID: "spec:" + slug, Severity: "error"})
		}
		noteUsageFindings(stdout, "fail", findings, true)
		if mode == "strict" {
			verdict(cliout.StateFail, fmt.Sprintf("Resultado: FALHA (%d spec(s) com seção obrigatória vazia/esquelética ou gate de ciclo de vida violado)", totalFailed),
				fmt.Sprintf(cliText(locale, "%d spec(s) with an empty or skeletal required section or a violated lifecycle gate", "%d spec(s) com seção obrigatória vazia/esquelética ou gate de ciclo de vida violado"), totalFailed))
			if human {
				PrintContributorFailureHint(root, stderr, locale)
			}
			return 1
		}
		verdict(cliout.StateWarning, fmt.Sprintf("Resultado: FALHA (%d spec(s) com seção obrigatória vazia/esquelética ou gate de ciclo de vida violado)", totalFailed),
			fmt.Sprintf(cliText(locale, "%d spec(s) failed; tolerated in tolerant mode", "%d spec(s) falharam; tolerado no modo tolerant"), totalFailed))
		if !asJSON {
			fmt.Fprintln(result, cliText(locale, "Tolerant mode: record a follow-up to complete specs.", "Modo tolerant: registrar follow-up para completar specs."))
			fmt.Fprintln(stdout, "Resultado: FALHA_TOLERADA")
		}
		return 0
	}
	if closeoutHookErr != nil {
		fmt.Fprintf(stderr, "pose lint-spec: %v\n", closeoutHookErr)
		verdict(cliout.StateFail, "Resultado: FALHA (state-refresh estrito falhou no pós-closeout)",
			cliText(locale, "the strict state refresh after closeout failed", "state-refresh estrito falhou no pós-closeout"))
		return 1
	}
	noteUsageFindings(stdout, "pass", nil, true)
	verdict(cliout.StatePass, "Resultado: SUCESSO", "")
	return 0
}

func containsSection(names []string, name string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}

// acceptedLimitsMissingFromADRs names each declared limit an ADR that cites
// the spec does not mention. With no ADR citing the spec nothing is required.
func acceptedLimitsMissingFromADRs(root, slug string, limits []posepkg.ReviewAcceptedLimit) []string {
	entries, err := os.ReadDir(posepkg.InstancePath(root, "adr"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	// An ADR that cannot be read may be the one that cites the spec: the
	// check fails closed instead of reading it as absent (review round 5, N2).
	if err != nil {
		return []string{"DoR: the ADRs cannot be read to check the accepted limits: " + err.Error()}
	}
	// A whole slug, or the dated file a link names (review round 9, N3).
	citesSlug := regexp.MustCompile(`(^|[^A-Za-z0-9_-]|[0-9]{4}-[0-9]{2}-[0-9]{2}-)` + regexp.QuoteMeta(slug) + `($|[^A-Za-z0-9_-])`)
	var citing []string
	var unreadable []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		raw, err := readADRBounded(filepath.Join(posepkg.InstancePath(root, "adr"), e.Name()))
		if err != nil {
			unreadable = append(unreadable, "DoR: ADR "+e.Name()+" cannot be read to check the accepted limits: "+err.Error())
			continue
		}
		// The slug as a whole name: an ADR about a longer slug does not cite a
		// shorter one it contains (review round 8, N4).
		if !citesSlug.MatchString(string(raw)) {
			continue
		}
		citing = append(citing, string(raw))
	}
	if len(unreadable) > 0 {
		return unreadable
	}
	if len(citing) == 0 {
		return nil
	}
	var missing []string
	for _, l := range limits {
		found := false
		// The id as a word: L10 does not name L1 (review round 1, N3).
		named := regexp.MustCompile(`\b` + regexp.QuoteMeta(l.ID) + `\b`)
		for _, adr := range citing {
			found = found || named.MatchString(adr)
		}
		if !found {
			missing = append(missing, "DoR: accepted limit "+l.ID+" is not named by the ADR that cites "+slug)
		}
	}
	return missing
}

// adrReadLimit bounds one ADR the ready check reads.
const adrReadLimit = 1 << 20

// readADRBounded reads a regular ADR file without following a link and
// within adrReadLimit, so a link out of the project or to an endless source
// fails instead of hanging the check (review round 7, N2).
func readADRBounded(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file")
	}
	f, err := posepkg.ReadReviewAdapterFile(path, adrReadLimit)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// boundedLintDiagnostic is a parser diagnostic as a finding shows it: control
// characters replaced, at most 300 characters.
func boundedLintDiagnostic(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return '?'
		}
		return r
	}, s)
	if runes := []rune(s); len(runes) > 300 {
		s = string(runes[:300]) + "…"
	}
	return s
}

// lintCatalog reads the spec catalogue of one root for a lint run. Outside
// `lint-spec --all` each call reads afresh, as before; during it, the catalogue
// is listed once for the run instead of once or twice per spec (batch round
// 14 of pose-lint-spec-validates-delivery-profiles, N13).
type lintCatalog struct {
	root     string
	once     sync.Once
	lookup   func(string) (*posepkg.Spec, error)
	statusOf map[string]string
	// The worktree's test catalogue, read once per lint-spec --all: its
	// fingerprint enumerates the whole inventory, which one pass over every
	// spec does not need to repeat (batch round 26, N7-LintAllCost).
	testsOnce sync.Once
	tests     *posepkg.TestCatalog
	testsErr  error
}

func (c *lintCatalog) worktreeTests() (*posepkg.TestCatalog, error) {
	c.testsOnce.Do(func() {
		c.tests, c.testsErr = loadLintWorktreeTests(c.root)
	})
	return c.tests, c.testsErr
}

// loadLintWorktreeTests is the worktree catalogue loader; tests count its
// calls.
var loadLintWorktreeTests = posepkg.LoadWorktreeTestCatalogChecked

var (
	lintCatalogMu   sync.Mutex
	lintCatalogMemo map[string]*lintCatalog
)

// beginLintCatalogMemo keeps one catalogue per root until the returned
// function is called.
func beginLintCatalogMemo() func() {
	lintCatalogMu.Lock()
	lintCatalogMemo = map[string]*lintCatalog{}
	lintCatalogMu.Unlock()
	return func() {
		lintCatalogMu.Lock()
		lintCatalogMemo = nil
		lintCatalogMu.Unlock()
	}
}

func lintCatalogFor(root string) *lintCatalog {
	lintCatalogMu.Lock()
	defer lintCatalogMu.Unlock()
	if lintCatalogMemo == nil {
		return &lintCatalog{root: root}
	}
	if c := lintCatalogMemo[root]; c != nil {
		return c
	}
	c := &lintCatalog{root: root}
	lintCatalogMemo[root] = c
	return c
}

func (c *lintCatalog) load() {
	c.once.Do(func() {
		store := posepkg.Store{Root: c.root}
		if lookup, err := posepkg.SpecDiscoveryFor(store).SpecLookup(); err == nil {
			c.lookup = lookup
		} else {
			c.lookup = posepkg.Specs(store).Get
		}
		c.statusOf = map[string]string{}
		if summaries, err := posepkg.Specs(store).List("", ""); err == nil {
			for _, item := range summaries {
				c.statusOf[item.Slug] = item.Status
			}
		}
	})
}

func (c *lintCatalog) getSpec(slug string) (*posepkg.Spec, error) {
	c.load()
	return c.lookup(slug)
}

func (c *lintCatalog) statuses() map[string]string {
	c.load()
	return c.statusOf
}

// undeclaredDeliveryWarning names up to three claims inside a delivery root
// of a spec that declares no delivery. Each claim is shown bounded and
// quoted, so a long or control-bearing path cannot shape the output (batch
// round 30, N10). The seal reports undeclared-delivery at the policy's
// severity, and only as a warning for a spec created before the policy's
// adoption (N7).
func undeclaredDeliveryWarning(undeclared []string, locale cliLocale) string {
	const maxShown, maxRunes = 3, 160
	shown := []string{}
	for i, claim := range undeclared {
		if i == maxShown {
			shown = append(shown, fmt.Sprintf("%d more", len(undeclared)-maxShown))
			break
		}
		if r := []rune(claim); len(r) > maxRunes {
			claim = string(r[:maxRunes]) + "…"
		}
		shown = append(shown, strconv.Quote(claim))
	}
	return fmt.Sprintf(cliText(locale,
		"claims inside a delivery root with no delivery declaration: %s; the seal reports this as undeclared-delivery, at the policy's severity (a refusal unless the spec predates the policy's adoption): declare `delivers:` and `### Delivery targets`, or move the claim",
		"claims numa raiz de entrega sem declaração de entrega: %s; o selo aponta isso como undeclared-delivery, na severidade da policy (uma recusa, a menos que a spec seja anterior à adoção da policy): declare `delivers:` e `### Delivery targets`, ou mova a claim"), strings.Join(shown, ", "))
}
