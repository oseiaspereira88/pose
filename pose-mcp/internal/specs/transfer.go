package specs

import "strings"

// ExplicitAfterRefs keeps the `after` entries that name an artifact kind. A
// bare entry there is a milestone of the same roadmap, never a spec, so it
// must not match a spec that happens to share its name.
func ExplicitAfterRefs(values []string) []string {
	var out []string
	for _, value := range values {
		if strings.Contains(value, ":") {
			out = append(out, value)
		}
	}
	return out
}

// RewriteTransferReferences applies the same edits in a preview and during recovery.
func RewriteTransferReferences(content string, refs []string, replacement string, roadmap bool) string {
	parts := strings.SplitN(content, "---", 3)
	if len(parts) < 3 {
		return content
	}
	front := strings.Split(parts[1], "\n")
	allowed := map[string]bool{"depends_on": true}
	if roadmap {
		allowed["consumes"] = true
	}
	activeKey, activeIndent := "", -1
	for i, line := range front {
		trimmed := strings.TrimSpace(line)
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if key, value, ok := strings.Cut(trimmed, ":"); ok && allowed[key] {
			activeKey, activeIndent = key, indent
			front[i] = replaceTransferRefsInValue(line, value, refs, replacement)
			continue
		}
		if activeKey != "" && trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			if indent <= activeIndent {
				activeKey = ""
			} else {
				front[i] = replaceTransferRefsInValue(line, trimmed, refs, replacement)
			}
		}
	}
	body := strings.Split(parts[2], "\n")
	inMilestone := false
	for i, line := range body {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## Milestone:") {
			inMilestone = true
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			inMilestone = false
			continue
		}
		if !roadmap || !inMilestone || !strings.HasPrefix(trimmed, "- ") {
			continue
		}
		key, value, ok := strings.Cut(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")), ":")
		if ok && (strings.TrimSpace(key) == "specs" || strings.TrimSpace(key) == "consumes") {
			body[i] = replaceTransferRefsInValue(line, value, refs, replacement)
		} else if ok && strings.TrimSpace(key) == "after" {
			body[i] = replaceTransferRefsInValue(line, value, ExplicitAfterRefs(refs), replacement)
		}
	}
	return parts[0] + "---" + strings.Join(front, "\n") + "---" + strings.Join(body, "\n")
}

func replaceTransferRefsInValue(line, value string, refs []string, replacement string) string {
	for _, ref := range refs {
		if ref != "" {
			line = strings.ReplaceAll(line, ref, replacement)
		}
	}
	return line
}
