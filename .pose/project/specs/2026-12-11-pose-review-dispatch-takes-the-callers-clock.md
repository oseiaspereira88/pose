---
slug: pose-review-dispatch-takes-the-callers-clock
status: draft        # draft | in-progress | done | superseded | abandoned; blocked = operational wait, not terminal
created_at: 2026-12-11
completed_at:        # stamped on the transition to status: done
supersedes:          # slug of the superseded spec (when applicable)
depends_on:          # prerequisites, inline list: other-spec, milestone:<roadmap>/<id>, roadmap:<slug>
remediates:          # optional explicit links: spec:slug@defect-fix, finding:rva-<16hex>/F1@revert (never inferred from depends_on)
priority:            # integer >= 0 (lower = higher priority); ordering preference, not a blocker
components: pose-mcp # optional, inline comma-separated list: modules/components touched (e.g. mcp-server, cli) — used by pose_list_specs' `components` filter
task_type: bugfix # optional: feature | bugfix | refactor — a key of taskTypes in .pose/policy/dor.json; selects the sections the Definition of Ready requires (default: defaultTaskType)
surface: minimal # optional: minimal | standard | full (default) — minimal drops Tasks and derivable report sections; `pose specs facts <slug>` derives them
delivers:            # optional typed refs: surface:id, contract:id, capability:id, infrastructure:id, governance:id
---

# Spec: Despacho de revisão no relógio de quem chama

## 1. Intent

### Goal
O planejamento e a preparação de um despacho de revisão (roteamento, plano, guarda de versão do Git, inventário dos stores de gitlink, comparação de bytes do worktree) obedecem ao contexto de quem chama: um grupo cancelado ou um prazo vencido param o trabalho em curso, não só o próximo passo.

### Business value
A rodada 26 achou cinco lugares em que o trabalho continua depois de o grupo ser cancelado ou de o prazo de preparação vencer: a guarda de versão usa um prazo próprio de 10 s, a verificação e a linha de base não recebem o contexto de preparação, o inventário de controles confere o prazo só entre entradas, e roteamento e plano de um membro de grupo rodam sem o contexto do grupo. A comparação de bytes do worktree (autocrlf) também não tem prazo do chamador. Esses achados foram adiados na rodada 26 com motivo próprio; esta spec os reúne para que não fiquem só como follow-ups.

### Constraints
Nenhum contrato público muda; os limites e prazos existentes continuam valendo.

### Non-goals
Mudar a contenção de processos filhos de filtros externos do Git.

## 2. Requirements

- R1: `planReviewDispatch`, `routeDelegateAgent` e `PlanReviewDispatchInGroup` recebem o contexto de quem chama; um grupo cancelado interrompe o membro em planejamento (G43Routing, G43Planning).
- R2: A guarda `RequireGitNeverFetchesContext` usa o relógio de preparação do despacho, não um prazo separado (GL14-GuardClock).
- R3: Verificação, linha de base e inventário de controles dos stores de gitlink usam o mesmo contexto de preparação, inclusive a leitura inicial do diretório e a final (GL14-SetupClock, GL14-ControlClock).
- R4: A comparação de bytes de `WorktreeDivergenceFor` aceita o contexto do chamador e para o processo Git ao vencer (Autocrlf11Clock).

## 3. Technical Plan

### Artifacts

A definir ao iniciar a spec.

## 6. Validation

### Strategy
Cada requisito tem um teste que reprova antes da correção.

## 7. Final Report

### Execution log

- 2026-12-11: aberta como rascunho a partir do rejulgamento por mérito dos follow-ups da rodada 26.
