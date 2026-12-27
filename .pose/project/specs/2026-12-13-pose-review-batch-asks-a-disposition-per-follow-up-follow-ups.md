---
slug: pose-review-batch-asks-a-disposition-per-follow-up-follow-ups
status: in-progress
created_at: 2026-12-13
completed_at:
supersedes:
depends_on: pose-review-batch-asks-a-disposition-per-follow-up
remediates:
priority: 3
components: pose-mcp
task_type: fix
surface: minimal
delivers: capability:pose-review-batch-asks-a-disposition-per-follow-up-follow-ups
---

# Spec: A triagem do lote não adota decisão recusada e diz o que falta corrigir

## 1. Intent

### Goal

Corrigir os follow-ups que a rodada 32 deixou na aprovação de `pose-review-batch-asks-a-disposition-per-follow-up`, sem reabrir a spec aprovada.

### Business value

A rodada 32 aprovou `pose-review-batch-asks-a-disposition-per-follow-up` com 6 follow-ups (Recovery14, List14, Read14, Legacy14, Wait14 e Docs14). Julgados pelo mérito, todos valem a correção em a triagem por follow-up: são defeitos de correção, de diagnóstico ou de cobertura. Ficam numa spec própria para que a aprovação já revisada não volte à revisão.

### Constraints

Cada correção tem um teste que reprova sem ela.

### Non-goals

Mudar os requisitos já aprovados de `pose-review-batch-asks-a-disposition-per-follow-up`.

## 2. Requirements

- R1: Um commit de triagem que falha desfaz também a decisão escrita em disco, e a triagem seguinte não a adota (Recovery14).
- R2: Com todas as decisões feitas, uma aprovação que espera dependência em changes-requested mostra antes as correções necessárias (List14).
- R3: Falhas de leitura e de decodificação das decisões são ditas, e não tratadas como decisão ausente (Read14).
- R4: O fixture legado cobre também o status e a orientação do run (Legacy14).
- R5: Uma razão só de classificação é normalizada antes da comparação, e o corpus adversarial cobre espaços repetidos (Wait14).
- R6: `docs-site/docs/cli.md` e o help bilíngue dizem que um `fix` devolve o escopo à revisão (Docs14).

## 3. Technical Plan

As mudanças ficam no código citado por cada follow-up, com os testes ao lado.

### Artifacts

- created: .pose/execution/starts/pose-review-batch-asks-a-disposition-per-follow-up-follow-ups.json
- modified: .pose/knowledge/state/components/pose-mcp.json
- modified: .pose/project/assessments/README.md
- modified: .pose/project/assessments/consolidated.md
- modified: .pose/project/assessments/pose-mcp.md
- modified: docs-site/docs/cli.md
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/review_batch.go
- created: pose-mcp/internal/cli/review_batch_decision_test.go
- modified: pose-mcp/internal/cli/review_batch_finish_round22_test.go
- modified: pose-mcp/internal/cli/review_batch_triage.go
- modified: pose-mcp/internal/cli/review_batch_wait_reason_test.go

### Delivery targets
- capability:pose-review-batch-asks-a-disposition-per-follow-up-follow-ups module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] R1
- [x] R2
- [x] R3
- [x] R4
- [x] R5
- [x] R6

## 6. Validation

### Strategy
Um teste por requisito de código, cada um reprovado por uma mutação que desfaz a correção.

### Requirement trace

- R1 [satisfied] test:TestTriageRetryAfterRejectedCommit test:TestARejectedOrOversizedTriageLeavesNothingBehind
- R2 [satisfied] test:TestDecidedDependencyFixPrecedesRetry
- R3 [satisfied] test:TestCommittedDecisionReadErrors
- R4 [satisfied] test:TestFinishHoldsTheTriageGate test:TestTriageRetryAfterRejectedCommit
- R5 [satisfied] test:TestAWaitReasonNamesARealCause
- R6 [satisfied] test:TestBatchHelpExplainsFix

## 7. Final Report

### Delivered scope

Triagem recusada não é adotada. Falhas de leitura e decodificação são explícitas. O lote legado recompõe os itens pelo run registrado. Testes de orientação, espaços e help bilíngue, com referência CLI atualizada.

### Residual risks

A recuperação exige que a conclusão ainda corresponda ao escopo, ao run e ao inventário do lote. Estados legados incompletos ficam pendentes.

### Execution log

- 2026-12-13: aberta a partir dos follow-ups Recovery14, List14, Read14, Legacy14, Wait14 e Docs14 da rodada 32, julgados pelo mérito como correções que valem a pena.
- Rodada local 06. Triagem recusada não é adotada. Falhas de leitura e decodificação são explícitas. O lote legado recompõe os itens pelo run registrado. Testes de orientação, espaços e help bilíngue, com referência CLI atualizada.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
