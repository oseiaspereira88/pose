---
slug: pose-index-commits-carry-pose-index
status: in-progress
created_at: 2026-12-15
completed_at:        # stamped on the transition to status: done
supersedes:          # slug of the superseded spec (when applicable)
depends_on:          # prerequisites, inline list: other-spec, milestone:<roadmap>/<id>, roadmap:<slug>
remediates:          # optional explicit links: spec:slug@defect-fix, finding:rva-<16hex>/F1@revert (never inferred from depends_on)
priority: 1
components: pose-mcp
task_type: feature
surface: minimal
delivers:            # optional typed refs: surface:id, contract:id, capability:id, infrastructure:id, governance:id
---

# Spec: Um commit de índice leva POSE-Index, não uma spec

## 1. Intent

### Goal
Aplicar o ADR `2026-12-15-an-index-commit-carries-pose-index-not-a-spec`. O commit que só regenera o índice, feito pelo publish, pelo fim de um lote ou pelo fechamento de uma spec, leva `POSE-Index: <generation-id>` e nenhuma spec. É admitido só se contém o conjunto do índice e nada mais.

### Business value
- Desde que todas as specs fecharam em 2026-12-15, todo `pose publish` precisava de uma spec aberta emprestada para o trailer do índice (follow-up da spec pose-operator-flow-gaps-of-2026-12-15).
- O change set da spec `pose-batch-review-checks-out-the-batch-head` cresceu a 9.712 caminhos e mudava de id a cada publish, porque os commits de regeneração dos lotes levavam o trailer dela. É quase todo o ruído de 80 a 157 mil linhas do `delivery-integrity.json` entre publicações.

### Constraints
- A história não é reescrita: os commits de índice antigos continuam como estão.
- O commit de índice nunca carrega código: a admissão é verificada pelo `pose check` e pela revisão.

### Non-goals
Mudar o gerador do `delivery-integrity.json`: a causa do ruído é a atribuição, que esta spec corrige.

## 2. Requirements

### Functional
- R1: O publish (sem `--spec`), o fim de um lote e o fechamento de uma spec comitam o índice regenerado com `POSE-Index: <id da geração que o descritor publica>` e sem `POSE-Spec`, e recusam pôr nele um caminho fora do conjunto do índice. Um índice que ainda não publica geração continua sob o trailer de `--spec`.
- R2: Um commit com `POSE-Index` é admissível só se tem uma única linha `POSE-Index`, nenhuma `POSE-Spec`, toca só arquivos do conjunto do índice (o descritor, os arquivos da geração e as cópias em `generations/`, na grafia do layout da instância ou na do layout 1) e nomeia a geração que o seu descritor publica.
- R3: A auditoria de trailers desde o último release não conta um commit de índice admissível como sem trailer nem como mudança de spec fechada; o `pose check` aponta como erro cada commit `POSE-Index` inadmissível, com o motivo.
- R4: Na revisão de uma spec, um commit de índice admissível dentro do intervalo dela não conta como commit sem trailer; um commit `POSE-Index` que leva mais do que o índice continua contando.

## 3. Technical Plan

`internal/pose/index_commit.go` reúne a regra: trailer, mensagem, admissão (`IndexCommitInadmissible`) e caminhos (`IsIndexCommitPath`, sobre `IndexGeneratedPath` nas duas grafias). `spec_need.go` passa a ter `TrailerAudit`, que julga os commits `POSE-Index` antes da atribuição. `check.go` reporta os inadmissíveis. `review_bundle.go` lê os caminhos de cada commit do intervalo e pula os de índice admissíveis. `close_commit.go` ganha `commitIndexPaths`, usado por `review_batch.go` no fim do lote e no fechamento. `publish.go` comita sob `POSE-Index` e confere que nenhum hook acrescentou uma spec. A ajuda e o POSE.md descrevem o novo commit.

### Artifacts
- created: .pose/adr/2026-12-15-an-index-commit-carries-pose-index-not-a-spec.md
- created: pose-mcp/internal/pose/index_commit.go
- created: pose-mcp/internal/pose/index_commit_test.go
- modified: pose-mcp/internal/pose/index_generation.go
- modified: pose-mcp/internal/pose/spec_need.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/close_commit.go
- modified: pose-mcp/internal/cli/close_commit_staged_test.go
- modified: pose-mcp/internal/cli/commit.go
- modified: pose-mcp/internal/cli/publish.go
- modified: pose-mcp/internal/cli/publish_test.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_batch_finish_index_test.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: pose-mcp/internal/cli/review_batch_test.go
- created: .pose/starts/pose-index-commits-carry-pose-index.json

## 6. Validation

### Strategy

Cada requisito tem um teste que falha sem a mudança, e as condições da admissão e da contagem têm mutantes mortos.

### Requirement trace
- R1 [satisfied] test:TestPublishCommitsTheIndexUnderPOSEIndex test:TestAFinishRegeneratesConflictingIndexes test:TestTheEngineRunsAReviewBatch test:TestAnIndexCommitTakesOnlyTheIndexSet test:TestPublishRunsTheStepsInOrder
- R2 [satisfied] test:TestAnIndexCommitIsAdmittedOnlyAsOne
- R3 [satisfied] test:TestTheTrailerAuditJudgesIndexCommits test:TestSpecTrailerAudit
- R4 [satisfied] test:TestAReviewRangeDoesNotCountAnIndexCommit

## 7. Final Report

### Execution log
- 2026-12-15: o mantenedor decidiu "POSE-Index sempre" e investigar o ruído do delivery-integrity nesta spec; o ruído vem da atribuição dos commits de regeneração, que R1 elimina
- 2026-12-15: R1 a R4 implementados; mutantes x1 a x9 mortos (x7 depois de a asserção do descritor ficar específica)
- 2026-12-15: commit de índice sob POSE-Index, admissão no check e na revisão
- 2026-12-15: o primeiro publish parou na validação: um teste de lote ainda esperava o trailer da spec, e a tradução e a dist embutida estavam defasadas; corrigidos

### Follow-ups

2026-12-27 — R1–4 já implementados. Oito testes passaram com repositórios temporários, incluindo recusa de caminhos extras, publicação local, auditoria de trailers e intervalos de revisão.
