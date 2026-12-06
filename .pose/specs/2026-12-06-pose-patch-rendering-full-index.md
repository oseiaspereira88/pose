---
slug: pose-patch-rendering-full-index
status: in-progress
created_at: 2026-12-06
completed_at:
supersedes:
depends_on:
remediates: spec:pose-index-streamed-budget-follows-history@defect-fix
priority: 1
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:patch-rendering-full-index
---

# Spec: Digests de patch com nomes completos, e digests publicados com a renderização gravada

## 1. Intent

### Goal

A identidade de um change set de trailers não muda porque o repositório cresceu: digests novos usam nomes completos de objeto, e os já publicados ficam com o digest, a renderização e a identidade gravados.

### Business value

Com `core.abbrev=auto`, um `pose index --no-reuse` daria identidade nova aos 677 change sets publicados do pose-dist, citados por 2.021 bundles e 526 specs done (rodada 8 da revisão em lote, N1 de `pose-index-streamed-budget-follows-history`).

### Constraints

Nenhuma identidade publicada muda; nada no histórico fechado é migrado (ADR patch-rendering-full-index).

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Digests novos de change set de trailers usam a renderização `show/3`, com `--full-index`; nada nela depende do tamanho do repositório.
- R2: Um change set publicado cujos commits não mudaram é mantido com o digest, a renderização (`show/2` ou `show/3`) e a identidade gravados; uma renderização desconhecida é calculada de novo.
- R3: Sob `--no-reuse` e `--verify`, um change set `show/2` é renderizado de novo como `show/2`; se os bytes diferirem, o digest e a identidade gravados ficam e o comando avisa a deriva.
- R4: No pose-dist, `pose index` e `pose index --no-reuse` com o motor novo mantêm as identidades de todos os change sets publicados.

## 3. Technical Plan

### Artifacts
- created: .pose/adr/2026-12-06-patch-rendering-full-index.md
- created: .pose/specs/2026-12-06-pose-patch-rendering-full-index.md
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/index.go
- modified: pose-mcp/internal/cli/index_recorded_digests_test.go
- modified: pose-mcp/internal/cli/index_batched_reads_test.go
- modified: pose-mcp/internal/cli/governance_operation_performance_test.go
- modified: pose-mcp/internal/cli/change_set_streamed_digest_test.go
- created: .pose/reports/2026-12-06-patch-rendering-identity-measure.md

### Delivery targets
- capability:patch-rendering-full-index module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/artifact_integrity.go

## 4. Tasks

- [x] ADR
- [x] Renderização `show/3` e reuso pela renderização gravada (R1–R3)
- [x] Medição no pose-dist (R4)

## 5. Decisions
- D1: Ver ADR patch-rendering-full-index.

## 6. Validation

### Strategy
Testes das duas renderizações e do reuso pela renderização gravada; medição no pose-dist dos IDs publicados contra os de `pose index` e `pose index --no-reuse` com o motor novo.

### Requirement trace
- R1 [satisfied] test:TestPublishedShow2SetsKeepTheirRendering
- R2 [satisfied] test:TestPublishedShow2SetsKeepTheirRendering
- R3 [satisfied] test:TestPublishedShow2SetsKeepTheirRendering
- R4 [satisfied] report:.pose/reports/2026-12-06-patch-rendering-identity-measure.md

## 7. Final Report

### Delivered scope
A renderização show/3, o reuso pela renderização gravada e a reverificação show/2 sem identidade nova, medidos no pose-dist.

### Execution log
- 2026-12-06 (R4): num clone do pose-dist, `pose index` e `pose index --no-reuse` com o motor novo mantêm 676 das 677 identidades publicadas; a outra é a da spec que ganhou um commit depois da publicação, calculada de novo como `show/3`. Sob `--no-reuse`, 545 change sets `show/2` avisam deriva e ficam com a identidade gravada.
- 2026-12-06: R1–R3 implementados. Os change sets de intervalo explícito (`git diff <base> <head>`) são uma consulta histórica, nunca reaproveitados, e ficam fora desta mudança.
