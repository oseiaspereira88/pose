package pose

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// SpecFollowup is one follow-up bullet of a spec's Final Report. The parser
// lives here so the CLI backlog and the obligation projection read follow-ups
// the same way (spec pose-obligation-projection); `pose followups` adds its
// synthesized sources on top.
type SpecFollowup struct {
	Dimensions ResidualDimensions
	Route      *FollowupRoute
	ResidualIdentity
	Spec           string
	SpecStatus     string
	Path           string
	Ordinal        int
	RawDisposition string
	Target         string
	Text           string
	Owner          string
	Criticality    string
	Review         string
	By             string
	MetaErr        string
	// DispositionErr is set when the bullet carries a [disposition] this engine does not
	// know: it is read as unresolved, with this diagnostic.
	DispositionErr string
}

var (
	followupBulletRE      = regexp.MustCompile(`^\s*-\s+(.*\S)\s*$`)
	followupDispositionRE = regexp.MustCompile(`^\[\s*([a-z-]+)(?:\s*:\s*([^\]]+))?\s*\]\s*(.*)$`)
	followupHTMLCommentRE = regexp.MustCompile(`(?s)<!--.*?-->`)
	FollowupMetaGroupRE   = regexp.MustCompile(`\(([^()]*\b(?:owner|crit|review|by):[^()]*)\)\s*$`)
	FollowupReviewDateRE  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	followupOwner         = regexp.MustCompile(`^@[A-Za-z0-9][A-Za-z0-9._-]*$`)
	followupCriticalities = map[string]bool{"low": true, "medium": true, "high": true}
)

// ValidReviewDate accepts a UTC calendar day in years 0001 through 9999.
func ValidReviewDate(value string) bool {
	day, err := time.Parse(time.DateOnly, value)
	return err == nil && day.Year() > 0 && FollowupReviewDateRE.MatchString(value)
}

// ReviewOverdue compares triage dates only. The review day itself is inclusive.
func ReviewOverdue(review, today string) bool {
	return ValidReviewDate(review) && ValidReviewDate(today) && review < today
}

// ParseFollowupMeta extracts the trailing ownership group. metaErr describes
// a malformed group ("" when valid or absent); an absent group reads as
// unowned.
func ParseFollowupMeta(text string) (stripped, owner, crit, review, by, metaErr string) {
	m := FollowupMetaGroupRE.FindStringSubmatchIndex(text)
	if m == nil {
		if i := strings.LastIndex(text, "("); i >= 0 && !strings.Contains(text[i:], ")") && FollowupMetaGroupRE.MatchString(text[i:]+")") {
			return strings.TrimSpace(text), "unowned", "", "", "", "unterminated ownership group"
		}
		return strings.TrimSpace(text), "unowned", "", "", "", ""
	}
	if FollowupMetaGroupRE.MatchString(text[:m[0]]) {
		return strings.TrimSpace(text), "unowned", "", "", "", "duplicate ownership group"
	}
	group := text[m[2]:m[3]]
	stripped = strings.TrimSpace(text[:m[0]])
	owner = "unowned"
	seen := map[string]bool{}
	defer func() {
		if metaErr != "" {
			review = ""
			crit = ""
			by = ""
		}
	}()
	for _, field := range strings.Fields(group) {
		key, value, ok := strings.Cut(field, ":")
		if !ok || value == "" {
			return stripped, owner, crit, review, by, "malformed ownership field '" + field + "' (use key:value)"
		}
		if seen[key] {
			if key == "owner" {
				owner = "unowned"
			}
			return stripped, owner, crit, review, by, "duplicate ownership field '" + key + "'"
		}
		seen[key] = true
		switch key {
		case "owner":
			if value != "unowned" && !followupOwner.MatchString(value) {
				return stripped, owner, crit, review, by, "invalid owner (use @alias or unowned)"
			}
			owner = value
		case "crit":
			if !followupCriticalities[value] {
				return stripped, owner, crit, review, by, "invalid crit '" + value + "' (use low|medium|high)"
			}
			crit = value
		case "review":
			if !ValidReviewDate(value) {
				return stripped, owner, crit, review, by, "invalid review date '" + value + "' (use YYYY-MM-DD)"
			}
			review = value
		case "by":
			by = value
		default:
			return stripped, owner, crit, review, by, "unknown ownership field '" + key + "' (use owner|crit|review|by)"
		}
	}
	if !seen["owner"] || crit == "" || review == "" {
		return stripped, owner, crit, review, by, "incomplete ownership group (declare owner, crit and review together)"
	}
	return stripped, owner, crit, review, by, ""
}

// SpecFollowupRead is what reading the follow-ups of every spec found: the items,
// and what the read could not see (spec pose-source-coverage-integrity). An empty
// Items with losses is not "nothing is owed".
type SpecFollowupRead struct {
	Items    []SpecFollowup
	Coverage SourceCoverage
}

// KnownFollowupDispositions are the dispositions a follow-up can carry. One that is not
// here is not a resolution: it is a typo, and the follow-up still owes one.
var KnownFollowupDispositions = map[string]bool{"open": true, "spawned": true, "covered": true, "duplicate": true, "done": true, "wont-do": true}

// FollowupUnresolved is the one definition of "still owes a disposition": none at all (the
// legacy format), an explicit open, or one this engine does not know.
func FollowupUnresolved(disposition string) bool {
	return disposition == "" || disposition == "open" || !KnownFollowupDispositions[disposition]
}

// Unresolved reports a follow-up that still owes a disposition. One definition, so the
// backlog, the candidates and the obligation projection count the same set.
func (f SpecFollowup) Unresolved() bool { return FollowupUnresolved(f.RawDisposition) }

// ParseSpecFollowups reads every spec's Final Report follow-ups, flat, folder and
// split layouts alike, in path order. It drops what it cannot read; callers that
// must not mistake that for "nothing is owed" use ReadSpecFollowups.
func ParseSpecFollowups(root string) []SpecFollowup {
	return ReadSpecFollowups(root).Items
}

// ReadSpecFollowups reads every spec's Final Report follow-ups, in the flat, folder and
// legacy split layouts the spec listing reads, in path order, and reports each spec it
// could not read or interpret, attributed to the spec its path names.
func ReadSpecFollowups(root string) SpecFollowupRead {
	return ReadSpecFollowupsIn(NativeFiles(), root)
}

// ReadSpecFollowupsIn reads through the operation Files binding so each
// artifact contributing follow-up coverage belongs to the caller's read view.
func ReadSpecFollowupsIn(fsys Files, root string) SpecFollowupRead {
	return readFollowupDimensions(fsys, root, &residualCatalog{})
}

func readFollowupDimensions(fsys Files, root string, catalog *residualCatalog) SpecFollowupRead {
	fsys = FilesOrNative(fsys)
	coverage := SourceCoverage{Losses: []SourceLoss{}}
	entries := []SpecFollowup{}
	specsDir := InstancePath(root, "specs")
	rel := func(path string) string {
		r, err := filepath.Rel(root, path)
		if err != nil {
			return path
		}
		return filepath.ToSlash(r)
	}
	lose := func(path, slug, kind, detail string) {
		coverage.Add(SourceLoss{Producer: "followups", Artifact: rel(path), Scope: slug, AttributedBy: "path", Kind: kind, Detail: detail})
	}
	dirEntries, err := fsys.ReadDir(specsDir)
	if err != nil {
		// Absent is only absent when nothing is there: a link to nowhere reads as
		// "does not exist" and is a lost directory.
		if _, lerr := fsys.Lstat(specsDir); !errors.Is(err, os.ErrNotExist) || lerr == nil {
			coverage.Add(SourceLoss{Producer: "followups", Artifact: InstanceRel(root, "specs"), Kind: LossReadError, Detail: err.Error()})
		}
		coverage.Normalize()
		return SpecFollowupRead{Items: entries, Coverage: coverage}
	}
	type source struct {
		path, slug, text, status string
		ok                       bool
	}
	var sources []source
	for _, e := range dirEntries {
		path := filepath.Join(specsDir, e.Name())
		switch {
		case e.IsDir() || (e.Type()&os.ModeSymlink != 0 && isDirectoryIn(fsys, path)):
			slug := specSlugFromPath(path + "/spec.md")
			specPath := filepath.Join(path, "spec.md")
			// Presence is decided by Lstat: an entry that is there but cannot be resolved
			// (a dangling link) is a spec that was lost, not one that does not exist.
			if _, lerr := fsys.Lstat(specPath); lerr == nil {
				raw, readErr := fsys.ReadFile(specPath)
				if readErr != nil {
					lose(specPath, slug, LossReadError, readErr.Error())
					continue
				}
				sources = append(sources, source{path: specPath, slug: slug, text: string(raw), ok: true})
				continue
			} else if !errors.Is(lerr, os.ErrNotExist) {
				lose(specPath, slug, LossReadError, lerr.Error())
				continue
			}
			// The legacy split layout the spec listing reads: the Final Report lives in
			// one of the section files, and the folder is the spec.
			var files []string
			broken := false
			for _, name := range splitSpecSectionFiles {
				section := filepath.Join(path, name)
				if _, lerr := fsys.Lstat(section); lerr != nil {
					if !errors.Is(lerr, os.ErrNotExist) {
						lose(section, slug, LossReadError, lerr.Error())
						broken = true
					}
					continue
				}
				if fi, serr := fsys.Stat(section); serr != nil {
					lose(section, slug, LossReadError, serr.Error())
					broken = true
				} else if !fi.IsDir() {
					files = append(files, section)
				}
			}
			if len(files) > 0 {
				body, readErr := readSplitSpecBody(fsys, files)
				if readErr != nil {
					lose(path, slug, LossReadError, readErr.Error())
					continue
				}
				sources = append(sources, source{path: path, slug: slug, text: body, status: splitSpecStatus(fsys, files), ok: true})
			} else if _, listErr := fsys.ReadDir(path); listErr != nil && !broken {
				// A folder this process cannot list may hold a spec: absence is not proven.
				lose(path, slug, LossReadError, listErr.Error())
			}
		case e.Type()&os.ModeSymlink != 0 && !strings.HasSuffix(e.Name(), ".md"):
			// A link that stood for a spec folder and no longer resolves: it is neither
			// a directory nor a flat spec, and it is not absent.
			if _, statErr := fsys.Stat(path); statErr != nil {
				lose(path, specSlugFromPath(path+"/spec.md"), LossReadError, statErr.Error())
			}
		case strings.HasSuffix(e.Name(), ".md") && !strings.EqualFold(e.Name(), "README.md"):
			slug := specSlugFromPath(path)
			raw, readErr := fsys.ReadFile(path)
			if readErr != nil {
				lose(path, slug, LossReadError, readErr.Error())
				continue
			}
			sources = append(sources, source{path: path, slug: slug, text: string(raw), ok: true})
		}
	}
	sort.SliceStable(sources, func(i, j int) bool { return sources[i].path < sources[j].path })
	var routes routeIndex
	for _, src := range sources {
		text := src.text
		if first, _, _ := strings.Cut(text, "\n"); strings.TrimSpace(first) == "---" && !frontmatterClosed(text) {
			// The header never ends, so the status and the slug are unknown and the body
			// is not where the spec says it is.
			lose(src.path, src.slug, LossParseError, "the frontmatter is not closed")
		}
		body := followupHTMLCommentRE.ReplaceAllString(text, "")
		fm, _ := SplitFrontmatter(text)
		specSlug := strings.TrimSpace(fm["slug"])
		if specSlug == "" {
			specSlug = src.slug
		}
		status := src.status
		if status == "" {
			status = followupFrontmatterStatus(body)
		}
		catalog.add(specSlug, status, text)
		routes.add(specSlug, status, strings.TrimSpace(fm["supersedes"]), text)
		if routes.tests == nil && len(routes.specs[specSlug].evidence) > 0 {
			tests, losses := (Store{Root: root, FS: fsys}).testNamesRead()
			routes.tests = tests
			for _, loss := range losses {
				coverage.Add(loss)
			}
		}
		path := src.path
		inFinal, inFollowups := false, false
		ordinal := 0
		// A follow-up may wrap across lines: everything until the next bullet,
		// heading or blank line belongs to it (spec
		// pose-release-cycle-debt-closure, R4).
		var pending string
		flush := func() {
			if pending == "" {
				return
			}
			text, disposition, target := pending, "", ""
			if parsed := followupDispositionRE.FindStringSubmatch(text); parsed != nil {
				disposition, target, text = parsed[1], strings.TrimSpace(parsed[2]), strings.TrimSpace(parsed[3])
			}
			stripped, owner, crit, review, by, metaErr := ParseFollowupMeta(text)
			if metaErr != "" {
				owner = "unowned"
			}
			identity, stripped := parseResidualPrefix(specSlug, stripped)
			if stripped == "" && !(strings.TrimSpace(pending) == "[open]" && status != "done") {
				// A bullet that names a disposition and no follow-up is an item cut short or
				// emptied: it is reported, not dropped, and no description is invented for it.
				// Only the template's bare "- [open]" placeholder, in a spec that is not
				// finished, is expected and says nothing; one that carries ownership or
				// belongs to a finished spec is work that was recorded and lost its text.
				lose(path, specSlug, LossInvalid, "a follow-up bullet has no description")
			}
			if stripped != "" {
				ordinal++
				dispositionErr := ""
				if disposition != "" && !KnownFollowupDispositions[disposition] {
					dispositionErr = "unknown disposition '" + disposition + "' (use open|spawned|covered|duplicate|done|wont-do); it is not a resolution"
				}
				entries = append(entries, SpecFollowup{
					ResidualIdentity: identity, Spec: specSlug, SpecStatus: status, Path: path, Ordinal: ordinal,
					RawDisposition: disposition, Target: target, Text: stripped,
					Owner: owner, Criticality: crit, Review: review, By: by, MetaErr: metaErr, DispositionErr: dispositionErr,
				})
			}
			pending = ""
		}
		for _, line := range strings.Split(body, "\n") {
			if strings.HasPrefix(line, "## ") {
				flush()
				heading := strings.TrimSpace(strings.TrimLeft(line, "#0123456789. "))
				inFinal = strings.HasPrefix(strings.ToLower(heading), "final report")
				inFollowups = false
				continue
			}
			if inFinal && strings.HasPrefix(line, "### ") {
				flush()
				inFollowups = strings.HasPrefix(strings.ToLower(strings.TrimSpace(strings.TrimPrefix(line, "###"))), "follow-up")
				continue
			}
			if !inFollowups {
				continue
			}
			if match := followupBulletRE.FindStringSubmatch(line); match != nil {
				flush()
				pending = match[1]
				continue
			}
			if pending != "" {
				if trimmed := strings.TrimSpace(line); trimmed != "" {
					pending += " " + trimmed
				} else {
					flush()
				}
			}
		}
		flush()
	}
	coverage.Normalize()
	resolveResiduals(entries, coverage.Complete())
	for i := range entries {
		entry := &entries[i]
		entry.Route = routes.resolve(*entry)
		entry.Dimensions = catalog.followup(*entry)
		if entry.Route != nil && entry.Route.Incomplete {
			lose(entry.Path, entry.Spec, LossScanIncomplete, entry.Route.Reason)
		}
	}
	coverage.Normalize()
	return SpecFollowupRead{Items: entries, Coverage: coverage}
}

func isDirectoryIn(files Files, path string) bool {
	info, err := files.Stat(path)
	return err == nil && info.IsDir()
}

// frontmatterClosed reports that a text that opens a header closes it.
func frontmatterClosed(text string) bool {
	_, rest, _ := strings.Cut(text, "\n")
	for rest != "" {
		line, tail, _ := strings.Cut(rest, "\n")
		if strings.TrimSpace(line) == "---" {
			return true
		}
		rest = tail
	}
	return false
}

func followupFrontmatterStatus(text string) string {
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return "unset"
	}
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		if strings.HasPrefix(line, "status:") {
			return strings.TrimSpace(strings.SplitN(strings.TrimPrefix(line, "status:"), "#", 2)[0])
		}
	}
	return "unset"
}
