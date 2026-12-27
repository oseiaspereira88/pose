---
slug: pose-review-round-reuses-index-and-matrix
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-closeout-verdict-reused-by-input-digest
remediates:
priority: 46
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:pose-review-round-reuses-index-and-matrix
---

# Spec: Rodadas de revisão reaproveitam índice e matriz selados

## 1. Intent

### Goal

Uma nova rodada de revisão reaproveita o índice e os resultados da matriz já selados quando só a spec (texto) mudou desde a rodada anterior.

### Business value

Cada rodada reindexava até quatro vezes e rodava a matriz inteira, cerca de uma hora. Recomendação de desempenho de 2026-12-02, medida no pose-dist com `pose check --timings`, perfil de CPU e um `git` de fachada.

### Constraints

Uma mudança de código ou de insumo da matriz invalida o reaproveitamento.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O plano da rodada diz o que pode ser reaproveitado e por quê.
- R2: Mudança só de texto de spec reaproveita os resultados da matriz selados.
- R3: Mudança de código reexecuta as checks afetadas.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-review-round-reuses-index-and-matrix.json
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/validate_carry.go
- modified: pose-mcp/internal/cli/validate_carry_test.go

### Delivery targets

- capability:pose-review-round-reuses-index-and-matrix module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Implementar e testar localmente
- [ ] Revisão independente e fechamento

## 6. Validation

### Strategy

Testes Go localizados e comparação de comportamento em repositório Git.

### Requirement trace

- R1 [satisfied] test:TestReviewRoundSpecBodyCarry
- R2 [satisfied] test:TestReviewRoundSpecBodyCarry test:TestAKeptValidationSeedsTheCarryOfADescendant
- R3 [satisfied] test:TestCarryRunsOnlyTheChangedModule test:TestCarryFallsBackToAFullRun

## 7. Final Report

### Delivered scope

A rodada informa a base, o plano de reaproveitamento e a seleção da matriz. Alterar apenas o corpo da spec preservou ambos os módulos. Uma edição em a reexecutou apenas a. Mudança de cabeçalho executou ambos.

### Residual risks

A rodada mantém a regeneração única do índice após gravar evidência. A matriz depende de uma base comparável e preserva dependências declaradas.

### Execution log

Implementação e testes locais, sem fechamento.
- Rodada local 07. A rodada informa a base, o plano de reaproveitamento e a seleção da matriz. Alterar apenas o corpo da spec preservou ambos os módulos. Uma edição em a reexecutou apenas a. Mudança de cabeçalho executou ambos.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
