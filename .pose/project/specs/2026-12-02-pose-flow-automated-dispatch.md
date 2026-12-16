---
slug: pose-flow-automated-dispatch
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-flow-policy-settings, pose-parallel-spec-execution
remediates:
priority: 40
components: pose-mcp
task_type: feature
---

# Spec: Despacho automático de revisão pela política de fluxo

## 1. Intent

### Goal

Na política em lote ou contínua, o motor despacha a revisão quando o gatilho da política dispara (quantidade, idade ou spec prioritária), em worktrees isolados, com revalidação de evidência após mudança de base.

### Business value

O despacho manual é o próximo gargalo depois do custo dos gates. Proposta do briefing `.pose/reports/2026-11-30-pose-delivery-scale-briefing.md` (consolidado em 2026-12-02).

### Constraints

Só depois de qualificados o isolamento de worktrees e a revalidação de evidência; recuperação sem duplicar tentativas. Uma revisão despachada usa a versão mais recente do brief (`review-brief/18` ou posterior, spec pose-review-brief-18-names-the-refusal-cause); uma mudança de texto que este despacho precise entra numa versão nova, nunca numa já publicada.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O gatilho da política despacha a revisão do lote ou da fila.
- R2: Uma mudança de base invalida a evidência e pede revalidação antes do despacho.
- R3: Uma interrupção retoma sem duplicar tentativas.

## 3. Technical Plan

Os artefatos e os alvos de entrega são fixados antes do start.

## 4. Tasks

- [ ] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

A estratégia e o rastreio dos requisitos são escritos antes do start.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
