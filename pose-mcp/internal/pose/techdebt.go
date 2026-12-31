package pose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

type TechDebtItem struct {
	Dimensions     *ResidualDimensions `json:"dimensions,omitempty"`
	LegacyID       string              `json:"legacy_id,omitempty"`
	CandidateRefs  []string            `json:"candidate_refs,omitempty"`
	Limitation     string              `json:"limitation,omitempty"`
	ID             string              `json:"id"`
	Marker         string              `json:"marker"`
	File           string              `json:"file"`
	Line           int                 `json:"line"`
	Snippet        string              `json:"snippet"`
	Component      string              `json:"component"`
	Coverage       string              `json:"coverage"`
	CoverageRef    string              `json:"coverage_ref,omitempty"`
	Recommendation string              `json:"recommendation"`
	Link           string              `json:"link"`
}

type TechDebtSummary struct {
	MarkerNatures        map[string]int `json:"marker_natures,omitempty"`
	TotalMarkers         int            `json:"total_markers"`
	TODOs                int            `json:"todos"`
	FIXMEs               int            `json:"fixmes"`
	Hacks                int            `json:"hacks,omitempty"`
	Panics               int            `json:"panics"`
	Stubs                int            `json:"stubs"`
	CoveredCount         int            `json:"covered_count"`
	UncoveredCount       int            `json:"uncovered_count"`
	RecommendedFollowups int            `json:"recommended_followups"`
	RecommendedSpecs     int            `json:"recommended_specs"`
	RecommendedRoadmaps  int            `json:"recommended_roadmaps"`
}

type TechDebtReportState struct {
	SchemaVersion  int             `json:"schema_version"`
	EvaluatedAt    string          `json:"evaluated_at"`
	BaselineCommit string          `json:"baseline_commit"`
	Summary        TechDebtSummary `json:"summary"`
	Items          []TechDebtItem  `json:"items"`
	// Scope says what the scan covered (spec pose-source-coverage-integrity): the
	// files it read, the ones it could not read (Coverage.Losses) and the ones it
	// leaves out on purpose (Coverage.Exclusions). Zero markers with Complete false
	// does not mean the project has none, and with exclusions it means none in the
	// files that were scanned.
	ScannedFiles int            `json:"scanned_files"`
	Complete     bool           `json:"complete"`
	Coverage     SourceCoverage `json:"coverage"`
}

type debtCoverageDocument struct {
	Commitments map[string]bool
	Coverage    string
	Ref         string
	Text        string
}

var (
	// Comment markers are intentionally case-sensitive. Lowercase words such as
	// Portuguese "todo" and explanatory prose such as "test stub" are not debt
	// declarations; executable stub constructs remain case-insensitive below.
	debtCommentMarkerRE = regexp.MustCompile(`\b(TODO|FIXME|HACK|STUB)\b`)
	debtPanicRE         = regexp.MustCompile(`(?i)\bpanic\s*\(`)
	debtStubRE          = regexp.MustCompile(`(?i)\b(?:notimplementederror|notimplementedexception)\b|\b(?:unimplemented|todo)\s*!\s*\(`)
)

type debtLexState struct {
	blockEnd string
	quote    byte
	rust     bool
}

func rustLifetimeStart(line string, index int) bool {
	if index+1 >= len(line) || !(unicode.IsLetter(rune(line[index+1])) || line[index+1] == '_') {
		return false
	}
	end := index + 2
	for end < len(line) && (unicode.IsLetter(rune(line[end])) || unicode.IsDigit(rune(line[end])) || line[end] == '_') {
		end++
	}
	return end >= len(line) || line[end] != '\''
}

// split strips string literals while retaining comment text. The small lexical
// state prevents marker-shaped strings and multi-line comments from being
// mistaken for executable debt without depending on one project's language.
func (state *debtLexState) split(line string) (string, string) {
	var code, comments strings.Builder
	for i := 0; i < len(line); {
		if state.blockEnd != "" {
			end := strings.Index(line[i:], state.blockEnd)
			if end < 0 {
				comments.WriteString(line[i:])
				break
			}
			comments.WriteString(line[i : i+end])
			i += end + len(state.blockEnd)
			state.blockEnd = ""
			continue
		}
		if state.quote != 0 {
			quote := state.quote
			escaped := false
			for i < len(line) {
				current := line[i]
				i++
				if quote != '`' && current == '\\' && !escaped {
					escaped = true
					continue
				}
				if current == quote && !escaped {
					state.quote = 0
					break
				}
				escaped = false
			}
			continue
		}
		switch {
		case strings.HasPrefix(line[i:], "/*"):
			state.blockEnd = "*/"
			i += 2
		case strings.HasPrefix(line[i:], "<!--"):
			state.blockEnd = "-->"
			i += 4
		case strings.HasPrefix(line[i:], "//"):
			comments.WriteString(line[i+2:])
			return code.String(), comments.String()
		case line[i] == '#' && (i == 0 || unicode.IsSpace(rune(line[i-1]))):
			comments.WriteString(line[i+1:])
			return code.String(), comments.String()
		case strings.HasPrefix(line[i:], "--") && (i == 0 || unicode.IsSpace(rune(line[i-1]))):
			comments.WriteString(line[i+2:])
			return code.String(), comments.String()
		case line[i] == '\'' && state.rust && rustLifetimeStart(line, i):
			code.WriteByte(line[i])
			i++
		case line[i] == '\'' || line[i] == '"' || line[i] == '`':
			state.quote = line[i]
			i++
		default:
			code.WriteByte(line[i])
			i++
		}
	}
	return code.String(), comments.String()
}

func (state *debtLexState) markers(line string) []string {
	code, comments := state.split(line)
	var markers []string
	for _, match := range debtCommentMarkerRE.FindAllStringSubmatch(comments, -1) {
		markers = append(markers, match[1])
	}
	for range debtPanicRE.FindAllStringIndex(code, -1) {
		markers = append(markers, "PANIC")
	}
	for range debtStubRE.FindAllStringIndex(code, -1) {
		markers = append(markers, "STUB")
	}
	return markers
}

func TechDebtStatePath(root string) string {
	return InstancePath(root, "state/technical-debt.json")
}

func TechDebtReportPath(root string) string {
	return InstancePath(root, "assessments/technical-debt.md")
}

func activeAssessmentStatus(status string) bool {
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(status), "_", "-")) {
	case "done", "superseded", "abandoned":
		return false
	default:
		return true
	}
}

func (s debtReader) debtCoverageDocuments() []debtCoverageDocument {
	documents, _ := s.debtCoverageDocumentsRead(&residualCatalog{})
	return documents
}

// debtCoverageDocumentsRead is debtCoverageDocuments and the backlog documents it could
// not read. A marker is reported "uncovered" when no document names it; a document that
// could not be read may have named it, so the classification is only as complete as this
// read (spec pose-source-coverage-integrity).
func (s debtReader) debtCoverageDocumentsRead(catalog *residualCatalog) ([]debtCoverageDocument, []SourceLoss) {
	var documents []debtCoverageDocument
	var losses []SourceLoss
	lose := func(artifact, kind, detail string) {
		losses = append(losses, SourceLoss{Producer: "techdebt-reconciliation", Artifact: artifact, Kind: kind, Detail: detail})
	}
	if specs, err := s.listSpecs("", ""); err == nil {
		for _, item := range specs {
			if !activeAssessmentStatus(item.Status) {
				continue
			}
			spec, err := s.spec(item.Slug)
			if err == nil {
				documents = append(documents, debtCoverageDocument{
					Coverage: "covered_by_spec", Ref: "spec:" + item.Slug, Text: spec.Body, Commitments: debtCommitments(spec.Body, item.Status),
				})
			} else {
				lose("spec:"+item.Slug, LossReadError, err.Error())
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		lose(InstanceRel(s.root, "specs"), LossReadError, err.Error())
	}
	// Specs the listing cannot see at all (a file it could not read) are still backlog.
	for _, loss := range readFollowupDimensions(s.files, s.root, catalog).Coverage.Losses {
		lose(loss.Artifact, loss.Kind, loss.Detail)
	}
	if roadmaps, err := s.listRoadmaps(); err == nil {
		for _, item := range roadmaps {
			if !activeAssessmentStatus(item.Status) {
				continue
			}
			roadmap, err := s.roadmap(item.Slug)
			if err == nil {
				documents = append(documents, debtCoverageDocument{
					Coverage: "covered_by_roadmap", Ref: "roadmap:" + item.Slug, Text: roadmap.Body, Commitments: debtCommitments(roadmap.Body, item.Status),
				})
			} else {
				lose("roadmap:"+item.Slug, LossReadError, err.Error())
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		lose(InstanceRel(s.root, "roadmaps"), LossReadError, err.Error())
	}
	// Roadmaps the listing cannot see are still backlog: a link to nowhere or a file
	// that cannot be opened is listed by the directory and absent from ListRoadmaps.
	if entries, dirErr := os.ReadDir(InstancePath(s.root, "roadmaps")); dirErr == nil {
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".md") || strings.EqualFold(name, "README.md") {
				continue
			}
			full := filepath.Join(InstancePath(s.root, "roadmaps"), name)
			if _, statErr := os.Stat(full); statErr != nil {
				lose(InstanceRel(s.root, "roadmaps/")+name, LossReadError, statErr.Error())
			} else if f, openErr := os.Open(full); openErr != nil {
				lose(InstanceRel(s.root, "roadmaps/")+name, LossReadError, openErr.Error())
			} else {
				f.Close()
			}
		}
	} else if _, lerr := os.Lstat(InstancePath(s.root, "roadmaps")); !errors.Is(dirErr, os.ErrNotExist) || lerr == nil {
		lose(InstanceRel(s.root, "roadmaps"), LossReadError, dirErr.Error())
	}
	statePath := InstancePath(s.root, "state/project-state.md")
	if state, err := s.projectState(context.Background(), "Follow-ups"); err != nil {
		if _, lerr := os.Lstat(statePath); lerr == nil || !errors.Is(lerr, os.ErrNotExist) {
			// Present, or not provably absent (an unreadable parent says nothing).
			lose(InstanceRel(s.root, "state/project-state.md"), LossReadError, err.Error())
		}
	} else if err == nil {
		for _, section := range state.Sections {
			if section.Name == "Follow-ups" {
				documents = append(documents, debtCoverageDocument{
					Coverage: "covered_by_followup", Ref: "state:follow-ups", Text: section.Body, Commitments: debtCommitments(section.Body, "active"),
				})
			}
		}
	}
	sort.Slice(documents, func(i, j int) bool { return documents[i].Ref < documents[j].Ref })
	return documents, losses
}

// techDebtID is the v1 reference, retained only for historical lookup.
func techDebtID(relPath, marker, snippet string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(relPath)) + "\x00" +
		strings.ToLower(strings.TrimSpace(marker)) + "\x00" +
		strings.TrimSpace(snippet)))
	return "DEBT-" + hex.EncodeToString(sum[:4])
}

// scanAssessmentFileForDebt scans the bytes the file scan already read, line by line.
// It does not reopen the file and has no line limit: a bufio.Scanner stops at a
// token longer than its buffer and reports it only through Err, which the scan
// ignored, so a TODO after a 70 000-character line was lost without a word.
func scanAssessmentFileForDebt(file assessmentFile) []TechDebtItem {
	var result []TechDebtItem
	lex := debtLexState{rust: file.Ext == ".rs"}
	lineNumber := 0
	for _, line := range strings.Split(file.Content, "\n") {
		lineNumber++
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimSpace(line)
		for _, marker := range lex.markers(line) {
			result = append(result, TechDebtItem{
				ID: occurrenceID("DEBT", file.RelPath, marker, trimmed), LegacyID: techDebtID(file.RelPath, marker, trimmed), Marker: marker,
				File: file.RelPath, Line: lineNumber, Snippet: trimmed, Component: file.Component,
				Coverage: "uncovered", Recommendation: "create_followup",
				Link: fmt.Sprintf("file://%s#L%d", file.AbsPath, lineNumber),
			})
		}
	}
	counts := map[string]int{}
	for _, item := range result {
		counts[item.ID]++
	}
	seen := map[string]int{}
	for i := range result {
		item := &result[i]
		if counts[item.ID] > 1 {
			seen[item.ID]++
			item.ID += fmt.Sprintf("-%d", seen[item.ID])
			item.Limitation = "indistinguishable markers: snapshot only, reconcile manually"
		}
	}
	return result
}

// AnalyzeTechDebt scans project source once and reconciles markers with active POSE backlog evidence.
func (s DebtAnalysis) AnalyzeTechDebt() (*TechDebtReportState, error) {
	files, coverage, err := assessmentFilesRead(s.root, s.files, s.directories)
	if err != nil {
		return nil, err
	}
	items := []TechDebtItem{}
	scanned := 0
	for _, file := range files {
		if !isDebtSourceExt(file.Ext) || isIntegrationTestFile(file.RelPath) {
			continue
		}
		scanned++
		items = append(items, scanAssessmentFileForDebt(file)...)
	}
	coverage.Normalize()
	var catalog residualCatalog
	documents, documentLosses := s.coverage.debtCoverageDocumentsRead(&catalog)
	for _, loss := range documentLosses {
		coverage.Add(loss)
	}
	coverage.Normalize()
	componentCounts := make(map[string]int)
	componentFiles := make(map[string]map[string]bool)
	for _, item := range items {
		componentCounts[item.Component]++
		if componentFiles[item.Component] == nil {
			componentFiles[item.Component] = make(map[string]bool)
		}
		componentFiles[item.Component][item.File] = true
	}

	summary := TechDebtSummary{MarkerNatures: map[string]int{}}
	for index := range items {
		item := &items[index]
		summary.TotalMarkers++
		switch item.Marker {
		case "TODO":
			summary.TODOs++
		case "FIXME":
			summary.FIXMEs++
		case "HACK":
			summary.Hacks++
		case "PANIC":
			summary.Panics++
		case "STUB":
			summary.Stubs++
		}
		for _, document := range documents {
			if item.Limitation == "" && document.Commitments[item.ID] {
				if item.CoverageRef == "" {
					item.Coverage, item.CoverageRef, item.Recommendation = document.Coverage, document.Ref, "none"
				}
				continue
			}
			if mentionsDebt(document.Text, *item) {
				item.CandidateRefs = append(item.CandidateRefs, document.Ref)
			}
		}
		if len(item.CandidateRefs) > 0 && item.Coverage == "uncovered" && item.Limitation == "" {
			item.Limitation = "mention without active occurrence commitment"
		}
		d := unknownDimensions(item.ID)
		if item.CoverageRef != "" && item.Limitation == "" {
			d = catalog.describe(item.ID, "")
		}
		item.Dimensions = &d
		summary.MarkerNatures[d.Nature]++
		if item.Coverage != "uncovered" {
			summary.CoveredCount++
			continue
		}
		summary.UncoveredCount++
		switch {
		case componentCounts[item.Component] > 50 && len(componentFiles[item.Component]) > 5:
			item.Recommendation = "add_to_roadmap"
			summary.RecommendedRoadmaps++
		case componentCounts[item.Component] > 15:
			item.Recommendation = "create_spec"
			summary.RecommendedSpecs++
		default:
			item.Recommendation = "create_followup"
			summary.RecommendedFollowups++
		}
	}

	return &TechDebtReportState{
		SchemaVersion: 2, EvaluatedAt: engineEffects().Now().UTC().Format(time.RFC3339),
		BaselineCommit: resolveGitCommit(s.root), Summary: summary, Items: items,
		ScannedFiles: scanned, Complete: coverage.Complete(), Coverage: coverage,
	}, nil
}

// SaveTechDebtReport writes technical-debt.json and technical-debt.md in .pose/.
func (s DebtAnalysis) SaveTechDebtReport(report *TechDebtReportState) error {
	if err := refuseSealedAssessmentWrite(s.root); err != nil {
		return err
	}
	if report == nil {
		return fmt.Errorf("technical-debt report is required")
	}
	if err := os.MkdirAll(filepath.Dir(TechDebtStatePath(s.root)), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(InstancePath(s.root, "assessments"), 0o755); err != nil {
		return err
	}
	jsonData, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(TechDebtStatePath(s.root), append(jsonData, '\n'), 0o644); err != nil {
		return err
	}

	md := fmt.Sprintf(`# Technical Debt Assessment: %s

> **Gerado por**: POSE Technical Debt Engine (`+"`pose assess tech-debt`"+`)
> **Data de Avaliação**: %s
> **Baseline Commit**: %s

## 1. Resumo Executivo

- **Total de Marcadores**: %d
- **TODOs**: %d | **FIXMEs**: %d | **HACKs**: %d | **Panics**: %d | **Stubs**: %d
- **Cobertos por Backlog Ativo**: %d
- **Não Cobertos**: %d
- **Recomendações**: %d Follow-ups | %d Specs | %d Roadmaps
%s
## 2. Ocorrências

| ID | Marcador | Natureza | Componente | Arquivo e Linha | Cobertura | Evidência | Recomendação |
|---|---|---|---|---|---|---|---|
`, projectLabel(s.root, s.files), report.EvaluatedAt, report.BaselineCommit, report.Summary.TotalMarkers,
		report.Summary.TODOs, report.Summary.FIXMEs, report.Summary.Hacks, report.Summary.Panics,
		report.Summary.Stubs, report.Summary.CoveredCount, report.Summary.UncoveredCount,
		report.Summary.RecommendedFollowups, report.Summary.RecommendedSpecs, report.Summary.RecommendedRoadmaps,
		techDebtScopeMarkdown(report))
	limit := len(report.Items)
	if limit > 100 {
		limit = 100
	}
	for _, item := range report.Items[:limit] {
		fileLink := fmt.Sprintf("[%s:%d](%s)", filepath.Base(item.File), item.Line, item.Link)
		nature := "unknown"
		if item.Dimensions != nil {
			nature = item.Dimensions.Nature
		}
		md += fmt.Sprintf("| %s | `%s` | `%s` | `%s` | %s | `%s` | `%s` | `%s` |\n",
			item.ID, item.Marker, markdownCell(nature), markdownCell(item.Component), fileLink,
			item.Coverage, markdownCell(strings.TrimSpace(item.CoverageRef+" "+strings.Join(item.CandidateRefs, ", ")+" "+item.Limitation)), item.Recommendation)
	}
	if len(report.Items) > limit {
		md += fmt.Sprintf("\n> Exibindo %d de %d ocorrências; consulte `.pose/state/technical-debt.json` para o conjunto completo.\n", limit, len(report.Items))
	}
	md += "\n## 3. Política de Ação\n\n" +
		"- Registre dívida local não coberta como follow-up.\n" +
		"- Abra uma spec quando um componente concentrar dívida recorrente.\n" +
		"- Estenda o roadmap quando a dívida atravessar vários arquivos e exigir coordenação sistêmica.\n" +
		"- Não crie recomendação nova quando uma spec, roadmap ou follow-up ativo já cobrir a ocorrência.\n"
	return os.WriteFile(TechDebtReportPath(s.root), []byte(md), 0o644)
}

// techDebtScopeMarkdown says what the scan covered, so a report with no markers does not
// read as a project with none.
func techDebtScopeMarkdown(report *TechDebtReportState) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- **Escopo do scan**: %d arquivo(s) de código lidos", report.ScannedFiles)
	if report.Complete {
		b.WriteString("; nenhum arquivo ilegível\n")
	} else {
		fmt.Fprintf(&b, "; **INCOMPLETO** — %s. Zero marcadores não prova ausência de dívida nos arquivos não lidos.\n", report.Coverage.Describe(""))
	}
	for _, e := range report.Coverage.Exclusions {
		fmt.Fprintf(&b, "- **Excluídos (%s)**: %d arquivo(s) — %s\n", e.Pattern, e.Count, e.Reason)
	}
	return b.String()
}

type debtReader struct {
	listSpecs    func(string, string) ([]Spec, error)
	spec         func(string) (*Spec, error)
	root         string
	files        Files
	listRoadmaps func() ([]Roadmap, error)
	roadmap      func(string) (*Roadmap, error)
	projectState func(ctx context.Context, section string) (*ProjectState, error)
}

func debtReaderFor(s ProjectRead) debtReader {
	specs := Specs(s)
	roadmaps := Roadmaps(s.Root, s.FS)
	return debtReader{
		listSpecs:    specs.List,
		spec:         specs.Get,
		root:         s.Root,
		files:        FilesOrNative(s.FS),
		listRoadmaps: roadmaps.List,
		roadmap:      roadmaps.Get,
		projectState: StateFor(s.Root).ProjectState,
	}
}

// DebtAnalysis combines component discovery with the sources of debt coverage.
type DebtAnalysis struct {
	root        string
	files       Files
	directories func() []string
	coverage    debtReader
}

func Debt[S readInput](input S) DebtAnalysis {
	s := projectRead(input)
	return DebtAnalysis{root: s.Root, files: FilesOrNative(s.FS), directories: Assessments(s).FindComponentDirectories, coverage: debtReaderFor(s)}
}
