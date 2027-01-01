package pose

import (
	"os"
	"testing"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// Batch round 28, N51 and N53: a final answer the dispatch selected from the
// output file is a final message, and a turn that used only web search
// worked: neither is resumed as no-final or unengaged.
func TestTheSelectedAnswerAndWebSearchAreEvidence(t *testing.T) {
	plan := DispatchPlan{Config: ReviewerAdapter{Events: DelegationEventsCodexJSONL, Resume: &ReviewerResume{Command: []string{"codex", "resume", "{session}"}}}}
	tool := `{"type":"item.started","item":{"id":"i1","type":"command_execution","command":"ls"}}`
	if delegation.NoFinalReviewRun(interruptionInput("", plan), []byte(tool+"\n"), "The review found no blocker; the answer is in the file.") {
		t.Fatal("N51: an answer from the output file was taken for no final message")
	}
	if !delegation.NoFinalReviewRun(interruptionInput("", plan), []byte(tool+"\n"), "") {
		t.Fatal("control: a working turn with no answer is no-final")
	}
	search := `{"type":"item.started","item":{"id":"w1","type":"web_search","query":"x"}}` + "\n" +
		`{"type":"item.completed","item":{"id":"w1","type":"web_search","query":"x"}}` + "\n" +
		`{"type":"item.completed","item":{"id":"m1","type":"agent_message","text":"I read the sources; nothing blocks."}}` + "\n"
	if delegation.UnengagedReviewRun(interruptionInput("", plan), []byte(search), "") {
		t.Fatal("N53: a turn that used web search was taken for an unengaged one")
	}
}

// Batch round 28, N54: an empty or whitespace-only output file is no answer,
// as a missing one is; a file that cannot be read is neither.
func TestAnEmptyOutputFileIsNoAnswer(t *testing.T) {
	if !outputFileIsNoAnswer(nil, nil) || !outputFileIsNoAnswer([]byte(" \n\t"), nil) || !outputFileIsNoAnswer(nil, os.ErrNotExist) {
		t.Fatal("N54: an empty output file was taken for an answer")
	}
	if outputFileIsNoAnswer([]byte("answer"), nil) || outputFileIsNoAnswer(nil, os.ErrPermission) {
		t.Fatal("an answer or an unreadable file was taken for no answer")
	}
}
