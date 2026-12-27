package specs

import (
	"fmt"
	"strconv"
	"strings"
)

func RemediationValues(value string) []string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		value = strings.TrimSpace(value[1 : len(value)-1])
	}
	if value == "" {
		return nil
	}
	values := strings.Split(value, ",")
	for i := range values {
		values[i] = strings.TrimSpace(values[i])
	}
	return values
}
func HasFrontmatterEnd(text string) bool {
	_, rest, _ := strings.Cut(text, "\n")
	for line := range strings.SplitSeq(rest, "\n") {
		if strings.TrimSpace(line) == "---" {
			return true
		}
	}
	return false
}

// Spec is the parsed view of a POSE spec: the lifecycle frontmatter plus the
// markdown body. Body is only populated by GetSpec; listings stay light.
type Spec struct {
	Slug        string   `json:"slug"`
	Status      string   `json:"status"`
	CreatedAt   string   `json:"created_at,omitempty"`
	CompletedAt string   `json:"completed_at,omitempty"`
	Supersedes  string   `json:"supersedes,omitempty"`
	DependsOn   []string `json:"depends_on,omitempty"`
	Remediates  []string `json:"remediates,omitempty"`
	Priority    *int     `json:"priority,omitempty"`
	Components  []string `json:"components,omitempty"`
	Delivers    []string `json:"delivers,omitempty"`
	Title       string   `json:"title,omitempty"`
	Path        string   `json:"path"`
	Body        string   `json:"body,omitempty"`
}

func Parse(text, path, slug string, includeBody, checking bool) (*Spec, error) {
	fm, body := SplitFrontmatter(text)
	if checking && strings.TrimSpace(strings.SplitN(text, "\n", 2)[0]) == "---" && body == "" {
		if !HasFrontmatterEnd(text) {
			return nil, fmt.Errorf("unterminated frontmatter")
		}
	}
	sp := &Spec{Slug: slug, Path: path}
	for key, value := range fm {
		value = strings.Clone(value)
		switch key {
		case "slug":
			if value != "" {
				sp.Slug = value
			}
		case "status":
			sp.Status = value
		case "created_at":
			sp.CreatedAt = value
		case "completed_at":
			sp.CompletedAt = value
		case "supersedes":
			sp.Supersedes = value
		case "depends_on":
			sp.DependsOn = ParseInlineList(value)
		case "remediates":
			sp.Remediates = RemediationValues(value)
		case "priority":
			if n, err := strconv.Atoi(value); err == nil && n >= 0 {
				sp.Priority = &n
			}
		case "components":
			sp.Components = ParseInlineList(value)
		case "delivers":
			sp.Delivers = ParseInlineList(value)
		}
	}
	sp.Title = strings.Clone(FirstHeading(body))
	if includeBody {
		sp.Body = body
	}
	return sp, nil
}

// splitFrontmatter separates the leading `--- … ---` block from the markdown
// body. POSE frontmatter is deliberately flat (key: value per line) — that is
// the whole contract — and template files carry trailing `# comments` on the
// value, which are stripped.
func SplitFrontmatter(content string) (map[string]string, string) {
	fm := map[string]string{}
	first, rest, _ := strings.Cut(content, "\n")
	if strings.TrimSpace(first) != "---" {
		return fm, content
	}
	for rest != "" {
		line, tail, _ := strings.Cut(rest, "\n")
		if strings.TrimSpace(line) == "---" {
			return fm, tail
		}
		if key, value, ok := strings.Cut(line, ":"); ok {
			fm[strings.TrimSpace(key)] = cleanValue(value)
		}
		rest = tail
	}
	return fm, "" // unterminated frontmatter: no body
}

// ReplaceFrontmatterValue sets a key of the leading frontmatter, adding it when it
// is absent.
func ReplaceFrontmatterValue(content, key, value string) string {
	end := strings.Index(content[4:], "\n---")
	if end < 0 {
		return content
	}
	end += 4
	head, tail := content[:end], content[end:]
	lines := strings.Split(head, "\n")
	found := false
	for i, line := range lines {
		if strings.HasPrefix(line, key+":") {
			lines[i] = key + ": " + value
			found = true
		}
	}
	if !found {
		lines = append(lines, key+": "+value)
	}
	return strings.Join(lines, "\n") + tail
}

// FrontmatterRepeats reports the keys among names that the frontmatter of content declares
// more than once. SplitFrontmatter keeps the last, so a reader that selects by one of them
// would otherwise read a record as the owner of its last line and ignore the first.
func FrontmatterRepeats(content string, names ...string) []string {
	first, rest, _ := strings.Cut(content, "\n")
	if strings.TrimSpace(first) != "---" {
		return nil
	}
	seen := map[string]int{}
	for rest != "" {
		line, tail, _ := strings.Cut(rest, "\n")
		if strings.TrimSpace(line) == "---" {
			break
		}
		if key, _, ok := strings.Cut(line, ":"); ok {
			seen[strings.ToLower(strings.TrimSpace(key))]++
		}
		rest = tail
	}
	var out []string
	for _, name := range names {
		if seen[strings.ToLower(name)] > 1 {
			out = append(out, name)
		}
	}
	return out
}

// CleanFrontmatterValue is a frontmatter value as the spec catalogue reads
// it: a value that is only a template comment is empty, and a trailing
// comment is dropped.
func CleanFrontmatterValue(v string) string { return cleanValue(v) }

func cleanValue(v string) string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "#") {
		return "" // value is only a template comment
	}
	if i := strings.Index(v, " #"); i >= 0 {
		v = v[:i] // strip trailing template comment
	}
	return strings.TrimSpace(v)
}

// parseInlineList parses a flat inline list value ("a, b" or "[a, b]") into
// its trimmed, non-empty items. Used for both `depends_on` (refs keep their
// typed prefixes, e.g. milestone:/roadmap:, verbatim — resolution semantics
// live in SpecReadiness, not in parsing) and `components` (free-form tags).
func ParseInlineList(value string) []string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		value = value[1 : len(value)-1]
	}
	var refs []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			refs = append(refs, item)
		}
	}
	return refs
}

func FirstHeading(body string) string {
	for body != "" {
		line, rest, _ := strings.Cut(body, "\n")
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
		body = rest
	}
	return ""
}
