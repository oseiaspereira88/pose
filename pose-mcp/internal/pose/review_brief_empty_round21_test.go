package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// Round 21, BR18-EmptyKindBranches: the goldens give every adjudication a
// question and every smoke a requirement, so the sentences a brief renders
// when the scope records none are asserted here.
func TestTheKindBriefsNameAnEmptyList(t *testing.T) {
	adjudication := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindAdjudication, adjudicationBriefTemplateTyped, "", nil, nil, false, nil)
	if !strings.Contains(adjudication, "The scope records no decision and no requirement. Report that there is nothing to adjudicate and stop.") {
		t.Fatalf("an adjudication without questions does not say so:\n%s", adjudication)
	}
	smoke := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindSmoke, smokeBriefTemplateTyped, "", &smokeScript{}, nil, false, nil)
	if !strings.Contains(smoke, "- none recorded in the spec; report that and stop.") {
		t.Fatalf("a smoke without requirements does not say so:\n%s", smoke)
	}
}

// Batch round 22, N3-BR18-ExactEmptyText: each empty-list sentence is the
// whole line, so text appended to it changes the rendering under test.
func TestTheEmptyListSentencesAreWholeLines(t *testing.T) {
	adjudication := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindAdjudication, adjudicationBriefTemplateTyped, "", nil, nil, false, nil)
	if !hasLine(adjudication, "The scope records no decision and no requirement. Report that there is nothing to adjudicate and stop.") {
		t.Fatal("the adjudication's empty-list sentence is not its own line")
	}
	smoke := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindSmoke, smokeBriefTemplateTyped, "", &smokeScript{}, nil, false, nil)
	if !hasLine(smoke, "- none recorded in the spec; report that and stop.") {
		t.Fatal("the smoke's empty-list sentence is not its own line")
	}
}

func hasLine(text, want string) bool {
	for _, line := range strings.Split(text, "\n") {
		if line == want {
			return true
		}
	}
	return false
}

// Batch round 23, N4-BR18-WholeRendering: each empty branch's whole rendering
// is pinned, so a line added anywhere in it changes the digest under test.
func TestTheEmptyKindBriefsArePinnedWhole(t *testing.T) {
	adjudication := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindAdjudication, adjudicationBriefTemplateTyped, "", nil, nil, false, nil)
	smoke := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindSmoke, smokeBriefTemplateTyped, "", &smokeScript{}, nil, false, nil)
	for _, c := range []struct{ name, text, want string }{
		{"adjudication", adjudication, emptyAdjudicationBriefDigest},
		{"smoke", smoke, emptySmokeBriefDigest},
	} {
		sum := sha256.Sum256([]byte(c.text))
		if got := hex.EncodeToString(sum[:]); got != c.want {
			t.Errorf("the empty %s brief renders different text (%s, pinned %s):\n%s", c.name, got, c.want, c.text)
		}
	}
}

const (
	emptyAdjudicationBriefDigest = "bab67e1ee7b933c7b24703bf6a38812d1f0d7c651c95668c91cb2f439726e63a"
	emptySmokeBriefDigest        = "af12a075084ed44949be86ff3629486983baf35e368927cceb33a9ffebb45b30"
)
