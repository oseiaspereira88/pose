package pose

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/printer"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Spec pose-signed-encodings-decode-strictly: DecodeCanonicalBase64 is the
// engine's only base64 decoder. The guard type-checks every production
// package of the module and refuses, outside the pinned helper file, any
// selection of a decoding method of encoding/base64's Encoding (Decode,
// DecodeString, AppendDecode), whether called, stored as a method value or
// named as a method expression, and any use of base64.NewDecoder. Types make
// the spelling irrelevant: import names, line breaks, variables, parameters,
// other files, conversions (review rounds 1 to 9). The helper file itself is
// pinned to its reviewed text (checkCanonicalHelperFile).
const canonicalHelperFile = "internal/pose/canonical_base64.go"

var base64DecodeMethods = map[string]bool{"Decode": true, "DecodeString": true, "AppendDecode": true}

// base64Encoding is *encoding/base64.Encoding, through the guard's importer.
func base64Encoding(imp types.Importer) types.Type {
	pkg, err := imp.Import("encoding/base64")
	if err != nil {
		return nil
	}
	obj := pkg.Scope().Lookup("Encoding")
	if obj == nil {
		return nil
	}
	return types.NewPointer(obj.Type())
}

// typedBase64Decodes type-checks one package and returns the positions of
// base64 decoding outside the helper file. A type error fails, so a package
// the guard cannot fully type is never passed unread.
func typedBase64Decodes(fset *token.FileSet, imp types.Importer, path string, files []*ast.File, helperFile string) ([]string, error) {
	info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}, Uses: map[*ast.Ident]types.Object{}}
	var typeErrs []string
	conf := types.Config{Importer: imp, Error: func(err error) { typeErrs = append(typeErrs, err.Error()) }}
	conf.Check(path, fset, files, info)
	if len(typeErrs) != 0 {
		return nil, fmt.Errorf("%s does not type-check: %v", path, typeErrs[0])
	}
	var found []string
	// The exemption compares the physical file, which a //line directive
	// cannot rename (review round 10).
	report := func(pos token.Pos, what string) {
		p := fset.PositionFor(pos, false)
		if helperFile != "" && p.Filename == helperFile {
			return
		}
		found = append(found, p.String()+": "+what)
	}
	encoding := base64Encoding(imp)
	for sel, s := range info.Selections {
		fn, ok := s.Obj().(*types.Func)
		if !ok || !base64DecodeMethods[fn.Name()] {
			continue
		}
		if fn.Pkg() != nil && fn.Pkg().Path() == "encoding/base64" {
			report(sel.Pos(), "base64 "+fn.Name())
			continue
		}
		// An interface method a *base64.Encoding implements is a decoder
		// reached through dispatch (review round 10).
		if iface, ok := s.Recv().Underlying().(*types.Interface); ok && encoding != nil && types.Implements(encoding, iface) {
			report(sel.Pos(), "interface "+fn.Name()+" that *base64.Encoding implements")
		}
	}
	for id, obj := range info.Uses {
		if fn, ok := obj.(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "encoding/base64" && fn.Name() == "NewDecoder" {
			report(id.Pos(), "base64.NewDecoder")
		}
	}
	sort.Strings(found)
	return found, nil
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
	helper := filepath.Join(root, filepath.FromSlash(canonicalHelperFile))
	var found []string
	packages := 0
	// Every operating system the engine ships for: files behind a build
	// constraint are production too (review round 10).
	for _, goos := range []string{"linux", "darwin", "windows"} {
		list := exec.Command("go", "list", "-e", "-json=ImportPath,Dir,GoFiles,Error", root+"/...")
		list.Env = append(os.Environ(), "GOOS="+goos, "GOARCH=amd64", "CGO_ENABLED=0")
		out, err := list.Output()
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		// The source importer reads build.Default: set it for this system and
		// restore it after.
		saved := build.Default
		build.Default.GOOS, build.Default.GOARCH, build.Default.CgoEnabled = goos, "amd64", false
		imp := importer.ForCompiler(fset, "source", nil)
		defer func() { build.Default = saved }()
		dec := json.NewDecoder(strings.NewReader(string(out)))
		for dec.More() {
			var p struct {
				ImportPath, Dir string
				GoFiles         []string
				Error           *struct{ Err string }
			}
			if err := dec.Decode(&p); err != nil {
				t.Fatal(err)
			}
			if p.Error != nil {
				t.Fatalf("%s: %s", p.ImportPath, p.Error.Err)
			}
			var files []*ast.File
			for _, name := range p.GoFiles {
				path := filepath.Join(p.Dir, name)
				file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
				if err != nil {
					t.Fatal(err)
				}
				if path == helper {
					if err := checkCanonicalHelperFile(fset, file); err != nil {
						found = append(found, canonicalHelperFile+": "+err.Error())
					}
					// The pin compared a copy of the comment-free tree; parse
					// again for type checking.
					if file, err = parser.ParseFile(fset, path, nil, 0); err != nil {
						t.Fatal(err)
					}
				}
				files = append(files, file)
			}
			got, err := typedBase64Decodes(fset, imp, p.ImportPath, files, helper)
			if err != nil {
				t.Fatalf("GOOS=%s: %v", goos, err)
			}
			for _, f := range got {
				found = append(found, goos+": "+f)
			}
			packages++
		}
	}
	if packages == 0 {
		t.Fatal("no production package was read")
	}
	if len(found) != 0 {
		t.Fatalf("base64 decoded outside DecodeCanonicalBase64: %v", found)
	}
}

// The guard itself, on packages built for it: every decoding form is
// reported whatever its spelling, and encoding is not (review rounds 1-9).
func TestCanonicalBase64GuardFindsEveryForm(t *testing.T) {
	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "source", nil)
	check := func(srcs ...string) []string {
		t.Helper()
		var files []*ast.File
		for i, src := range srcs {
			file, err := parser.ParseFile(fset, fmt.Sprintf("f%d.go", i), src, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, file)
		}
		found, err := typedBase64Decodes(fset, imp, "example.com/x", files, "")
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	for name, srcs := range map[string][]string{
		"plain":             {`package x; import "encoding/base64"; func f(s string) { base64.StdEncoding.DecodeString(s) }`},
		"strict":            {`package x; import "encoding/base64"; func f(s string) { base64.StdEncoding.Strict().DecodeString(s) }`},
		"two aliases":       {`package x; import (a "encoding/base64"; b "encoding/base64"); var _ = a.StdEncoding; func f(s string) { b.StdEncoding.DecodeString(s) }`},
		"dot import":        {`package x; import . "encoding/base64"; func f(s string) { StdEncoding.DecodeString(s) }`},
		"multiline":         {"package x\nimport \"encoding/base64\"\nfunc f(s string) {\n\tbase64.StdEncoding.\n\t\tDecodeString(s)\n}"},
		"variable":          {`package x; import "encoding/base64"; func f(s string) { enc := base64.StdEncoding; enc.DecodeString(s) }`},
		"parameter":         {`package x; import "encoding/base64"; func f(enc *base64.Encoding, d, s []byte) { enc.Decode(d, s) }`},
		"append decode":     {`package x; import "encoding/base64"; func f(enc *base64.Encoding, s []byte) { enc.AppendDecode(nil, s) }`},
		"other file":        {`package x; import "encoding/base64"; var enc *base64.Encoding = base64.StdEncoding`, `package x; func f(d, s []byte) { enc.Decode(d, s) }`},
		"conversion":        {`package x; import "encoding/base64"; func f(e any, d, s []byte) { (*base64.Encoding)(e.(*base64.Encoding)).Decode(d, s) }`},
		"method expression": {`package x; import "encoding/base64"; var g = (*base64.Encoding).DecodeString`},
		"method value":      {`package x; import "encoding/base64"; func f(s string) { g := base64.StdEncoding.DecodeString; g(s) }`},
		"decoder":           {`package x; import ("encoding/base64"; "strings"); func f(s string) { base64.NewDecoder(base64.StdEncoding, strings.NewReader(s)) }`},
		"embedded":          {`package x; import "encoding/base64"; type w struct{ *base64.Encoding }; func f(v w, s string) { v.DecodeString(s) }`},
		"interface":         {`package x; import "encoding/base64"; type dec interface{ DecodeString(string) ([]byte, error) }; func f(s string) { var d dec = base64.StdEncoding; d.DecodeString(s) }`},
	} {
		if len(check(srcs...)) == 0 {
			t.Errorf("%s: a decode was not reported", name)
		}
	}
	for name, srcs := range map[string][]string{
		"encode":          {`package x; import "encoding/base64"; func f(b []byte) string { return base64.StdEncoding.EncodeToString(b) }`},
		"stream encoder":  {`package x; import ("encoding/base64"; "io"); func f(w io.Writer) { base64.NewEncoder(base64.StdEncoding, w) }`},
		"hex":             {`package x; import "encoding/hex"; func f(s string) { hex.DecodeString(s) }`},
		"json decoder":    {`package x; import ("encoding/json"; "strings"); func f(v any) { json.NewDecoder(strings.NewReader("1")).Decode(v) }`},
		"own method":      {`package x; type t struct{}; func (t) DecodeString(string) {}; func f() { t{}.DecodeString("") }`},
		"other interface": {`package x; type dec interface{ DecodeString(int) error }; func f(d dec) { d.DecodeString(1) }`},
	} {
		if found := check(srcs...); len(found) != 0 {
			t.Errorf("%s: a non-decoding use was reported: %v", name, found)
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

// A //line directive renames the reported file but not the physical one:
// the helper exemption is not extended to another file through it (review
// round 10).
func TestCanonicalBase64GuardIgnoresLineDirectives(t *testing.T) {
	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "source", nil)
	src := "package x\n\nimport \"encoding/base64\"\n\n//line /helper.go:1\nfunc f(s string) { base64.StdEncoding.DecodeString(s) }\n"
	file, err := parser.ParseFile(fset, "/other.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	found, err := typedBase64Decodes(fset, imp, "example.com/x", []*ast.File{file}, "/helper.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) == 0 {
		t.Fatal("a decode renamed into the helper by a //line directive was exempted")
	}
}
