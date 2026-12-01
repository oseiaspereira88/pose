package pose

import (
	"encoding/base64"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Spec pose-signed-encodings-decode-strictly: DecodeCanonicalBase64 is the
// engine's only base64 decoder. The guard reads each production file's syntax
// tree (it does not type-check; L1):
//   - the encoding/base64 package, under any import name, may only name an
//     encoding passed to DecodeCanonicalBase64 or to base64.NewEncoder, an
//     encoding used to encode, or a type; a dot import is refused;
//   - a DecodeString or AppendDecode call whose receiver is not another
//     imported package is refused, and so is a Decode whose receiver names
//     the base64 package or is a variable or parameter declared with it;
//   - the helper is package pose's: by its bare name only in internal/pose,
//     through an import of that package elsewhere;
//   - the helper's own file is not scanned: it is pinned, imports included,
//     to the reviewed source (checkCanonicalHelperFile).
var base64Encodings = map[string]bool{"StdEncoding": true, "URLEncoding": true, "RawStdEncoding": true, "RawURLEncoding": true}
var base64EncodeMethods = map[string]bool{"EncodeToString": true, "Encode": true, "EncodedLen": true, "AppendEncode": true}
var base64AllowedNames = map[string]bool{"NewEncoder": true, "CorruptInputError": true, "StdPadding": true, "NoPadding": true}
var decodeMethods = map[string]bool{"DecodeString": true, "AppendDecode": true}

// mentionsIdent reports whether name appears as an identifier in x.
func mentionsIdent(x ast.Node, name string) bool {
	found := false
	ast.Inspect(x, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == name && id.Obj == nil {
			found = true
		}
		return !found
	})
	return found
}

const poseImportPath = "github.com/harne8/pose-mcp/internal/pose"
const canonicalHelperFile = "internal/pose/canonical_base64.go"

func unparen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

// nonCanonicalBase64Uses reports the base64 uses of one file; rel is its path
// from the module root, with forward slashes.
func nonCanonicalBase64Uses(fset *token.FileSet, file *ast.File, rel string) []string {
	imports := map[string]string{}
	alias := ""
	var found []string
	for _, imp := range file.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if path == "encoding/base64" {
			if name == "." {
				return append(found, fset.Position(imp.Pos()).String()+": dot import of encoding/base64")
			}
			alias = name
		}
		imports[name] = path
	}
	dir := rel[:strings.LastIndex(rel, "/")+1]
	isHelperCall := func(call *ast.CallExpr) bool {
		switch fun := unparen(call.Fun).(type) {
		case *ast.Ident:
			return dir == "internal/pose/" && fun.Name == "DecodeCanonicalBase64" && fun.Obj == nil
		case *ast.SelectorExpr:
			id, ok := fun.X.(*ast.Ident)
			return ok && id.Obj == nil && imports[id.Name] == poseImportPath && fun.Sel.Name == "DecodeCanonicalBase64"
		}
		return false
	}
	// Objects declared with a type that names the base64 package: a
	// parameter, a result or a variable. Bound by object, not by name.
	typed := map[*ast.Object]bool{}
	if alias != "" && alias != "_" {
		ast.Inspect(file, func(n ast.Node) bool {
			switch d := n.(type) {
			case *ast.Field:
				if d.Type != nil && mentionsIdent(d.Type, alias) {
					for _, name := range d.Names {
						if name.Obj != nil {
							typed[name.Obj] = true
						}
					}
				}
			case *ast.ValueSpec:
				if d.Type != nil && mentionsIdent(d.Type, alias) {
					for _, name := range d.Names {
						if name.Obj != nil {
							typed[name.Obj] = true
						}
					}
				}
			}
			return true
		})
	}
	encodingTyped := func(x ast.Expr) bool {
		id, ok := unparen(x).(*ast.Ident)
		return ok && id.Obj != nil && typed[id.Obj]
	}
	var stack []ast.Node
	parentOf := func(depth int) ast.Node {
		for i := len(stack) - 1; i >= 0; i-- {
			if _, ok := stack[i].(*ast.ParenExpr); ok {
				continue
			}
			if depth == 0 {
				return stack[i]
			}
			depth--
		}
		return nil
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		defer func() { stack = append(stack, n) }()
		if call, ok := n.(*ast.CallExpr); ok {
			// Decode on a receiver that names the base64 package (a
			// conversion to its Encoding type, review round 5, N11) or that is a
			// variable or parameter declared with it (review round 6).
			if sel, ok := unparen(call.Fun).(*ast.SelectorExpr); ok && sel.Sel.Name == "Decode" && alias != "" && alias != "_" && (mentionsIdent(sel.X, alias) || encodingTyped(sel.X)) {
				found = append(found, fset.Position(call.Pos()).String()+": Decode outside DecodeCanonicalBase64")
			}
			if sel, ok := unparen(call.Fun).(*ast.SelectorExpr); ok && decodeMethods[sel.Sel.Name] {
				id, isIdent := sel.X.(*ast.Ident)
				otherPackage := isIdent && id.Obj == nil && imports[id.Name] != "" && imports[id.Name] != "encoding/base64"
				if !otherPackage {
					found = append(found, fset.Position(call.Pos()).String()+": "+sel.Sel.Name+" outside DecodeCanonicalBase64")
				}
			}
			return true
		}
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || alias == "" || alias == "_" {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); !ok || id.Name != alias || id.Obj != nil {
			return true
		}
		bad := func() { found = append(found, fset.Position(sel.Pos()).String()+": "+alias+"."+sel.Sel.Name) }
		switch {
		case sel.Sel.Name == "Encoding":
			// The type, in a type position only: a method expression on it
			// ((*base64.Encoding).DecodeString) is a decoder (review round 4,
			// N8).
			for i := len(stack) - 1; i >= 0; i-- {
				switch stack[i].(type) {
				case *ast.ParenExpr, *ast.StarExpr:
					continue
				case *ast.SelectorExpr:
					bad()
				}
				break
			}
		case base64AllowedNames[sel.Sel.Name]:
		case base64Encodings[sel.Sel.Name]:
			switch p := parentOf(0).(type) {
			case *ast.CallExpr:
				newEncoder := false
				if fun, ok := unparen(p.Fun).(*ast.SelectorExpr); ok {
					if id, ok := fun.X.(*ast.Ident); ok && id.Name == alias && id.Obj == nil && fun.Sel.Name == "NewEncoder" {
						newEncoder = true
					}
				}
				if len(p.Args) == 0 || unparen(p.Args[0]) != sel || !(newEncoder || isHelperCall(p)) {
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

// canonicalHelperSource is the helper file as reviewed, printed without its
// comments: package clause, imports (paths and names) and DecodeCanonicalBase64.
// The guard does not reason about the helper's own decode; any change to the
// file, an import included, fails here until the guard is reviewed with it
// (review rounds 6 and 7).
const canonicalHelperSource = `package pose

import (
	"encoding/base64"
	"errors"
)

func DecodeCanonicalBase64(enc *base64.Encoding, s string) ([]byte, error) {
	b, err := enc.Strict().DecodeString(s)
	if err != nil {
		return nil, err
	}
	if enc.EncodeToString(b) != s {
		return nil, errors.New("base64: not the canonical spelling of its bytes")
	}
	return b, nil
}
`

// checkCanonicalHelperFile reports a helper file that is not the reviewed one,
// compared as the whole file printed without comments.
func checkCanonicalHelperFile(fset *token.FileSet, file *ast.File) error {
	file.Comments = nil
	file.Doc = nil
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			d.Doc = nil
		case *ast.GenDecl:
			d.Doc = nil
		}
	}
	var b strings.Builder
	if err := printer.Fprint(&b, fset, file); err != nil {
		return err
	}
	if b.String() != canonicalHelperSource {
		return fmt.Errorf("the helper file is not the reviewed one; review the guard with it")
	}
	return nil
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
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		if filepath.ToSlash(rel) == canonicalHelperFile {
			if err := checkCanonicalHelperFile(fset, file); err != nil {
				found = append(found, rel+": "+err.Error())
			}
			return nil
		}
		found = append(found, nonCanonicalBase64Uses(fset, file, filepath.ToSlash(rel))...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatalf("base64 decoded outside DecodeCanonicalBase64: %v", found)
	}
}

func checkBase64Source(t *testing.T, rel, src string) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	return nonCanonicalBase64Uses(fset, file, rel)
}

// The guard itself: every non-canonical form is reported, the allowed ones
// are not (review rounds 1-3).
func TestCanonicalBase64GuardFindsEveryForm(t *testing.T) {
	const poseImport = `posemodel "github.com/harne8/pose-mcp/internal/pose"`
	for name, c := range map[string]struct{ rel, src string }{
		"plain":                    {"internal/x/a.go", `package x; import "encoding/base64"; func f(s string) { base64.StdEncoding.DecodeString(s) }`},
		"strict":                   {"internal/x/a.go", `package x; import "encoding/base64"; func f(s string) { base64.StdEncoding.Strict().DecodeString(s) }`},
		"alias":                    {"internal/x/a.go", `package x; import b64 "encoding/base64"; func f(s string) { b64.RawURLEncoding.DecodeString(s) }`},
		"multiline":                {"internal/x/a.go", "package x\nimport \"encoding/base64\"\nfunc f(s string) {\n\tbase64.StdEncoding.\n\t\tDecodeString(s)\n}"},
		"decoder":                  {"internal/x/a.go", `package x; import ("encoding/base64"; "strings"); func f(s string) { base64.NewDecoder(base64.StdEncoding, strings.NewReader(s)) }`},
		"variable":                 {"internal/x/a.go", `package x; import "encoding/base64"; func f(s string) { enc := base64.StdEncoding; enc.DecodeString(s) }`},
		"parameter":                {"internal/x/a.go", `package x; import "encoding/base64"; func f(enc *base64.Encoding, s string) { enc.DecodeString(s) }`},
		"decode":                   {"internal/x/a.go", `package x; import "encoding/base64"; func f(d, s []byte) { base64.URLEncoding.Decode(d, s) }`},
		"newencoding":              {"internal/x/a.go", `package x; import "encoding/base64"; var e = base64.NewEncoding("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/")`},
		"dot import":               {"internal/x/a.go", `package x; import . "encoding/base64"; func f(s string) { StdEncoding.DecodeString(s) }`},
		"impostor":                 {"internal/x/a.go", `package x; import ("encoding/base64"; other "example.com/other"); func f(s string) { other.DecodeCanonicalBase64(base64.StdEncoding, s) }`},
		"other package pose":       {"internal/y/a.go", `package pose; import "encoding/base64"; func f(s string) { DecodeCanonicalBase64(base64.StdEncoding, s) }`},
		"parameter decode":         {"internal/x/a.go", `package x; import "encoding/base64"; func f(enc *base64.Encoding, d, s []byte) { enc.Decode(d, s) }`},
		"variable decode":          {"internal/x/a.go", `package x; import "encoding/base64"; var enc *base64.Encoding; func f(d, s []byte) { enc.Decode(d, s) }`},
		"parameter append decode":  {"internal/x/a.go", `package x; import "encoding/base64"; func f(enc *base64.Encoding, s []byte) { enc.AppendDecode(nil, s) }`},
		"method expression":        {"internal/x/a.go", `package x; import "encoding/base64"; var g = (*base64.Encoding).DecodeString`},
		"decode method expression": {"internal/x/a.go", `package x; import "encoding/base64"; var g = (*base64.Encoding).Decode`},
		"conversion":               {"internal/x/a.go", `package x; import "encoding/base64"; func f(e any, d, s []byte) { (*base64.Encoding)(e.(*base64.Encoding)).Decode(d, s) }`},
	} {
		if len(checkBase64Source(t, c.rel, c.src)) == 0 {
			t.Errorf("%s: a non-canonical use was not reported", name)
		}
	}
	for name, c := range map[string]struct{ rel, src string }{
		"qualified":      {"internal/cli/a.go", `package cli; import ("encoding/base64"; ` + poseImport + `); func f(s string) { posemodel.DecodeCanonicalBase64(base64.RawURLEncoding, s) }`},
		"parenthesized":  {"internal/cli/a.go", `package cli; import ("encoding/base64"; ` + poseImport + `); func f(s string) { posemodel.DecodeCanonicalBase64((base64.StdEncoding), s) }`},
		"bare in pose":   {"internal/pose/a.go", `package pose; import "encoding/base64"; func f(s string) { DecodeCanonicalBase64(base64.StdEncoding, s) }`},
		"encode":         {"internal/x/a.go", `package x; import "encoding/base64"; func f(b []byte) string { return base64.StdEncoding.EncodeToString(b) }`},
		"stream encoder": {"internal/x/a.go", `package x; import ("encoding/base64"; "io"); func f(w io.Writer) { base64.NewEncoder(base64.StdEncoding, w) }`},
		"hex":            {"internal/x/a.go", `package x; import "encoding/hex"; func f(s string) { hex.DecodeString(s) }`},
	} {
		if found := checkBase64Source(t, c.rel, c.src); len(found) != 0 {
			t.Errorf("%s: an allowed use was reported: %v", name, found)
		}
	}
}

// The helper file is pinned to the reviewed function: a shadowed receiver, a
// direct Decode, a second decode or a second declaration fails (review round
// 6); the file as written passes.
func TestCanonicalHelperFileIsPinned(t *testing.T) {
	check := func(src string) error {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, canonicalHelperFile, src, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		return checkCanonicalHelperFile(fset, file)
	}
	raw, err := os.ReadFile("canonical_base64.go")
	if err != nil {
		t.Fatal(err)
	}
	if err := check(string(raw)); err != nil {
		t.Fatalf("the reviewed helper file was refused: %v", err)
	}
	header := "package pose\n\nimport (\n\t\"encoding/base64\"\n\t\"errors\"\n)\n\n"
	reviewed := canonicalHelperSource[strings.Index(canonicalHelperSource, "func "):]
	for name, body := range map[string]string{
		"shadowed receiver": "func DecodeCanonicalBase64(enc *base64.Encoding, s string) ([]byte, error) {\n\t{\n\t\tenc := base64.StdEncoding\n\t\t_, _ = enc.Strict().DecodeString(s)\n\t}\n\tb, err := enc.Strict().DecodeString(s)\n\t_ = errors.New\n\treturn b, err\n}",
		"direct decode":     "func DecodeCanonicalBase64(enc *base64.Encoding, s string) ([]byte, error) {\n\tb := make([]byte, 64)\n\tn, err := enc.Decode(b, []byte(s))\n\t_ = errors.New\n\treturn b[:n], err\n}",
		"second function":   reviewed + "\nfunc other(enc *base64.Encoding, s string) ([]byte, error) { return enc.DecodeString(s) }",
		"extra variable":    reviewed + "\nvar loose = base64.StdEncoding",
	} {
		if check(header+body) == nil {
			t.Errorf("%s: a changed helper file was accepted", name)
		}
	}
	// An import-only change (review round 7).
	for name, imports := range map[string]string{
		"blank import":   "import (\n\t\"encoding/base64\"\n\t\"errors\"\n\t_ \"unsafe\"\n)\n\n",
		"renamed import": "import (\n\tb64 \"encoding/base64\"\n\t\"errors\"\n)\n\nvar _ = b64.StdEncoding\n\n",
	} {
		if check("package pose\n\n"+imports+reviewed) == nil {
			t.Errorf("%s: a changed helper file was accepted", name)
		}
	}
}

// The helper refuses every respelling of the same bytes, for the encodings
// the engine reads: nonzero padding bits (payloads and signatures whose
// length leaves them), a CR or LF anywhere, and changed padding (review round
// 7, N16).
func TestDecodeCanonicalBase64RefusesRespellings(t *testing.T) {
	for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.StdEncoding} {
		for n := 1; n <= 5; n++ {
			raw := []byte("payload!"[:n])
			canonical := enc.EncodeToString(raw)
			if got, err := DecodeCanonicalBase64(enc, canonical); err != nil || string(got) != string(raw) {
				t.Fatalf("%q: the canonical spelling was refused: %v", canonical, err)
			}
			respellings := []string{canonical[:1] + "\n" + canonical[1:], canonical + "\r\n"}
			if n%3 != 0 {
				// The last data character carries padding bits: set one.
				data := strings.TrimRight(canonical, "=")
				alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
				if enc == base64.RawURLEncoding {
					alphabet = base64URLAlphabet
				}
				last := strings.IndexByte(alphabet, data[len(data)-1])
				respellings = append(respellings, data[:len(data)-1]+string(alphabet[last|1])+canonical[len(data):])
				if enc == base64.StdEncoding {
					respellings = append(respellings, data)
				}
			}
			for _, s := range respellings {
				if _, err := DecodeCanonicalBase64(enc, s); err == nil {
					t.Errorf("%q (canonical %q): a respelling was accepted", s, canonical)
				}
			}
		}
	}
}
