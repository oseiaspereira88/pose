package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

var commitLogDated = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}\b`)

// cmdCommit commits paths under a spec (spec pose-operator-scripts-become-verbs
// R2): the message ends with one contiguous trailer block, a closed spec is
// refused, the paths the spec does not declare yet are declared in its
// ### Artifacts, and --log adds an execution-log entry, all in the same commit.
func cmdCommit(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: pose commit --spec <slug> -m <message> [--log <text>] [--trailer <Key: value>]... <path>..."
	slug, message, logText := "", "", ""
	var trailers, paths []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "--spec", "-m", "--message", "--log", "--trailer":
			if i+1 >= len(args) {
				return usageError(stderr, usage)
			}
			i++
			switch a {
			case "--spec":
				slug = args[i]
			case "-m", "--message":
				message = args[i]
			case "--log":
				logText = args[i]
			case "--trailer":
				trailers = append(trailers, args[i])
			}
		case "--":
			paths = append(paths, args[i+1:]...)
			i = len(args)
		default:
			if strings.HasPrefix(a, "-") {
				return usageError(stderr, usage)
			}
			paths = append(paths, a)
		}
	}
	if slug == "" || strings.TrimSpace(message) == "" || len(paths) == 0 {
		return usageError(stderr, usage)
	}
	r := render(stdout, stderr)
	rels := []string{}
	for _, p := range paths {
		rel, err := repoRelative(root, p)
		if err != nil {
			r.Failure("pose commit: " + err.Error())
			return 1
		}
		rels = append(rels, rel)
	}
	return commitUnderSpec(root, slug, message, logText, trailers, rels, false, r, "pose commit")
}

// commitUnderSpec is pose commit's work on repository-relative paths. A
// closed spec is refused, unless closedPlain, which commits the paths with
// no trailer of it, no claim and no log (spec
// pose-operator-scripts-become-verbs R7).
func commitUnderSpec(root, slug, message, logText string, trailers, rels []string, closedPlain bool, r interface {
	ContractLine(string)
	Failure(string)
	Hint(string)
}, verb string) int {
	fail := func(text string) int {
		r.Failure(verb + ": " + text)
		return 1
	}
	if posemodel.ValidateSlug(slug) != nil {
		return fail(fmt.Sprintf("%q is not a spec slug", slug))
	}
	for _, t := range trailers {
		key, value, ok := strings.Cut(t, ":")
		if !ok || strings.TrimSpace(value) == "" || strings.ContainsAny(t, "\r\n") || !commitTrailerKey.MatchString(key) || strings.EqualFold(key, "POSE-Spec") {
			return fail(fmt.Sprintf("%q is not a trailer line (Key: value, not POSE-Spec)", t))
		}
	}
	spec, err := posemodel.Store{Root: root}.GetSpec(slug)
	if err != nil || spec == nil {
		return fail(fmt.Sprintf("spec %s not found: %v", slug, err))
	}
	if spec.Status == "done" {
		if !closedPlain {
			return fail("spec " + slug + " is closed: a closed spec takes no later commit and none of its trailer; commit without --spec")
		}
		r.Hint("spec " + slug + " is closed: the commit carries none of its trailer, claim or log")
		body := strings.TrimRight(message, "\n") + "\n"
		if len(trailers) > 0 {
			body += "\n"
			for _, t := range trailers {
				body += strings.TrimSpace(t) + "\n"
			}
		}
		return gitCommitPaths(root, rels, body, r, fail)
	}
	specRel, err := repoRelative(root, spec.Path)
	if err != nil {
		return fail(err.Error())
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(specRel)))
	if err != nil {
		return fail(err.Error())
	}
	text := string(raw)
	claims := []string{}
	for _, rel := range rels {
		if rel == specRel {
			continue
		}
		claims = append(claims, commitClaim(root, rel))
	}
	text = declareArtifacts(text, claims)
	if strings.TrimSpace(logText) != "" {
		entry := strings.TrimSpace(logText)
		if !commitLogDated.MatchString(entry) {
			entry = time.Now().Format("2006-01-02") + ": " + entry
		}
		text = appendExecutionLog(text, entry)
	}
	if text != string(raw) {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(specRel)), []byte(text), 0o644); err != nil {
			return fail(err.Error())
		}
	}
	body := strings.TrimRight(message, "\n") + "\n\nPOSE-Spec: " + slug + "\n"
	for _, t := range trailers {
		body += strings.TrimSpace(t) + "\n"
	}
	return gitCommitPaths(root, append(append([]string{}, rels...), specRel), body, r, fail)
}

// gitCommitPaths stages and commits exactly the paths with body.
func gitCommitPaths(root string, all []string, body string, r interface{ ContractLine(string) }, fail func(string) int) int {
	if out, err := posemodel.RawGit(append([]string{"-C", root, "add", "-A", "--"}, all...)...).CombinedOutput(); err != nil {
		return fail("git add: " + strings.TrimSpace(string(out)))
	}
	cmd := posemodel.RawGit(append([]string{"-C", root, "commit", "-q", "-F", "-", "--"}, all...)...)
	cmd.Stdin = strings.NewReader(body)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fail("git commit: " + strings.TrimSpace(string(out)))
	}
	head, err := posemodel.RawGit("-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		return fail("git rev-parse: " + err.Error())
	}
	r.ContractLine("commit=" + strings.TrimSpace(string(head)))
	return 0
}

var commitTrailerKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*$`)

// repoRelative resolves p (absolute, or relative to the working directory)
// to a slash path inside root.
func repoRelative(root, p string) (string, error) {
	abs := p
	if !filepath.IsAbs(abs) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		abs = filepath.Join(wd, p)
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(rootAbs); err == nil {
		rootAbs = resolved
	}
	if dir, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
		abs = filepath.Join(dir, filepath.Base(abs))
	}
	rel, err := filepath.Rel(rootAbs, abs)
	if err != nil || rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".." {
		return "", fmt.Errorf("%s is outside the project", p)
	}
	return filepath.ToSlash(rel), nil
}

// commitClaim is the ### Artifacts line of a path: created when HEAD lacks
// it, removed when the working tree lacks it, modified otherwise.
func commitClaim(root, rel string) string {
	inHead := posemodel.RawGit("-C", root, "cat-file", "-e", "HEAD:"+rel).Run() == nil
	_, statErr := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	switch {
	case !inHead:
		return "created: " + rel
	case statErr != nil:
		return "removed: " + rel
	}
	return "modified: " + rel
}

// declareArtifacts appends to ### Artifacts the claims whose path the
// section does not name yet.
func declareArtifacts(text string, claims []string) string {
	start := strings.Index(text, "\n### Artifacts\n")
	if start < 0 || len(claims) == 0 {
		return text
	}
	bodyStart := start + len("\n### Artifacts\n")
	end := len(text)
	if next := regexp.MustCompile(`\n#{2,3} `).FindStringIndex(text[bodyStart:]); next != nil {
		end = bodyStart + next[0]
	}
	section := text[bodyStart:end]
	named := map[string]bool{}
	for _, line := range strings.Split(section, "\n") {
		if _, path, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "- "), ": "); ok {
			named[strings.TrimSpace(path)] = true
		}
	}
	add := ""
	for _, c := range claims {
		_, path, _ := strings.Cut(c, ": ")
		if !named[path] {
			named[path] = true
			add += "- " + c + "\n"
		}
	}
	if add == "" {
		return text
	}
	trimmed := strings.TrimRight(section, "\n")
	rest := text[end:]
	return text[:bodyStart] + trimmed + "\n" + add + "\n" + strings.TrimLeft(rest, "\n")
}

// appendExecutionLog adds an entry at the end of ### Execution log, creating
// the section at the end of the spec when it has none.
func appendExecutionLog(text, entry string) string {
	start := strings.Index(text, "\n### Execution log\n")
	if start < 0 {
		return strings.TrimRight(text, "\n") + "\n\n### Execution log\n- " + entry + "\n"
	}
	bodyStart := start + len("\n### Execution log\n")
	end := len(text)
	if next := regexp.MustCompile(`\n#{2,3} `).FindStringIndex(text[bodyStart:]); next != nil {
		end = bodyStart + next[0]
	}
	section := strings.TrimRight(text[bodyStart:end], "\n")
	rest := text[end:]
	sep := "\n"
	if section == "" {
		sep = ""
	}
	out := text[:bodyStart] + section + sep + "- " + entry + "\n"
	if rest != "" {
		out += "\n" + strings.TrimLeft(rest, "\n")
	}
	return out
}
