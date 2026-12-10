---
slug: pose-review-batch-finish-regenerates-indexes
status: done
created_at: 2026-12-08
completed_at: 2026-12-10
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:review-batch-finish-regenerates-indexes
---

# Spec: O finish do lote regenera os índices em conflito

## 1. Intent

### Goal

Quando `pose review batch finish` integra o clone do lote e o merge conflita só em arquivos gerados do índice, o motor regenera o índice na árvore integrada e conclui o merge, em vez de parar.

### Business value

Na rodada 14, o finish parou num conflito em `.pose/indexes/*`; foi resolvido à mão com `--theirs`, commit de merge e reindexação. Índices são derivados e nunca deveriam exigir resolução manual.

### Constraints

Um conflito em qualquer arquivo que não seja gerado continua parando o finish, com a lista dos arquivos.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Um conflito do finish restrito a arquivos que o índice gera é resolvido regenerando o índice sobre a árvore integrada, num commit com o trailer do lote.
- R2: Um conflito que inclui qualquer outro arquivo para o finish e lista os arquivos, sem tocar em nenhum deles.
- R3: O finish depois da regeneração passa pelas mesmas verificações de um finish sem conflito.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-review-batch-finish-regenerates-indexes.md
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/pose/index_generation.go
- created: pose-mcp/internal/cli/review_batch_finish_index_test.go
- created: pose-mcp/internal/cli/review_batch_finish_round21_test.go

### Delivery targets
- capability:review-batch-finish-regenerates-indexes module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_batch.go

## 4. Tasks

- [x] R1
- [x] R2
- [x] R3

## 5. Decisions
- D1: O que é gerado é o conjunto que o escritor do índice produz (o descritor, os índices planos e os arquivos de um diretório de geração), em `IndexGeneratedPath`; a matriz de validação, que mora em `indexes/`, não é. Um padrão `.pose/indexes/*` regeneraria por cima dela.
- D2: Os arquivos em conflito são tomados de qualquer lado, o merge é commitado e só então o índice é regenerado: antes do commit do merge, o histórico ainda não tem os trailers do lote, e o índice sairia sem eles.

## 6. Validation

### Strategy
Teste com dois ramos que reindexam specs diferentes (conflito só no índice: finish conclui) e com um conflito numa spec (finish para e lista).

### Requirement trace
- R1 [satisfied] test:TestAFinishRegeneratesConflictingIndexes
- R2 [satisfied] test:TestAFinishStopsOnAConflictOutsideTheIndexes
- R3 [satisfied] test:TestAFinishRegeneratesConflictingIndexes

## 7. Final Report

### Delivered scope
Um conflito do finish restrito ao que o índice gera é resolvido: o merge é concluído com o trailer do lote, o índice é regenerado sobre o histórico mesclado e commitado, e o finish segue como sem conflito. Qualquer outro conflito aborta o merge, sem mudar nada, e nomeia os arquivos. Os dois testes reprovam sem a correção.

### Execution log
- 2026-12-08: spec aberta a partir dos follow-ups em espera da rodada 14 do lote.
- 2026-12-08: implementada (`settleIndexConflicts`, `IndexGeneratedPath`); a fixture com conflito na matriz de validação prova que ela não é tratada como gerada.
- 2026-12-09 (rodada 20): corrigido N21. O finish grava `pending_index` antes do commit de merge existir; um finish que para entre o merge e o registro regenera no retry. Se nada foi mergeado (conflito fora dos índices, merge abortado), a obrigação é retirada (`TestTheOwedIndexIsRecordedBeforeTheMerge`, com um hook post-merge que copia o registro no momento do merge). A mutação reprova.
- 2026-12-09 (rodada 21): N31 — `pendingIndexAside` só põe de lado arquivos gerados quando o branch do lote já está na origem; antes do merge, as edições são da origem e mantêm a árvore suja. N32 — com o worktree removido, a regeneração devida é feita antes de apagar o branch, e sem branch o finish recusa com a orientação (`TestAnOwedIndexBeforeTheMergeKeepsTheOriginsEdits`, `TestAGoneWorktreeStillSettlesTheOwedIndex`; as duas mutações reprovam).
- 2026-12-10 (rodada 23): N501 — antes de regenerar o índice devido, a recuperação com o worktree ausente passou a rodar o mesmo preflight do finish normal (`finishOriginPreflight`): sem outra operação Git em curso e sem mudanças não commitadas além das saídas do índice devido. `TestAGoneWorktreeRegeneratesOnlyFromACleanOrigin` cobre o caso, e a mutação reprova.
