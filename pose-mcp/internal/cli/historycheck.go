package cli

// Native port of the history-check gate (spec pose-cli-native-gates).
// Implements the tracked-history contract natively.

import (
	"github.com/harne8/pose-mcp/internal/core"

	"fmt"
	"github.com/harne8/pose-mcp/internal/cli/cliout"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func (inv Invocation) cmdHistoryCheck(args []string, stdout, stderr io.Writer) int {
	locale := cliLocaleValue()
	mode := "tolerant"
	args, flags, flagErr := splitOutputFlags(args)
	if flagErr != "" {
		fmt.Fprintf(stderr, cliText(locale, "Error: %s\n", "Erro: %s\n"), flagErr)
		return 2
	}
	for _, a := range args {
		switch a {
		case "--strict":
			mode = "strict"
		case "--tolerant":
			mode = "tolerant"
		case "-h", "--help":
			fmt.Fprintln(stdout, cliText(locale, "Usage: pose history-check [--strict|--tolerant] [--json] [--quiet] [--color auto|always|never]", "Uso: pose history-check [--strict|--tolerant] [--json] [--quiet] [--color auto|always|never]"))
			return 0
		default:
			fmt.Fprintf(stderr, cliText(locale, "Error: invalid argument: %s\n", "Erro: argumento inválido: %s\n"), a)
			return 2
		}
	}
	gate := newGateOutput("history-check", flags, stdout, stderr)
	defer gate.Close()
	root, err := inv.projectRoot()
	if err != nil {
		fmt.Fprintf(stderr, "pose history-check: %v\n", err)
		return 2
	}
	gate.root = root
	historyDir := posemodel.InstancePath(root, "reports/history")
	ledgerOnly := false
	if fi, statErr := os.Stat(historyDir); os.IsNotExist(statErr) {
		for _, rel := range []string{posemodel.InstanceRel(root, "review-runs"), posemodel.InstanceRel(root, "review-attempts"), posemodel.InstanceRel(root, "review-run-ledger"), posemodel.KeyedEvidenceRoot} {
			if _, err := os.Lstat(filepath.Join(root, rel)); err == nil {
				ledgerOnly = true
				break
			}
		}
		_ = fi
	}
	if fi, err := os.Stat(historyDir); !ledgerOnly && (err != nil || !fi.IsDir()) {
		fmt.Fprintf(stderr, cliText(locale, "Error: history directory not found: %s\n", "Erro: history dir ausente: %s\n"), historyDir)
		return 2
	}
	if err := core.SystemProcesses().Run(posemodel.RawHistoryGit(root, "rev-parse", "--is-inside-work-tree")); err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: not a git repository: %s\n", "Erro: não é um repositório git: %s\n"), root)
		return 2
	}

	entries, err := os.ReadDir(historyDir)
	if ledgerOnly && os.IsNotExist(err) {
		err = nil
	}
	if err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: reading %s: %v\n", "Erro: lendo %s: %v\n"), historyDir, err)
		return 2
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".jsonl") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)

	untracked, modified, clean, unreadable := 0, 0, 0, 0
	for _, name := range files {
		// The path Git is asked about is the one listed, in the instance's
		// layout, and a status Git cannot give is a finding, never clean
		// (batch review round 3 of pose-instance-path-resolver).
		rel, relErr := filepath.Rel(root, filepath.Join(historyDir, name))
		rel = filepath.ToSlash(rel)
		out, statusErr := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "status", "--porcelain=v1", "--", rel))
		if relErr != nil || statusErr != nil {
			gate.r.Finding(cliout.Finding{State: cliout.StateError, Code: "status-unreadable", Path: rel, Message: cliText(locale, "Git could not report the status of this history JSONL", "o Git não informou o estado deste JSONL de histórico")})
			unreadable++
			continue
		}
		status := strings.TrimRight(string(out), "\n")
		switch {
		case status == "":
			clean++
		case strings.HasPrefix(status, "??"):
			gate.r.Finding(cliout.Finding{State: cliout.StateWarning, Code: "untracked", Path: rel, Message: cliText(locale, "history JSONL is not tracked by Git", "JSONL de histórico não versionado no Git")})
			untracked++
		case strings.HasPrefix(status, " M "), strings.HasPrefix(status, " D "), strings.HasPrefix(status, " T "):
			gate.r.Finding(cliout.Finding{State: cliout.StateWarning, Code: "modified-unstaged", Path: rel, Message: cliText(locale, "history JSONL has unstaged changes", "JSONL de histórico com mudanças não staged")})
			modified++
		default:
			// Index has changes (staged) — OK for the gate.
			clean++
		}
	}

	findings, ledgerErr := posemodel.ReviewRuns(posemodel.Store{Root: root}).ReviewRunHistoryFindings()
	if ledgerErr != nil {
		findings = append(findings, ledgerErr.Error())
	}
	gate.Field("history.review_run_violations", strconv.Itoa(len(findings)))
	for _, finding := range findings {
		gate.r.Finding(cliout.Finding{State: cliout.StateError, Code: "review-run-history", Message: finding})
	}
	if len(findings) > 0 {
		gate.Verdict(cliout.StateFail, "Resultado: FALHA", "immutable delegated review history was lost or rewritten")
		return 1
	}
	gate.Field("history.untracked", strconv.Itoa(untracked))
	gate.Field("history.modified_unstaged", strconv.Itoa(modified))
	gate.Field("history.staged_or_clean", strconv.Itoa(clean))
	if unreadable > 0 {
		gate.Field("history.status_unreadable", strconv.Itoa(unreadable))
		gate.Verdict(cliout.StateFail, "Resultado: FALHA", fmt.Sprintf(cliText(locale, "%d history JSONL whose Git status could not be read", "%d JSONL de histórico sem estado legível no Git"), unreadable))
		return 1
	}
	historyRel, _ := filepath.Rel(root, historyDir)
	fixHint := "git add " + filepath.ToSlash(historyRel) + "/"

	if problems := untracked + modified; problems > 0 {
		text := fmt.Sprintf(cliText(locale, "%d JSONL outside version control", "%d JSONL fora do versionamento"), problems)
		line := fmt.Sprintf("Resultado: FALHA (%d JSONL fora do versionamento)", problems)
		if mode == "strict" {
			gate.Verdict(cliout.StateFail, line, text)
			gate.r.Hint(cliText(locale, "To fix: ", "Para corrigir: ") + fixHint)
			return 1
		}
		if !flags.JSON && !flags.Quiet {
			fmt.Fprintln(stdout, line)
		}
		fmt.Fprintln(gate.result, cliText(locale, "Tolerant mode: record and version before the next merge.", "Modo tolerant: registrar e versionar antes do próximo merge."))
		gate.VerdictWord(cliout.StateWarning, "TOLERATED_FAILURE", "Resultado: FALHA_TOLERADA", text+cliText(locale, ", tolerated", ", tolerado"))
		return 0
	}
	gate.Verdict(cliout.StatePass, "Resultado: SUCESSO", "")
	return 0
}
