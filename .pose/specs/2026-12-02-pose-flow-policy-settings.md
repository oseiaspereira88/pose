---
slug: pose-flow-policy-settings
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-settings-and-deferred-gates-mode
remediates:
priority: 22
components: pose-mcp
task_type: feature
---

# Spec: Política de fluxo como configuração

## 1. Intent

### Goal

Uma configuração `flow.policy` (`sequential`, `batched`, `continuous`) generaliza o modo de gates adiados, com teto por idade no modo em lote e limite de WIP de revisão no contínuo, e o motor diz o que está pronto para revisão e por que um novo start deveria esperar.

### Business value

O modo adiado de 2026-12-02 já é a política em lote, mas só com teto por quantidade. Proposta do briefing `.pose/reports/2026-11-30-pose-delivery-scale-briefing.md` (consolidado em 2026-12-02).

### Constraints

O despacho continua manual; automatizar despacho ou integração fica para depois de qualificados o isolamento de worktrees e a revalidação de evidência após mudança de base. `gates.mode` continua aceito como sinônimo durante a transição.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `flow.policy` é registrada em `pose settings`; `sequential` equivale a `gates.mode full` e `batched` a `deferred`.
- R2: No modo em lote, `flow.batch_max_age_days` faz o `pose check` avisar, sem bloquear starts, quando a spec mais antiga do lote passa da idade; um eventual `flow.enforce: warn|block` fica para depois, com `warn` como padrão (decisão do mantenedor, 2026-12-02).
- R3: No modo contínuo, `flow.review_wip` limita quantas specs esperam revisão, e o `pose check` avisa quando o limite é passado.
- R4: `pose settings` mostra a fila de revisão, a idade da mais antiga e o motivo de espera de um novo start.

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
