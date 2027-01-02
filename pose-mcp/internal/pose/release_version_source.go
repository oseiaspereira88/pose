package pose

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	relcap "github.com/harne8/pose-mcp/internal/release"
)

// Release version sources (spec pose-release-version-source). The release
// lifecycle needs one authoritative version to compare a cut against. The
// engine's own version is that evidence only inside the engine repository;
// any other project declares the file that holds its own.

const (
	ReleaseVersionSourceText = relcap.ReleaseVersionSourceText
	ReleaseVersionSourceJSON = relcap.ReleaseVersionSourceJSON

	// EngineVersionFile is where the engine repository keeps its version. Its
	// presence in a project root is what makes the compiled engine version the
	// authoritative evidence for that project.
	EngineVersionFile = "pose-mcp/internal/version/version.go"
)

type ReleaseVersionSource = relcap.ReleaseVersionSource

// ConfinedProjectPath resolves a project-relative path and refuses absolute
// paths and any path or symlink that leaves the project root.
func ConfinedProjectPath(root, path string) (string, error) {
	return ConfinedProjectPathIn(NativeFiles(), root, path)
}

func ConfinedProjectPathIn(files Files, root, path string) (string, error) {
	if filepath.IsAbs(path) {
		return "", fmt.Errorf("absolute path")
	}
	full := filepath.Join(root, filepath.Clean(path))
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("escape")
	}
	resolved, err := files.EvalSymlinks(full)
	if err != nil {
		return "", err
	}
	resolvedRoot, err := files.EvalSymlinks(root)
	if err != nil {
		resolvedRoot = root
	}
	resolvedRel, err := filepath.Rel(resolvedRoot, resolved)
	if err != nil || resolvedRel == ".." || strings.HasPrefix(resolvedRel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("symlink escape")
	}
	return full, nil
}

// ReadReleaseVersionSource returns the declared project version as vX.Y.Z. It
// performs one bounded read of a regular file inside the project, and shows
// nothing from the file other than the version it validated.
func ReadReleaseVersionSource(root string, source ReleaseVersionSource) (string, error) {
	return ReadReleaseVersionSourceIn(NativeFiles(), root, source)
}

func ReadReleaseVersionSourceIn(files Files, root string, source ReleaseVersionSource) (string, error) {
	if err := source.Validate(); err != nil {
		return "", fmt.Errorf("release policy version_source: %w", err)
	}
	full, err := ConfinedProjectPathIn(files, root, source.Path)
	if err != nil {
		// Resolution errors from the file system quote absolute paths; report
		// only the cause.
		cause := "cannot resolve file"
		switch {
		case err.Error() == "escape" || err.Error() == "symlink escape":
			cause = err.Error()
		case os.IsNotExist(err):
			cause = "file not found"
		}
		return "", fmt.Errorf("release policy version_source %q: %s", source.Path, cause)
	}
	limit := source.Limit()
	file, err := files.Open(full)
	if err != nil {
		return "", fmt.Errorf("release policy version_source %q: cannot read file", source.Path)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("release policy version_source %q: not a regular file", source.Path)
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return "", fmt.Errorf("release policy version_source %q: cannot read file", source.Path)
	}
	return relcap.ParseReleaseVersionSource(raw, source)
}

// ProjectHasEngineVersionFile reports whether the project is the engine
// repository, the only place where the compiled engine version is authoritative.
func ProjectHasEngineVersionFile(root string) bool {
	return ProjectHasEngineVersionFileIn(NativeFiles(), root)
}

func ProjectHasEngineVersionFileIn(files Files, root string) bool {
	info, err := files.Stat(filepath.Join(root, filepath.FromSlash(EngineVersionFile)))
	return err == nil && info.Mode().IsRegular()
}
