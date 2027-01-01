package pose

import "github.com/harne8/pose-mcp/internal/delegation"

// interruptionInput binds a dispatch plan to the private session store and the
// review draft reader of this project.
func interruptionInput(projectRoot string, plan DispatchPlan) InterruptionInput {
	return InterruptionInput{Config: plan.Config, Task: plan.task, Session: plan.session, ExtraChannels: plan.extraChannels,
		SaveSession:    func(session string) (string, error) { return saveReviewSession(projectRoot, session) },
		DraftAttempted: reviewDraftAttempted}
}

func classifyReviewInterruption(projectRoot string, run *ReviewRun, plan DispatchPlan, transcript []byte, runErr, ctxErr error) (string, string, error) {
	return delegation.ClassifyInterruption(run, interruptionInput(projectRoot, plan), transcript, runErr, ctxErr)
}
