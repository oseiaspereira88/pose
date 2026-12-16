---
slug: pose-gates-run-in-process
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on:
remediates:
priority: 6
components: pose-mcp
task_type: feature
---

# Spec: Os gates rodam no processo em vez de abrir subprocessos

## 1. Intent

### Goal

Os gates que as operações chamam por subprocesso (`check`, `skills-check`, `lint-spec`) rodam no mesmo processo quando isso é seguro, com caminho de cancelamento.

### Business value

Cada spawn recarrega o motor e relê o projeto; o follow-up de `pose-common-domain-and-cli-mcp-handoff` pede medir o número de spawns e a latência por operação e decidir.

### Constraints

Rascunho escrito em 2026-12-02 a partir de `pose-common-domain-and-cli-mcp-handoff`, na sequência do modo de gates adiados; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A medição registra os spawns e a latência por operação no corpus real.
- R2: Onde a medição justifica, o gate roda no processo, com cancelamento por contexto e a mesma saída e código de saída.
- R3: A decisão (rodar no processo ou manter o spawn) fica registrada por gate.

## 3. Technical Plan

Os artefatos e os alvos de entrega são fixados antes do start.

## 4. Tasks

- [ ] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

A estratégia e o rastreio dos requisitos são escritos antes do start.

---

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
