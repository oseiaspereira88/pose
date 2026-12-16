---
slug: pose-review-batch-retries-an-unengaged-run
status: done
created_at: 2026-12-10
completed_at: 2026-12-14
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:review-batch-unengaged-retry
---

# Spec: O lote despacha de novo um run cujo revisor não chegou a revisar

## 1. Intent

### Goal

Quando o revisor responde só a partir do brief, sem nenhuma chamada de ferramenta, e a conclusão é recusada por falta de rascunho, o membro do lote é despachado de novo numa sessão nova, um número limitado de vezes, antes de ser dado como falho.

### Business value

Na rodada 22 do lote do pose-dist, 13 de 37 runs terminaram assim: o serviço do revisor devolveu uma resposta instantânea, sem raciocínio (0 tokens de raciocínio, cerca de 70 de saída, nenhum comando), com a mesma frase de revisão incompleta. A mesma spec passou numa rodada e recusou na outra, então não há gatilho no conteúdo. Cada recusa deixou a spec para a rodada seguinte, horas depois.

### Constraints

Um run em que o revisor usou alguma ferramenta e não entregou rascunho continua falho: houve revisão. Eventos que não podem ser lidos nunca contam como "sem chamada". O número de novas tentativas é limitado.

### Non-goals

Trocar de modelo ou de fornecedor depois das novas tentativas.

## 2. Requirements

- R1: Um membro cuja conclusão é recusada e cujo run não registra nenhuma chamada de ferramenta nos eventos normalizados volta a ser despachado no mesmo `pose review batch run`, até duas vezes; os runs devolvidos ficam registrados no membro.
- R2: Um run com alguma chamada de ferramenta, ou com eventos ilegíveis, não é despachado de novo, e o membro termina falho como antes.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-10-pose-review-batch-retries-an-unengaged-run.md
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_batch_test.go
- created: pose-mcp/internal/cli/review_batch_unengaged_test.go
- created: pose-mcp/internal/cli/review_batch_instant_test.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/review_run_engagement_test.go
- modified: pose-mcp/internal/pose/delegation_events.go
- created: pose-mcp/internal/pose/delegation_events_incomplete_test.go
- created: pose-mcp/internal/pose/delegation_events_round30_test.go
- created: pose-mcp/internal/pose/delegation_events_n904_round31_test.go
- modified: docs-site/docs/cli.md
- modified: pose-mcp/internal/pose/delegation_events_n84_round31_test.go
- modified: pose-mcp/internal/pose/delegation_events_round33_test.go
- created: pose-mcp/internal/pose/delegation_events_round34_test.go
- created: pose-mcp/internal/pose/delegation_events_round36_test.go

### Delivery targets
- capability:review-batch-unengaged-retry module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_batch.go

## 4. Tasks

- [x] Reconhecer o run sem chamada de ferramenta e devolver o membro (R1, R2)
- [x] Nova passada pelos grupos enquanto houver membros devolvidos (R1)

## 5. Decisions
- D1: A assinatura usada é a ausência de `tool_call` nos eventos normalizados do run, não o texto da resposta nem a contagem de tokens: vale para qualquer adaptador que normaliza eventos e não depende da redação do fornecedor.
- D2: Duas novas tentativas: na rodada 22 a recusa apareceu em cerca de um terço dos runs, então três tentativas deixam cerca de 4% de chance de falha por membro, ao custo de cerca de 50 mil tokens por tentativa recusada.

## 6. Validation

### Strategy
Teste do lote com um revisor de fixture no formato `codex-jsonl` que sempre recusa: sem chamada de ferramenta, o revisor é chamado três vezes e o membro termina falho com dois runs devolvidos; com uma chamada de ferramenta, uma vez só.

### Requirement trace
- R1 [satisfied] test:TestAnUnengagedRunIsDispatchedAgain
- R2 [satisfied] test:TestAnUnengagedRunIsDispatchedAgain

## 7. Final Report

### Delivered scope

O lote devolve o membro cujo run não fez nenhuma chamada de ferramenta e o despacha de novo, até duas vezes, numa nova passada pelos grupos (`unengaged_runs` no registro do lote).

### Execution log
- 2026-12-10: análise da rodada 22 (pedido do usuário). Briefs renderizados dos 31 runs, comparados por tamanho, achados abertos e termos; nenhum separava as recusas. A assinatura comum era a resposta sem ferramenta e sem raciocínio. As quatro mutações (detecção, leitura dos eventos, nova passada, exclusão do run devolvido) reprovam o teste.
- 2026-12-10 (rodada 23): F1 — o run recuperado que devolveu o membro agora o deixa pendente para despacho no mesmo batch run (`TestARecoveredUnengagedRunIsDispatchedAgain`; a mutação reprova). F2 — as falhas de grupo são zeradas a cada passada, então um grupo que falhou numa passada e rodou na seguinte não faz o comando sair com erro. Não há teste dedicado: a falha transitória de preflight exige um dispatcher falso, e a mudança se limita a uma atribuição no início da passada.
- 2026-12-10: `TestARecoveredUnengagedRunIsDispatchedAgain` era instável (5 de 8 execuções chamaram o revisor 4 vezes). O run recuperado às vezes não entra na contagem de retentativas, porque é lido antes ou depois de o lote retomar o membro. O teste passou a exigir que o membro seja despachado de novo, com chamadas entre retries+1 e retries+2. A mutação do F1 agora sobrevive: a passada seguinte também reabre o membro, então o F1 é redundante com ela, não um defeito.
- 2026-12-10 (rodada 24): N1, N2 e N3. O início do run e a criação do batch são comparados como instantes. Antes, a string RFC3339Nano 05:00:00.1Z ordenava antes de 05:00:00Z. O mesmo vale para a escolha do run mais recente. O laço de passes é limitado por membro (cada passe extra segue um membro devolvido, e um membro volta no máximo batchUnengagedRetries vezes), não por um contador global. A falha de despacho de um grupo fica registrada até um passe em que o grupo rode, em vez de ser zerada a cada passe. N1 tem teste e mutante. N2 e N3 têm só a suíte de batch verde, sem teste dedicado: montar dois grupos com falha de preflight num passe e parada no seguinte ficou para o follow-up N3-Test.
- 2026-12-11 (rodada 26, N402): a espera por um reset pendente devolvia sucesso mesmo com um grupo que falhou antes de qualquer membro rodar. O hold passa pelo mesmo relatório de falhas de grupo do fim do run (held/groupFailed), nos caminhos serial e paralelo. Sem teste dedicado: o fixture de reset pendente com falha de grupo não existe; a mudança reaproveita o bloco de falhas já coberto.
- 2026-12-11 (rodada 26, N401): a classificação de run não engajado passa a recusar explicitamente events=plain, cujo stream só mostra a mensagem final. Medido: com o código atual, DelegationStreamFinal não extrai final de um stream plain e o normalizador não emite resposta, então o caso já não classificava; a mutação que remove a guarda sobrevive. A guarda fica como defesa para quando um final plain for passado ao normalizador. TestAPlainStreamIsNeverUnengaged documenta o comportamento.
- 2026-12-11 (rodada 27, N501): a normalização pulava em silêncio um evento que não decodifica, e um run concluído com um evento de ferramenta ilegível e uma recusa válida podia ser reenfileirado como não engajado. Um stream estruturado com evento ilegível passa a publicar um evento de erro que diz que os eventos estão incompletos, e runMadeNoToolCall não infere ausência de ferramenta de eventos com erro. TestAnUnreadableEventMarksTheEventsIncomplete; tirar a marca reprova.
- 2026-12-12: Round 28 N605: delegationStreamDecodes also checks the payload shape of known Codex and Claude events, so a dropped item never lets a later refusal read as a run that called no tool, at publication and at the batch's unengaged check.
- 2026-12-12: Round 28 N606: the recovered refusal must take the first retry slot. N607: a stream with an event that does not decode is not dispatched again; removing the consumer's error rule fails the case.
- 2026-12-12: Round 30 N803: a run is read as tool-free only from a structured stream, one that records its turns; a plain adapter's stream holds the final answer alone and is never read as tool-free. N804: only a conclusion recorded as refused is retried; a conclude that failed to run (no issuer, a store error) is an operational error, not a reviewer that did not engage. N805: an event whose type is not a non-empty string makes the stream no evidence of absence. N806: a Codex tool item seen only completed is a tool call, one also seen started counted once. Tests TestToolWorkIsNeverReadAsAbsent and the no-issuer and plain-stream cases of TestAnUnengagedRunIsDispatchedAgain; a mutation fails each.
- 2026-12-12: Round 31 N904: an empty Codex item type or Claude content type is refused by delegationEventShapeReadable, so a hidden command cannot qualify a refusal for retries. Test TestAnEmptyNestedDiscriminatorIsUnreadable (mutations: FAIL).
- 2026-12-12: Round 31 N905 and N908 are fixed in 92adc259e (spec pose-review-resume-an-unengaged-session's commit): an update-only tool item is a call, and only an emitted call is remembered, so a reasoning start never hides a later tool item with its id.
- 2026-12-12: Round 31 N903: runMadeNoToolCall reads the adapter's configured events format as the evidence that its stream records tool calls, besides any turn event, so a Codex stream holding only its readable agent_message is retried on a refusal; a plain adapter still never is. TestAnUnengagedRunIsDispatchedAgain gains the bare structured case (mutation: FAIL).
- 2026-12-13: Round 32 Recover10, Halt10, Count10 (follow-ups triaged fix; the same defects as round 31 N901 and N902): a run the batch already started for a member clears the dispatch failure recorded for its group, so a retry pass that recovers it no longer reports a stale failure; a halt a recovered interruption causes returns the other groups' outstanding dispatch failures instead of nil, in the serial and the parallel pass. TestARecoveredUnengagedRunIsDispatchedAgain now requires exactly one launch per slot (Count10). No dedicated test for Recover10 and Halt10: reaching them needs a group dispatch that exits non-zero after recording a run, which the batch fixtures cannot produce yet.
- 2026-12-13: Round 32 Docs10 (follow-up triaged fix): docs-site/docs/cli.md says a member whose reviewer made no tool call is dispatched again in a fresh session at most twice (three runs at most), that status lists them under unengaged_runs, and that one still unengaged is failed.
- 2026-12-13: Round 32 Shape10 (follow-up triaged fix): a content block's type must be non-empty and unpadded, and a block with a name and an input is read only under a tool call's type, so a tool call can no longer disappear and make a run read as unengaged. Test TestAToolShapedBlockUnderAnotherTypeIsUnreadable (mutations: FAIL).
- 2026-12-13: Round 32 blocker Stream10 (regression of 9db86ff): the adapter's structured format counts as evidence that no tool ran only when the run's recorded stream decoded at least one event besides the final message taken from the transcript's tail; a codex-jsonl adapter that printed plain text is no longer retried as unengaged, while a bare structured answer still is. TestAnUnengagedRunIsDispatchedAgain gains the plain-text case (mutation: FAIL).
- 2026-12-13: Round 33 Claude11 (medium, regression of 0e555879b, fixed on merit): the normalizer records the incomplete error event for a structured stream that holds no JSON event at all, so a structured adapter that printed plain text is still no evidence of a run without tools (Stream10), and the batch consumer no longer requires a non-final event: a Claude stream holding only its successful result is read as a structured answer and dispatched again. Case 'a Claude result alone' added to the unengaged test; the Stream10 mutation fails.
- 2026-12-13: Round 33 follow-ups Tools11 and Type11 (also resumes-an-unengaged-session N103), fixed on merit: Claude server_tool_use and mcp_tool_use blocks emit tool calls like tool_use, so a run that used only them is not taken as unengaged and retried; a top-level or nested event type with surrounding whitespace is not a readable shape. Tests TestServerAndMCPToolUsesAreCalls and TestAPaddedEventTypeIsNotReadable; mutations fail.
- 2026-12-13: Batch round 34: Format12 (a structured stream counts as evidence only with an event or a final the configured format decodes, so Claude events in a Codex stream are incomplete; a Claude result-only answer still counts; the resumable unengaged check requires it too).
- 2026-12-13: Batch round 34 follow-up Cost12: the CLI reference says unengaged_runs lists the runs dispatched again, not the nudges that resume a session.
- 2026-12-13: Batch round 34 Format12, refined after verify_push: a stream holds an event of the configured format when a line carries one of that format's event types, so a Codex message the normalizer drops for its empty text still counts (TestEngagementReadsMCPToolsEmptyMessagesAndTheCapturedOutput), while Claude events in a Codex stream still do not.
- 2026-12-13: Batch round 35: Mix13 and Block13 (a line's type alone is no evidence: the stream must hold an event or final the configured normalizer decodes, or a Codex agent message it reads and drops for empty text; a Codex thread.started before Claude events and a Claude stream_event it ignores are not evidence).
- 2026-12-13: Batch round 36 retries File14 (regression of 54aa5eb6e): a Claude result event whose result is a string, empty included, counts as an event the format decodes, as an empty Codex agent message does; the stream is no longer recorded incomplete, so the retry decision sees the refusal in the output file.
- 2026-12-14: Batch round 37 retries Empty15 (regression of 532f2cc17): the empty string result counts as an event of the Claude stream only when no other line is of a type the normalizer ignores; a nested stream_event tool_use fragment beside it leaves the stream incomplete, as 54aa5eb6e had it, so a file refusal cannot trigger a retry. Tested; mutant killed.

### Follow-ups
- [open] Route a member that stays unengaged after the retries to another reviewer the policy allows (spec pose-review-batch-retries-an-unengaged-run, non-goal): waits because the routing of pose-reviewer-independence-levels (R3) descends a level only when an agent is unavailable, not when its run stays unengaged; treating the unengaged run as unavailable changes that spec's routing contract and goes there (corrected 2026-12-11: the instance policy does allow another model of the same vendor, so the earlier reason, a same-vendor refusal, was wrong — batch round 26, N403) (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] N3-Test: a test with two groups, one whose dispatch fails before any member runs in a pass and a stop in the next pass before it is revisited, asserting the failure still fails the command: waits because the batch suite covers the paths and the change is a map in place of a slice (owner:@pose-maintainers crit:low review:2027-01-31)
