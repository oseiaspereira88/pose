---
slug: pose-index-remaining-git-reads
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-index-batches-trailer-commit-reads
remediates:
priority: 45
components: pose-mcp
task_type: feature
---

# Spec: As leituras de Git restantes do pose index

## 1. Intent

### Goal

As 2.922 chamadas `rev-parse --verify` e as 1.818 `ls-tree` que restam no `pose index` do pose-dist são agrupadas ou eliminadas.

### Business value

Depois do agrupamento das leituras por commit, são o maior número de processos do `index`. Recomendação de desempenho de 2026-12-02, medida no pose-dist com `pose check --timings`, perfil de CPU e um `git` de fachada.

### Constraints

Índices idênticos byte a byte.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: As leituras `rev-parse --verify` repetidas da mesma revisão são feitas uma vez por operação ou em lote.
- R2: As `ls-tree` por caminho são agrupadas por árvore.
- R3: A medição mostra chamadas e tempo antes e depois.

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
