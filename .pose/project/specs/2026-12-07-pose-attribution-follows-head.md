---
slug: pose-attribution-follows-head
status: done
created_at: 2026-12-07
completed_at: 2026-12-09
supersedes:
depends_on:
remediates:
priority: 3
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:attribution-follows-head
---

# Spec: A atribuição por trailer segue o histórico do HEAD

## 1. Intent

### Goal

Um change set de trailers conta só commits alcançáveis do HEAD, para um ref esquecido (backup, branch abandonado) não mudar a identidade de um change set nem deixar evidência de entrega velha.

### Business value

Em 2026-12-07 um branch de backup manteve alcançáveis commits com o trailer errado e um `pose close` recusou a evidência de entrega por isso; a memória do projeto registra o mesmo efeito antes.

### Constraints

Decidido pelo mantenedor em 2026-12-08: a atribuição segue o HEAD. Um commit num branch ainda não integrado deixa de contar para o change set do checkout até ser integrado.

### Non-goals

Mudar a atribuição de um intervalo explícito.

## 2. Requirements

- R1: Os commits de trailer de um change set são os alcançáveis do HEAD; um commit que só outro ref alcança não entra na identidade. Um HEAD sem commits não atribui nada.
- R2: Uma mudança de identidade causada pela troca é medida no pose-dist antes de valer, como a da renderização `show/3`.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-07-pose-attribution-follows-head.md
- modified: pose-mcp/internal/pose/spec_trailers.go
- modified: pose-mcp/internal/cli/artifact_integrity.go
- created: pose-mcp/internal/cli/attribution_follows_head_test.go
- modified: pose-mcp/internal/pose/spec_facts_review_regression_test.go
- created: pose-mcp/internal/cli/spec_trailer_log_round20_test.go
- created: pose-mcp/internal/pose/spec_trailers_round20_test.go

### Delivery targets
- capability:attribution-follows-head module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/artifact_integrity.go

## 4. Tasks

- [x] Decisão do mantenedor
- [x] Atribuição pelo HEAD (R1)
- [x] Medição (R2)

## 5. Decisions
- D1: Segue a ADR `engine-runs-the-review-batch`.
- D2: Sem relatório dos commits fora do HEAD: um branch não integrado não é assunto do checkout, e o `git log --all` continua disponível a quem quiser vê-los.

## 6. Validation

Repositório com um branch de backup que carrega um commit de trailer: o change set do HEAD não o conta, e conta depois do merge; um HEAD sem commits não atribui nada.

### Requirement trace
- R1 [satisfied] test:TestAttributionFollowsHead test:TestAttributionOfAnUnbornHeadIsEmpty
- R2 [satisfied] test:TestAttributionFollowsHead

## 7. Final Report

### Delivered scope
O log de trailers segue o HEAD (`SpecTrailerLogArgs`), e um HEAD sem commits dá um log vazio.

### Execution log
- 2026-12-08: medição no pose-dist antes da troca: 4637 commits de trailer por `--all` e 4609 pelo HEAD. Os 28 de diferença são todos do branch do lote aberto (`pose-batch/…`), sob o trailer do próprio lote. Nenhum change set de outra spec muda; o do trailer do lote deixa de contar commits do lote antes do merge, o que antes levava ao índice do `main` registros de um lote ainda aberto.
- 2026-12-08 — o prepare da rodada 15 recusou o selo por um artefato não declarado; pose-mcp/internal/pose/spec_facts_review_regression_test.go passa a constar em Artifacts.
- 2026-12-09 (rodada 20): corrigidos F1 e F2. Só um HEAD confirmado unborn (HEAD aponta um branch que o Git diz não existir, `HeadIsUnborn`) lê como histórico vazio; qualquer outra falha (leitura, timeout, cancelamento, commit ausente) mantém o erro. O leitor de spec facts (`SpecTrailerCommits`) e o da CLI (`specTrailerLog`) usam a mesma confirmação (`TestOnlyAnUnbornHeadReadsAsNoHistory`, `TestAFailedTrailerLogIsNotAnEmptyHistory`). As três mutações reprovam.
