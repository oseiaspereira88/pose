---
slug: pose-review-batch-seals-only-closable-specs
status: done
created_at: 2026-12-11
completed_at: 2026-12-12
supersedes:
depends_on: pose-review-batch-prepares-in-a-worktree
remediates:
priority: 2
components: pose-mcp
task_type: feature
delivers: capability:review-batch-closable-seal
---

# Spec: O lote só sela para revisão uma spec que poderia fechar

## 1. Intent

### Goal

`pose review batch prepare` não sela uma spec cujo rastreio de requisitos está incompleto. A spec fica `failed`, com o motivo e o que declarar.

### Business value

Na rodada 25, duas specs foram aprovadas sem `### Requirement trace`, e o close delas parou nesse gate. Uma revisão que termina numa aprovação que não pode fechar é cota gasta à toa. O gate do close passa a valer antes da revisão, não depois dela.

### Constraints

O gate é o mesmo do close (`RequirementTraceCloseoutBlockers`): a preparação não inventa outra regra. As demais specs do lote são preparadas normalmente.

### Non-goals

Recusar o selo fora do lote (`pose review bundle --seal`), que serve também a revisões de rascunho.

## 2. Requirements

- R1: A preparação do lote não sela uma spec em andamento cujo rastreio o gate do close reprova; a spec fica `failed`, sem bundle, com o motivo do gate e a instrução de declarar o rastreio e preparar de novo.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-11-pose-review-batch-seals-only-closable-specs.md
- modified: pose-mcp/internal/cli/review_batch.go
- created: pose-mcp/internal/cli/review_batch_trace_gate_test.go
- modified: docs-site/docs/cli.md

### Delivery targets
- capability:review-batch-closable-seal module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_closeout.go

## 4. Tasks

- [x] Gate do rastreio antes do selo (R1)

## 5. Decisions
- D1: O gate roda na preparação do lote, onde a revisão é paga, e não no selo em geral.

## 6. Validation

### Strategy
Fixture de lote em que a spec beta perde o rastreio: a preparação não a sela e diz o motivo. A mutação que desliga o gate reprova o teste.

### Requirement trace
- R1 [satisfied] test:TestABatchDoesNotSealASpecWithoutItsTrace

## 7. Final Report

### Delivered scope
2026-12-11: o lote deixa de selar spec com rastreio incompleto e a marca `failed` com o motivo do gate do close. Medido na hora: três specs em andamento do pose-dist estavam sem rastreio (inventory-reads-share-one-allowance, instance-io-is-bound-to-the-checked-object e index-batched-reads-keep-the-individual-allowance).

### Execution log
- 2026-12-11: spec aberta a pedido do usuário, depois de duas aprovações da rodada 25 pararem no close por falta de rastreio.
- 2026-12-11 (rodada 27, N1/N2): o motivo do escopo não selado copiava os bloqueios do gate de trace sem escapar nem limitar; agora cada um é escapado e cortado em 200 bytes, no máximo dez, com 'and N more'. O teste do R1 passa a afirmar o bloqueio concreto, o reparo ('prepare again'), a ausência do escopo nos grupos e a selagem do companheiro elegível. TestTraceBlockersAreBounded; a mutação reprova.
- 2026-12-12: Round 28 TraceUTF8: the blocker cut keeps whole runes. TraceCatalogue: prepare reads the spec catalogue once with SpecLookup. TraceReprepare: the repair is to commit, finish this batch and let the next one seal it. TraceDocs: the CLI reference names the trace refusal, the failed state and the repair.
