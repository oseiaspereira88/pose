package cli

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/core"
	"io"
	"io/fs"
	"net/http"
	"os"
	pathpkg "path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"errors"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/scaffold"
	"github.com/harne8/pose-mcp/internal/version"
	"os/exec"
)

func cmdUpdate(root string, args []string, stdout, stderr io.Writer) int {
	commandLocale := cliLocaleValue()
	text := func(english, portuguese string) string { return cliText(commandLocale, english, portuguese) }
	localeFlag := ""
	dry := false
	force := false
	skipSelf := false

	i := 0
	for i < len(args) {
		a := args[i]
		switch a {
		case "--dry-run":
			dry = true
			suppressCommandUsage(stdout)
			i++
		case "--force", "-f":
			force = true
			i++
		case "--no-self":
			skipSelf = true
			i++
		case "--self":
			// Accepted for backward compatibility
			i++
		case "--locale":
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, text("pose update: %s requires a value\n", "pose update: %s exige um valor\n"), a)
				return 2
			}
			localeFlag = args[i+1]
			if localeFlag == "pt-BR" {
				commandLocale = localePtBR
			} else {
				commandLocale = localeEN
			}
			i += 2
		default:
			return usageError(stderr, text("Usage: pose update [--dry-run] [--force] [--no-self] [--locale tag]", "Uso: pose update [--dry-run] [--force] [--no-self] [--locale tag]"))
		}
	}

	if !dry && !skipSelf {
		replacedAt, err := performSelfUpdate(stdout, stderr)
		if err != nil {
			// Don't treat missing binary or offline dev environment as fatal
			if !strings.Contains(err.Error(), "404") && !strings.Contains(err.Error(), "no such file") {
				fmt.Fprintf(stderr, text("[WARN] self-update check: %v\n", "[WARN] checagem de auto-atualização: %v\n"), err)
			}
		}
		if replacedAt != "" {
			// The binary on disk is the new one; this process is still the old
			// one. Everything below — machinery, seeds, migrations — would run
			// from the engine being replaced, so a migration shipped in the new
			// release does not happen on the update that delivers it. Hand off
			// to the new binary and return its result.
			//
			// `--no-self` on the handoff is what makes this terminate: the new
			// process finds itself at the latest release and would not update
			// again, but saying so explicitly means a version check that
			// disagrees cannot loop.
			return runSelfUpdatedBinary(replacedAt, args, stdout, stderr, text)
		}
	}

	// The layout guard runs after the binary update: the recusal of a layout
	// this engine does not know recommends `pose update`, and the update of
	// the binary is what answers it (batch round 14 of
	// pose-instance-path-resolver, update-remediation-loops).
	if err := posemodel.CheckInstanceLayoutVersion(root); err != nil {
		render(io.Discard, stderr).Failure("pose update: " + err.Error())
		return 1
	}
	run := instanceUpdate{root: root, force: force, localeFlag: localeFlag, locale: commandLocale}
	// One instant for the whole invocation: every date the update writes — a
	// policy stamp, a review spec, a request id — is the same whether it
	// applies or previews (spec pose-update-dry-run-reports-the-whole-update D2).
	now := core.SystemClock().Now()
	if dry {
		return previewUpdate(run, now, stdout, stderr)
	}
	return run.apply(posemodel.NativeFilesAt(now), stdout, stderr)
}

// instanceUpdate is one `pose update` of an instance by the running engine:
// everything after the binary self-update. It applies through native files
// and previews through a view, running the same steps either way, so a
// preview cannot drift from what the update does (spec
// pose-update-dry-run-reports-the-whole-update D2).
type instanceUpdate struct {
	root       string
	force      bool
	localeFlag string
	locale     cliLocale
}

func (u instanceUpdate) text(english, portuguese string) string {
	return cliText(u.locale, english, portuguese)
}

// apply runs the update through files; with a preview's files it writes
// nothing.
func (u instanceUpdate) apply(files posemodel.Files, stdout, stderr io.Writer) (result int) {
	defer func() {
		u.offerHistoryBaseline(files, stdout)
		if result == 0 {
			suggestDelegationUpdate(files, u.root, stdout)
		}
	}()
	reads := &updateReadView{Files: files, seen: map[string]bool{}}
	files = reads
	defer func() {
		for _, issue := range reads.issues {
			render(io.Discard, stderr).ContractLine("[WARN] update evaluation: " + issue)
		}
	}()
	root, force, localeFlag, commandLocale, text := u.root, u.force, u.localeFlag, u.locale, u.text
	if _, e := files.Stat(filepath.Join(root, ".git")); e != nil || posemodel.GitNotARepository(root) {
		writeContractLine(stderr, text("pose update: a git repository is required", "pose update: um repositório git é obrigatório"))
		return 1
	}
	poseDir := filepath.Join(root, ".pose")
	if fi, e := files.Lstat(poseDir); e != nil {
		fmt.Fprintln(stderr, text("pose update: .pose not found", "pose update: .pose não encontrado"))
		return 1
	} else if fi.Mode()&os.ModeSymlink != 0 {
		fmt.Fprintln(stderr, text("pose update: refusing to follow symlink at .pose", "pose update: recusando seguir symlink em .pose"))
		return 1
	}

	current := 0
	if b, e := files.ReadFile(filepath.Join(poseDir, "schema-version")); e == nil {
		current, e = strconv.Atoi(strings.TrimSpace(string(b)))
		if e != nil {
			fmt.Fprintln(stderr, text("pose update: invalid schema-version", "pose update: schema-version inválido"))
			return 1
		}
	}
	if current > posemodel.MaxInstanceSchemaVersion {
		fmt.Fprintf(stderr, text("pose update: instance v%d is newer than engine v%d; downgrade is unsupported\n", "pose update: instância v%d é mais recente que engine v%d; downgrade não é suportado\n"), current, posemodel.MaxInstanceSchemaVersion)
		return 1
	}

	// A layout-1 instance moves to the layout this engine writes when the
	// plan is unambiguous; otherwise the update stops and says what to
	// resolve (spec pose-instance-layout-migrator R3).
	if code := updateInstanceLayoutIn(files, root, stdout, stderr, text); code != 0 {
		return code
	}
	// The schema follows the layout the instance has after the migration:
	// layout 2 carries schema 2 (spec pose-instance-layout-switch R7).
	target := posemodel.InstanceSchemaVersion(root)
	if current < target {
		// Said by the update itself, so a preview shows the migration in the
		// update's words instead of describing it separately.
		render(stdout, stderr).ContractLine(fmt.Sprintf(text("[INFO] schema update: v%d -> v%d (001-baseline)", "[INFO] atualização de schema: v%d -> v%d (001-baseline)"), current, target))
	}

	// instanceDirs (init.go) is the same canonical directory contract
	// cmdInit seeds for a fresh install — reused here, not a hand-picked
	// subset of it, so a plain update never again leaves a directory
	// missing that install already guarantees. This hand-picked list used
	// to have only 4 of the 14 real directories, missing .pose/assessments
	// among others: an old instance's freshly-refreshed AGENTS.md already
	// references it, so `pose check --strict` failed with a broken
	// reference right after a `Result: SUCCESS` update (spec
	// pose-update-instance-directory-completeness).
	for _, rel := range instanceDirs {
		if e := ensureManagedDirSafeIn(files, root, rel); e != nil {
			fmt.Fprintf(stderr, "pose update: %v\n", e)
			return 1
		}
	}
	if e := writeAtomicIn(files, filepath.Join(poseDir, "schema-version"), []byte(fmt.Sprintf("%d\n", target)), 0o644); e != nil {
		fmt.Fprintln(stderr, e)
		return 1
	}

	// Managed manuals refresh on every update, not only under --force: the
	// merge keeps instance-owned sections, so there is nothing to protect by
	// skipping. Skipping was why canonical POSE.md/AGENTS.md changes never
	// reached an installed repository (spec pose-manual-distribution-merge).
	if !force {
		docLocale := localeFlag
		if docLocale == "" && commandLocale == localePtBR {
			docLocale = "pt-BR"
		}
		if e := refreshManagedDocsIn(files, root, docLocale, stdout, commandLocale); e != nil {
			fmt.Fprintf(stderr, text("pose update: refreshing managed docs: %v\n", "pose update: atualizando docs gerenciados: %v\n"), e)
			return 1
		}
		// Machinery refreshes on a plain update for the same reason the
		// manuals do: the whole-file contract backs up anything the instance
		// changed, so skipping protected nothing and only guaranteed drift
		// (spec pose-machinery-distribution-contract).
		machineryLog := func(english, portuguese string, a ...any) {
			fmt.Fprintf(stdout, "[INFO] "+text(english, portuguese)+"\n", a...)
		}
		dist := scaffold.Dist()
		if e := deliverMachineryIn(files, dist, root, machineryLocaleIn(files, dist, root, docLocale, docLocale != ""), false, false, stderr, machineryLog); e != nil {
			fmt.Fprintf(stderr, text("pose update: delivering machinery: %v\n", "pose update: entregando maquinário: %v\n"), e)
			return 1
		}
		// Config indexes, discovered module-metadata, policy and
		// review-profiles: seeded here too, not only under --force
		// (delegated to cmdInstall below) — every step is additive-only, so
		// a plain update has nothing to protect by skipping it, and skipping
		// it left older instances with docs referencing subsystems nothing
		// had actually seeded (spec
		// pose-upgrade-path-audit-fixes).
		seedAbsentInstanceConfigIn(files, dist, root, machineryLog)
	}

	if force {
		fmt.Fprintln(stdout, text("[INFO] refreshing scaffolds, rules, workflows and MCP config...", "[INFO] atualizando scaffolds, regras, workflows e configuração MCP..."))
		installArgs := []string{root, "--force"}
		if localeFlag != "" {
			installArgs = append(installArgs, "--locale", localeFlag)
		} else if commandLocale == localePtBR {
			installArgs = append(installArgs, "--locale", "pt-BR")
		}
		if code := installScaffold(files, installArgs, stdout, stderr, false); code != 0 {
			// Install has already said what it wrote and what failed; a failure
			// here is usually the instance's state after delivery, not the
			// refresh (spec pose-update-reports-what-it-delivered).
			fmt.Fprintln(stderr, text("pose update: the scaffold refresh did not finish cleanly — see above for what was written and what failed", "pose update: a atualização de scaffolds não terminou limpa — veja acima o que foi gravado e o que falhou"))
			return code
		}
	}

	// What this engine brings that the project has not decided becomes a
	// configuration-review spec with one decision request per capability
	// (spec pose-update-configuration-review); nothing is adopted here.
	reviewLocale := ""
	if machineryLocaleIn(files, scaffold.Dist(), root, "", false) == "pt-BR" {
		reviewLocale = "pt-BR"
	}
	if rel, opened, err := scaffoldConfigurationReviewIn(files, root, version.ReleaseBase(), reviewLocale, files.Now()); err != nil {
		render(stdout, stderr).ContractLine("[WARN] configuration review not written: " + err.Error())
		if p := files.Preview(); p != nil {
			p.Incomplete("configuration review: " + err.Error())
		}
	} else if len(opened) > 0 {
		// Named where the instance's layout keeps it, not in the layout-1
		// vocabulary it was written through (spec pose-instance-layout-switch
		// R1).
		rel = posemodel.ResolveInstanceRef(root, rel)
		if policy, err := posemodel.LoadActionPolicyIn(files, root); err == nil && len(policy.Roles["maintainer"]) == 0 {
			render(stdout, stderr).ContractLine("[WARN] " + text(
				"nobody holds the maintainer role these requests are addressed to; name its holder with `pose setup` before answering them",
				"ninguém tem o papel maintainer a que esses pedidos se dirigem; nomeie quem o tem com `pose setup` antes de respondê-los"))
		}
		render(stdout, stderr).ContractLine("[INFO] " + text(
			"configuration review: "+rel+" — "+strconv.Itoa(len(opened))+" decision request(s) for the maintainer role; nothing is adopted until they are answered",
			"revisão de configuração: "+rel+" — "+strconv.Itoa(len(opened))+" decision request(s) para o papel maintainer; nada é adotado até serem respondidos"))
		// Each request by what it asks, of whom, and what it recommends: the
		// line a preview shows for the request it would open (spec
		// pose-update-dry-run-reports-the-whole-update R1).
		for _, view := range opened {
			render(stdout, stderr).ContractLine(decisionRequestLine(view, text))
		}
	}
	// An update names what it brings that this project has not decided, so a
	// new capability is never left in limbo (spec pose-setup-command).
	pending, pendingErr := posemodel.CapabilitiesToReviewIn(files, root, version.ReleaseBase())
	if pendingErr != nil {
		render(stdout, stderr).ContractLine("[WARN] capability decisions not evaluated: " + pendingErr.Error())
		if p := files.Preview(); p != nil {
			p.Incomplete("capability decisions: " + pendingErr.Error())
		}
	}
	if len(pending) > 0 {
		ids := make([]string, 0, len(pending))
		for _, state := range pending {
			ids = append(ids, state.ID)
		}
		render(stdout, stderr).ContractLine(text("[INFO] ", "[INFO] ") + text(
			strconv.Itoa(len(pending))+" capability decision(s) pending since the last configuration review: "+strings.Join(ids, ", ")+" — `pose setup` shows each and asks",
			strconv.Itoa(len(pending))+" decisão(ões) de capacidade pendente(s) desde a última revisão de configuração: "+strings.Join(ids, ", ")+" — `pose setup` mostra cada uma e pergunta"))
	}
	if current == target && !force {
		if len(pending) == 0 && pendingErr == nil {
			fmt.Fprintf(stdout, text("[INFO] instance at schema v%d; manuals and machinery are current for engine %s.\n", "[INFO] instância no schema v%d; manuais e maquinário em dia para o motor %s.\n"), current, version.ReleaseBase())
		}
		return 0
	}

	fmt.Fprintf(stdout, text("Result: SUCCESS — POSE updated to engine v%s (schema v%d).\n", "Resultado: SUCESSO — POSE atualizado para engine v%s (schema v%d).\n"), version.Version, target)
	return 0
}

// updateReadView makes relevant read loss observable even in existing best-effort
// helpers. Missing optional inputs remain normal; other read failures prevent a
// complete preview. It carries the same explicit view through embedded methods.
type updateReadView struct {
	posemodel.Files
	mu     sync.Mutex
	seen   map[string]bool
	issues []string
}

// WritesNative: the view passes its writes to the files it wraps.
func (v *updateReadView) WritesNative() bool { return posemodel.IsNativeFiles(v.Files) }

func (v *updateReadView) observed(op, path string, err error) {
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return
	}
	issue := op + " " + path + ": " + err.Error()
	v.mu.Lock()
	if !v.seen[issue] {
		v.seen[issue] = true
		v.issues = append(v.issues, issue)
	}
	v.mu.Unlock()
	if p := v.Preview(); p != nil {
		p.Incomplete(issue)
	}
}
func (v *updateReadView) ReadFile(path string) ([]byte, error) {
	b, e := v.Files.ReadFile(path)
	v.observed("read", path, e)
	return b, e
}
func (v *updateReadView) ReadDir(path string) ([]fs.DirEntry, error) {
	b, e := v.Files.ReadDir(path)
	v.observed("list", path, e)
	return b, e
}
func (v *updateReadView) Open(path string) (fs.File, error) {
	b, e := v.Files.Open(path)
	v.observed("open", path, e)
	return b, e
}
func (v *updateReadView) Stat(path string) (fs.FileInfo, error) {
	b, e := v.Files.Stat(path)
	v.observed("stat", path, e)
	return b, e
}
func (v *updateReadView) Lstat(path string) (fs.FileInfo, error) {
	b, e := v.Files.Lstat(path)
	v.observed("lstat", path, e)
	return b, e
}
func (v *updateReadView) Readlink(path string) (string, error) {
	b, e := v.Files.Readlink(path)
	v.observed("readlink", path, e)
	return b, e
}
func (v *updateReadView) EvalSymlinks(path string) (string, error) {
	b, e := v.Files.EvalSymlinks(path)
	v.observed("resolve", path, e)
	return b, e
}

// effectFailure exposes best-effort failures without turning update into a
// transaction or changing which steps the native path continues to run.
func (v *updateReadView) effectFailure(op, path string, err error) error {
	if err == nil || errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrExist) {
		return err
	}
	issue := op + " " + path + ": " + err.Error()
	v.mu.Lock()
	if !v.seen[issue] {
		v.seen[issue] = true
		v.issues = append(v.issues, issue)
	}
	v.mu.Unlock()
	return err
}
func (v *updateReadView) WriteFile(path string, data []byte, perm fs.FileMode) error {
	return v.effectFailure("write", path, v.Files.WriteFile(path, data, perm))
}
func (v *updateReadView) CreateExclusive(path string, data []byte, perm fs.FileMode, sync bool) error {
	return v.effectFailure("create-exclusive", path, v.Files.CreateExclusive(path, data, perm, sync))
}
func (v *updateReadView) Publish(path string, data []byte, perm fs.FileMode, class string, expect posemodel.PublishExpectation) error {
	return v.effectFailure("publish", path, v.Files.Publish(path, data, perm, class, expect))
}
func (v *updateReadView) MkdirAll(path string, perm fs.FileMode) error {
	return v.effectFailure("mkdir-all", path, v.Files.MkdirAll(path, perm))
}
func (v *updateReadView) Mkdir(path string, perm fs.FileMode) error {
	return v.effectFailure("mkdir", path, v.Files.Mkdir(path, perm))
}
func (v *updateReadView) Remove(path string) error {
	return v.effectFailure("remove", path, v.Files.Remove(path))
}
func (v *updateReadView) RemoveAll(path string) error {
	return v.effectFailure("remove-all", path, v.Files.RemoveAll(path))
}
func (v *updateReadView) Symlink(target, path string) error {
	return v.effectFailure("symlink", path, v.Files.Symlink(target, path))
}

// updatePhaseFailure records lost evaluation in existing best-effort phases.
func updatePhaseFailure(files posemodel.Files, log func(string, string, ...any), phase string, err error) {
	if err == nil {
		return
	}
	if log != nil {
		log("warning: %s: %v", "aviso: %s: %v", phase, err)
	}
	if p := files.Preview(); p != nil {
		p.Incomplete(phase + ": " + err.Error())
	}
}

// decisionRequestLine names one configuration-review request as the update
// opens it: capability, the requirement it answers, what it asks, of whom and
// what it recommends.
func decisionRequestLine(view posemodel.ActionRequestView, text func(string, string) string) string {
	r := view.Request
	requirement := ""
	for _, target := range r.Targets {
		if target.Kind == "requirement" {
			requirement = " " + target.ID
		}
	}
	recipient := r.Recipient.Role
	if recipient == "" {
		recipient = r.Recipient.Principal
	}
	recommendation := text("no recommendation", "sem recomendação")
	if r.Recommend != "" {
		recommendation = text("recommends ", "recomenda ") + r.Recommend
	}
	return fmt.Sprintf(text("[INFO] decision request %s (capability %s, %s%s): %s — to role %s; %s", "[INFO] decision request %s (capacidade %s, %s%s): %s — para o papel %s; %s"),
		r.ID, reviewCapability(r), r.Origin, requirement, r.Question, recipient, recommendation)
}

// Release endpoints, as variables so a test can build a binary pointed at a
// local server with `-ldflags -X`. Deliberately not read from the environment:
// a runtime override of where an update downloads from is a supply-chain
// surface, and this seam exists to let a test run the download, replacement and
// handoff at all — the release workflow was the first thing that ever executed
// that path, and it failed there.
var (
	releaseAPIBase      = "https://api.github.com"
	releaseDownloadBase = "https://github.com"
)

// performSelfUpdate reports whether it replaced the executable on disk, so
// the caller can hand off to it: this process is still the old engine.
func performSelfUpdate(stdout, stderr io.Writer) (string, error) {
	execPath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("finding current binary path: %w", err)
	}
	execPath, err = filepath.EvalSymlinks(execPath)
	if err != nil {
		return "", fmt.Errorf("resolving binary symlink: %w", err)
	}

	fmt.Fprintf(stdout, "[INFO] checking latest release from github.com/%s...\n", releaseRepo)

	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/repos/%s/releases/latest", releaseAPIBase, releaseRepo), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "pose-cli/"+version.ReleaseBase())

	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(stdout, "[INFO] offline or network unreachable; skipping binary self-update: %v\n", err)
		return "", nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(stdout, "[INFO] GitHub release check returned status %d; skipping binary self-update\n", resp.StatusCode)
		return "", nil
	}

	var relData struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&relData); err != nil {
		return "", fmt.Errorf("parsing release JSON: %w", err)
	}

	latestVer := strings.TrimPrefix(relData.TagName, "v")
	currentVer := version.ReleaseBase()

	if latestVer == currentVer {
		fmt.Fprintf(stdout, "[INFO] pose binary is already at latest release (v%s)\n", latestVer)
		return "", nil
	}

	fmt.Fprintf(stdout, "[INFO] updating pose binary: v%s -> v%s...\n", currentVer, latestVer)
	goos := runtime.GOOS
	goarch := runtime.GOARCH

	assetName := fmt.Sprintf("pose_%s_%s_%s.tar.gz", latestVer, goos, goarch)
	if goos == "windows" {
		assetName = fmt.Sprintf("pose_%s_%s_%s.zip", latestVer, goos, goarch)
	}

	assetURL := fmt.Sprintf("%s/%s/releases/download/v%s/%s", releaseDownloadBase, releaseRepo, latestVer, assetName)
	fmt.Fprintf(stdout, "[INFO] downloading %s...\n", assetURL)

	assetResp, err := client.Get(assetURL)
	if err != nil || assetResp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("downloading release asset failed")
	}
	defer assetResp.Body.Close()

	tmpFile, err := os.CreateTemp("", "pose-update-*")
	if err != nil {
		return "", fmt.Errorf("creating temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := io.Copy(tmpFile, assetResp.Body); err != nil {
		tmpFile.Close()
		return "", fmt.Errorf("writing release archive: %w", err)
	}
	_ = tmpFile.Close()

	extractedBin, err := extractPoseBinary(tmpFile.Name(), goos)
	if err != nil {
		return "", fmt.Errorf("extracting pose binary: %w", err)
	}
	defer os.Remove(extractedBin)

	backupPath := execPath + ".old"
	_ = os.Remove(backupPath)
	if err := os.Rename(execPath, backupPath); err != nil {
		return "", fmt.Errorf("backing up current binary: %w", err)
	}

	if err := copyDiskFile(extractedBin, execPath, 0o755); err != nil {
		_ = os.Rename(backupPath, execPath)
		return "", fmt.Errorf("replacing binary: %w", err)
	}
	_ = os.Remove(backupPath)

	fmt.Fprintf(stdout, "[INFO] pose binary updated successfully to v%s at %s\n", latestVer, execPath)
	// The path the new binary was written to, not one re-resolved later: this
	// process renamed itself out of the way, and on Linux os.Executable()
	// afterwards resolves through /proc/self/exe to that removed `.old` name.
	return execPath, nil
}

// runSelfUpdatedBinary re-runs `pose update` from the executable that was just
// replaced, so migrations shipped with the new engine apply on the update that
// delivers it rather than the one after.
func runSelfUpdatedBinary(execPath string, args []string, stdout, stderr io.Writer, text func(english, portuguese string) string) int {
	forwarded := append([]string{"update", "--no-self"}, args...)
	cmd := core.SystemProcesses().NewProcess(execPath, forwarded...)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.Stdin = os.Stdin
	if err := core.SystemProcesses().Run(cmd); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode()
		}
		fmt.Fprintf(stderr, text("[WARN] running the updated binary: %v\n", "[WARN] executando o binário atualizado: %v\n"), err)
		return 1
	}
	return 0
}

func extractPoseBinary(archivePath, goos string) (string, error) {
	if strings.HasSuffix(archivePath, ".zip") || goos == "windows" {
		r, err := zip.OpenReader(archivePath)
		if err != nil {
			return "", err
		}
		defer r.Close()
		for _, f := range r.File {
			if f.Name == "pose" || f.Name == "pose.exe" {
				rc, err := f.Open()
				if err != nil {
					return "", err
				}
				tmp, err := os.CreateTemp("", "pose-bin-*")
				if err != nil {
					rc.Close()
					return "", err
				}
				_, err = io.Copy(tmp, rc)
				rc.Close()
				tmp.Close()
				return tmp.Name(), err
			}
		}
		return "", fmt.Errorf("pose binary not found in zip archive")
	}

	f, err := os.Open(archivePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		if filepath.Base(header.Name) == "pose" || filepath.Base(header.Name) == "pose.exe" {
			tmp, err := os.CreateTemp("", "pose-bin-*")
			if err != nil {
				return "", err
			}
			if _, err := io.Copy(tmp, tr); err != nil {
				tmp.Close()
				_ = os.Remove(tmp.Name())
				return "", err
			}
			tmp.Close()
			return tmp.Name(), nil
		}
	}
	return "", fmt.Errorf("pose binary not found in tar.gz archive")
}

func copyDiskFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// ensureManagedDirSafe creates root/rel like os.MkdirAll, but first Lstat's
// the target and every already-existing ancestor under root: if any of them
// is a symlink, the upgrade refuses rather than silently writing through an
// instance-controlled escape (spec pose-upgrade-compatibility-lab).
func ensureManagedDirSafeIn(files posemodel.Files, root, rel string) error {
	full := filepath.Join(root, filepath.FromSlash(rel))
	if fi, err := files.Lstat(full); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to follow symlink at %s", rel)
		}
		return nil
	}
	for dir := filepath.Dir(full); len(dir) > len(root) && strings.HasPrefix(dir, root); dir = filepath.Dir(dir) {
		if fi, err := files.Lstat(dir); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			relDir, _ := filepath.Rel(root, dir)
			return fmt.Errorf("refusing to follow symlink at %s", filepath.ToSlash(relDir))
		}
	}
	return files.MkdirAll(full, 0o755)
}

// ensureManagedDirSafe reads and writes the filesystem directly; ensureManagedDirSafeIn takes the
// operation's files.
func ensureManagedDirSafe(root, rel string) error {
	return ensureManagedDirSafeIn(posemodel.NativeFiles(), root, rel)
}

func cmdKnowledgeHousekeeping(root string, args []string, stdout, stderr io.Writer) int {
	return knowledgeHousekeepingAt(root, args, stdout, stderr, core.SystemClock().Now().UTC())
}
func knowledgeHousekeepingAt(root string, args []string, stdout, stderr io.Writer, now time.Time) int {
	mode := "list-expired"
	apply := false
	if len(args) > 0 {
		mode = args[0]
		args = args[1:]
	}
	for _, a := range args {
		if a == "--apply" {
			apply = true
		} else if a == "--dry-run" {
			apply = false
		} else {
			return usageError(stderr, "Usage: pose knowledge-housekeeping <list-expired|archive-expired|purge-archived> [--dry-run|--apply]")
		}
	}
	if mode != "list-expired" && mode != "archive-expired" && mode != "purge-archived" {
		return usageError(stderr, "Usage: pose knowledge-housekeeping <list-expired|archive-expired|purge-archived> [--dry-run|--apply]")
	}
	base := posemodel.InstancePath(root, "knowledge")
	dir := base
	if mode == "purge-archived" {
		dir = filepath.Join(base, "archive")
	}

	entries, _ := os.ReadDir(dir)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || strings.EqualFold(e.Name(), "README.md") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		// Only a regular file, read bounded through a handle that never
		// waits on a FIFO: a stray object in the folder stalls neither the
		// archive nor the purge (batch round 40, knowledge Read10).
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		// Only its frontmatter is read, streamed through its closing line:
		// a large note is judged like any other, and one that cannot be
		// read is said, not skipped in silence (batch round 41, knowledge
		// Size11).
		raw, err := posemodel.ReadRegularFrontmatter(path, info)
		if err != nil {
			render(stderr, stderr).ContractLine(fmt.Sprintf("SKIPPED|%s|it cannot be read: %v", path, err))
			continue
		}
		fm, err := parseFlatFrontmatter(raw)
		if err != nil {
			continue
		}
		expires, err := time.Parse("2006-01-02", fm["expires_at"])
		if err != nil || !expires.Before(now) {
			continue
		}
		if mode == "list-expired" {
			fmt.Fprintf(stdout, "%s|%s\n", path, fm["expires_at"])
			continue
		}
		if mode == "purge-archived" && expires.AddDate(0, 0, 180).After(now) {
			continue
		}
		if mode == "archive-expired" {
			target := filepath.Join(base, "archive", e.Name())
			if apply {
				err = archiveRecorded(root, path, target, "knowledge-archive")
				if err == nil {
					fmt.Fprintf(stdout, "ARCHIVED|%s|%s|%s\n", path, target, fm["expires_at"])
				}
			} else {
				fmt.Fprintf(stdout, "DRY-RUN ARCHIVE|%s|%s|%s\n", path, target, fm["expires_at"])
			}
		} else {
			// An archived file the relocation journal resolves a recorded
			// path to is kept: purging it would leave sealed evidence citing
			// bytes that no longer exist.
			// Judged by this object and its expiry: the removal claims
			// it under the lock and asks both again (batch round 40,
			// knowledge Expiry10).
			// The object judged is the one read above: a note gone or
			// replaced since is never removed by name (batch round 41,
			// knowledge Identity11).
			judged := info
			eligible := func(content []byte) bool {
				fm, perr := parseFlatFrontmatter(content)
				if perr != nil {
					return false
				}
				expires, perr := time.Parse("2006-01-02", fm["expires_at"])
				return perr == nil && expires.Before(now) && !expires.AddDate(0, 0, 180).After(now)
			}
			label, note := purgeLabelIf(root, path, apply, &err, judged, eligible)
			fmt.Fprintf(stdout, "%s|%s|%s%s\n", label, path, fm["expires_at"], note)
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	return 0
}

// archiveRecorded moves an expired artifact into its archive and records
// the move in the relocation journal, so sealed evidence that cites the old
// path still resolves it; a move that cannot be recorded is undone (spec
// pose-knowledge-archive-records-its-moves).
//
// The move and its rollback run under the archive lock the purge takes too,
// so a purge never sees a moved file before its entry exists (batch round
// 31, Race); both renames are confined to the project root, so a linked
// archive directory cannot take them outside it (Escape); and neither
// replaces a file already at its target: the move is one exclusive rename
// that fails on an occupied name, never a link then a removal, which a
// save of the source in between would lose (Overwrite; batch round 33,
// N1503; batch round 40, knowledge Comment10).
func archiveRecorded(root, from, to, operation string) error {
	return archiveRecordedChecked(root, from, to, operation, "", nil)
}

func archiveRecordedChecked(root, from, to, operation, want string, check func() error) error {
	recordable, err := posemodel.RelocationRecordable(root)
	if err != nil {
		return fmt.Errorf("%s: the move cannot be recorded (%w); nothing was moved", from, err)
	}
	// A move with no record would be purgeable and its old path would no
	// longer resolve: outside Git, or before the first commit, the archive
	// is refused before anything moves (batch round 32, N3).
	if !recordable {
		return fmt.Errorf("%s: the move cannot be recorded outside Git or before the first commit; nothing was moved", from)
	}
	relFrom, err := projectRel(root, from)
	if err != nil {
		return err
	}
	relTo, err := projectRel(root, to)
	if err != nil {
		return err
	}
	// The journal is JSON: a name that is not UTF-8 would be recorded with
	// its invalid bytes replaced while its entry is named by the original
	// ones, and the next read would refuse the journal (batch round 34,
	// knowledge Encoding4).
	for _, rel := range []string{relFrom, relTo} {
		if !utf8.ValidString(rel) {
			return fmt.Errorf("%s: its path is not valid UTF-8, which the move journal cannot record; nothing was moved", strings.ToValidUTF8(from, "\uFFFD"))
		}
		// A path the resolver refuses, such as one with brackets, would
		// be journaled and then never resolve (batch round 37, knowledge
		// Rollback7).
		if err := posemodel.ValidateArtifactPathSyntax(rel); err != nil {
			return fmt.Errorf("%s: %v, which the move journal cannot resolve; nothing was moved", from, err)
		}
	}
	release, err := lockKnowledgeArchive(root)
	if err != nil {
		return fmt.Errorf("%s: %w; nothing was moved", from, err)
	}
	defer release()
	if check != nil {
		if err := check(); err != nil {
			return err
		}
	}
	archive, err := posemodel.OpenInstanceDir(root, pathpkg.Dir(relTo), true)
	if err != nil {
		return err
	}
	archive.Close()

	// A linked directory on either side would journal the move under an
	// alias the purge does not resolve: the archive is refused (batch round
	// 33, N1).
	for _, p := range []string{from, to} {
		if linked := linkedArchiveParent(root, p); linked != "" {
			return fmt.Errorf("%s: its directory %s is a link or cannot be read; nothing was moved", from, linked)
		}
	}
	project, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer project.Close()
	if betweenArchiveCheckAndMove != nil {
		betweenArchiveCheckAndMove()
	}
	// The guard stands from before the move until it is recorded or
	// undone; only an original left unjournaled at the archive's name keeps
	// it (batch round 41, knowledge Protection11).
	// The move writes it through the directory it moves into, and removes
	// it on any failure before the move (batch round 42, knowledge Guard12
	// and Retry12).
	guard := pathpkg.Join(pathpkg.Dir(relTo), archiveGuardName(pathpkg.Base(relTo)))
	// Both parents stay pinned through the move and its undo: a parent
	// replaced by a link after the check above is refused, not followed
	// (batch round 34, Move4).
	if check != nil {
		if err := check(); err != nil {
			return err
		}
	}
	move, err := moveArchive(project, relFrom, relTo, guard)
	var guardErr *archiveGuardError
	if errors.As(err, &guardErr) {
		if errors.Is(guardErr.err, fs.ErrExist) {
			return fmt.Errorf("%s: an earlier move to %s was never recorded nor undone, as %s says; nothing was moved", from, relTo, guard)
		}
		return fmt.Errorf("%s: its purge guard %s cannot be written (%v); nothing was moved", from, guard, guardErr.err)
	}
	if err != nil && move.undo == nil {
		return fmt.Errorf("%s: %w; nothing was moved", from, err)
	}
	if move.release != nil {
		defer move.release()
	}
	// Removed before the directories are released, through the one the
	// move reached.
	keepGuard := false
	defer func() {
		if !keepGuard && move.unguard != nil {
			_ = move.unguard()
		}
	}()
	// An original left in the archive with no journal entry is renamed out
	// of what a purge reads, while it is still the object moved (batch
	// round 40, knowledge Long10).
	keepUnjournaled := func() string {
		if move.held == nil || move.keep == nil || move.held() != nil {
			keepGuard = true
			return "; if it still lies at " + relTo + ", it has no journal entry, and " + guard + " keeps it from any purge: move it out of the archive, then remove that guard"
		}
		// Renamed through the directory the move reached, and checked to be
		// the moved object there, before its guard goes: an archive rotated
		// meanwhile keeps a namesake in its new directory untouched (batch
		// round 43, knowledge Rotate13).
		kept := pathpkg.Join(pathpkg.Dir(relTo), archiveKeptName(pathpkg.Base(relTo)))
		if err := move.keep(pathpkg.Base(kept)); err != nil {
			keepGuard = true
			return "; it lies at " + relTo + " with no journal entry (" + err.Error() + "), and " + guard + " keeps it from any purge: move it out of the archive, then remove that guard"
		}
		return "; it was kept at " + kept + ", which no purge takes"
	}
	// Where an undo put the original back, said whenever an undo is: a
	// save made in its place sends it beside, under a recovery name (batch
	// round 40, knowledge Where10).
	undoneWhere := func() string {
		if move.landed != nil && move.landed() != "" && move.landed() != relFrom {
			return " to " + move.landed() + ", beside the file saved in its place"
		}
		return ""
	}
	undone := func(err error) error {
		if back := move.undo(); back != nil {
			return fmt.Errorf("%s: %v; the move could not be undone: %v%s", from, err, back, keepUnjournaled())
		}
		return fmt.Errorf("%s: %v; the move was undone%s", from, err, undoneWhere())
	}
	if err != nil {
		return undone(err)
	}
	if want != "" && move.digest != want {
		return undone(errors.New("archive object changed during cleanup"))
	}
	if afterArchiveMove != nil {
		afterArchiveMove()
	}
	// The journal names the paths: they still reach the moved file through
	// no link, or the move is undone.
	for _, p := range []string{from, to} {
		if linked := linkedArchiveParent(root, p); linked != "" {
			return undone(fmt.Errorf("its directory %s became a link or cannot be read", linked))
		}
	}
	// The journal records the moved object's own content, read through the
	// descriptor held since before the move, never what the destination's
	// name holds by then (batch round 35, knowledge Identity5).
	store := posemodel.Store{Root: root}
	var retract func() error
	if move.digest != "" {
		_, retract, err = posemodel.Evidence(store).RecordRelocationOfDigest(relFrom, relTo, operation, move.digest)
	} else {
		_, retract, err = posemodel.Evidence(store).RecordRelocationUndoable(relFrom, relTo, operation, false)
	}
	if err != nil {
		return undone(err)
	}
	if betweenArchiveRecordAndCheck != nil {
		betweenArchiveRecordAndCheck()
	}
	// The destination still holds the moved object once the entry is
	// published, or the entry is retracted: a replacement would be resolved
	// under the old path.
	// The original is moved back before its entry is retracted, and the
	// entry stays when it cannot be: unjournaled in the archive, the note's
	// only copy would be left to a purge (batch round 39, knowledge Save9
	// and Windows9).
	undoThenRetract := func(why error) error {
		if back := move.undo(); back != nil {
			return fmt.Errorf("%s: %v; the move could not be undone (%v), so its journal entry stays", from, why, back)
		}
		where := undoneWhere()
		if rerr := retract(); rerr != nil {
			return fmt.Errorf("%s: %v; the move was undone%s, and its journal entry could not be retracted: %v", from, why, where, rerr)
		}
		return fmt.Errorf("%s: %v; its journal entry was retracted and the move undone%s", from, why, where)
	}
	if move.stillMoved != nil {
		if err := move.stillMoved(); err != nil {
			// An equivalent entry already there gives no retraction: it
			// stays, and the message says so (batch round 36, knowledge
			// Retract6).
			if retract == nil {
				return fmt.Errorf("%s: %v; an equivalent journal entry was already there and stays, and the replacement is left in place", from, err)
			}
			// The same object only touched since it was hashed is the
			// note's only copy: it is moved back (batch round 38,
			// knowledge InPlace8).
			if move.held != nil {
				switch held := move.held(); {
				case held == nil:
					return undoThenRetract(err)
				case !errors.Is(held, errArchiveReplaced):
					// What cannot be inspected keeps its protection
					// (batch round 40, knowledge Access10).
					return fmt.Errorf("%s: %v; %v, so its journal entry stays", from, err, held)
				}
			} else if !errors.Is(err, errArchiveReplaced) {
				return fmt.Errorf("%s: %v; its journal entry stays", from, err)
			}
			if rerr := retract(); rerr != nil {
				return fmt.Errorf("%s: %v; its journal entry could not be retracted: %v", from, err, rerr)
			}
			return fmt.Errorf("%s: %v; its journal entry was retracted and the replacement left in place", from, err)
		}
	}
	// The published entry must resolve, by path and content, to where the
	// file was moved: a destination directory renamed aside and recreated
	// leaves the pinned one passing while the path holds nothing (batch
	// round 36, knowledge Directory6).
	if beforeArchiveResolve != nil {
		beforeArchiveResolve()
	}
	if resolved, err := posemodel.Evidence(store).ResolveRelocatedPath(relFrom); err != nil || resolved != relTo {
		why := err
		if why == nil {
			why = fmt.Errorf("its journal resolves it to %s", resolved)
		}
		if retract == nil {
			return fmt.Errorf("%s: %v; an equivalent journal entry was already there and stays", from, why)
		}
		// The moved file is moved back while it is still the object
		// moved, so its only copy is not left to a purge (batch round 37,
		// knowledge Rollback7).
		if move.held == nil {
			return undoThenRetract(why)
		}
		switch held := move.held(); {
		case held == nil:
			return undoThenRetract(why)
		case !errors.Is(held, errArchiveReplaced):
			return fmt.Errorf("%s: %v; %v, so its journal entry stays", from, why, held)
		}
		if rerr := retract(); rerr != nil {
			return fmt.Errorf("%s: %v; its journal entry could not be retracted: %v", from, why, rerr)
		}
		return fmt.Errorf("%s: %v; its journal entry was retracted", from, why)
	}
	return nil
}

// afterArchiveMove is a test seam run once the file moved and before its
// entry is published.
var afterArchiveMove func()

// beforeArchiveResolve is a test seam run once the destination was checked
// and before the published entry is resolved.
var beforeArchiveResolve func()

// betweenArchiveRecordAndCheck is a test seam run after the move is
// journaled and before the destination is checked again.
var betweenArchiveRecordAndCheck func()

// betweenArchiveCheckAndMove is a test seam run after the parents are
// checked and before the move.
var betweenArchiveCheckAndMove func()

// portableArchiveMove is moveNoReplace with its undo by name.
//
// The moved object is bound by its identity, read through an opened handle,
// on every platform: the source is claimed under a private name and
// checked before it goes on, its destination is checked after the move,
// its content is hashed through a handle opened on the destination and
// checked to be the same object, and the undo claims the destination's
// name before it moves anything back (batch round 36, knowledge Portable6,
// Source6 and Undo6).
func portableArchiveMove(project *os.Root, from, to, guard string) (archiveMove, error) {
	source, err := regularIdentity(project, from)
	if err != nil {
		return archiveMove{}, err
	}
	var unguard func() error
	if guard != "" {
		f, err := project.OpenFile(guard, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return archiveMove{}, &archiveGuardError{guard: guard, err: err}
		}
		remove := func() error { return project.Remove(guard) }
		if err := fillArchiveGuard(f, from, remove); err != nil {
			return archiveMove{}, &archiveGuardError{guard: guard, err: err}
		}
		unguard = remove
		if afterArchiveGuard != nil {
			afterArchiveGuard()
		}
	}
	// Nothing moved, the guard goes with the failure.
	unmoved := func(err error) (archiveMove, error) {
		if unguard != nil {
			_ = unguard()
		}
		return archiveMove{}, err
	}
	if archiveBeforeClaim != nil {
		archiveBeforeClaim()
	}
	claim := pathpkg.Join(pathpkg.Dir(from), archiveClaimName(pathpkg.Base(from)))
	if err := renameNoReplace(project, from, claim); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return unmoved(fmt.Errorf("%s already exists: it is never replaced", claim))
		}
		return unmoved(err)
	}
	putBack := func(why error) error {
		if back := renameNoReplace(project, claim, from); back != nil {
			return fmt.Errorf("%v, and it could not be put back from %s: %v", why, claim, back)
		}
		return why
	}
	if claimed, err := regularIdentity(project, claim); err != nil || !os.SameFile(claimed, source) {
		return unmoved(putBack(fmt.Errorf("%s was replaced while it was archived; the replacement was put back", from)))
	}
	if err := renameNoReplace(project, claim, to); err != nil {
		if errors.Is(err, fs.ErrExist) {
			err = fmt.Errorf("%s already exists: it is never replaced", to)
		}
		return unmoved(putBack(err))
	}
	landed := ""
	undo := func() error {
		c := pathpkg.Join(pathpkg.Dir(to), archiveClaimName(pathpkg.Base(to)))
		if err := renameNoReplace(project, to, c); err != nil {
			return err
		}
		if now, err := regularIdentity(project, c); err != nil || !os.SameFile(now, source) {
			if back := renameNoReplace(project, c, to); back != nil {
				return fmt.Errorf("%s no longer holds the archived file: another writer replaced it, and what replaced it could not be put back and is left at %s (%v)", to, c, back)
			}
			return fmt.Errorf("%s no longer holds the archived file: another writer replaced it", to)
		}
		if err := renameNoReplace(project, c, from); err != nil {
			// A save recreated the source: the original goes beside it
			// under a recovery name (batch round 39, knowledge Save9).
			if _, lerr := project.Lstat(from); lerr == nil {
				r := pathpkg.Join(pathpkg.Dir(from), archiveRecoveryName(pathpkg.Base(from)))
				rerr := renameNoReplace(project, c, r)
				if rerr == nil {
					landed = r
					return nil
				}
				// Both names said, not only the first (batch round 39,
				// knowledge Recovery9).
				err = fmt.Errorf("%s is taken (%v), and so is the recovery name %s (%v)", from, err, r, rerr)
			}
			if beforeArchiveRestore != nil {
				beforeArchiveRestore()
			}
			if back := renameNoReplace(project, c, to); back != nil {
				return fmt.Errorf("%v; the original could not be put back at %s either and is left at %s (%v)", err, to, c, back)
			}
			return err
		}
		landed = from
		return nil
	}
	if moved, err := regularIdentity(project, to); err != nil || !os.SameFile(moved, source) {
		return archiveMove{undo: undo, release: func() {}, unguard: unguard}, fmt.Errorf("the move landed on another object")
	}
	digest, hashed, err := digestIdentity(project, to, source)
	if err != nil {
		return archiveMove{undo: undo, release: func() {}, unguard: unguard}, err
	}
	stillMoved := func() error {
		if err := heldIn(project, to, source); err != nil {
			return err
		}
		now, err := regularIdentity(project, to)
		if err != nil {
			return err
		}
		if now.Size() != hashed.Size() || !now.ModTime().Equal(hashed.ModTime()) {
			return fmt.Errorf("%s was written to after it was archived", to)
		}
		return nil
	}
	held := func() error { return heldIn(project, to, source) }
	keep := func(kept string) error {
		k := pathpkg.Join(pathpkg.Dir(to), kept)
		if err := renameNoReplace(project, to, k); err != nil {
			return err
		}
		if now, err := regularIdentity(project, k); err != nil || !os.SameFile(now, source) {
			why := fmt.Errorf("%s no longer holds the archived file: another writer replaced it", to)
			if back := renameNoReplace(project, k, to); back != nil {
				return fmt.Errorf("%v; what was there could not be put back and is left at %s (%v)", why, k, back)
			}
			return why
		}
		return nil
	}
	return archiveMove{undo: undo, release: func() {}, unguard: unguard, digest: digest, stillMoved: stillMoved, held: held, landed: func() string { return landed }, keep: keep}, nil
}

// errArchiveReplaced marks a destination proven to hold another object
// than the one archived. Any other failure to inspect it proves nothing:
// the moved file may still be there, the note's only copy, so its journal
// entry stays (batch round 40, knowledge Access10).
var errArchiveReplaced = errors.New("the archived file was replaced")

// heldIn says whether to, in project, still is source: nil when it is, an
// error wrapping errArchiveReplaced when another object is proven there,
// and any other error when it cannot be inspected.
func heldIn(project *os.Root, to string, source os.FileInfo) error {
	now, err := regularIdentity(project, to)
	if err != nil {
		return fmt.Errorf("%s cannot be inspected: %v", to, err)
	}
	if !os.SameFile(now, source) {
		return fmt.Errorf("%s no longer holds the archived file: another writer replaced it: %w", to, errArchiveReplaced)
	}
	return nil
}

// archiveRecoveryName is the name beside its source an undone archive
// takes when a save recreated the source: the note's stem, a recovery
// mark and its extension, so it stays a note of the same kind (batch round
// 39, knowledge Save9).
func archiveRecoveryName(name string) string {
	ext := pathpkg.Ext(name)
	if len(ext) > 16 {
		ext = ""
	}
	return boundedArchiveName(strings.TrimSuffix(name, ext), ".recovered-"+archiveNameToken(), ext)
}

// archiveKeptName is the name an original that could not be moved back
// keeps in the archive while it has no journal entry: it does not end in
// .md, so no purge takes it for a stale report or an expired note (batch
// round 40, knowledge Long10).
func archiveKeptName(name string) string {
	return boundedArchiveName(name, ".unjournaled-"+archiveNameToken(), "")
}

// archiveNameMax is the longest name a directory entry may have on the
// file systems the engine runs on, in bytes.
const archiveNameMax = 255

// boundedArchiveName joins stem, mark and ext, cutting the stem, at a
// whole character, so the name fits archiveNameMax: a source with a name
// near the limit still has a recovery name (batch round 40, knowledge
// Long10).
func boundedArchiveName(stem, mark, ext string) string {
	if room := archiveNameMax - len(mark) - len(ext); len(stem) > room {
		if room < 0 {
			room = 0
		}
		stem = stem[:room]
		for stem != "" && !utf8.ValidString(stem) {
			stem = stem[:len(stem)-1]
		}
	}
	return stem + mark + ext
}

// archiveNameToken is the random part of a recovery or kept name.
func archiveNameToken() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%08x", uint32(core.SystemClock().Now().UnixNano()))
	}
	return hex.EncodeToString(b[:])
}

// archiveDigestMaxBytes bounds the archived content hashed, as the journal
// bounds a relocated file.
const archiveDigestMaxBytes = 256 << 20

// archiveBeforeClaim is a test seam run after the source's identity is
// taken and before it is claimed.
var archiveBeforeClaim func()

// archiveClaimName is a private name beside name, which no writer uses.
//
// Its length is fixed whatever name's is: a claim name built on a long name
// would exceed NAME_MAX where name itself fits (batch round 37, knowledge
// Length7).
func archiveClaimName(name string) string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf(".pose-archiving-%016x", uint64(core.SystemClock().Now().UnixNano()))
	}
	return ".pose-archiving-" + hex.EncodeToString(b[:])
}

// regularIdentity is name's identity, read through a handle opened on it,
// which must be a regular file that is not a link.
func regularIdentity(project *os.Root, name string) (os.FileInfo, error) {
	info, err := project.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	// Opened without blocking: a FIFO put at the name after the check
	// never stalls the archive's lock holder, and is refused by its type
	// (batch round 39, knowledge Open9).
	f, err := project.OpenFile(name, os.O_RDONLY|manifestOpenFlags, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !opened.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	return opened, nil
}

// digestIdentity hashes name through a handle checked to be want, and
// returns the handle's identity once hashed.
func digestIdentity(project *os.Root, name string, want os.FileInfo) (string, os.FileInfo, error) {
	f, err := project.OpenFile(name, os.O_RDONLY|manifestOpenFlags, 0)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(opened, want) {
		return "", nil, fmt.Errorf("%s no longer holds the archived file", name)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, archiveDigestMaxBytes+1))
	if err == nil && n > archiveDigestMaxBytes {
		err = fmt.Errorf("%s exceeds %d bytes", name, archiveDigestMaxBytes)
	}
	if err != nil {
		return "", nil, err
	}
	hashed, err := f.Stat()
	if err != nil {
		return "", nil, err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), hashed, nil
}

// projectRel is path relative to root, slash-separated, refusing one that
// leaves it.
func projectRel(root, path string) (string, error) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("%s is outside the project", path)
	}
	return filepath.ToSlash(rel), nil
}

// moveNoReplace moves from to to inside project in one exclusive step: the
// file is moved, not linked then removed, so a save of the source in
// between is never deleted, and an occupied destination is never replaced
// (batch round 33, N4).
func moveNoReplace(project *os.Root, from, to string) error {
	if info, err := project.Lstat(from); err != nil {
		return err
	} else if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", from)
	}
	if err := renameNoReplace(project, from, to); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s already exists: it is never replaced", to)
		}
		return err
	}
	return nil
}

// lockKnowledgeArchive takes the lock the archive moves and the purges of
// one project share.
// The lock lives in the instance cache, which Git ignores: a purge or an
// archive move leaves no untracked file in the checkout (batch round 32,
// N9).
func lockKnowledgeArchive(root string) (func(), error) {
	cache, err := posemodel.EnsureInstanceCache(root)
	if err != nil {
		return nil, err
	}
	return posemodel.LockFileAt(filepath.Join(cache, "knowledge-archive.lock"), "the archive lock")
}

// purgeLabelIf is purgeLabel for the object judged, when given: under the
// lock the file is first claimed under a private name, then checked to be
// that object, unchanged, and, with eligible, still eligible by its own
// bytes; otherwise it goes back, and is kept (batch round 40, knowledge
// Expiry10).
func purgeLabelIf(root, path string, apply bool, err *error, judged os.FileInfo, eligible func([]byte) bool) (label, note string) {
	if linked := linkedArchiveParent(root, path); linked != "" {
		return "KEPT", "|its directory " + linked + " is a link or cannot be read, so the journal cannot be checked against the path removed"
	}
	if guard, held := archiveGuarded(path); held {
		return "KEPT", "|its move was never recorded nor undone, as " + guard + " says; once its journal entry is repaired, or it is moved out of the archive, remove that guard"
	}
	if !apply {
		if held, why := journaled(root, path); held {
			return "KEPT", "|" + why
		}
		return "DRY-RUN PURGE", ""
	}
	if beforePurgeLock != nil {
		beforePurgeLock()
	}
	release, lerr := lockKnowledgeArchive(root)
	if lerr != nil {
		*err = lerr
		return "KEPT", "|the archive lock could not be taken"
	}
	defer release()
	if linked := linkedArchiveParent(root, path); linked != "" {
		return "KEPT", "|its directory " + linked + " is a link or cannot be read, so the journal cannot be checked against the path removed"
	}
	if held, why := journaled(root, path); held {
		return "KEPT", "|" + why
	}
	if guard, held := archiveGuarded(path); held {
		return "KEPT", "|its move was never recorded nor undone, as " + guard + " says; once its journal entry is repaired, or it is moved out of the archive, remove that guard"
	}
	rel, rerr := projectRel(root, path)
	if rerr != nil {
		*err = rerr
		return "KEPT", "|it is outside the project"
	}
	// The removal goes through the archive directory opened one component
	// at a time without following a link: a parent swapped for a link after
	// the check above refuses the open instead of redirecting the removal
	// (batch round 33, N2).
	dir, oerr := posemodel.OpenInstanceDir(root, pathpkg.Dir(rel), false)
	if oerr != nil {
		*err = oerr
		return "KEPT", "|its directory cannot be opened without following a link"
	}
	defer dir.Close()
	if judged == nil {
		return "KEPT", "|it was not judged as one object"
	}
	// The claim moves inside the project root, whose parents the one-step
	// rename opens without following a link.
	project, perr := os.OpenRoot(root)
	if perr != nil {
		*err = perr
		return "KEPT", "|the project cannot be opened"
	}
	defer project.Close()
	return purgeClaimed(project, rel, err, judged, eligible)
}

// archiveGuardName is the purge guard of an archived name: a fixed-length
// name a purge never lists, written before a move into the archive and
// removed once the move is recorded or undone, so an original an
// interrupted or failed move leaves unjournaled in the archive is never
// purged (batch round 41, knowledge Protection11).
func archiveGuardName(base string) string {
	sum := sha256.Sum256([]byte(base))
	return ".pose-purge-guard-" + hex.EncodeToString(sum[:16])
}

// archiveGuarded reports the guard of path, when one stands or cannot be
// checked.
func archiveGuarded(path string) (string, bool) {
	guard := filepath.Join(filepath.Dir(path), archiveGuardName(filepath.Base(path)))
	_, err := os.Lstat(guard)
	return guard, !errors.Is(err, fs.ErrNotExist)
}

// archiveGuardError is a purge guard that could not be written: nothing
// was moved.
type archiveGuardError struct {
	guard string
	err   error
}

func (e *archiveGuardError) Error() string { return e.guard + ": " + e.err.Error() }
func (e *archiveGuardError) Unwrap() error { return e.err }

// beforeArchiveGuardFill is a test seam run on a guard just created,
// before it is written; afterArchiveGuard once it stands.
var (
	beforeArchiveGuardFill func(*os.File)
	afterArchiveGuard      func()
)

// fillArchiveGuard writes and syncs the guard f, just created. A guard
// that cannot be written goes through remove: it would refuse every later
// move to the same name as an earlier one never recorded (batch round 42,
// knowledge Retry12).
func fillArchiveGuard(f *os.File, from string, remove func() error) error {
	if beforeArchiveGuardFill != nil {
		beforeArchiveGuardFill(f)
	}
	_, err := f.Write([]byte("moving from " + from + "\n"))
	if serr := f.Sync(); err == nil {
		err = serr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		return nil
	}
	if rerr := remove(); rerr != nil {
		return fmt.Errorf("%v, and the guard could not be removed (%v): remove it before the next archive", err, rerr)
	}
	return err
}

// beforeArchiveRestore is a test seam run before an undo that could not
// move the original out puts it back at the archive's name.
var beforeArchiveRestore func()

// beforePurgeLock is a test seam run once a purge candidate was judged and
// before the archive lock is taken.
var beforePurgeLock func()

// purgeClaimed removes name from dir only as the object judged: it is
// claimed under a private name, which no save writes, and checked there.
func purgeClaimed(dir *os.Root, name string, err *error, judged os.FileInfo, eligible func([]byte) bool) (label, note string) {
	claim := pathpkg.Join(pathpkg.Dir(name), archiveClaimName(pathpkg.Base(name)))
	if cerr := renameNoReplace(dir, name, claim); cerr != nil {
		*err = cerr
		return "KEPT", "|it could not be claimed for its removal"
	}
	keep := func(why string) (string, string) {
		if perr := renameNoReplace(dir, claim, name); perr != nil {
			r := pathpkg.Join(pathpkg.Dir(name), archiveRecoveryName(pathpkg.Base(name)))
			if rerr := renameNoReplace(dir, claim, r); rerr != nil {
				*err = rerr
				return "KEPT", "|" + why + "; it could not be put back and is left at " + claim
			}
			return "KEPT", "|" + why + "; its name was taken meanwhile, so it was put beside it at " + r
		}
		return "KEPT", "|" + why
	}
	now, lerr := dir.Lstat(claim)
	if lerr != nil || !now.Mode().IsRegular() || !os.SameFile(now, judged) || now.Size() != judged.Size() || !now.ModTime().Equal(judged.ModTime()) {
		return keep("it changed since it was judged")
	}
	if eligible != nil {
		f, oerr := dir.Open(claim)
		if oerr != nil {
			return keep("it cannot be read again")
		}
		content, rerr := posemodel.ReadFrontmatterFrom(f)
		f.Close()
		if rerr != nil || !eligible(content) {
			return keep("it is no longer eligible")
		}
	}
	if rmErr := dir.Remove(claim); rmErr != nil {
		*err = rmErr
		label, note := keep("the removal failed")
		if label == "KEPT" {
			return "FAILED", note
		}
		return label, note
	}
	return "PURGED", ""
}

// journalResolved memoizes, per journal content, the paths the relocation
// journal resolves a recorded path to: each candidate reads the journal
// once, and its chains are resolved once per content, not once per
// candidate (batch round 32, N6).
var journalResolved struct {
	sync.Mutex
	key      string
	resolved map[string]bool
}

// journaled reports an archived file the relocation journal names as a
// destination, or resolves a recorded path to through later moves, such as
// its archive directory moved after it (batch round 31, Chain), with why it
// is held.
func journaled(root, path string) (bool, string) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false, ""
	}
	rel = filepath.ToSlash(rel)
	store := posemodel.Store{Root: root}
	entries, err := posemodel.Evidence(store).ReadRelocations()
	if err != nil {
		// An unreadable journal cannot rule a citation out.
		return true, "the relocation journal cannot be read, so whether a recorded path resolves to it is unknown: " + err.Error()
	}
	raw, _ := json.Marshal(entries)
	sum := sha256.Sum256(raw)
	key := filepath.Clean(root) + "\x00" + hex.EncodeToString(sum[:])
	journalResolved.Lock()
	defer journalResolved.Unlock()
	if journalResolved.key != key {
		resolved := map[string]bool{}
		for _, e := range entries {
			resolved[e.To] = true
			if r, err := posemodel.Evidence(store).ResolveRelocatedPath(e.From); err == nil {
				resolved[filepath.ToSlash(r)] = true
			}
		}
		journalResolved.key, journalResolved.resolved = key, resolved
	}
	// A directory the journal moved carries its children: a file under a
	// recorded or resolved directory is held as the directory is, so an
	// archive moved before the journal named its files is not purged
	// (batch round 32, N1).
	for p := rel; p != ""; {
		if journalResolved.resolved[p] {
			if p == rel {
				return true, "the relocation journal resolves a recorded path to it"
			}
			return true, "the relocation journal moved its directory " + p
		}
		i := strings.LastIndex(p, "/")
		if i < 0 {
			break
		}
		p = p[:i]
	}
	return false, ""
}

// linkedArchiveParent names the first directory between the project root
// and path that is a symbolic link, "" when none is: a purge through a
// linked parent would remove a file under another lexical path than the one
// the journal is checked against (batch round 32, N2).
func linkedArchiveParent(root, file string) string {
	rel, err := filepath.Rel(root, filepath.Dir(file))
	if err != nil || rel == "." {
		return ""
	}
	cur := root
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			r, _ := filepath.Rel(root, cur)
			return filepath.ToSlash(r)
		}
	}
	return ""
}

func cmdReportsHousekeeping(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return usageError(stderr, "Usage: pose reports-housekeeping <list-stale|archive-stale|purge-archived> [--older-than N] [--dry-run|--apply]")
	}
	mode := args[0]
	args = args[1:]
	days := 0
	apply := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--older-than":
			if i+1 >= len(args) {
				return 2
			}
			i++
			n, e := strconv.Atoi(args[i])
			if e != nil || n < 1 {
				return 2
			}
			days = n
		case "--apply":
			apply = true
		case "--dry-run":
			apply = false
		default:
			return usageError(stderr, "pose reports-housekeeping: invalid argument")
		}
	}
	if mode != "list-stale" && mode != "archive-stale" && mode != "purge-archived" {
		return usageError(stderr, "pose reports-housekeeping: invalid command")
	}
	if days == 0 {
		if mode == "purge-archived" {
			days = 365
		} else {
			days = 120
		}
	}
	base := posemodel.InstancePath(root, "reports")
	dir := base
	if mode == "purge-archived" {
		dir = filepath.Join(base, "archive")
	}
	archive := filepath.Join(base, "archive")

	entries, _ := os.ReadDir(dir)
	cutoff := core.SystemClock().Now().UTC().AddDate(0, 0, -days)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || e.Name() == "README.md" || len(e.Name()) < 11 {
			continue
		}
		date, err := time.Parse("2006-01-02", e.Name()[:10])
		if err != nil || !strings.HasPrefix(e.Name()[10:], "-") || !date.Before(cutoff) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if mode == "list-stale" {
			fmt.Fprintf(stdout, "%s|%s\n", path, e.Name()[:10])
			continue
		}
		if mode == "archive-stale" {
			target := filepath.Join(archive, e.Name())
			if apply {
				err = archiveRecorded(root, path, target, "reports-archive")
				if err == nil {
					fmt.Fprintf(stdout, "ARCHIVED|%s|%s|%s\n", path, target, e.Name()[:10])
				}
			} else {
				fmt.Fprintf(stdout, "DRY-RUN ARCHIVE|%s|%s|%s\n", path, target, e.Name()[:10])
			}
		} else {
			// A report that cannot be judged as one object is kept (batch
			// round 41, knowledge Identity11).
			judged, lerr := os.Lstat(path)
			if lerr != nil || !judged.Mode().IsRegular() {
				render(stdout, stderr).ContractLine(fmt.Sprintf("KEPT|%s|%s|it cannot be judged as one regular file", path, e.Name()[:10]))
				continue
			}
			label, note := purgeLabelIf(root, path, apply, &err, judged, nil)
			fmt.Fprintf(stdout, "%s|%s|%s%s\n", label, path, e.Name()[:10], note)
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	return 0
}

func cmdKnowledgeCheck(root string, args []string, stdout, stderr io.Writer) int {
	mode := "strict"
	max := -1
	const usage = "Usage: pose knowledge-check [--strict|--tolerant] [--max-overdue N] [--json] [--quiet] [--color auto|always|never]"
	args, flags, flagErr := splitOutputFlags(args)
	if flagErr != "" {
		return usageError(stderr, usage)
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--strict":
			mode = "strict"
		case "--tolerant":
			mode = "tolerant"
		case "--max-overdue":
			if i+1 >= len(args) {
				return 2
			}
			i++
			n, e := strconv.Atoi(args[i])
			if e != nil || n < 0 {
				return 2
			}
			max = n
		default:
			return usageError(stderr, usage)
		}
	}
	if max < 0 {
		if mode == "tolerant" {
			max = 2
		} else {
			max = 0
		}
	}
	dir := posemodel.InstancePath(root, "knowledge")
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	gate := newGateOutput("knowledge-check", flags, stdout, stderr)
	gate.root = root
	defer gate.Close()
	// Schema problems used to go to stderr as [ERROR] lines while dangling
	// citations went to stdout; both are this gate's result.
	schemaError := func(name, message string) {
		gate.r.Finding(cliout.Finding{State: cliout.StateError, Code: "knowledge-schema", Path: name, Message: message})
	}
	var briefings []map[string]string
	errors, warnings, checked, overdue := 0, 0, 0, 0
	now := core.SystemClock().Now().UTC()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || strings.EqualFold(e.Name(), "README.md") {
			continue
		}
		checked++
		fm, readErr := readFlatFrontmatter(filepath.Join(dir, e.Name()))
		if readErr != nil {
			schemaError(e.Name(), readErr.Error())
			errors++
			continue
		}
		required := []string{"type", "slug", "owner", "sensitivity", "created_at", "last_reviewed_at", "expires_at"}
		for _, k := range required {
			v := fm[k]
			if v == "" || strings.HasPrefix(v, "<") {
				schemaError(e.Name(), "missing or placeholder field: "+k)
				errors++
			}
		}
		if fm["type"] == "briefing" {
			briefings = append(briefings, fm)
		}
		if !oneOf(fm["type"], "handoff", "note", "decision-log", "briefing") {
			errors++
			schemaError(e.Name(), "invalid type")
		}
		if !oneOf(fm["sensitivity"], "public-internal", "restricted") {
			errors++
			schemaError(e.Name(), "invalid sensitivity")
		}
		created, ce := time.Parse("2006-01-02", fm["created_at"])
		reviewed, re := time.Parse("2006-01-02", fm["last_reviewed_at"])
		expires, ee := time.Parse("2006-01-02", fm["expires_at"])
		if ce != nil || re != nil || ee != nil {
			errors++
			schemaError(e.Name(), "invalid ISO date")
		} else {
			if expires.Before(created) || expires.Sub(created) > 90*24*time.Hour {
				errors++
				schemaError(e.Name(), "invalid TTL")
			}
			if completedBeforeCreated(created, reviewed, true) {
				warnings++
			}
			if expires.Before(now) {
				overdue++
			}
		}
	}
	// Consumption refs (spec pose-knowledge-consumption-traceability R1):
	// knowledge:<slug> citations in specs must resolve to governed artifacts.
	refFailures := validateKnowledgeRefsWith(root, gate.r) + briefingLinks(root, briefings, schemaError)
	errors += refFailures
	gate.Field("knowledge.schema.errors", strconv.Itoa(errors))
	gate.Field("knowledge.schema.warnings", strconv.Itoa(warnings))
	gate.Field("knowledge.schema.checked", strconv.Itoa(checked))
	gate.Field("knowledge.overdue_count", strconv.Itoa(overdue))
	gate.Field("knowledge.max_overdue", strconv.Itoa(max))
	gate.Field("knowledge.ref_failures", strconv.Itoa(refFailures))
	if errors > 0 || overdue > max {
		text := fmt.Sprintf("%d error(s), %d overdue of %d allowed", errors, overdue, max)
		if mode == "strict" {
			gate.Verdict(cliout.StateFail, "Result: FAILURE", text)
			return 1
		}
		if !flags.JSON {
			fmt.Fprintln(stdout, "Result: FAILURE")
		}
		gate.VerdictWord(cliout.StateWarning, "TOLERATED_FAILURE", "Result: TOLERATED_FAILURE", text+", tolerated")
		return 0
	}
	gate.Verdict(cliout.StatePass, "Result: SUCCESS", "")
	return 0
}

func readFlatFrontmatterIn(files posemodel.Files, path string) (map[string]string, error) {
	b, e := files.ReadFile(path)
	if e != nil {
		return nil, e
	}
	return parseFlatFrontmatter(b)
}

// parseFlatFrontmatter reads the flat frontmatter of a document's bytes.
func parseFlatFrontmatter(b []byte) (map[string]string, error) {
	lines := strings.Split(string(b), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil, fmt.Errorf("frontmatter missing")
	}
	out := map[string]string{}
	closed := false
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			closed = true
			break
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if ok {
			out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(strings.SplitN(v, "#", 2)[0]), "\"'")
		}
	}
	if !closed {
		return nil, fmt.Errorf("frontmatter not closed")
	}
	return out, nil
}

// readFlatFrontmatter reads and writes the filesystem directly; readFlatFrontmatterIn takes the
// operation's files.
func readFlatFrontmatter(path string) (map[string]string, error) {
	return readFlatFrontmatterIn(posemodel.NativeFiles(), path)
}
func oneOf(v string, values ...string) bool {
	for _, x := range values {
		if v == x {
			return true
		}
	}
	return false
}

func cmdHooks(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return usageError(stderr, "Usage: pose hooks <install|uninstall|status> [--force]")
	}
	mode := args[0]
	force := false
	for _, a := range args[1:] {
		if a == "--force" {
			force = true
		} else {
			return usageError(stderr, "pose hooks: invalid argument")
		}
	}
	gitHooks := posemodel.GitHooksDir(root)
	if _, e := os.Stat(gitHooks); e != nil {
		fmt.Fprintln(stderr, "pose hooks: .git/hooks not found")
		return 2
	}
	exe, e := os.Executable()
	if e != nil {
		fmt.Fprintln(stderr, e)
		return 1
	}
	for _, hook := range []string{"pre-commit", "post-merge"} {
		dst := filepath.Join(gitHooks, hook)
		managed := false
		if target, e := os.Readlink(dst); e == nil {
			abs := target
			if !filepath.IsAbs(abs) {
				abs = filepath.Join(gitHooks, abs)
			}
			managed = sameFilePath(abs, exe)
		}
		switch mode {
		case "status":
			// A managed hook names the runner it delegates to, or why the
			// declared one is refused (R3).
			delegation := ""
			if runner, declared, err := hookRunner(root); err != nil {
				delegation = fmt.Sprintf(" (runner refused: %v)", err)
			} else if declared {
				delegation = " (delegates to " + runner + ")"
			}
			if managed {
				fmt.Fprintf(stdout, "[INSTALLED] %s -> %s%s\n", hook, exe, delegation)
			} else if _, e := os.Lstat(dst); e == nil {
				fmt.Fprintf(stdout, "[CONFLICT] %s\n", hook)
			} else {
				fmt.Fprintf(stdout, "[ABSENT] %s\n", hook)
			}
		case "install":
			if _, e := os.Lstat(dst); e == nil && !managed {
				if !force {
					fmt.Fprintf(stderr, "[WARN] %s exists; use --force\n", hook)
					continue
				}
				backup := fmt.Sprintf("%s.backup.%d", dst, core.SystemClock().Now().Unix())
				if e = os.Rename(dst, backup); e != nil {
					fmt.Fprintln(stderr, e)
					return 1
				}
			}
			if managed {
				_ = os.Remove(dst)
			}
			if e = os.Symlink(exe, dst); e != nil {
				fmt.Fprintln(stderr, e)
				return 1
			}
			fmt.Fprintf(stdout, "[OK] %s installed\n", hook)
		case "uninstall":
			if managed {
				_ = os.Remove(dst)
				backups, _ := filepath.Glob(dst + ".backup.*")
				sort.Strings(backups)
				if len(backups) > 0 {
					_ = os.Rename(backups[len(backups)-1], dst)
				}
				fmt.Fprintf(stdout, "[OK] %s removed\n", hook)
			} else {
				fmt.Fprintf(stdout, "[INFO] %s preserved\n", hook)
			}
		default:
			return usageError(stderr, "pose hooks: invalid command")
		}
	}
	return 0
}

// hookRunner reads the runner an instance declares for its git hooks in
// .pose/policy/hooks.json: a project-relative, regular, executable file
// inside the root. An absent policy declares none.
func hookRunner(root string) (string, bool, error) {
	raw, err := os.ReadFile(posemodel.InstancePath(root, "policy/hooks.json"))
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	var policy struct {
		SchemaVersion int    `json:"schema_version"`
		Runner        string `json:"runner"`
	}
	if err := posemodel.DecodeStrictJSON(raw, &policy); err != nil {
		return "", false, fmt.Errorf(".pose/policy/hooks.json: %v", err)
	}
	if policy.SchemaVersion != 1 {
		return "", false, fmt.Errorf(".pose/policy/hooks.json: schema_version %d, want 1", policy.SchemaVersion)
	}
	rel := filepath.Clean(filepath.FromSlash(policy.Runner))
	if policy.Runner == "" || filepath.IsAbs(rel) || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false, fmt.Errorf(".pose/policy/hooks.json: runner %q must be a path inside the project", policy.Runner)
	}
	path := filepath.Join(root, rel)
	if err := posemodel.ValidateArtifactPathIn(posemodel.NativeFiles(), root, filepath.ToSlash(rel), false); err != nil {
		return "", false, fmt.Errorf(".pose/policy/hooks.json: runner %q: %v", policy.Runner, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", false, fmt.Errorf(".pose/policy/hooks.json: runner %q: %v", policy.Runner, err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return "", false, fmt.Errorf(".pose/policy/hooks.json: runner %q is not an executable file", policy.Runner)
	}
	return path, true, nil
}

func sameFilePath(a, b string) bool {
	aa, _ := filepath.Abs(a)
	bb, _ := filepath.Abs(b)
	return filepath.Clean(aa) == filepath.Clean(bb)
}

func HookMain(name string, stdout, stderr io.Writer) int {
	root, err := projectRoot()
	if err == nil {
		var code int
		var delegated bool
		if code, delegated, err = runHookRunner(root, name, stdout, stderr); err == nil && delegated {
			return code
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	switch name {
	case "pre-commit":
		return cmdCheck(root, []string{"--tolerant"}, stdout, stderr)
	case "post-merge":
		return cmdIndex(root, nil, stdout, stderr)
	}
	return 2
}

// runHookRunner runs the runner an instance declares for its hooks, if it
// declares one. An instance that runs POSE through its own revision-bound
// CLI declares the runner its hooks use; the engine's hook delegates to it,
// so a hook installed as a symlink to this binary never runs without the
// roots the instance binds (spec pose-hooks-delegate-to-the-instance-runner).
func runHookRunner(root, name string, stdout, stderr io.Writer) (int, bool, error) {
	runner, declared, err := hookRunner(root)
	if err != nil {
		return 1, false, fmt.Errorf("pose: hooks policy: %v", err)
	}
	if !declared {
		return 0, false, nil
	}
	cmd := core.SystemProcesses().NewProcess(runner, name)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = root, os.Stdin, stdout, stderr
	err = core.SystemProcesses().Run(cmd)
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), true, nil
	}
	if err != nil {
		return 1, true, fmt.Errorf("pose: hook runner: %v", err)
	}
	return 0, true, nil
}

// writeAtomic publishes a derived artifact whole through a staging file only
// this call uses (spec pose-writer-coordination-and-atomic-publication R1);
// two writers never share a temporary file. It is last-writer-wins: writers
// of mutable records use pose.PublishFile with an expectation instead.
func writeAtomic(path string, data []byte, perm os.FileMode) error {
	return writeAtomicIn(posemodel.NativeFiles(), path, data, perm)
}

// writeAtomicIn is writeAtomic through the operation's files.
func writeAtomicIn(files posemodel.Files, path string, data []byte, perm os.FileMode) error {
	return files.Publish(path, data, perm, posemodel.PublishDerived, posemodel.PublishExpectation{Mode: posemodel.ExpectAny})
}

func cmdReleaseNotes(root string, args []string, stdout, stderr io.Writer) int {
	preview := false
	normalized := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "--preview" {
			preview = true
			continue
		}
		normalized = append(normalized, arg)
	}
	args = normalized
	if !preview {
		version, found, err := releaseArg(args, "--version")
		if err != nil || !found || len(args) != 2 {
			return usageError(stderr, "Usage: pose release-notes --version vX.Y.Z | --preview [--filter prefix] [--dir path]")
		}
		return cmdReleaseNotesSnapshot(root, []string{"--version", version}, stdout, stderr)
	}
	version, filter, dir := "", "", posemodel.InstancePath(root, "changelogs/unreleased")
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--version", "--filter", "--dir":
			if i+1 >= len(args) {
				return usageError(stderr, "pose release-notes: value required")
			}
			i++
			switch args[i-1] {
			case "--version":
				version = args[i]
			case "--filter":
				filter = args[i]
			case "--dir":
				dir = args[i]
			}
		default:
			return usageError(stderr, "Usage: pose release-notes [--version v] [--filter prefix] [--dir path]")
		}
	}
	if !confinedOutput(root, dir) {
		return usageError(stderr, "pose release-notes: --dir must remain inside project")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	categories := []string{"security", "added", "changed", "fixed", "deprecated", "removed"}
	titles := map[string]string{"security": "Security", "added": "Added", "changed": "Changed", "fixed": "Fixed", "deprecated": "Deprecated", "removed": "Removed"}
	buckets := map[string][]string{}
	breaking := []string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		raw, er := os.ReadFile(path)
		if er != nil {
			continue
		}
		fm, er := readFlatFrontmatter(path)
		if er != nil {
			continue
		}
		parts := strings.SplitN(string(raw), "---", 3)
		if len(parts) < 3 {
			continue
		}
		body := strings.TrimSpace(parts[2])
		for {
			start := strings.Index(body, "<!--")
			if start < 0 {
				break
			}
			end := strings.Index(body[start+4:], "-->")
			if end < 0 {
				body = body[:start]
				break
			}
			body = body[:start] + body[start+4+end+3:]
		}
		body = strings.Join(strings.Fields(body), " ")
		if body == "" {
			continue
		}
		spec := fm["spec"]
		if spec == "" {
			spec = strings.TrimSuffix(e.Name(), ".md")
		}
		if filter != "" && !strings.HasPrefix(spec, filter) {
			continue
		}
		cat := fm["category"]
		if titles[cat] == "" {
			cat = "changed"
		}
		line := fmt.Sprintf("- %s (`%s`)", body, spec)
		if strings.EqualFold(fm["breaking"], "true") {
			breaking = append(breaking, line)
		}
		buckets[cat] = append(buckets[cat], line)
	}
	if version == "" {
		fmt.Fprintln(stdout, "## Unreleased")
	} else {
		fmt.Fprintf(stdout, "## POSE %s\n", version)
	}
	fmt.Fprintln(stdout)
	if len(breaking) > 0 {
		fmt.Fprintln(stdout, "### ⚠️ Breaking changes")
		fmt.Fprintln(stdout, strings.Join(breaking, "\n"))
		fmt.Fprintln(stdout)
	}
	empty := true
	for _, cat := range categories {
		if len(buckets[cat]) == 0 {
			continue
		}
		empty = false
		fmt.Fprintf(stdout, "### %s\n%s\n\n", titles[cat], strings.Join(buckets[cat], "\n"))
	}
	if empty {
		fmt.Fprintln(stdout, "_No user-facing changes recorded._")
	}
	return 0
}

// Offer the immutable candidate even when enforcing attribution made the
// final gate fail. Only installation adopts a baseline automatically.
func (u instanceUpdate) offerHistoryBaseline(files posemodel.Files, out io.Writer) {
	policy, err := posemodel.LoadArtifactPolicyIn(files, u.root)
	if err != nil || !policy.Enabled || policy.HistoryBaseline != "" || policy.Severities["undeclared"] != "error" {
		return
	}
	raw, err := gitOutputBoundedIn(files, u.root, 4096, "rev-parse", "--verify", "-q", "HEAD^{commit}")
	if err != nil {
		return
	}
	head := strings.TrimSpace(string(raw))
	if head == "" {
		return
	}
	fmt.Fprintf(out, u.text("[INFO] Strict attribution is enabled. To exempt existing history, review and set history_baseline to %s in %s. No baseline was written.\n", "[INFO] A atribuição estrita está ativa. Para isentar o histórico existente, confira e defina history_baseline como %s em %s. Nenhuma linha de base foi gravada.\n"), head, posemodel.InstanceRel(u.root, "policy/artifacts.json"))
}
