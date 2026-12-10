---
slug: pose-review-group-stops-at-the-usage-limit
status: done
created_at: 2026-12-07
completed_at: 2026-12-10
supersedes:
depends_on:
remediates:
priority: 1
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:review-group-usage-limit-stop
---

# Spec: Um grupo de revisão para no limite de uso, e o lote não desperdiça aprovações nem runs interrompidos

## 1. Intent

### Goal

A cota do revisor não é gasta à toa: um grupo para de despachar membros quando o agente atinge o limite de uso, e o POSE orienta, para qualquer agente, fechar cada aprovação na hora e retomar os runs interrompidos antes de uma rodada nova.

### Business value

Nas rodadas 8 a 11 da revisão em lote do pose-dist, os grupos seguiram despachando membros depois do limite, runs interrompidos com 40 a 114 chamadas de ferramenta foram descartados por rodadas novas, e specs aprovadas voltaram à fila porque a validação seguinte derrubou a aprovação não fechada (decisão do mantenedor, 2026-12-07).

### Constraints

O run interrompido continua retomável na própria sessão; nenhum membro é marcado revisado sem ter sido.

### Non-goals

Fazer uma aprovação sobreviver a evidência nova sem fechamento: muda a garantia da revisão e pede ADR própria.

## 2. Requirements

- R1: Depois que um membro de um grupo é interrompido pelo limite de uso do agente, os membros seguintes não são despachados; o documento do grupo os dá como não iniciados, com o membro em que o limite foi atingido.
- R2: A skill `pose-delegate`, em inglês e pt-BR, orienta fechar cada escopo aprovado logo depois da conclusão, no mesmo HEAD e antes de validar de novo, e retomar o run interrompido na própria sessão antes de uma rodada nova; um membro que continuou a sessão de um scope anterior do grupo não é retomável sozinho, e a skill nomeia o que o motor suporta para ele (selar de novo e revisar numa sessão própria).

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-07-pose-review-group-stops-at-the-usage-limit.md
- modified: pose-mcp/internal/cli/delegate.go
- modified: pose-mcp/internal/cli/delegate_review_group_test.go
- modified: .agents/skills/pose-delegate/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/cli/review_batch.go
- created: pose-mcp/internal/cli/review_batch_reset_test.go

### Delivery targets
- capability:review-group-usage-limit-stop module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/delegate.go

## 4. Tasks

- [x] Parada do grupo no limite (R1)
- [x] Orientação na skill (R2)

## 5. Decisions
- D1: A aprovação continua presa à evidência selada; o que evita o desperdício é fechar no mesmo HEAD, como a `pose-ci-go-1-26-11` foi fechada em 2026-12-07, enquanto a `pose-ci-keeps-complete-go-coverage-in-bounded-shards`, fechada depois, perdeu a aprovação para a validação regenerada.

## 6. Validation

### Strategy
Teste com um agente que atinge o limite no primeiro membro: o segundo não é despachado e sai como não iniciado (o teste reprova sem a correção). Teste de cobertura de locale para a skill.

### Requirement trace
- R1 [satisfied] test:TestAReviewGroupStopsAtTheUsageLimit
- R2 [satisfied] test:TestLocaleCoverage

## 7. Final Report

### Delivered scope
A parada no limite e a orientação na skill.

### Execution log
- 2026-12-08 (rodada 14 do lote, primeiro lote pelo motor, sob a regra de convergência da política): 1 achado(s) julgados pelo mérito ficam follow-ups (nenhum é alto do código desta spec nem regressão declarada das correções recentes).
- 2026-12-07: R1 e R2 implementados.
- 2026-12-08 — follow-up F1 da rodada 14, rejulgado por mérito, corrigido: a orientação de retomada da skill pose-delegate qualifica --wait-until-reset.
- 2026-12-09 (rodada 20): resolvido N3GroupRecovery reconciliando o R2 com o motor. A skill dizia que rodar o grupo de novo retomava o membro interrompido; não retoma, porque a sessão do membro é do grupo e a retomada a recusa. A skill (en e pt-BR, raiz e scaffold) agora diz o que o motor suporta: `pose review batch run` sela o scope de novo no HEAD do lote e o revisa num grupo só dele; fora de um lote, revisar o scope numa sessão própria. O trabalho interrompido não é aproveitado. O R2 nomeia esse limite.
- 2026-12-10 (rodada 23): R6BatchRecovery — a recusa do resume de um membro que continuou a sessão de um scope anterior do grupo passou a ser classificada (`ErrCrossScopeContinuation`), mas só quando a continuação é provada. Um histórico ilegível não é classificado. O lote sela esse membro de novo no HEAD do lote e o revisa num grupo só dele, como a skill `pose-delegate` promete, também com o bundle corrente. `TestReviewGroupProcessContract` passou a exigir a classificação, e a mutação reprova. O ramo do lote que consome a classificação reutiliza `resealScope`, já coberto pelos testes de bundle substituído.
- 2026-12-10 (rodada 24, R7Reset): a espera por um reset futuro vem antes da classificação do resume. Um membro interrompido cujo run não pode mais retomar (bundle superado ou continuação de outro escopo) não é selado de novo nem despachado antes do reset sem `--now`. Antes, o reseal apagava o ResetAt e despachava sob o limite. O teste supera o bundle no worktree do batch e roda sem `--now`; o mutante que tira a espera reprova.
- 2026-12-10 (follow-up R7Hint da rodada 24): o motivo de um membro retido pelo limite de uso só prescreve "resume run <id>" quando o run que bateu no limite é retomável e o seu plano de resume é aceito (há sessão e não é continuação de outro escopo). Fora disso, manda despachar de novo depois do reset. O teste do grupo exige essa forma quando o run parou antes de qualquer sessão.

### Follow-ups
- [done] R2 requires actionable same-session resume guidance (batch review round 14, F1). Feito em 2026-12-08: a skill, nas duas línguas e no scaffold, diz quando --wait-until-reset se aplica e dá o comando da mesma sessão para os outros casos. (owner:@pose-maintainers crit:low review:2027-01-31)
