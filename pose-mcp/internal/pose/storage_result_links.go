package pose

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Keep identities internal. A link can explain protection, never the
// validity, authority or retention deadline of a result.
const (
	resultReferenceBudget = 16 << 20
	resultReferenceLimit  = 256 << 10
)

type resultLink struct{ from, to string }
type resultEvidence struct {
	bytes   int64
	edges   map[resultLink]bool
	limited bool
}

func (s *storageScan) linkResult(from, target string) {
	e := &s.evidence
	if e.limited || from == target || e.edges[resultLink{from, target}] {
		return
	}
	if len(e.edges) >= storageMaxEdges {
		e.limited = true
		return
	}
	if e.edges == nil {
		e.edges = map[resultLink]bool{}
	}
	e.edges[resultLink{from, target}] = true
	if s.resultLinks == nil {
		s.resultLinks = map[string]bool{}
	}
	s.resultLinks[target] = true
}

// Resolve both historical layout spellings lexically. No input from a
// result, command or markdown document is opened by this resolver.
func resultTarget(name string, layout int) string {
	if !strings.HasPrefix(name, instancePrefix) || path.Clean(name) != name || strings.ContainsAny(name, "\\\x00\r\n") || !strings.HasPrefix(LayoutV1Name(name), "results/") {
		return ""
	}
	return SpellInLayout(name, layout)
}

var resultMarkdownLink = regexp.MustCompile(`\[[^\[\]\r\n]*\]\(([^()\s]+)\)`)

// Historical authored reports address ../results from the logical reports
// directory. The physical directories in layout 2 are no longer siblings.
func (s *storageScan) authoredLinks(rel, kind string, raw []byte) {
	if (kind != "results" && !bytes.Contains(raw, []byte("/results/"))) || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return
	}
	add := func(candidate string) {
		if target := resultTarget(candidate, s.report.Layout); target != "" {
			s.linkResult(rel, target)
		}
	}
	if kind == "specs" {
		_, body := SplitFrontmatter(string(raw))
		claims, _, err := ParseArtifactClaims(Spec{Body: body}, ArtifactPolicy{})
		if err != nil {
			return
		}
		for _, claim := range claims {
			add(claim.Path)
			add(claim.OldPath)
			add(claim.NewPath)
		}
		return
	}
	for _, m := range resultMarkdownLink.FindAllSubmatch(raw, -1) {
		name := string(m[1])
		if kind == "results" && !strings.HasPrefix(name, instancePrefix) {
			if path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") || name != path.Clean(name) {
				continue
			}
			name = path.Join(path.Dir(rel), name)
		}
		if strings.HasPrefix(name, "../results/") && path.Clean(name) == name && path.Dir(LayoutV1Name(rel)) == "reports" {
			name = instancePrefix + strings.TrimPrefix(name, "../")
		}
		add(name)
	}
}

// An independent allowance prevents a large catalogue from consuming
// the budget for result contracts. Verify the complete source again even
// when its frontmatter and modification time did not change.
func (s *storageScan) observeResultSource(dir *os.Root, rel, name string, info os.FileInfo, f *storageFile) {
	if s.checking {
		if f.reference == nil {
			return
		}
	} else {
		if (f.kind.Type != "reports" && f.kind.Type != "specs") || path.Ext(name) != ".md" || info.Size() == 0 {
			return
		}
		if info.Size() > resultReferenceLimit || info.Size() > resultReferenceBudget-s.evidence.bytes {
			s.evidence.limited = true
			return
		}
		s.evidence.bytes += info.Size()
	}
	raw, opened, exists, err := ReadRegularIn(dir, name, info.Size())
	if err != nil || !exists || !os.SameFile(opened, info) || int64(len(raw)) != info.Size() {
		s.issue("access")
		return
	}
	digest := sha256.Sum256(raw)
	if s.checking {
		if digest != *f.reference {
			s.issue("concurrent-change")
		}
		return
	}
	f.reference = &digest
	s.authoredLinks(rel, f.kind.Type, raw)
}

const unresolvedResults = "unresolved-results-and-auxiliaries"

func (s *storageScan) protectedOutput(rel string, f storageFile) (group, reason string) {
	switch {
	case rel == s.declaredResult:
		return "declared-results-path", ""
	case rel == s.relocatedResult:
		return "relocated-results-path", ""
	case f.kind.Type == "investigations":
		return "investigation-originals", ""
	case f.kind.Type == "report-history":
		return "recurrence-history", ""
	case f.kind.Type != "results":
		return "", ""
	case !s.report.Complete:
		return unresolvedResults, "incomplete-inventory"
	case s.resultBytes > storageResultBudget:
		return unresolvedResults, "cohort-limit"
	case f.size == 0:
		return unresolvedResults, "empty"
	case f.size > storageResultLimit:
		return unresolvedResults, "file-limit"
	case f.result == nil:
		return unresolvedResults, "unreadable"
	case f.result.group != "":
		return f.result.group, ""
	}
	// A mention of a JSON document cannot repair an unknown schema.
	if !strings.EqualFold(path.Ext(rel), ".json") && !strings.EqualFold(path.Ext(rel), ".jsonl") {
		if s.evidence.limited {
			return unresolvedResults, "reference-limit"
		}
		if s.resultLinks[fmt.Sprintf("sha256:%x", f.result.digest)] {
			return "legacy-digest-references", ""
		}
		if s.resultLinks[rel] {
			return "legacy-path-references", ""
		}
	}
	if f.result.reason != "" {
		return unresolvedResults, f.result.reason
	}
	return unresolvedResults, "no-contract-or-reference"
}

// Match an existing name first. Follow a file relocation only if every
// journal entry binds the same bytes as the final observed result.
func (s *storageSources) resultDestination(name string) string {
	return s.boundDestination(name, resultTarget)
}

func (s *storageSources) boundDestination(name string, target func(string, int) string) string {
	want := ""
	for depth := 0; depth <= storageMaxDepth; depth++ {
		if target(name, s.g.inventory.Layout) != name || name == "" {
			return ""
		}
		if digest := s.digests[name]; digest != "" {
			if want != "" && digest != want {
				return ""
			}
			return name
		}
		entry, ok := s.relocations[name]
		if !ok || entry.Kind != "" || entry.untrusted || entry.Digest == "" || want != "" && entry.Digest != want {
			return ""
		}
		name, want = entry.To, entry.Digest
	}
	return ""
}

// The digest is an intermediate vertex. Expanding a Cartesian product of
// equal files and references would defeat the edge bound. Count each
// reachable auxiliary once per scope, even across cycles and diamonds.
func (s *storageSources) pinResultDependencies() {
	if len(s.resultEdges) == 0 {
		return
	}
	links := map[string][]string{}
	findings := map[string]bool{}
	for name, digest := range s.digests {
		if findingsTarget(name, s.g.inventory.Layout) == name {
			findings[name] = true
		}
		if findings[name] || resultTarget(name, s.g.inventory.Layout) == name {
			links[digest] = append(links[digest], name)
		}
	}
	// Most SHA-256 values in validation runs describe code or policy.
	// Only matching results or original findings can extend the chain.
	for edge := range s.resultEdges {
		if resultTarget(edge.from, s.g.inventory.Layout) != edge.from {
			continue
		}
		target := edge.to
		if isSHA256(target) {
			if len(links[target]) == 0 {
				continue
			}
		} else if findingsTarget(target, s.g.inventory.Layout) != "" {
			target = s.boundDestination(target, findingsTarget)
		} else {
			target = s.resultDestination(target)
		}
		if target != "" {
			links[edge.from] = append(links[edge.from], target)
		}
	}
	remaining := storageMaxEdges
	counts := map[string]int{}
	originals := map[string]int{}
	for scope, roots := range s.resultRoots {
		queue := make([]string, 0, len(roots))
		seen := map[string]bool{}
		for name := range roots {
			queue = append(queue, name)
			seen[name] = true
		}
		for i := 0; i < len(queue); i++ {
			for _, target := range links[queue[i]] {
				if remaining == 0 {
					s.g.loss("", "result-edge-limit")
					return
				}
				remaining--
				if seen[target] {
					continue
				}
				seen[target] = true
				if findings[target] {
					originals[scope]++
					continue
				}
				queue = append(queue, target)
				if !isSHA256(target) {
					counts[scope]++
				}
			}
		}
	}
	for scope, n := range originals {
		for range n {
			s.g.pin(scope, "bytes", "findings-dependency")
			if s.g.pins[scope][storagePin{"bytes", "release"}] > 0 {
				s.g.pin(scope, "bytes", "release-findings-dependency")
			}
		}
	}
	for scope, n := range counts {
		released := s.g.pins[scope][storagePin{"bytes", "release"}] > 0
		for range n {
			s.g.pin(scope, "bytes", "result-dependency")
			if released {
				s.g.pin(scope, "bytes", "release-result-dependency")
			}
		}
	}
}

func (s *storageSources) resultRoot(scope, rel string) bool {
	if s.resultRoots == nil {
		s.resultRoots = map[string]map[string]bool{}
	}
	if s.resultRoots[scope] == nil {
		s.resultRoots[scope] = map[string]bool{}
	}
	if s.resultRoots[scope][rel] {
		return false
	}
	s.resultRoots[scope][rel] = true
	return true
}
