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
- R6: A jornada de instalação e atualização, rodada localmente sem `GITHUB_TOKEN` nem `GH_TOKEN`, lista os releases com o token do `gh` autenticado quando há um, sem imprimi-lo; o primeiro publish desta spec parou num `403` do limite anônimo da API.

## 3. Technical Plan

R1 e R2 ficam em `changelog_fill.go`: `specsOwingAFragment` é a regra que o check usava, agora compartilhada; `writeClosedSpecFragment` é chamado por `commitCloseout` antes de ler o worktree, para o fragmento entrar no commit do fechamento. R3 muda `trailerAudit` em `spec_need.go`: o `git log` passa a trazer os pais, e para um merge os caminhos vêm de `git diff-tree --cc`. R4 é o fluxo nativo (`assessment.md` e `pose assess snapshot`). R5 fica em `release_withdraw.go`, com o despacho em `release_lifecycle.go`, que pula no check um corte retirado de forma válida.

### Artifacts
- created: pose-mcp/internal/cli/changelog_fill.go
- created: pose-mcp/internal/cli/changelog_fill_test.go
- created: pose-mcp/internal/cli/release_withdraw.go
- created: pose-mcp/internal/cli/release_withdraw_test.go
- modified: tests/journeys/install-and-upgrade.sh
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
- created: .pose/changelogs/unreleased/pose-abm-authority-fixture-clock.md
- created: .pose/changelogs/unreleased/pose-abm-capability-adoption.md
- created: .pose/changelogs/unreleased/pose-abm-design-basis.md
- created: .pose/changelogs/unreleased/pose-abm-governance-outcomes.md
- created: .pose/changelogs/unreleased/pose-abm-remediation-lineage.md
- created: .pose/changelogs/unreleased/pose-abm-review-authority.md
- created: .pose/changelogs/unreleased/pose-abm-review-tool-deferred-without-delivery.md
- created: .pose/changelogs/unreleased/pose-abm-structural-delta.md
- created: .pose/changelogs/unreleased/pose-abm-subject-evidence.md
- created: .pose/changelogs/unreleased/pose-activity-events-journal.md
- created: .pose/changelogs/unreleased/pose-activity-sink-delivery.md
- created: .pose/changelogs/unreleased/pose-adopt-request-shows-what-it-sets.md
- created: .pose/changelogs/unreleased/pose-agy-smoke-test.md
- created: .pose/changelogs/unreleased/pose-approval-outlives-other-specs-changes.md
- created: .pose/changelogs/unreleased/pose-assess-leaves-sealed-checkouts-alone.md
- created: .pose/changelogs/unreleased/pose-attribution-follows-head.md
- created: .pose/changelogs/unreleased/pose-canonical-positioning.md
- created: .pose/changelogs/unreleased/pose-check-index-regression-reads-structured-severity.md
- created: .pose/changelogs/unreleased/pose-check-qualified-roadmap-members.md
- created: .pose/changelogs/unreleased/pose-check-shares-the-federated-material.md
- created: .pose/changelogs/unreleased/pose-check-strict-remaining-cost-measured.md
- created: .pose/changelogs/unreleased/pose-check-workers-fit-memory.md
- created: .pose/changelogs/unreleased/pose-claude-usage-limit-interrupts-the-run.md
- created: .pose/changelogs/unreleased/pose-cli-main-takes-working-directory.md
- created: .pose/changelogs/unreleased/pose-cli-test-wall-time.md
- created: .pose/changelogs/unreleased/pose-close-orders-the-batch-records.md
- created: .pose/changelogs/unreleased/pose-closed-scope-stands-over-a-moved-federated-pin.md
- created: .pose/changelogs/unreleased/pose-closeout-read-view-covers-the-federated-corpus.md
- created: .pose/changelogs/unreleased/pose-closeout-read-view-covers-the-ledger-growth.md
- created: .pose/changelogs/unreleased/pose-closeout-verdict-reused-by-input-digest.md
- created: .pose/changelogs/unreleased/pose-code-cites-the-specs-that-delivered-it.md
- created: .pose/changelogs/unreleased/pose-codex-limit-reset-is-read.md
- created: .pose/changelogs/unreleased/pose-community-contribution-surfaces.md
- created: .pose/changelogs/unreleased/pose-delegate-resume-overrides-a-stale-reset.md
- created: .pose/changelogs/unreleased/pose-delegated-review-completion-signal.md
- created: .pose/changelogs/unreleased/pose-delegation-marker-stop-joins-heartbeat.md
- created: .pose/changelogs/unreleased/pose-delegation-result-before-marker.md
- created: .pose/changelogs/unreleased/pose-delivery-contracts-wait-localized.md
- created: .pose/changelogs/unreleased/pose-dispatch-git-guard-is-scoped.md
- created: .pose/changelogs/unreleased/pose-dist-adopts-spec-authority-transfer.md
- created: .pose/changelogs/unreleased/pose-docs-canonical-route.md
- created: .pose/changelogs/unreleased/pose-doctor-asks-every-closeout-in-one-operation.md
- created: .pose/changelogs/unreleased/pose-doctor-recommends-the-commit-graph.md
- created: .pose/changelogs/unreleased/pose-engine-diagnoses-operating-pitfalls.md
- created: .pose/changelogs/unreleased/pose-federated-external-milestone-members.md
- created: .pose/changelogs/unreleased/pose-federated-proof-reads-each-input-once.md
- created: .pose/changelogs/unreleased/pose-federated-source-proof-is-computed-once-per-operation.md
- created: .pose/changelogs/unreleased/pose-first-governed-loop-quickstart.md
- created: .pose/changelogs/unreleased/pose-follow-ups-judged-on-merit.md
- created: .pose/changelogs/unreleased/pose-git-snapshot-budget-scales-with-the-tree.md
- created: .pose/changelogs/unreleased/pose-governance-git-reads-untranslated.md
- created: .pose/changelogs/unreleased/pose-hooks-delegate-to-the-instance-runner.md
- created: .pose/changelogs/unreleased/pose-index-batched-reads-keep-the-individual-allowance.md
- created: .pose/changelogs/unreleased/pose-index-batches-trailer-commit-reads.md
- created: .pose/changelogs/unreleased/pose-index-material-does-not-ask-closeout.md
- created: .pose/changelogs/unreleased/pose-index-material-is-kept-per-repository-state.md
- created: .pose/changelogs/unreleased/pose-index-streamed-budget-follows-history.md
- created: .pose/changelogs/unreleased/pose-index-streams-each-commit-once.md
- created: .pose/changelogs/unreleased/pose-instance-cache-family.md
- created: .pose/changelogs/unreleased/pose-instance-io-is-bound-to-the-checked-object.md
- created: .pose/changelogs/unreleased/pose-instance-layout-decision.md
- created: .pose/changelogs/unreleased/pose-instance-layout-docs-and-scaffold.md
- created: .pose/changelogs/unreleased/pose-instance-layout-migrator.md
- created: .pose/changelogs/unreleased/pose-instance-path-resolver.md
- created: .pose/changelogs/unreleased/pose-instance-relocation-journal.md
- created: .pose/changelogs/unreleased/pose-inventory-reads-share-one-allowance.md
- created: .pose/changelogs/unreleased/pose-knowledge-archive-records-its-moves.md
- created: .pose/changelogs/unreleased/pose-launch-proof-demo.md
- created: .pose/changelogs/unreleased/pose-lint-spec-reads-what-its-gates-read.md
- created: .pose/changelogs/unreleased/pose-lint-spec-validates-delivery-profiles.md
- created: .pose/changelogs/unreleased/pose-machine-use-settings.md
- created: .pose/changelogs/unreleased/pose-module-metadata-typed-fields-keep-string-readers.md
- created: .pose/changelogs/unreleased/pose-open-backlog-reconciliation.md
- created: .pose/changelogs/unreleased/pose-operator-scripts-become-verbs.md
- created: .pose/changelogs/unreleased/pose-parallel-spec-execution.md
- created: .pose/changelogs/unreleased/pose-patch-rendering-full-index.md
- created: .pose/changelogs/unreleased/pose-public-claims-contract.md
- created: .pose/changelogs/unreleased/pose-read-view-audit-repeats-a-read-under-its-own-time.md
- created: .pose/changelogs/unreleased/pose-read-view-streamed-object-digests.md
- created: .pose/changelogs/unreleased/pose-readme-evaluation-path.md
- created: .pose/changelogs/unreleased/pose-ready-check-refuses-duplicate-trace.md
- created: .pose/changelogs/unreleased/pose-reclaims-its-own-leftovers.md
- created: .pose/changelogs/unreleased/pose-release-recovery-verification.md
- created: .pose/changelogs/unreleased/pose-release-security-gate-integrity.md
- created: .pose/changelogs/unreleased/pose-residuals-after-2026-11-28.md
- created: .pose/changelogs/unreleased/pose-review-approval-carries-over-other-scopes-changes.md
- created: .pose/changelogs/unreleased/pose-review-batch-asks-a-disposition-per-follow-up.md
- created: .pose/changelogs/unreleased/pose-review-batch-finish-regenerates-indexes.md
- created: .pose/changelogs/unreleased/pose-review-batch-groups-fit-the-workers.md
- created: .pose/changelogs/unreleased/pose-review-batch-parallelism-follows-its-groups.md
- created: .pose/changelogs/unreleased/pose-review-batch-prepare-reuses-and-parallelizes.md
- created: .pose/changelogs/unreleased/pose-review-batch-prepares-in-a-worktree.md
- created: .pose/changelogs/unreleased/pose-review-batch-retries-an-unengaged-run.md
- created: .pose/changelogs/unreleased/pose-review-batch-runs-and-closes.md
- created: .pose/changelogs/unreleased/pose-review-batch-runs-groups-in-parallel.md
- created: .pose/changelogs/unreleased/pose-review-batch-seals-only-closable-specs.md
- created: .pose/changelogs/unreleased/pose-review-brief-18-names-the-refusal-cause.md
- created: .pose/changelogs/unreleased/pose-review-brief-20-looks-before-it-stops.md
- created: .pose/changelogs/unreleased/pose-review-brief-lists-judged-follow-ups.md
- created: .pose/changelogs/unreleased/pose-review-bundle-classifies-transfer-records.md
- created: .pose/changelogs/unreleased/pose-review-cleanup-removes-go-build-leftovers.md
- created: .pose/changelogs/unreleased/pose-review-conclude-ignores-unrelated-local-edits.md
- created: .pose/changelogs/unreleased/pose-review-continuation-keeps-its-purpose.md
- created: .pose/changelogs/unreleased/pose-review-convergence-is-policy.md
- created: .pose/changelogs/unreleased/pose-review-convergence-rule-in-the-flow.md
- created: .pose/changelogs/unreleased/pose-review-declared-limits-followups.md
- created: .pose/changelogs/unreleased/pose-review-declared-limits-residuals.md
- created: .pose/changelogs/unreleased/pose-review-declared-threat-model.md
- created: .pose/changelogs/unreleased/pose-review-dispatch-materializes-sealed-gitlinks.md
- created: .pose/changelogs/unreleased/pose-review-group-stops-at-the-usage-limit.md
- created: .pose/changelogs/unreleased/pose-review-groups-share-a-session.md
- created: .pose/changelogs/unreleased/pose-review-guard-reads-the-integrity-graph-in-place.md
- created: .pose/changelogs/unreleased/pose-review-ledger-is-read-once-per-operation.md
- created: .pose/changelogs/unreleased/pose-review-ledger-read-budget-scales.md
- created: .pose/changelogs/unreleased/pose-review-readiness-before-seal.md
- created: .pose/changelogs/unreleased/pose-review-resume-keeps-the-sealed-checkout.md
- created: .pose/changelogs/unreleased/pose-review-resume-residuals.md
- created: .pose/changelogs/unreleased/pose-review-resume-runtime-dir-followups.md
- created: .pose/changelogs/unreleased/pose-review-resumes-an-unengaged-session.md
- created: .pose/changelogs/unreleased/pose-review-run-reaps-lingering-reviewer-processes.md
- created: .pose/changelogs/unreleased/pose-review-scope-reads-its-own-transcripts.md
- created: .pose/changelogs/unreleased/pose-review-subject-includes-its-index.md
- created: .pose/changelogs/unreleased/pose-review-validate-answered-by-sealed-results.md
- created: .pose/changelogs/unreleased/pose-reviewer-independence-levels.md
- created: .pose/changelogs/unreleased/pose-run-verification-pins-brief-inputs.md
- created: .pose/changelogs/unreleased/pose-sdd-migration-acquisition.md
- created: .pose/changelogs/unreleased/pose-settings-and-deferred-gates-mode.md
- created: .pose/changelogs/unreleased/pose-settings-reference-page.md
- created: .pose/changelogs/unreleased/pose-signed-encodings-decode-strictly.md
- created: .pose/changelogs/unreleased/pose-spec-need-is-measured.md
- created: .pose/changelogs/unreleased/pose-spec-transfer-completion-and-references.md
- created: .pose/changelogs/unreleased/pose-strict-json-readers-require-the-end.md
- created: .pose/changelogs/unreleased/pose-validate-carries-unchanged-checks.md
- created: .pose/changelogs/unreleased/pose-validate-carry-report-and-closeout-coverage.md
- created: .pose/changelogs/unreleased/pose-validate-index-reads-residuals.md
- created: .pose/changelogs/unreleased/pose-validate-read-only-index-followups.md
- created: .pose/changelogs/unreleased/pose-validate-reads-leave-the-index-alone.md
- created: .pose/changelogs/unreleased/pose-validate-scope-runs-critical-modules.md
- created: .pose/changelogs/unreleased/pose-validation-and-review-cost-less.md
- created: .pose/changelogs/unreleased/pose-validation-evidence-material-binding.md
- created: .pose/changelogs/unreleased/pose-validation-matrix-dead-test-patterns.md
- created: .pose/changelogs/unreleased/pose-worktree-check-ignores-personal-autocrlf.md
- created: .pose/changelogs/unreleased/test-git-ignores-an-inherited-repository.md

## 6. Validation

### Strategy

Cada requisito de código tem um teste que falha sem a mudança e mutantes mortos; R4 e a retirada do v6.3.0 se confirmam pelo `pose check --strict` do pose-dist.

### Requirement trace
- R1 [satisfied] test:TestAClosedSpecGetsItsFragmentOnce test:TestCloseCommitsTheReviewRecordsThenTheCloseout test:TestTheChangelogCategoryFollowsTheTaskType
- R2 [satisfied] test:TestChangelogFillWritesWhatTheCheckWarnsAbout test:TestChangelogFillNeverOverwritesAFile
- R3 [satisfied] test:TestAMergeAnswersOnlyForWhatItChangesItself test:TestSpecTrailerAudit
- R4 [satisfied] test:TestAssessStalenessWarnsByPolicy test:TestAssessEndToEnd
- R5 [satisfied] test:TestAPassedCutCanBeWithdrawnOnce test:TestAWithdrawalIsReadToItsEnd test:TestStrictJSONReadersRequireTheEnd
- R6 [satisfied] test:TestJourneysInstallAndUpgradeFromThePublishedRelease

## 7. Final Report

### Execution log
- 2026-12-16: o mantenedor decidiu "Close gera + backfill" e tratar os outros avisos; R1 a R5 implementados; mutantes r1, r2, c1 a c4 e w1 a w4 mortos
- 2026-12-16: R4: lacunas conferidas com git grep, nenhuma fechada; notas mantidas; o snapshot também limpou a marca de desatualizado de mcp-agent-interop
- 2026-12-16: código de R1, R2, R3 e R5 comitado
- 2026-12-16: R4 e a retirada do v6.3.0 aplicadas; 143 fragmentos gravados por pose changelog-fill --apply
- 2026-12-16: o primeiro publish nomeou as falhas e guardou a saída em validation.log: o leitor da retirada fugia do DecodeStrictJSON, e a jornada caiu no limite anônimo da API (403); corrigidos sem rodar os pacotes de novo

### Follow-ups
