package pose

import (
	"context"
	"regexp"
	"strings"
)

var governanceHistoryPath = regexp.MustCompile(`^\.pose/(project/)?(specs|roadmaps)/[a-zA-Z0-9_.-]+(/spec)?\.md$`)

type governanceHistory struct {
	requests int
	head     string
	commits  map[string]string
}

// Called under the capture lock. Keep short operations on the individual path.
func (s *governanceReadViewGitState) lastChange(ctx context.Context, files Files, root string, args []string) (string, string) {
	if len(args) != 5 || !governanceHistoryPath.MatchString(args[4]) {
		return "", ""
	}
	if s.history == nil {
		s.history = map[string]*governanceHistory{}
	}
	h := s.history[root]
	if h == nil {
		h = &governanceHistory{}
		s.history[root] = h
	}
	h.requests++
	if h.requests == 4 {
		h.head = governanceHeadAt(ctx, files, root)
		if governanceFullObjectID.MatchString(h.head) {
			out, stderr, err := runGovernanceGitCommandOutputContext(ctx, files, root, []string{"log", "--first-parent", "--full-history", "--sparse", "--diff-merges=first-parent", "--no-renames", "--format=%x00%H %P", "--name-only", "-z", h.head, "--", SpellInLayout(legacyInstancePath("specs"), LayoutVersion2), SpellInLayout(legacyInstancePath("roadmaps"), LayoutVersion2), legacyInstancePath("specs"), legacyInstancePath("roadmaps")}, 8<<20)
			if err == nil && len(stderr) == 0 {
				h.commits = parseGovernanceHistory(string(out))
			}
		}
	}
	if id := h.commits[args[4]]; id != "" {
		return h.head, id
	}
	return "", ""
}

// Git follows the first parent if the path agrees with it. At the first
// difference a merge might instead follow another parent. Block that path
// from inheriting any older answer and let Git simplify it individually.
func parseGovernanceHistory(raw string) map[string]string {
	out := map[string]string{}
	header := false
	id := ""
	for _, field := range strings.Split(raw, "\x00") {
		if field == "" {
			header = true
			continue
		}
		if header {
			parts := strings.Fields(field)
			if len(parts) == 0 || !governanceFullObjectID.MatchString(parts[0]) {
				return nil
			}
			id = parts[0]
			if len(parts) > 2 {
				id = ""
			}
			header = false
			continue
		}
		p := strings.TrimPrefix(field, "\n")
		if _, seen := out[p]; !seen && governanceHistoryPath.MatchString(p) {
			out[p] = id
		}
	}
	return out
}
