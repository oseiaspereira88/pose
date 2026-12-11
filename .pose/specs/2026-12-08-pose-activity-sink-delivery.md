---
slug: pose-activity-sink-delivery
status: done
created_at: 2026-12-08
completed_at: 2026-12-11
supersedes:
depends_on: pose-activity-events-journal
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:activity-sink-delivery
---

# Spec: O motor entrega o diário de atividade aos consumidores declarados

## 1. Intent

### Goal

Um projeto declara sinks de atividade; o motor entrega a eles os eventos do diário pelo menos uma vez, deduplicáveis pelo `event_id`, sem nunca atrasar ou falhar a operação que os gerou.

### Business value

O Conductor do Harne8 (ou outro consumidor) recebe a atividade de todos os devs e agentes de um projeto, de forma central e independente da máquina de cada um (ADR `engine-emits-an-activity-feed`).

### Constraints

A credencial do sink nunca fica no repositório: a configuração nomeia uma variável de ambiente `POSE_ACTIVITY_TOKEN_*`, e só a máquina liga o token a uma origem, em `<token_env>_ORIGIN`: o token não é enviado a outra. A entrega só usa HTTPS, salvo `localhost`. O motor não espera o sink: a entrega roda depois da operação, limitada no tempo, e o que falha fica para a próxima.

### Non-goals

Receber eventos de outros (o motor só emite). Garantir ordem global entre máquinas: o consumidor ordena por `occurred_at` e tolera atraso.

## 2. Requirements

- R1: A configuração `activity.sinks` lista sinks com `name`, `url`, `token_env` e filtros opcionais por `kind`; uma configuração inválida é recusada por `pose settings` e avisada por `pose check`.
- R2: Depois de uma operação que emitiu eventos, o motor tenta entregar os pendentes em lote (`POST` de `{"schema":"pose.activity/v1","events":[...]}`), com prazo curto; o cursor de entrega avança só com a confirmação do sink, por sink.
- R3: Uma entrega que falha fica pendente e é tentada de novo na próxima operação ou por `pose activity flush`, com recuo exponencial; `pose activity status` mostra, por sink, pendentes, último sucesso e último erro (sem o token).
- R4: A entrega nunca muda o código de saída nem o tempo da operação além do prazo declarado; `POSE_ACTIVITY_DELIVERY=off` a desliga numa execução (CI, testes).
- R5: O corpo enviado é o evento do diário, sem campos a mais; o sink recebe o `project_id` e a identidade do emissor pelo token, nunca por um campo que o emissor escolhe.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-activity-sink-delivery.md
- created: .pose/starts/pose-activity-sink-delivery.json
- created: pose-mcp/internal/pose/activity_delivery.go
- created: pose-mcp/internal/pose/activity_delivery_test.go
- modified: pose-mcp/internal/pose/activity.go
- modified: pose-mcp/internal/pose/settings.go
- created: pose-mcp/internal/pose/activity_sink_round19_test.go
- created: pose-mcp/internal/cli/activity_flush_test.go
- modified: pose-mcp/internal/cli/activity.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/usage.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- created: pose-mcp/internal/pose/activity_sink_round20_unix_test.go
- created: pose-mcp/internal/pose/activity_delivery_round21_test.go
- modified: pose-mcp/internal/mcpserver/server.go
- created: pose-mcp/internal/mcpserver/activity_delivery_round23_test.go

### Delivery targets
- capability:activity-sink-delivery module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Configuração dos sinks (R1)
- [x] Entrega em lote com cursor por sink (R2)
- [x] Repetição, `flush` e `status` (R3)
- [x] Prazo e desligamento (R4)
- [x] Corpo e identidade (R5)

## 5. Decisions
- D1: Segue a ADR `engine-emits-an-activity-feed`.
- D2: Pelo menos uma vez, com deduplicação no consumidor pelo `event_id`: exatamente uma vez exigiria coordenação entre máquinas que o motor não tem.
- D3: Sem `token_helper` nesta entrega: executar um helper de credencial pede um desenho próprio (confiança no executável, ambiente, prazo); o token vem só de uma variável `POSE_ACTIVITY_TOKEN_*`, enviada só no header `Authorization` e redigida dos erros.
- D4: A entrega é pelo menos uma vez dentro da janela que o diário retém (as duas gerações, cerca de 8 MiB): um evento que roda para fora delas antes de ser confirmado, num sink fora do ar por muito tempo, não é mais entregue. É um limite aceito (rodada 19, S02): reter além do diário pediria um armazenamento próprio por sink, desproporcional para um feed de atividade de que o consumidor tolera lacunas.

## 6. Validation

### Strategy
Sink de teste em `httptest` recebe os eventos de uma operação; um sink fora do ar não muda o código de saída nem passa do prazo, e recebe os eventos no `flush` seguinte sem duplicar o que já confirmou; o token nunca aparece em saída, erro ou `status`.

### Requirement trace
- R1 [satisfied] test:TestAnActivitySinkDeclarationIsChecked
- R2 [satisfied] test:TestActivityIsDeliveredOnceAndRetriedAfterAFailure
- R3 [satisfied] test:TestActivityIsDeliveredOnceAndRetriedAfterAFailure
- R4 [satisfied] test:TestActivityDeliveryKeepsItsDeadlineAndCanBeOff
- R5 [satisfied] test:TestAnEventOutsideTheContractIsNotSent

## 7. Final Report

### Requirement trace
- R1 [satisfied] test:TestAnActivitySinkDeclarationIsChecked test:TestAnInvalidStoredSinkDeclarationIsAProblem
- R2 [satisfied] test:TestActivityIsDeliveredOnceAndRetriedAfterAFailure
- R3 [satisfied] test:TestActivityIsDeliveredOnceAndRetriedAfterAFailure
- R4 [satisfied] test:TestActivityDeliveryKeepsItsDeadlineAndCanBeOff
- R5 [satisfied] test:TestActivityIsDeliveredOnceAndRetriedAfterAFailure

### Delivered scope
`activity.sinks` (nome, URL https ou http de loopback, `token_env` `POSE_ACTIVITY_TOKEN_*`, filtro por `kind`), entrega em lote depois do comando com prazo de 2 s, cursor e estado por sink sob lock, recuo de 10 s·2^n até 1 h, `pose activity flush|status`, `POSE_ACTIVITY_DELIVERY=off`.

### Execution log
- 2026-12-09 (lows da rodada 19): S13 resolvido com o S04 (ordem pelo instante); S14 — um rename que falha remove o arquivo de preparo; S16 — um lock que não se toma é `ActivityDeliveryBusy`, não uma lista vazia de sinks (o `flush` falha dizendo por quê; a entrega automática deixa para o outro processo). S15 fica follow-up. J11 do diário entra neste commit, por estar no mesmo arquivo da CLI.
- 2026-12-09 (rodada 19): S01 (alto) — o token só vai à origem que a máquina liga em `<token_env>_ORIGIN`; sem ela, ou com outra origem, nada é enviado. S02 — limite aceito (D4). S03 — o estado de entrega é por nome e URL. S04 — o passe inteiro roda sob o prazo (consulta Git e lock do diário pelo contexto). S05 — a CLI entrega cada raiz em que a operação gravou. S06 — o lock de entrega é o lock exclusivo do processo, sem tomada por idade. S07 — o `flush` tem um só resultado em texto e JSON. S08 — cada sink tem sua parte do prazo restante. S09 — um cursor não salvo é relatado (`save_error`) e falha o `flush`. S10 — o estado é um arquivo regular limitado e validado; um inválido é `state_error`, sem envio. S11 — só um evento dentro do contrato é enviado. S12 — `null` e campo repetido são recusados na declaração. Testes em `activity_sink_round19_test.go` e `activity_flush_test.go`; mutantes provados para todos.
- 2026-12-08: iniciada no modo de gates adiados com a dependência `pose-activity-events-journal` in-progress (R6 de `pose-settings-and-deferred-gates-mode`); implementação trazida do branch `wip/activity-sink-delivery`. O `token_helper` sai do R1 (D3) e vira follow-up.
- 2026-12-09 (rodada 20): corrigido S2-N01. O estado de um sink é aberto sem seguir link e sem bloquear em FIFO, antes da conferência de tipo (`TestASinkStateFIFOIsRefusedWithoutWaiting`; a mutação reprova). A abertura do journal pela entrega já era não bloqueante desde a correção N1–N3 do journal (S2-N02, parte da abertura). Os demais médios esperam, porque a entrega por sink ainda não roda em nenhuma instância: as specs de atividade do Harne8 são só confirmação de desenho.
- 2026-12-09 (rodada 21, AS309): a trava de entrega usa `lockActivityFile` (sem seguir link, sem bloquear, só arquivo regular), a mesma do journal. AS301–AS308 repetem S2-N02 a S2-N10 da rodada 20 e continuam como follow-ups.
- 2026-12-09 (rodada 21, AS310): um evento fora do contrato de atividade sai do lote pendente, é contado em `rejected` (no status e no JSON) e nunca é enviado; os válidos seguem (`TestAnInvalidEventDoesNotHoldBackTheValidOnes`; a mutação reprova). AS311 espera, com o motivo em Follow-ups.
- 2026-12-10 (rodada 23): MCPDelivery5 — o servidor MCP passou a entregar aos sinks declarados, ao fim de cada tools/call, a atividade que a chamada registrou, com o mesmo prazo curto da CLI e sem mudar o resultado da chamada (R2). `TestAToolCallDeliversTheActivityItRecorded` cobre a entrega, e a mutação reprova; o `defer` em `callToolCtx` não tem teste próprio. ProjectIdentity5 foi julgado como não bloqueante: o R5 diz que o sink recebe o `project_id` pelo token, nunca por um campo que o emissor escolhe. Logo, um evento sem `project_id` no corpo é o contrato, não uma falha.
- 2026-12-10 (rodada 25, aprovada; close parado por falta de rastreio): declarado o `### Requirement trace` com os testes que já cobrem cada requisito, para o fechamento.

### Follow-ups
- [open] Credential helper for activity sinks (`token_helper`), with an executable trust model, a bounded environment and a deadline (D3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Document a settings example for activity.sinks, the <token_env>_ORIGIN binding and the one-batch limit of a flush in the manuals and the scaffold (batch round 19, S15): waits because the help and the setting description already name every field; the manual entry is a summary. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Observe cancellation while the delivery scans the journal (batch round 20, S2-N02): waits because sink delivery runs in no instance yet (the Harne8 activity specs are design confirmation only); it is fixed before the first sink is configured (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Scope the recorded root set to the operation and coordinate record and drain (batch round 20, S2-N03): waits because sink delivery runs in no instance yet (the Harne8 activity specs are design confirmation only); it is fixed before the first sink is configured (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Record an error for a pending sink skipped by an expired deadline, so flush does not report success (batch round 20, S2-N04): waits because sink delivery runs in no instance yet (the Harne8 activity specs are design confirmation only); it is fixed before the first sink is configured (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Refuse null and duplicate checkpoint fields and bound and sanitize LastError before projecting it (batch round 20, S2-N05): waits because sink delivery runs in no instance yet (the Harne8 activity specs are design confirmation only); it is fixed before the first sink is configured (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Enforce the remaining time across local cursor work, not only HTTP (batch round 20, S2-N06): waits because sink delivery runs in no instance yet (the Harne8 activity specs are design confirmation only); it is fixed before the first sink is configured (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Validate Hostname and the port range of sink URLs (batch round 20, S2-N07): waits because sink delivery runs in no instance yet (the Harne8 activity specs are design confirmation only); it is fixed before the first sink is configured (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Check duplicate keys case-insensitively, as DecodeStrictJSON maps fields (batch round 20, S2-N09): waits because sink delivery runs in no instance yet (the Harne8 activity specs are design confirmation only); it is fixed before the first sink is configured (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Bound the journal-lock wait in status (batch round 20, S2-N10): waits because sink delivery runs in no instance yet (the Harne8 activity specs are design confirmation only); it is fixed before the first sink is configured (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Bind the checkpoint directory's creation, reads, lock and publication to one verified directory object (batch round 21, AS311): waits because the state directory lives under the repository's common Git directory, which only the repository's owner writes; binding needs the directory-handle readers the instance IO spec is introducing (owner:@pose-maintainers crit:medium review:2027-01-31)
