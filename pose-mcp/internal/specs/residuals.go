package specs

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

func OccurrenceID(kind string, parts ...string) string {
	return fmt.Sprintf("%s-v2-%x", kind, sha256.Sum256([]byte(strings.Join(parts, "\x00"))))
}

// Only top-level declarations are evidence. Markdown examples, HTML comments,
// quotes and nested lists cannot start a commitment section.
func DebtCommitments(body, status string) map[string]bool {
	if (status != "in-progress" && status != "active") || !strings.Contains(body, "### Debt commitments") {
		return nil
	}
	src := []byte(body)
	doc := goldmark.DefaultParser().Parse(text.NewReader(src))
	ids := map[string]bool{}
	active := false
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok {
			active = h.Level == 3 && h.Lines().Len() == 1 && string(h.Lines().Value(src)) == "Debt commitments"
			continue
		}
		if !active {
			continue
		}
		active = false
		list, ok := n.(*ast.List)
		if !ok || list.Marker != '-' {
			continue
		}
		for li := list.FirstChild(); li != nil; li = li.NextSibling() {
			b := li.FirstChild()
			if b == nil || (b.Kind() != ast.KindTextBlock && b.Kind() != ast.KindParagraph) || b.NextSibling() != nil || b.Lines().Len() != 1 {
				continue
			}
			seg := b.Lines().At(0)
			if seg.Start < 2 || string(src[seg.Start-2:seg.Start]) != "- " {
				continue
			}
			line := strings.TrimSpace(string(seg.Value(src)))
			if id, ok := strings.CutPrefix(line, "covers: DEBT-v2-"); ok && len(id) == 64 {
				ids["DEBT-v2-"+id] = true
			}
		}
	}
	return ids
}

// ResidualIdentity separates a snapshot locator from an author-assigned key.
// Former keys are direct provenance only. They never change a disposition.
type ResidualIdentity struct {
	IdentityVersion int    `json:"identity_version,omitempty"`
	OccurrenceID    string `json:"occurrence_id,omitempty"`
	TrackedID       string `json:"tracked_id,omitempty"`
	FormerID        string `json:"former_id,omitempty"`
	Alias           string `json:"alias,omitempty"`
	IdentityLimit   string `json:"identity_limit,omitempty"`
}

var trackedPrefix = regexp.MustCompile(`^@id\(([a-z0-9][a-z0-9-]{0,63})\)(?: @from\((spec:[a-z0-9][a-z0-9-]*#[a-z0-9][a-z0-9-]{0,63})\))?(?: |$)`)

func parseResidualPrefix(spec, body string) (ResidualIdentity, string) {
	id := ResidualIdentity{IdentityVersion: 2}
	if m := trackedPrefix.FindStringSubmatch(body); m != nil {
		rest := strings.TrimSpace(body[len(m[0]):])
		if !strings.HasPrefix(rest, "@from(") && !strings.HasPrefix(rest, "@id(") {
			id.TrackedID = "spec:" + spec + "#" + m[1]
			id.FormerID = m[2]
			return id, rest
		}
	}
	if strings.HasPrefix(body, "@id(") || strings.HasPrefix(body, "@from(") {
		id.IdentityLimit = "invalid identity declaration"
	} else {
		id.IdentityLimit = "legacy locator only; reconcile changes manually"
	}
	return id, body
}

// Index once. An old key must be retired, hence a chain or cycle always
// collides with a live key and no graph traversal is needed.
func resolveResiduals(items []Followup, complete bool) {
	live, claims := map[string]int{}, map[string]int{}
	for i := range items {
		f := &items[i]
		f.OccurrenceID = OccurrenceID("FU", f.Path, fmt.Sprint(f.Ordinal), f.Text)
		live[f.TrackedID]++
		claims[f.FormerID]++
	}
	for i := range items {
		f := &items[i]
		switch {
		case f.TrackedID == "":
			continue
		case live[f.TrackedID] > 1:
			f.IdentityLimit = "duplicate tracked ID " + f.TrackedID
			f.TrackedID = ""
		case !complete:
			f.IdentityLimit = "incomplete source; cannot verify uniqueness of " + f.TrackedID
			f.TrackedID = ""
		case f.FormerID == "":
			continue
		case live[f.FormerID] > 0:
			f.IdentityLimit = "alias conflicts with live ID (possible cycle)"
		case claims[f.FormerID] > 1:
			f.IdentityLimit = "conflicting alias claims"
		default:
			f.Alias = f.FormerID
		}
	}
}

var natureBasis = map[string][]string{
	"technical-debt":        {"decision", "cost", "trigger"},
	"defect":                {"expected", "observed", "reproduction"},
	"incomplete-commitment": {"requirement", "portion"},
	"evidence-gap":          {"criterion", "missing"},
	"adoption-operation":    {"consumer", "action", "implementer"},
	"optional-improvement":  {"value", "trigger"},
}

func residualField(key string) bool {
	switch key {
	case "subject", "nature", "requirement", "portion", "urgency", "implementer", "release", "consumer":
		return true
	}
	for _, fields := range natureBasis {
		for _, name := range fields {
			if name == key {
				return true
			}
		}
	}
	return false
}

type residualDeclaration struct {
	source  string
	fields  map[string]string
	invalid bool
}

// Index declarations during the source read. Parse referenced requirements
// lazily and only once per spec, without reopening any file.
type ResidualCatalog struct {
	active       map[string]string
	declarations map[string][]residualDeclaration
	requirements map[string]map[string]string
}

func (c *ResidualCatalog) Add(slug, status, body string) {
	if c.active == nil {
		c.active = map[string]string{}
		c.declarations = map[string][]residualDeclaration{}
		c.requirements = map[string]map[string]string{}
	}
	ref := "spec:" + slug
	_, duplicate := c.active[ref]
	if status != "in-progress" || duplicate {
		c.active[ref] = ""
	} else {
		c.active[ref] = body
	}
	if !strings.Contains(body, "```pose-residual") && !strings.Contains(body, "~~~pose-residual") {
		return
	}
	var commitments map[string]bool
	src := []byte(body)
	doc := goldmark.DefaultParser().Parse(text.NewReader(src))
	for block := doc.FirstChild(); block != nil; block = block.NextSibling() {
		fence, ok := block.(*ast.FencedCodeBlock)
		if !ok || fence.Info == nil || strings.TrimSpace(string(fence.Info.Text(src))) != "pose-residual" {
			continue
		}
		// Markdown accepts an unterminated fence at EOF. Declarations require
		// a closing delimiter so a truncated document cannot establish a claim.
		lines := fence.Lines()
		if lines.Len() == 0 {
			continue
		}
		last := lines.At(lines.Len() - 1)
		if last.Stop >= len(src) {
			continue
		}
		decl := residualDeclaration{source: ref, fields: map[string]string{}}
		for _, line := range strings.Split(string(fence.Lines().Value(src)), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			key, value, ok := strings.Cut(line, "=")
			key, value = strings.TrimSpace(key), strings.TrimSpace(value)
			if !ok || !residualField(key) || value == "" || decl.fields[key] != "" {
				decl.invalid = true
				continue
			}
			decl.fields[key] = value
		}
		subject := decl.fields["subject"]
		if subject == "" {
			continue
		}
		if strings.HasPrefix(subject, "DEBT-v2-") {
			if commitments == nil {
				commitments = DebtCommitments(body, status)
			}
			if !commitments[subject] {
				continue
			}
		}
		c.declarations[subject] = append(c.declarations[subject], decl)
	}
}

func (c *ResidualCatalog) Current(ref, portion string) bool {
	source, id, ok := strings.Cut(ref, "#")
	if !ok || id == "" || c.active[source] == "" {
		return false
	}
	if c.requirements[source] == nil {
		portions := map[string]string{}
		src := []byte(c.active[source])
		doc := goldmark.DefaultParser().Parse(text.NewReader(src))
		inRequirements := false
		for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
			if h, ok := n.(*ast.Heading); ok && h.Level <= 2 {
				inRequirements = h.Level == 2 && strings.EqualFold(strings.TrimSpace(string(h.Lines().Value(src))), "2. Requirements")
				continue
			}
			list, ok := n.(*ast.List)
			if !inRequirements || !ok || list.Marker != '-' {
				continue
			}
			for li := list.FirstChild(); li != nil; li = li.NextSibling() {
				b := li.FirstChild()
				if b == nil || (b.Kind() != ast.KindTextBlock && b.Kind() != ast.KindParagraph) || b.Lines().Len() == 0 {
					continue
				}
				seg := b.Lines().At(0)
				if m := RequirementLineRE.FindStringSubmatch("- " + string(seg.Value(src))); m != nil && strings.TrimSpace(m[3]) != "" {
					if _, seen := portions[m[1]]; seen {
						portions[m[1]] = ""
					} else {
						portions[m[1]] = strings.Join(strings.Fields(m[3]), " ")
					}
				}
			}
		}
		for _, r := range ParseRequirementTrace(string(src)).Requirements {
			if r.Entry != nil {
				delete(portions, r.ID)
			}
		}
		c.requirements[source] = portions
	}
	quote := strings.Join(strings.Fields(portion), " ")
	return quote != "" && strings.Contains(" "+c.requirements[source][id]+" ", " "+quote+" ")
}

func UnknownDimensions(subject string) core.ResidualDimensions {
	return core.ResidualDimensions{Version: 1, Subject: subject, Nature: "unknown", Limit: "no supported declaration for this subject"}
}

func (c *ResidualCatalog) Describe(subject, alias string) core.ResidualDimensions {
	d := UnknownDimensions(subject)
	ds := c.declarations[subject]
	if alias != "" && len(c.declarations[alias]) > 0 {
		if len(ds) != 0 {
			d.Limit = "conflicting current and former declarations"
			return d
		}
		ds = c.declarations[alias]
	}
	if len(ds) == 0 {
		return d
	}
	if len(ds) != 1 || ds[0].invalid {
		d.Limit = "ambiguous or malformed declaration"
		return d
	}
	decl := ds[0]
	if !strings.HasPrefix(subject, "DEBT-v2-") && !strings.HasPrefix(subject, decl.source+"#") {
		d.Limit = "declaration outside owning spec"
		return d
	}
	f := decl.fields
	d.Source, d.DeclaredFor = decl.source, f["subject"]
	d.Limit = ""
	if ref := f["requirement"]; ref != "" || f["portion"] != "" {
		if c.Current(ref, f["portion"]) {
			d.Requirement, d.Portion = ref, f["portion"]
		} else {
			d.Limit = "no unique active requirement and portion; verify scope"
		}
	}
	d.Urgency = f["urgency"]
	if who := f["implementer"]; who != "" {
		if FollowupOwner.MatchString(who) {
			d.Implementer = who
		} else {
			d.Limit = strings.TrimSpace(d.Limit + " invalid implementation owner")
		}
	}
	d.Consumer = f["consumer"]
	if f["release"] != "" {
		if d.Consumer != "" {
			d.Release = f["release"]
		} else {
			d.Limit = strings.TrimSpace(d.Limit + " release lacks a consumer")
		}
	}
	required, ok := natureBasis[f["nature"]]
	basis := map[string]string{}
	for _, key := range required {
		if f[key] == "" || key == "requirement" && d.Requirement == "" || key == "implementer" && d.Implementer == "" {
			ok = false
			break
		}
		basis[key] = f[key]
	}
	if !ok {
		d.Limit = strings.TrimSpace(d.Limit + " insufficient basis for classification")
		return d
	}
	d.Nature, d.Basis = f["nature"], basis
	return d
}

func (c *ResidualCatalog) followup(f Followup) core.ResidualDimensions {
	d := UnknownDimensions(f.OccurrenceID)
	if f.TrackedID != "" {
		d = c.Describe(f.TrackedID, f.Alias)
	}
	d.Route = f.Route
	d.TriageOwner, d.Review, d.Criticality = f.Owner, f.Review, f.Criticality
	return d
}
