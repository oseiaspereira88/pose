---
slug: pose-review-runs-are-decoded-once-per-process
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

# Spec: Os registros de run são decodificados uma vez por processo

## 1. Intent

### Goal

O `pose check --strict` deixa de decodificar e validar os mesmos registros de run em cada operação, de copiar o conjunto inteiro para filtrar um escopo e de alocar cada arquivo lido várias vezes.

### Business value

No pose-dist (3914 runs, 774 MB), o check levava 861 s, 91 min de CPU e 28 GB de pico. Cada fechamento é uma operação: cada uma decodificava e validava todos os runs duas vezes (~1300 s de CPU) e copiava todos para filtrar um escopo (359 s), e `io.ReadAll` zerava memória a cada dobra do buffer (360 s).

### Constraints

Os achados do check não mudam. Cada operação continua lendo os bytes de cada registro pela sua view, e a auditoria final continua igual: só bytes idênticos aos já decodificados, sob o mesmo nome, reaproveitam a decodificação. O resultado entregue a quem chama não partilha memória com o guardado.

### Non-goals

A seleção por escopo de bundles e atestações e a auditoria final das views (ficam com `pose-governance-ledgers-indexed-by-scope`).

## 2. Requirements

- R1: A decodificação e a validação de um registro de run são guardadas por processo, pela chave nome do arquivo + sha256 dos bytes, com no máximo 10.000 entradas; outros bytes ou outro nome decodificam por si; quem recebe o run recebe uma cópia.
- R2: A leitura dos runs de um escopo copia só os runs desse escopo.
- R3: A leitura limitada de um arquivo começa com um buffer do tamanho do arquivo, sem passar do limite, e lê até o fim como `io.ReadAll`.
- R4: No pose-dist, os achados do `check --strict --no-reuse` são os mesmos, e o tempo, a CPU e o pico caem, medidos.

## 3. Technical Plan

R1 em `review_run_decode_cache.go`, usado por `readAllReviewRunsWitnessed` e por `reviewRunLedgerFindingsMatching`; R2 em `ReadReviewRunsOfScope`; R3 em `readLimited` (`readAllSized`, `statSize`).

### Artifacts
- created: pose-mcp/internal/pose/review_run_decode_cache.go
- created: pose-mcp/internal/pose/review_run_decode_cache_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_attempt_ledger.go
- modified: pose-mcp/internal/pose/governance_read_view.go
- modified: pose-mcp/internal/pose/review_ledger_memo_test.go
- created: .pose/starts/pose-review-runs-are-decoded-once-per-process.json

## 6. Validation

### Strategy

Testes unitários com mutantes mortos (chave sem o nome, run sem cópia, decodificação estrita trocada pela solta, erro de leitura perdido, leitura que para no buffer cheio). R4 medido no checkout publicador do pose-dist, motor atual contra motor novo: 861 s → 652 s, CPU 5473 s → 3169 s, pico 28,1 GB → 23,3 GB, achados idênticos.

### Requirement trace
- R1 [satisfied] test:TestARunRecordIsDecodedOncePerProcess
- R2 [satisfied] test:TestReviewLedgerMemoGivesIsolatedCopies
- R3 [satisfied] test:TestAReadIsSizedOnceAndStillReadToItsEnd
- R4 [satisfied] test:TestARunRecordIsDecodedOncePerProcess

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.

### Execution log
- 2026-12-16: R1-R4: check --strict --no-reuse on pose-dist 861 s to 652 s, CPU 5473 s to 3169 s, peak 28.1 GB to 23.3 GB, same findings.
