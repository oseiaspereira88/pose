---
slug: pose-review-ledger-read-budget-scales
status: done
created_at: 2026-12-07
completed_at: 2026-12-09
supersedes:
depends_on:
remediates:
priority: 1
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:review-ledger-read-budget
---

# Spec: O orçamento de leitura do ledger de revisão acompanha o histórico

## 1. Intent

### Goal

Um projeto com muitas rodadas de revisão continua concluindo e derivando rodadas: o inventário do ledger é lido sob um limite bem acima do que o histórico real produz, e uma conclusão recusada só porque o registro não pôde ser lido pode ser concluída de novo.

### Business value

Na rodada 11 da revisão em lote do pose-dist, o inventário do ledger passou dos 32 MiB de leitura: o POSE recusou todas as conclusões ("histórico de runs incompleto") e não derivou a rodada de 11 specs. As recusas ficaram gravadas como finais, embora não tivessem julgado nada.

### Constraints

O limite continua dentro dos 512 MiB da visão de leitura da operação. Uma recusa que julgou o run continua final.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Toda leitura do inventário do ledger de revisão (registros de run, tentativas, recibos) usa um único limite de 256 MiB.
- R2: Uma conclusão recusada só porque o registro do run não pôde ser lido é concluída de novo no lugar dela; uma recusa com qualquer outro motivo é repetida como final.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-07-pose-review-ledger-read-budget-scales.md
- modified: pose-mcp/internal/pose/review_attempt_ledger.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_conclusions.go
- created: pose-mcp/internal/pose/review_ledger_budget_test.go
- created: pose-mcp/internal/pose/review_conclusion_republish_test.go
- modified: pose-mcp/internal/pose/review_inventory_budget.go
- modified: pose-mcp/internal/pose/insights.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/delegation_list.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- created: pose-mcp/internal/pose/review_ledger_budget_round20_test.go
- created: pose-mcp/internal/pose/transcript_stream_round20_test.go

### Delivery targets
- capability:review-ledger-read-budget module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/review_conclusions.go

## 4. Tasks

- [x] Limite único de 256 MiB (R1)
- [x] Recusa por leitura refeita (R2)

## 5. Decisions
- D1: 256 MiB é metade da visão de 512 MiB da operação, e deixa a outra metade para o resto dela; o pose-dist tinha cerca de 17 MB de registros de run depois de onze rodadas.

## 6. Validation

### Strategy
Teste do limite e da classificação das recusas; no clone da rodada 11, a prévia de uma conclusão antes recusada passa a registrar.

### Requirement trace
- R1 [satisfied] test:TestReviewLedgerBudgetAndRetryableRefusals
- R2 [satisfied] test:TestReviewLedgerBudgetAndRetryableRefusals test:TestAFailedRepublishIsNotAReplay

## 7. Final Report

### Delivered scope
O limite único e a recusa por leitura refeita.

### Execution log
- 2026-12-08 (rodada 14 do lote, primeiro lote pelo motor, sob a regra de convergência da política): 3 achado(s) julgados pelo mérito ficam follow-ups (nenhum é alto do código desta spec nem regressão declarada das correções recentes).
- 2026-12-07: no clone da rodada 11, `pose review conclude rrn-3f3dd303e8348b95` antes repetia a recusa gravada; com o motor novo, a prévia registra a aprovação.
- 2026-12-08 — follow-up F3 da rodada 14, rejulgado por mérito, corrigido: a republicação de uma recusa distingue o predecessor inalterado de uma substituição concorrente.
- 2026-12-09 (rodada 20): corrigidos N1 e N2. Cada entrada que lê o ledger começa a operação com uma franquia só (`WithReviewInventory`): histórico, ledger de um bundle, insights, verificação de bundle, lista de delegações, run de proveniência e a leitura de todos os runs. A varredura de runs, a verificação de continuação, os recibos e a linhagem de proveniência dividem essa franquia (`TestALedgerEntrypointMakesOneAllowance` conta as franquias criadas; antes, o histórico criava 5 e os insights 3). As mutações reprovam.
- 2026-12-09: depois da rodada 20, `pose check --strict` reprovou com 42 erros, também com o motor de `origin/main`. Os transcripts do ledger (405 MB) excederam o orçamento de 512 MiB de bytes retidos da visão de leitura. A verificação de transcript, por uma visão sobre o disco, passou a fazer a visão observar os metadados (que a auditoria confere) e a ler os bytes em streaming só para o digest, sem retê-los. O conteúdo continua ligado pelo digest que o run selado registra (`TestATranscriptIsVerifiedWithoutRetainingItsBytes`; a mutação reprova). Com isso, `check --strict` passou de 42 erros para SUCCESS no mesmo clone.

### Follow-ups
- [spawned: pose-inventory-reads-share-one-allowance] R1 and D1 require one shared 256 MiB inventory allowance (batch review round 14, F1). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-inventory-reads-share-one-allowance] R1 requires all inventory readers to use the shared limit (batch review round 14, F2). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R2 makes the old unreadable-run refusal retryable (batch review round 14, F3). Feito em 2026-12-08: uma republicação que falha sobre o predecessor inalterado devolve o erro em vez de um replay (TestAFailedRepublishIsNotAReplay, que reprova sem a correção). (owner:@pose-maintainers crit:low review:2027-01-31)
