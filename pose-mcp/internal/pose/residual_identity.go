package pose

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

func occurrenceID(kind string, parts ...string) string {
	return fmt.Sprintf("%s-v2-%x", kind, sha256.Sum256([]byte(strings.Join(parts, "\x00"))))
}

// Only top-level declarations are evidence. Markdown examples, HTML comments,
// quotes and nested lists cannot start a commitment section.
func debtCommitments(body, status string) map[string]bool {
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

func mentionsDebt(body string, item TechDebtItem) bool {
	for _, token := range []string{item.ID, item.LegacyID, item.File, item.Component} {
		if token == "" {
			continue
		}
		rest := body
		for {
			before, after, found := strings.Cut(rest, token)
			if !found {
				break
			}
			const separators = " \t\r\n()[]{}<>,;:\"'`"
			left := before == "" && len(rest) == len(body) || len(before) > 0 && strings.IndexByte(separators, before[len(before)-1]) >= 0
			right := after == "" || strings.IndexByte(separators, after[0]) >= 0
			period := strings.HasPrefix(after, ".") && (len(after) == 1 || strings.IndexByte(separators, after[1]) >= 0)
			if left && (right || period) {
				return true
			}
			rest = after
		}
	}
	return false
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
func resolveResiduals(items []SpecFollowup, complete bool) {
	live, claims := map[string]int{}, map[string]int{}
	for i := range items {
		f := &items[i]
		f.OccurrenceID = occurrenceID("FU", f.Path, fmt.Sprint(f.Ordinal), f.Text)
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
