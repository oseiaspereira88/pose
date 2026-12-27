package cli

// Agent Skills conformance (spec pose-agent-skills-conformance): CI-checked
// structural validation, POSE compatibility metadata and a deterministic,
// offline security scan for every shipped skill. Discovery/workflow
// conformance fixtures live in skills_check_test.go against this repo's own
// .agents/skills/ tree (dogfooding).

import (
	"context"
	"fmt"
	"github.com/harne8/pose-mcp/internal/cli/cliout"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/scaffold"
)

var skillLinkRE = regexp.MustCompile(`\]\(([^)]+)\)`)

// unsafeSkillPatterns and secretLikePatterns alias the shared, deterministic
// scan in internal/pose (extended to governed docs by spec
// pose-docs-governance-contract) — kept as local names so existing call
// sites and tests are untouched by the move.
var unsafeSkillPatterns = pose.UnsafeContentPatterns
var secretLikePatterns = pose.SecretLikePatterns

type skillIssue struct {
	Skill    string `json:"skill"`
	Severity string `json:"severity"` // error | warning
	Message  string `json:"message"`
}

// checkSkillFrontmatter validates required Agent Skills fields plus POSE's
// additive compatibility metadata (R2): pose_schema_range, clients,
// capabilities. Returns issues; never panics on malformed input.
func checkSkillFrontmatter(slug string, fm map[string]string) []skillIssue {
	var issues []skillIssue
	req := func(key string) {
		if strings.TrimSpace(fm[key]) == "" {
			issues = append(issues, skillIssue{slug, "error", fmt.Sprintf("missing required frontmatter field %q", key)})
		}
	}
	req("name")
	req("description")
	req("when_to_use")
	if fm["name"] != "" && fm["name"] != slug {
		issues = append(issues, skillIssue{slug, "error", fmt.Sprintf("frontmatter name %q does not match directory %q", fm["name"], slug)})
	}
	req("pose_schema_range")
	if r := fm["pose_schema_range"]; r != "" {
		if _, _, err := parseSchemaRange(r); err != nil {
			issues = append(issues, skillIssue{slug, "error", fmt.Sprintf("invalid pose_schema_range %q: %v", r, err)})
		}
	}
	req("clients")
	req("capabilities")
	return issues
}

func parseSchemaRange(r string) (min, max int, err error) {
	lo, hi, ok := strings.Cut(r, "-")
	if !ok {
		return 0, 0, fmt.Errorf("expected \"min-max\"")
	}
	min, err = strconv.Atoi(strings.TrimSpace(lo))
	if err != nil {
		return 0, 0, err
	}
	max, err = strconv.Atoi(strings.TrimSpace(hi))
	if err != nil {
		return 0, 0, err
	}
	if min > max || min < 1 {
		return 0, 0, fmt.Errorf("min must be >=1 and <= max")
	}
	return min, max, nil
}

func splitCSVList(v string) []string {
	var out []string
	for _, part := range strings.Split(v, ",") {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// checkSkillLinks resolves every markdown link in body relative to the
// skill's directory and requires the target to exist and stay inside root
// (path escape, part of the Security requirement).
func checkSkillLinks(root, slug, skillDir, body string) []skillIssue {
	var issues []skillIssue
	for _, m := range skillLinkRE.FindAllStringSubmatch(body, -1) {
		target := m[1]
		if strings.Contains(target, "://") || strings.HasPrefix(target, "#") {
			continue // external URL or in-page anchor
		}
		target = strings.SplitN(target, "#", 2)[0]
		if target == "" {
			continue
		}
		abs := filepath.Join(skillDir, filepath.FromSlash(target))
		rel, err := filepath.Rel(root, abs)
		if err != nil || !confinedRelativePath(rel) {
			issues = append(issues, skillIssue{slug, "error", fmt.Sprintf("linked resource escapes the repository: %s", target)})
			continue
		}
		// The target a Markdown reader opens is the one checked: a file at
		// the other layout's spelling does not make the link work, it only
		// says where to point it (batch review round 3 of
		// pose-instance-path-resolver, skills-link-false-pass).
		if _, err := os.Stat(abs); err != nil {
			message := fmt.Sprintf("linked resource not found: %s", target)
			if found := layoutLinkResolves(root, rel); found != "" {
				message += fmt.Sprintf(" (the file is at %s in this instance's layout; update the link)", found)
			}
			issues = append(issues, skillIssue{slug, "error", message})
		}
	}
	return issues
}

func checkSkillSecurity(slug, body string) []skillIssue {
	var issues []skillIssue
	for _, re := range unsafeSkillPatterns {
		if re.MatchString(body) {
			issues = append(issues, skillIssue{slug, "error", fmt.Sprintf("instructs an unsafe pattern matching %q", re.String())})
		}
	}
	for _, re := range secretLikePatterns {
		if re.MatchString(body) {
			issues = append(issues, skillIssue{slug, "error", "content matches a known secret-shaped pattern — remove it"})
		}
	}
	return issues
}

// checkSkillClients cross-validates a declared "claude-code" client against
// the actual .claude/skills symlink registry the installer materializes —
// a client cannot be declared supported without a real link surface.
func checkSkillClients(slug string, clients []string) []skillIssue {
	var issues []skillIssue
	wantsClaude := false
	for _, c := range clients {
		if c == "claude-code" {
			wantsClaude = true
		}
	}
	if wantsClaude {
		if _, ok := scaffold.ClaudeSkillLinks[slug]; !ok {
			issues = append(issues, skillIssue{slug, "error", "declares client \"claude-code\" but has no .claude/skills symlink registered in scaffold.ClaudeSkillLinks"})
		}
	}
	return issues
}

// checkOneSkill runs every conformance check for a single skill directory.
func checkOneSkill(root, slug, dir string) []skillIssue {
	return checkOneSkillAt(root, slug, dir, dir)
}

// checkOneSkillAt validates a skill whose files live in dir but whose relative
// links resolve from linkBase. They differ only for the locale mirrors, whose
// skills are written for the position they occupy once installed
// (.agents/skills/<slug>), not for where they sit in the distribution
// (spec pose-machinery-distribution-contract, R3).
func checkOneSkillAt(root, slug, dir, linkBase string) []skillIssue {
	path := filepath.Join(dir, "SKILL.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		return []skillIssue{{slug, "error", "SKILL.md not found (layout)"}}
	}
	body := string(raw)
	fm, ferr := readFlatFrontmatter(path)
	if ferr != nil {
		return []skillIssue{{slug, "error", fmt.Sprintf("frontmatter: %v", ferr)}}
	}
	issues := checkSkillFrontmatter(slug, fm)
	issues = append(issues, checkSkillLinks(root, slug, linkBase, body)...)
	issues = append(issues, checkSkillSecurity(slug, body)...)
	issues = append(issues, checkSkillClients(slug, splitCSVList(fm["clients"]))...)
	return issues
}

func cmdSkillsCheck(root string, args []string, stdout, stderr io.Writer) int {
	return cmdSkillsCheckContext(context.Background(), root, args, stdout, stderr)
}
func cmdSkillsCheckContext(ctx context.Context, root string, args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: pose skills-check [--strict|--tolerant] [--json] [--quiet] [--color auto|always|never]"
	mode := "strict"
	args, flags, flagErr := splitOutputFlags(args)
	if flagErr != "" {
		return usageError(stderr, usage)
	}
	for _, a := range args {
		switch a {
		case "--strict":
			mode = "strict"
		case "--tolerant":
			mode = "tolerant"
		default:
			return usageError(stderr, usage)
		}
	}
	out := newGateOutput("skills-check", flags, stdout, stderr)
	out.root = root
	defer out.Close()
	skillsDir := filepath.Join(root, ".agents", "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	var slugs []string
	for _, e := range entries {
		if e.IsDir() {
			slugs = append(slugs, e.Name())
		}
	}
	sort.Strings(slugs)
	var all []skillIssue
	for _, slug := range slugs {
		if ctx.Err() != nil {
			return 2
		}
		all = append(all, checkOneSkill(root, slug, filepath.Join(skillsDir, slug))...)
	}
	// Translated skills are shipped machinery too: leaving the locale mirrors
	// unchecked let a pt-BR skill drift out of contract while the English one
	// stayed green (spec pose-machinery-distribution-contract, R3).
	for _, mirror := range localeSkillMirrors(root) {
		if ctx.Err() != nil {
			return 2
		}
		mirrorEntries, err := os.ReadDir(mirror)
		if err != nil {
			continue
		}
		label, _ := filepath.Rel(root, mirror)
		for _, e := range mirrorEntries {
			if ctx.Err() != nil {
				return 2
			}
			if !e.IsDir() {
				continue
			}
			slugs = append(slugs, filepath.ToSlash(filepath.Join(label, e.Name())))
			// A mirrored skill is validated as it will be installed: its links
			// are relative to .agents/skills/<slug>, not to the mirror path.
			installedBase := filepath.Join(root, ".agents", "skills", e.Name())
			for _, iss := range checkOneSkillAt(root, e.Name(), filepath.Join(mirror, e.Name()), installedBase) {
				iss.Skill = filepath.ToSlash(filepath.Join(label, e.Name()))
				all = append(all, iss)
			}
		}
	}
	errors, warnings := 0, 0
	usageFindings := make([]usageFinding, 0, len(all))
	for _, iss := range all {
		if iss.Severity == "error" {
			errors++
		} else {
			warnings++
		}
		usageFindings = append(usageFindings, usageFinding{ID: iss.Skill + "\x00" + iss.Message, Severity: iss.Severity})
		state := cliout.StateWarning
		if iss.Severity == "error" {
			state = cliout.StateError
		}
		out.r.Finding(cliout.Finding{State: state, Code: "skill", Path: iss.Skill, Message: iss.Message})
	}
	semantic := "pass"
	if errors > 0 {
		semantic = "fail"
	} else if warnings > 0 {
		semantic = "partial"
	}
	noteUsageFindings(stdout, semantic, usageFindings, true)
	out.Field("skills.checked", strconv.Itoa(len(slugs)))
	out.Field("skills.errors", strconv.Itoa(errors))
	out.Field("skills.warnings", strconv.Itoa(warnings))
	if errors > 0 {
		if mode == "strict" {
			out.Verdict(cliout.StateFail, "Result: FAILURE", fmt.Sprintf("%d skill error(s)", errors))
			return 1
		}
		if !flags.JSON {
			fmt.Fprintln(stdout, "Result: FAILURE")
		}
		out.VerdictWord(cliout.StateWarning, "TOLERATED_FAILURE", "Result: TOLERATED_FAILURE", fmt.Sprintf("%d skill error(s), tolerated", errors))
		return 0
	}
	out.Verdict(cliout.StatePass, "Result: SUCCESS", "")
	return 0
}

// layoutLinkResolves reports whether a link to a .pose/ path written in the
// vocabulary of another instance layout names an artifact the instance's
// layout keeps elsewhere (spec pose-instance-layout-docs-and-scaffold).
// layoutLinkResolves returns the spelling of rel that exists in root, or ""
// (P2-N8: the hint names the candidate found, not a recomputed one).
func layoutLinkResolves(root, rel string) string {
	slash := filepath.ToSlash(rel)
	for _, candidate := range []string{posemodel.ResolveInstanceRef(root, slash), posemodel.OtherLayoutSpelling(slash)} {
		if candidate == slash {
			continue
		}
		// A layout-1 directory's barrier file is no artifact (spec
		// pose-instance-layout-switch R7).
		if full := filepath.Join(root, filepath.FromSlash(candidate)); posemodel.IsLayoutMarker(full) {
			continue
		} else if _, err := os.Stat(full); err == nil {
			return candidate
		}
	}
	return ""
}
