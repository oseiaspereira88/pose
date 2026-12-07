---
slug: pose-review-batch-runs-and-closes
status: draft
created_at: 2026-12-07
completed_at:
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
- R2: Despacha os grupos propostos um por vez (a política pode permitir mais); um grupo para no primeiro limite de uso, e o run do lote para com ele, dizendo a liberação gravada.
- R3: Registra a conclusão de cada run completo (`pose review conclude --apply`) e mostra os follow-ups com a orientação de julgá-los pelo mérito.
- R4: Fecha cada escopo aprovado logo depois da conclusão, no HEAD do lote, antes de qualquer validação nova.
- R6: `pose review batch run --now` retoma os runs interrompidos sem esperar a liberação gravada (spec `pose-delegate-resume-overrides-a-stale-reset`).
- R5: `pose review batch status` mostra, por escopo: revisado, aprovado, fechado, interrompido (com a liberação) ou a revisar, e o próximo comando.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-07-pose-review-batch-runs-and-closes.md

### Delivery targets
- capability:review-batch-run module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_closeout.go

## 4. Tasks

- [ ] Retomada antes do despacho (R1)
- [ ] Grupos um por vez e parada no limite (R2)
- [ ] Conclusão e fechamento imediato (R3, R4)
- [ ] Status (R5)

## 5. Decisions
- D1: Segue a ADR `engine-runs-the-review-batch`.

## 6. Validation

Estratégia, a ser completada com o rastreio dos requisitos no start: Agentes falsos: um aprova, um pede mudanças, um atinge o limite; o run conclui os dois primeiros, fecha o aprovado, para no limite; o run seguinte retoma o interrompido antes de qualquer grupo. Medição num lote do pose-dist.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
