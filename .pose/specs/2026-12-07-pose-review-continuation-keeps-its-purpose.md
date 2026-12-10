---
slug: pose-review-continuation-keeps-its-purpose
status: done
created_at: 2026-12-07
completed_at: 2026-12-10
supersedes:
depends_on:
remediates:
priority: 1
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:review-continuation-purpose
---

# Spec: Uma revisão retomada continua sendo revisão

## 1. Intent

### Goal

Um run de revisão retomado (`pose delegate resume`) ou passado a outro agente (`pose delegate handoff`) recebe o mesmo propósito, rótulo e líder do run original, e o revisor recebe a verificação de rascunho do motor (`POSE_REVIEW_CLI`) como na primeira execução.

### Business value

Na revisão em lote do pose-dist, runs retomados depois do limite de uso terminaram sem o bloco `pose-draft`: o revisor respondeu "Review blocked. `POSE_REVIEW_CLI` is unset in the review shell", porque o plano de continuação não carregava o propósito do run e o motor só entrega a CLI a um plano de revisão. O trabalho retomado era descartado e a conclusão recusada.

### Constraints

Nada muda para um run que não é de revisão.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O plano de retomada e o de handoff herdam do run anterior o propósito (revisão para um run de revisão gravado antes de os runs nomearem o propósito), o rótulo e o líder; um run de revisão continuado recebe `POSE_REVIEW_CLI`.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-07-pose-review-continuation-keeps-its-purpose.md
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/delegation_handoff.go
- modified: pose-mcp/internal/cli/delegate_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- created: pose-mcp/internal/pose/review_continuation_purpose_test.go
- created: pose-mcp/internal/pose/review_draft_check_env_test.go

### Delivery targets
- capability:review-continuation-purpose module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/review_run_continuity.go

## 4. Tasks

- [x] Propósito, rótulo e líder herdados (R1)

## 5. Decisions
- D1: O propósito vem do run, não do comando: retomar ou passar adiante não muda o que o run é.

## 6. Validation

### Strategy
Teste com um agente que atinge o limite e é retomado: o run retomado registra o propósito de revisão e recebe a CLI do motor; sem a correção, recebe a variável vazia.

### Requirement trace
- R1 [satisfied] test:TestAResumedReviewKeepsTheReviewCLI test:TestAContinuationRecordsAPurpose

## 7. Final Report

### Delivered scope
A continuação herda o propósito e a CLI de revisão.

### Execution log
- 2026-12-07: causa medida no clone da rodada 11 (o transcript do run retomado `rrn-4c8e596c62109e59` termina com "Review blocked. `POSE_REVIEW_CLI` is unset"); corrigido, com teste que reprova sem a correção.
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: corrigido legacy-purpose-lost-at-publication (a continuação de um run legado, que não registrou propósito, grava o propósito normalizado do plano em vez de vazio, então o run e o --json dizem review); o resto espera, com o motivo abaixo.
- 2026-12-08 — medium DraftCheckerSetupLoss da rodada 15 corrigido: um verificador de rascunho que não pode ser preparado (contexto ou executável) encerra o run como failed antes de o revisor começar, em vez de lançá-lo sem o verificador que o brief manda usar. O teste cobre o helper reviewDraftCheckEnv, que é novo; o caminho anterior era inline e não tem como ser reexecutado contra ele.

### Follow-ups
- [open] The R1 regression exercises a legacy resume and a handoff end to end, checks the read error, label and lead, and proves the supplied CLI checks a draft with the dispatched context (batch round 14, continuation-test-covers-only-named-resume): waits because a legacy run record cannot be fabricated in a test (its run id is derived from its content), so it needs a recorded legacy fixture. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Keep the empty purpose of a legacy smoke or adjudication predecessor in its handoff instead of the inferred one (batch round 20, N3LegacyOtherPurpose): waits because it affects only runs recorded before the purpose field, and no smoke or adjudication run of that age is still open (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Keep the original session resumable when the checker preparation fails after the continuation claim (batch round 20, N3SetupRetry): waits because the failure is reported before any adapter starts and the scope can be reviewed again; preserving the retry needs the claim moved after setup, a change to the continuation protocol (owner:@pose-maintainers crit:medium review:2027-01-31)
