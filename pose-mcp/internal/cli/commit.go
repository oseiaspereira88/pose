package cli

import (
	"github.com/harne8/pose-mcp/internal/core"

	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

var commitLogDated = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}\b`)

// cmdCommit commits paths under a spec (spec pose-operator-scripts-become-verbs
// R2): the message ends with one contiguous trailer block, a closed spec is
// refused, the paths the spec does not declare yet are declared in its
// ### Artifacts, and --log adds an execution-log entry, all in the same commit.
func (inv Invocation) cmdCommit(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: pose commit --spec <slug> -m <message> [--log <text>] [--trailer <Key: value>]... <path>..."
	slug, message, logText, trailers, paths, ok := parseCommitArgs(args)
	if !ok {
		return usageError(stderr, usage)
	}
	if slug == "" || strings.TrimSpace(message) == "" || len(paths) == 0 {
		return usageError(stderr, usage)
	}
	r := render(stdout, stderr)
	rels := []string{}
	for _, p := range paths {
		rel, err := repoRelative(inv.Dir, root, p)
		if err != nil {
			r.Failure("pose commit: " + err.Error())
			return 1
		}
		rels = append(rels, rel)
	}
	return commitUnderSpec(root, slug, message, logText, trailers, rels, false, r, "pose commit")
}

// parseCommitArgs reads the options pose commit and pose fixes commit share;
// after -- every argument is a path, even one that starts with a dash
// (batch round 31, N20).
func parseCommitArgs(args []string) (slug, message, logText string, trailers, paths []string, ok bool) {
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "--spec", "-m", "--message", "--log", "--trailer":
			if i+1 >= len(args) {
				return "", "", "", nil, nil, false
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
				return "", "", "", nil, nil, false
			}
			paths = append(paths, a)
		}
	}
	return slug, message, logText, trailers, paths, true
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
	// The message never attributes on its own: POSE reads every line that
	// starts with POSE-Spec:, so one in the free text would add an
	// attribution or attach a closed spec (batch round 28, F04).
	for _, line := range strings.Split(message, "\n") {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "pose-spec:") {
			return fail("the message holds a POSE-Spec: line; the trailer is written by " + verb + " from --spec, never from the message")
		}
	}
	// One log entry is one line: continuation lines would become headings
	// or entries of the spec (F15).
	if strings.ContainsAny(logText, "\r\n") {
		return fail("--log takes one line: it is one execution-log entry")
	}
	// Each path is one file, matched literally: a directory or a pattern
	// would commit files the claims do not name (F05).
	for _, rel := range rels {
		if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel))); err == nil && info.IsDir() {
			hint := ""
			if strings.HasPrefix(rel, path.Dir(posemodel.InstanceReadmeRel)+"/") {
				// A migration moves thousands of records: its own verb
				// commits them (spec pose-evidence-ledgers-keyed-by-scope).
				hint = "; the moves of a migration are committed by its verb, `pose migrate evidence --apply --plan-digest <digest> --commit --spec <slug>`"
			}
			return fail(rel + " is a directory: name each file to commit" + hint)
		}
		if out, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "cat-file", "-t", "HEAD:./"+rel)); err == nil && strings.TrimSpace(string(out)) == "tree" {
			return fail(rel + " is a directory in HEAD: name each file to commit")
		}
	}
	for _, t := range trailers {
		key, value, ok := strings.Cut(t, ":")
		if !ok || strings.TrimSpace(value) == "" || strings.ContainsAny(t, "\r\n") || !commitTrailerKey.MatchString(key) || strings.EqualFold(key, "POSE-Spec") {
			return fail(fmt.Sprintf("%q is not a trailer line (Key: value, not POSE-Spec)", t))
		}
	}
	// The spec's lifecycle lock is held from the status read through the
	// commit: a close between them could otherwise take a trailer on bytes
	// it closed (batch round 32, N4).
	release, lerr := posemodel.LockSpecLifecycle(root, slug, "commit")
	if lerr != nil {
		return fail(lerr.Error())
	}
	defer release()
	spec, err := posemodel.Specs(posemodel.Store{Root: root}).Get(slug)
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
		// A rejected commit gives back the index entries it replaced,
		// partial stages included (batch round 32, operator N3).
		restoreIndex, serr := snapshotIndexEntries(root, rels)
		if serr != nil {
			return fail("the index entries of the paths cannot be read: " + serr.Error())
		}
		code, committed := gitCommitPaths(root, rels, body, r, fail)
		if code != 0 && !committed {
			if rerr := restoreIndex(); rerr != nil {
				r.Hint("the index entries of the paths could not be restored: " + rerr.Error())
			}
		}
		return code
	}
	// A split spec is a directory of section files: the claims go to the
	// file holding ### Artifacts and the log to the one holding ### Execution
	// log, each staged as itself (batch round 31, N8).
	type specFile struct {
		rel, text string
		raw       []byte
		crlf      bool
	}
	var files []*specFile
	paths := []string{spec.Path}
	if info, err := os.Stat(spec.Path); err == nil && info.IsDir() {
		paths = posemodel.SplitSpecSectionFiles(spec.Path)
		if len(paths) == 0 {
			return fail("split spec " + slug + " has no section file to edit")
		}
	}
	for _, p := range paths {
		rel, err := repoRelative(".", root, p)
		if err != nil {
			return fail(err.Error())
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return fail(err.Error())
		}
		// A spec written with CRLF endings is edited in LF and written back
		// with its own endings (batch round 30, N12). A leading newline lets
		// a section file open with its heading.
		text := string(raw)
		crlf := strings.Contains(text, "\r\n")
		if crlf {
			text = strings.ReplaceAll(text, "\r\n", "\n")
		}
		files = append(files, &specFile{rel: rel, raw: raw, text: "\n" + text, crlf: crlf})
	}
	holding := func(heading string) *specFile {
		for _, f := range files {
			if strings.Contains(f.text, "\n"+heading+"\n") {
				return f
			}
		}
		return nil
	}
	specRels := map[string]bool{}
	for _, f := range files {
		specRels[f.rel] = true
	}
	claims := []string{}
	for _, rel := range rels {
		if specRels[rel] {
			continue
		}
		claims = append(claims, commitClaim(root, rel))
	}
	// A spec with no ### Artifacts section cannot record the claims; the
	// input is refused before anything changes (F12).
	artifacts := holding("### Artifacts")
	if len(claims) > 0 && artifacts == nil {
		return fail("spec " + slug + " has no ### Artifacts section to declare " + strings.Join(rels, ", ") + " in; add the section, then commit again")
	}
	var declared []string
	if artifacts != nil {
		artifacts.text, declared = declareArtifacts(artifacts.text, claims)
	}
	// The edited spec is read back as the artifact reader reads it: every
	// claim this commit adds must come back as itself, and the section must
	// still parse (a none declaration, a name the reader does not take, a
	// claim landing outside the section), or nothing changes (batch round
	// 30, N11, N13 and N14). Only the claims this commit adds are read back:
	// a path the section already names keeps its own action, so a second
	// edit to a file created under the spec stays created (batch round 31,
	// N14).
	if len(declared) > 0 {
		parsed, _, perr := posemodel.ParseArtifactClaims(posemodel.Spec{Slug: slug, Body: artifacts.text}, posemodel.ArtifactPolicy{})
		if perr != nil {
			return fail("the claims for " + strings.Join(rels, ", ") + " would not read back from spec " + slug + ": " + perr.Error() + "; nothing was changed")
		}
		got := map[string]bool{}
		for _, c := range parsed {
			got[c.Action+": "+c.Path] = true
		}
		for _, c := range declared {
			if !got[c] {
				return fail("the claim " + strconv.Quote(c) + " would not read back from spec " + slug + "'s ### Artifacts; declare it by hand; nothing was changed")
			}
		}
	}
	if strings.TrimSpace(logText) != "" {
		entry := strings.TrimSpace(logText)
		if !commitLogDated.MatchString(entry) {
			entry = core.SystemClock().Now().Format("2006-01-02") + ": " + entry
		}
		logFile := holding("### Execution log")
		if logFile == nil {
			// A split spec without the section gets it in its last
			// section file but the status.
			logFile = files[len(files)-1]
			for i := len(files) - 1; i >= 0; i-- {
				if filepath.Base(files[i].rel) != "STATUS.md" {
					logFile = files[i]
					break
				}
			}
		}
		logFile.text = appendExecutionLog(logFile.text, entry)
	}
	all := append([]string{}, rels...)
	for _, f := range files {
		f.text = strings.TrimPrefix(f.text, "\n")
		if f.crlf {
			f.text = strings.ReplaceAll(f.text, "\n", "\r\n")
		}
		if len(files) == 1 || f.text != string(f.raw) {
			all = append(all, f.rel)
		}
	}
	// The paths are checked by Git before the spec changes (F06): a path
	// Git cannot add leaves the spec and the index as they were.
	if add := stagedPathsToAdd(root, all); len(add) > 0 {
		if out, err := core.SystemProcesses().CombinedOutput(posemodel.RawGit(append([]string{"-C", root, "--literal-pathspecs", "add", "--dry-run", "-A", "--"}, add...)...)); err != nil {
			return fail("git add: " + sanitizeGitDiagnostic(strings.TrimSpace(string(out))))
		}
	}
	// The exact index entries of every path are kept, not only which were
	// staged: a rejected commit puts a partial stage back as it was, not
	// the full edit it staged over it (batch round 32, operator N3).
	restoreIndex, serr := snapshotIndexEntries(root, all)
	if serr != nil {
		return fail("the index entries of the paths cannot be read: " + serr.Error())
	}
	var written []*specFile
	restore := func() {
		for _, f := range written {
			specPath := filepath.Join(root, filepath.FromSlash(f.rel))
			// Put back only over the bytes this command wrote (N4).
			if info, err := os.Stat(specPath); err == nil {
				_ = posemodel.PublishFile(specPath, f.raw, info.Mode().Perm(), posemodel.PublishAuthoritative, posemodel.ExpectBytes([]byte(f.text), true))
			}
		}
	}
	for _, f := range files {
		if f.text == string(f.raw) {
			continue
		}
		// Published only over the bytes read: a commit or a lifecycle
		// transition that changed the spec meanwhile is not overwritten
		// (F18).
		specPath := filepath.Join(root, filepath.FromSlash(f.rel))
		info, err := os.Stat(specPath)
		if err != nil {
			restore()
			return fail(err.Error())
		}
		if err := posemodel.PublishFile(specPath, []byte(f.text), info.Mode().Perm(), posemodel.PublishAuthoritative, posemodel.ExpectBytes(f.raw, true)); err != nil {
			restore()
			if errors.Is(err, posemodel.ErrPublishConflict) {
				return fail("spec " + slug + " changed while it was updated; nothing was committed, run the command again")
			}
			return fail(err.Error())
		}
		written = append(written, f)
	}
	body := strings.TrimRight(message, "\n") + "\n\nPOSE-Spec: " + slug + "\n"
	for _, t := range trailers {
		body += strings.TrimSpace(t) + "\n"
	}
	code, committed := gitCommitPaths(root, all, body, r, fail)
	if code != 0 && !committed {
		// A failed commit gives back the spec it read and unstages what it
		// staged (F06).
		restore()
		if rerr := restoreIndex(); rerr != nil {
			r.Hint("the index entries of the paths could not be restored: " + rerr.Error())
		}
	}
	return code
}

// snapshotIndexEntries reads the index entries of paths, every stage, and
// returns what puts exactly those entries back: a path that had none is
// removed from the index again, one that had a partial stage gets that
// blob back.
// intentToAddEntries lists the paths among paths whose index entry was
// added with intent to add: visible as added only when intent-to-add
// entries are made visible.
func intentToAddEntries(root string, paths []string) ([]string, error) {
	list := func(flag string) (map[string]bool, error) {
		out, err := core.SystemProcesses().Output(posemodel.RawGit(append([]string{"-C", root, "--literal-pathspecs", "diff", "--cached", "--name-only", "-z", "--no-renames", "--diff-filter=A", flag, "--"}, paths...)...))
		if err != nil {
			return nil, err
		}
		set := map[string]bool{}
		for _, p := range strings.Split(string(out), "\x00") {
			if p != "" {
				set[p] = true
			}
		}
		return set, nil
	}
	visible, err := list("--ita-visible-in-index")
	if err != nil {
		return nil, err
	}
	invisible, err := list("--ita-invisible-in-index")
	if err != nil {
		return nil, err
	}
	var ita []string
	for p := range visible {
		if !invisible[p] {
			ita = append(ita, p)
		}
	}
	sort.Strings(ita)
	return ita, nil
}

func snapshotIndexEntries(root string, paths []string) (func() error, error) {
	if len(paths) == 0 {
		return func() error { return nil }, nil
	}
	out, err := core.SystemProcesses().Output(posemodel.RawGit(append([]string{"-C", root, "--literal-pathspecs", "ls-files", "-s", "-z", "--full-name", "--"}, paths...)...))
	if err != nil {
		return nil, err
	}
	prefixOut, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "rev-parse", "--show-prefix"))
	if err != nil {
		return nil, err
	}
	prefix := strings.TrimSpace(string(prefixOut))
	// An intent-to-add entry lists as an empty blob without its flag: put
	// back from that listing it would become a staged empty file. Such an
	// entry is refused before anything is staged (batch round 33, N13).
	if ita, err := intentToAddEntries(root, paths); err != nil {
		return nil, err
	} else if len(ita) > 0 {
		return nil, fmt.Errorf("%s %s added with intent to add (git add -N), which a failed commit could not put back as it was; stage it with git add or reset it with git reset first", strings.Join(ita, ", "), map[bool]string{true: "is", false: "are"}[len(ita) == 1])
	}
	format, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "rev-parse", "--show-object-format"))
	if err != nil {
		return nil, err
	}
	zero := strings.Repeat("0", 40)
	if strings.TrimSpace(string(format)) == "sha256" {
		zero = strings.Repeat("0", 64)
	}
	had := map[string]bool{}
	var info strings.Builder
	for _, record := range strings.Split(string(out), "\x00") {
		if record == "" {
			continue
		}
		meta, full, ok := strings.Cut(record, "\t")
		if !ok {
			return nil, fmt.Errorf("an index entry does not read: %q", record)
		}
		had[full] = true
		info.WriteString(meta + "\t" + full + "\x00")
	}
	removals := strings.Builder{}
	for _, p := range paths {
		full := prefix + filepath.ToSlash(p)
		if !had[full] {
			removals.WriteString("0 " + zero + "\t" + full + "\x00")
		}
	}
	return func() error {
		// Every entry of the paths is removed first, so a stage the
		// commit added beside the kept ones does not stay.
		clear := strings.Builder{}
		for full := range had {
			clear.WriteString("0 " + zero + "\t" + full + "\x00")
		}
		input := clear.String() + removals.String() + info.String()
		cmd := posemodel.RawGit("-C", root, "update-index", "-z", "--index-info")
		cmd.Stdin = strings.NewReader(input)
		if out, err := core.SystemProcesses().CombinedOutput(cmd); err != nil {
			return fmt.Errorf("%v: %s", err, sanitizeGitDiagnostic(string(out)))
		}
		return nil
	}, nil
}

// stagedPathsToAdd is all without the removals already staged: a path gone
// from the working tree and the index, as git rm leaves it, that HEAD still
// holds. git add matches no file for it, while the commit of the path
// records its removal (spec pose-operator-flow-gaps-of-2026-12-15 R1).
func stagedPathsToAdd(root string, all []string) []string {
	var add []string
	for _, rel := range all {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			inIndex := core.SystemProcesses().Run(posemodel.RawGit("-C", root, "--literal-pathspecs", "ls-files", "--error-unmatch", "--", rel)) == nil
			inHead := core.SystemProcesses().Run(posemodel.RawGit("-C", root, "cat-file", "-e", "HEAD:./"+rel)) == nil
			if !inIndex && inHead {
				continue
			}
		}
		add = append(add, rel)
	}
	return add
}

// gitCommitPaths stages and commits exactly the paths with body.
// It also says whether the commit was made: a failure after it, such as a
// hook that removed the trailer, leaves the commit, and its caller must not
// restore what the commit recorded (batch round 37, operator Rollback10).
func gitCommitPaths(root string, all []string, body string, r interface{ ContractLine(string) }, fail func(string) int) (int, bool) {
	if add := stagedPathsToAdd(root, all); len(add) > 0 {
		if out, err := core.SystemProcesses().CombinedOutput(posemodel.RawGit(append([]string{"-C", root, "--literal-pathspecs", "add", "-A", "--"}, add...)...)); err != nil {
			return fail("git add: " + sanitizeGitDiagnostic(strings.TrimSpace(string(out)))), false
		}
	}
	cmd := posemodel.RawGit(append([]string{"-C", root, "--literal-pathspecs", "commit", "-q", "--cleanup=verbatim", "-F", "-", "--"}, all...)...)
	cmd.Stdin = strings.NewReader(body)
	if out, err := core.SystemProcesses().CombinedOutput(cmd); err != nil {
		return fail("git commit: " + sanitizeGitDiagnostic(strings.TrimSpace(string(out)))), false
	}
	head, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "rev-parse", "HEAD"))
	if err != nil {
		return fail("git rev-parse: " + err.Error() + "; the commit was made, check it with `git show -s HEAD`"), true
	}
	// The message is taken verbatim, so no cleanup setting or comment
	// character drops the trailer; the commit is checked to carry it
	// (batch round 36, operator Trailer9).
	if err := commitCarriesTrailers(root, strings.TrimSpace(string(head)), body); err != nil {
		return fail(err.Error() + "; the commit was made and is kept: amend its message to restore the trailer (`git commit --amend`), and check the commit-msg hook"), true
	}
	r.ContractLine("commit=" + strings.TrimSpace(string(head)))
	return 0, true
}

// commitCarriesTrailers checks that commit's message keeps every POSE-Spec
// line of body.
func commitCarriesTrailers(root, commit, body string) error {
	out, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "show", "-s", "--format=%B", commit))
	if err != nil {
		return fmt.Errorf("the commit's message cannot be read: %v", err)
	}
	have := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		have[strings.TrimRight(line, "\r")] = true
	}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimRight(line, "\r")
		if (strings.HasPrefix(line, "POSE-Spec:") || strings.HasPrefix(line, posemodel.IndexTrailerKey+":")) && !have[line] {
			return fmt.Errorf("commit %s lost its trailer %q", commit, line)
		}
	}
	return nil
}

var commitTrailerKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*$`)

// repoRelative resolves p (absolute, or relative to dir)
// to a slash path inside root.
func repoRelative(dir, root, p string) (string, error) {
	abs := p
	if !filepath.IsAbs(abs) {
		wd, err := filepath.Abs(dir)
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
	inHead := core.SystemProcesses().Run(posemodel.RawGit("-C", root, "cat-file", "-e", "HEAD:./"+rel)) == nil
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
// section does not name yet, and returns the claims it added.
func declareArtifacts(text string, claims []string) (string, []string) {
	start := strings.Index(text, "\n### Artifacts\n")
	if start < 0 || len(claims) == 0 {
		return text, nil
	}
	bodyStart := start + len("\n### Artifacts\n")
	end := len(text)
	// The section ends where the artifact reader ends it: at a heading of
	// any level (batch round 30, N13).
	if next := regexp.MustCompile(`\n#+( |\n|$)`).FindStringIndex("\n" + text[bodyStart:]); next != nil {
		end = bodyStart + max(next[0]-1, 0)
	}
	section := text[bodyStart:end]
	named := map[string]bool{}
	for _, line := range strings.Split(section, "\n") {
		if _, path, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "- "), ": "); ok {
			named[strings.TrimSpace(path)] = true
		}
	}
	add := ""
	var added []string
	for _, c := range claims {
		_, path, _ := strings.Cut(c, ": ")
		if !named[path] {
			named[path] = true
			add += "- " + c + "\n"
			added = append(added, c)
		}
	}
	if add == "" {
		return text, nil
	}
	trimmed := strings.TrimRight(section, "\n")
	rest := text[end:]
	return text[:bodyStart] + trimmed + "\n" + add + "\n" + strings.TrimLeft(rest, "\n"), added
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
	// A heading right at the start of the body ends an empty section too
	// (batch round 31, N17).
	if next := regexp.MustCompile(`\n#{2,3} `).FindStringIndex("\n" + text[bodyStart:]); next != nil {
		end = bodyStart + max(next[0]-1, 0)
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
