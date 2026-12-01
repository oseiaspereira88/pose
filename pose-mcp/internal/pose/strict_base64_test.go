package pose

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Spec pose-signed-encodings-decode-strictly: DecodeCanonicalBase64 is the
// engine's only base64 decoder. Outside its file, the encoding/base64 package,
// under any import name, may only name an encoding passed to
// DecodeCanonicalBase64 or used to encode; any other use (a decode method, a
// decoder, an encoding kept in a variable) is reported, whatever the line
// breaks.
var base64Encodings = map[string]bool{"StdEncoding": true, "URLEncoding": true, "RawStdEncoding": true, "RawURLEncoding": true}
var base64EncodeMethods = map[string]bool{"EncodeToString": true, "Encode": true, "EncodedLen": true, "AppendEncode": true}
var base64AllowedNames = map[string]bool{"NewEncoder": true, "CorruptInputError": true, "StdPadding": true, "NoPadding": true}

func nonCanonicalBase64Uses(fset *token.FileSet, file *ast.File) []string {
	alias := ""
	for _, imp := range file.Imports {
		if path, _ := strconv.Unquote(imp.Path.Value); path == "encoding/base64" {
			alias = "base64"
			if imp.Name != nil {
				alias = imp.Name.Name
			}
		}
	}
	if alias == "" || alias == "_" {
		return nil
	}
	var found []string
	var stack []ast.Node
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		defer func() { stack = append(stack, n) }()
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); !ok || id.Name != alias || id.Obj != nil {
			return true
		}
		bad := func() { found = append(found, fset.Position(sel.Pos()).String()+": "+alias+"."+sel.Sel.Name) }
		switch {
		case base64AllowedNames[sel.Sel.Name]:
		case base64Encodings[sel.Sel.Name]:
			var parent ast.Node
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			switch p := parent.(type) {
			case *ast.CallExpr:
				name := ""
				switch fun := p.Fun.(type) {
				case *ast.Ident:
					name = fun.Name
				case *ast.SelectorExpr:
					name = fun.Sel.Name
				}
				if name != "DecodeCanonicalBase64" || len(p.Args) == 0 || p.Args[0] != sel {
					bad()
				}
			case *ast.SelectorExpr:
				if !base64EncodeMethods[p.Sel.Name] {
					bad()
				}
			default:
				bad()
			}
		default:
			bad()
		}
		return true
	})
	return found
}

func TestEngineDecodesBase64Canonically(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == "testdata" || name == "vendor" || name == "node_modules" || (strings.HasPrefix(name, ".") && path != root) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || filepath.Base(path) == "canonical_base64.go" {
			return nil
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		found = append(found, nonCanonicalBase64Uses(fset, file)...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatalf("base64 used outside DecodeCanonicalBase64 and encoding: %v", found)
	}
}

// The guard itself: every non-canonical form is reported, the allowed ones
// are not (review round 1).
func TestCanonicalBase64GuardFindsEveryForm(t *testing.T) {
	check := func(src string) []string {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "x.go", src, 0)
		if err != nil {
			t.Fatal(err)
		}
		return nonCanonicalBase64Uses(fset, file)
	}
	for name, body := range map[string]string{
		"plain":       `import "encoding/base64"; func f(s string) { base64.StdEncoding.DecodeString(s) }`,
		"strict":      `import "encoding/base64"; func f(s string) { base64.StdEncoding.Strict().DecodeString(s) }`,
		"alias":       `import b64 "encoding/base64"; func f(s string) { b64.RawURLEncoding.DecodeString(s) }`,
		"multiline":   "import \"encoding/base64\"\nfunc f(s string) {\n\tbase64.StdEncoding.\n\t\tDecodeString(s)\n}",
		"decoder":     `import ("encoding/base64"; "strings"); func f(s string) { base64.NewDecoder(base64.StdEncoding, strings.NewReader(s)) }`,
		"variable":    `import "encoding/base64"; func f(s string) { enc := base64.StdEncoding; enc.DecodeString(s) }`,
		"decode":      `import "encoding/base64"; func f(d, s []byte) { base64.URLEncoding.Decode(d, s) }`,
		"newencoding": `import "encoding/base64"; var e = base64.NewEncoding("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/")`,
	} {
		if len(check("package x\n"+body)) == 0 {
			t.Errorf("%s: a non-canonical use was not reported", name)
		}
	}
	for name, body := range map[string]string{
		"canonical":      `import "encoding/base64"; func f(s string) { DecodeCanonicalBase64(base64.StdEncoding, s) }`,
		"qualified":      `import "encoding/base64"; func f(s string) { posemodel.DecodeCanonicalBase64(base64.RawURLEncoding, s) }`,
		"encode":         `import "encoding/base64"; func f(b []byte) string { return base64.StdEncoding.EncodeToString(b) }`,
		"shadowed local": `import "encoding/base64"; func f(base64 interface{ DecodeString(string) }) { base64.DecodeString("") }`,
	} {
		if found := check("package x\n" + body); len(found) != 0 {
			t.Errorf("%s: an allowed use was reported: %v", name, found)
		}
	}
}
