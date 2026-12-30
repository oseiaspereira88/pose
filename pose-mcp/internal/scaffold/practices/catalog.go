// Package practices validates and renders the operating practices shipped
// with POSE. Both languages share the same IDs, state and engine reference.
package practices

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

type Copy struct{ Title, When, Action, Why string }
type Practice struct {
	ID, State, Engine string
	English           Copy `json:"en"`
	Portuguese        Copy `json:"pt-BR"`
}

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

func Parse(raw []byte, module fs.FS) ([]Practice, error) {
	var rows []Practice
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("empty practice catalog")
	}
	ids := map[string]bool{}
	for _, row := range rows {
		if !idPattern.MatchString(row.ID) || ids[row.ID] {
			return nil, fmt.Errorf("invalid or duplicate practice ID %q", row.ID)
		}
		ids[row.ID] = true
		for _, c := range []Copy{row.English, row.Portuguese} {
			for _, text := range []string{c.Title, c.When, c.Action, c.Why} {
				if strings.TrimSpace(text) == "" {
					return nil, fmt.Errorf("%s: incomplete translation", row.ID)
				}
			}
		}
		switch row.State {
		case "documented":
		case "diagnosed", "enforced":
			if !engineFunction(module, row.Engine) {
				return nil, fmt.Errorf("%s: missing engine function %q", row.ID, row.Engine)
			}
		default:
			return nil, fmt.Errorf("%s: unknown practice state", row.ID)
		}
	}
	return rows, nil
}

func engineFunction(module fs.FS, ref string) bool {
	file, name, ok := strings.Cut(ref, "#")
	if !ok || !fs.ValidPath(file) || !strings.HasPrefix(file, "internal/") || path.Ext(file) != ".go" || strings.HasSuffix(file, "_test.go") {
		return false
	}
	raw, err := fs.ReadFile(module, file)
	if err != nil {
		return false
	}
	tree, err := parser.ParseFile(token.NewFileSet(), file, raw, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	for _, decl := range tree.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == name && fn.Body != nil {
			return true
		}
	}
	return false
}

func Pages(rows []Practice) map[string]string {
	pages := map[string]string{}
	for _, pt := range []bool{false, true} {
		name, title, when, action, why := "operating-practices.md", "Operating practices", "When", "Action", "Why"
		if pt {
			name, title, when, action, why = "operating-practices.pt-BR.md", "Práticas de operação", "Quando", "Ação", "Motivo"
		}
		var b strings.Builder
		fmt.Fprintf(&b, "# %s\n\n<!-- Generated from operating-practices.json by go generate ./internal/scaffold -->\n", title)
		b.WriteString("\n**Doc type:** Reference · **Applies to:** POSE development branch\n")
		for _, row := range rows {
			c := row.English
			if pt {
				c = row.Portuguese
			}
			fmt.Fprintf(&b, "\n## %s\n\n`%s` · `%s`", c.Title, row.ID, row.State)
			if row.Engine != "" {
				fmt.Fprintf(&b, " · `%s`", row.Engine)
			}
			fmt.Fprintf(&b, "\n\n**%s**\n\n%s\n\n**%s**\n\n%s\n\n**%s**\n\n%s\n", when, c.When, action, c.Action, why, c.Why)
		}
		pages[name] = b.String()
	}
	return pages
}
