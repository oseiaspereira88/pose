---
slug: pose-index-remaining-git-reads
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-index-batches-trailer-commit-reads
remediates:
priority: 45
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:pose-index-remaining-git-reads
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

### Artifacts

- created: .pose/execution/starts/pose-index-remaining-git-reads.json
- modified: pose-mcp/internal/cli/artifact_integrity.go
- created: pose-mcp/internal/cli/index_revision_batch.go
- created: pose-mcp/internal/cli/index_revision_batch_test.go

### Delivery targets

- capability:pose-index-remaining-git-reads module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Implementar e testar localmente
- [ ] Revisão independente e fechamento

## 6. Validation

### Strategy

Testes Go localizados e comparação de comportamento em repositório Git.

### Requirement trace

- R1 [satisfied] test:TestIndexRevisionBatchEqualsIndividual
- R2 [satisfied] test:TestIndexRevisionBatchEqualsIndividual
- R3 [satisfied] test:TestIndexRevisionBatchEqualsIndividual

## 7. Final Report

### Delivered scope

Revisões imutáveis resolvidas em lote e uma árvore de HEAD por coleta. Em 12 conjuntos de teste, 37 chamadas em 58,95 ms passaram a 2 em 4,28 ms, com revisões e digests idênticos.

### Residual risks

Medição localizada. Leituras acima do limite ou com pais ausentes recorrem ao resolvedor individual. A comparação integral de pose index no POSE foi interrompida na queda do Cloud.

### Execution log

Implementação e testes locais, sem fechamento.
- Rodada local 07. Revisões imutáveis resolvidas em lote e uma árvore de HEAD por coleta. Em 12 conjuntos de teste, 37 chamadas em 58,95 ms passaram a 2 em 4,28 ms, com revisões e digests idênticos.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
