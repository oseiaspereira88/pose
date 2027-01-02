package delegation

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	DelegationTaskPromptMaxBytes = 1 << 20
)

// DelegationTaskUsageError is a request the policy or the flags refuse before
// anything runs: the command exits 2.
type DelegationTaskUsageError struct{ Msg string }

func (e *DelegationTaskUsageError) Error() string { return "pose: " + e.Msg }

func taskUsage(format string, args ...any) error {
	return &DelegationTaskUsageError{Msg: fmt.Sprintf(format, args...)}
}

// DelegationTaskRequest is what a caller asks a task to be.
type DelegationTaskRequest struct {
	Agent     string
	Access    string
	Dir       string
	Prompt    string
	AddDirs   []string
	Effort    string
	NoNetwork bool
	Record    bool
	Label     string
	Lead      string
	Routing   *DelegationRoutingRecord
	// Session is a session POSE never recorded that the task continues with
	// the agent's resume command (spec pose-delegation-parity-gate SA-07).
	Session string
	// OnStart is called once the attempt's marker is written, as for every
	// delegated run.
	OnStart func(attempt string) error
}

// DelegationTaskPlan is what a task run will do.
type DelegationTaskPlan struct {
	DelegationTaskRequest
	Config     DelegationAgent
	Template   []string
	OutsideGit bool
	Warnings   []string
	// Existing is the recorded continuation a repeated resume or handoff
	// returns instead of running again.
	Existing       *ReviewRun
	Adapter        ReviewerAdapter
	EnvUnset       []string
	Predecessor    *ReviewRun
	Handoff        bool
	HandoffSection string
	ResumedSession string
	ProcessTimeout time.Duration
}

// DelegationAccessWarning names what the full access disables (R2).
const DelegationAccessWarning = "--access full runs the agent with no sandbox and no approval prompts, acting on the real working directory with every permission your user has"

// PlanTask checks a request against policy. outsideGit reports whether a
// directory is in no Git repository.
func PlanTask(policy DelegationPolicy, req DelegationTaskRequest, host Host, outsideGit func(string) bool) (DelegationTaskPlan, error) {
	if req.Access == "" {
		req.Access = policy.TaskDefaultAccess()
	}
	if !slices.Contains(DelegationAccessLevels, req.Access) {
		return DelegationTaskPlan{}, taskUsage("--access takes %s", strings.Join(DelegationAccessLevels, ", "))
	}
	agent, ok := policy.Agents[req.Agent]
	if !ok {
		return DelegationTaskPlan{}, taskUsage("no agent %q is configured", req.Agent)
	}
	template := agent.Commands[req.Access]
	if req.Session != "" {
		if !externalSessionRE.MatchString(req.Session) {
			return DelegationTaskPlan{}, taskUsage("--session takes a session id of 6 to 256 letters, digits, '.', '_', ':' or '-'")
		}
		template = TaskResumeTemplate(agent, req.Access)
		if len(template) == 0 {
			return DelegationTaskPlan{}, taskUsage("agent %s declares no resume command for --access %s", req.Agent, req.Access)
		}
	}
	if len(template) == 0 {
		return DelegationTaskPlan{}, taskUsage("agent %s declares no %s command", req.Agent, req.Access)
	}
	if err := validateTaskPrompt(req.Prompt); err != nil {
		return DelegationTaskPlan{}, err
	}
	dir, err := taskDirectory(req.Dir)
	if err != nil {
		return DelegationTaskPlan{}, err
	}
	req.Dir = dir
	plan := DelegationTaskPlan{DelegationTaskRequest: req, Config: agent, Template: template, EnvUnset: policy.EnvUnset, ResumedSession: req.Session}
	if err := plan.checkFlags(); err != nil {
		return DelegationTaskPlan{}, err
	}
	plan.Adapter, _ = policy.AgentAdapter(req.Agent, DelegationPurposeTask)
	plan.Adapter.Command = template
	if _, err := ResolveReviewerContainment(plan.Adapter, host); err != nil {
		return DelegationTaskPlan{}, err
	}
	plan.OutsideGit = outsideGit(dir)
	if err := plan.checkOutsideGit(); err != nil {
		return DelegationTaskPlan{}, err
	}
	if req.Access == DelegationAccessFull {
		plan.Warnings = append(plan.Warnings, DelegationAccessWarning)
	}
	return plan, nil
}

// checkFlags applies the rules of --add-dir, --effort and --no-network (R3).
func (p DelegationTaskPlan) checkFlags() error {
	if p.NoNetwork {
		if p.Access == DelegationAccessWrite || p.Access == DelegationAccessFull {
			return taskUsage("--no-network cannot be enforced with --access %s, which lets the agent reach the network through what it runs", p.Access)
		}
		if len(p.Config.NoNetworkArgs) == 0 || !slices.Contains(p.Template, "{no_network}") {
			return taskUsage("agent %s cannot enforce --no-network: it declares no no_network_args for its %s command", p.Agent, p.Access)
		}
	}
	if len(p.AddDirs) > 0 && (len(p.Config.AddDirArgs) == 0 || !slices.Contains(p.Template, "{add_dirs}")) {
		return taskUsage("agent %s cannot take --add-dir: it declares no add_dir_args for its %s command", p.Agent, p.Access)
	}
	for i, dir := range p.AddDirs {
		abs, err := taskDirectory(dir)
		if err != nil {
			return err
		}
		p.AddDirs[i] = abs
	}
	if p.Effort != "" {
		if p.Config.Effort == nil || p.Config.Effort.Levels[p.Effort] == nil {
			return taskUsage("agent %s declares no effort level %q", p.Agent, p.Effort)
		}
		if !slices.Contains(p.Template, "{effort}") {
			return taskUsage("agent %s's %s command takes no {effort}", p.Agent, p.Access)
		}
	}
	return nil
}

// checkOutsideGit refuses a task outside Git whose agent declares
// outside_git_args its template has no place for: they would be dropped (B7).
func (p DelegationTaskPlan) checkOutsideGit() error {
	if p.OutsideGit && len(p.Config.OutsideGitArgs) > 0 && !slices.Contains(p.Template, "{outside_git}") {
		return taskUsage("%s is in no Git repository and agent %s declares outside_git_args, but its %s command has no {outside_git}", p.Dir, p.Agent, p.Access)
	}
	return nil
}

// externalSessionRE is the shape of a session a caller names: an
// identifier, never something a template could read as more than one
// argument.
var externalSessionRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{5,255}$`)

// TaskResumeTemplate is the command that resumes a task of access: the
// agent's resume.commands for it, or resume.command for read.
func TaskResumeTemplate(agent DelegationAgent, access string) []string {
	if agent.Resume == nil {
		return nil
	}
	if argv := agent.Resume.Commands[access]; len(argv) > 0 {
		return argv
	}
	if access == DelegationAccessRead {
		return agent.Resume.Command
	}
	return nil
}

func validateTaskPrompt(prompt string) error {
	switch {
	case strings.TrimSpace(prompt) == "":
		return taskUsage("the prompt is empty")
	case len(prompt) > DelegationTaskPromptMaxBytes:
		return taskUsage("the prompt exceeds %d bytes", DelegationTaskPromptMaxBytes)
	case !utf8.ValidString(prompt):
		return taskUsage("the prompt is not UTF-8 text")
	}
	return nil
}

func taskDirectory(dir string) (string, error) {
	if dir == "" {
		dir = "."
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", taskUsage("directory %s: %v", dir, err)
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return "", taskUsage("%s is not a directory", abs)
	}
	return abs, nil
}

// TaskArgv is the argv a task runs, as it may be shown or recorded: a
// session it resumes stays {session}, never its value (review round 1, B1).
func (p DelegationTaskPlan) TaskArgv(output string) []string {
	session := ""
	if p.ResumedSession != "" {
		session = "{session}"
	}
	return p.Argv(output, session)
}

// Argv is the access template with the task's fragments in place of
// {add_dirs}, {no_network} and {outside_git}, then the output, session and
// effort placeholders every delegated run fills.
func (p DelegationTaskPlan) Argv(output, session string) []string {
	var expanded []string
	for _, arg := range p.Template {
		switch arg {
		case "{add_dirs}":
			for _, dir := range p.AddDirs {
				for _, part := range p.Config.AddDirArgs {
					if part == "{dir}" {
						part = dir
					}
					expanded = append(expanded, part)
				}
			}
		case "{no_network}":
			if p.NoNetwork {
				expanded = append(expanded, p.Config.NoNetworkArgs...)
			}
		case "{outside_git}":
			if p.OutsideGit {
				expanded = append(expanded, p.Config.OutsideGitArgs...)
			}
		default:
			expanded = append(expanded, arg)
		}
	}
	return ReviewerArgv(expanded, output, session, p.Effort, p.Config.Effort)
}

// TaskBudgetPolicy is the policy view the attempt's continuation budget reads.
func TaskBudgetPolicy(policy DelegationPolicy) ReviewersPolicy {
	view := ReviewersPolicy{Adapters: map[string]ReviewerAdapter{}}
	for name := range policy.Agents {
		view.Adapters[name], _ = policy.AgentAdapter(name, DelegationPurposeTask)
	}
	return view
}

func TaskContinuationPlan(policy DelegationPolicy, prior ReviewRun, agentName string, template []string, prompt string, left time.Duration, outsideGit func(string) bool) (DelegationTaskPlan, error) {
	if err := validateTaskPrompt(prompt); err != nil {
		return DelegationTaskPlan{}, err
	}
	agent := policy.Agents[agentName]
	req := DelegationTaskRequest{Agent: agentName, Access: prior.Access, Dir: prior.Dir, Prompt: prompt, AddDirs: prior.AddDirs, NoNetwork: prior.NoNetwork, Record: prior.Recorded}
	if prior.Adapter == agentName {
		// A resume keeps the effort the run was started with (F1); another
		// agent declares its own levels.
		req.Effort = prior.Effort
	}
	plan := DelegationTaskPlan{DelegationTaskRequest: req, Config: agent, Template: template, EnvUnset: policy.EnvUnset, Predecessor: &prior, ProcessTimeout: left}
	if err := plan.checkFlags(); err != nil {
		return DelegationTaskPlan{}, err
	}
	plan.Adapter, _ = policy.AgentAdapter(agentName, DelegationPurposeTask)
	plan.Adapter.Command = template
	plan.OutsideGit = outsideGit(prior.Dir)
	if err := plan.checkOutsideGit(); err != nil {
		return DelegationTaskPlan{}, err
	}
	if prior.Access == DelegationAccessFull {
		plan.Warnings = append(plan.Warnings, DelegationAccessWarning)
	}
	return plan, nil
}
