---
slug: pose-instance-layout-switch
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-layout-migrator, pose-instance-layout-docs-and-scaffold
remediates:
priority: 27
components: pose-mcp
task_type: feature
---

# Spec: Virada do layout 2

## 1. Intent

### Goal

O layout 2 passa a ser o padrão: a trava de prontidão é ligada, o próprio pose-dist migra, a documentação distribuída troca para os caminhos novos, a instância ganha um README por família e o gate de documentação acusa caminho de `.pose/` inexistente.

### Business value

O motor já lê, grava, valida e fecha no layout 2 (cópia migrada do pose-dist e instalação nova, 2026-12-02); falta a virada coordenada, que precisa acontecer numa release só. Herdado de `pose-instance-layout-docs-and-scaffold` (R1, R2, R4).

### Constraints

Depois do lote de revisões em andamento: migrar o pose-dist antes moveria a árvore descrita pelos bundles.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `layoutV2ReadersReady` é verdadeiro sem override; instalações novas nascem no layout 2 e o `pose update` migra.
- R2: O pose-dist migra para o layout 2 num commit próprio, com o journal de realocação, e passa no `index`, no `check --strict` e no `validate`.
- R3: POSE.md (nas duas línguas), templates, skills e AGENTS.md citam caminhos do layout 2, salvo na seção de transição.
- R4: `.pose/README.md` existe no scaffold e descreve cada família e três percursos comuns.
- R5: O gate de documentação acusa caminho de `.pose/` inexistente.
- R6: Uma cópia do Harne8 migra pelo `pose update` e passa nos gates.
- R7: A migração publica, com `layout_version: 2`, `schema_version: 2` no `project.json` e `2` em `.pose/schema-version`, e deixa no caminho antigo de cada diretório movido um arquivo regular com o destino; o motor novo lê os dois esquemas e ignora esses arquivos, e um motor anterior não grava caminhos do layout 1 numa instância migrada: `state init`, `new-adr`, `new-roadmap`, `new-spec`, `index` e `check` param, medido com o motor da base (barreira da ADR `instance-layout-by-purpose`, seção 5, decidida em 2026-12-04).
- R8: `review-private/` e `private-evidence/` ficam onde estão: o plano do migrador os lista como entradas que ficam, e não os recusa como desconhecidos.
- R9: A barreira para motores anteriores cobre também um diretório do layout 1 que não existia na instância: a migração deixa o marcador no caminho antigo mesmo quando nada foi movido dali, e um motor anterior não recria `.pose/adr`, `.pose/roadmaps` nem outro diretório movido; uma instalação nova no layout 2 recebe a mesma barreira, porque o `state init` do v7.4.1 ignora o schema 2 (de `pose-instance-layout-decision`, rodadas 10, 14, 20 e 27; ADR seção 5, emendada em 2026-12-16).
- R10: Antes de ativar a migração, o inventário de consumidores é regenerado com os consumidores de fora do motor (CI em `.github/workflows/ci.yml`, `scripts/bench_governance.py`, scripts e o Conductor do Harne8) e com cada instância, o Harne8 incluído; um consumidor de caminho do layout 1 que não lê pelo resolvedor muda junto (de `pose-instance-layout-decision`, rodadas 10, 14, 20 e 27).

## 3. Technical Plan

R7 e R9 ficam em `internal/pose/layout_barrier.go`: `EnsureLayoutBarrier` grava `schema_version` 2 e `.pose/schema-version`, e põe um arquivo-barreira em cada diretório do layout 1 que o mapa move, sob a trava de escrita, depois que a migração publica o layout 2; é idempotente, e o `pose update` a completa. `MissingLayoutBarrier` cobra de toda instância no layout 2, e a instalação nova a recebe ao declarar o layout (decisão de 2026-12-16: o `state init` do v7.4.1 grava `.pose/state` numa instalação nova sem barreira). `check`, `doctor`, `update` e `install` esperam o esquema do layout. R8 já é do migrador (`layoutRootFixed`). Os demais requisitos vêm depois, na ordem R1, R2, R3–R5, R6, R10.

### Artifacts
- created: pose-mcp/internal/pose/layout_barrier.go
- created: pose-mcp/internal/pose/layout_barrier_test.go
- created: pose-mcp/internal/cli/schema_of_layout_test.go
- modified: pose-mcp/internal/pose/project_file.go
- modified: pose-mcp/internal/pose/project_file_test.go
- modified: pose-mcp/internal/pose/layout_migration.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/doctor.go
- modified: pose-mcp/internal/cli/install.go
- modified: pose-mcp/internal/cli/maintenance.go
- modified: pose-mcp/internal/cli/update_layout.go
- modified: pose-mcp/internal/cli/update_layout_test.go
- modified: pose-mcp/internal/cli/skills_check.go
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- created: .pose/starts/pose-instance-layout-switch.json
- modified: .pose/reports/2026-12-04-instance-layout-inventory.py
- modified: pose-mcp/internal/cli/action_presence_parity_test.go
- modified: pose-mcp/internal/cli/adopt_test.go
- modified: pose-mcp/internal/cli/brownfield_kits_test.go
- modified: pose-mcp/internal/cli/changelog_fill_test.go
- modified: pose-mcp/internal/cli/cli_test.go
- modified: pose-mcp/internal/cli/compat_test.go
- modified: pose-mcp/internal/cli/configuration_review_test.go
- modified: pose-mcp/internal/cli/contribute.go
- modified: pose-mcp/internal/cli/delegate_test.go
- modified: pose-mcp/internal/cli/delegated_review_capability_test.go
- modified: pose-mcp/internal/cli/docs_test.go
- modified: pose-mcp/internal/cli/doctor_instance_config_test.go
- modified: pose-mcp/internal/cli/dora_events.go
- modified: pose-mcp/internal/cli/effects_reported_test.go
- modified: pose-mcp/internal/cli/extension.go
- modified: pose-mcp/internal/cli/extension_locale_test.go
- modified: pose-mcp/internal/cli/extension_test.go
- modified: pose-mcp/internal/cli/fresh_install_health_test.go
- modified: pose-mcp/internal/cli/harness_evidence.go
- modified: pose-mcp/internal/cli/identity_test.go
- modified: pose-mcp/internal/cli/import.go
- modified: pose-mcp/internal/cli/install_locale_identity_test.go
- modified: pose-mcp/internal/cli/knowledge_usage.go
- modified: pose-mcp/internal/cli/lint_delivery_profiles_test.go
- modified: pose-mcp/internal/cli/onboarding_test.go
- modified: pose-mcp/internal/cli/progressive_review_test.go
- modified: pose-mcp/internal/cli/project_file_cli_test.go
- modified: pose-mcp/internal/cli/recurrence_effect.go
- modified: pose-mcp/internal/cli/release_compatibility_test.go
- modified: pose-mcp/internal/cli/report_limitation.go
- modified: pose-mcp/internal/cli/review_closeout_test.go
- modified: pose-mcp/internal/cli/review_convergence_flow_test.go
- modified: pose-mcp/internal/cli/review_convergence_round33_test.go
- modified: pose-mcp/internal/cli/review_policy_adoption_test.go
- modified: pose-mcp/internal/cli/reviewer_independence_round30_test.go
- modified: pose-mcp/internal/cli/reviewer_independence_routing_test.go
- modified: pose-mcp/internal/cli/semantic_suggest.go
- modified: pose-mcp/internal/cli/setup_test.go
- modified: pose-mcp/internal/cli/stack_manifest_test.go
- modified: pose-mcp/internal/cli/stack_seed_test.go
- modified: pose-mcp/internal/cli/update_dryrun_test.go
- modified: pose-mcp/internal/cli/update_preview_composition_test.go
- modified: pose-mcp/internal/cli/update_preview_linux_test.go
- modified: pose-mcp/internal/cli/update_preview_test.go
- modified: pose-mcp/internal/cli/update_reports_delivered_state_test.go
- modified: pose-mcp/internal/cli/upgrade_test.go
- modified: pose-mcp/internal/cli/validation_cost_test.go
- modified: pose-mcp/internal/pose/delegated_review_adoption.go
- modified: pose-mcp/internal/pose/review_attempt_ledger.go
- modified: pose-mcp/internal/pose/testdata/pose_path_literals.json
- created: .pose/reports/2026-12-16-instance-layout-inventory.md
- created: pose-mcp/internal/cli/instance_path_helper_test.go
- created: pose-mcp/internal/cli/instance_paths.go
- modified: .pose/adr/2026-12-02-instance-layout-by-purpose.md
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/install_layout_ready_test.go
- modified: pose-mcp/internal/cli/localization_docs_test.go
- modified: pose-mcp/internal/cli/update_dryrun.go
- modified: pose-mcp/internal/pose/review_subject_classes.go
- created: pose-mcp/internal/cli/path_cmd.go
- created: pose-mcp/internal/cli/path_cmd_test.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/pose/git_snapshot_integrity.go
- modified: pose-mcp/internal/pose/layout_migration_test.go
- modified: examples/demo/record.sh
- modified: tests/e2e/review-bundle/run.sh
- modified: tests/import/migration-guides.sh
- modified: tests/install/run.sh
- modified: tests/journeys/install-and-upgrade.sh
- modified: tests/quickstart/first-governed-loop.sh
- modified: tests/release/compat.sh
- modified: tests/hygiene/temp-cleanup.pins
- modified: .github/workflows/ci.yml
- modified: .github/workflows/security.yml
- modified: .github/workflows/release.yml
- modified: .gitignore
- modified: .gitleaks.toml
- modified: scripts/bench_governance.py
- modified: tests/quickstart/measure-clean-environment.sh
- modified: .pose/project.json
- modified: .pose/schema-version
- modified: .agents/skills/README.md
- modified: .agents/skills/pose-adr/SKILL.md
- modified: .agents/skills/pose-bugfix/SKILL.md
- modified: .agents/skills/pose-doc-update/SKILL.md
- modified: .agents/skills/pose-feature/SKILL.md
- modified: .agents/skills/pose-knowledge/SKILL.md
- modified: .agents/skills/pose-recurrence-escalation/SKILL.md
- modified: .agents/skills/pose-release-closeout/SKILL.md
- modified: .agents/skills/pose-review/SKILL.md
- modified: .agents/skills/pose-spec-closeout/SKILL.md
- modified: .agents/skills/pose-surface-closeout/SKILL.md
- modified: .agents/skills/pose-test-plan/SKILL.md
- modified: .pose/governance/rules/backend-go.md
- modified: .pose/governance/rules/delivery-evidence.md
- modified: .pose/governance/rules/documentation-style.md
- modified: .pose/governance/rules/frontend-react.md
- modified: .pose/governance/rules/knowledge-governance.md
- modified: .pose/governance/rules/security.md
- modified: .pose/governance/templates/changelog-fragment.md
- modified: .pose/governance/templates/spec.md
- modified: .pose/governance/workflows/feature.md
- modified: .pose/governance/workflows/recurrence-escalation.md
- modified: .pose/governance/workflows/review.md
- modified: AGENTS.md
- modified: locales/pt-BR/.agents/skills/README.md
- modified: locales/pt-BR/.agents/skills/pose-adr/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-bugfix/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-doc-update/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-feature/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-knowledge/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-recurrence-escalation/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-release-closeout/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-review/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-spec-closeout/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-surface-closeout/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-test-plan/SKILL.md
- modified: locales/pt-BR/.pose/rules/delivery-evidence.md
- modified: locales/pt-BR/.pose/rules/documentation-style.md
- modified: locales/pt-BR/.pose/rules/knowledge-governance.md
- modified: locales/pt-BR/.pose/rules/security.md
- modified: locales/pt-BR/.pose/templates/changelog-fragment.md
- modified: locales/pt-BR/.pose/templates/spec.md
- modified: locales/pt-BR/.pose/workflows/feature.md
- modified: locales/pt-BR/.pose/workflows/recurrence-escalation.md
- modified: locales/pt-BR/.pose/workflows/review.md
- modified: locales/pt-BR/AGENTS.md
- modified: pose-mcp/internal/cli/suggest_changes_test.go
- modified: pose-mcp/internal/pose/capability_catalog_test.go
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/README.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-adr/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-bugfix/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-doc-update/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-feature/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-knowledge/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-recurrence-escalation/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-release-closeout/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-review/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-spec-closeout/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-surface-closeout/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-test-plan/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.pose/rules/delivery-evidence.md
- modified: pose-mcp/internal/scaffold/dist/.pose/rules/documentation-style.md
- modified: pose-mcp/internal/scaffold/dist/.pose/rules/knowledge-governance.md
- modified: pose-mcp/internal/scaffold/dist/.pose/rules/security.md
- modified: pose-mcp/internal/scaffold/dist/.pose/schema-version
- modified: pose-mcp/internal/scaffold/dist/.pose/templates/changelog-fragment.md
- modified: pose-mcp/internal/scaffold/dist/.pose/templates/spec.md
- modified: pose-mcp/internal/scaffold/dist/.pose/workflows/feature.md
- modified: pose-mcp/internal/scaffold/dist/.pose/workflows/recurrence-escalation.md
- modified: pose-mcp/internal/scaffold/dist/.pose/workflows/review.md
- modified: pose-mcp/internal/scaffold/dist/AGENTS.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/README.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-adr/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-bugfix/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-doc-update/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-feature/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-knowledge/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-recurrence-escalation/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-release-closeout/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-review/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-spec-closeout/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-surface-closeout/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-test-plan/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/rules/delivery-evidence.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/rules/documentation-style.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/rules/knowledge-governance.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/rules/security.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/templates/changelog-fragment.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/templates/spec.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/feature.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/recurrence-escalation.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/review.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/AGENTS.md
- modified: pose-mcp/internal/scaffold/gen/main.go
- modified: pose-mcp/internal/scaffold/scaffold_test.go
- modified: pose-mcp/internal/version/engine_suite_cover_test.go
- modified: pose-mcp/internal/version/release_snapshot_test.go
- created: pose-mcp/internal/scaffold/distsource/distsource.go
- modified: pose-mcp/internal/cli/machinery.go
- modified: pose-mcp/internal/pose/instance_layout.go
- modified: pose-mcp/internal/scaffold/distpolicy/distpolicy.go
- created: .pose/README.md
- created: locales/pt-BR/.pose/README.md
- created: pose-mcp/internal/cli/instance_readme_test.go
- created: pose-mcp/internal/scaffold/dist/.pose/README.md
- created: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/README.md
- modified: pose-mcp/internal/scaffold/locale_coverage_test.go
- modified: docs-site/docs/cli.md
- modified: pose-mcp/internal/cli/docs.go
- modified: pose-mcp/internal/pose/docs.go
- created: pose-mcp/internal/cli/manual_layout_reference_test.go
- created: pose-mcp/internal/pose/docs_pose_path_test.go
- modified: pose-mcp/internal/cli/managed_docs.go
- created: pose-mcp/internal/cli/manual_respell_test.go
- modified: pose-mcp/internal/cli/migrate_dryrun.go
- created: pose-mcp/internal/cli/migrate_layout_stage_test.go
- created: pose-mcp/internal/pose/layout_stage.go
- created: pose-mcp/internal/pose/layout_stage_test.go

## 4. Tasks

- [ ] Completar a spec e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento

## 6. Validation

### Strategy

Cada requisito de código tem um teste que falha sem a mudança e mutantes mortos. R7 se mede também com o motor v7.4.1 numa cópia migrada do pose-dist: `check --strict`, `index`, `new-spec` e `update` param.

### Requirement trace
- R6 [deferred-integration: Harne8 migrates when it adopts this engine (follow-up of Harne8's harne8-pose-layout-consumers); its docs that cite layout-1 paths are respelled then, measured on a copy on 2026-12-16]
- R2 [satisfied] commit:07ebcf7d8
- R5 [satisfied] test:TestCheckDocsFlagsAPosePathThatDoesNotExist test:TestCheckFlagsALayoutOneReferenceInALayoutTwoManual test:TestTheManualMergeRespellsTheInstanceSectionsInTheLayout test:TestUpdateAndReinstallRespellTheInstanceSections
- R4 [satisfied] test:TestTheInstanceReadmeTeachesTheFamiliesAndRoutes test:TestEmbeddedDistMatchesPoseDist
- R3 [satisfied] test:TestSkillsCheckDiscoveryAndBoundedWorkflowFixture test:TestEmbeddedDistMatchesPoseDist test:TestThePreflightComesAtTheSpecCreationDecision
- R1 [satisfied] test:TestAReadyEngineInstallsLayoutTwo test:TestUpdateMigratesTheInstanceLayoutWhenThePlanIsUnambiguous test:TestQuickstartScriptRunsEveryChapter test:TestPathPrintsWhereTheLayoutKeepsAPath
- R7 [satisfied] test:TestTheMigrationLeavesTheBarrierForOlderEngines test:TestTheProjectFileReadsSchemaTwo test:TestUpdateMigratesTheInstanceLayoutWhenThePlanIsUnambiguous test:TestDoctorExpectsTheSchemaOfTheLayout test:TestAReadyEngineInstallsLayoutTwo
- R8 [satisfied] test:TestTheMigrationLeavesTheBarrierForOlderEngines
- R9 [satisfied] test:TestTheMigrationLeavesTheBarrierForOlderEngines test:TestTheBarrierIsCompletedAndLeavesContentAlone
- R10 [satisfied] report:.pose/knowledge/reports/2026-12-16-instance-layout-inventory.md commit:e684d08a9

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.

### Execution log
- 2026-12-16: R7, R9: EnsureLayoutBarrier after the migration publishes layout 2; check, doctor, update and install expect the schema of the layout; update completes a partial barrier. Measured with v7.4.1 on a migrated copy: check, index, new-spec, update, state init, new-adr and new-roadmap stop.
- 2026-12-16: R1, R10 (in progress): direct filesystem readers and writers (import, contribute, report-limitation, DORA events, harness evidence, recurrence, semantic suggest, knowledge usage, doctor bundles, delegation activation, ledger history) and extension targets resolve through the layout; consumer inventory regenerated with pose-dist and Harne8 consumers; cli tests resolve fixture paths. Layout 2 is not yet the default.
- 2026-12-16: barrier for fresh layout-2 installs (ADR §5 amended); update migration keeps project_id and ignores its own writer lock; barrier files classified; index descriptor and dry-run requests named in root's layout; FIFO-safe barrier read; one barrier line in preview and apply. cli/pose/mcpserver pass in default and ready modes; mutants 5/5 killed.
- 2026-12-16: R1 on — layoutV2ReadersReady true by default (override not-ready keeps the old engine); new verb pose path; fresh-install scripts and compat/journeys read through it; close on a fresh layout-2 instance fixed (missing evidence dirs not passed to git, barrier files read physically in the tree snapshot); update names the configuration review in the instance's layout. go test ./... green; install, migration-guides, quickstart, demo and journeys scripts pass; mutants 5/6 killed, the survivor was redundant code, removed. tests/e2e/review-bundle/run.sh fails before this change too (no gate runs it).
- 2026-12-16: temp-cleanup pins refreshed for record.sh, review-bundle e2e, install and compat (no mktemp or EXIT trap changed; gate passes).
- 2026-12-16: R2 — pose-dist migrated with pose migrate layout --apply (plan sha256:6c271c316fbb…, 58 moves recorded in the relocation journal, barrier files left) in commit 07ebcf7d8, which carries no POSE-Spec trailer by decision of 2026-12-16 (with the trailer the change set listed 19k renamed paths: delivery-integrity.json 20.6 MB → 29.9 MB, past the graph cache); CI, security and release workflows, measure-clean-environment, the gitleaks allowlist and bench_governance read the layout-2 paths. R3: POSE.md, AGENTS.md, skills, templates, workflows and rules (EN and pt-BR) cite layout-2 paths, rewritten with the engine's own map; the scaffold generator maps the layout-2 checkout to the layout-1 dist (internal/scaffold/distsource).
- 2026-12-16: references in manuals are checked where the instance's layout keeps them, either spelling; gitleaks finds nothing in the new range (61 findings on origin/main predate this: spec-archive-study digests); go test ./... green; mutants 4/4 killed.
- 2026-12-16: the structural commit 07ebcf7d8 carries the index of its own trailerless history (20.6 MB); hygiene pin of measure-clean-environment renewed (only its report path changed).
- 2026-12-16: R4 — .pose/README.md (EN, pt-BR) is delivered as machinery, so install and update write it in the instance's locale and back up a local edit; mutants 2/2 killed.
- 2026-12-16: publish of R4 failed in validate (TestLocaleCoverage, the review-subject classification tests); .pose/README.md is classified documentation and compared structurally across locales.
- 2026-12-16: R5 — pose docs-check has the rule broken_pose_path (error by default) for a cited .pose/ path that does not exist or is a layout-1 spelling in a layout-2 instance; pose check reports a layout-1 reference in a layout-2 manual with the path the layout keeps it at; mutants 5/6 killed, the surviving one (a redundant YYYY placeholder test) removed.
- 2026-12-16: publish of R5 failed in the upgrade journey (an updated v7.4.1 instance kept layout-1 paths in its instance-owned POSE.md sections, which R5 now flags). Decision of 2026-12-16 (user): pose update and an install over the instance respell, in a layout-2 instance, only the .pose/ paths of the merged manual, which leaves the canonical text unchanged and changes only the instance's sections; they report the count. Mutants 4/4 killed.
- 2026-12-16: R6 on a disposable clone of Harne8 0f1ccfb9 (pose-dist pinned at dec2e64c): pose update migrated it (55 moves, unambiguous plan; AGENTS.md 2 and POSE.md 8 paths respelled). check --strict before and after, same engine and environment: 119 → 134 errors; review closeout 64/64, spec deps 51/51 (no POSE_PROJECT_ROOTS in the copy), delivery contract 1/1 (surface harne8-abm-insights missing in the clone; pose index fails before and after), command reference 1/0, docs broken_pose_path 2/18 — the 16 new are Harne8 docs citing layout-1 paths, which R10 changes. Follow-ups found: git add after the migration renormalized a CRLF report (the migrator could stage renames with the original blobs); pose update does not say the index must be regenerated after the layout migration.
- 2026-12-16: follow-up from R6 fixed — after applying the layout migration, pose update says to regenerate the index and commit it with the migration (TestUpdateMigratesTheInstanceLayoutWhenThePlanIsUnambiguous; mutant killed).
- 2026-12-16: R10 — the pose-dist consumers outside the engine (CI, release and security workflows, bench_governance.py, the clean-environment measurement) changed with R3 (e684d08a9). The Harne8 consumers changed in Harne8 under its spec harne8-pose-layout-consumers (09d9c079, index 2cc24845, pushed to Harne8 main): the Conductor resolves every instance path it reads or writes through the declared layout (internal/poselayout), the scripts and test journeys read through scripts/pose_layout.py with the same map (a test compares it with the Conductor's, and the Conductor's with this engine's layoutV2Map: equal), the ABM reconciliation passes in both layouts, the playwright and sonarqube extensions 0.2.0 write reports in the instance's layout, and CI, the desktop release and .gitignore cover both spellings. Harne8's gitlink stays at dec2e64c by the maintainer's decision: the mirror sync, the migration of the Harne8 instance and the respelling of its docs come with its adoption of this engine.
- 2026-12-16: R10 recorded: pose-dist consumers in R3, Harne8 consumers under harne8-pose-layout-consumers (09d9c079)
- 2026-12-16: follow-up from R6 fixed — pose migrate layout --apply and pose update stage each moved tracked file at its new path with the blob Git has (StageLayoutMoves), so a later git add keeps a file committed with CRLF under core.autocrlf=input (reproduced, then TestTheMigrationStagesItsRenamesWithTheCommittedContent, TestStagingFollowsAnInstanceInASubdirectoryAndSkipsOutsideGit, TestMigrateLayoutApplyStagesTheRenames, TestUpdateMigratesTheInstanceLayoutWhenThePlanIsUnambiguous). Staging is best-effort: a failure is a warning, the migration stays applied. Mutants: 6 killed; the staging after an interrupted migration is resumed by pose update has no test of its own.

2026-12-27 — 07ebcf7d8. 14 testes localizados aprovados. R6 continua pendente de adoção externa. Harne8 permaneceu somente leitura.
