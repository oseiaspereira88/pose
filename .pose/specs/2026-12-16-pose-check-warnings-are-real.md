---
slug: pose-check-warnings-are-real
status: in-progress
created_at: 2026-12-16
completed_at:        # stamped on the transition to status: done
supersedes:          # slug of the superseded spec (when applicable)
depends_on:          # prerequisites, inline list: other-spec, milestone:<roadmap>/<id>, roadmap:<slug>
remediates:          # optional explicit links: spec:slug@defect-fix, finding:rva-<16hex>/F1@revert (never inferred from depends_on)
priority: 1
components: pose-mcp
task_type: bugfix
surface: minimal
delivers:            # optional typed refs: surface:id, contract:id, capability:id, infrastructure:id, governance:id
---

# Spec: Os avisos do pose check dizem só o que pede ação

## 1. Intent

### Goal
O `pose check --strict` do pose-dist passa a avisar só do que pede ação: o fechamento grava o fragmento de changelog que a spec deve, um verbo preenche os que faltam, um merge responde só pelo que ele mesmo muda, um corte abandonado pode ser retirado, e a avaliação de capacidades é refeita.

### Business value
Em 2026-12-15 o `check --strict` dava 155 avisos, e o mantenedor os leu como sujeira:
- 143 eram specs `done` sem fragmento de changelog, porque desde 13/11 o fechamento nativo não grava fragmento e cada spec fechada somava um aviso;
- 8 eram merges de PR sem trailer cujos commits trazidos têm trailer;
- 2 eram a avaliação de capacidades vencida (120 dias, 9.927 commits);
- 1 era o corte v6.3.0, preparado e nunca marcado com tag, que o motor só sabia apontar.

Um aviso que não pede ação esconde o que pede.

### Constraints
- Nenhum aviso some por silêncio: cada um some porque a causa foi resolvida ou registrada.
- Um merge continua respondendo pelo que ele mesmo muda, como uma resolução de conflito.

### Non-goals
Mudar as notas das capacidades: a reavaliação conferiu as lacunas, e nenhuma fechou.

## 2. Requirements

### Functional
- R1: Quando o `pose close` transiciona uma spec que deve fragmento de changelog (concluída desde a adoção da política, sem `changelog: none` e sem fragmento ou changelog publicado que a cubra), grava `.pose/changelogs/unreleased/<slug>.md` com a categoria vinda do `task_type` e o título da spec, no commit do fechamento; um fragmento que a spec já tem fica.
- R2: `pose changelog-fill` lista as specs de que o `pose check` avisa por falta de fragmento e, com `--apply`, grava o fragmento de cada uma, nunca sobre um arquivo existente; o aviso do check nomeia o verbo.
- R3: A auditoria de trailers atribui a um merge só os caminhos que diferem de todos os pais; os commits que ele traz são julgados um a um, e um merge que resolve um conflito numa superfície continua apontado.
- R4: A avaliação de capacidades é refeita: cada lacuna é conferida no código, a data e o commit de base são renovados e um snapshot é gravado no histórico.
- R5: `pose release withdraw --version vX.Y.Z --reason <texto>` registra, ao lado do manifest, que um corte preparado sem tag e sem evento, que a versão do projeto ultrapassou, nunca terá tag; o `pose check` deixa de julgá-lo, e acusa como erro uma retirada sem motivo ou de um corte que depois recebeu tag. O v6.3.0 do pose-dist é retirado.

## 3. Technical Plan

R1 e R2 ficam em `changelog_fill.go`: `specsOwingAFragment` é a regra que o check usava, agora compartilhada; `writeClosedSpecFragment` é chamado por `commitCloseout` antes de ler o worktree, para o fragmento entrar no commit do fechamento. R3 muda `trailerAudit` em `spec_need.go`: o `git log` passa a trazer os pais, e para um merge os caminhos vêm de `git diff-tree --cc`. R4 é o fluxo nativo (`assessment.md` e `pose assess snapshot`). R5 fica em `release_withdraw.go`, com o despacho em `release_lifecycle.go`, que pula no check um corte retirado de forma válida.

### Artifacts
- created: pose-mcp/internal/cli/changelog_fill.go
- created: pose-mcp/internal/cli/changelog_fill_test.go
- created: pose-mcp/internal/cli/release_withdraw.go
- created: pose-mcp/internal/cli/release_withdraw_test.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/cli/close_commit_test.go
- modified: pose-mcp/internal/cli/review_closeout_test.go
- modified: pose-mcp/internal/cli/release_lifecycle.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/usage.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/pose/spec_need.go
- modified: pose-mcp/internal/pose/spec_need_test.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: .pose/capabilities/assessment.md
- modified: .pose/capabilities/history.jsonl
- created: .pose/releases/v6.3.0/withdrawn.json
- created: .pose/starts/pose-check-warnings-are-real.json

## 6. Validation

### Strategy

Cada requisito de código tem um teste que falha sem a mudança e mutantes mortos; R4 e a retirada do v6.3.0 se confirmam pelo `pose check --strict` do pose-dist.

### Requirement trace
- R1 [satisfied] test:TestAClosedSpecGetsItsFragmentOnce test:TestCloseCommitsTheReviewRecordsThenTheCloseout test:TestTheChangelogCategoryFollowsTheTaskType
- R2 [satisfied] test:TestChangelogFillWritesWhatTheCheckWarnsAbout test:TestChangelogFillNeverOverwritesAFile
- R3 [satisfied] test:TestAMergeAnswersOnlyForWhatItChangesItself test:TestSpecTrailerAudit
- R4 [satisfied] test:TestAssessStalenessWarnsByPolicy test:TestAssessEndToEnd
- R5 [satisfied] test:TestAPassedCutCanBeWithdrawnOnce

## 7. Final Report

### Execution log
- 2026-12-16: o mantenedor decidiu "Close gera + backfill" e tratar os outros avisos; R1 a R5 implementados; mutantes r1, r2, c1 a c4 e w1 a w4 mortos
- 2026-12-16: R4: lacunas conferidas com git grep, nenhuma fechada; notas mantidas; o snapshot também limpou a marca de desatualizado de mcp-agent-interop
- 2026-12-16: código de R1, R2, R3 e R5 comitado

### Follow-ups
