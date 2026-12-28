package pose

import (
	"bytes"
	"fmt"
	"path"
	"strings"
)

// StageLayoutMoves records the applied moves of a layout migration in the
// Git index of the repository that holds root: each tracked entry under a
// move's source is staged at its destination with the mode and blob Git
// already has, and dropped from the source. A rename staged with the
// committed bytes is not encoded again by a later `git add`, so a file
// committed with CRLF stays as it was under core.autocrlf=input (R6
// follow-up of pose-instance-layout-switch). It returns how many entries it
// staged; outside a Git work tree it stages nothing. Untracked files, the
// barrier files and the migration's own records are left to the operator.
// layoutStageGroup is how many sources one git ls-files lists.
const layoutStageGroup = 512

func StageLayoutMoves(root string, moves []LayoutMove) (int, error) {
	prefixOut, err := engineEffects().Output(gitCommand("-C", root, "rev-parse", "--show-prefix"))
	if err != nil {
		return 0, nil
	}
	topOut, err := engineEffects().Output(gitCommand("-C", root, "rev-parse", "--show-toplevel"))
	if err != nil {
		return 0, nil
	}
	prefix := strings.TrimSpace(string(prefixOut))
	top := strings.TrimSpace(string(topOut))
	var info bytes.Buffer
	staged := 0
	// The sources are listed in groups of pathspecs, one git process per
	// group, never one per move: the keyed evidence migration moves every
	// review record (spec pose-evidence-ledgers-keyed-by-scope R4).
	dests := make(map[string]string, len(moves))
	sources := make([]string, 0, len(moves))
	for _, move := range moves {
		from := path.Clean(prefix + move.From)
		if _, seen := dests[from]; !seen {
			sources = append(sources, from)
		}
		dests[from] = path.Clean(prefix + move.To)
	}
	destOf := func(name string) (string, bool) {
		for p := name; p != "." && p != "/" && p != ""; p = path.Dir(p) {
			if to, ok := dests[p]; ok {
				return to + strings.TrimPrefix(name, p), true
			}
		}
		return "", false
	}
	for start := 0; start < len(sources); start += layoutStageGroup {
		group := sources[start:min(start+layoutStageGroup, len(sources))]
		args := []string{"-C", top, "ls-files", "--stage", "-z", "--"}
		for _, from := range group {
			args = append(args, ":(literal)"+from)
		}
		listing, err := engineEffects().Output(gitCommand(args...))
		if err != nil {
			return 0, fmt.Errorf("pose: listing the tracked entries of %s: %w", strings.TrimPrefix(group[0], prefix), err)
		}
		for _, record := range bytes.Split(listing, []byte{0}) {
			if len(record) == 0 {
				continue
			}
			meta, name, ok := strings.Cut(string(record), "\t")
			fields := strings.Fields(meta)
			if !ok || len(fields) != 3 {
				return 0, fmt.Errorf("pose: unexpected index entry %q", record)
			}
			if fields[2] != "0" {
				return 0, fmt.Errorf("pose: %s is unmerged in the index; resolve it, then stage the migration by hand", name)
			}
			dest, ok := destOf(name)
			if !ok {
				continue
			}
			fmt.Fprintf(&info, "0 %s\t%s\x00", strings.Repeat("0", len(fields[1])), name)
			fmt.Fprintf(&info, "%s %s\t%s\x00", fields[0], fields[1], dest)
			staged++
		}
	}
	if staged == 0 {
		return 0, nil
	}
	cmd := gitCommand("-C", top, "update-index", "-z", "--index-info")
	cmd.Stdin = &info
	if out, err := engineEffects().CombinedOutput(cmd); err != nil {
		return 0, fmt.Errorf("pose: staging the moved entries: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return staged, nil
}
