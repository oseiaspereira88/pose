package specs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
)

// Followup is one follow-up bullet of a spec's Final Report. The parser
// lives here so the CLI backlog and the obligation projection read follow-ups
// the same way (spec pose-obligation-projection); `pose followups` adds its
// synthesized sources on top.
type Followup struct {
	Dimensions core.ResidualDimensions
	Route      *core.FollowupRoute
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
	FollowupBulletRE      = regexp.MustCompile(`^\s*-\s+(.*\S)\s*$`)
	FollowupDispositionRE = regexp.MustCompile(`^\[\s*([a-z-]+)(?:\s*:\s*([^\]]+))?\s*\]\s*(.*)$`)
	FollowupHTMLCommentRE = regexp.MustCompile(`(?s)<!--.*?-->`)
)

// FollowupRead is what reading the follow-ups of every spec found: the items,
// and what the read could not see (spec pose-source-coverage-integrity). An empty
// Items with losses is not "nothing is owed".
type FollowupRead struct {
	Items    []Followup
	Coverage core.SourceCoverage
}

// FollowupFiles reads the specs through the caller's view.
type FollowupFiles interface {
	SectionReader
	ReadDir(string) ([]fs.DirEntry, error)
	Lstat(string) (fs.FileInfo, error)
	Stat(string) (fs.FileInfo, error)
}

// FollowupSource is where the follow-ups of a project are read.
type FollowupSource struct {
	Files FollowupFiles
	Root  string
	// Dir holds the specs; DirName is how a loss of the whole directory names it.
	Dir, DirName string
	// Tests are the names a routed follow-up may give as evidence, asked only
	// when one does.
	Tests func() (map[string]bool, []core.SourceLoss)
}

// Unresolved reports a follow-up that still owes a disposition. One definition, so the
// backlog, the candidates and the obligation projection count the same set.
func (f Followup) Unresolved() bool { return FollowupUnresolved(f.RawDisposition) }

func (src FollowupSource) Read(catalog *ResidualCatalog) FollowupRead {
	fsys, root, specsDir := src.Files, src.Root, src.Dir
	coverage := core.SourceCoverage{Losses: []core.SourceLoss{}}
	entries := []Followup{}
	rel := func(path string) string {
		r, err := filepath.Rel(root, path)
		if err != nil {
			return path
		}
		return filepath.ToSlash(r)
	}
	lose := func(path, slug, kind, detail string) {
		coverage.Add(core.SourceLoss{Producer: "followups", Artifact: rel(path), Scope: slug, AttributedBy: "path", Kind: kind, Detail: detail})
	}
	dirEntries, err := fsys.ReadDir(specsDir)
	if err != nil {
		// Absent is only absent when nothing is there: a link to nowhere reads as
		// "does not exist" and is a lost directory.
		if _, lerr := fsys.Lstat(specsDir); !errors.Is(err, os.ErrNotExist) || lerr == nil {
			coverage.Add(core.SourceLoss{Producer: "followups", Artifact: src.DirName, Kind: core.LossReadError, Detail: err.Error()})
		}
		coverage.Normalize()
		return FollowupRead{Items: entries, Coverage: coverage}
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
			slug := SlugFromPath(path + "/spec.md")
			specPath := filepath.Join(path, "spec.md")
			// Presence is decided by Lstat: an entry that is there but cannot be resolved
			// (a dangling link) is a spec that was lost, not one that does not exist.
			if _, lerr := fsys.Lstat(specPath); lerr == nil {
				raw, readErr := fsys.ReadFile(specPath)
				if readErr != nil {
					lose(specPath, slug, core.LossReadError, readErr.Error())
					continue
				}
				sources = append(sources, source{path: specPath, slug: slug, text: string(raw), ok: true})
				continue
			} else if !errors.Is(lerr, os.ErrNotExist) {
				lose(specPath, slug, core.LossReadError, lerr.Error())
				continue
			}
			// The legacy split layout the spec listing reads: the Final Report lives in
			// one of the section files, and the folder is the spec.
			var files []string
			broken := false
			for _, name := range SplitSectionFiles {
				section := filepath.Join(path, name)
				if _, lerr := fsys.Lstat(section); lerr != nil {
					if !errors.Is(lerr, os.ErrNotExist) {
						lose(section, slug, core.LossReadError, lerr.Error())
						broken = true
					}
					continue
				}
				if fi, serr := fsys.Stat(section); serr != nil {
					lose(section, slug, core.LossReadError, serr.Error())
					broken = true
				} else if !fi.IsDir() {
					files = append(files, section)
				}
			}
			if len(files) > 0 {
				body, readErr := ReadSplitBody(fsys, files)
				if readErr != nil {
					lose(path, slug, core.LossReadError, readErr.Error())
					continue
				}
				sources = append(sources, source{path: path, slug: slug, text: body, status: SplitStatus(fsys, files), ok: true})
			} else if _, listErr := fsys.ReadDir(path); listErr != nil && !broken {
				// A folder this process cannot list may hold a spec: absence is not proven.
				lose(path, slug, core.LossReadError, listErr.Error())
			}
		case e.Type()&os.ModeSymlink != 0 && !strings.HasSuffix(e.Name(), ".md"):
			// A link that stood for a spec folder and no longer resolves: it is neither
			// a directory nor a flat spec, and it is not absent.
			if _, statErr := fsys.Stat(path); statErr != nil {
				lose(path, SlugFromPath(path+"/spec.md"), core.LossReadError, statErr.Error())
			}
		case strings.HasSuffix(e.Name(), ".md") && !strings.EqualFold(e.Name(), "README.md"):
			slug := SlugFromPath(path)
			raw, readErr := fsys.ReadFile(path)
			if readErr != nil {
				lose(path, slug, core.LossReadError, readErr.Error())
				continue
			}
			sources = append(sources, source{path: path, slug: slug, text: string(raw), ok: true})
		}
	}
	sort.SliceStable(sources, func(i, j int) bool { return sources[i].path < sources[j].path })
	var routes routeIndex
	for _, spec := range sources {
		text := spec.text
		if first, _, _ := strings.Cut(text, "\n"); strings.TrimSpace(first) == "---" && !FrontmatterClosed(text) {
			// The header never ends, so the status and the slug are unknown and the body
			// is not where the spec says it is.
			lose(spec.path, spec.slug, core.LossParseError, "the frontmatter is not closed")
		}
		body := FollowupHTMLCommentRE.ReplaceAllString(text, "")
		fm, _ := SplitFrontmatter(text)
		specSlug := strings.TrimSpace(fm["slug"])
		if specSlug == "" {
			specSlug = spec.slug
		}
		status := spec.status
		if status == "" {
			status = followupFrontmatterStatus(body)
		}
		catalog.Add(specSlug, status, text)
		routes.add(specSlug, status, strings.TrimSpace(fm["supersedes"]), text)
		if routes.tests == nil && len(routes.specs[specSlug].evidence) > 0 {
			tests, losses := src.Tests()
			routes.tests = tests
			for _, loss := range losses {
				coverage.Add(loss)
			}
		}
		path := spec.path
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
			if parsed := FollowupDispositionRE.FindStringSubmatch(text); parsed != nil {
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
				lose(path, specSlug, core.LossInvalid, "a follow-up bullet has no description")
			}
			if stripped != "" {
				ordinal++
				dispositionErr := ""
				if disposition != "" && !KnownFollowupDispositions[disposition] {
					dispositionErr = "unknown disposition '" + disposition + "' (use open|spawned|covered|duplicate|done|wont-do); it is not a resolution"
				}
				entries = append(entries, Followup{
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
			if match := FollowupBulletRE.FindStringSubmatch(line); match != nil {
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
			lose(entry.Path, entry.Spec, core.LossScanIncomplete, entry.Route.Reason)
		}
	}
	coverage.Normalize()
	return FollowupRead{Items: entries, Coverage: coverage}
}

func isDirectoryIn(files FollowupFiles, path string) bool {
	info, err := files.Stat(path)
	return err == nil && info.IsDir()
}

// FrontmatterClosed reports that a text that opens a header closes it.
func FrontmatterClosed(text string) bool {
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
