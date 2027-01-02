package cli

// Public claims contract behavior (spec pose-public-claims-contract).
//
// The cases that matter here are the negative ones. A gate that only proves
// it passes on clean input is exactly the failure mode this command exists to
// correct: the site's previous version gate passed for weeks while pinning a
// version the product had left behind.

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/scaffold"
)

func writeClaimsFixture(t *testing.T, root string, surfaces string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".pose", "public"), 0o755); err != nil {
		t.Fatal(err)
	}
	contract := `{
  "schema_version": 1,
  "product": {"name": "POSE", "docs_canonical": "https://docs.harne8.com/POSE/"},
  "version_source": "compatibility.json",
  "docs_hosts": {
    "canonical": "https://docs.harne8.com/POSE/",
    "deprecated": ["oseiaspereira88.github.io/pose"]
  },
  "surfaces": [` + surfaces + `]
}`
	if err := os.WriteFile(filepath.Join(root, ".pose", "public", "claims.json"), []byte(contract), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "compatibility.json"), []byte(`{"engine_version":"1.7.10"}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeSurface(t *testing.T, root, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runClaims(t *testing.T, root string, args ...string) (int, string) {
	t.Helper()
	var out, errB bytes.Buffer
	code := cmdPublicClaims(root, args, &out, &errB)
	return code, out.String() + errB.String()
}

func TestPublicClaimsPassesOnCompliantSurfaces(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeClaimsFixture(t, root, `{"path":"README.md","version_claims":"current-only"},
	 {"path":"docs.md","version_claims":"none"}`)
	writeSurface(t, root, "README.md", "Install POSE:\n\nV=1.7.10\ncurl .../releases/download/v1.7.10/pose.tar.gz\n\nDocs: https://docs.harne8.com/POSE/\n")
	writeSurface(t, root, "docs.md", "POSE is an SDD framework. See https://docs.harne8.com/POSE/ for more.\n")

	code, out := runClaims(t, root, "--strict")
	if code != 0 {
		t.Fatalf("expected pass, got exit=%d out=%s", code, out)
	}
	if !strings.Contains(out, "public-claims.candidate_version=1.7.10") {
		t.Errorf("candidate version not reported: %s", out)
	}
	if strings.Contains(out, "released_version") {
		t.Errorf("the terminal still labels a local candidate as released: %s", out)
	}
}

func TestPublicClaimsFailsOnStaleVersion(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeClaimsFixture(t, root, `{"path":"README.md","version_claims":"current-only"}`)
	// The exact defect found in README.pt-BR.md: an install block pinning a
	// release four minors behind, so the reader installs the wrong binary.
	writeSurface(t, root, "README.md", "V=1.4.3\ncurl .../releases/download/v1.4.3/pose.tar.gz\n")

	code, out := runClaims(t, root, "--strict")
	if code == 0 {
		t.Fatalf("stale version must fail the gate; out=%s", out)
	}
	if !strings.Contains(out, "1.4.3") || !strings.Contains(out, "1.7.10") {
		t.Errorf("message should name both the claim and the released version: %s", out)
	}
}

func TestPublicClaimsFailsWhenEvergreenSurfaceGainsAVersion(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeClaimsFixture(t, root, `{"path":"landing.md","version_claims":"none"}`)
	// Even the *current* version is a failure here. The point of declaring a
	// surface evergreen is that the claim must not exist at all — otherwise it
	// silently becomes stale on the next release.
	writeSurface(t, root, "landing.md", "POSE 1.7.10 · Apache-2.0\n")

	code, out := runClaims(t, root, "--strict")
	if code == 0 {
		t.Fatalf("an evergreen surface naming any version must fail; out=%s", out)
	}
	if !strings.Contains(out, "evergreen") {
		t.Errorf("message should explain the evergreen contract: %s", out)
	}
}

func TestPublicClaimsFailsOnSchemaOrgVersionAndNonCanonicalDocs(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeClaimsFixture(t, root, `{"path":"landing.md","version_claims":"none"}`)
	// Both real defects from the audit in one surface: a hardcoded
	// softwareVersion in structured metadata, and a link to the second live
	// documentation site.
	writeSurface(t, root, "landing.md", `{"softwareVersion": "1.4.3"}
<a href="https://oseiaspereira88.github.io/pose/">Docs</a>
`)

	code, out := runClaims(t, root, "--strict")
	if code == 0 {
		t.Fatalf("expected failure; out=%s", out)
	}
	if !strings.Contains(out, "docs-route") {
		t.Errorf("non-canonical docs host must be reported: %s", out)
	}
	if !strings.Contains(out, "version") {
		t.Errorf("softwareVersion must be reported: %s", out)
	}
}

func TestPublicClaimsAcceptsReleaseLineButNotAnotherPatch(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeClaimsFixture(t, root, `{"path":"a.md","version_claims":"current-only"}`)
	// "POSE v1.7" names the release line and is satisfied by 1.7.10; dropping
	// a digit is a deliberate choice, not drift.
	writeSurface(t, root, "a.md", "POSE v1.7 is current.\n")
	if code, out := runClaims(t, root, "--strict"); code != 0 {
		t.Fatalf("release-line claim should pass; exit=%d out=%s", code, out)
	}

	writeSurface(t, root, "a.md", "POSE v1.7.9 is current.\n")
	if code, out := runClaims(t, root, "--strict"); code == 0 {
		t.Fatalf("a different patch must fail; out=%s", out)
	}
}

func TestPublicClaimsTolerantModeReportsWithoutFailing(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeClaimsFixture(t, root, `{"path":"a.md","version_claims":"none"}`)
	writeSurface(t, root, "a.md", "POSE 1.4.3\n")

	code, out := runClaims(t, root, "--tolerant")
	if code != 0 {
		t.Fatalf("tolerant mode must not fail the build; exit=%d", code)
	}
	if !strings.Contains(out, "TOLERATED_FAILURE") {
		t.Errorf("tolerant mode should still report the finding: %s", out)
	}
}

func TestPublicClaimsJSONOutputIsMachineReadable(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeClaimsFixture(t, root, `{"path":"a.md","version_claims":"none"}`)
	writeSurface(t, root, "a.md", "POSE 1.4.3\n")

	var out, errB bytes.Buffer
	code := cmdPublicClaims(root, []string{"--strict", "--json"}, &out, &errB)
	if code == 0 {
		t.Fatalf("expected failure exit")
	}
	var payload struct {
		Release  string `json:"released_version"`
		Surfaces int    `json:"surfaces_checked"`
		Findings []struct {
			Surface string `json:"surface"`
			Claim   string `json:"claim"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out.String())
	}
	if payload.Release != "1.7.10" || payload.Surfaces != 1 || len(payload.Findings) != 1 {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	if payload.Findings[0].Surface != "a.md" || payload.Findings[0].Claim != "version" {
		t.Errorf("finding not attributed: %+v", payload.Findings[0])
	}
}

func TestPublicClaimsFailsOnMissingSurfaceAndUnknownMode(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeClaimsFixture(t, root, `{"path":"gone.md","version_claims":"none"},
	 {"path":"b.md","version_claims":"whatever"}`)
	writeSurface(t, root, "b.md", "no version here\n")

	code, out := runClaims(t, root, "--strict")
	if code == 0 {
		t.Fatalf("expected failure; out=%s", out)
	}
	// A declared surface that no longer exists is drift too: the contract
	// claims coverage it does not have.
	if !strings.Contains(out, "unreadable") {
		t.Errorf("missing surface must be reported: %s", out)
	}
	if !strings.Contains(out, "unknown version_claims") {
		t.Errorf("an unknown mode must not silently pass: %s", out)
	}
}

// The command must fail loudly rather than pass vacuously when its own inputs
// are absent — a gate that silently succeeds without a contract is worse than
// no gate.
func TestPublicClaimsFailsWithoutContractOrVersionSource(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if code, _ := runClaims(t, root, "--strict"); code != 2 {
		t.Errorf("missing contract should exit 2, got %d", code)
	}

	root2 := t.TempDir()
	writeClaimsFixture(t, root2, `{"path":"a.md","version_claims":"none"}`)
	writeSurface(t, root2, "a.md", "ok\n")
	if err := os.Remove(filepath.Join(root2, "compatibility.json")); err != nil {
		t.Fatal(err)
	}
	if code, _ := runClaims(t, root2, "--strict"); code != 2 {
		t.Errorf("missing version source should exit 2, got %d", code)
	}
}

func TestPublicClaimsExplainsAnAbsentContract(t *testing.T) {
	t.Parallel()
	// The command is listed in `pose help` among the deterministic gates and no
	// scaffold creates its contract, so the first thing most operators see is
	// this path. It must say what is missing, that it is opt-in, and how to
	// start — not `open ...: no such file or directory`.
	root := t.TempDir()
	code, out := runClaims(t, root, "--strict")
	if code != 2 {
		t.Errorf("code = %d, want 2: the gate still cannot run", code)
	}
	for _, want := range []string{
		"declares no public claims contract",
		"opt-in",
		".pose/templates/public-claims.json",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not mention %q: %s", want, out)
		}
	}
	if strings.Contains(out, "no such file or directory") {
		t.Errorf("output still leads with the raw stat error: %s", out)
	}
}

// The message names a command, and a command that does not work is worse than
// no instruction: the operator has already been told the gate is opt-in, and
// now the one way in fails too. So run the command the output actually prints,
// against the structure a fresh install produces — where `.pose/public` does
// not exist, which is precisely what every other test in this file misses,
// since writeClaimsFixture creates that directory itself.
func TestPublicClaimsStartCommandWorksOnAFreshInstance(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	template, err := fs.ReadFile(scaffold.Dist(), ".pose/templates/public-claims.json")
	if err != nil {
		t.Fatalf("the template must be delivered with the scaffold: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".pose", "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "templates", "public-claims.json"), template, 0o644); err != nil {
		t.Fatal(err)
	}

	_, out := runClaims(t, root, "--strict")
	command := ""
	for _, line := range strings.Split(out, "\n") {
		if _, after, found := strings.Cut(line, "To start: "); found {
			command = after
			break
		}
	}
	if command == "" {
		t.Fatalf("the output names no start command: %s", out)
	}

	cmd := exec.Command("sh", "-c", command)
	cmd.Dir = root
	if combined, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the printed start command failed: %v\n$ %s\n%s", err, command, combined)
	}
	if _, err := os.Stat(filepath.Join(root, ".pose", "public", "claims.json")); err != nil {
		t.Fatalf("the start command did not produce the contract: %v", err)
	}

	// And the gate must now get past the absent-contract path.
	if _, after := runClaims(t, root, "--strict"); strings.Contains(after, "declares no public claims contract") {
		t.Errorf("the contract was created but the gate still reports it absent: %s", after)
	}
}

func TestPublicClaimsFailsOnAStaleReleaseTagLink(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeClaimsFixture(t, root, `{"path":"README.md","version_claims":"current-only"}`)
	writeSurface(t, root, "README.md", "The latest release is [v0.0.1](https://github.com/o/p/releases/tag/v0.0.1).\n")
	code, out := runClaims(t, root, "--strict")
	if code == 0 {
		t.Fatalf("a link to another release passed as current: %s", out)
	}
	if !strings.Contains(out, "0.0.1") {
		t.Errorf("the finding does not name the claim: %s", out)
	}
}

func TestPublicClaimsFailsOnEveryShapeOfAStaleRelease(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		"The latest published release is [v0.0.1](https://github.com/o/p/releases/latest).\n",
		"The latest published release is v0.0.1.\n",
		"A versão mais recente é a v0.0.1.\n",
		"![Release v0.0.1](https://img.shields.io/badge/release-v0.0.1-blue)\n",
		"Latest: [v0.0.1](https://github.com/o/p/releases/tag/v0.0.1).\n",
		"[v0.0.1](https://github.com/o/p/releases/latest)\n",
		"[v0.0.1](https://github.com/o/p/releases/tag/v1.0.0)\n",
		"The latest published release is 0.0.1.\n",
		"![Release](https://img.shields.io/badge/release-0.0.1-blue)\n",
		"[notes](https://github.com/o/p/releases/tag/v1.7.10-rc.1)\n",
		"The latest published release is v1.7.10-rc.1.\n",
		"![Release](https://img.shields.io/badge/release-v1.7.10-rc.1-blue)\n",
		"![Release](https://img.shields.io/badge/release-v1.7.10-dev.1-blue)\n",
		"![Release](https://img.shields.io/badge/release-v1.7.10-build.7-blue.svg?style=flat)\n",
		"The latest published release is v1.7.10-dev.1.\n",
	} {
		root := t.TempDir()
		writeClaimsFixture(t, root, `{"path":"README.md","version_claims":"current-only"}`)
		writeSurface(t, root, "README.md", body)
		if code, out := runClaims(t, root, "--strict"); code == 0 {
			t.Errorf("a stale release passed as current: %q\n%s", body, out)
		}
	}
}

func TestACurrentBadgeWithItsColorPasses(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeClaimsFixture(t, root, `{"path":"README.md","version_claims":"current-only"}`)
	writeSurface(t, root, "README.md", "![Release](https://img.shields.io/badge/release-v1.7.10-blue)\n")
	if code, out := runClaims(t, root, "--strict"); code != 0 {
		t.Fatalf("a current badge failed: %s", out)
	}
}

func TestOnlyTheReleaseHistoryBlockHoldsPastReleases(t *testing.T) {
	t.Parallel()
	const history = "<!-- release-history -->\n| Release | Change |\n|---|---|\n| [0.0.1](https://github.com/o/p/releases/tag/v0.0.1) | First. |\n<!-- /release-history -->\n"
	for body, passes := range map[string]bool{
		history: true,
		history + "| Current release | [POSE v0.0.1](https://github.com/o/p/releases/tag/v0.0.1) |\n": false,
		history + "Install with `V=0.0.1`.\n":        false,
		"| Current release | v0.0.1 |\n":             false,
		"<!-- release-history -->\nLatest: v0.0.1\n": false,
	} {
		root := t.TempDir()
		writeClaimsFixture(t, root, `{"path":"evolution.md","version_claims":"current-only","history_block":true}`)
		writeSurface(t, root, "evolution.md", body)
		if code, out := runClaims(t, root, "--strict"); (code == 0) != passes {
			t.Errorf("exit %d for %q\n%s", code, body, out)
		}
	}
}

func TestAHistoryBlockCountsOnlyOnADeclaredSurface(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeClaimsFixture(t, root, `{"path":"README.md","version_claims":"current-only"}`)
	writeSurface(t, root, "README.md", "<!-- release-history -->\nLatest: v0.0.1\n<!-- /release-history -->\n")
	if code, out := runClaims(t, root, "--strict"); code == 0 {
		t.Fatalf("markers on an undeclared surface hid a claim: %s", out)
	}
}

func repositoryFile(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestReadmeHoldsNoPerReleaseText(t *testing.T) {
	t.Parallel()
	// The install block pins a version on purpose; everything else is prose.
	stale := regexp.MustCompile(`(?m)^[^$\x60\n]*\bv\d+\.\d+\.\d+\b|\b\d+ (POSE governance tools|ferramentas de governança)|\b(Eleven|Twelve|Onze|Doze) |\b(for three|para três)\b|Editorial review|Revisão editorial`)
	for _, rel := range []string{"README.md", "README.pt-BR.md"} {
		if hit := stale.FindString(repositoryFile(t, rel)); hit != "" {
			t.Errorf("%s holds text that a release turns false: %q", rel, hit)
		}
	}
}

func TestQuickstartClaimsNoCurrentBudget(t *testing.T) {
	t.Parallel()
	body := repositoryFile(t, "docs-site/docs/quickstart.md")
	i := strings.Index(body, "**Time budget.**")
	if i < 0 {
		t.Fatal("the quickstart has no time budget paragraph")
	}
	paragraph := body[i:]
	if end := strings.Index(paragraph, "\n\n"); end > 0 {
		paragraph = paragraph[:end]
	}
	if regexp.MustCompile(`\d+ seconds|\d+ s\b`).MatchString(paragraph) || !strings.Contains(paragraph, "No current budget") {
		t.Fatalf("the quickstart states a budget no current measure supports: %s", paragraph)
	}
}
