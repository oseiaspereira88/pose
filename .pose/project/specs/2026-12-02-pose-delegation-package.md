---
slug: pose-delegation-package
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-review-package-selection-decision-audit
remediates:
priority: 31
components: pose-mcp
task_type: refactor
---

# Spec: Pacote de delegação

## 1. Intent

### Goal

Execução delegada, runs, provas, roteamento e continuidade formam um pacote próprio que depende de revisão, e não o contrário.

### Business value

Delegação soma ~5 mil linhas espalhadas entre `delegation*`, `delegated*`, `review_dispatch` e `review_run_*`. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist. Isso inclui os briefs: cada versão de `review-brief/1` a `review-brief/18` (spec pose-review-brief-18-names-the-refusal-cause) renderiza os mesmos bytes, conferidos pelos goldens.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O pacote de delegação concentra dispatch, runs, provas, roteamento e continuidade.
- R2: Revisão não importa delegação.
- R3: A CLI e o MCP usam os casos de uso tipados do pacote.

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
