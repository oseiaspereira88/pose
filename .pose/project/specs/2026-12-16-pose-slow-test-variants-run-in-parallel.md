---
slug: pose-slow-test-variants-run-in-parallel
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

# Spec: As variantes do teste mais lento rodam em paralelo

## 1. Intent

### Goal

`TestMilestoneSubjectRemovalHoldsForEveryMember`, o teste mais lento de `internal/pose` (36 s), roda suas 38 variantes como subtestes paralelos.

### Business value

O pacote `internal/pose` roda em série e define o piso da suíte (~500 s); este teste era 7% dele. Cada variante monta o próprio repositório, e nada é partilhado entre elas.

### Constraints

O teste prova o mesmo: as mesmas 38 variantes, com a mesma asserção. Subtestes paralelos rodam só entre si, nunca ao lado de outro teste do pacote, que ainda troca estado global.

### Non-goals

Paralelizar o pacote inteiro (fica com `pose-cli-tests-run-in-parallel` e uma spec irmã para `internal/pose`).

## 2. Requirements

- R1: As 38 variantes rodam como subtestes com `t.Parallel()`, cada uma com nome próprio, sem corrida no `-race`; o teste cai de 36 s para menos de 10 s, medido.

## 3. Technical Plan

O corpo do laço vira `milestoneSubjectRemovalVariant`, chamado por um subteste paralelo por variante.

### Artifacts
- modified: pose-mcp/internal/pose/review_subject_later_removal_test.go
- created: .pose/starts/pose-slow-test-variants-run-in-parallel.json

## 6. Validation

### Strategy

O teste passa com as 38 variantes contadas no `-v`, passa no `-race`, e o tempo é medido antes (35,8 s) e depois (4,8 s).

### Requirement trace
- R1 [satisfied] test:TestMilestoneSubjectRemovalHoldsForEveryMember

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.

### Execution log

- 2026-12-28. R1 em Linux, quatro CPUs. A preparação anterior repetida por variante levou 21,410 s. Agora o histórico comum é criado uma vez e os dois repositórios completos são copiados para cada subteste antes das mutações. Sem compartilhar árvore, índice, objetos, resolvedor ou Store. Mesmas 38 variantes e asserções, 38 aprovadas também com -race. Três execuções isoladas com -count=1 no pacote com filtro exato deram 8.215s 8.162s 8.549s (mediana 8.215s). A medição inclui a preparação.
- 2026-12-16: R1: each variant builds its own repository; parallel subtests run only among themselves; -race clean.
