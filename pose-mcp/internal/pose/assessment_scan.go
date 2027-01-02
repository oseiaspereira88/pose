package pose

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

const maxAssessmentFileSize = 4 << 20

type assessmentFile struct {
	RelPath   string
	AbsPath   string
	Component string
	Ext       string
	Content   string
}

func hasGeneratedAssessmentHeader(raw []byte) bool {
	prefix := strings.ToLower(string(raw))
	if len(prefix) > 512 {
		prefix = prefix[:512]
	}
	return strings.Contains(prefix, "code generated") && strings.Contains(prefix, "do not edit")
}

var skippedAssessmentDirs = map[string]bool{
	".git": true, ".pose": true, ".svn": true, ".hg": true,
	"node_modules": true, "vendor": true, "target": true, "dist": true,
	"build": true, "coverage": true, ".next": true, ".cache": true,
}

func shouldSkipAssessmentDir(name string) bool {
	return skippedAssessmentDirs[name] || strings.HasPrefix(name, ".")
}

// projectLabel names the project in generated reports. A report is committed, so
// it says what the project declares and not where this checkout happens to live:
// the same project is reached through clones and worktrees of any name.
func projectLabel(projectRoot string, sourceFS Files) string {
	if name := declaredProjectName(sourceFS, projectRoot); name != "" {
		return name
	}
	abs, err := filepath.Abs(projectRoot)
	if err != nil {
		return "project"
	}
	name := strings.TrimSpace(filepath.Base(filepath.Clean(abs)))
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "project"
	}
	return name
}

func slugifyAssessmentPath(value string) string {
	value = filepath.ToSlash(filepath.Clean(value))
	if value == "." || value == "" {
		return "root"
	}
	var out strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(value) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			out.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			out.WriteByte('-')
			lastDash = true
		}
	}
	slug := strings.Trim(out.String(), "-")
	if slug != "" {
		return slug
	}
	digest := sha256.Sum256([]byte(value))
	return fmt.Sprintf("component-%x", digest[:6])
}

func resolveComponentDir(projectRoot string, relPath string) (string, string, error) {
	if strings.TrimSpace(relPath) == "" {
		relPath = "."
	}
	if filepath.IsAbs(relPath) {
		return "", "", fmt.Errorf("component path must be relative to the project root")
	}
	clean := filepath.Clean(relPath)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("component path escapes the project root")
	}

	rootAbs, err := filepath.Abs(projectRoot)
	if err != nil {
		return "", "", fmt.Errorf("resolve project root: %w", err)
	}
	candidate := filepath.Join(rootAbs, clean)
	rel, err := filepath.Rel(rootAbs, candidate)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("component path escapes the project root")
	}

	rootReal, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return "", "", fmt.Errorf("resolve project root symlinks: %w", err)
	}
	candidateReal, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", "", fmt.Errorf("resolve component path: %w", err)
	}
	realRel, err := filepath.Rel(rootReal, candidateReal)
	if err != nil || realRel == ".." || strings.HasPrefix(realRel, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("component path resolves outside the project root")
	}
	info, err := os.Stat(candidateReal)
	if err != nil {
		return "", "", fmt.Errorf("stat component path: %w", err)
	}
	if !info.IsDir() {
		return "", "", fmt.Errorf("component path is not a directory")
	}
	return filepath.ToSlash(clean), candidateReal, nil
}

func isAssessmentTextExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".go", ".rs", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs",
		".py", ".java", ".kt", ".kts", ".cs", ".c", ".cc", ".cpp", ".h",
		".hpp", ".rb", ".php", ".swift", ".scala", ".sh", ".proto", ".graphql",
		".gql", ".json", ".yaml", ".yml", ".toml", ".xml":
		return true
	default:
		return false
	}
}

func isDebtSourceExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".go", ".rs", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs",
		".py", ".java", ".kt", ".kts", ".cs", ".c", ".cc", ".cpp", ".h",
		".hpp", ".rb", ".php", ".swift", ".scala", ".sh":
		return true
	default:
		return false
	}
}

func componentForRelativeFile(relFile string, roots []string) string {
	relFile = filepath.ToSlash(relFile)
	best := ""
	for _, root := range roots {
		root = strings.TrimSuffix(filepath.ToSlash(filepath.Clean(root)), "/")
		if root == "." {
			continue
		}
		if (relFile == root || strings.HasPrefix(relFile, root+"/")) && len(root) > len(best) {
			best = root
		}
	}
	if best != "" {
		return slugifyAssessmentPath(best)
	}
	first, _, _ := strings.Cut(relFile, "/")
	if first == "" || first == "." || first == filepath.Base(relFile) {
		return "root"
	}
	return slugifyAssessmentPath(first)
}

func assessmentFiles(projectRoot string, sourceFS Files, componentDirs func() []string) ([]assessmentFile, error) {
	files, _, err := assessmentFilesRead(projectRoot, sourceFS, componentDirs)
	return files, err
}

// assessmentFilesRead is assessmentFiles and what the scan did not see: a directory it
// could not walk or a file it could not read is a loss, and the files it leaves out
// on purpose (over the size limit, binary, generated) are exclusions that say how
// many were left out. A consumer that reports "no markers" says it for this slice.
func assessmentFilesRead(projectRoot string, sourceFS Files, componentDirs func() []string) ([]assessmentFile, SourceCoverage, error) {
	coverage := SourceCoverage{Losses: []SourceLoss{}}
	roots := componentDirs()
	sort.SliceStable(roots, func(i, j int) bool { return len(roots[i]) > len(roots[j]) })

	seen := make(map[string]bool)
	var files []assessmentFile
	rootAbs, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil, coverage, err
	}
	rootReal, err := sourceFS.EvalSymlinks(rootAbs)
	if err != nil {
		return nil, coverage, err
	}
	_, absRoot, err := resolveComponentDir(projectRoot, ".")
	if err != nil {
		return nil, coverage, err
	}
	lost := func(path, kind, detail string) {
		rel, relErr := filepath.Rel(rootReal, path)
		if relErr != nil {
			rel = path
		}
		coverage.Add(SourceLoss{Producer: "assessment-scan", Artifact: filepath.ToSlash(rel), Kind: kind, Detail: detail})
	}
	err = WalkDirIn(sourceFS, absRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			lost(path, LossScanIncomplete, "not scanned: "+walkErr.Error())
			return nil
		}
		if entry.IsDir() {
			if path != absRoot && shouldSkipAssessmentDir(entry.Name()) {
				coverage.AddExclusion("assessment-scan", "skipped-directory", "directories that hold dependencies, build output or tool state are not scanned", entry.Name())
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			// Every link is declared, whatever it points at or is called: a linked module
			// or directory is code this scan does not read.
			rel, _ := filepath.Rel(rootReal, path)
			coverage.AddExclusion("assessment-scan", "symlink", "links are not followed, so their targets are scanned only where they live", filepath.ToSlash(rel))
			return nil
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if !isAssessmentTextExt(ext) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			lost(path, LossReadError, "not scanned: "+err.Error())
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if info.Size() > maxAssessmentFileSize {
			rel, _ := filepath.Rel(rootReal, path)
			coverage.AddExclusion("assessment-scan", "over-size-limit", fmt.Sprintf("files larger than %d bytes are not scanned", maxAssessmentFileSize), filepath.ToSlash(rel))
			return nil
		}
		rel, err := filepath.Rel(rootReal, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if seen[rel] {
			return nil
		}
		raw, err := sourceFS.ReadFile(path)
		if err != nil {
			lost(path, LossReadError, "not scanned: "+err.Error())
			return nil
		}
		if strings.IndexByte(string(raw), 0) >= 0 {
			coverage.AddExclusion("assessment-scan", "binary-content", "files with a NUL byte are not text and are not scanned", rel)
			return nil
		}
		if hasGeneratedAssessmentHeader(raw) {
			coverage.AddExclusion("assessment-scan", "generated-header", "files that declare themselves generated are not scanned", rel)
			return nil
		}
		seen[rel] = true
		files = append(files, assessmentFile{
			RelPath: rel, AbsPath: path, Component: componentForRelativeFile(rel, roots),
			Ext: ext, Content: string(raw),
		})
		return nil
	})
	if err != nil {
		return nil, coverage, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].RelPath < files[j].RelPath })
	coverage.Normalize()
	return files, coverage, nil
}
