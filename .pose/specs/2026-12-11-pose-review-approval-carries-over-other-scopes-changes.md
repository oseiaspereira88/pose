---
slug: pose-review-approval-carries-over-other-scopes-changes
status: in-progress
created_at: 2026-12-11
completed_at:
supersedes:
depends_on: pose-review-batch-prepares-in-a-worktree
remediates:
priority: 2
components: pose-mcp
task_type: feature
delivers: capability:review-approval-carry
---

# Spec: A aprovação de uma spec em andamento sobrevive às mudanças de outras specs

## 1. Intent

### Goal

Uma spec em andamento que foi aprovada continua aprovada quando outra spec muda, depois da aprovação, um arquivo que as duas compartilham. Volta à revisão só quando muda algo que é da própria spec: os commits dela, as seções semânticas, o plano ou os change sets.

### Business value

Na rodada 25, três specs aprovadas (activity-sink-delivery, brief-18 e cache-family) apareceram como `superseded` na rodada seguinte. Nenhuma mudou: commits de outras specs alteraram POSE.md, settings.go e layout_migration.go, que elas também tocam. Cada uma ia custar outra revisão completa sem nada novo a revisar. O usuário decidiu, em 2026-12-11, que a aprovação acompanha os trechos da própria spec.

### Constraints

Vale só para spec em andamento. Spec concluída já tem a regra de aprovação retida. A aprovação carregada precisa ter sobrevivido aos mesmos gates da retida: histórico de atestações completo, filhos de pé e manifesto federado igual. O bundle preparado agora não pode ter blockers. Toda spec em que um commit depois da aprovação toque um caminho atribuído a ela, sem trailer de outra spec ou com o trailer dela, volta à revisão.

### Non-goals

Revisar, na spec aprovada, o efeito cruzado da mudança de outra spec no mesmo arquivo. Esse efeito é revisado na spec que fez a mudança.

## 2. Requirements

- R1: `pose review verify` de uma spec em andamento aprovada dá `ready-to-close`, com aviso de que a aprovação foi carregada, quando, desde o bundle aprovado, só commits com trailer de outras specs mudaram os caminhos dela, e a atribuição, a projeção do escopo, o plano, os change sets e a base continuam iguais. A prova do run que aprovou continua valendo nesse caso.
- R2: Um commit da própria spec, ou sem trailer de outra spec, num caminho atribuído a ela depois da aprovação, a devolve à revisão.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-11-pose-review-approval-carries-over-other-scopes-changes.md
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- created: pose-mcp/internal/cli/review_approval_carry_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go

### Delivery targets
- capability:review-approval-carry module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_closeout.go

## 4. Tasks

- [x] Carregar a aprovação em `VerifyReviewBundle` (R1)
- [x] Aceitar a prova do run quando a aprovação carrega (R1)
- [x] Recusar quando a própria spec mudou desde a aprovação (R2)

## 5. Decisions
- D1: A comparação usa a atribuição por blob da spec, e não o patch inteiro. O patch e a árvore incluem o que outras specs mudaram nos arquivos compartilhados.
- D2: Os commits desde o head aprovado que tocam caminhos da spec precisam todos ter trailer de outra spec. A atribuição sozinha não vê um commit da spec que ainda não foi indexado.

## 6. Validation

### Strategy
Fixture de lote: beta é aprovada com o close retido. Um commit de alpha num arquivo de beta mantém a aprovação (R1). Um commit de beta no mesmo arquivo a derruba (R2). As duas mutações, uma que desliga a recusa da própria spec e outra que desliga a aceitação da prova do run, reprovam o teste.

### Requirement trace
- R1 [satisfied] test:TestAnApprovalCarriesOverAnotherSpecsChange
- R2 [satisfied] test:TestAnApprovalCarriesOverAnotherSpecsChange

## 7. Final Report

### Delivered scope
2026-12-11: a aprovação de uma spec em andamento passa a ser carregada quando só mudanças de outras specs moveram os arquivos dela. A prova do run que aprovou é aceita nesse caso.

### Execution log
- 2026-12-11: spec aberta por decisão do usuário (opção "só os trechos da spec"), depois de medir que as aprovações da rodada 25 caíram por mudanças de outras specs em arquivos compartilhados, e não pela edição do rastreio.
- 2026-12-11 (rodada 27, RC-01/RC-02 high, RC-03): o carry-over exige que o head aprovado seja ancestral de HEAD, recusa qualquer commit desde ele que nomeie a própria spec (qualquer caminho, inclusive renomeado ou fora da atribuição) e lê os caminhos atribuídos com --full-history, tudo pela captura governada com limite de 64 MiB e 2 min. Na prova de um run aprovado, o fallback do carry-over não dispensa mais toda falha de ReviewRunStillGoverns: registro, identidade e HEAD da origem, bundle, policy e materialização continuam exigidos; só a comparação com o assunto de hoje é dispensada, e a materialização é verificada no commit selado (verifyBundleAtCommit), não no worktree que outros escopos mudaram. TestACarriedApprovalStillNeedsItsHistoryAndPolicy: commit da spec fora da atribuição e policy alterada derrubam a aprovação; as duas mutações reprovam.
