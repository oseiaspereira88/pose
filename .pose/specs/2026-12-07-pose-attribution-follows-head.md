---
slug: pose-attribution-follows-head
status: draft
created_at: 2026-12-07
completed_at:
supersedes:
depends_on:
remediates:
priority: 3
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:attribution-follows-head
---

# Spec: A atribuição por trailer segue o histórico do HEAD (aguarda decisão do mantenedor)

## 1. Intent

### Goal

Um change set de trailers conta só commits alcançáveis do HEAD, para um ref esquecido (backup, branch abandonado) não mudar a identidade de um change set nem deixar evidência de entrega velha.

### Business value

Em 2026-12-07 um branch de backup manteve alcançáveis commits com o trailer errado e um `pose close` recusou a evidência de entrega por isso; a memória do projeto registra o mesmo efeito antes.

### Constraints

Aguarda a decisão do mantenedor: muda como branches de feature são atribuídos (um commit num branch ainda não integrado deixa de contar para o change set do HEAD).

### Non-goals

Mudar a atribuição de um intervalo explícito.

## 2. Requirements

- R1: Os commits de trailer de um change set são os alcançáveis do HEAD; os de outros refs aparecem num relatório informativo, sem entrar na identidade.
- R2: Uma mudança de identidade causada pela troca é medida no pose-dist antes de valer, como a da renderização `show/3`.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-07-pose-attribution-follows-head.md

### Delivery targets
- capability:attribution-follows-head module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/artifact_integrity.go

## 4. Tasks

- [ ] Decisão do mantenedor
- [ ] Atribuição pelo HEAD (R1)
- [ ] Medição (R2)

## 5. Decisions
- D1: Segue a ADR `engine-runs-the-review-batch`.

## 6. Validation

Estratégia, a ser completada com o rastreio dos requisitos no start: Repositório com um branch de backup que carrega um commit de trailer: a identidade do change set não muda; o commit aparece no relatório.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
