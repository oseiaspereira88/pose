---
slug: pose-delegate-resume-overrides-a-stale-reset
status: done
created_at: 2026-12-07
completed_at: 2026-12-09
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:resume-stale-reset
---

# Spec: Uma retomada pode vir antes de uma liberação gravada que deixou de valer

## 1. Intent

### Goal

Quando o agente volta a estar disponível antes da liberação gravada — outra conta, limite renovado —, retomar já continua oferecido, e o motor diz que a liberação gravada pode estar velha.

### Business value

Em 2026-12-07 um lote ficou horas esperando a liberação gravada pela conta anterior do Codex, embora a nova conta já estivesse disponível.

### Constraints

`--wait-until-reset` continua esperando a liberação gravada.

### Non-goals

Descobrir sozinho a conta em uso pelo agente.

## 2. Requirements

- R1: `pose delegate resume <run>` sem `--wait-until-reset` retoma antes da liberação gravada, e diz que retomou antes dela (se o agente continua limitado, o run para de novo).
- R2: `next_actions` oferece a retomada como disponível ao lado de esperar, quando a liberação gravada está no futuro, com a nota de que ela era da conta limitada.
- R3: A skill `pose-delegate` diz quando retomar já e quando esperar.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-07-pose-delegate-resume-overrides-a-stale-reset.md
- created: pose-mcp/internal/cli/delegate_stale_reset_test.go
- modified: pose-mcp/internal/cli/delegate.go
- modified: pose-mcp/internal/cli/delegate_handoff.go
- modified: pose-mcp/internal/cli/delegate_task.go
- modified: .agents/skills/pose-delegate/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-delegate/SKILL.md

### Delivery targets
- capability:resume-stale-reset module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/delegate.go

## 4. Tasks

- [x] Aviso na retomada antecipada (R1)
- [x] Oferta em next_actions (R2)
- [x] Skill (R3)

## 5. Decisions
- D1: Segue a ADR `engine-runs-the-review-batch`.

## 6. Validation

### Strategy
Agente que atinge o limite com uma liberação dois dias à frente: `pose delegate ls --json` oferece esperar e retomar, a retomada disponível com a nota; a retomada sem espera avisa que rodou antes da liberação. O run do lote aplica o mesmo (spec `pose-review-batch-runs-and-closes` R6).

### Requirement trace
- R1 [satisfied] test:TestAResumeBeforeTheRecordedResetStaysAvailable
- R2 [satisfied] test:TestAResumeBeforeTheRecordedResetStaysAvailable
- R3 [satisfied] test:TestLocaleCoverage

## 7. Final Report

### Delivered scope
A retomada antes da liberação gravada continua oferecida e avisada.

### Execution log
- 2026-12-08 (rodada 14 do lote, primeiro lote pelo motor, sob a regra de convergência da política): 2 achado(s) julgados pelo mérito ficam follow-ups (nenhum é alto do código desta spec nem regressão declarada das correções recentes).
- 2026-12-07: medido que a retomada sem `--wait-until-reset` já não esperava; a falha era o `next_actions` marcar a retomada indisponível até a liberação gravada e a skill mandar esperar.
- 2026-12-08 — follow-ups F1 e F2 da rodada 14, rejulgados por mérito, corrigidos: o aviso de retomada antes do reset vale também para tasks e para --json, sempre em stderr.

### Follow-ups
- [done] R1 requires a notice. A delegated task takes a separate resume path and starts before a future recorded reset without reporting it. Apply the early-resume notice to new task continuations (batch review round 14, F1). Feito em 2026-12-08: a continuação de uma task usa o mesmo aviso (noteEarlyResume). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R1 requires a notice. The review resume path suppresses the notice with --json and the result has no equivalent. Report the override while preserving the single JSON document on stdout (batch review round 14, F2). Feito em 2026-12-08: com --json o aviso vai para stderr e stdout continua um documento (TestAResumeBeforeTheRecordedResetStaysAvailable, que reprova sem a correção). (owner:@pose-maintainers crit:low review:2027-01-31)
