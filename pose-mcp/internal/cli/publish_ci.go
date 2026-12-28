package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

type publicationRun struct {
	ID         int64  `json:"id"`
	Head       string `json:"head_sha"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

var githubProject = regexp.MustCompile(`^[a-zA-Z0-9][-a-zA-Z0-9]*/[a-zA-Z0-9_.-]+$`)

// Resolve the push URL, which may differ from the fetch URL. Never pass
// remote credentials or an arbitrary host to an authenticated client.
func publicationProject(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.ContainsAny(raw, "\r\n") {
		return ""
	}
	project, ssh := strings.CutPrefix(raw, "git@github.com:")
	if !ssh {
		u, err := url.Parse(raw)
		if err != nil || !strings.EqualFold(u.Host, "github.com") || (u.Scheme != "https" && u.Scheme != "ssh") || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" {
			return ""
		}
		project = strings.TrimPrefix(u.Path, "/")
	}
	project = strings.TrimSuffix(strings.TrimSuffix(project, "/"), ".git")
	if !githubProject.MatchString(project) || strings.HasSuffix(project, "/.") || strings.HasSuffix(project, "/..") {
		return ""
	}
	return project
}

func publicationRuns(ctx context.Context, project, head string) ([]publicationRun, error) {
	var runs []publicationRun
	for page := 1; page <= 10; page++ {
		path := fmt.Sprintf("repos/%s/actions/runs?head_sha=%s&per_page=100&page=%d", project, head, page)
		cmd := core.SystemProcesses().NewProcessContext(ctx, "gh", "api", "--hostname", "github.com", path, "--jq", `{total_count,workflow_runs:[.workflow_runs[]|{id,head_sha,name,status,conclusion}]}`)
		cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1")
		cmd.WaitDelay = publishStepGrace
		output := &publishTail{limit: 1 << 20}
		cmd.Stdout = output
		if err := core.SystemProcesses().Run(cmd); err != nil || output.truncated {
			return nil, errors.New("consulta ao GitHub Actions indisponível")
		}
		var response struct {
			Total *int             `json:"total_count"`
			Runs  []publicationRun `json:"workflow_runs"`
		}
		if json.Unmarshal(output.buf, &response) != nil || response.Total == nil || *response.Total < 0 || response.Runs == nil {
			return nil, errors.New("resposta de CI inválida")
		}
		runs = append(runs, response.Runs...)
		if len(runs) == *response.Total {
			return runs, nil
		}
		if len(response.Runs) != 100 {
			break
		}
	}
	return nil, errors.New("lista de execuções incompleta")
}

// A push may precede workflow registration. Require two consecutive,
// complete terminal observations of the same run set, including retries.
func watchPublication(ctx context.Context, head string, list func(context.Context) ([]publicationRun, error), interval time.Duration) (string, error) {
	var previous []publicationRun
	seen := map[int64]bool{}
	for poll := 0; ; poll++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		runs, err := list(ctx)
		if err != nil {
			return "", err
		}
		if len(runs) == 0 && poll >= 6 {
			return "", errors.New("nenhuma execução encontrada para o commit")
		}
		ids := map[int64]bool{}
		complete := len(runs) > 0
		for _, run := range runs {
			if run.Head != head || run.ID <= 0 || ids[run.ID] || run.Status == "" {
				return "", errors.New("identidade ou estado de CI inválido")
			}
			ids[run.ID] = true
			seen[run.ID] = true
			if run.Status != "completed" || run.Conclusion == "" {
				complete = false
			}
		}
		if len(ids) != len(seen) {
			return "", errors.New("uma execução de CI deixou de ser observável")
		}
		slices.SortFunc(runs, func(a, b publicationRun) int {
			if a.ID < b.ID {
				return -1
			}
			if a.ID > b.ID {
				return 1
			}
			return 0
		})
		if complete && slices.Equal(previous, runs) {
			results := make([]string, 0, len(runs))
			failed := false
			for _, run := range runs {
				switch run.Conclusion {
				case "success", "neutral", "skipped":
				case "failure", "cancelled", "timed_out", "action_required", "stale", "startup_failure":
					failed = true
				default:
					return "", fmt.Errorf("conclusão desconhecida na execução %d", run.ID)
				}
				name := strings.Join(strings.Fields(scrubbedOutputTail(run.Name)), " ")
				results = append(results, fmt.Sprintf("%s (#%d) %s", name, run.ID, run.Conclusion))
			}
			result := strings.Join(results, ", ")
			if failed {
				return result, errors.New("CI falhou após o push")
			}
			return result, nil
		}
		previous = nil
		if complete {
			previous = slices.Clone(runs)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(interval):
		}
	}
}

func observePublication(root, remote, head, mode string) (string, error) {
	if mode == settingapi.CIObservationSkip {
		return "CI não observado (delivery.ci_observation=skip)", nil
	}
	raw, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "remote", "get-url", "--push", "--all", remote))
	if err != nil {
		return "CI não observado", errors.New("destino do push indisponível")
	}
	if strings.Contains(strings.TrimSpace(string(raw)), "\n") {
		return "CI não observado", errors.New("múltiplos destinos de push")
	}
	project := publicationProject(string(raw))
	if project == "" {
		return "CI não observado (destino sem suporte a GitHub Actions)", nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	result, err := watchPublication(ctx, head, func(ctx context.Context) ([]publicationRun, error) {
		request, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return publicationRuns(request, project, head)
	}, 5*time.Second)
	if result == "" {
		return "CI não observado", err
	}
	return "CI observado: " + result, err
}

// Report the same observation in the step and the publication closeout.
// A failed observation cannot change the fact that the push already ran.
func reportPublicationCI(r publishReporter, head, summary string) {
	r.ContractLine("publish.ci=" + summary)
	r.ContractLine("publish.closeout=" + head + " " + summary)
}
