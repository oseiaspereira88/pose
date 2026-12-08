---
slug: pose-review-batch-finish-regenerates-indexes
status: draft
created_at: 2026-12-08
completed_at:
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

### Delivery targets
- capability:review-batch-finish-regenerates-indexes module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_batch.go

## 4. Tasks

- [ ] R1
- [ ] R2
- [ ] R3

## 5. Decisions
- D1: D1: A lista do que é gerado vem do descritor da geração publicada, não de um padrão de caminho.

## 6. Validation

### Strategy
Teste com dois ramos que reindexam specs diferentes (conflito só no índice: finish conclui) e com um conflito numa spec (finish para e lista).

## 7. Final Report

### Delivered scope
Ainda não implementada.

### Execution log
- 2026-12-08: spec aberta a partir dos follow-ups em espera da rodada 14 do lote.
