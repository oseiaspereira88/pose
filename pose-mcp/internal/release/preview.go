package release

import (
	"fmt"
	"strings"
)

// PreviewSource is one pending file a preview of the notes may hold.
type PreviewSource struct {
	Name, Text string
	Fields     map[string]string
}

// PreviewNotes renders pending fragments before any cut. It is advisory: it
// keeps its own category order, reads an unknown category as a change, and
// leaves out a file without text. filter keeps the specs with that prefix.
func PreviewNotes(version, filter string, sources []PreviewSource) string {
	categories := []string{"security", "added", "changed", "fixed", "deprecated", "removed"}
	buckets := map[string][]string{}
	breaking := []string{}
	for _, source := range sources {
		parts := strings.SplitN(source.Text, "---", 3)
		if len(parts) < 3 {
			continue
		}
		body := strings.Join(strings.Fields(previewText(strings.TrimSpace(parts[2]))), " ")
		if body == "" {
			continue
		}
		spec := source.Fields["spec"]
		if spec == "" {
			spec = strings.TrimSuffix(source.Name, ".md")
		}
		if filter != "" && !strings.HasPrefix(spec, filter) {
			continue
		}
		category := source.Fields["category"]
		if changelogLabels[category] == "" {
			category = "changed"
		}
		line := fmt.Sprintf("- %s (`%s`)", body, spec)
		if strings.EqualFold(source.Fields["breaking"], "true") {
			breaking = append(breaking, line)
		}
		buckets[category] = append(buckets[category], line)
	}
	var out strings.Builder
	if version == "" {
		out.WriteString("## Unreleased\n\n")
	} else {
		fmt.Fprintf(&out, "## POSE %s\n\n", version)
	}
	if len(breaking) > 0 {
		fmt.Fprintf(&out, "### ⚠️ Breaking changes\n%s\n\n", strings.Join(breaking, "\n"))
	}
	if len(buckets) == 0 {
		out.WriteString("_No user-facing changes recorded._\n")
	}
	for _, category := range categories {
		if len(buckets[category]) > 0 {
			fmt.Fprintf(&out, "### %s\n%s\n\n", CategoryLabel(category), strings.Join(buckets[category], "\n"))
		}
	}
	return out.String()
}

// previewText drops comments; an unterminated one takes the rest of the text.
func previewText(body string) string {
	for {
		start := strings.Index(body, "<!--")
		if start < 0 {
			return body
		}
		end := strings.Index(body[start+4:], "-->")
		if end < 0 {
			return body[:start]
		}
		body = body[:start] + body[start+4+end+3:]
	}
}
