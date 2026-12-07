---
slug: pose-review-convergence-is-policy
status: draft
created_at: 2026-12-07
completed_at:
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:review-convergence-policy
---

# Spec: A regra de convergência da revisão é política, e chega ao revisor pelo brief

## 1. Intent

### Goal

A política de revisão define o que bloqueia e quando uma rodada é de confirmação; o brief leva as duas regras ao revisor, e a verificação do rascunho aponta um achado baixo marcado como bloqueio.

### Business value

A regra de convergência e a rodada de confirmação chegavam ao revisor por uma nota escrita à mão pelo agente líder; o revisor seguia marcando baixos e itens adiados como bloqueio, e as rodadas não convergiam.

### Constraints

O revisor continua decidindo a severidade e a disposição; o motor só aplica e mostra a regra.

### Non-goals

Reclassificar achados no lugar do revisor.

## 2. Requirements

- R1: A política de revisão aceita `convergence.blocks` (padrão: alto, ou médio que quebra um requisito declarado ou um contrato público) e `convergence.confirmation_after_round` (a partir de qual rodada só bloqueia alto ou regressão das correções mais recentes).
- R2: O brief de cada run nomeia a regra em vigor e, numa rodada de confirmação, pede o estado de cada bloqueio da rodada anterior.
- R3: `pose review draft-check` aponta um achado baixo disposto como bloqueio e, numa rodada de confirmação, um bloqueio médio que não se declara regressão nem cita um requisito.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-07-pose-review-convergence-is-policy.md

### Delivery targets
- capability:review-convergence-policy module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/review_brief.go

## 4. Tasks

- [ ] Política (R1)
- [ ] Brief (R2)
- [ ] Draft-check (R3)

## 5. Decisions
- D1: A versão do brief muda; os registros antigos continuam verificados pela versão que gravaram (memória do projeto sobre conteúdo assinado re-renderizado).

## 6. Validation

Estratégia, a ser completada com o rastreio dos requisitos no start: Brief renderizado com e sem a política; draft-check com um baixo bloqueando e com um médio sem requisito numa rodada de confirmação.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
