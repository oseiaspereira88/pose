package pose

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// GitIgnoredPaths returns the set of paths (relative to root, slash-
// separated, directories carrying a trailing slash) git considers ignored —
// computed up front, one `git ls-files` per repository, not looked up per
// path, so a discovery walker can skip an entire ignored subtree with one
// map lookup per directory instead of one git process per directory. `git
// ls-files --directory` reports an ignored directory itself and does not
// recurse into it, so a deeply-nested ignore rule (`foo/bar/` ignored while
// `foo/` is not) still resolves to exactly the directory that is actually
// ignored, not just top-level entries.
//
// Discovered live: a target repository's own entirely-gitignored tree (a
// vendored or locally-checked-out project the repository deliberately
// excludes from version control) was walked and discovered as real
// governed modules anyway, because none of the three discovery walkers in
// this codebase knew about .gitignore at all (spec
// pose-discovery-gitignore-and-root-alias-fix).
//
// `git ls-files` never descends into a submodule, so each initialised
// submodule is asked separately and its answers are prefixed with its path.
// Without that, a path a submodule's own .gitignore excludes reached every
// walker as tracked content: a pytest cache inside a vendored submodule
// entered repo-map.json on one machine and not in a clean clone (spec
// pose-discovery-gitignore-inside-submodules).
//
// Returns an empty (non-nil) set — never an error — when git is
// unavailable or root is not a repository: discovery degrades to "nothing
// is ignored," the behavior every caller already had before this existed.
func GitIgnoredPathsIn(files Files, root string) map[string]bool {
	ignored := map[string]bool{}
	collectGitIgnoredPaths(files, root, "", ignored)
	if preview := FilesOrNative(files).Preview(); preview != nil {
		projectGitIgnored(preview, root, ignored)
	}
	return ignored
}

// GitIgnoredPaths reads and writes the filesystem directly; GitIgnoredPathsIn takes the
// operation's files.
func GitIgnoredPaths(root string) map[string]bool {
	return GitIgnoredPathsIn(NativeFiles(), root)
}

func collectGitIgnoredPaths(files Files, dir, prefix string, ignored map[string]bool) {
	walkGitIgnoredPaths(files, dir, prefix, ignored, map[string]bool{})
}

func walkGitIgnoredPaths(files Files, dir, prefix string, ignored, visited map[string]bool) {
	// Each repository once, whatever git answers: nothing below can make this walk
	// go round a directory it has been in.
	identity := physicalIdentity(dir)
	if visited[identity] {
		return
	}
	visited[identity] = true
	// -z: line output C-quotes a non-ASCII name and trimming a line strips a
	// leading space that is part of the name; either way the path never
	// matched the directory a walker visits.
	out, err := engineEffects().Output(RawHistoryGit(dir, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z"))
	if err != nil {
		if p := FilesOrNative(files).Preview(); p != nil && hasGitMetadata(dir) {
			p.Incomplete("source ignore discovery " + dir + ": " + err.Error())
		}
		return
	}
	for _, entry := range strings.Split(string(out), "\x00") {
		if entry != "" {
			normalized := prefix + filepath.ToSlash(entry)
			ignored[normalized] = true
			if strings.HasSuffix(normalized, "/") {
				ignored[strings.TrimSuffix(normalized, "/")] = true
			} else {
				ignored[normalized+"/"] = true
			}
		}
	}
	for _, submodule := range gitSubmodulePaths(files, dir) {
		path := filepath.Join(dir, filepath.FromSlash(submodule))
		// An uninitialised submodule is an empty directory, and git run
		// inside it resolves to the enclosing repository, which lists the
		// same gitlink again: without this check the walk never ends.
		if _, err := files.Stat(filepath.Join(path, ".git")); err != nil {
			continue
		}
		// A marker that is no repository leaves git in the enclosing one too.
		if resolvesToEnclosingRepository(path) {
			continue
		}
		walkGitIgnoredPaths(files, path, prefix+submodule+"/", ignored, visited)
	}
}

// resolvesToEnclosingRepository reports that git, asked about dir, answers for a repository
// rooted somewhere else. A git that cannot answer is left to the walk, which discloses it.
func resolvesToEnclosingRepository(dir string) bool {
	out, err := engineEffects().Output(RawHistoryGit(dir, "rev-parse", "--show-toplevel"))
	if err != nil {
		return false
	}
	asked, err := os.Stat(dir)
	if err != nil {
		return false
	}
	answered, err := os.Stat(strings.TrimSuffix(string(out), "\n"))
	return err == nil && !os.SameFile(asked, answered)
}

func physicalIdentity(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}
	if physical, err := filepath.EvalSymlinks(abs); err == nil {
		return physical
	}
	return abs
}

// gitSubmodulePaths lists the gitlinks (mode 160000) recorded in dir's index.
func gitSubmodulePaths(files Files, dir string) []string {
	out, err := engineEffects().Output(RawHistoryGit(dir, "ls-files", "--stage", "-z"))
	if err != nil {
		if p := FilesOrNative(files).Preview(); p != nil && hasGitMetadata(dir) {
			p.Incomplete("source submodule discovery " + dir + ": " + err.Error())
		}
		return nil
	}
	paths := []string{}
	for _, entry := range strings.Split(string(out), "\x00") {
		meta, path, ok := strings.Cut(entry, "\t")
		if ok && strings.HasPrefix(meta, "160000 ") {
			paths = append(paths, filepath.ToSlash(path))
		}
	}
	return paths
}

// ComponentDiscoveryMetrics holds code metrics for a discovered component.
type ComponentDiscoveryMetrics struct {
	LOCProduction int      `json:"loc_production"`
	LOCTests      int      `json:"loc_tests"`
	TotalFiles    int      `json:"total_files"`
	Languages     []string `json:"languages"`
}

// TechnicalDebtMetrics tracks debt markers found in code.
type TechnicalDebtMetrics struct {
	TODOs  int `json:"todos"`
	FIXMEs int `json:"fixmes"`
	Panics int `json:"panics"`
	Stubs  int `json:"stubs"`
}

// ComponentDiscoveryState represents the machine-readable state of a component discovery.
type ComponentDiscoveryState struct {
	SchemaVersion     int                       `json:"schema_version"`
	ComponentSlug     string                    `json:"component_slug"`
	Path              string                    `json:"path"`
	DiscoveredAt      string                    `json:"discovered_at"`
	BaselineCommit    string                    `json:"baseline_commit"`
	Metrics           ComponentDiscoveryMetrics `json:"metrics"`
	TechnicalDebt     TechnicalDebtMetrics      `json:"technical_debt"`
	Metadata          map[string]string         `json:"metadata,omitempty"`
	Status            string                    `json:"status"`
	CompletenessScore float64                   `json:"completeness_score"`
	// Binding is what this assessment was computed from (spec
	// pose-adaptive-assessment-freshness); absent on older records.
	Binding *AssessmentBinding `json:"binding,omitempty"`
	// ScanComplete and Coverage say what the walk over the component did not see (spec
	// pose-source-coverage-integrity): an unreadable file or directory is a loss and makes
	// the debt counts above a lower bound, not a measurement; the files left out on purpose
	// are exclusions. Absent on older records.
	ScanComplete bool           `json:"scan_complete"`
	Coverage     SourceCoverage `json:"coverage"`
}

// AssessmentsDir returns the path to .pose/assessments
func (s ComponentAssessments) AssessmentsDir() string {
	return InstancePath(s.root, "assessments")
}

// ComponentStateDir returns the path to .pose/state/components
func (s ComponentAssessments) ComponentStateDir() string {
	return InstancePath(s.root, "state/components")
}

// HasAssessments reports whether .pose/assessments exists.
func (s ComponentAssessments) HasAssessments() bool {
	_, err := os.Stat(s.AssessmentsDir())
	return err == nil
}

// ListAssessments returns a list of all markdown assessment filenames in .pose/assessments/
func (s ComponentAssessments) ListAssessments() ([]string, error) {
	dir := s.AssessmentsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	var res []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") && e.Name() != "README.md" {
			res = append(res, e.Name())
		}
	}
	sort.Strings(res)
	return res, nil
}

// GetAssessment returns the content of an assessment markdown file in .pose/assessments/
func (s ComponentAssessments) GetAssessment(slugOrFile string) (map[string]any, error) {
	filename := slugOrFile
	if !strings.HasSuffix(filename, ".md") {
		filename = slugOrFile + ".md"
	}
	if filepath.Base(filename) != filename || filename == ".md" {
		return nil, fmt.Errorf("assessment filename must not escape .pose/assessments")
	}
	path := filepath.Join(s.AssessmentsDir(), filename)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("assessment %q not found: %w", filename, err)
	}
	return map[string]any{
		"filename": filename,
		"path":     path,
		"content":  string(data),
	}, nil
}

// FindComponentDirectories dynamically identifies component paths without hardcoding.
// It checks .pose/indexes/module-metadata.json first, falling back to auto-discovering project manifests.
func (s ComponentAssessments) FindComponentDirectories() []string {
	var targets []string
	seen := make(map[string]bool)

	// 1. Primary: Read .pose/indexes/module-metadata.json
	metaPath := InstancePath(s.root, "indexes/module-metadata.json")
	if data, err := os.ReadFile(metaPath); err == nil {
		var meta struct {
			// Only the keys are read; raw values keep a number outside
			// the range of a float64 from discarding the targets (spec
			// pose-module-metadata-typed-fields-keep-string-readers,
			// review round 9).
			Modules map[string]json.RawMessage `json:"modules"`
		}
		if err := json.Unmarshal(data, &meta); err == nil && len(meta.Modules) > 0 {
			for modPath := range meta.Modules {
				relPath, ok := resolveDeclaredModulePath(s.root, modPath)
				if ok && !seen[relPath] {
					targets = append(targets, relPath)
					seen[relPath] = true
				}
			}
		}
	}

	if len(targets) > 0 {
		sort.Strings(targets)
		return targets
	}

	// 2. Fallback: Auto-discover subdirectories containing project manifests
	ignored := GitIgnoredPathsIn(s.files, s.root)
	_ = filepath.Walk(s.root, func(path string, info os.FileInfo, err error) error {
		if err != nil || !info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(s.root, path)
		if rel == "." || rel == "" {
			return nil
		}

		// Skip hidden dirs, common build output dirs, and synthetic
		// testdata/fixture(s) content — see cli/index.go's scanModules for
		// why (spec pose-upgrade-path-audit-fixes).
		name := info.Name()
		if strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" || name == "target" || name == "dist" || name == "testdata" || name == "fixture" || name == "fixtures" {
			return filepath.SkipDir
		}
		if ignored[filepath.ToSlash(rel)+"/"] || ignored[filepath.ToSlash(rel)] {
			return filepath.SkipDir
		}

		if hasProjectManifest(path) && !seen[rel] {
			targets = append(targets, rel)
			seen[rel] = true
			return filepath.SkipDir
		}
		return nil
	})

	sort.Strings(targets)
	return targets
}

func resolveDeclaredModulePath(root, declared string) (string, bool) {
	if filepath.IsAbs(declared) {
		return "", false
	}
	clean := filepath.Clean(declared)
	if clean == "." {
		return ".", true
	}
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", false
	}
	current := root
	var actual []string
	for _, segment := range strings.Split(filepath.ToSlash(clean), "/") {
		entries, err := os.ReadDir(current)
		if err != nil {
			return "", false
		}
		match := ""
		for _, entry := range entries {
			if entry.IsDir() && strings.EqualFold(entry.Name(), segment) {
				match = entry.Name()
				if entry.Name() == segment {
					break
				}
			}
		}
		if match == "" {
			return "", false
		}
		actual = append(actual, match)
		current = filepath.Join(current, match)
	}
	return filepath.ToSlash(filepath.Join(actual...)), true
}

func hasProjectManifest(dir string) bool {
	manifests := []string{
		"go.mod", "Cargo.toml", "package.json", "pyproject.toml",
		"pom.xml", "build.gradle", "build.gradle.kts", "requirements.txt",
		"Pipfile", "poetry.lock", "setup.py", "wrangler.toml",
		"wrangler.json", "wrangler.jsonc", "Makefile", "Dockerfile",
	}
	for _, m := range manifests {
		if _, err := os.Stat(filepath.Join(dir, m)); err == nil {
			return true
		}
	}
	entries, err := os.ReadDir(dir)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				ext := filepath.Ext(e.Name())
				if ext == ".sln" || ext == ".csproj" || ext == ".fsproj" || ext == ".vbproj" {
					return true
				}
			}
		}
	}
	return false
}

// DiscoverAllComponents dynamically finds and discovers all components in the repository.
func (s ComponentAssessments) DiscoverAllComponents() ([]*ComponentDiscoveryState, error) {
	targets := s.FindComponentDirectories()
	if len(targets) == 0 {
		targets = []string{"."}
	}

	var results []*ComponentDiscoveryState
	for _, t := range targets {
		state, err := s.DiscoverComponent(t)
		if err != nil {
			return nil, err
		}
		if err := s.SaveComponentState(state); err != nil {
			return nil, err
		}
		results = append(results, state)
	}

	if err := s.GenerateConsolidatedAssessment(results); err != nil {
		return nil, err
	}
	return results, nil
}

// DiscoverComponent scans a directory under root and produces a ComponentDiscoveryState.
func (s ComponentAssessments) DiscoverComponent(relPath string) (*ComponentDiscoveryState, error) {
	cleanPath, absPath, err := resolveComponentDir(s.root, relPath)
	if err != nil {
		return nil, fmt.Errorf("discover component %q: %w", relPath, err)
	}
	slug := slugifyAssessmentPath(cleanPath)
	var binding *AssessmentBinding
	if current, committed := s.CurrentAssessmentBinding(cleanPath); committed {
		binding = &current
	}

	state := &ComponentDiscoveryState{
		Binding:           binding,
		SchemaVersion:     1,
		ComponentSlug:     slug,
		Path:              cleanPath,
		DiscoveredAt:      engineEffects().Now().UTC().Format(time.RFC3339),
		BaselineCommit:    resolveGitCommit(s.root),
		Status:            "verified",
		CompletenessScore: 1.0,
		Metadata:          make(map[string]string),
	}

	langMap := make(map[string]bool)

	coverage := SourceCoverage{Losses: []SourceLoss{}}
	relOf := func(path string) string {
		rel, relErr := filepath.Rel(s.root, path)
		if relErr != nil {
			return path
		}
		return filepath.ToSlash(rel)
	}
	_ = filepath.WalkDir(absPath, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			coverage.Add(SourceLoss{Producer: "component-discovery", Artifact: relOf(path), Kind: LossScanIncomplete, Detail: "not scanned: " + walkErr.Error()})
			return nil
		}
		if entry.IsDir() {
			if path != absPath && shouldSkipAssessmentDir(entry.Name()) {
				coverage.addExclusion("component-discovery", "skipped-directory", "directories that hold dependencies, build output or tool state are not scanned", entry.Name())
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			coverage.addExclusion("component-discovery", "symlink", "links are not followed", relOf(path))
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if !isDebtSourceExt(ext) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			coverage.Add(SourceLoss{Producer: "component-discovery", Artifact: relOf(path), Kind: LossReadError, Detail: "not scanned: " + err.Error()})
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if info.Size() > maxAssessmentFileSize {
			coverage.addExclusion("component-discovery", "over-size-limit", fmt.Sprintf("files larger than %d bytes are not scanned", maxAssessmentFileSize), relOf(path))
			return nil
		}
		name := strings.ToLower(entry.Name())
		loc, isTest, generated, debt, inspectErr := inspectCodeFile(s.files, path)
		if inspectErr != nil {
			coverage.Add(SourceLoss{Producer: "component-discovery", Artifact: relOf(path), Kind: LossReadError, Detail: "not scanned: " + inspectErr.Error()})
			return nil
		}
		if generated {
			coverage.addExclusion("component-discovery", "generated-or-binary", "generated and binary files are not scanned", relOf(path))
			return nil
		}

		// Determine language
		switch ext {
		case ".go":
			langMap["go"] = true
		case ".rs":
			langMap["rust"] = true
		case ".ts", ".tsx":
			langMap["typescript"] = true
		case ".js", ".jsx":
			langMap["javascript"] = true
		case ".py":
			langMap["python"] = true
		case ".java", ".kt":
			langMap["jvm"] = true
		case ".cs":
			langMap["csharp"] = true
		case ".c", ".cc", ".cpp", ".h", ".hpp":
			langMap["c-cpp"] = true
		case ".rb":
			langMap["ruby"] = true
		case ".php":
			langMap["php"] = true
		case ".swift":
			langMap["swift"] = true
		case ".scala":
			langMap["scala"] = true
		case ".sh":
			langMap["shell"] = true
		}

		// Count LOC & debt
		state.Metrics.TotalFiles++
		if isTest || strings.Contains(name, "_test.") || strings.Contains(name, ".test.") || strings.Contains(name, "spec.") {
			state.Metrics.LOCTests += loc
		} else {
			state.Metrics.LOCProduction += loc
		}

		state.TechnicalDebt.TODOs += debt.TODOs
		state.TechnicalDebt.FIXMEs += debt.FIXMEs
		state.TechnicalDebt.Panics += debt.Panics
		state.TechnicalDebt.Stubs += debt.Stubs

		return nil
	})
	state.Metadata = componentMetadata(s.root, cleanPath)
	coverage.Normalize()
	state.Coverage, state.ScanComplete = coverage, coverage.Complete()

	for l := range langMap {
		state.Metrics.Languages = append(state.Metrics.Languages, l)
	}
	sort.Strings(state.Metrics.Languages)

	// Compute completeness score dynamically based on ground-truth debt markers
	score := 1.0
	score -= float64(state.TechnicalDebt.TODOs) * 0.005
	score -= float64(state.TechnicalDebt.FIXMEs) * 0.010
	score -= float64(state.TechnicalDebt.Panics) * 0.020
	score -= float64(state.TechnicalDebt.Stubs) * 0.015

	if score < 0.0 {
		score = 0.0
	}
	state.CompletenessScore = score

	if score >= 0.95 && state.ScanComplete {
		state.Status = "verified"
	} else if score >= 0.75 {
		state.Status = "in_progress"
	} else {
		state.Status = "needs_attention"
	}

	return state, nil
}

func componentMetadata(projectRoot string, componentPath string) map[string]string {
	result := make(map[string]string)
	raw, err := os.ReadFile(InstancePath(projectRoot, "indexes/module-metadata.json"))
	if err != nil {
		return result
	}
	_, modules, err := DecodeModuleMetadataStrings(raw)
	if err != nil {
		return result
	}
	for path, values := range modules {
		resolved, ok := resolveDeclaredModulePath(projectRoot, path)
		if !ok || filepath.ToSlash(resolved) != filepath.ToSlash(componentPath) {
			continue
		}
		for key, value := range values {
			if strings.TrimSpace(value) != "" {
				result[key] = value
			}
		}
		break
	}
	return result
}

func resolveGitCommit(projectRoot string) string {
	cmd := RawHistoryGit(projectRoot, "rev-parse", "--short=12", "HEAD")
	out, err := engineEffects().Output(cmd)
	if err != nil {
		return "0000000"
	}
	res := strings.TrimSpace(string(out))
	if res == "" {
		return "0000000"
	}
	return res
}

// inspectCodeFile counts lines and debt markers of one file. It reads the file once and
// splits it into lines itself: a bufio.Scanner stops at a line longer than its token and
// reports it only through Err, which the counts then hid. A file that cannot be read is
// an error, not a file with zero markers.
func inspectCodeFile(files Files, path string) (loc int, isTest, generated bool, debt TechnicalDebtMetrics, err error) {
	raw, err := files.ReadFile(path)
	if err != nil {
		return 0, false, false, debt, err
	}
	if strings.IndexByte(string(raw), 0) >= 0 || hasGeneratedAssessmentHeader(raw) {
		return 0, false, true, debt, nil
	}
	isTest = isIntegrationTestFile(filepath.ToSlash(path))

	lex := debtLexState{rust: strings.EqualFold(filepath.Ext(path), ".rs")}
	for _, rawLine := range strings.Split(string(raw), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		loc++
		if isTest {
			continue
		}

		for _, marker := range lex.markers(line) {
			switch marker {
			case "TODO":
				debt.TODOs++
			case "FIXME", "HACK":
				debt.FIXMEs++
			case "PANIC":
				debt.Panics++
			case "STUB":
				debt.Stubs++
			}
		}
	}
	return loc, isTest, false, debt, nil
}

// SaveComponentState writes ComponentDiscoveryState JSON to .pose/state/components/<slug>.json
// and automatically generates the corresponding .pose/assessments/<slug>.md report.
func (s ComponentAssessments) SaveComponentState(state *ComponentDiscoveryState) error {
	if err := refuseSealedAssessmentWrite(s.root); err != nil {
		return err
	}
	if state == nil {
		return fmt.Errorf("component state is required")
	}
	state.ComponentSlug = slugifyAssessmentPath(state.ComponentSlug)
	dir := s.ComponentStateDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file := filepath.Join(dir, state.ComponentSlug+".json")
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(file, data, 0o644); err != nil {
		return err
	}

	return s.GenerateComponentAssessmentMarkdown(state)
}

// GenerateComponentAssessmentMarkdown automatically builds .pose/assessments/<slug>.md from discovery data.
func (s ComponentAssessments) GenerateComponentAssessmentMarkdown(state *ComponentDiscoveryState) error {
	if err := refuseSealedAssessmentWrite(s.root); err != nil {
		return err
	}
	dir := s.AssessmentsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	filename := slugifyAssessmentPath(state.ComponentSlug) + ".md"

	langs := strings.Join(state.Metrics.Languages, ", ")
	if langs == "" {
		langs = "n/a"
	}

	md := fmt.Sprintf(`# Component Assessment: %s (`+"`%s`"+`)

> **Mapeamento de Módulo POSE**: `+"`%s`"+`
> **Data de Avaliação**: %s | **Baseline Commit**: %s
> **Métricas**: %d LOC Produção | %d LOC Testes | %d Arquivos Totais
> **Linguagens**: %s
> **Saúde de Código**: %d TODOs | %d FIXMEs | %d Panics | %d Stubs

---

## 1. Visão Geral e Estrutura do Módulo

O componente **%s** reside no caminho `+"`%s`"+` do projeto **%s**.

- **Status de Verificação POSE**: `+"`%s`"+`
- **Pontuação de Completude**: %.0f%%

---

## 2. Matriz de Dívida Técnica & Riscos

- **TODOs**: %d
- **FIXMEs**: %d
- **Panics**: %d
- **Stubs**: %d
`, state.ComponentSlug, state.Path, state.Path, state.DiscoveredAt, state.BaselineCommit, state.Metrics.LOCProduction, state.Metrics.LOCTests, state.Metrics.TotalFiles, langs, state.TechnicalDebt.TODOs, state.TechnicalDebt.FIXMEs, state.TechnicalDebt.Panics, state.TechnicalDebt.Stubs, state.ComponentSlug, state.Path, projectLabel(s.root, s.files), state.Status, state.CompletenessScore*100, state.TechnicalDebt.TODOs, state.TechnicalDebt.FIXMEs, state.TechnicalDebt.Panics, state.TechnicalDebt.Stubs)

	md += componentScanScopeMarkdown(state)
	file := filepath.Join(dir, filename)
	return os.WriteFile(file, []byte(md), 0o644)
}

// ScanIncomplete reports a component whose scan lost files. A state stored before the
// scan recorded its coverage has no losses and is not reported as incomplete.
func (c ComponentDiscoveryState) ScanIncomplete() bool { return len(c.Coverage.Losses) > 0 }

// Why a persisted component state could not be used, so a consumer can tell a file it could
// not open from one that is not JSON, one of a format it does not read and one that names
// no component.
var (
	ErrComponentStateParse       = errors.New("pose: the component state is not valid JSON")
	ErrComponentStateUnsupported = errors.New("pose: the component state has a schema_version this engine does not read")
	ErrComponentStateInvalid     = errors.New("pose: the component state is not a valid record")
)

// LoadComponentState reads ComponentDiscoveryState JSON from .pose/state/components/<slug>.json
func (s ComponentAssessments) LoadComponentState(slug string) (*ComponentDiscoveryState, error) {
	canonical := slugifyAssessmentPath(slug)
	if canonical == "root" && slug != "root" {
		return nil, fmt.Errorf("invalid component slug")
	}
	file := filepath.Join(s.ComponentStateDir(), canonical+".json")
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var state ComponentDiscoveryState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrComponentStateParse, err)
	}
	if state.SchemaVersion > 1 {
		return nil, fmt.Errorf("%w: schema_version %d", ErrComponentStateUnsupported, state.SchemaVersion)
	}
	if state.ComponentSlug == "" {
		// "null" and a record with no identity decode to a zero state: not a component.
		return nil, fmt.Errorf("%w: the record names no component", ErrComponentStateInvalid)
	}
	return &state, nil
}

// GenerateConsolidatedAssessment builds a project-derived consolidated report.
func (s ComponentAssessments) GenerateConsolidatedAssessment(states []*ComponentDiscoveryState) error {
	if err := refuseSealedAssessmentWrite(s.root); err != nil {
		return err
	}
	dir := s.AssessmentsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	var totalProd, totalTests, totalFiles int
	var totalTODOs, totalFIXMEs, totalPanics, totalStubs int
	var sumCompleteness float64
	var incomplete []string

	for _, st := range states {
		if st.ScanIncomplete() {
			incomplete = append(incomplete, st.ComponentSlug)
		}
		totalProd += st.Metrics.LOCProduction
		totalTests += st.Metrics.LOCTests
		totalFiles += st.Metrics.TotalFiles
		totalTODOs += st.TechnicalDebt.TODOs
		totalFIXMEs += st.TechnicalDebt.FIXMEs
		totalPanics += st.TechnicalDebt.Panics
		totalStubs += st.TechnicalDebt.Stubs
		sumCompleteness += st.CompletenessScore
	}

	avgCompleteness := 1.0
	if len(states) > 0 {
		avgCompleteness = sumCompleteness / float64(len(states))
	}

	// Fetch open specs
	var openSpecsCount int
	if openSpecs, err := s.listSpecs("draft,in_progress,in-progress", ""); err == nil {
		openSpecsCount = len(openSpecs)
	}

	// Fetch integration gaps
	var gapsCount int
	if matrix, err := s.integrations(); err == nil && matrix != nil {
		gapsCount = matrix.Summary.IdentifiedGaps
	}

	// Deduct platform macro penalties
	platformCompleteness := avgCompleteness - (float64(openSpecsCount) * 0.02) - (float64(gapsCount) * 0.015)
	if platformCompleteness < 0.0 {
		platformCompleteness = 0.0
	}

	commit := resolveGitCommit(s.root)
	now := engineEffects().Now().UTC().Format(time.RFC3339)

	project := projectLabel(s.root, s.files)
	md := fmt.Sprintf(`# Project Assessment: %s

> **Gerado por**: POSE Discovery Engine (`+"`pose assess discover`"+`)
> **Data de Avaliação**: %s
> **Baseline Commit**: %s

---

## 1. Resumo Executivo do Projeto

- **Total de Componentes Auditados**: %d
- **Linhas de Código de Produção**: %d
- **Linhas de Código de Testes**: %d
- **Total Geral de Linhas de Código**: %d
- **Total de Arquivos Auditados**: %d
- **Completude Dinâmica da Plataforma**: %.1f%%
- **Dívidas Técnicas em Aberto**: %d TODOs | %d FIXMEs | %d Panics | %d Stubs
- **Especificações (Specs) em Aberto**: %d
- **Gaps de Integração Identificados**: %d

---

## 2. Inventário e Métricas dos Componentes

| # | Componente Slug | Caminho do Módulo | Linguagens | LOC Produção | LOC Testes | Arquivos | TODOs | Completude | Status |
|---|---|---|---|---|---|---|---|---|---|
`, project, now, commit, len(states), totalProd, totalTests, totalProd+totalTests, totalFiles, platformCompleteness*100, totalTODOs, totalFIXMEs, totalPanics, totalStubs, openSpecsCount, gapsCount)

	for i, st := range states {
		langs := strings.Join(st.Metrics.Languages, ", ")
		if langs == "" {
			langs = "n/a"
		}
		md += fmt.Sprintf("| %02d | `%s` | `%s` | `%s` | %d | %d | %d | %d | %.0f%% | `%s` |\n",
			i+1, st.ComponentSlug, st.Path, langs, st.Metrics.LOCProduction, st.Metrics.LOCTests, st.Metrics.TotalFiles, st.TechnicalDebt.TODOs, st.CompletenessScore*100, st.Status)
	}

	if len(incomplete) > 0 {
		sort.Strings(incomplete)
		md += fmt.Sprintf("\n> **Varredura incompleta**: %d componente(s) tiveram arquivos que não puderam ser lidos (%s). As contagens acima são pisos observados, não totais; a completude e as dívidas não estão certificadas para eles.\n", len(incomplete), strings.Join(incomplete, ", "))
	}
	md += "\n---\n\n## 3. Topologia Observada\n\n"
	if len(states) == 0 {
		md += "Nenhum componente com manifesto ou metadado POSE foi observado.\n"
	} else {
		for _, st := range states {
			langs := strings.Join(st.Metrics.Languages, ", ")
			if langs == "" {
				langs = "n/a"
			}
			md += fmt.Sprintf("- `%s`: caminho `%s`; linguagens %s; status `%s`.\n", st.ComponentSlug, st.Path, langs, st.Status)
		}
	}

	file := filepath.Join(dir, "consolidated.md")
	if err := os.WriteFile(file, []byte(md), 0o644); err != nil {
		return err
	}

	return s.GenerateAssessmentsIndex(states)
}

// GenerateAssessmentsIndex automatically builds .pose/assessments/README.md linking all components.
func (s ComponentAssessments) GenerateAssessmentsIndex(states []*ComponentDiscoveryState) error {
	if err := refuseSealedAssessmentWrite(s.root); err != nil {
		return err
	}
	dir := s.AssessmentsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	md := fmt.Sprintf(`# Component Assessments: %s

> **Gerado Automaticamente por**: POSE Discovery Engine (`+"`pose assess discover`"+`)

## Assessments por Componente (`+fmt.Sprintf("%d Módulos", len(states))+`)

| #  | Componente Slug | Módulo / Path | Linguagens | LOC Produção | LOC Testes | Arquivos | Status | Relatório Markdown |
|----|------------|---------------|-----------|--------------|------------|----------|--------|--------------------|
`, projectLabel(s.root, s.files))

	for i, st := range states {
		filename := slugifyAssessmentPath(st.ComponentSlug) + ".md"

		langs := strings.Join(st.Metrics.Languages, ", ")
		if langs == "" {
			langs = "n/a"
		}

		md += fmt.Sprintf("| %02d | `%s` | `%s` | `%s` | %d | %d | %d | `%s` | [%s](./%s) |\n",
			i+1, st.ComponentSlug, st.Path, langs, st.Metrics.LOCProduction, st.Metrics.LOCTests, st.Metrics.TotalFiles, st.Status, filename, filename)
	}

	md += "\n## Assessments Consolidados & Governança Global\n\n" +
		"- **[Assessment Consolidado do Projeto](./consolidated.md)**\n" +
		"- **[Matriz de Integrações Inter-Componentes](./integrations.md)**\n" +
		"- **[Relatório de Dívida Técnica & Backlog POSE](./technical-debt.md)**\n"

	file := filepath.Join(dir, "README.md")
	return os.WriteFile(file, []byte(md), 0o644)
}

// componentScanScopeMarkdown says what the walk over the component covered, so a clean
// count is not read as a measurement of files it could not open.
func componentScanScopeMarkdown(state *ComponentDiscoveryState) string {
	var b strings.Builder
	b.WriteString("\n---\n\n## Escopo do scan\n\n")
	if state.ScanComplete {
		b.WriteString("- Nenhum arquivo ou diretório do componente deixou de ser lido.\n")
	} else {
		fmt.Fprintf(&b, "- **INCOMPLETO** — %s. As contagens acima são um piso, não uma medida; o status não pode ser `verified`.\n", state.Coverage.Describe(""))
	}
	for _, e := range state.Coverage.Exclusions {
		fmt.Fprintf(&b, "- Excluídos (%s): %d — %s\n", e.Pattern, e.Count, e.Reason)
	}
	return b.String()
}

// ComponentAssessments discovers components and maintains their assessments.
type ComponentAssessments struct {
	root         string
	files        Files
	project      string
	listSpecs    func(string, string) ([]Spec, error)
	integrations func() (*IntegrationMatrix, error)
}

// Assessments keeps the project identity used to attribute Git observations.
func Assessments(s Store) ComponentAssessments {
	return ComponentAssessments{
		root:         s.Root,
		files:        s.fsys(),
		project:      s.FederatedProjectID,
		listSpecs:    Specs(s).List,
		integrations: s.AnalyzeIntegrations,
	}
}
