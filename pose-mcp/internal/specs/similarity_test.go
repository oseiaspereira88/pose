package specs

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// The pre-optimization scoring rule, retained as a test oracle. It normalizes
// each pair and does not call either prepared production helper.
func governanceLegacySimilarity(left, right string) float64 {
	left, right = normalizeFollowup(left), normalizeFollowup(right)
	leftTokens, rightTokens := followupTokens(left), followupTokens(right)
	intersection, union := 0, len(leftTokens)
	for token := range rightTokens {
		if leftTokens[token] {
			intersection++
		} else {
			union++
		}
	}
	jaccard := 0.0
	if union > 0 {
		jaccard = float64(intersection) / float64(union)
	}
	sequence := ratcliffRatio([]rune(left), []rune(right))
	if sequence > jaccard {
		return sequence
	}
	return jaccard
}

func governanceLegacyClusters(entries []NearDuplicateMember, threshold float64) []NearDuplicate {
	parents := make([]int, len(entries))
	for i := range parents {
		parents[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if parents[i] != i {
			parents[i] = find(parents[i])
		}
		return parents[i]
	}
	for left := range entries {
		for right := left + 1; right < len(entries); right++ {
			if entries[left].Spec != entries[right].Spec && governanceLegacySimilarity(entries[left].Text, entries[right].Text) >= threshold {
				parents[find(left)] = find(right)
			}
		}
	}
	groups := map[int][]NearDuplicateMember{}
	for i, entry := range entries {
		groups[find(i)] = append(groups[find(i)], entry)
	}
	keys := []int{}
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Ints(keys)
	result := []NearDuplicate{}
	for _, key := range keys {
		specs := map[string]bool{}
		for _, entry := range groups[key] {
			specs[entry.Spec] = true
		}
		if len(specs) < 2 {
			continue
		}
		candidate := NearDuplicate{}
		for _, entry := range groups[key] {
			disposition := entry.Disposition
			if disposition == "" {
				disposition = "open"
			}
			candidate.Members = append(candidate.Members, NearDuplicateMember{entry.Spec, entry.Text, disposition})
		}
		for spec := range specs {
			candidate.Specs = append(candidate.Specs, spec)
		}
		sort.Strings(candidate.Specs)
		result = append(result, candidate)
	}
	return result
}

func TestGovernanceOperationPerformanceClustering(t *testing.T) {
	texts := []string{"", "!!!", "the and para", "Árvore `ação` 123", "árvore ação 123", "audit the release gate", "audit release gate", "release audit before publication", "aabcc abcab"}
	entries := []NearDuplicateMember{}
	for i, text := range texts {
		entries = append(entries, NearDuplicateMember{Spec: fmt.Sprintf("sample-%d", i%4), Text: text})
		for _, right := range texts {
			got := preparedFollowupSimilarity(prepareFollowupSimilarity(text), prepareFollowupSimilarity(right))
			if got != governanceLegacySimilarity(text, right) {
				t.Fatalf("changed score %q %q: %g", text, right, got)
			}
		}
	}
	for _, threshold := range []float64{0, 0.2, 0.6, 0.8, 1} {
		got, want := NearDuplicates(entries, threshold), governanceLegacyClusters(entries, threshold)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("changed clusters/order at %g:\n%+v\n%+v", threshold, got, want)
		}
	}
	// Punctuation exceeds the budget while normalizing to an empty sequence,
	// keeping the real fallback pair comparisons fast. Ordinary members still
	// produce candidates and must not be truncated or reordered.
	large := []NearDuplicateMember{{Spec: "padding", Text: strings.Repeat("!", 1024*1024+1)},
		{Spec: "one", Text: "audit release gate"}, {Spec: "two", Text: "audit the release gate"},
		{Spec: "two", Text: "audit release gate"}}
	for _, threshold := range []float64{0, 0.2, 0.6, 0.8, 1} {
		if got, want := NearDuplicates(large, threshold), governanceLegacyClusters(large, threshold); !reflect.DeepEqual(got, want) {
			t.Fatalf("fallback changed candidates at %g: %+v %+v", threshold, got, want)
		}
	}
}

func BenchmarkGovernanceOperationPerformanceClustering(b *testing.B) {
	for _, count := range []int{8, 32} {
		for _, length := range []int{32, 128} {
			entries := make([]NearDuplicateMember, count)
			for i := range entries {
				entries[i] = NearDuplicateMember{Spec: fmt.Sprintf("spec-%d", i), Text: strings.Repeat("audit gate ", length/11) + fmt.Sprint(i)}
			}
			for _, implementation := range []string{"legacy", "prepared"} {
				b.Run(fmt.Sprintf("N%d-L%d/%s", count, length, implementation), func(b *testing.B) {
					b.ReportAllocs()
					for i := 0; i < b.N; i++ {
						if implementation == "legacy" {
							governanceLegacyClusters(entries, 0.6)
						} else {
							NearDuplicates(entries, 0.6)
						}
					}
				})
			}
		}
	}
}
