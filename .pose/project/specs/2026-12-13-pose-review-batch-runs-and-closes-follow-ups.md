---
slug: pose-review-batch-runs-and-closes-follow-ups
status: in-progress
created_at: 2026-12-13
completed_at:
supersedes:
depends_on: pose-review-batch-runs-and-closes
remediates:
priority: 3
components: pose-mcp
task_type: fix
surface: minimal
delivers: capability:pose-review-batch-runs-and-closes-follow-ups
---

# Spec: O run do lote não declara um grupo pronto que não fechou

## 1. Intent

### Goal

Corrigir os follow-ups que a rodada 32 deixou na aprovação de `pose-review-batch-runs-and-closes`, sem reabrir a spec aprovada.

### Business value

A rodada 32 aprovou `pose-review-batch-runs-and-closes` com 6 follow-ups (N111, N112, N113, N114, N115 e N116). Julgados pelo mérito, todos valem a correção em o run e o fechamento do lote: são defeitos de correção, de diagnóstico ou de cobertura. Ficam numa spec própria para que a aprovação já revisada não volte à revisão.

### Constraints

Cada correção tem um teste que reprova sem ela.

### Non-goals

Mudar os requisitos já aprovados de `pose-review-batch-runs-and-closes`.

## 2. Requirements

- R1: Uma conclusão recusada não deixa o grupo como concluído, e o status não recomenda o finish por cima de linhas que falharam (N111).
- R2: Num grupo serial de duas aprovações independentes, o commit da primeira não deixa os registros da segunda bloqueando o fechamento (N112).
- R3: Um relatório de grupo cortado em 16 MiB não é lido como zero membros, e não libera outro dispatch (N113).
- R4: O status não recomenda run para aprovações que esperam dependências que pedem mudanças (N114).
- R5: O id do stash de recuperação de um segundo fechamento que falhou é guardado fora do motivo, e a retentativa automática não o sobrescreve (N115).
- R6: A recuperação aplica o stash que ela própria criou, por id, e não o `stash@{0}` de outro worktree (N116).

## 3. Technical Plan

As mudanças ficam no código citado por cada follow-up, com os testes ao lado.

### Artifacts

- created: .pose/execution/starts/pose-review-batch-runs-and-closes-follow-ups.json
- modified: .pose/knowledge/state/components/pose-mcp.json
- modified: .pose/project/assessments/README.md
- modified: .pose/project/assessments/consolidated.md
- modified: .pose/project/assessments/pose-mcp.md
- modified: pose-mcp/internal/cli/review_batch.go
- created: pose-mcp/internal/cli/review_batch_recovery_test.go
- modified: pose-mcp/internal/cli/review_batch_stash_note_round30_test.go
- modified: pose-mcp/internal/cli/review_batch_stash_note_test.go

### Delivery targets
- capability:pose-review-batch-runs-and-closes-follow-ups module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] R1
- [x] R2
- [x] R3
- [x] R4
- [x] R5
- [x] R6

## 6. Validation

### Strategy
Um teste por requisito de código, cada um reprovado por uma mutação que desfaz a correção.

### Requirement trace

- R1 [satisfied] test:TestARefusedConclusionIsCommitted
- R2 [satisfied] test:TestSerialGroupCommitsBeforeFirstClose
- R3 [satisfied] test:TestTruncatedGroupUsesItsLedger
- R4 [satisfied] test:TestLegacyBatchDependencyStatus test:TestHeldApprovalNamesDependencyFix
- R5 [satisfied] test:TestCloseRecoverySurvivesRetry
- R6 [satisfied] test:TestCloseRecoveryUsesOwnStash

## 7. Final Report

### Delivered scope

R1–R4 compartilham a implementação de 789be7643. A orientação também reconhece nomes com status legado. A recuperação identifica cada stash no reflog compartilhado, preserva os IDs no registro e aplica pelo ID próprio após falha.

### Residual risks

A restauração automática exige HEAD inalterado e worktree limpo. Os stashes são mantidos para inspeção manual. Testes com Git local, sem alterar o lote real.

### Execution log

- 2026-12-13: aberta a partir dos follow-ups N111, N112, N113, N114, N115 e N116 da rodada 32, julgados pelo mérito como correções que valem a pena.
- Rodada local 06. R1–R4 compartilham a implementação de 789be7643. A orientação também reconhece nomes com status legado. A recuperação identifica cada stash no reflog compartilhado, preserva os IDs no registro e aplica pelo ID próprio após falha.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
