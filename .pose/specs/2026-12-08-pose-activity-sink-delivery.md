---
slug: pose-activity-sink-delivery
status: in-progress
created_at: 2026-12-08
completed_at:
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

A credencial do sink nunca fica no repositório: a configuração nomeia uma variável de ambiente `POSE_ACTIVITY_TOKEN_*`. A entrega só usa HTTPS, salvo `localhost`. O motor não espera o sink: a entrega roda depois da operação, limitada no tempo, e o que falha fica para a próxima.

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
- modified: pose-mcp/internal/cli/activity.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/usage.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md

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

## 6. Validation

### Strategy
Sink de teste em `httptest` recebe os eventos de uma operação; um sink fora do ar não muda o código de saída nem passa do prazo, e recebe os eventos no `flush` seguinte sem duplicar o que já confirmou; o token nunca aparece em saída, erro ou `status`.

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
- 2026-12-08: iniciada no modo de gates adiados com a dependência `pose-activity-events-journal` in-progress (R6 de `pose-settings-and-deferred-gates-mode`); implementação trazida do branch `wip/activity-sink-delivery`. O `token_helper` sai do R1 (D3) e vira follow-up.

### Follow-ups
- [open] Credential helper for activity sinks (`token_helper`), with an executable trust model, a bounded environment and a deadline (D3). (owner:@pose-maintainers crit:low review:2027-01-31)
