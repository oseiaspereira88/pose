---
slug: pose-review-resumes-an-unengaged-session
status: done
created_at: 2026-12-10
completed_at: 2026-12-14
supersedes:
depends_on: pose-review-batch-retries-an-unengaged-run
remediates:
priority: 2
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:review-unengaged-session-resume
---

# Spec: An unengaged review session is resumed with a nudge before a new one is tried

## 1. Intent

### Goal

A review run whose reviewer answered without one tool call and without a draft is recorded as
interrupted (`unengaged`), and its own session is resumed once with a short nudge before the
member goes to a new session.

### Business value

Asked afterwards, the reviewers of three such runs said nothing had blocked them: they had
"conflated not having performed verification with being unable to perform verification". Resumed
with a nudge, all three started reviewing at once. The session's context is already there, so the
resume costs no more than a new session, and the run's lineage stays one chain.

### Constraints

A run with a tool call, a draft, unreadable events or no declared resume is never unengaged. The
nudge is engine text, prefixed to the brief and stripped before the brief digest is checked. Each
session is nudged once; new sessions stay bounded by the retry spec.

### Non-goals

Recording the reviewer's own explanation of the refusal.

## 2. Requirements

- R1: A run whose normalized events hold an answer and no tool call, whose output holds no draft,
  and whose agent declares events and a resume, ends interrupted with cause `unengaged`, resumable
  when its session was captured; its resume opens with the engine's nudge and is otherwise the
  run's brief.
- R2: The batch resumes such a member in its session without stopping the batch; a resume that is
  itself unengaged sends the member to a new session, up to the retry bound, and then fails it.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-10-pose-review-resumes-an-unengaged-session.md
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/cli/review_batch.go
- created: pose-mcp/internal/cli/review_batch_nudge_test.go
- modified: pose-mcp/internal/pose/judged_follow_ups.go
- modified: pose-mcp/internal/pose/delegation_events.go
- created: pose-mcp/internal/pose/review_run_engagement_test.go
- modified: pose-mcp/internal/pose/delegation_events_test.go
- created: pose-mcp/internal/pose/review_run_engagement_round27_test.go
- created: pose-mcp/internal/cli/review_batch_resume_refusal_test.go
- created: pose-mcp/internal/pose/review_run_engagement_round28_test.go
- created: pose-mcp/internal/pose/task_engagement_round30_test.go
- modified: pose-mcp/internal/pose/delegation_events_round30_test.go
- modified: pose-mcp/internal/pose/delegation_task.go
- created: pose-mcp/internal/pose/delegation_events_n84_round31_test.go
- created: pose-mcp/internal/pose/delegation_events_codex_round31_test.go
- modified: pose-mcp/internal/pose/delegation_live.go
- created: pose-mcp/internal/pose/review_run_engagement_round31_test.go
- modified: pose-mcp/internal/pose/review_ledger_memo.go
- modified: pose-mcp/internal/pose/review_ledger_memo_test.go
- modified: pose-mcp/internal/pose/governance_read_view.go
- created: pose-mcp/internal/pose/delegation_events_round32_test.go
- modified: pose-mcp/internal/pose/delegation_list.go
- modified: pose-mcp/internal/pose/delegation_wait.go
- created: pose-mcp/internal/pose/delegation_events_round33_test.go
- modified: docs-site/docs/cli.md
- modified: pose-mcp/internal/pose/delegation_events_round34_test.go

### Delivery targets
- capability:review-unengaged-session-resume module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_batch.go

## 4. Tasks

- [x] Classify an unengaged run as a resumable interruption and open its resume with the nudge (R1)
- [x] Resume it in the batch without stopping; bounded fallback to new sessions (R2)

## 5. Decisions
- D1: The nudge is prefixed and stripped like the batch and group sections are suffixed: the
  brief digest keeps binding the generated brief.
- D2: Each session gets one nudge; a resume that does not engage either is not resumed again.

## 6. Validation

### Strategy
Batch test with a codex-jsonl fixture reviewer whose first answer has no tool call: a resume that
runs a tool settles the member, one that does not sends it to new sessions until the bound; the
resume's input opens with the nudge.

### Requirement trace
- R1 [satisfied] test:TestAnUnengagedSessionIsResumedWithANudge
- R2 [satisfied] test:TestAnUnengagedSessionIsResumedWithANudge

## 7. Final Report

### Delivered scope

### Execution log
- 2026-12-10: tested by hand on three refused sessions of round 22 (codex exec resume with the
  nudge): all three made a tool call at once. Mutations of the classification, the nudge, the
  once-per-session rule and the tool-call test each fail the test.
- 2026-12-10 (rodada 23): o run de pose-index-streamed-budget-follows-history falhou como 'adapter capture incomplete', mas não houve estouro. O revisor imprimiu o draft no stdout de um comando e encerrou o turno sem mensagem final (`last_agent_message: null`), e o motor caiu no ramo da cauda do transcript, que passa de 20000 bytes. Agora, um stream estruturado capturado inteiro, sem mensagem final e sem arquivo de saída, fica com a saída vazia e a captura completa. O classificador o interrompe com a causa `no-final`, retomável. O resume abre com `ReviewNoFinalNudge` (pede só a mensagem final), e o lote o trata como o run sem engajamento: um nudge, depois sessões novas limitadas. `TestANoFinalSessionIsAskedForItsFinalMessage` cobre o caso, e as mutações da classificação e do texto reprovam.
- 2026-12-10 (rodada 24): Nudge-R1-Events, Nudge-NoFinal, Nudge-R2-History e Nudge-R2-Group. Só um stream decodificado inteiro sustenta a conclusão de que não houve ferramenta: uma linha JSON ilegível impede o unengaged (`delegationStreamDecodes`). O pedido de só a mensagem final exige evidência positiva de trabalho (uma chamada ou saída de ferramenta), então um stream só de abertura não recebe "não repita a revisão". O run registra `nudged` quando a continuação abre com o nudge. A sessão recebe o nudge uma vez, lido pela cadeia de resumes (`ReviewSessionNudged`), não pelo proxy `Resumes != ""`, tanto no batch quanto no `delegate resume`. Um membro devolvido pelo resume reabre o grupo (`reopenGroup`). R1-Events, NoFinal e History têm teste e mutante. R2-Group tem só a suíte de nudge verde, e a fixture de recuperação ficou no follow-up.
- 2026-12-10 (follow-up Nudge-Diagnostic da rodada 24): o motivo do membro passa a dizer a causa que o run registrou. Para o unengaged é "answered without a tool call" e para o no-final é "worked and ended without a final message". O nudge ainda não enviado aparece como pendente ("to be resumed"), não como já feito. A falha final diz "did not complete", e o teste de nudge ganhou a expectativa nova.
- 2026-12-10 (rodada 25, N2 e N3, mediums que quebram D2 e R1): `PlanReviewResume` passa a recusar, com `ErrNudgedSessionExhausted`, um run interrompido como unengaged ou no-final cuja sessão já recebeu o nudge, também no `delegate resume` manual. O lote trata essa recusa como uma nova sessão. No stream do Codex, um `agent_message` seguido de uma execução de ferramenta deixa de ser o final, de modo que a sessão que termina sem resposta cai em no-final. Coberto em review_batch_nudge_test.go e delegation_events_test.go, com mutações.
- 2026-12-11 (rodada 26): N31 — uma resposta que só menciona pose-draft era tomada por rascunho; agora o reconhecimento é o do ParseReviewDraft (bloco ou tentativa de bloco). N33 — a classificação normalizava os eventos sem a resposta final estruturada que o run grava, e uma resposta Claude só em result não contava como resposta. TestAMentionOfTheDraftIsNoDraftAndAResultIsAnAnswer, duas mutações mortas. N34 corrigido em 9bc52705c (pose-review-batch-runs-groups-in-parallel, F02).
- 2026-12-11 (rodada 26, rejulgamento por mérito): N32 quando a interrupção não é retomável, o motivo diz que a sessão não podia ser retomada, em vez de after a nudge.
- 2026-12-11 (rodada 27, N41, N43, N44): o leitor de eventos do Codex ignorava mcp_tool_call, então um turno que só usou ferramentas MCP parecia não engajado; início e fim da chamada viram tool call e tool output. Uma agent_message vazia não conta mais como resposta, nem no leitor nem na classificação. A classificação lê como resposta final a saída capturada pelo run quando há uma, que é a que o dispatch publica. TestEngagementReadsMCPToolsEmptyMessagesAndTheCapturedOutput; tirar os dois casos MCP reprova (N43), ignorar a saída capturada reprova (N41).
- 2026-12-11 (rodada 27, N45): uma sessão retomada por limite de uso podia gastar o orçamento de continuação antes de responder; PlanReviewResume devolvia a recusa budget-exhausted, que o batch não classificava, e o batch inteiro parava. A recusa por orçamento gasto passa a selar o membro de novo para uma sessão nova num grupo próprio, como as recusas por continuação entre escopos e por sessão cutucada esgotada; o orçamento gasto é respeitado. TestASpentContinuationBudgetResealsTheMember; tirar a classificação reprova.
- 2026-12-11 (rodada 27, N42): já resolvido na rodada 26 (N32): sem sessão retomável o motivo diz 'in a session that cannot be resumed', não 'after the nudge'.
- 2026-12-12: Round 28 N51: the classifiers read the answer the dispatch selected (file or stream final), never a transcript tail. N53: web search and any unknown Codex item are tool evidence. N54: an empty or whitespace-only output file is no answer. N52: a pending nudge refused for a spent budget charges a fresh session and is never recovered as pending again.
- 2026-12-12: gofmt only.
- 2026-12-12: Round 30 N71: the unengaged and no-final causes are a review's, never a delegated task's: a task that answers directly completes. N72: only an assistant text block is the reviewer's message; a replayed user prompt is no answer. N73: a text block whose text is not a string makes the stream incomplete. N74: a resume that continued nothing on a superseded bundle charges the pending nudge before resealing, as the preflight refusal does, so past the bound the member fails instead of opening another session (no dedicated test: the window between preflight and resume needs a fixture of its own; the charge is chargeRefusedNudge, which TestARefusedNudgeChargesAFreshSession covers). Tests TestATaskThatAnswersDirectlyCompletes and TestOnlyTheReviewersTextIsAnAnswer; a mutation fails N71, N72 and N73.
- 2026-12-12: Round 31 N84: delegationEventShapeReadable requires a string text on a text block, so a null or absent text marks the stream incomplete instead of vanishing before a refusal. Test TestATextBlockWithoutTextIsUnreadable (mutation: FAIL).
- 2026-12-12: Round 31 N83, N85, N905 and N908: codexEventsWith emits a tool item's call once per id from its start, an update or its completion, remembers only emitted calls, keeps that state across the live writer's lines, and an item type the normalizer does not know makes the stream unreadable. Tests TestCodexToolEvidenceIsReadOncePerCall and TestTheLiveCodexStreamEmitsEachCallOnce (mutations: FAIL).
- 2026-12-12: Round 31 N81: the dispatch records where it took the run's output from (answerSource: file or stream-final) whether or not provenance is configured, and classifyReviewInterruption reads the selected answer from it, so a file refusal after startup is unengaged, a tool call with a file answer completes and a file draft is never nudged. Test TestTheSelectedAnswerIsReadWithoutProvenance (mutation: FAIL).
- 2026-12-12: Round 31 N82: ReviewSessionNudged walks to the previous round's run when a round's thread continued that run's session and both record the same session digest (reviewSessionPredecessor), so a round continuing a nudged session is not nudged again; a cold round or a thread of another session starts afresh. Test TestTheNudgeFollowsAContinuedThread (mutations: FAIL).
- 2026-12-12: Round 31 N81 follow-through: copyReviewRuns carries the unexported answerSource, so a memoized run keeps the selected answer's source; TestCopyReviewRunsCoversEveryUnexportedField passes again. Also gofmt of the ReviewRun field block.
- 2026-12-12: Round 31 N81 follow-through: TestCopyReviewRunsCoversEveryUnexportedField lists answerSource among the fields copyReviewRuns copies; gofmt of governance_read_view.go.
- 2026-12-13: Round 32 N95 (follow-up triaged fix): the dispatch's choice of answer (the output file, else the stream's final message within the bound) is selectReviewAnswer, which records the answer's source; TestTheSelectedAnswerIsReadWithoutProvenance now gets the source from it instead of setting answerSource itself, so dropping the assignment fails the test (mutation: FAIL).
- 2026-12-13: Round 32 blockers N91-N94: a completed Codex agent_message whose text is null or absent makes the stream unreadable instead of vanishing (N91); a Claude result whose result is not a string, or whose is_error is not a boolean, does too (N92); an item.updated carrying tool work makes the message before it progress, as the normalizer reads it as a tool call (N93); delegate wait reports a run whose session was nudged and still ended unengaged or without a final as not resumable, as PlanReviewResume refuses it, keeping the interruption it records (N94). Tests TestUnreadableFinalsAndProgressUpdatesAreNotAnswers and TestAnExhaustedSessionIsNotResumable (mutations: FAIL).
- 2026-12-13: Round 33 N101 (medium, regression of 5bd7a7072, fixed on merit): a Codex answer is cleared only by tool work after it (started, updated or completed); a todo_list or error item, quiet as the normalizer classifies it, leaves the answer standing, so dispatch no longer asks again for an answer the run gave. TestOnlyToolWorkAfterAnAnswerMakesItProgress; mutation fails.
- 2026-12-13: Batch round 34 follow-up N113: with two retries and one nudge per session, the CLI reference says at most six runs, as review_batch_nudge_test expects.
- 2026-12-13: Batch round 34 follow-up N112: Format12 (cb7077496) requires an event of the configured format before a run is read as unengaged; this test pins that a structured adapter printing only plain logs, with a refusal in its output file, is not unengaged.

### Follow-ups
- [open] Nudge-R2-Group-Fixture: a recovery fixture in which an unsaved unengaged run is recovered, nudged and refused again, asserting its done group dispatches it once more: waits because the reopen is the same helper the abandoned-run requeue uses and the batch nudge suite covers the dispatch path (batch review round 24, Nudge-R2-Group). (owner:@pose-maintainers crit:low review:2027-01-31)
