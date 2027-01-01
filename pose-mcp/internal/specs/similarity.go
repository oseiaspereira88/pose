package specs

import (
	"sort"
	"strings"
	"unicode"
)

type NearDuplicateMember struct {
	Spec        string `json:"spec"`
	Text        string `json:"text"`
	Disposition string `json:"disposition"`
}

type NearDuplicate struct {
	Members []NearDuplicateMember `json:"members"`
	Specs   []string              `json:"specs"`
}

func normalizeFollowup(text string) string {
	var builder strings.Builder
	space := true
	for _, char := range strings.ToLower(strings.ReplaceAll(text, "`", " ")) {
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			builder.WriteRune(char)
			space = false
		} else if !space {
			builder.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(builder.String())
}

var followupStopwords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "uma": true, "para": true,
	"por": true, "com": true, "sem": true, "que": true, "não": true, "nao": true,
	"mais": true, "cada": true, "when": true, "onde": true, "como": true,
}

func followupTokens(text string) map[string]bool {
	tokens := map[string]bool{}
	for _, token := range strings.Fields(text) {
		if len([]rune(token)) > 2 && !followupStopwords[token] {
			tokens[token] = true
		}
	}
	return tokens
}

// Tokens are the words of text a comparison counts.
func Tokens(text string) map[string]bool { return followupTokens(normalizeFollowup(text)) }

// Similarity is the larger of the shared-word and the shared-sequence ratio.
func Similarity(left, right string) float64 {
	return preparedFollowupSimilarity(prepareFollowupSimilarity(left), prepareFollowupSimilarity(right))
}

type preparedFollowupText struct {
	runes  []rune
	tokens map[string]bool
}

func prepareFollowupSimilarity(text string) preparedFollowupText {
	normalized := normalizeFollowup(text)
	return preparedFollowupText{runes: []rune(normalized), tokens: followupTokens(normalized)}
}

func preparedFollowupSimilarity(left, right preparedFollowupText) float64 {
	intersection, union := 0, len(left.tokens)
	for token := range right.tokens {
		if left.tokens[token] {
			intersection++
		} else {
			union++
		}
	}
	jaccard := 0.0
	if union > 0 {
		jaccard = float64(intersection) / float64(union)
	}
	sequence := ratcliffRatio(left.runes, right.runes)
	if sequence > jaccard {
		return sequence
	}
	return jaccard
}

func ratcliffRatio(left, right []rune) float64 {
	if len(left)+len(right) == 0 {
		return 1
	}
	return 2 * float64(matchingRunes(left, right)) / float64(len(left)+len(right))
}

func matchingRunes(left, right []rune) int {
	bestLength, bestLeft, bestRight := 0, 0, 0
	for i := range left {
		for j := range right {
			length := 0
			for i+length < len(left) && j+length < len(right) && left[i+length] == right[j+length] {
				length++
			}
			if length > bestLength {
				bestLength, bestLeft, bestRight = length, i, j
			}
		}
	}
	if bestLength == 0 {
		return 0
	}
	return bestLength + matchingRunes(left[:bestLeft], right[:bestRight]) + matchingRunes(left[bestLeft+bestLength:], right[bestRight+bestLength:])
}

// NearDuplicates groups entries of different specs whose text is at least
// threshold similar; an entry without a disposition is open. Similarity is not
// equivalence.
func NearDuplicates(entries []NearDuplicateMember, threshold float64) []NearDuplicate {
	parents := make([]int, len(entries))
	// Bound the input retained by normalization to one MiB per operation. Above
	// that budget use the original exact pairwise path, never drop candidates or
	// switch to approximate similarity. This is not a heap/RSS byte estimate.
	const preparationInputBudget = 1024 * 1024
	remaining := preparationInputBudget
	for _, entry := range entries {
		if len(entry.Text) > remaining {
			remaining = -1
			break
		}
		remaining -= len(entry.Text)
	}
	var prepared []preparedFollowupText
	if remaining >= 0 {
		prepared = make([]preparedFollowupText, len(entries))
	}
	for index := range parents {
		parents[index] = index
		if prepared != nil {
			prepared[index] = prepareFollowupSimilarity(entries[index].Text)
		}
	}
	var find func(int) int
	find = func(index int) int {
		if parents[index] != index {
			parents[index] = find(parents[index])
		}
		return parents[index]
	}
	for left := range entries {
		for right := left + 1; right < len(entries); right++ {
			if entries[left].Spec == entries[right].Spec {
				continue
			}
			var similarity float64
			if prepared != nil {
				similarity = preparedFollowupSimilarity(prepared[left], prepared[right])
			} else {
				similarity = Similarity(entries[left].Text, entries[right].Text)
			}
			if similarity >= threshold {
				parents[find(left)] = find(right)
			}
		}
	}
	groups := map[int][]NearDuplicateMember{}
	for index, entry := range entries {
		groups[find(index)] = append(groups[find(index)], entry)
	}
	keys := make([]int, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Ints(keys)
	result := []NearDuplicate{}
	for _, key := range keys {
		group, specs := groups[key], map[string]bool{}
		for _, entry := range group {
			specs[entry.Spec] = true
		}
		if len(specs) < 2 {
			continue
		}
		candidate := NearDuplicate{}
		for _, entry := range group {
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
