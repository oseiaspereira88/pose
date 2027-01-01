package pose

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestStorageProducerContracts(t *testing.T) {
	for class, group := range map[string][]ResultProducer{
		"diagnostic": {DiscoveryResult, IntegrationResult, DebtResult, ReportMarkdown, PortfolioResult, BackfillResult, StatsResult, GateExport},
		"proof":      {CapabilityInit, CapabilityEdit, ReviewRecord, FeedbackReport},
		"history":    {DocsReviewHistory, CapabilityHistoryEntry, ReportHistory, HarnessEvidence, SemanticFeedback, RecurrenceIntervention},
		"ephemeral":  {draftContext},
	} {
		for _, producer := range group {
			t.Run(string(producer), func(t *testing.T) {
				root := t.TempDir()
				target := filepath.Join(root, "no-extension")
				raw := []byte(`{"test":"á"}`)
				want, wantClass := raw, class
				if class == "history" {
					want = append(bytes.Clone(raw), '\n')
					wantClass = "proof"
				}
				out, err := producer.Produce(root, target, raw)
				if err != nil || out.Class != wantClass || out.Owner != string(producer) || out.Recovery == "" || !out.Complete || out.Size != int64(len(want)) || out.Digest != sha256Prefixed(want) {
					t.Fatal(out, err)
				}
				if class == "history" {
					if bad, err := producer.Produce(root, target, []byte("{}\n{}")); err == nil || bad.Complete {
						t.Fatal("multi-record append", bad)
					}
					if err := producer.Write(root, target, raw); err != nil {
						t.Fatal(err)
					}
					want = bytes.Repeat(want, 2)
				}
				if producer == CapabilityInit || producer == ReviewRecord || producer == draftContext {
					if bad, err := producer.Produce(root, target, []byte("replaced")); err == nil || bad.Complete {
						t.Fatal(bad)
					}
				}
				got, err := os.ReadFile(target)
				if err != nil || !bytes.Equal(got, want) {
					t.Fatal(string(got), err)
				}
				if files, err := os.ReadDir(root); err != nil || len(files) != 1 {
					t.Fatal("unexpected residue or sidecar", files, err)
				}
				if bad, err := producer.Produce(root, root, raw); err == nil || bad.Complete || bad.Owner == "" || bad.Recovery == "" {
					t.Fatal("lost recovery information", bad, err)
				}
			})
		}
	}
	if _, err := ResultProducer("future").Produce(t.TempDir(), "x", nil); err == nil {
		t.Fatal("unknown producer")
	}
}

func TestStorageProducerConfinement(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	original := filepath.Join(outside, "file")
	if err := os.WriteFile(original, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(original, filepath.Join(root, "leaf")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(original, filepath.Join(root, "other")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../escape", "link/file", "leaf", "link/nested/file"} {
		if err := GateExport.Write(root, filepath.Join(root, name), []byte("export")); err == nil {
			t.Fatal(name)
		}
	}
	for _, name := range []string{"link/file", "other", "leaf"} {
		if err := ReportHistory.Write(root, filepath.Join(root, name), []byte("{}")); err == nil {
			t.Fatal(name)
		}
	}
	if raw, err := os.ReadFile(original); err != nil || string(raw) != "original" {
		t.Fatal(err, string(raw))
	}
	if _, err := os.Stat(filepath.Join(outside, "nested")); !os.IsNotExist(err) {
		t.Fatal("created outside project")
	}
	data := []byte("payload")
	out := ValidationOutput(data, false)
	if err := out.ExportDiagnostic(root, filepath.Join(root, "leaf"), data); err == nil || out.Complete {
		t.Fatal(out)
	}
	if err := out.ExportDiagnostic(root, filepath.Join(root, "safe"), data); err != nil || !out.Complete {
		t.Fatal(err, out)
	}
}

func TestStorageProducerLive(t *testing.T) {
	root := t.TempDir()
	start := func() *delegationLive {
		return startDelegationLive(root, "att-live", DelegationEventsClaudeStreamJSON, nil, "", "", 0)
	}
	w := start()
	if w == nil || w.output().Complete || w.output().Class != "ephemeral" || w.output().Recovery == "" {
		t.Fatal("missing live descriptor")
	}
	if second := start(); second != nil {
		second.Close()
		t.Fatal("clobbered live feed")
	}
	w.Write([]byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"echo hello"}}]}}` + "\n"))
	w.Close()
	info, err := os.Stat(delegationLivePath(root, "att-live"))
	if err != nil || !w.output().Complete || w.output().Size == 0 || info.Size() != w.output().Size || info.Mode().Perm()&0077 != 0 {
		t.Fatal(w.output(), err)
	}
}

// Detect unclassified writes even in new command or MCP files. Match
// logical destinations and producer APIs, independent of the layout.
// Low-level I/O adapters have no knowledge of a logical destination.
func rawResultWrites(t *testing.T, path string, src []byte) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		var producer bool
		var writes []string
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.BasicLit:
				if n.Kind == token.STRING {
					value, _ := strconv.Unquote(n.Value)
					for _, family := range []string{"results", "reports", "assessments", "investigations", "review-runs", "review-conclusions", "review-bundles"} {
						if strings.Contains("/"+value+"/", "/"+family+"/") {
							producer = true
						}
					}
				}
			case *ast.Ident:
				for _, part := range []string{"ResultPath", "ResultsPath", "ReportPath", "AssessmentPath", "HistoryPath", "FindingsPath", "AssessmentDir", "AssessmentsDir", "TranscriptPath", "VerdictPath", "EvidencePath", "ReviewRecordPath", "PublishProof", "ProducerOutput"} {
					if strings.Contains(n.Name, part) {
						producer = true
					}
				}
			case *ast.CallExpr:
				var name string
				switch c := n.Fun.(type) {
				case *ast.SelectorExpr:
					name = c.Sel.Name
				case *ast.Ident:
					name = c.Name
				}
				switch name {
				case "WriteFile", "Create", "CreateTemp", "WriteFileAtomic", "writeAtomic", "writeAtomicIn", "Publish", "PublishFile", "PublishIn", "PublishInExpecting", "appendEvent", "writeFileExclusive":
					writes = append(writes, name)
				case "OpenFile":
					text := string(src[n.Pos()-1 : n.End()-1])
					if !strings.Contains(text, "O_RDONLY") {
						writes = append(writes, name)
					}
				}
			}
			return true
		})
		if producer {
			for _, name := range writes {
				found = append(found, path+":"+fn.Name.Name+":"+name)
			}
		}
	}
	return found
}

func TestStorageProducerWriters(t *testing.T) {
	// Exact streaming sinks. Their size is only known after the stream.
	known := map[string]bool{
		"internal/cli/delegate_wait.go:detachDelegateRun:OpenFile":      true,
		"internal/cli/publish.go:publishValidationRecord:OpenFile":      true,
		"internal/cli/result_scratch.go:newResultScratch:CreateTemp":    true,
		"internal/cli/validate_carry.go:keepCarryEntry:PublishIn":       true,
		"internal/pose/delegation_live.go:startDelegationLive:OpenFile": true,
		// These read assessments and publish curated PROJECT-STATE, not a result.
		"internal/cli/assess.go:updateProjectStateArchitecture:PublishFile": true,
		"internal/cli/state_refresh.go:runRefresh:PublishFile":              true,
	}
	for _, fixture := range []string{
		`func write(root string){os.WriteFile(InstancePath(root,"results/new"),nil,0600)}`,
		`func export(root string){p:=ReportPath(root);writeAtomic(p,nil,0644)}`,
		`func feedback(){os.OpenFile("investigations/new/findings.md",os.O_WRONLY,0600)}`,
	} {
		if len(rawResultWrites(t, "future.go", []byte("package future\n"+fixture))) != 1 {
			t.Fatal(fixture)
		}
	}
	root := "../.."
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "dist", "testdata", "vendor", ".git":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		for _, sink := range rawResultWrites(t, filepath.ToSlash(rel), raw) {
			if !known[sink] {
				t.Errorf("unclassified result writer %s", sink)
			}
			delete(known, sink)
		}
		return nil
	})
	if err != nil || len(known) > 0 {
		t.Fatal(err, known)
	}
}
