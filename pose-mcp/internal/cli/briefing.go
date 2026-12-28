package cli

import (
	"errors"
	pose "github.com/harne8/pose-mcp/internal/pose"
	"io/fs"
	"strings"
)

func briefingQuestions(locale cliLocale) string {
	return cliText(locale, `
## What problem affects whom?

## What evidence and assumptions do we have?

## What are the options and trade-offs?

## How will we know it worked?

## Who decided and what happened?
`, `
## Qual é o problema e quem ele afeta?

## Quais são as evidências e as hipóteses?

## Quais são as opções e suas vantagens e desvantagens?

## Como saberemos se funcionou?

## Quem decidiu e qual foi o resultado?
`)
}

// A declared decision maker is attribution only. It cannot approve a
// governed change. Every promoted identity must point back to its source.
func briefingLinks(root string, briefings []map[string]string, issue func(string, string)) int {
	expected := map[string]string{}
	seen := map[string]bool{}
	failures := 0
	reject := func(reason string) { failures++; issue("briefing", reason) }
	for _, fm := range briefings {
		slug := fm["slug"]
		if pose.ValidateSlug(slug) != nil || seen[slug] {
			reject("missing or ambiguous briefing identity")
			continue
		}
		seen[slug] = true
		if fm["promoted_to"] == "" {
			continue
		}
		who := fm["decided_by"]
		if !strings.HasPrefix(who, "@") || pose.ValidateSlug(strings.TrimPrefix(who, "@")) != nil {
			reject("promotion requires a decision maker")
		}
		for _, entry := range strings.Split(fm["promoted_to"], ",") {
			ref := strings.TrimSpace(entry)
			kind, id, ok := strings.Cut(ref, ":")
			if !ok || !oneOf(kind, "spec", "roadmap", "adr") || pose.ValidateSlug(id) != nil || expected[ref] != "" {
				reject("invalid or duplicate promotion target")
				continue
			}
			expected[ref] = "knowledge:" + slug
		}
	}
	for _, family := range []string{"specs", "roadmaps", "adr"} {
		dir, err := pose.OpenInstanceDir(root, pose.InstanceRel(root, family), false)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			reject("cannot inspect promotion targets")
			continue
		}
		entries, err := fs.ReadDir(dir.FS(), ".")
		if err != nil {
			reject("cannot list promotion targets")
		}
		for _, entry := range entries {
			name := entry.Name()
			parent := dir
			if family == "specs" && entry.IsDir() {
				child, err := pose.OpenInstanceDir(root, pose.InstanceRel(root, family+"/"+name), false)
				if err != nil {
					reject("cannot inspect spec directory")
					continue
				}
				parent = child
				name = "spec.md"
			} else if entry.IsDir() || !strings.HasSuffix(name, ".md") {
				continue
			}
			raw, _, exists, err := pose.ReadRegularIn(parent, name, 4<<20)
			if parent != dir {
				parent.Close()
			}
			if err != nil {
				reject("cannot inspect promotion target")
				continue
			}
			if !exists {
				continue
			}
			fm, err := parseFlatFrontmatter(raw)
			if err != nil || fm["origin_briefing"] == "" {
				continue
			}
			ref := strings.TrimSuffix(family, "s") + ":" + fm["slug"]
			if family == "adr" {
				ref = "adr:" + name
			}
			if expected[ref] != fm["origin_briefing"] {
				reject("briefing origin lacks reciprocal promotion")
				continue
			}
			delete(expected, ref)
		}
		dir.Close()
	}
	if len(expected) > 0 {
		reject("promotion lacks a reciprocal target")
	}
	return failures
}
