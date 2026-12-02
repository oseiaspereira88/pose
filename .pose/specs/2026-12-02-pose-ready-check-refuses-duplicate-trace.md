---
slug: pose-ready-check-refuses-duplicate-trace
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on:
remediates:
priority: 9
components: pose-mcp
task_type: feature
---

# Spec: O ready-check recusa trace duplicado

## 1. Intent

### Goal

O `lint-spec --ready-check` recusa uma spec cujo rastreio de requisitos tem mais de uma linha para o mesmo requisito, como o `pose close` já recusa.

### Business value

Hoje o trace duplicado passa no ready-check e só falha no `pose close`, depois de uma rodada inteira de revisão (lacuna anotada em 2026-12-01).

### Constraints

Rascunho escrito em 2026-12-02 a partir de `pose-review-validate-answered-by-sealed-results`, na sequência do modo de gates adiados; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O ready-check recusa duas linhas de trace para o mesmo requisito, com a mesma mensagem do close.
- R2: Um teste prova que ready-check e close concordam para o mesmo documento.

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
