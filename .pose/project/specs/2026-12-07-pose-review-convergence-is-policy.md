---
slug: pose-review-convergence-is-policy
status: done
created_at: 2026-12-07
completed_at: 2026-12-10
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:review-convergence-policy
---

# Spec: A regra de convergência da revisão é política, e chega ao revisor pelo brief

## 1. Intent

### Goal

A política de revisão define o que bloqueia e quando uma rodada é de confirmação; o brief leva as duas regras ao revisor, e a verificação do rascunho aponta um achado baixo marcado como bloqueio.

### Business value

A regra de convergência e a rodada de confirmação chegavam ao revisor por uma nota escrita à mão pelo agente líder; o revisor seguia marcando baixos e itens adiados como bloqueio, e as rodadas não convergiam.

### Constraints

O revisor continua decidindo a severidade e a disposição; o motor só aplica e mostra a regra.

### Non-goals

Reclassificar achados no lugar do revisor.

## 2. Requirements

- R1: A política de revisão aceita `convergence.blocks` (`high`, `high-or-contract` — o padrão: alto, ou médio que quebra um requisito declarado ou um contrato público — ou `any`) e `convergence.confirmation_after_round` (a partir de qual rodada só bloqueia alto ou regressão das correções mais recentes); um valor desconhecido recusa o despacho.
- R2: Com a regra na política, o brief de cada run a leva nas notas gravadas no run, antes das notas do implementador e identificada como da política; numa rodada de confirmação pede o estado de cada bloqueio da rodada anterior.
- R3: `pose review draft-check` aconselha, sem recusar, sobre um achado baixo disposto como bloqueio, um médio que não cita requisito nem contrato e, numa rodada de confirmação, um médio que não se declara regressão.
- R4: A skill `pose-delegate` aponta a regra na política e o comando de lote.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-07-pose-review-convergence-is-policy.md
- created: pose-mcp/internal/pose/review_convergence.go
- created: pose-mcp/internal/pose/review_convergence_test.go
- created: pose-mcp/internal/cli/review_convergence_test.go
- modified: pose-mcp/internal/pose/review_closeout.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/cli/review_draft_check.go
- modified: .agents/skills/pose-delegate/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/pose/review_adapter_containment.go
- modified: pose-mcp/internal/pose/delegated_review_request.go
- modified: pose-mcp/internal/cli/review_brief.go
- modified: pose-mcp/internal/pose/review_rounds.go

### Delivery targets
- capability:review-convergence-policy module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/review_dispatch.go

## 4. Tasks

- [x] Política (R1)
- [x] Brief (R2)
- [x] Draft-check (R3)
- [x] Skill (R4)

## 5. Decisions
- D1: A regra vai nas notas do brief, gravadas no run: o brief de um run é verificado como foi dado, sem versão nova do renderizador, e uma política mudada depois não muda o que um run recebeu.
- D2: O `draft-check` aconselha e não recusa: severidade e disposição continuam do revisor; o líder reclassifica quando o revisor não segue a regra.

## 6. Validation

### Strategy
Unidade: o texto da regra por rodada e os conselhos por achado. Integração: um lote com a regra na política grava-a nas notas do run, e o `draft-check` aconselha sobre um bloqueio baixo.

### Requirement trace
- R1 [satisfied] test:TestTheConvergenceRuleIsBriefedAndAdvised
- R2 [satisfied] test:TestTheConvergenceRuleIsBriefedAndAdvised test:TestTheConvergenceRuleReachesTheReviewer test:TestNotesAtTheLimitDispatchWithTheRule
- R3 [satisfied] test:TestTheConvergenceRuleIsBriefedAndAdvised test:TestTheConvergenceRuleReachesTheReviewer
- R4 [satisfied] test:TestLocaleCoverage

## 7. Final Report

### Delivered scope
A regra de convergência na política, no brief e no `draft-check`.

### Execution log
- 2026-12-08 (rodada 14 do lote, primeiro lote pelo motor, sob a regra de convergência da política): corrigidos F1, F3, F4, F8; 3 achado(s) julgados pelo mérito ficam follow-ups (nenhum é alto do código desta spec nem regressão declarada das correções recentes).
- 2026-12-07: implementado; substitui a nota escrita à mão que o líder passava com `--note-file`.
- 2026-12-08 — follow-up F6 da rodada 14, rejulgado por mérito, corrigido: a regra de convergência não consome o orçamento das notas do chamador.

### Follow-ups
- [open] R3 and D1 require advice consistent with the rule the review received (batch review round 14, F2). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3 misses uncited contract blockers and blockers that disavow regression (batch review round 14, F5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The delegate --note-file contract accepts up to 16 KiB of caller notes (batch review round 14, F6). Feito em 2026-12-08: a regra de convergência tem orçamento próprio (4 KiB), e notas no limite do --note-file despacham com ela (TestNotesAtTheLimitDispatchWithTheRule, que reprova sem a correção). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Give named run or bundle checks the advice of the context CheckReviewDraft resolved, not the ambient one (batch round 20, N3ResolvedRound): waits because the advice is guidance beside the decision; the convergence rule the gate applies is unaffected (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Resolve the advice from the policy the run was briefed with, not the current checkout (batch round 20, N3PinnedPolicy): waits because only advice text drifts with the policy; recorded decisions do not (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Validate cited requirement ids and tell an affirmative regression claim from prose before advising a medium is a blocker (batch round 20, N3CitationSemantics): waits because the lead reclassifies the reviewer output on merit; the advice does not decide (owner:@pose-maintainers crit:medium review:2027-01-31)
