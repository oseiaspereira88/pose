---
slug: pose-review-batch-runs-and-closes
status: done
created_at: 2026-12-07
completed_at: 2026-12-13
supersedes:
depends_on: pose-review-batch-prepares-in-a-worktree, pose-close-orders-the-batch-records
remediates:
priority: 1
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:review-batch-run
---

# Spec: O motor revisa o lote um grupo por vez e fecha cada aprovação na hora

## 1. Intent

### Goal

`pose review batch run` retoma primeiro os runs interrompidos do lote, despacha os grupos um por vez, registra a conclusão de cada run completo e fecha cada escopo aprovado logo em seguida, no HEAD do lote.

### Business value

Aprovações não fechadas eram derrubadas pela validação seguinte; runs retomáveis eram descartados; grupos em paralelo esgotavam a cota do revisor (ADR `engine-runs-the-review-batch`).

### Constraints

Nenhum escopo é dado como revisado sem conclusão registrada; o fechamento segue a ordem da spec `pose-close-orders-the-batch-records`.

### Non-goals

Corrigir achados; julgar follow-ups.

## 2. Requirements

- R1: Antes de despachar, o run retoma na própria sessão cada run interrompido do lote cujo bundle continua atual.
- R2: Despacha os grupos propostos um por vez, cada um só com os membros ainda a revisar; um grupo para no primeiro limite de uso, e o run do lote para com ele, dizendo a liberação gravada.
- R3: Registra a conclusão de cada run completo (`pose review conclude --apply`) e mostra os follow-ups com a orientação de julgá-los pelo mérito.
- R4: Fecha cada escopo aprovado logo depois da conclusão, no HEAD do lote, antes de qualquer validação nova.
- R5: `pose review batch status` mostra, por escopo: revisado, aprovado, fechado, interrompido (com a liberação) ou a revisar, e o próximo comando.
- R6: `pose review batch run --now` retoma os runs interrompidos sem esperar a liberação gravada (spec `pose-delegate-resume-overrides-a-stale-reset`).

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-07-pose-review-batch-runs-and-closes.md
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_batch_test.go
- created: pose-mcp/internal/cli/review_batch_limit_no_reset_test.go
- modified: pose-mcp/internal/cli/review_batch_triage.go
- modified: pose-mcp/internal/cli/close_commit_round20_test.go
- created: pose-mcp/internal/cli/review_batch_refused_round21_test.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/pose/closeout_own_attestation_test.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- created: pose-mcp/internal/cli/review_batch_run_followups_test.go
- created: pose-mcp/internal/cli/review_batch_close_rerun_test.go
- modified: pose-mcp/internal/cli/close_commit_marker_test.go
- created: pose-mcp/internal/cli/review_batch_stash_note_test.go
- created: pose-mcp/internal/cli/review_batch_stash_note_round30_test.go

### Delivery targets
- capability:review-batch-run module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_closeout.go

## 4. Tasks

- [x] Retomada antes do despacho (R1)
- [x] Grupos um por vez e parada no limite (R2)
- [x] Conclusão e fechamento imediato (R3, R4)
- [x] Status (R5)
- [x] `--now` (R6)

## 5. Decisions
- D1: Segue a ADR `engine-runs-the-review-batch`.

## 6. Validation

### Strategy
Agente falso que aprova citando a evidência selada do brief, e que atinge o limite enquanto um arquivo existe: o run conclui, commita os registros com o trailer do lote e fecha o aprovado com o trailer da spec; no limite para com a liberação; o run seguinte sem `--now` não despacha; com `--now` retoma o run interrompido na sessão dele e fecha.

### Requirement trace
- R1 [satisfied] test:TestABatchStopsAtTheLimitAndResumesFirst
- R2 [satisfied] test:TestABatchStopsAtTheLimitAndResumesFirst
- R3 [satisfied] test:TestTheEngineRunsAReviewBatch test:TestABatchListsTheFollowUps
- R4 [satisfied] test:TestTheEngineRunsAReviewBatch
- R5 [satisfied] test:TestTheEngineRunsAReviewBatch
- R6 [satisfied] test:TestABatchStopsAtTheLimitAndResumesFirst

## 7. Final Report

### Delivered scope
`pose review batch run`.

### Execution log
- 2026-12-08 (rodada 14 do lote, primeiro lote pelo motor, sob a regra de convergência da política): corrigidos F01, F02, F03, F07, F08; 5 achado(s) julgados pelo mérito ficam follow-ups (nenhum é alto do código desta spec nem regressão declarada das correções recentes).
- 2026-12-07: o código do run (`pose-mcp/internal/cli/review_batch.go`, testes em `review_batch_test.go`) entrou no commit da spec `pose-review-batch-prepares-in-a-worktree`, que o declara: os dois comandos são um arquivo. Um grupo só despacha os membros ainda a revisar (um run retomado já resolveu o seu).
- 2026-12-08: a rodada 14 (o primeiro lote real) achou o run sem artefatos próprios (F01): os commits de correção do run vão sob este trailer e o declaram. Corrigidos: o lote para em qualquer run interrompido de um grupo, com ou sem horário de liberação (F03); um escopo só é dado como fechado quando o close diz que commitou (F07); um aprovado cujo close parou é fechado de novo no próximo `run` (F08). Os demais achados da rodada viraram follow-ups.
- 2026-12-08 — follow-ups F04, F06, F09 e F10 da rodada 14, rejulgados por mérito, corrigidos: a saída da retomada e do despacho do grupo chegam ao motivo do escopo, uma aprovação não verificável é failed com o motivo, e o JSON leva a orientação de mérito.
- 2026-12-08 — achado no teste do F04 de prepares: um close que parava deixava o escopo aprovado como sealed, e o run seguinte o revisaria de novo; agora ele fica approved e o run seguinte tenta só o close.
- 2026-12-08 (rodada 16): o lote travava sem revisar nada. Um escopo selado de novo continuava sendo membro do grupo antigo, que o devolvia ao run interrompido de antes; a cada execução ele era selado outra vez e ganhava mais um grupo `resealed-*`. Um membro com bundle substituído impedia o grupo de começar, e o `break` segurava todos os grupos seguintes. Agora um escopo selado de novo pertence só ao seu grupo novo (`memberOfGroup`), o reseal reaproveita esse grupo (`openGroup`), um membro com bundle substituído é selado de novo no head do lote antes do despacho (`resealMember`), e só uma interrupção para o lote.
- 2026-12-08 (rodada 16, achados BatchLedgerRecovery e NonresumableUsageLimit): o ledger agora é lido inteiro antes de qualquer despacho, e uma leitura incompleta não despacha nada (`batchLedger`). Um run recuperado que parou no limite de uso para o lote. Um limite de uso sem sessão para retomar devolve o membro a `not-started` com o reset, para o lote, e o membro espera o reset antes de ser despachado de novo. `ResealedMembership` foi resolvido pelo `memberOfGroup` da entrada anterior.
- 2026-12-08 (rodada 16, achados ResumePreflightClassification e ResumeResultBinding): só um bundle substituído (`supersededRun`) leva a selar de novo um run interrompido. Qualquer outro motivo que impeça planejar o resume é reportado e para o lote, mantendo o run. Depois do resume, só o run que continua o interrompido (`continuationOf`) resolve o escopo; um resume que não continuou nada é a recusa do resume, e o comando sai com ela.
- 2026-12-08 (rodada 16, achados DispatchResultBinding e GroupDiagnostics): cada membro é resolvido pelo run que o despacho informou para ele (`parseGroupDispatch`, incluindo o documento de um grupo de um membro só), e esse run precisa estar no ledger, ser do escopo e, quando o lote conhece o bundle do membro, ser desse bundle. Um membro sem run guarda o que o despacho disse dele (status, motivo, erro, exit). Um grupo que falha antes de qualquer membro rodar faz o comando falhar.
- 2026-12-08 (rodada 16, achados PendingCloseFinish, RecordedDecision e CloseCommitRecovery): uma aprovação cujo close parou segura o `finish` sem `--abandon`, e a próxima ação a nomeia. Uma conclusão registrada como aprovada que o gate não aceita é reportada com o motivo do gate (`unapprovedState`), não como pedido de mudanças. Um close que transitou a spec e parou antes do commit é commitado pelo run seguinte, sob o trailer da própria spec.
- 2026-12-09 (rodada 20): corrigido BR307. O close de um escopo aprovado deixa um marcador no diretório Git do worktree com o HEAD em que começou, num worktree limpo; a recuperação de um close já satisfeito commita o que ficou só se o marcador existe e o HEAD não mudou. Sem o marcador, as mudanças não são de nenhum passo e o close não roda (`TestAStoppedCloseWithoutItsMarkerIsNotCommitted`); a recuperação com marcador continua passando (`TestAStoppedCloseCommitIsRecovered`).
- 2026-12-09 (rodada 20): o checkpoint de um close parado não é mudança de nenhum passo do lote. O próximo passo começa sobre ele e nunca o commita (`stepChanges`, `TestACloseCheckpointIsNoStepsChange`).
- 2026-12-09 (rodada 20): corrigido BR309. Uma conclusão gravada cujo documento não pode ser lido deixa o membro como falho, em vez de assentá-lo com decisão e follow-ups vazios. Não há teste dedicado, porque o caminho exige um passo de conclusão com saída corrompida; a suíte do lote continua verde.
- 2026-12-09 (rodada 20): o lote regenera e commita o índice depois de cada close commitado (`reindexAfterClose`, coberto por `TestTheEngineRunsAReviewBatch`), para que o close seguinte não pare numa geração desatualizada.
- 2026-12-09 (rodada 21): a conclusão recusada de um membro falho ficava sem commit no worktree do lote e parava o close seguinte como mudança que nenhum passo produziu. O lote agora commita os registros também quando a conclusão é recusada (`TestARefusedConclusionIsCommitted`; a mutação reprova).
- 2026-12-10 (lacuna vista ao encerrar a rodada 25): um close aprovado que parava por dependência ou rastreio deixava o checkpoint em closeout-plans sem commit, e o `finish` recusava o worktree sujo, mesmo com `--abandon`. O `finish` passa a descartar os checkpoints não rastreados antes de verificar o worktree, porque um checkpoint é estado operacional do close, não progresso, e o close roda de novo pela origem. Coberto em review_batch_test.go, com mutação.
- 2026-12-11 (rodada 26): um close que parou deixou o checkpoint em `.pose/closeout-plans/`, e a validação seguinte recusou o commit dela por isso. `commitStepUnder` passa a ler as mudanças por `stepChanges`, que já excluía os checkpoints. Coberto em TestACloseCheckpointIsNoStepsChange, com mutação.
- 2026-12-11 (rodada 26): o close de uma spec aprovada parou por dependência e deixou o checkpoint sem commit. A validação do lote rodou com esse arquivo no worktree, registrou a proveniência material de todas as 594 specs como `unavailable`, e nenhum selo achou evidência (29 recusas). A preparação passa a remover os checkpoints e exigir o worktree limpo antes de validar (`cleanForValidation`). Coberto em TestACloseCheckpointIsNoStepsChange, com mutação.
- 2026-12-11 (rodada 26, CloseRecoveryInventory5, high; mesmo defeito do N706 de pose-close-orders-the-batch-records): a recuperação de um close parado commitava todo o inventário do worktree, inclusive mudanças que nenhum close escreve, e ignorava um inventário ilegível. Agora um inventário ilegível ou um caminho fora das saídas do close não commita nada e mantém a spec aprovada com o motivo; sem nada a commitar, só fecha se o histórico já tem a spec done. Coberto em TestAStoppedCloseRecoveryCommitsOnlyTheClosesOutputs, com mutação.
- 2026-12-11 (rodada 26, FinishCheckpointAdmission5): o finish descartava os checkpoints de close do worktree antes de verificar branch, head preparado e origem; um finish recusado já tinha mudado o worktree. O descarte passa para depois dessas verificações e do preflight da origem. TestARefusedFinishKeepsTheCloseCheckpoint falha com o código anterior e passa com o novo.
- 2026-12-11 (rodada 26, rejulgamento por mérito): ResetAdvice5 um membro não iniciado por limite, com reset_at futuro, faz o próximo passo dizer que o revisor está limitado até o reset (ou --now), não rodar os grupos restantes (TestANotStartedMemberHoldsTheReset, mutação morta).
- 2026-12-11 (rodada 27, N601 high): a recuperação de um close parado não commita mais o que está nos diretórios de saída por pertencer a eles. O close retomado commita só as saídas que registrou (spec pose-close-orders-the-batch-records); quando o close diz já satisfeito sem commitar, o que ficou vai para um stash nomeado (recuperável) e o close roda de novo a partir do HEAD limpo do marcador. TestAStoppedCloseIsRunAgainNotSweptIn.
- 2026-12-11 (rodada 27, N602): discardCloseCheckpoints apagava os checkpoints antes de checar as outras sujeiras, e tratava como não rastreado tudo que não estava em HEAD, inclusive um checkpoint staged ou uma leitura do Git que falhou. Agora o inventário inteiro é classificado antes: com qualquer outra mudança na worktree nada é removido, e só se apagam checkpoints spec-*.json que o Git lista como não rastreados. TestAFinishOverOtherChangesKeepsTheCheckpoints; as duas mutações reprovam.
- 2026-12-11 (rodada 27, N603): já resolvido na rodada 26 (ResetAdvice5): batchNextAction conta um membro não iniciado com reset futuro como pendente e aconselha esperar ou usar --now.
- 2026-12-12: Round 28 N703: a member stopped at a usage limit with no session to resume is marked usage_limited; the batch stops on it whether or not the reviewer gave a reset, and status advises waiting. The stop predicate is memberStopsBatch.
- 2026-12-12: Round 28 N702: the checkpoint directory is no longer hidden from the dirty-worktree refusal; a staged or tracked checkpoint, any other file there or a change elsewhere refuses and removes nothing, and only an untracked checkpoint the engine reads as valid for the spec its name gives is removed.
- 2026-12-12: Round 28 N704: every outcome after the stash names it (batchStashNote).
- 2026-12-12: Round 30 N901: a closeout checkpoint name the index stages or HEAD tracks is not an untracked checkpoint, even with a new file in its place, so a staged deletion with a recreated checkpoint refuses the cleanup and nothing is removed. N906: the stash recovery commands quote the worktree path as one shell operand. Tests TestAFinishOverOtherChangesKeepsTheCheckpoints (N901 case) and TestTheStashNoteQuotesTheWorktree; a mutation fails each.

### Follow-ups
- [done] R1/R6: The batch discards the resume exit code (batch review round 14, F04). Feito em 2026-12-08: o código de saída e a mensagem de uma retomada que para antes de continuar o run ficam no motivo do escopo (TestABatchKeepsWhatAFailedResumeSaid cobre a falha do próprio run retomado). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2/R3: The batch settles the newest ledger entry for a scope and group without binding it to the current dispatch result, sealed bundle, or review purpose (batch review round 14, F05). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R2/R5: The batch discards the group exit status and most per-member structured diagnostics (batch review round 14, F06). Feito em 2026-12-08: o código de saída do despacho do grupo chega aos membros que ele não assentou. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R3/R5: Approval verification errors and non-current approvals are reduced to changes-requested, even when the recorded review did not ask for changes (batch review round 14, F09). Feito em 2026-12-08: uma aprovação que não pode ser verificada deixa o escopo failed com o motivo, não changes-requested. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R3: JSON mode returns follow-up summaries but omits the merit-based guidance printed by the human renderer (batch review round 14, F10). Feito em 2026-12-08: o JSON do lote leva follow_up_guidance quando há follow-ups (TestABatchListsTheFollowUps, que reprova sem a correção). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Give the resume-first test a second group and a last-member limit with no reset, so the trace observes cross-group stopping (batch round 16, CrossGroupFixture): waits because the ordering is implemented and exercised by the run tests; only the fixture's coverage is thin. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Refuse batch flags on verbs that ignore them, such as `batch status --now` and `batch run --abandon` (batch round 16, IgnoredBatchFlags): waits because an ignored flag changes no record. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Say why the batch lock could not be taken (inaccessible directory, read-only filesystem) instead of naming a competing writer for every error (batch round 16, BatchLockDiagnostics): waits because the refusal is correct and only its wording is imprecise. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Reconcile unsaved dispatches of every group before any group dispatches (batch round 20, BR301): waits because the batch runs under a reviewer account without a usage window and one operator drives it; the batch status shows each member state, so the gap is visible (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Stop a group on a typed usage-limit cause, whatever the reset or session (batch round 20, BR302): waits because the batch runs under a reviewer account without a usage window and one operator drives it; the batch status shows each member state, so the gap is visible (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Dispatch again a member saved as not-started after a nonresumable limit instead of settling its old ledger record (batch round 20, BR303): waits because the batch runs under a reviewer account without a usage window and one operator drives it; the batch status shows each member state, so the gap is visible (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Bind the reviewed run to the exact bundle, purpose and group, and use coverage losses in settlement (batch round 20, BR304): waits because one batch worktree is the only writer of its members' ledger (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Settle with the exact resumed continuation, not a search over all continuations (batch round 20, BR305): waits for the same reason as BR304 (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Return a partial group failure or cancellation as the operation's outcome (batch round 20, BR306): waits because the batch runs under a reviewer account without a usage window and one operator drives it; the batch status shows each member state, so the gap is visible (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Set closed from the close operation's structured transition and commit, not text markers (batch round 20, BR308): waits because the close output markers are engine-owned and covered by the close tests (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Verify the stored worktree and batch branch before resume, reseal or close in batch run (batch round 20, BR310): waits because prepare creates the worktree and finish already verifies it before merging (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Tell an unavailable bundle from a verified stale one before resealing (batch round 20, BR315): waits because a reseal of an unavailable bundle only re-reviews the member; nothing is approved without verification (owner:@pose-maintainers crit:medium review:2027-01-31)
