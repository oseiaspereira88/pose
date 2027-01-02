package pose

import (
	"testing"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// Batch round 27, N41, N43 and N44: a turn that used only an MCP tool is
// engaged; an empty message is no answer; the captured output is the answer
// the classification reads.
func TestEngagementReadsMCPToolsEmptyMessagesAndTheCapturedOutput(t *testing.T) {
	plan := DispatchPlan{Config: ReviewerAdapter{Events: DelegationEventsCodexJSONL, Resume: &ReviewerResume{Command: []string{"codex", "resume", "{session}"}}}}
	mcpStart := `{"type":"item.started","item":{"id":"m1","type":"mcp_tool_call","server":"harne8-pose","tool":"pose_mcp_context","arguments":{},"result":null,"error":null,"status":"in_progress"}}`
	mcpDone := `{"type":"item.completed","item":{"id":"m1","type":"mcp_tool_call","server":"harne8-pose","tool":"pose_mcp_context","arguments":{},"result":{"content":[]},"error":null,"status":"completed"}}`
	answer := `{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"I cannot complete this review."}}`
	empty := `{"type":"item.completed","item":{"id":"i3","type":"agent_message","text":"  "}}`
	if delegation.UnengagedReviewRun(interruptionInput("", plan), []byte(mcpStart+"\n"+mcpDone+"\n"+answer+"\n"), "") {
		t.Fatal("N43: a turn that used an MCP tool was taken for unengaged")
	}
	if delegation.UnengagedReviewRun(interruptionInput("", plan), []byte(empty+"\n"), "") {
		t.Fatal("N44: an empty message was taken for an answer")
	}
	if !delegation.UnengagedReviewRun(interruptionInput("", plan), []byte(empty+"\n"), "I cannot complete this review.") {
		t.Fatal("N41: the captured output was not read as the run's answer")
	}
}
