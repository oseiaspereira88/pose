---
slug: pose-delivery-graph-asks-git-once
status: in-progress
created_at: 2026-12-16
completed_at:
supersedes:
depends_on:
remediates:
priority: 20
components: pose-mcp
task_type: refactor
surface: minimal
---

# Spec: O grafo de entrega pergunta ao git uma vez pelo baseline

## 1. Intent

### Goal

O grafo de entrega deixa de rodar um `git merge-base --is-ancestor` por commit de cada change set para saber se ele vem antes do baseline de histórico.

### Business value

No pose-dist, o `pose index` rodava 29.747 processos git, 19.096 deles um `merge-base` por commit contra o mesmo baseline; o mesmo grafo é montado pelo `check` (fase de contratos de entrega, 184 s, quase todo em espera de git).

### Constraints

O grafo gerado é o mesmo. O baseline é um commit fixo: seus ancestrais não mudam, e uma listagem só responde a todos os commits. Um baseline que não é um id completo, uma listagem que falha ou que não traz o próprio baseline, e um commit que não é nomeado pelo id completo, seguem com a pergunta por commit.

### Non-goals

O `git log -1` por arquivo da aceitação federada (passa pela camada de captura auditada).

## 2. Requirements

- R1: Os ancestrais de um baseline nomeado pelo id completo são listados por `git rev-list` uma vez por processo e respondem a cada commit nomeado pelo id completo; os demais casos perguntam por commit como antes.
- R2: No pose-dist, o `delivery-integrity.json` do `pose index` é o mesmo, e o número de processos git e o tempo caem, medidos.

## 3. Technical Plan

`baselineAncestorsOf` em `artifact_integrity.go`, chamado por `preBaselinePathsOf`.

### Artifacts
- modified: pose-mcp/internal/cli/artifact_integrity.go
- created: pose-mcp/internal/cli/baseline_ancestors_test.go
- created: .pose/starts/pose-delivery-graph-asks-git-once.json

## 6. Validation

### Strategy

Testes unitários com mutantes mortos (listagem repetida, baseline curto listado, listagem sem o baseline aceita, commit curto respondido pela listagem, resposta invertida). R2 medido no checkout publicador: `pose index` 141 s → 90 s, processos git 29.747 → 10.653, `delivery-integrity.json` idêntico ao publicado.

### Requirement trace
- R1 [satisfied] test:TestTheBaselineAncestorsAreListedOnce test:TestACommitNotNamedInFullIsAskedForItself test:TestHistoryBaselineJudgesOnlyLaterChanges
- R2 [satisfied] test:TestHistoryBaselineJudgesOnlyLaterChanges

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.

### Execution log
- 2026-12-16: R1, R2: pose index on pose-dist 141 s to 90 s, git processes 29747 to 10653, same delivery-integrity.json.
