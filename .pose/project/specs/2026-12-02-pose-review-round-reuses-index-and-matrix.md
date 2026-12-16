---
slug: pose-review-round-reuses-index-and-matrix
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-closeout-verdict-reused-by-input-digest
remediates:
priority: 46
components: pose-mcp
task_type: feature
---

# Spec: Rodadas de revisão reaproveitam índice e matriz selados

## 1. Intent

### Goal

Uma nova rodada de revisão reaproveita o índice e os resultados da matriz já selados quando só a spec (texto) mudou desde a rodada anterior.

### Business value

Cada rodada reindexava até quatro vezes e rodava a matriz inteira, cerca de uma hora. Recomendação de desempenho de 2026-12-02, medida no pose-dist com `pose check --timings`, perfil de CPU e um `git` de fachada.

### Constraints

Uma mudança de código ou de insumo da matriz invalida o reaproveitamento.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O plano da rodada diz o que pode ser reaproveitado e por quê.
- R2: Mudança só de texto de spec reaproveita os resultados da matriz selados.
- R3: Mudança de código reexecuta as checks afetadas.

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
