---
slug: pose-review-package-selection-decision-audit
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-engine-core-package-and-import-rule, pose-delivery-and-index-leave-the-cli
remediates:
priority: 30
components: pose-mcp
task_type: refactor
---

# Spec: Pacote de revisão em seleção, decisão e auditoria

## 1. Intent

### Goal

Os 36 arquivos `review_*` viram um pacote de revisão em que a seleção de insumos, a decisão (função pura sobre os insumos) e a auditoria de frescor são etapas separadas.

### Business value

A verificação de fechamento lê, decide e audita no mesmo fluxo, o que impede reaproveitar ou otimizar uma etapa isolada; é o que viabiliza o reaproveitamento do veredito. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A decisão de fechamento é uma função sobre um conjunto de insumos selecionados, testável sem repositório.
- R2: A seleção declara os insumos que usa; o digest do veredito é calculado sobre eles.
- R3: `review_bundle.go` é dividido por responsabilidade (coleta, selagem, atestação, verificação).
- R4: O teste de imports cobre o pacote.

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
