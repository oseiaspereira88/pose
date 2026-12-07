---
slug: pose-delegate-resume-overrides-a-stale-reset
status: draft
created_at: 2026-12-07
completed_at:
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:resume-stale-reset
---

# Spec: Uma retomada pode ignorar uma liberação gravada que deixou de valer

## 1. Intent

### Goal

Quando o agente volta a estar disponível antes da liberação gravada — outra conta, limite renovado —, a pessoa pode retomar já, e o motor diz quando uma liberação gravada pode estar velha.

### Business value

Em 2026-12-07 um lote ficou horas esperando a liberação gravada pela conta anterior do Codex, embora a nova conta já estivesse disponível.

### Constraints

Sem pedido explícito, a liberação gravada continua respeitada.

### Non-goals

Descobrir sozinho a conta em uso pelo agente.

## 2. Requirements

- R1: `pose delegate resume <run> --now` retoma antes da liberação gravada, e o registro do run diz que ela foi ignorada a pedido.
- R2: `pose delegate ls` e `next_actions` oferecem `--now` ao lado de esperar, quando a liberação está no futuro.
- R3: `pose review batch run --now` aplica o mesmo a todos os runs interrompidos do lote.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-07-pose-delegate-resume-overrides-a-stale-reset.md

### Delivery targets
- capability:resume-stale-reset module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/delegate.go

## 4. Tasks

- [ ] `--now` (R1)
- [ ] Oferta em ls e next_actions (R2)
- [ ] No run do lote (R3)

## 5. Decisions
- D1: Segue a ADR `engine-runs-the-review-batch`.

## 6. Validation

Estratégia, a ser completada com o rastreio dos requisitos no start: Run interrompido com liberação no futuro: sem `--now` a retomada respeita a espera; com `--now` retoma e grava que a liberação foi ignorada.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
