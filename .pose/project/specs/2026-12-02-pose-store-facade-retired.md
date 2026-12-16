---
slug: pose-store-facade-retired
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-review-package-selection-decision-audit, pose-delegation-package, pose-specs-and-roadmaps-package, pose-release-package, pose-federation-package
remediates:
priority: 37
components: pose-mcp
task_type: refactor
---

# Spec: Aposentadoria do Store como agregado

## 1. Intent

### Goal

`Store` deixa de concentrar métodos de capacidades: cada capacidade expõe seus casos de uso, e `Store` fica só com raiz e arquivos, ou é removido.

### Business value

`Store` tem 664 métodos e é o ponto de acoplamento do motor. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `Store` não tem métodos de capacidade.
- R2: Nenhum pacote de capacidade recebe `Store` inteiro quando só precisa de raiz e arquivos.
- R3: A contagem de métodos é registrada antes e depois.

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
