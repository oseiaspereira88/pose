package cli

// pose install — clone-free native installer (spec pose-cli-embed-standalone):
// installs the embedded POSE distribution into a target repository and seeds
// MCP configuration that invokes this same binary through `pose serve-mcp`.

import (
	"github.com/harne8/pose-mcp/internal/core"

	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/scaffold"
)

func cmdInstallIn(files posemodel.Files, args []string, stdout, stderr io.Writer) int {
	return installScaffold(files, args, stdout, stderr, true)
}
func installScaffold(files posemodel.Files, args []string, stdout, stderr io.Writer, adoption bool) int {
	commandLocale := cliLocaleValue()
	text := func(english, portuguese string) string { return cliText(commandLocale, english, portuguese) }
	var target, projectName, projectID, locale string
	locale = "en"
	localeExplicit := false
	force, skipMCP, allowNonGit, noBackup := false, false, false, false

	i := 0
	for i < len(args) {
		a := args[i]
		switch a {
		case "--project-name", "--project-id", "--locale":
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, text("pose install: %s requires a value\n", "pose install: %s exige um valor\n"), a)
				return 2
			}
			v := args[i+1]
			switch a {
			case "--project-name":
				projectName = v
			case "--project-id":
				projectID = v
			case "--locale":
				locale = v
				localeExplicit = true
				// The operator's explicit request also drives this
				// command's own diagnostic output (log lines, the
				// post-install gate report), not just the scaffold
				// content — matching --locale's meaning on `pose update`
				// (spec pose-upgrade-path-audit-fixes).
				if v == "pt-BR" {
					commandLocale = localePtBR
				} else {
					commandLocale = localeEN
				}
			}
			i += 2
		case "--force":
			force = true
			i++
		case "--skip-mcp":
			skipMCP = true
			i++
		case "--allow-non-git":
			allowNonGit = true
			i++
		case "--no-backup":
			noBackup = true
			i++
		case "-h", "--help":
			fmt.Fprintln(stdout, text("Usage: pose install <target-dir> [--project-name n] [--project-id id] [--locale tag] [--force] [--skip-mcp] [--allow-non-git] [--no-backup]", "Uso: pose install <target-dir> [--project-name n] [--project-id id] [--locale tag] [--force] [--skip-mcp] [--allow-non-git] [--no-backup]"))
			return 0
		default:
			if strings.HasPrefix(a, "-") {
				fmt.Fprintf(stderr, text("pose install: unknown option: %s\n", "pose install: opção desconhecida: %s\n"), a)
				return 2
			}
			if target != "" {
				fmt.Fprintf(stderr, text("pose install: unexpected argument: %s\n", "pose install: argumento inesperado: %s\n"), a)
				return 2
			}
			target = a
			i++
		}
	}
	if target == "" {
		fmt.Fprintln(stderr, text("pose install: target directory is required", "pose install: diretório alvo é obrigatório"))
		return 2
	}
	abs, err := filepath.Abs(target)
	if err != nil || !isDirIn(files, abs) {
		fmt.Fprintf(stderr, text("pose install: target directory does not exist: %s\n", "pose install: diretório alvo não existe: %s\n"), target)
		return 1
	}
	target = abs
	// An explicit target whose layout this engine does not know is refused
	// before anything is written in it (spec pose-instance-path-resolver,
	// batch review P1).
	if err := posemodel.CheckInstanceLayoutVersion(target); err != nil {
		render(stdout, stderr).Failure("pose install: " + err.Error())
		return 2
	}
	if !allowNonGit {
		if err := core.SystemProcesses().Run(posemodel.RawHistoryGit(target, "rev-parse", "--git-dir")); err != nil {
			fmt.Fprintf(stderr, text("pose install: target is not a git repository: %s (use --allow-non-git)\n", "pose install: alvo não é um repositório git: %s (use --allow-non-git)\n"), target)
			return 1
		}
	}
	if projectID != "" && posemodel.ValidateSlug(projectID) != nil {
		render(stdout, stderr).Failure(fmt.Sprintf(text("pose install: --project-id %q is not a valid project id; use lowercase letters, digits, '.', '_' or '-' (for example %q)", "pose install: --project-id %q não é um id de projeto válido; use letras minúsculas, dígitos, '.', '_' ou '-' (por exemplo %q)"), projectID, posemodel.ProjectIDFor(strings.TrimPrefix(projectID, "proj."))))
		return 2
	}
	explicitProjectID := projectID != ""
	explicitProjectName := projectName != ""
	if projectName == "" || projectID == "" {
		// An already-installed target's declared identity is recovered from
		// its own AGENTS.md/.mcp.json before ever falling back to the
		// directory's current basename — the same recovery
		// `refreshManagedDocs` already does for a plain `pose update`.
		// Without this, any `--force` update or install rerun (this
		// function is also what `pose update --force` delegates to)
		// silently renamed the project's declared identity the moment the
		// repository was checked out or cloned under a different directory
		// name than the one it was first installed with.
		detectedName, detectedID := "", ""
		if existing, err := files.ReadFile(filepath.Join(target, "AGENTS.md")); err == nil {
			detectedName, detectedID = detectProjectIdentityIn(files, string(existing), target)
		}
		if projectName == "" {
			if detectedName != "" {
				projectName = detectedName
			} else {
				projectName = filepath.Base(target)
			}
		}
		if projectID == "" {
			// An id an engine before 6.0.1 stamped from a directory name such
			// as MyApp never resolved, so it is not an identity to preserve.
			if detectedID != "" && posemodel.ValidateSlug(detectedID) == nil {
				projectID = detectedID
			} else {
				projectID = posemodel.ProjectIDFor(projectName)
			}
		}
	}
	log := func(english, portuguese string, a ...any) {
		fmt.Fprintf(stdout, "[pose-install] "+text(english, portuguese)+"\n", a...)
	}
	log("target:       %s", "alvo:         %s", target)
	log("project name: %s", "nome do projeto: %s", projectName)
	log("project id:   %s", "id do projeto:   %s", projectID)

	// A target already carrying a `.pose` instance may already fail
	// `check --strict` on its own governance debt, unrelated to anything
	// this run is about to do — reindexing/reseeding module-metadata
	// alone can flip an already-broken review-closeout or provenance
	// state (spec pose-install-gate-failure-recovery-notice's own
	// follow-up: "decide whether the index step should ... run before
	// delivery so the failure is honest about what did not happen").
	// Checking here, before any write, lets the final gate failure (if
	// any) say so plainly instead of reading as something this install
	// broke.
	// One install at a time per project: the layout, the identity and every
	// scaffold write are decided from an instance no other install is
	// writing (batch round 14 of pose-instance-layout-docs-and-scaffold, N1).
	if posemodel.IsNativeFiles(files) {
		release, err := posemodel.LockInstall(target)
		if err != nil {
			// Only a lock another install holds is waited for; a lock that
			// cannot be opened or inspected is reported as itself (batch
			// round 28, Scaffold11LockDiagnosis).
			if errors.Is(err, posemodel.ErrLockHeld) {
				render(stdout, stderr).Failure("pose install: another install of this project is running (" + err.Error() + "); wait for it, then install again")
			} else {
				render(stdout, stderr).Failure("pose install: the install lock cannot be taken: " + err.Error() + "; waiting will not help: fix the lock's directory or permissions, then install again")
			}
			return 1
		}
		defer release()
		// What this process read of the layout before the lock may predate
		// another install's declaration: it is read again under the lock.
		posemodel.ForgetInstanceLayoutVersion(target)
		// The identity too: one declared by an install that finished while
		// this one waited is the instance's, and every write below uses it.
		if declared, ok, err := posemodel.ReadProjectFileIn(files, target); err == nil && ok && declared != projectID {
			if explicitProjectID {
				render(stdout, stderr).Failure(fmt.Sprintf("pose install: this instance already declares the project id %s, not %s; install again without --project-id, or change the declaration with its own procedure", declared, projectID))
				return 1
			}
			projectID = declared
			log("project id:   %s (declared by the instance)", "id do projeto:   %s (declarado pela instância)", projectID)
		}
		// The name the docs carry is the winning declaration's too, unless
		// the operator named the project.
		if !explicitProjectName {
			// Only a usable display name replaces the name recovered from
			// the instance's own docs; the id stem never does (batch round
			// 28, Scaffold11NameFallback).
			if declared := posemodel.DeclaredDisplayNameIn(files, target); declared != "" && declared != projectName {
				projectName = declared
				log("project name: %s (declared by the instance)", "nome do projeto: %s (declarado pela instância)", projectName)
			}
		}
	}
	preExistingFailure := false
	instanceDir := filepath.Join(target, ".pose")
	// An instance directory reached through a link is refused before any
	// write, the layout declaration included (batch review round 10,
	// layout-declaration-follows-instance-symlink).
	if info, err := files.Lstat(instanceDir); err == nil && info.Mode()&os.ModeSymlink != 0 {
		render(stdout, stderr).Failure("pose install: " + instanceDir + " is a symbolic link; POSE writes its instance only into a real directory of the project")
		return 1
	}
	_, poseDirErr := files.Stat(instanceDir)
	// Only an absent or empty instance directory is a fresh install: one
	// that holds anything, even without a project file, holds layout-1
	// content and is never declared another layout (batch review round 3,
	// F1). An existing project file is validated before any write, so a
	// truncated declaration stops the install here (F2).
	freshInstance := errors.Is(poseDirErr, os.ErrNotExist)
	if poseDirErr == nil {
		entries, readErr := files.ReadDir(instanceDir)
		// A staging file an interrupted declaration left is not instance
		// content: the instance is still fresh, and the file is kept and
		// named, never removed, since its name does not prove whose it is
		// (batch round 14, N8; round 24, Scaffold7-residue-remediation).
		established := 0
		stagingResidue := []string{}
		defer func() {
			for _, path := range stagingResidue {
				log("warning: %s looks like the staging file of an interrupted declaration; POSE kept it, since its name does not say whose it is: check what wrote it before removing it", "aviso: %s parece o arquivo de staging de uma declaração interrompida; o POSE o manteve, já que o nome não diz de quem é: verifique o que o escreveu antes de removê-lo", path)
			}
		}()
		for _, entry := range entries {
			// Only the residue of the project declaration is the install's;
			// any other staging-shaped file is kept (batch round 20,
			// ScaffoldStagingCleanup).
			// The name is the declaration's staging name exactly,
			// .project.json.<decimal>.tmp, a name the publisher reserves:
			// a longer name that merely starts with it is not the
			// declaration's (batch round 21, Scaffold4StagingOwnership).
			// Its name does not prove whose it is, so it is never removed:
			// it is not instance content, the instance stays fresh, and the
			// install names it for the person to remove (batch round 23,
			// Round6Staging).
			if isProjectDeclarationStaging(entry.Name()) && entry.Type().IsRegular() {
				stagingResidue = append(stagingResidue, filepath.Join(instanceDir, entry.Name()))
				continue
			}
			established++
		}
		freshInstance = readErr == nil && established == 0
		if _, statErr := files.Stat(posemodel.InstancePath(target, "project.json")); statErr == nil {
			if _, _, projectErr := posemodel.ReadProjectFileIn(files, target); projectErr != nil {
				render(stdout, stderr).Failure(fmt.Sprintf("pose install: the existing project file is not valid (%v); repair or remove it, then install again", projectErr))
				return 1
			}
		}
	}
	if poseDirErr == nil {
		if cmdCheckWithLocaleIn(files, target, []string{"--strict"}, io.Discard, io.Discard, cliLocaleValue()) != 0 {
			preExistingFailure = true
			log("warning: target already fails `pose check --strict` before this run touches anything — pre-existing governance debt, not something this command is about to cause", "aviso: o alvo já falha em `pose check --strict` antes desta execução tocar em qualquer coisa — dívida de governança pré-existente, não algo que este comando está prestes a causar")
		}
	}

	dist := scaffold.Dist()

	// An already-installed target's real locale is detected from its
	// existing POSE.md the same way `pose update` (without --force) already
	// does — but only when the caller did not pass --locale explicitly.
	// resolveDocLocale's own short-circuit only recognizes an explicit
	// non-en value; without localeExplicit here, an explicit `--locale en`
	// on an already pt-BR-localized target would fall through to detection
	// and get silently overridden back to pt-BR. machineryLocale itself
	// returns `locale` unchanged when POSE.md is absent (fresh install:
	// keeps defaulting to en). Without any of this, `pose install <target>`
	// rerun on an instance, or `pose update --force` (which delegates
	// entirely to cmdInstall), would silently revert an already-localized
	// project's machinery to English — github.com/oseiaspereira88/pose#18.
	if !localeExplicit {
		locale = machineryLocaleIn(files, dist, target, locale, false)
	}

	// A fresh instance declares its layout before the first write under
	// .pose/, so every later write lands where that layout keeps it (spec
	// pose-instance-layout-docs-and-scaffold).
	if freshInstance && posemodel.NewInstanceLayoutVersion() > posemodel.LayoutVersion1 {
		declared, err := posemodel.DeclareNewInstanceLayoutIn(files, target, projectID, projectName, posemodel.NewInstanceLayoutVersion())
		if err != nil {
			render(stdout, stderr).Failure(fmt.Sprintf(text("pose install: declaring the instance layout: %v", "pose install: declarando o layout da instância: %v"), err))
			return 1
		}
		// The declaration publishes the identity too: the summary says so
		// here, since the identity write below finds it done (batch round
		// 27, Scaffold10Summary).
		if declared {
			log("project identity: %s → .pose/project.json", "identidade do projeto: %s → .pose/project.json", projectID)
		}
		// A fresh layout-2 instance gets the barrier a migrated one gets: an
		// older engine that ignores the schema meets a file at each layout-1
		// directory path (spec pose-instance-layout-switch R7, R9).
		if files.Preview() == nil {
			if _, err := posemodel.RepairLayoutBarrier(target); err != nil {
				render(stdout, stderr).Failure(fmt.Sprintf(text("pose install: the layout barrier for older engines: %v", "pose install: a barreira de layout para motores anteriores: %v"), err))
				return 1
			}
		}
	}

	// 1. Native machinery: this binary is the runtime. Delivery is shared with
	// `pose upgrade` (spec pose-machinery-distribution-contract), which is why
	// it lives in deliverMachinery rather than inline here.
	if err := deliverMachineryIn(files, dist, target, locale, force, noBackup, stderr, log); err != nil {
		fmt.Fprintf(stderr, text("pose install: merging machinery: %v\n", "pose install: mesclando maquinário: %v\n"), err)
		return 1
	}

	// .claude/skills symlinks (embed cannot carry them).
	if linked, err := recreateClaudeSkillSymlinksIn(files, target); err == nil {
		if linked {
			log("machinery: .claude/skills (symlinks)", "maquinário: .claude/skills (symlinks)")
		} else {
			log("warning: could not create .claude/skills symlinks (unsupported filesystem?) — Claude Code discovery degraded", "aviso: não foi possível criar symlinks em .claude/skills (filesystem sem suporte?) — descoberta do Claude Code degradada")
		}
	}

	// 2. Config indexes, module-metadata discovery, policy and
	// review-profiles: seed only what is absent. Shared with `pose update`
	// (see seedAbsentInstanceConfig) so a plain update without --force seeds
	// the same subsystems a fresh install does instead of leaving an old
	// instance with docs/machinery that reference subsystems (assessments,
	// spec-graph.json, policy/) it never actually seeded — that produced a
	// "Result: SUCCESS" update whose very next `pose check --strict` failed
	// with broken references, undetected by `pose doctor`
	// (spec pose-upgrade-path-audit-fixes).
	// A review policy this install creates is a new instance: it adopts the
	// governed capabilities from today. One that already existed is a project
	// under way and decides with `pose adopt` (spec
	// pose-governed-capabilities-default-on-new-instances).
	// The identity this install resolved is declared once, in a committed
	// file every checkout reads (spec pose-project-identity-file).
	if written, err := posemodel.WriteProjectFileIn(files, target, projectID, projectName); err == nil && written {
		log("project identity: %s → .pose/project.json", "identidade do projeto: %s → .pose/project.json", projectID)
	}
	_, reviewPolicyErr := files.Stat(posemodel.InstancePath(target, "policy/review.json"))
	newReviewPolicy := os.IsNotExist(reviewPolicyErr)
	seedAbsentInstanceConfigIn(files, dist, target, log)
	if newReviewPolicy {
		adoptGovernedCapabilitiesAtInstallIn(files, target, files.Now(), log)
		// Adopting POSE is the new instance's first governed spec (spec
		// pose-onboarding-spec); an install over an existing instance, and
		// `pose update`, never create it.
		if rel, written, err := scaffoldOnboardingSpecIn(files, target, locale, projectName, files.Now().UTC().Format(time.DateOnly)); err == nil && written {
			log("onboarding spec: %s — `pose setup` drives its steps", "spec de onboarding: %s — `pose setup` conduz seus passos", rel)
		}
	}

	// 3. Legal texts vendored under .pose/.
	_ = copyFileIn(files, dist, "LICENSE", posemodel.InstancePath(target, "LICENSE"), 0o644)
	_ = copyFileIn(files, dist, "NOTICE", posemodel.InstancePath(target, "NOTICE"), 0o644)
	log("vendored: .pose/LICENSE, .pose/NOTICE", "incorporados: .pose/LICENSE, .pose/NOTICE")

	// 4. Root docs with locale + placeholders. "" is auto-detection's own
	// spelling of English (resolveDocLocale/machineryLocale's return value
	// for the canonical, un-prefixed manual) — treat it exactly like the
	// literal "en" the operator would type, not as an unresolved locale
	// request; logging "locale '' not available" for it would misreport an
	// auto-detected default as a rejected explicit ask.
	docsPrefix := ""
	if locale != "" && locale != "en" {
		if _, err := fs.Stat(dist, "locales/"+locale); err == nil {
			docsPrefix = "locales/" + locale + "/"
			log("locale: %s (docs/templates localized)", "locale: %s (docs/templates localizados)", locale)
			// Machinery already resolved this locale per file in step 1; every
			// overlay directory mirrors its English path exactly under
			// locales/<locale>/ (spec pose-localization-docs-contract).
		} else {
			log("locale '%s' not available — falling back to en", "locale '%s' indisponível — fallback para en", locale)
		}
	}
	replacer := strings.NewReplacer("{{PROJECT_NAME}}", projectName, "{{PROJECT_ID}}", projectID)
	for _, doc := range []string{"AGENTS.md", "POSE.md"} {
		dst := filepath.Join(target, doc)
		b, err := fs.ReadFile(dist, docsPrefix+doc)
		if err != nil {
			b, err = fs.ReadFile(dist, doc)
		}
		if err != nil {
			fmt.Fprintf(stderr, "pose install: %s: %v\n", doc, err)
			return 1
		}
		raw := string(b)
		if doc == "AGENTS.md" {
			// Excerpt the target's own README.md/CLAUDE.md into the
			// "Project context" placeholder before the {{PROJECT_NAME}}
			// token is substituted, so the injected summary still receives
			// it (spec pose-onboarding-context-extraction). A target with
			// neither file leaves raw unchanged.
			raw = injectExtractedProjectContextIn(files, raw, target)
		}
		content := replacer.Replace(raw)
		canonical := content
		// An existing manual is merged, never skipped: engine-owned sections
		// refresh while the instance keeps what it wrote under the sections the
		// canonical manual tags as instance-owned. Skipping (the pre-existing
		// behavior) meant canonical manual content never reached an installed
		// repository at all; --force still resets the file wholesale.
		if existing, readErr := files.ReadFile(dst); readErr == nil && !force {
			// A rerun that switches locale (`pose install <target> --locale
			// pt-BR` over an English instance) hands the merge headings in a
			// different language than what `existing` already has: matching
			// them literally would treat every local section as unknown to
			// the engine and append it as a duplicate instead of recognizing
			// it as the same section (spec
			// pose-upgrade-path-audit-fixes).
			var merged string
			var preserved, dropsContent bool
			delivered := deliveredManualIn(files, target, doc)
			existingResolved := resolveDocLocale(dist, doc, string(existing), "", false)
			targetResolved := strings.TrimSuffix(strings.TrimPrefix(docsPrefix, "locales/"), "/")
			if targetResolved != existingResolved {
				existingCanonicalPrefix := ""
				if existingResolved != "" {
					existingCanonicalPrefix = "locales/" + existingResolved + "/"
				}
				existingCanonical, ecErr := fs.ReadFile(dist, existingCanonicalPrefix+doc)
				var translation map[string]string
				if ecErr == nil {
					translation = buildHeadingTranslation(string(existingCanonical), content)
				}
				merged, preserved = MergeManagedDocAcrossLocale(content, string(existing), translation)
			} else {
				merged, preserved = MergeManagedDoc(content, string(existing))
			}
			// Sections still matching what POSE last delivered are an older
			// release's text; only the rest counts as the instance's (spec
			// pose-manual-merge-backs-up-only-local-edits).
			dropsContent = manualDropsLocalEdits(string(existing), merged, delivered)
			// The instance's sections cite the layout the instance is in
			// (decision of 2026-12-16, spec pose-instance-layout-switch R5).
			merged, respelled := respellManualInLayout(target, merged)
			if respelled > 0 {
				log("%s: %d .pose/ path(s) in the instance's sections now spelled in layout 2", "%s: %d caminho(s) .pose/ nas seções da instância agora na grafia do layout 2", doc, respelled)
			}
			content = merged
			if string(existing) == content {
				if delivered == nil {
					_ = recordDeliveredManualIn(files, target, doc, canonical)
				}
				log("unchanged: %s", "inalterado: %s", doc)
				continue
			}
			// Text the instance wrote inside an engine-owned section body has no
			// heading of its own, so the refresh overwrites it. Keep a copy
			// rather than lose it silently.
			if dropsContent && !noBackup {
				if err := files.WriteFile(dst+".pose-backup", existing, 0o644); err == nil {
					if delivered != nil {
						fmt.Fprintf(stderr, "[pose-install] backed up customized: %s → %s.pose-backup\n", doc, doc)
					} else {
						fmt.Fprintf(stderr, "[pose-install] backed up: %s → %s.pose-backup (no record of what POSE delivered, so a local edit cannot be ruled out)\n", doc, doc)
					}
				}
			}
			if err := files.WriteFile(dst, []byte(content), 0o644); err != nil {
				fmt.Fprintf(stderr, "pose install: %v\n", err)
				return 1
			}
			_ = recordDeliveredManualIn(files, target, doc, canonical)
			if preserved {
				log("merged: %s (instance-owned sections preserved)", "mesclado: %s (seções da instância preservadas)", doc)
			} else {
				log("updated: %s", "atualizado: %s", doc)
			}
			continue
		}
		if err := files.WriteFile(dst, []byte(content), 0o644); err != nil {
			fmt.Fprintf(stderr, "pose install: %v\n", err)
			return 1
		}
		_ = recordDeliveredManualIn(files, target, doc, canonical)
		log("installed: %s", "instalado: %s", doc)
	}

	// 5. MCP points directly at the native binary; no shell wrapper.
	if !skipMCP {
		mcpJSON := filepath.Join(target, ".mcp.json")
		action, err := configureMCPIn(files, mcpJSON, target, projectID)
		if err != nil {
			fmt.Fprintf(stderr, "pose install: .mcp.json: %v\n", err)
			return 1
		}
		switch action {
		case "seeded":
			log("seeded: .mcp.json (server \"pose\")", "semente criada: .mcp.json (servidor \"pose\")")
		case "migrated":
			log("migrated: legacy MCP entry now uses native pose", "migrado: entrada MCP legada agora usa pose nativo")
		case "preserved":
			log("kept existing: .mcp.json (custom configuration)", "mantido existente: .mcp.json (configuração customizada)")
		}
	} else if skipMCP {
		log("MCP: skipped (--skip-mcp)", "MCP: ignorado (--skip-mcp)")
	}

	// 6. Schema stamp + instance dirs + final gate.
	svPath := posemodel.InstancePath(target, "schema-version")
	if _, err := files.Stat(svPath); err != nil {
		schema := posemodel.InstanceSchemaVersion(target)
		_ = files.WriteFile(svPath, []byte(fmt.Sprintf("%d\n", schema)), 0o644)
		log("schema-version stamped: v%d", "schema-version gravado: v%d", schema)
	}
	if rc := cmdInitIn(files, target, io.Discard, stderr); rc != 0 {
		return rc
	}
	// Everything above is already on disk. An index failure here is about the
	// instance's own state — a corrupt changelog fragment, say — not about what
	// this run delivered, so it does not end the run: the final gate reports it,
	// and already knows whether it predates this run and that nothing is rolled
	// back. Returning here said none of that (spec
	// pose-update-reports-what-it-delivered).
	// A repository with history gets its history baseline at adoption: the
	// commits made before POSE are not judged for attribution (ADR
	// history-attribution-baseline, R2).
	if adoption {
		if baseline, recorded := recordHistoryBaseline(files, target); recorded {
			log("history baseline recorded at "+baseline+": earlier commits are not judged for attribution", "linha de base de histórico registrada em "+baseline+": commits anteriores não são julgados na atribuição")
		}
	}
	indexFailed := cmdIndexIn(files, target, nil, io.Discard, stderr) != 0
	if indexFailed {
		log("index failed on instance state (above); machinery delivery is complete", "índice falhou no estado da instância (acima); a entrega da maquinaria está completa")
	}
	log("running native final gate", "executando gate final nativo")
	// The operator's own --locale (or the auto-detected commandLocale) drives
	// this gate's report, not the shell's $LANG — an explicit `pose install
	// --locale en` reporting its own final gate in Portuguese because the
	// shell happens to be pt-BR would read as if the flag had failed
	// (spec pose-upgrade-path-audit-fixes).
	if rc := cmdCheckWithLocaleIn(files, target, []string{"--strict"}, stdout, stderr, commandLocale); rc != 0 {
		fmt.Fprintln(stderr, text("pose install: post-install gate failed (check --strict)", "pose install: gate pós-instalação falhou (check --strict)"))
		if preExistingFailure {
			fmt.Fprintln(stderr, text(
				"pose install: this target already failed the same gate before this run touched anything (see the warning above) — this is very likely pre-existing governance debt in the target, not something this install/update caused.",
				"pose install: este alvo já falhava no mesmo gate antes desta execução tocar em qualquer coisa (veja o aviso acima) — isto é muito provavelmente dívida de governança pré-existente no alvo, não algo causado por este install/update.",
			))
		}
		// The gate runs after every machinery file, doc merge and policy
		// seed is already on disk — this command is not transactional, so
		// failing here does not undo any of it (spec
		// pose-install-gate-failure-recovery-notice, github.com/
		// oseiaspereira88/pose#18). Every overwritten *existing* file has a
		// .pose-backup copy unless --no-backup was passed; newly created
		// files have none but show up as untracked/modified in git status
		// on the git target install already requires (unless
		// --allow-non-git).
		fmt.Fprintln(stderr, text(
			"pose install: files were already written before this failure — this command does not roll back. Recover with the .pose-backup copies (unless --no-backup) and/or `git status`/`git diff` in the target.",
			"pose install: os arquivos já foram gravados antes desta falha — este comando não desfaz a operação. Recupere com as cópias .pose-backup (a menos que --no-backup tenha sido usado) e/ou `git status`/`git diff` no alvo.",
		))
		return 1
	}
	if indexFailed {
		// The gate passed but the index did not: the instance's indexes are
		// stale, which a later command will trip over. Delivery still happened.
		fmt.Fprintln(stderr, text(
			"pose install: machinery was delivered, but `pose index` failed on the instance state reported above — fix it and run `pose index`.",
			"pose install: a maquinaria foi entregue, mas o `pose index` falhou no estado da instância reportado acima — corrija e rode `pose index`.",
		))
		return 1
	}
	log("install complete — POSE is ready in %s", "instalação concluída — POSE pronto em %s", target)
	if newReviewPolicy {
		// An install never ends without a next step (spec pose-setup-command).
		log("next: `pose setup` — identity, the commit gate and capability decisions, one confirmed step at a time", "próximo: `pose setup` — identidade, gate de commit e decisões de capacidades, um passo confirmado por vez")
	}
	return 0
}

// cmdInstall reads and writes the filesystem directly; cmdInstallIn takes the
// operation's files.
func cmdInstall(args []string, stdout, stderr io.Writer) int {
	return cmdInstallIn(posemodel.NativeFiles(), args, stdout, stderr)
}

// recreateClaudeSkillSymlinks (re)links .claude/skills/* to their
// .agents/skills targets. Shared by cmdInstall and the doctor-guided
// "skills.symlinks" fix (spec pose-doctor-guided-remediation) — confined to
// .claude/skills and reversible (rerunning it is a no-op once healthy).
func recreateClaudeSkillSymlinksIn(files posemodel.Files, target string) (linked bool, err error) {
	claudeDir := filepath.Join(target, ".claude", "skills")
	if err := files.MkdirAll(claudeDir, 0o755); err != nil {
		return false, err
	}
	linked = true
	for name, dest := range scaffold.ClaudeSkillLinks {
		link := filepath.Join(claudeDir, name)
		_ = files.Remove(link)
		if err := files.Symlink(dest, link); err != nil {
			linked = false
		}
	}
	return linked, nil
}

// recreateClaudeSkillSymlinks reads and writes the filesystem directly; recreateClaudeSkillSymlinksIn takes the
// operation's files.
func recreateClaudeSkillSymlinks(target string) (linked bool, err error) {
	return recreateClaudeSkillSymlinksIn(posemodel.NativeFiles(), target)
}

func configureMCPIn(files posemodel.Files, path, target, projectID string) (string, error) {
	if _, err := files.Stat(path); os.IsNotExist(err) {
		payload := map[string]any{"mcpServers": map[string]any{"pose": nativeMCPEntry(target, projectID, nil)}}
		return "seeded", writeMCPJSONIn(files, path, payload)
	} else if err != nil {
		return "", err
	}
	raw, err := files.ReadFile(path)
	if err != nil {
		return "", err
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "preserved", nil
	}
	servers, ok := payload["mcpServers"].(map[string]any)
	if !ok {
		return "preserved", nil
	}
	changed := false
	for name, rawEntry := range servers {
		entry, ok := rawEntry.(map[string]any)
		if !ok {
			continue
		}
		env, _ := entry["env"].(map[string]any)
		if legacyMCPEntry(name, entry) {
			servers[name] = nativeMCPEntry(target, projectID, env)
			changed = true
			continue
		}
		// Engines before 6.0.1 stamped "proj." + the directory name verbatim.
		// Only an id no resolver accepts is replaced; a valid one is the
		// instance's declared identity and stays.
		if id, _ := env["POSE_DEFAULT_PROJECT_ID"].(string); (name == "pose" || name == "harne8-pose") && id != "" && posemodel.ValidateSlug(id) != nil {
			env["POSE_DEFAULT_PROJECT_ID"] = projectID
			changed = true
		}
	}
	if !changed {
		return "preserved", nil
	}
	return "migrated", writeMCPJSONIn(files, path, payload)
}

// configureMCP reads and writes the filesystem directly; configureMCPIn takes the
// operation's files.
func configureMCP(path, target, projectID string) (string, error) {
	return configureMCPIn(posemodel.NativeFiles(), path, target, projectID)
}

func legacyMCPEntry(name string, entry map[string]any) bool {
	if name != "pose" && name != "harne8-pose" {
		return false
	}
	return legacyMCPCommand(entry["command"])
}

func legacyMCPCommand(value any) bool {
	command, ok := value.(string)
	if !ok {
		return false
	}
	base := filepath.Base(filepath.Clean(command))
	return base == "pose-mcp-claude" || base == "pose-mcp"
}

func nativeMCPEntry(target, projectID string, existingEnv map[string]any) map[string]any {
	env := map[string]any{}
	for key, value := range existingEnv {
		env[key] = value
	}
	env["POSE_PROJECT_ROOT"] = target
	env["POSE_DEFAULT_PROJECT_ID"] = projectID
	return map[string]any{
		"type":    "stdio",
		"command": "pose",
		"args":    []string{"serve-mcp", "--stdio"},
		"env":     env,
	}
}

func writeMCPJSONIn(files posemodel.Files, path string, payload map[string]any) error {
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomicIn(files, path, append(raw, '\n'), 0o644)
}

// writeMCPJSON reads and writes the filesystem directly; writeMCPJSONIn takes the
// operation's files.
func writeMCPJSON(path string, payload map[string]any) error {
	return writeMCPJSONIn(posemodel.NativeFiles(), path, payload)
}

func isDirIn(files posemodel.Files, p string) bool {
	fi, err := files.Stat(p)
	return err == nil && fi.IsDir()
}

// isDir reads and writes the filesystem directly; isDirIn takes the
// operation's files.
func isDir(p string) bool {
	return isDirIn(posemodel.NativeFiles(), p)
}

func copyTreeIntoIn(files posemodel.Files, src fs.FS, sourceRoot, destinationRoot string, noBackup bool, stderr io.Writer, target string) error {
	return fs.WalkDir(src, sourceRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(filepath.FromSlash(sourceRoot), filepath.FromSlash(path))
		if err != nil {
			return err
		}
		destination := filepath.Join(destinationRoot, rel)
		if entry.IsDir() {
			return files.MkdirAll(destination, 0o755)
		}
		return copyFileWithBackupIn(files, src, path, destination, filePerm(path), noBackup, stderr, target)
	})
}

// copyTreeInto reads and writes the filesystem directly; copyTreeIntoIn takes the
// operation's files.
func copyTreeInto(src fs.FS, sourceRoot, destinationRoot string, noBackup bool, stderr io.Writer, target string) error {
	return copyTreeIntoIn(posemodel.NativeFiles(), src, sourceRoot, destinationRoot, noBackup, stderr, target)
}

func copyFileWithBackupIn(files posemodel.Files, src fs.FS, path, dst string, perm os.FileMode, noBackup bool, stderr io.Writer, target string) error {
	b, err := fs.ReadFile(src, path)
	if err != nil {
		return err
	}
	if err := files.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}

	if _, err := files.Stat(dst); err == nil {
		existing, err := files.ReadFile(dst)
		if err == nil {
			if bytes.Equal(existing, b) {
				return nil
			}
			if !noBackup {
				backupDst := dst + ".pose-backup"
				if err := files.WriteFile(backupDst, existing, perm); err == nil {
					relDst, _ := filepath.Rel(target, dst)
					fmt.Fprintf(stderr, "[pose-install] backed up customized: %s → %s.pose-backup\n", relDst, relDst)
				}
			}
		}
	}

	return files.WriteFile(dst, b, perm)
}

// copyFileWithBackup reads and writes the filesystem directly; copyFileWithBackupIn takes the
// operation's files.
func copyFileWithBackup(src fs.FS, path, dst string, perm os.FileMode, noBackup bool, stderr io.Writer, target string) error {
	return copyFileWithBackupIn(posemodel.NativeFiles(), src, path, dst, perm, noBackup, stderr, target)
}

func copyFileIn(files posemodel.Files, src fs.FS, path, dst string, perm os.FileMode) error {
	b, err := fs.ReadFile(src, path)
	if err != nil {
		return err
	}
	if err := files.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return files.WriteFile(dst, b, perm)
}

// copyFile reads and writes the filesystem directly; copyFileIn takes the
// operation's files.
func copyFile(src fs.FS, path, dst string, perm os.FileMode) error {
	return copyFileIn(posemodel.NativeFiles(), src, path, dst, perm)
}

func filePerm(path string) os.FileMode {
	if strings.HasSuffix(path, ".sh") || path == "pose" || strings.HasSuffix(path, ".py") {
		return 0o755
	}
	return 0o644
}

func inTarget(dir string, fn func() int) int {
	old, err := os.Getwd()
	if err != nil {
		return 1
	}
	if err := os.Chdir(dir); err != nil {
		return 1
	}
	defer func() { _ = os.Chdir(old) }()
	return fn()
}

// recordHistoryBaseline writes HEAD as the artifact policy's history baseline
// when the repository has a commit and the policy names none.
func recordHistoryBaseline(files posemodel.Files, root string) (string, bool) {
	path := posemodel.InstancePath(root, "policy/artifacts.json")
	raw, err := files.ReadFile(path)
	if err != nil {
		return "", false
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil || doc == nil {
		return "", false
	}
	if value, _ := doc["history_baseline"].(string); value != "" {
		return "", false
	}
	head, err := posemodel.DeliveryGit(files, root, 4096, "rev-parse", "--verify", "-q", "HEAD^{commit}")
	if err != nil {
		return "", false
	}
	baseline := strings.TrimSpace(string(head))
	if baseline == "" {
		return "", false
	}
	doc["history_baseline"] = baseline
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil || writeAtomicIn(files, path, append(out, '\n'), 0o644) != nil {
		return "", false
	}
	return baseline, true
}

// isProjectDeclarationStaging reports whether name is exactly the staging
// name the project declaration's publisher gives its file.
func isProjectDeclarationStaging(name string) bool {
	digits, ok := strings.CutPrefix(name, ".project.json.")
	if !ok {
		return false
	}
	digits, ok = strings.CutSuffix(digits, ".tmp")
	if !ok || digits == "" {
		return false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
