package pose

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Spec pose-review-brief-states-the-conclusion-rules.

// R1, R2: every rule the engine enforces on a typed conclusion is stated in the brief
// that asks for one. The table keys are the blockers the attestation preflight raises
// (by the words that identify them) and the values are the words the brief must carry,
// so a rule added to the preflight without a sentence in the brief fails here.
func TestTheBriefStatesEveryRuleThePreflightEnforces(t *testing.T) {
	store, bundle := briefFixture(t)
	brief, err := Briefs(store).RenderReviewBrief(bundle.BundleID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	rules := map[string][]string{
		"is a judgment criterion passed with no conclusion":          {"`passed` criterion of kind judgment carries a `rationale`"},
		"cites evidence absent from the sealed bundle":               {"exactly one of the refs listed under Sealed evidence", "never a file and line"},
		"is passed with no evidence":                                 {"exactly one of the refs listed under Sealed evidence"},
		"is disposed as a finding and names none":                    {"disposed `finding` carries as its `evidence` the `id` of a finding"},
		"names finding X, which this attestation does not record":    {"the `id` of a finding listed in `findings`"},
		"passes without answering for <structural fact>":             {"structural fact listed above is answered by the criterion that asks for structural mapping", "`mappings`"},
		"is not-applicable while the bundle seals evidence of class": {"refused when the bundle seals evidence of a class the criterion asks for"},
		"missing criterion":                                          {"every required criterion and every tool above is answered"},
		"review tool has invalid disposition":                        {"`passed`, `failed`, `not-used` or `deferred`, never anything else"},
		"required review tool did not pass":                          {"a tool listed as required must be run and `passed`"},
		"required review tool was not used":                          {"`not-used` is accepted for a required tool only when the plan says no producer exists"},
		"recommended review tool lacks not-used rationale":           {"a recommended tool you did not run is `not-used` with a `rationale`"},
		"finding F is open":                                          {"a draft that approves leaves no finding open", "a finding without them is open and the approval is refused"},
		"invalid review evidence ref":                                {"`command:` followed by the command you ran; a bare command line is refused"},
		"review tool lacks a required evidence class":                {"when the tool lists evidence classes, a ref of one of them that the bundle sealed"},
	}
	for blocker, phrases := range rules {
		for _, phrase := range phrases {
			if !strings.Contains(brief.Text, phrase) {
				t.Errorf("the brief does not state the rule behind %q (%q)", blocker, phrase)
			}
		}
	}
}

// R3: a run briefed with review-brief/3 still renders as it did, without the rules, so its
// digest still verifies; the current template is /6.
func TestAnEarlierConclusionBriefStillRendersWithoutTheRules(t *testing.T) {
	store, bundle := briefFixture(t)
	current, err := Briefs(store).RenderReviewBrief(bundle.BundleID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	earlier, err := renderReviewBriefAs(Briefs(store).renderReviewBriefPinned, bundle.BundleID, ReviewBriefKindReview, "", reviewBriefTemplateTypedConclusion)
	if err != nil {
		t.Fatal(err)
	}
	if current.TemplateVersion != "review-brief/24" || earlier.TemplateVersion != "review-brief/3" {
		t.Fatalf("templates: %s %s", current.TemplateVersion, earlier.TemplateVersion)
	}
	if strings.Contains(earlier.Text, "POSE checks the conclusion before it records it") {
		t.Fatal("review-brief/3 changed under the runs briefed with it")
	}
	if !strings.Contains(earlier.Text, "the conclusion POSE records as the attestation") || earlier.Digest == current.Digest {
		t.Fatal("review-brief/3 no longer asks for the conclusion, or has the digest of /4")
	}
	if !reviewBriefAsksConclusion("review-brief/3") || !reviewBriefAsksConclusion("review-brief/4") || !reviewBriefAsksConclusion("review-brief/5") || !reviewBriefAsksConclusion("review-brief/6") || !reviewBriefAsksConclusion("review-brief/7") || !reviewBriefAsksConclusion("review-brief/8") || !reviewBriefAsksConclusion("review-brief/9") || !reviewBriefAsksConclusion("review-brief/10") || !reviewBriefAsksConclusion("review-brief/11") || reviewBriefAsksConclusion("review-brief/2") {
		t.Fatal("the templates that ask for a conclusion are /3 to /11")
	}
}

// R4: the Claude reviewer profile allows read-only commands in the three commands it is
// launched with, and nothing that writes.
func TestTheClaudeReviewerProfileAllowsOnlyReadOnlyCommands(t *testing.T) {
	raw, err := os.ReadFile(repoInstancePath("policy", "delegation.json"))
	if err != nil {
		t.Skipf("no delegation policy at the repository root: %v", err)
	}
	var policy struct {
		Agents map[string]struct {
			Commands map[string][]string `json:"commands"`
			Resume   struct {
				Command  []string            `json:"command"`
				Commands map[string][]string `json:"commands"`
			} `json:"resume"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(raw, &policy); err != nil {
		t.Fatal(err)
	}
	agent, ok := policy.Agents["claude-opus-5-5"]
	if !ok {
		t.Skip("no Claude reviewer profile")
	}
	commands := [][]string{agent.Commands["read"], agent.Resume.Command, agent.Resume.Commands["read"]}
	// An allow-list matches a prefix, so a verb that takes a flag that writes a file or runs a program
	// (`git log --output`, `go test -exec -c -o`, `go vet -vettool`, `pose lint-spec --json-out`) cannot be
	// allowed at all: only verbs without such a flag are.
	writers := []string{"assess", "validate", "--seal", "attest", "record", "apply", "close ", "start", "index", "git commit", "git push", "git add", "git checkout", "git reset", "go build", "go install", "go test", "go vet", "git log", "git diff", "git show", "lint-spec", "rm ", "touch"}
	for i, command := range commands {
		var allowed string
		for j, arg := range command {
			if arg == "--allowedTools" && j+1 < len(command) {
				allowed = command[j+1]
			}
		}
		if allowed == "" {
			t.Fatalf("command %d of the Claude reviewer allows no command: it cannot reproduce what it judges", i)
		}
		for _, want := range []string{"Bash(git status:*)", "Bash(pose artifact-check:*)", "Bash(pose surface-check:*)", "Bash(pose review-check:*)", "Bash(pose closeout-check:*)"} {
			if !strings.Contains(allowed, want) {
				t.Errorf("command %d does not allow %s", i, want)
			}
		}
		for _, verb := range writers {
			if strings.Contains(allowed, verb) {
				t.Errorf("command %d allows %q, a verb that writes", i, verb)
			}
		}
	}
}

// A round after the first tells the reviewer how to name the findings it accounts for: the
// preflight refuses a draft whose prior_findings use a bare identifier ("prior finding id F1
// is not a unique carried identifier"), and only the brief of a later round can say so.
func TestTheBriefOfALaterRoundStatesTheIdentifiersOfPriorFindings(t *testing.T) {
	text := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindReview, reviewBriefTemplates[ReviewBriefKindReview], "", nil, &ReviewRound{Number: 2}, true, nil)
	for _, phrase := range []string{"the identifier listed under Findings to account for, which carries its round, for example R2-F1, never a bare F1", "a finding you report now takes an `id` that no earlier round used"} {
		if !strings.Contains(text, phrase) {
			t.Errorf("the brief of round 2 does not state the rule behind \"prior finding id is not a unique carried identifier\": %q", phrase)
		}
	}
	earlier := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindReview, reviewBriefTemplateConclusions, "", nil, &ReviewRound{Number: 2}, true, nil)
	if strings.Contains(earlier, "never a bare F1") {
		t.Error("review-brief/4 changed under its version: the rule belongs to review-brief/5 and later")
	}
}

// Spec pose-review-readiness-before-seal R4: the current brief asks the
// reviewer to check its draft before finishing; /7 never did.
func TestTheCurrentBriefAsksForTheDraftCheck(t *testing.T) {
	const step = "pipe it to `\"$POSE_REVIEW_CLI\" review draft-check --draft -`"
	current := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindReview, reviewBriefTemplates[ReviewBriefKindReview], "", nil, &ReviewRound{Number: 1}, true, nil)
	if !strings.Contains(current, step) {
		t.Fatal("the current review brief does not ask for the draft check")
	}
	earlier := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindReview, reviewBriefTemplateAllNotApplicable, "", nil, &ReviewRound{Number: 1}, true, nil)
	if strings.Contains(earlier, step) {
		t.Fatal("review-brief/7 changed under the runs briefed with it")
	}
}

// Spec pose-assess-leaves-sealed-checkouts-alone R5: the current brief has
// the planned `pose` commands run by the dispatching engine; /8 never did.
func TestTheCurrentBriefRunsPlannedToolsWithTheDispatchingEngine(t *testing.T) {
	const step = "Run each `pose` command below as `\"$POSE_REVIEW_CLI\"`"
	current := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindReview, reviewBriefTemplates[ReviewBriefKindReview], "", nil, &ReviewRound{Number: 1}, true, nil)
	if !strings.Contains(current, step) || !strings.Contains(current, "pipe it to `\"$POSE_REVIEW_CLI\" review draft-check --draft -`") {
		t.Fatal("the current review brief does not run planned tools and the draft check with the dispatching engine")
	}
	earlier := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindReview, reviewBriefTemplateDraftCheck, "", nil, &ReviewRound{Number: 1}, true, nil)
	if strings.Contains(earlier, step) {
		t.Fatal("review-brief/8 changed under the runs briefed with it")
	}
}

// Spec pose-review-run-reaps-lingering-reviewer-processes R3: the current
// brief asks the reviewer to let its commands finish; /9 never did.
func TestTheCurrentBriefAsksCommandsToFinish(t *testing.T) {
	const boundary = "Let every command you start finish before you end"
	current := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindReview, reviewBriefTemplates[ReviewBriefKindReview], "", nil, &ReviewRound{Number: 1}, true, nil)
	if !strings.Contains(current, boundary) || !strings.Contains(current, "Run each `pose` command below as") {
		t.Fatal("the current review brief does not keep /9 and ask commands to finish")
	}
	earlier := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindReview, reviewBriefTemplateEngineTools, "", nil, &ReviewRound{Number: 1}, true, nil)
	if strings.Contains(earlier, boundary) {
		t.Fatal("review-brief/9 changed under the runs briefed with it")
	}
}

// Spec pose-review-declared-threat-model R2: the current brief lists the
// sealed accepted limits and says how a finding inside one is classified;
// /10 never did.
func TestTheCurrentBriefListsTheAcceptedLimits(t *testing.T) {
	current := renderReviewBriefBody(richBriefBundle(), ReviewBriefKindReview, reviewBriefTemplates[ReviewBriefKindReview], "", nil, &ReviewRound{Number: 1}, true, nil)
	if !strings.Contains(current, "## Accepted limits") || !strings.Contains(current, "- L1: A process that clears its environment escapes.") || !strings.Contains(current, "with `limit` set to its id") || !strings.Contains(current, "(m) the one exception to (i)") || !strings.Contains(current, "and `limit` when it falls inside an accepted limit") || !strings.Contains(current, "is recorded within that limit; any other finding stays open.") {
		t.Fatalf("the current brief does not list the accepted limits:\n%s", current)
	}
	earlier := renderReviewBriefBody(richBriefBundle(), ReviewBriefKindReview, reviewBriefTemplateFinishCommands, "", nil, &ReviewRound{Number: 1}, true, nil)
	if strings.Contains(earlier, "## Accepted limits") {
		t.Fatal("review-brief/10 changed under the runs briefed with it")
	}
}

func TestBriefFallbackKeepsPinnedRound(t *testing.T) {
	t.Parallel()
	pinned := &ReviewBriefRound{}
	versions := briefEarlierTemplates[ReviewBriefKindReview]
	if len(versions) == 0 {
		t.Fatal("missing historical review template")
	}
	calls := 0
	render := func(target, kind, notes, version string, current bool, round *ReviewBriefRound) (ReviewBrief, error) {
		calls++
		if target != "bundle" || notes != "notes" || current || round != pinned {
			t.Fatal("changed recorded inputs")
		}
		if calls == 1 && version == "" && kind == "" {
			return ReviewBrief{Digest: "new"}, nil
		}
		if calls == 2 && version == versions[0] && kind == ReviewBriefKindReview {
			return ReviewBrief{Digest: "recorded"}, nil
		}
		t.Fatalf("unexpected rendering %d (%s %s)", calls, kind, version)
		return ReviewBrief{}, nil
	}
	brief, err := renderReviewBriefMatching(render, "bundle", "", "notes", "recorded", false, pinned)
	if err != nil || brief.Digest != "recorded" || calls != 2 {
		t.Fatal(brief.Digest, err, calls)
	}
}
