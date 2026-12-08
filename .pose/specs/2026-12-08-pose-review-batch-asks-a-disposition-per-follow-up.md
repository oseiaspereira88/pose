---
slug: pose-review-batch-asks-a-disposition-per-follow-up
status: draft
created_at: 2026-12-08
completed_at:
supersedes:
depends_on: pose-review-batch-runs-and-closes
remediates: spec:pose-follow-ups-judged-on-merit@defect-fix
priority: 1
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:review-batch-follow-up-disposition
---

# Spec: O lote de revisão pede uma decisão por follow-up antes de seguir

## 1. Intent

### Goal

Para cada follow-up de uma conclusão, o `pose review batch` pede uma decisão explícita do implementador e a grava no registro do lote: **corrigir agora** ou **esperar, com o motivo**. A regra de convergência decide o que bloqueia a aprovação. Quem decide o que se corrige é o implementador, pelo mérito, seja qual for a severidade e cite o achado um requisito ou não.

### Business value

A regra foi decidida em 2026-12-06 (spec `pose-follow-ups-judged-on-merit`), mas no lote do motor ela virou uma linha informativa. O próximo passo diz "fix what was requested", e uma spec aprovada fecha na hora. Na rodada 14 do pose-dist todos os achados médios e baixos foram para o backlog sem ser julgados, embora vários fossem corretos, pequenos e dentro do escopo (observação do mantenedor, 2026-12-08).

### Constraints

O que bloqueia a aprovação não muda. Nenhum follow-up é corrigido sem decisão do implementador, e o motor não julga o mérito. Uma aprovação continua fechando sem nova validação do lote: o close só espera as decisões.

### Non-goals

Classificar o mérito automaticamente. Mudar o formato da conclusão registrada.

## 2. Requirements

- R1: `pose review batch status` e `run` listam, por scope, os follow-ups ainda sem decisão. Enquanto houver algum, o próximo passo é `pose review batch triage`, e não "fix what was requested".
- R2: `pose review batch triage <slug> <follow-up-id> fix|wait --reason <texto>` grava a decisão no registro do lote. `wait` também a escreve em `### Follow-ups` da spec, na forma de linha única com o motivo, sob o trailer da spec.
- R3: Um scope aprovado com follow-ups sem decisão não é fechado: o run o marca como aprovado aguardando triagem. Quando todos estão em `wait`, o close segue. Quando algum está em `fix`, o scope vai para correção e depois para uma rodada de confirmação, junto com os scopes que pediram mudanças.
- R4: Para um scope com mudanças pedidas, o próximo passo lista os bloqueios e os follow-ups em `fix` como uma única lista de correção. A selagem seguinte recusa enquanto houver follow-up sem decisão.
- R5: `pose review batch finish` recusa enquanto houver follow-up sem decisão, salvo com `--abandon`.
- R6: A skill `pose-delegate` e o workflow de revisão, em inglês e pt-BR, descrevem a triagem como passo do lote.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-review-batch-asks-a-disposition-per-follow-up.md

### Delivery targets
- capability:review-batch-follow-up-disposition module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [ ] Decisões no registro e verbo `triage` (R1, R2)
- [ ] Close de aprovados espera a triagem (R3)
- [ ] Lista de correção e recusa na selagem (R4)
- [ ] `finish` (R5)
- [ ] Skill e workflow (R6)

## 5. Decisions
- D1: Segue a ADR `engine-runs-the-review-batch` e a decisão do mantenedor registrada em `pose-follow-ups-judged-on-merit`.
- D2: Fechar a aprovação na hora continua sendo a regra, mas passa a ser "assim que a triagem termina". Um follow-up em `fix` muda o change set, e isso exige uma confirmação, que custa menos que uma spec nova só para ele.

## 6. Validation

Estratégia, a ser completada com o rastreio dos requisitos no start:
- Lote de fixture com um scope aprovado com dois follow-ups e um scope com mudanças pedidas com um follow-up baixo.
- O run não fecha o aprovado enquanto faltar decisão.
- `wait` escreve a linha na spec e libera o close.
- `fix` manda o scope para confirmação.
- A selagem e o `finish` recusam enquanto houver follow-up sem decisão.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
