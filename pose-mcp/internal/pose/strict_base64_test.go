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
// engine's only base64 decoder. The guard reads each production file's syntax
// tree (it does not type-check; L1):
//   - the encoding/base64 package, under any import name, may only name an
//     encoding passed to DecodeCanonicalBase64 or to base64.NewEncoder, an
//     encoding used to encode, or a type; a dot import is refused;
//   - a DecodeString or AppendDecode call whose receiver is not another
//     imported package is refused, except the helper's own decode inside the
//     DecodeCanonicalBase64 function of internal/pose/canonical_base64.go;
//   - the helper is package pose's: by its bare name only in internal/pose,
//     through an import of that package elsewhere.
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
	var stack []ast.Node
	// helperParam names the first parameter of the top-level, receiverless
	// DecodeCanonicalBase64 function that encloses the current node, or "".
	helperParam := func() string {
		for i := len(stack) - 1; i >= 0; i-- {
			if fn, ok := stack[i].(*ast.FuncDecl); ok {
				if fn.Name.Name != "DecodeCanonicalBase64" || fn.Recv != nil || len(fn.Type.Params.List) == 0 || len(fn.Type.Params.List[0].Names) == 0 {
					return ""
				}
				return fn.Type.Params.List[0].Names[0].Name
			}
		}
		return ""
	}
	helperDecodes := 0
	// isStrictReceiver reports the helper's one decode form: param.Strict(),
	// on the helper's own first parameter (review round 5, N10).
	isStrictReceiver := func(x ast.Expr, param string) bool {
		call, ok := unparen(x).(*ast.CallExpr)
		if !ok || len(call.Args) != 0 || param == "" {
			return false
		}
		sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Strict" {
			return false
		}
		id, ok := unparen(sel.X).(*ast.Ident)
		return ok && id.Name == param
	}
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
			// conversion to its Encoding type, review round 5, N11).
			if sel, ok := unparen(call.Fun).(*ast.SelectorExpr); ok && sel.Sel.Name == "Decode" && alias != "" && alias != "_" && mentionsIdent(sel.X, alias) {
				found = append(found, fset.Position(call.Pos()).String()+": Decode outside DecodeCanonicalBase64")
			}
			if sel, ok := unparen(call.Fun).(*ast.SelectorExpr); ok && decodeMethods[sel.Sel.Name] {
				id, isIdent := sel.X.(*ast.Ident)
				otherPackage := isIdent && id.Obj == nil && imports[id.Name] != "" && imports[id.Name] != "encoding/base64"
				// Only one decode, enc.Strict().DecodeString, inside the helper
				// (review round 4, N7).
				ownDecode := !otherPackage && rel == canonicalHelperFile && sel.Sel.Name == "DecodeString" && isStrictReceiver(sel.X, helperParam()) && helperDecodes == 0
				if ownDecode {
					helperDecodes++
				}
				if !otherPackage && !ownDecode {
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
		"plain":                             {"internal/x/a.go", `package x; import "encoding/base64"; func f(s string) { base64.StdEncoding.DecodeString(s) }`},
		"strict":                            {"internal/x/a.go", `package x; import "encoding/base64"; func f(s string) { base64.StdEncoding.Strict().DecodeString(s) }`},
		"alias":                             {"internal/x/a.go", `package x; import b64 "encoding/base64"; func f(s string) { b64.RawURLEncoding.DecodeString(s) }`},
		"multiline":                         {"internal/x/a.go", "package x\nimport \"encoding/base64\"\nfunc f(s string) {\n\tbase64.StdEncoding.\n\t\tDecodeString(s)\n}"},
		"decoder":                           {"internal/x/a.go", `package x; import ("encoding/base64"; "strings"); func f(s string) { base64.NewDecoder(base64.StdEncoding, strings.NewReader(s)) }`},
		"variable":                          {"internal/x/a.go", `package x; import "encoding/base64"; func f(s string) { enc := base64.StdEncoding; enc.DecodeString(s) }`},
		"parameter":                         {"internal/x/a.go", `package x; import "encoding/base64"; func f(enc *base64.Encoding, s string) { enc.DecodeString(s) }`},
		"decode":                            {"internal/x/a.go", `package x; import "encoding/base64"; func f(d, s []byte) { base64.URLEncoding.Decode(d, s) }`},
		"newencoding":                       {"internal/x/a.go", `package x; import "encoding/base64"; var e = base64.NewEncoding("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/")`},
		"dot import":                        {"internal/x/a.go", `package x; import . "encoding/base64"; func f(s string) { StdEncoding.DecodeString(s) }`},
		"impostor":                          {"internal/x/a.go", `package x; import ("encoding/base64"; other "example.com/other"); func f(s string) { other.DecodeCanonicalBase64(base64.StdEncoding, s) }`},
		"other package pose":                {"internal/y/a.go", `package pose; import "encoding/base64"; func f(s string) { DecodeCanonicalBase64(base64.StdEncoding, s) }`},
		"second decoder in the helper file": {canonicalHelperFile, `package pose; import "encoding/base64"; func other(enc *base64.Encoding, s string) { enc.Strict().DecodeString(s) }`},
		"second decode in the helper":       {canonicalHelperFile, `package pose; import "encoding/base64"; func DecodeCanonicalBase64(enc *base64.Encoding, s string) ([]byte, error) { enc.DecodeString(s); return enc.Strict().DecodeString(s) }`},
		"loose decode in the helper":        {canonicalHelperFile, `package pose; import "encoding/base64"; func DecodeCanonicalBase64(enc *base64.Encoding, s string) ([]byte, error) { return enc.DecodeString(s) }`},
		"method expression":                 {"internal/x/a.go", `package x; import "encoding/base64"; var g = (*base64.Encoding).DecodeString`},
		"decode method expression":          {"internal/x/a.go", `package x; import "encoding/base64"; var g = (*base64.Encoding).Decode`},
		"conversion":                        {"internal/x/a.go", `package x; import "encoding/base64"; func f(e any, d, s []byte) { (*base64.Encoding)(e.(*base64.Encoding)).Decode(d, s) }`},
		"other receiver in the helper":      {canonicalHelperFile, `package pose; import "encoding/base64"; func DecodeCanonicalBase64(enc *base64.Encoding, s string) ([]byte, error) { other := enc; return other.Strict().DecodeString(s) }`},
		"two strict decodes in the helper":  {canonicalHelperFile, `package pose; import "encoding/base64"; func DecodeCanonicalBase64(enc *base64.Encoding, s string) ([]byte, error) { enc.Strict().DecodeString(s); return enc.Strict().DecodeString(s) }`},
		"method helper":                     {canonicalHelperFile, `package pose; import "encoding/base64"; type t struct{}; func (t) DecodeCanonicalBase64(enc *base64.Encoding, s string) ([]byte, error) { return enc.Strict().DecodeString(s) }`},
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
		"the helper":     {canonicalHelperFile, `package pose; import "encoding/base64"; func DecodeCanonicalBase64(enc *base64.Encoding, s string) ([]byte, error) { return enc.Strict().DecodeString(s) }`},
	} {
		if found := checkBase64Source(t, c.rel, c.src); len(found) != 0 {
			t.Errorf("%s: an allowed use was reported: %v", name, found)
		}
	}
}
