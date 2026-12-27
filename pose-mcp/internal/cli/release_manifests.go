package cli

// Supported package-manager distribution (spec pose-package-manager-distribution):
// generate a Homebrew formula and a WinGet manifest set deterministically
// from the same verified release metadata every other channel uses —
// compatibility.json's engine_version and the release's checksums.txt.
// Never runs before the release compatibility gate: this generator is a
// release-pipeline step wired in after `tests/release/compat.sh` succeeds
// (R2 — metadata updates only once verification passes).

import (
	relcap "github.com/harne8/pose-mcp/internal/release"

	"fmt"
	"io"
	"os"
	"path/filepath"

	"sort"
	"strings"
)

const releaseRepo = relcap.Repository

type releaseChecksums = relcap.Checksums

func parseChecksums(raw string) (releaseChecksums, error) { return relcap.ParseChecksums(raw) }
func homebrewFormula(version string, sums releaseChecksums) (string, error) {
	return relcap.HomebrewFormula(version, sums)
}
func winGetManifests(version string, sums releaseChecksums) (map[string]string, error) {
	return relcap.WinGetManifests(version, sums)
}

func cmdReleasePackageManifests(args []string, stdout, stderr io.Writer) int {
	version, checksumsPath, outDir := "", "", ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--version", "--checksums", "--out":
			if i+1 >= len(args) {
				return usageError(stderr, "Usage: pose release-package-manifests --version X.Y.Z --checksums <checksums.txt> --out <dir>")
			}
			i++
			switch args[i-1] {
			case "--version":
				version = args[i]
			case "--checksums":
				checksumsPath = args[i]
			case "--out":
				outDir = args[i]
			}
		default:
			return usageError(stderr, "Usage: pose release-package-manifests --version X.Y.Z --checksums <checksums.txt> --out <dir>")
		}
	}
	if version == "" || checksumsPath == "" || outDir == "" {
		return usageError(stderr, "Usage: pose release-package-manifests --version X.Y.Z --checksums <checksums.txt> --out <dir>")
	}
	if strings.Count(version, ".") != 2 {
		fmt.Fprintf(stderr, "pose release-package-manifests: --version must be X.Y.Z, got %q\n", version)
		return 2
	}
	raw, err := os.ReadFile(checksumsPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	sums, err := parseChecksums(string(raw))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	formula, err := homebrewFormula(version, sums)
	if err != nil {
		fmt.Fprintf(stderr, "homebrew: %v\n", err)
		return 1
	}
	winget, err := winGetManifests(version, sums)
	if err != nil {
		fmt.Fprintf(stderr, "winget: %v\n", err)
		return 1
	}

	brewDir := filepath.Join(outDir, "homebrew")
	wingetDir := filepath.Join(outDir, "winget")
	if err := os.MkdirAll(brewDir, 0o755); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := os.MkdirAll(wingetDir, 0o755); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	brewPath := filepath.Join(brewDir, "pose.rb")
	if err := os.WriteFile(brewPath, []byte(formula), 0o644); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "homebrew: %s\n", brewPath)

	names := make([]string, 0, len(winget))
	for name := range winget {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		p := filepath.Join(wingetDir, name)
		if err := os.WriteFile(p, []byte(winget[name]), 0o644); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stdout, "winget: %s\n", p)
	}
	fmt.Fprintln(stdout, "Result: SUCCESS")
	return 0
}
