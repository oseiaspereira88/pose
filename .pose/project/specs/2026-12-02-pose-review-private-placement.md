---
slug: pose-review-private-placement
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-layout-decision
remediates:
priority: 27
components: pose-mcp
task_type: adr
---

# Spec: Destino e sigilo de review-private no layout novo

## 1. Intent

### Goal

Uma decisão registrada fixa onde `review-private` fica no layout novo e com que regra de acesso e versionamento.

### Business value

São 209 arquivos de dados privados de revisão que o briefing de layout deixou como decisão aberta; movê-los para `evidence/` sem regra de sigilo exporia conteúdo. Proposta do briefing `knowledge:pose-instance-layout-and-migration` (consolidado em 2026-12-02).

### Constraints

Decisão antes de mover; nenhum dado privado vai para um caminho versionado sem a regra.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A ADR compara manter em `evidence/` com regra de acesso e mover para uma família fora do Git.
- R2: A regra escolhida é verificada por um teste (nada privado num caminho versionado quando a regra diz fora).
- R3: O mapa de migração usa a decisão.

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
