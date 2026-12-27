package pose

import (
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// ResidualDimensions describes a source declaration. Phase restrictions remain
// exclusively on the obligation that supplied them.
type ResidualDimensions struct {
	Version     int               `json:"version"`
	Subject     string            `json:"subject"`
	Nature      string            `json:"nature"`
	Source      string            `json:"source,omitempty"`
	DeclaredFor string            `json:"declared_for,omitempty"`
	Basis       map[string]string `json:"basis,omitempty"`
	Requirement string            `json:"requirement,omitempty"`
	Portion     string            `json:"portion,omitempty"`
	TriageOwner string            `json:"triage_owner,omitempty"`
	Review      string            `json:"review,omitempty"`
	Severity    string            `json:"severity,omitempty"`
	Criticality string            `json:"criticality,omitempty"`
	Urgency     string            `json:"urgency,omitempty"`
	Implementer string            `json:"implementer,omitempty"`
	Release     string            `json:"release,omitempty"`
	Consumer    string            `json:"consumer,omitempty"`
	Route       *FollowupRoute    `json:"route,omitempty"`
	Limit       string            `json:"limit,omitempty"`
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
type residualCatalog struct {
	active       map[string]string
	declarations map[string][]residualDeclaration
	requirements map[string]map[string]string
}

func (c *residualCatalog) add(slug, status, body string) {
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
				commitments = debtCommitments(body, status)
			}
			if !commitments[subject] {
				continue
			}
		}
		c.declarations[subject] = append(c.declarations[subject], decl)
	}
}

func (c *residualCatalog) current(ref, portion string) bool {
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
				if m := traceReqLineRE.FindStringSubmatch("- " + string(seg.Value(src))); m != nil && strings.TrimSpace(m[3]) != "" {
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

func unknownDimensions(subject string) ResidualDimensions {
	return ResidualDimensions{Version: 1, Subject: subject, Nature: "unknown", Limit: "no supported declaration for this subject"}
}

func (c *residualCatalog) describe(subject, alias string) ResidualDimensions {
	d := unknownDimensions(subject)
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
		if c.current(ref, f["portion"]) {
			d.Requirement, d.Portion = ref, f["portion"]
		} else {
			d.Limit = "no unique active requirement and portion; verify scope"
		}
	}
	d.Urgency = f["urgency"]
	if who := f["implementer"]; who != "" {
		if followupOwner.MatchString(who) {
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

func (c *residualCatalog) followup(f SpecFollowup) ResidualDimensions {
	d := unknownDimensions(f.OccurrenceID)
	if f.TrackedID != "" {
		d = c.describe(f.TrackedID, f.Alias)
	}
	d.Route = f.Route
	d.TriageOwner, d.Review, d.Criticality = f.Owner, f.Review, f.Criticality
	return d
}

// ResidualGroups indexes observations without adding a second obligation.
// A routed item is never counted as an open implementation request.
type ResidualGroups struct {
	ByNature          map[string][]string `json:"by_nature"`
	Intentions        map[string][]string `json:"intentions,omitempty"`
	RoutedCommitments int                 `json:"routed_commitments"`
	RoutingCandidates int                 `json:"routing_candidates"`
	OpenFollowups     int                 `json:"open_followups"`
	Findings          int                 `json:"findings"`
}

func (g *ResidualGroups) add(id string, d ResidualDimensions, identity *ResidualIdentity) {
	if g.ByNature == nil {
		g.ByNature = map[string][]string{}
	}
	g.ByNature[d.Nature] = append(g.ByNature[d.Nature], id)
	if identity == nil {
		g.Findings++
		return
	}
	if identity.TrackedID != "" {
		if g.Intentions == nil {
			g.Intentions = map[string][]string{}
		}
		g.Intentions[identity.TrackedID] = append(g.Intentions[identity.TrackedID], id)
	}
	if d.Route != nil && !d.Route.Candidate {
		g.RoutedCommitments++
	} else if d.Route != nil {
		g.RoutingCandidates++
	} else {
		g.OpenFollowups++
	}
}

func (d ResidualDimensions) Description() string {
	line := "nature=" + d.Nature
	if d.Requirement != "" {
		line += " requirement=" + d.Requirement + " (" + d.Portion + ")"
	}
	if d.Release != "" {
		line += " release=" + d.Release + " consumer=" + d.Consumer
	}
	if d.Limit != "" {
		line += " — " + d.Limit
	}
	return line
}
