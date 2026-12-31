package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/core"
	"github.com/harne8/pose-mcp/internal/pose"
)

var scaffoldSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

func scaffoldSlugify(value string) string {
	slug := strings.ToLower(value)
	slug = regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(slug, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		return "task"
	}
	return slug
}

// cmdNewSpec is the native parity implementation of pose-new-spec.sh.
// cmdNewSpecQualified is a distinct verb so a pre-contract binary rejects the
// operation before its permissive new-spec parser can ignore --task.
func cmdNewSpecQualified(root string, args []string, stdout, stderr io.Writer) int {
	var taskRef, expectedContext string
	for i := 0; i < len(args); i++ {
		if (args[i] == "--task" || args[i] == "--expect-context") && i+1 < len(args) {
			if args[i] == "--task" {
				taskRef = args[i+1]
			} else {
				expectedContext = args[i+1]
			}
			i++
		}
	}
	ref, err := pose.ParseArtifactRef(taskRef)
	if err != nil || ref.Project == "" || ref.Kind != "spec" || expectedContext == "" {
		render(io.Discard, stderr).Failure("new-spec-qualified requires --task xref:<project>/spec:<slug> and --expect-context <digest>")
		return 2
	}
	return cmdNewSpec(root, args, stdout, stderr)
}

func cmdNewSpec(root string, args []string, stdout, stderr io.Writer) int {
	locale := cliLocaleValue()
	if len(args) == 0 {
		render(io.Discard, stderr).Usage(cliText(locale, "Usage: pose new-spec <feature-slug> [--folder] [--legacy] [--task <artifact-ref>] [--expect-context <digest>]", "Uso: pose new-spec <feature-slug> [--folder] [--legacy] [--task <artifact-ref>] [--expect-context <digest>]"))
		return 2
	}
	slug := ""
	taskRef := ""
	expectedContext := ""
	isFolder := false
	isLegacy := false
	surface := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--folder", "--dated", "--dir":
			isFolder = true
		case "--legacy":
			isLegacy = true
		case "--flat":
			// flat is default
		case "--surface":
			if i+1 >= len(args) {
				render(io.Discard, stderr).Failure("--surface requires minimal, standard or full")
				return 2
			}
			i++
			surface = args[i]
			if surface != pose.SpecSurfaceMinimal && surface != pose.SpecSurfaceStandard && surface != pose.SpecSurfaceFull {
				render(io.Discard, stderr).Failure("--surface requires minimal, standard or full")
				return 2
			}
		case "--task", "--expect-context":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				render(io.Discard, stderr).Failure(cliText(locale, "task/context option requires a value", "a opção de tarefa/contexto exige um valor"))
				return 2
			}
			i++
			if a == "--task" {
				if taskRef != "" {
					render(io.Discard, stderr).Failure("duplicate --task")
					return 2
				}
				taskRef = args[i]
			} else {
				if expectedContext != "" {
					render(io.Discard, stderr).Failure("duplicate --expect-context")
					return 2
				}
				expectedContext = args[i]
			}
		default:
			if strings.HasPrefix(a, "-") {
				render(io.Discard, stderr).Failure("unknown option: " + a)
				return 2
			}
			if slug == "" {
				slug = a
			} else {
				render(io.Discard, stderr).Failure(cliText(locale, "only one spec slug is allowed", "informe apenas um slug de spec"))
				return 2
			}
		}
	}
	if slug == "" || !scaffoldSlug.MatchString(slug) {
		render(io.Discard, stderr).Usage(cliText(locale, "Usage: pose new-spec <feature-slug> [--folder] [--legacy] [--task <artifact-ref>] [--expect-context <digest>]", "Uso: pose new-spec <feature-slug> [--folder] [--legacy] [--task <artifact-ref>] [--expect-context <digest>]"))
		return 2
	}
	if taskRef == "" {
		taskRef = "spec:" + slug
	}
	requestedTask, err := pose.ParseArtifactRef(taskRef)
	if err != nil || requestedTask.Kind != "spec" || requestedTask.Slug != slug {
		render(io.Discard, stderr).Failure(cliText(locale, "--task must identify this spec slug", "--task deve identificar este slug de spec"))
		return 2
	}
	context, resolver, currentProject, err := cliAgentContext(root, taskRef)
	if err != nil {
		render(io.Discard, stderr).Failure("project context unavailable: " + err.Error())
		return 1
	}
	if context.TaskResolution == nil {
		render(io.Discard, stderr).Failure("task context unavailable")
		return 1
	}
	resolution := context.TaskResolution
	if resolution.Resolved {
		canonical := context.Authority.String()
		render(stdout, stderr).Table(cliout.Table{Header: []string{"Canonical spec", "Status"}, Rows: [][]string{{canonical, resolution.Status}}})
		return 0
	}
	if resolution.State != "unknown-spec" {
		render(io.Discard, stderr).Failure("task authority cannot be created: " + resolution.State)
		return 1
	}
	if context.Authority == nil {
		render(io.Discard, stderr).Failure("task authority is unresolved")
		return 1
	}
	store, crossProject, err := cliAuthorizedWriteStore(root, context.Authority.Project, resolver, currentProject)
	if err != nil {
		render(io.Discard, stderr).Failure(err.Error())
		return 1
	}
	if crossProject && expectedContext == "" {
		render(io.Discard, stderr).Failure("cross-project write requires --expect-context from pose context")
		return 1
	}
	if expectedContext != "" && context.ContextRevision != expectedContext {
		render(io.Discard, stderr).Failure("stale-context; rerun pose context and retry")
		return 1
	}
	templatePath := pose.InstancePath(root, "templates/spec.md")
	if crossProject {
		templatePath = pose.InstancePath(store.Root, "templates/spec.md")
	}
	template, err := os.ReadFile(templatePath)
	if err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: template not found: %s\n", "Erro: template ausente: %s\n"), templatePath)
		return 2
	}
	today := core.SystemClock().Now().UTC().Format("2006-01-02")
	content := strings.ReplaceAll(string(template), "<feature-slug>", slug)
	content = strings.ReplaceAll(content, "<YYYY-MM-DD>", today)
	content = strings.ReplaceAll(content, "<created_at>", today)
	if surface != "" {
		content = applySpecSurface(content, surface)
	}

	var targetPath string
	if isFolder {
		targetPath = filepath.Join(pose.InstancePath(store.Root, "specs"), today+"-"+slug, "spec.md")
	} else if isLegacy {
		targetPath = filepath.Join(pose.InstancePath(store.Root, "specs"), slug, "spec.md")
	} else {
		// Default: modern dated flat file (conforming format)
		targetPath = filepath.Join(pose.InstancePath(store.Root, "specs"), today+"-"+slug+".md")
	}

	if expectedContext != "" {
		latest, _, _, err := cliAgentContext(root, taskRef)
		if err != nil || latest.ContextRevision != expectedContext {
			render(io.Discard, stderr).Failure("stale-context; rerun pose context and retry")
			return 1
		}
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: creating spec dir: %v\n", "Erro: criar diretório de spec: %v\n"), err)
		return 1
	}

	if expectedContext != "" {
		latest, _, _, err := cliAgentContext(root, taskRef)
		if err != nil || latest.ContextRevision != expectedContext {
			render(io.Discard, stderr).Failure("stale-context; rerun pose context and retry")
			return 1
		}
	}
	file, err := os.OpenFile(targetPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: writing spec: %v\n", "Erro: escrever spec: %v\n"), err)
		return 1
	}
	if _, err := file.Write([]byte(content)); err != nil {
		_ = file.Close()
		fmt.Fprintf(stderr, cliText(locale, "Error: writing spec: %v\n", "Erro: escrever spec: %v\n"), err)
		return 1
	}
	if err := file.Close(); err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: writing spec: %v\n", "Erro: escrever spec: %v\n"), err)
		return 1
	}
	fmt.Fprintf(stdout, cliText(locale, "Spec created: %s (status: draft)\n", "Spec criada: %s (status: draft)\n"), targetPath)
	return 0
}

func cmdNewADR(root string, args []string, stdout, stderr io.Writer) int {
	locale := cliLocaleValue()
	title := strings.TrimSpace(strings.Join(args, " "))
	if title == "" {
		writeContractLine(stderr, cliText(locale, "Usage: pose new-adr <title>", "Uso: pose new-adr <título>"))
		return 2
	}
	slug := scaffoldSlugify(title)
	path := filepath.Join(pose.InstancePath(root, "adr"), core.SystemClock().Now().Format("2006-01-02")+"-"+slug+".md")
	if _, err := os.Stat(path); err == nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: ADR already exists: %s\n", "Erro: ADR já existe: %s\n"), path)
		return 1
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: creating ADR: %v\n", "Erro: criar ADR: %v\n"), err)
		return 1
	}
	content := fmt.Sprintf("# ADR: %s\n\n## Status\nProposed\n\n## Context\n\n## Decision\n\n## Consequences\n", title)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: writing ADR: %v\n", "Erro: escrever ADR: %v\n"), err)
		return 1
	}
	fmt.Fprintf(stdout, cliText(locale, "ADR created: %s\n", "ADR criada: %s\n"), path)
	return 0
}

func cmdNewKnowledge(root string, args []string, stdout, stderr io.Writer) int {
	locale := cliLocaleValue()
	owner, sensitivity, ttl := "@pose-maintainers", "public-internal", 30
	positionals := []string{}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--type":
			if i+1 >= len(args) || len(positionals) > 0 {
				return 2
			}
			i++
			positionals = append(positionals, args[i])
		case "--owner":
			if i+1 >= len(args) || args[i+1] == "" {
				writeContractLine(stderr, cliText(locale, "Error: --owner requires a value.", "Erro: --owner exige um valor."))
				return 2
			}
			i++
			owner = args[i]
		case "--ttl-days":
			if i+1 >= len(args) {
				writeContractLine(stderr, cliText(locale, "Error: --ttl-days requires an integer greater than zero.", "Erro: --ttl-days exige inteiro > 0."))
				return 2
			}
			i++
			if _, err := fmt.Sscanf(args[i], "%d", &ttl); err != nil || ttl < 1 || ttl > 90 {
				fmt.Fprintln(stderr, cliText(locale, "Error: --ttl-days is outside the allowed range (1..90).", "Erro: --ttl-days fora do intervalo permitido (1..90)."))
				return 2
			}
		case "--restricted":
			sensitivity = "restricted"
		default:
			if strings.HasPrefix(args[i], "--") {
				fmt.Fprintf(stderr, cliText(locale, "Error: unknown option: %s\n", "Erro: opção desconhecida: %s\n"), args[i])
				return 2
			}
			positionals = append(positionals, args[i])
		}
	}
	if len(positionals) != 2 {
		fmt.Fprintln(stderr, cliText(locale, "Usage: pose new-knowledge [--type] <type> <slug> [--owner @owner] [--ttl-days N] [--restricted]", "Uso: pose new-knowledge [--type] <type> <slug> [--owner @owner] [--ttl-days N] [--restricted]"))
		return 2
	}
	kind, slug := positionals[0], scaffoldSlugify(positionals[1])
	if kind != "handoff" && kind != "note" && kind != "decision-log" && kind != "briefing" {
		fmt.Fprintln(stderr, cliText(locale, "Error: invalid <type>: use handoff|note|decision-log|briefing.", "Erro: <type> inválido: use handoff|note|decision-log|briefing."))
		return 2
	}
	templatePath := pose.InstancePath(root, "templates/knowledge.md")
	template, err := os.ReadFile(templatePath)
	if err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: template not found: %s\n", "Erro: template ausente: %s\n"), templatePath)
		return 2
	}
	now := core.SystemClock().Now().UTC()
	date := now.Format("2006-01-02")
	path := filepath.Join(pose.InstancePath(root, "knowledge"), date+"-"+kind+"-"+slug+".md")
	if _, err := os.Stat(path); err == nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: artifact already exists: %s\n", "Erro: artefato já existe: %s\n"), path)
		return 1
	}
	replacements := map[string]string{"<type>": kind, "<slug>": slug, "<owner>": owner, "<sensitivity>": sensitivity, "<created_at>": date, "<last_reviewed_at>": date, "<expires_at>": now.AddDate(0, 0, ttl).Format("2006-01-02")}
	content := string(template)
	for from, to := range replacements {
		content = strings.ReplaceAll(content, from, to)
	}
	if kind == "briefing" {
		if pose.ValidateSlug(slug) != nil || strings.ContainsAny(owner, "\r\n") {
			return 2
		}
		content = strings.Replace(content, "source_refs:", "decided_by:\npromoted_to:\nsource_refs:", 1)
		if i := strings.Index(content, "\n## "); i >= 0 {
			content = content[:i]
		}
		content += briefingQuestions(locale)
		dir, err := pose.OpenInstanceDir(root, pose.InstanceRel(root, "knowledge"), true)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		defer dir.Close()
		file, err := dir.OpenFile(filepath.Base(path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		_, writeErr := file.WriteString(content)
		if closeErr := file.Close(); writeErr != nil || closeErr != nil {
			return 1
		}
		fmt.Fprintln(stdout, path)
		return 0
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: creating knowledge artifact: %v\n", "Erro: criar knowledge: %v\n"), err)
		return 1
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: writing knowledge artifact: %v\n", "Erro: escrever knowledge: %v\n"), err)
		return 1
	}
	fmt.Fprintf(stdout, cliText(locale, "Knowledge artifact created: %s\n", "Artefato de knowledge criado: %s\n"), path)
	return 0
}

// cmdNewRoadmap is the native parity implementation of pose-new-roadmap.sh.
func cmdNewRoadmap(root string, args []string, stdout, stderr io.Writer) int {
	locale := cliLocaleValue()
	if len(args) != 1 || !scaffoldSlug.MatchString(args[0]) {
		fmt.Fprintln(stderr, cliText(locale, "Usage: pose new-roadmap <roadmap-slug>", "Uso: pose new-roadmap <roadmap-slug>"))
		return 2
	}
	slug := args[0]
	templatePath := pose.InstancePath(root, "templates/roadmap.md")
	template, err := os.ReadFile(templatePath)
	if err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: template not found: %s\n", "Erro: template ausente: %s\n"), templatePath)
		return 2
	}
	path := filepath.Join(pose.InstancePath(root, "roadmaps"), slug+".md")
	if _, err := os.Stat(path); err == nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: roadmap already exists: %s\n", "Erro: roadmap já existe: %s\n"), path)
		return 1
	}
	content := strings.ReplaceAll(string(template), "<roadmap-slug>", slug)
	content = strings.ReplaceAll(content, "<YYYY-MM-DD>", core.SystemClock().Now().UTC().Format("2006-01-02"))
	content = strings.ReplaceAll(content, "<created_at>", core.SystemClock().Now().UTC().Format("2006-01-02"))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: creating roadmap: %v\n", "Erro: criar roadmap: %v\n"), err)
		return 1
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: writing roadmap: %v\n", "Erro: escrever roadmap: %v\n"), err)
		return 1
	}
	fmt.Fprintf(stdout, cliText(locale, "Roadmap created: %s (status: draft)\n", "Roadmap criado: %s (status: draft)\n"), path)
	return 0
}

// applySpecSurface records the surface in the frontmatter and, for minimal,
// drops what a small change does not need (spec
// pose-progressive-spec-surface): the planner-local Tasks section and the
// Final Report subsections `pose specs facts` derives. Intent, requirements,
// artifacts, the requirement trace and follow-ups stay.
var templateSurfaceKey = regexp.MustCompile(`(?m)^surface:[^\n]*$`)

func applySpecSurface(content, surface string) string {
	// The template already carries a commented `surface:` key; fill it rather
	// than adding a second one (spec pose-spec-surface-single-key).
	if loc := templateSurfaceKey.FindStringIndex(content); loc != nil {
		content = content[:loc[0]] + "surface: " + surface + content[loc[1]:]
	} else {
		content = strings.Replace(content, "\ntask_type:", "\nsurface: "+surface+"\ntask_type:", 1)
	}
	if surface != pose.SpecSurfaceMinimal {
		return content
	}
	parts := strings.Split(content, "\n## ")
	kept := []string{parts[0]}
	for _, part := range parts[1:] {
		heading := strings.TrimSpace(strings.TrimLeft(strings.SplitN(part, "\n", 2)[0], "0123456789. "))
		if heading == "Tasks" || heading == "Decisions" {
			continue
		}
		if heading == "Final Report" {
			sub := strings.Split(part, "\n### ")
			report := []string{sub[0]}
			for _, section := range sub[1:] {
				name := strings.TrimSpace(strings.SplitN(section, "\n", 2)[0])
				if name == "Files and modules changed" || name == "Validation executed" {
					continue
				}
				report = append(report, section)
			}
			part = strings.Join(report, "\n### ") + "\n<!-- Files changed and checks run are derived: `pose specs facts <slug>`. -->\n"
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, "\n## ")
}
