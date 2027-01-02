package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
	"github.com/harne8/pose-mcp/internal/pose"
	valcap "github.com/harne8/pose-mcp/internal/validate"
)

// A selector is an argv template from the committed matrix. Require an
// explicit test-level outcome in addition to the command's exit status.
type mutationTest struct {
	Program string   `json:"program"`
	Args    []string `json:"args"`
	Pass    string   `json:"pass"`
	Fail    string   `json:"fail"`
}

func (m mutationTest) valid() bool {
	return m.Program != "" && strings.Contains(strings.Join(m.Args, " "), "{test}") && strings.Contains(m.Pass, "{test}") && strings.Contains(m.Fail, "{test}") && m.Pass != m.Fail
}

var mutationID = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_/-]*$`)

func runMutationTest(root string, matrix validationMatrix, witness pose.TraceMutation) (string, error) {
	module := ""
	for key := range matrix.ModuleOverrides {
		if key == "." && module == "" || strings.HasPrefix(witness.File, key+"/") && (module == "." || len(key) > len(module)) {
			module = key
		}
	}
	test := matrix.ModuleOverrides[module].MutationTest
	if module == "" || test == nil || !test.valid() || !mutationID.MatchString(witness.Test) {
		return "", errors.New("missing or invalid module mutationTest or test selector")
	}
	dir, err := pose.OpenInstanceDir(root, module, false)
	if err != nil {
		return "", err
	}
	dir.Close()
	expand := func(s string) string { return strings.ReplaceAll(s, "{test}", witness.Test) }
	check := validationCheck{Name: "trace-replay", Program: test.Program, TimeoutSeconds: 600}
	for _, arg := range test.Args {
		check.Args = append(check.Args, expand(arg))
	}
	var result checkResult
	var output bytes.Buffer
	matrix.Defaults.MaxOutputBytes = 4 << 20
	runner := validationRunner()
	runner.Verbose, runner.Stdout, runner.Stderr, runner.BeforeStream = true, &output, io.Discard, func() {}
	valcap.Execute(context.Background(), runner, filepath.Join(root, module), check, matrix, &result)
	passed, failed := 0, 0
	for line := range strings.Lines(output.String()) {
		if strings.HasPrefix(line, expand(test.Pass)) {
			passed++
		}
		if strings.HasPrefix(line, expand(test.Fail)) {
			failed++
		}
	}
	if result.Outcome == "pass" && passed == 1 && failed == 0 {
		return "pass", nil
	}
	if result.Outcome == "fail" && failed == 1 && passed == 0 && result.ExitCode != nil && *result.ExitCode > 0 {
		return "fail", nil
	}
	return "", fmt.Errorf("no unique matching test outcome (%s)", result.Outcome)
}

// Both trials start from a fresh checkout. Even a baseline test that edits
// its own sources cannot change the input of the mutation trial.
type mutationReplay struct {
	root, commit, prefix, scratch string
	count                         int
}

func (r *mutationReplay) checkout(use func(string) error) (err error) {
	r.count++
	dir := filepath.Join(r.scratch, fmt.Sprintf("trial-%d", r.count))
	if err = core.SystemProcesses().Run(pose.RawHistoryGit(r.root, "worktree", "add", "-q", "--detach", dir, r.commit)); err != nil {
		return fmt.Errorf("create replay checkout: %w", err)
	}
	defer func() {
		err = errors.Join(err, core.SystemProcesses().Run(pose.RawHistoryGit(r.root, "worktree", "remove", "--force", dir)))
	}()
	if r.prefix != "" {
		d, e := pose.OpenInstanceDir(dir, r.prefix, false)
		if e != nil {
			return e
		}
		d.Close()
	}
	return use(filepath.Join(dir, r.prefix))
}

func (r *mutationReplay) trial(matrix validationMatrix, m pose.TraceMutation, mutate bool) (string, error) {
	var result string
	err := r.checkout(func(root string) error {
		file := filepath.FromSlash(m.File)
		dir, err := pose.OpenInstanceDir(root, filepath.Dir(file), false)
		if err != nil {
			return err
		}
		defer dir.Close()
		name := filepath.Base(file)
		raw, info, exists, err := pose.ReadRegularIn(dir, name, 8<<20)
		if err != nil || !exists {
			return errors.New("mutation target must be a bounded regular file")
		}
		source := string(raw)
		pos := strings.Index(source, m.Original)
		if pos < 0 || pos != strings.LastIndex(source, m.Original) {
			return errors.New("original must occur exactly once")
		}
		if mutate {
			data := strings.Replace(source, m.Original, m.Replacement, 1)
			if err := pose.PublishIn(dir, name, []byte(data), info.Mode().Perm()); err != nil {
				return err
			}
		}
		result, err = runMutationTest(root, matrix, m)
		return err
	})
	return result, err
}

func (r *mutationReplay) run(matrix validationMatrix, m pose.TraceMutation) (string, error) {
	baseline, err := r.trial(matrix, m, false)
	if err != nil {
		return "error", err
	}
	if baseline != "pass" {
		return "baseline-failed", nil
	}
	changed, err := r.trial(matrix, m, true)
	if err != nil {
		return "error", err
	}
	if changed == "fail" {
		return "killed", nil
	}
	return "survived", nil
}

type mutationObservation struct {
	Commit  string `json:"commit"`
	Outcome string `json:"outcome"`
}

func mutationKey(slug, id string, m pose.TraceMutation) string {
	raw, _ := json.Marshal(m)
	return fmt.Sprintf("mutation-%x.json", sha256.Sum256([]byte(slug+"\x00"+id+"\x00"+string(raw))))
}

func cmdTraceReplay(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) != 3 || args[1] != "--commit" || pose.ValidateSlug(args[0]) != nil || args[2] == "" {
		return usageError(stderr, "Usage: pose trace-replay <slug> --commit <revision>")
	}
	fail := func(err error) int { writeContractLine(stderr, fmt.Sprintf("pose trace-replay: %v", err)); return 1 }
	slug := args[0]
	raw, err := core.SystemProcesses().Output(pose.RawHistoryGit(root, "rev-parse", "--verify", "--end-of-options", args[2]+"^{commit}"))
	if err != nil {
		return fail(err)
	}
	prefix, err := core.SystemProcesses().Output(pose.RawHistoryGit(root, "rev-parse", "--show-prefix"))
	if err != nil {
		return fail(err)
	}
	scratch, err := os.MkdirTemp("", "pose-trace-replay-")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(scratch)
	r := mutationReplay{root: root, commit: valcap.GitLine(raw), prefix: valcap.PrefixKey(prefix), scratch: scratch}
	var trace pose.RequirementTrace
	var matrix validationMatrix
	err = r.checkout(func(dir string) error {
		spec, err := pose.Specs((pose.Store{Root: dir})).Get(slug)
		if err != nil {
			return err
		}
		trace = pose.ParseRequirementTrace(spec.Body)
		if len(trace.Errors) > 0 || len(trace.Orphans) > 0 {
			return errors.New("invalid requirement trace")
		}
		path := pose.InstanceRel(dir, "indexes/validation-matrix.json")
		parent, err := pose.OpenInstanceDir(dir, filepath.Dir(path), false)
		if err != nil {
			return err
		}
		defer parent.Close()
		data, _, exists, err := pose.ReadRegularIn(parent, filepath.Base(path), 4<<20)
		if err != nil || !exists {
			return errors.New("cannot read validation matrix")
		}
		matrix, err = parseValidationMatrix(data)
		if err != nil {
			return err
		}
		return valcap.CheckPaths(matrix)
	})
	if err != nil {
		return fail(err)
	}
	cache, err := validationCheckout(root).OpenCache(true)
	if err != nil {
		return fail(err)
	}
	defer cache.Close()
	code, total := 0, 0
	for _, req := range trace.Requirements {
		if req.Entry == nil {
			continue
		}
		for i, m := range req.Entry.Mutants {
			total++
			result, err := r.run(matrix, m)
			writeContractLine(stdout, fmt.Sprintf("%s %s #%d %s %s %s", slug, req.ID, i+1, m.Test, r.commit, result))
			if err != nil {
				fail(err)
			}
			if result != "killed" {
				code = 1
			}
			data, _ := json.Marshal(mutationObservation{Commit: r.commit, Outcome: result})
			if err := pose.PublishIn(cache, mutationKey(slug, req.ID, m), data, 0600); err != nil {
				return fail(err)
			}
		}
	}
	if total == 0 {
		writeContractLine(stdout, "no mutation witnesses")
	}
	return code
}

type mutationStatus struct {
	Spec        string `json:"spec"`
	Requirement string `json:"requirement"`
	Number      int    `json:"number,omitempty"`
	Test        string `json:"test,omitempty"`
	Warning     bool   `json:"warning,omitempty"`
	mutationObservation
}

func (m mutationStatus) String() string {
	label := m.Spec + " " + m.Requirement
	if m.Number > 0 {
		label += fmt.Sprintf(" #%d %s", m.Number, m.Test)
	}
	label += " " + m.Outcome
	if m.Commit != "" {
		label += " at " + m.Commit
	}
	if m.Warning {
		label = "warning: " + label
	}
	return label
}

var replayCommit = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

// The last local observation is advisory, never evidence about a different
// revision. A changed witness does not inherit another witness's result.
func mutationStatuses(root, slug, body string) []mutationStatus {
	trace := pose.ParseRequirementTrace(body)
	var rows []mutationStatus
	var cache *os.Root
	if strings.Contains(body, " mutants:") {
		cache, _ = validationCheckout(root).OpenCache(false)
		if cache != nil {
			defer cache.Close()
		}
	}
	for _, req := range trace.Requirements {
		row := mutationStatus{Spec: slug, Requirement: req.ID}
		if req.Entry == nil || len(req.Entry.Mutants) == 0 {
			row.Outcome = "none"
			rows = append(rows, row)
			continue
		}
		for i, m := range req.Entry.Mutants {
			current := row
			current.Number, current.Test, current.Outcome = i+1, m.Test, "not-replayed"
			if cache != nil {
				data, _, exists, err := pose.ReadRegularIn(cache, mutationKey(slug, req.ID, m), 4096)
				var last mutationObservation
				if err != nil || exists && (json.Unmarshal(data, &last) != nil || !replayCommit.MatchString(last.Commit) || !validMutationOutcome(last.Outcome)) {
					current.Outcome = "unreadable"
				} else if exists {
					current.mutationObservation = last
					current.Warning = last.Outcome == "survived"
				}
			}
			rows = append(rows, current)
		}
	}
	return rows
}
func validMutationOutcome(outcome string) bool {
	switch outcome {
	case "killed", "survived", "error", "baseline-failed":
		return true
	}
	return false
}

// Read only a registered checkout of this repository. Do not follow an
// arbitrary worktree path in a historical batch record.
func batchMutationStatuses(root string, b *reviewBatch) []mutationStatus {
	raw, err := core.SystemProcesses().Output(pose.RawHistoryGit(root, "worktree", "list", "--porcelain", "-z"))
	if err != nil || !bytes.Contains(append([]byte{0}, raw...), []byte("\x00worktree "+filepath.ToSlash(b.Worktree)+"\x00")) {
		return nil
	}
	lookup, err := pose.SpecDiscoveryFor(pose.Store{Root: b.Worktree}).SpecLookup()
	if err != nil {
		return nil
	}
	var rows []mutationStatus
	for _, scope := range b.Scopes {
		sp, err := lookup(scope.Slug)
		if err == nil {
			rows = append(rows, mutationStatuses(b.Worktree, sp.Slug, sp.Body)...)
		}
	}
	return rows
}
