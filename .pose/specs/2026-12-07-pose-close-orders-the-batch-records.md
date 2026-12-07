---
slug: pose-close-orders-the-batch-records
status: in-progress
created_at: 2026-12-07
completed_at:
supersedes:
depends_on:
remediates:
priority: 1
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:close-orders-batch-records
---

# Spec: O fechamento ordena os registros do lote

## 1. Intent

### Goal

`pose close` commita, quando pedido, os registros que a revisão acabou de gravar sob o trailer do lote e o fechamento sob o da spec, na ordem certa, para nenhum commit sob o trailer da spec mudar o change set dela antes da transição.

### Business value

Um fechamento recusado por registros não commitados, seguido de um commit desses registros sob o trailer da spec, deixou a evidência de entrega presa a outro digest de proveniência (rodada 12 do pose-dist).

### Constraints

O que a spec declara e o que a transição grava continuam conferidos como hoje.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `pose close --apply` com registros do ledger de revisão não commitados (runs, tentativas, provas, conclusões, continuações, atestações, bundles, suplementos) recusa como hoje, mas diz que são registros de revisão e nomeia o comando que os commita sob o trailer do lote; uma aprovação só vale para o fechamento depois de commitada.
- R2: Com `--commit-records <slug>`, o fechamento commita antes esses registros sob `POSE-Spec: <slug>`, e só eles; qualquer outra mudança no worktree continua recusando.
- R3: Com `--commit`, depois de uma transição concluída, o fechamento commita o que gerou (spec, índices, resultados, bundle, atestação) sob o trailer da spec; sem transição, não commita nada e nomeia os caminhos que deixou.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-07-pose-close-orders-the-batch-records.md
- created: pose-mcp/internal/cli/close_commit.go
- created: pose-mcp/internal/cli/close_commit_test.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: docs-site/docs/cli.md

### Delivery targets
- capability:close-orders-batch-records module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/closeout_plan.go

## 4. Tasks

- [x] Recusa que nomeia os registros (R1)
- [x] `--commit-records` (R2)
- [x] `--commit` (R3)

## 5. Decisions
- D1: O motor passa a commitar só quando pedido; uma aprovação não commitada não fecha nada (ADR `engine-runs-the-review-batch`, decisão 3).

## 6. Validation

### Strategy
Repositório temporário: a recusa nomeia os registros e o comando; `--commit-records` commita só eles e recusa com outra mudança; `--commit` commita o fechamento sob o trailer da spec só depois da transição, e a evidência de entrega continua atual.

### Requirement trace
- R1 [satisfied] test:TestCloseCommitsTheReviewRecordsThenTheCloseout
- R2 [satisfied] test:TestCloseCommitsTheReviewRecordsThenTheCloseout
- R3 [satisfied] test:TestCloseCommitsTheReviewRecordsThenTheCloseout test:TestCloseCommitsNothingWithoutATransition

## 7. Final Report

### Delivered scope
A recusa que nomeia os registros de revisão, `--commit-records` e `--commit`.

### Execution log
- 2026-12-07: implementado; os registros da revisão que bloqueiam são os da lista do próprio plano (as saídas do fechamento, como índices, ficam para ele regenerar).
