package delivery

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
)

// SpecTrailerLogArgs are the arguments of the `git log` whose output ParseSpecTrailerLog reads:
// HEAD's history, oldest first, the commits that mention a POSE-Spec trailer, hash and full body.
// The log follows HEAD's history only: a commit that only another ref reaches
// (a backup, an abandoned or not yet merged branch) changes no change set of
// this checkout (spec pose-attribution-follows-head R1).
var SpecTrailerLogArgs = []string{"log", "HEAD", "--reverse", "--grep=POSE-Spec:", "--format=%H%x00%B%x00"}

// ParseSpecTrailerLog maps each spec slug to the commits that carry its trailer. A trailer is a
// line of the body that starts with `POSE-Spec:` after trimming; the slug is the rest of the
// line, trimmed. It does not use Git's trailer parser.
// SpecTrailerLogEntry is one commit of the trailer log, in log order, with
// the slug of each POSE-Spec line it carries (repeated if the line repeats).
type SpecTrailerLogEntry struct {
	SHA   string
	Specs []string
}

// ParseSpecTrailerLogOrdered is ParseSpecTrailerLog keeping the log order:
// every spec's commit list is the subsequence of these entries that names it
// (spec pose-index-streams-each-commit-once).
func ParseSpecTrailerLogOrdered(out []byte) []SpecTrailerLogEntry {
	parts := bytes.Split(out, []byte{0})
	entries := []SpecTrailerLogEntry{}
	for i := 0; i+1 < len(parts); i += 2 {
		entry := SpecTrailerLogEntry{SHA: strings.TrimSpace(string(parts[i]))}
		for _, line := range strings.Split(string(parts[i+1]), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "POSE-Spec:") {
				if spec := strings.TrimSpace(strings.TrimPrefix(line, "POSE-Spec:")); spec != "" {
					entry.Specs = append(entry.Specs, spec)
				}
			}
		}
		if len(entry.Specs) > 0 {
			entries = append(entries, entry)
		}
	}
	return entries
}

func ParseSpecTrailerLog(out []byte) map[string][]string {
	parts := bytes.Split(out, []byte{0})
	specCommits := map[string][]string{}
	for i := 0; i+1 < len(parts); i += 2 {
		sha, body := strings.TrimSpace(string(parts[i])), string(parts[i+1])
		for _, line := range strings.Split(body, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "POSE-Spec:") {
				spec := strings.TrimSpace(strings.TrimPrefix(line, "POSE-Spec:"))
				if spec != "" {
					specCommits[spec] = append(specCommits[spec], sha)
				}
			}
		}
	}
	return specCommits
}

// HeadIsUnborn reports a HEAD confirmed unborn: it names a branch, and Git
// says that branch does not exist. A failure to read either is not
// confirmation: an unreadable history is an error, never an empty one
// (batch round 20, attribution-follows-head F1).
func HeadIsUnborn(run func(args ...string) ([]byte, error)) bool {
	name, err := run("symbolic-ref", "-q", "HEAD")
	if err != nil {
		return false
	}
	ref := strings.TrimSpace(string(name))
	if !strings.HasPrefix(ref, "refs/heads/") {
		return false
	}
	_, err = run("show-ref", "--verify", "-q", ref)
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 1
}
