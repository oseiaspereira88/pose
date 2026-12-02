---
slug: pose-specs-and-roadmaps-package
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-engine-core-package-and-import-rule
remediates:
priority: 32
components: pose-mcp
task_type: refactor
---

# Spec: Pacote de specs e roadmaps

## 1. Intent

### Goal

Catálogo, parse, ciclo de vida, trace e follow-ups de specs e roadmaps formam um pacote próprio.

### Business value

É a capacidade mais consultada por todas as outras e hoje é parte do `Store`. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Parse, catálogo, ciclo de vida, trace e follow-ups moram no pacote.
- R2: As outras capacidades consultam specs por esse pacote.
- R3: O teste de imports cobre o pacote.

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
