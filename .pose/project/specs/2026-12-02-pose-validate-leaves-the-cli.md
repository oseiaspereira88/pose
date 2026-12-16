---
slug: pose-validate-leaves-the-cli
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-engine-core-package-and-import-rule
remediates:
priority: 35
components: pose-mcp
task_type: refactor
---

# Spec: A validação sai da CLI

## 1. Intent

### Goal

Matriz, seleção (carry), execução e resultados de validação formam um pacote de capacidade fora de `internal/cli`.

### Business value

`internal/cli/validate*.go` concentra a execução da matriz; o MCP e o runtime não a alcançam por caso de uso tipado. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A execução e a seleção da matriz moram no pacote.
- R2: A CLI só interpreta flags e imprime.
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
