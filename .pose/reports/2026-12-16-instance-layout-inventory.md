# Inventário das instâncias `.pose/` (layout de propósito)

Gerado por `python3 -I .pose/reports/2026-12-04-instance-layout-inventory.py <motor> pose-dist=<raiz> harne8=<raiz> fresh=<raiz> consumers:pose-dist=<raiz> consumers:harne8=<raiz>`.

Revisões medidas: motor `a970a2b342e130d720764789440652042af84e21`; pose-dist `a970a2b342e130d720764789440652042af84e21`; harne8 `0f1ccfb991469e806c83a19e5dde20a05fdd8472`; fresh `fora do Git ou ilegível`. Para a instalação nova, registre também a versão do binário que a criou (`pose version`).

A instalação nova foi criada por `pose init --skip-mcp` com o motor da revisão acima (layout 1, porque a ativação do R1 ainda não foi feita).

## Famílias

| Família | Autoridade | Sigilo | Retenção |
|---|---|---|---|
| `project` | intenção e decisões do projeto (autoria humana ou de agente) | público-interno | permanente; specs done arquivadas |
| `governance` | regras e entradas editadas pelo operador | público-interno | permanente |
| `execution` | estado retomável de trabalho em curso | interno | até a resolução; depois histórico |
| `evidence` | prova selada, append-only | interno (review-private: confidencial) | permanente |
| `delivery` | preparação e prova de entregas | público-interno | por release |
| `knowledge` | memória entre sessões e relatórios | público-interno | expira pelo frontmatter |
| `index` | projeção derivada, publicada por geração | público-interno | substituída a cada geração |
| `cache` | nenhuma: reconstruível | local, não versionado | descartável |
| `root` | ponto fixo de descoberta | público | permanente |

## Entradas por instância

A última coluna lista, sem corte, os arquivos do motor, do comando, dos scripts, dos testes de release e dos workflows de CI que citam o caminho entre aspas, com ou sem `.pose/`, ou, para uma entrada aninhada, o último segmento num arquivo que também cita o pai. Ela não separa leitores de escritores, porque as escritas passam por variáveis, e não lista consumidores que chegam ao caminho só pelo resolvedor de layout.

| Entrada (layout 1) | Destino (layout 2) | pose-dist | harne8 | fresh | Leitores e escritores no motor |
|---|---|---|---|---|---|
| `LICENSE` | `.pose/LICENSE` | 1 arq., 11 KiB | 1 arq., 11 KiB | 1 arq., 11 KiB | `pose-mcp/internal/cli/install.go`, `pose-mcp/internal/pose/layout_migration.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go` |
| `NOTICE` | `.pose/NOTICE` | 1 arq., 0 KiB | 1 arq., 0 KiB | 1 arq., 0 KiB | `pose-mcp/internal/cli/install.go`, `pose-mcp/internal/pose/layout_migration.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go` |
| `actions` | `.pose/execution/actions` | 10 arq., 18 KiB | 12 arq., 19 KiB | — | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/policy_keys.go`, `pose-mcp/internal/cli/update_dryrun.go`, `pose-mcp/internal/pose/action_request.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `adr` | `.pose/project/adr` | 118 arq., 581 KiB | 44 arq., 154 KiB | 0 arq., 0 KiB | `pose-mcp/internal/cli/init.go`, `pose-mcp/internal/cli/lintspec.go`, `pose-mcp/internal/cli/scaffold.go`, `pose-mcp/internal/cli/state_providers.go`, `pose-mcp/internal/pose/closeout_adr_associations.go`, `pose-mcp/internal/pose/design_basis.go`, `pose-mcp/internal/pose/design_delta.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/pointers.go`, `pose-mcp/internal/pose/premise_validity.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `archive` | `.pose/project/archive` | — | 8 arq., 45 KiB | — | `pose-mcp/internal/cli/extension_catalog.go`, `pose-mcp/internal/cli/knowledge_usage.go`, `pose-mcp/internal/cli/maintenance.go`, `pose-mcp/internal/cli/release_lifecycle.go`, `pose-mcp/internal/pose/delegation_policy.go`, `pose-mcp/internal/pose/delivery_surface.go`, `pose-mcp/internal/pose/instance_layout.go`, `tests/release/verify-negative.sh` |
| `assessments` | `.pose/project/assessments` | 8 arq., 29 KiB | 37 arq., 72 KiB | 0 arq., 0 KiB | `pose-mcp/internal/cli/closeout_plan.go`, `pose-mcp/internal/cli/init.go`, `pose-mcp/internal/mcpserver/server.go`, `pose-mcp/internal/pose/assessment_freshness.go`, `pose-mcp/internal/pose/design_basis.go`, `pose-mcp/internal/pose/discovery.go`, `pose-mcp/internal/pose/git_snapshot_integrity.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/integration.go`, `pose-mcp/internal/pose/material_binding.go`, `pose-mcp/internal/pose/obligation_projection.go`, `pose-mcp/internal/pose/readiness_phases.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/pose/techdebt.go` |
| `audit-redaction.yaml` | `.pose/governance/audit-redaction.yaml` | — | 1 arq., 2 KiB | — | `pose-mcp/internal/pose/instance_layout.go` |
| `bin` | `.pose/cache/bin` | — | 46005 arq., 3042599 KiB | — | `pose-mcp/internal/pose/instance_layout.go` |
| `cache` | `.pose/cache` | 5 arq., 677 KiB | — | — | `pose-mcp/internal/cli/closeout_verdict_cache.go`, `pose-mcp/internal/cli/trailer_patch_digest_cache.go`, `pose-mcp/internal/pose/delivery_surface.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/layout_migration.go`, `pose-mcp/internal/pose/review_plan.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `capabilities` | `.pose/project/capabilities` | 2 arq., 17 KiB | 2 arq., 11 KiB | — | `pose-mcp/internal/cli/capability_triggers.go`, `pose-mcp/internal/cli/setup.go`, `pose-mcp/internal/cli/skills_check.go`, `pose-mcp/internal/mcpserver/server.go`, `pose-mcp/internal/pose/capabilities.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/obligation_projection.go`, `pose-mcp/internal/pose/review_adapter_containment.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `changelogs` | `.pose/project/changelogs` | 637 arq., 441 KiB | 207 arq., 92 KiB | 0 arq., 0 KiB | `pose-mcp/internal/cli/changelog_fill.go`, `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/closeout_plan.go`, `pose-mcp/internal/cli/init.go`, `pose-mcp/internal/cli/maintenance.go`, `pose-mcp/internal/cli/release_lifecycle.go`, `pose-mcp/internal/pose/changelogs.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/release_archive.go`, `pose-mcp/internal/pose/release_candidate.go`, `pose-mcp/internal/pose/release_claimed_fragments.go`, `pose-mcp/internal/pose/release_lifecycle.go`, `pose-mcp/internal/pose/release_manifest_integrity.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `closeout-plans` | `.pose/execution/closeout-plans` | 2 arq., 0 KiB | — | — | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/close_commit.go`, `pose-mcp/internal/cli/closeout_plan.go`, `pose-mcp/internal/cli/review_batch.go`, `pose-mcp/internal/pose/closeout_plan.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `contributions` | `.pose/knowledge/contributions` | 1 arq., 0 KiB | — | — | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/contribute.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `docs-review.jsonl` | `.pose/evidence/docs-review.jsonl` | — | 1 arq., 26 KiB | — | `pose-mcp/internal/pose/docs_review.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `docs.json` | `.pose/governance/docs.json` | — | 1 arq., 16 KiB | — | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/policy_keys.go`, `pose-mcp/internal/pose/docs.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/obligation_projection.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `feedback` | `.pose/knowledge/feedback` | 2 arq., 2 KiB | 5 arq., 22 KiB | 0 arq., 0 KiB | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/cli.go`, `pose-mcp/internal/cli/init.go`, `pose-mcp/internal/cli/report_limitation.go`, `pose-mcp/internal/cli/usage.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `indexes/delivery-integrity.json` | `.pose/index/delivery-integrity.json` | 1 arq., 20035 KiB | 1 arq., 2137 KiB | 1 arq., 4 KiB | `pose-mcp/internal/cli/artifact_integrity.go`, `pose-mcp/internal/cli/index.go`, `pose-mcp/internal/cli/index_generation_build.go`, `pose-mcp/internal/cli/review_closeout.go`, `pose-mcp/internal/cli/stack_seed.go`, `pose-mcp/internal/pose/index_generation.go`, `pose-mcp/internal/pose/review_plan.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/pose/spec_facts.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go`, `scripts/bench_governance.py` |
| `indexes/extensions.lock.json` | `.pose/governance/extensions.lock.json` | 1 arq., 1 KiB | 1 arq., 2 KiB | 1 arq., 0 KiB | `pose-mcp/internal/cli/doctor.go`, `pose-mcp/internal/cli/extension.go`, `pose-mcp/internal/pose/extensions.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go` |
| `indexes/generation.json` | `.pose/index/generation.json` | 1 arq., 2 KiB | 1 arq., 2 KiB | 1 arq., 2 KiB | `pose-mcp/internal/cli/artifact_integrity.go`, `pose-mcp/internal/cli/closeout_verdict_cache.go`, `pose-mcp/internal/mcpserver/pagination.go`, `pose-mcp/internal/pose/index_generation.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go`, `scripts/bench_governance.py` |
| `indexes/generations` | `.pose/index/generations` | 7 arq., 22708 KiB | 21 arq., 12100 KiB | 14 arq., 5 KiB | `pose-mcp/internal/mcpserver/pagination.go`, `pose-mcp/internal/pose/closeout_plan.go`, `pose-mcp/internal/pose/index_generation.go` |
| `indexes/module-metadata.json` | `.pose/governance/module-metadata.json` | 1 arq., 0 KiB | 1 arq., 3 KiB | 1 arq., 0 KiB | `pose-mcp/internal/cli/doctor.go`, `pose-mcp/internal/cli/index.go`, `pose-mcp/internal/cli/index_generation_build.go`, `pose-mcp/internal/cli/stack_seed.go`, `pose-mcp/internal/cli/validate_carry.go`, `pose-mcp/internal/cli/validate_scope.go`, `pose-mcp/internal/pose/delivery_surface.go`, `pose-mcp/internal/pose/design_delta.go`, `pose-mcp/internal/pose/discovery.go`, `pose-mcp/internal/pose/index_generation.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_plan.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go` |
| `indexes/packages.json` | `.pose/index/packages.json` | 1 arq., 1 KiB | 1 arq., 5 KiB | 1 arq., 0 KiB | `pose-mcp/internal/cli/index_generation_build.go`, `pose-mcp/internal/cli/stack_seed.go`, `pose-mcp/internal/pose/index_generation.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go`, `scripts/bench_governance.py` |
| `indexes/releases.json` | `.pose/index/releases.json` | 1 arq., 1382 KiB | 1 arq., 131 KiB | 1 arq., 0 KiB | `pose-mcp/internal/cli/index_generation_build.go`, `pose-mcp/internal/cli/stack_seed.go`, `pose-mcp/internal/pose/index_generation.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go`, `scripts/bench_governance.py` |
| `indexes/repo-map.json` | `.pose/index/repo-map.json` | 1 arq., 2 KiB | 1 arq., 10 KiB | 1 arq., 0 KiB | `pose-mcp/internal/cli/index_generation_build.go`, `pose-mcp/internal/cli/stack_seed.go`, `pose-mcp/internal/cli/suggest.go`, `pose-mcp/internal/pose/index_generation.go`, `pose-mcp/internal/pose/review_plan.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go`, `scripts/bench_governance.py` |
| `indexes/roadmaps.json` | `.pose/index/roadmaps.json` | 1 arq., 754 KiB | 1 arq., 1387 KiB | 1 arq., 0 KiB | `pose-mcp/internal/cli/index_generation_build.go`, `pose-mcp/internal/cli/stack_seed.go`, `pose-mcp/internal/pose/index_generation.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go`, `scripts/bench_governance.py` |
| `indexes/services.json` | `.pose/index/services.json` | 1 arq., 0 KiB | 1 arq., 0 KiB | 1 arq., 0 KiB | `pose-mcp/internal/cli/index_generation_build.go`, `pose-mcp/internal/cli/stack_seed.go`, `pose-mcp/internal/pose/index_generation.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go`, `scripts/bench_governance.py` |
| `indexes/spec-graph.json` | `.pose/index/spec-graph.json` | 1 arq., 862 KiB | 1 arq., 481 KiB | 1 arq., 0 KiB | `pose-mcp/internal/cli/doctor.go`, `pose-mcp/internal/cli/index_generation_build.go`, `pose-mcp/internal/cli/stack_seed.go`, `pose-mcp/internal/pose/index_generation.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go`, `scripts/bench_governance.py` |
| `indexes/task-map.json` | `.pose/index/task-map.json` | 1 arq., 7 KiB | 1 arq., 5 KiB | 1 arq., 7 KiB | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/suggest.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `indexes/validation-matrix.json` | `.pose/governance/validation-matrix.json` | 1 arq., 110 KiB | 1 arq., 20 KiB | 1 arq., 4 KiB | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/doctor.go`, `pose-mcp/internal/cli/surface_check.go`, `pose-mcp/internal/cli/validate.go`, `pose-mcp/internal/cli/wizard.go`, `pose-mcp/internal/mcpserver/validate_orchestration.go`, `pose-mcp/internal/pose/assessment_freshness.go`, `pose-mcp/internal/pose/design_delta.go`, `pose-mcp/internal/pose/federated_acceptance.go`, `pose-mcp/internal/pose/index_generation.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/material_binding.go`, `pose-mcp/internal/pose/review_bundle.go`, `pose-mcp/internal/pose/review_plan.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/pose/test_catalog.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go` |
| `investigations` | `.pose/execution/investigations` | 2 arq., 5 KiB | 5 arq., 21 KiB | — | `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/obligation_projection.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `knowledge` | `.pose/knowledge` | 31 arq., 142 KiB | 19 arq., 108 KiB | 0 arq., 0 KiB | `pose-mcp/internal/cli/init.go`, `pose-mcp/internal/cli/knowledge_usage.go`, `pose-mcp/internal/cli/maintenance.go`, `pose-mcp/internal/cli/scaffold.go`, `pose-mcp/internal/cli/semantic_suggest.go`, `pose-mcp/internal/pose/design_basis.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/knowledge.go`, `pose-mcp/internal/pose/layout_migration.go`, `pose-mcp/internal/pose/obligation.go`, `pose-mcp/internal/pose/pointers.go`, `pose-mcp/internal/pose/premise_validity.go`, `pose-mcp/internal/pose/review_plan.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `parity` | `.pose/evidence/parity` | 1 arq., 6 KiB | — | — | `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `policy` | `.pose/governance/policy` | 13 arq., 33 KiB | 21 arq., 31 KiB | 11 arq., 7 KiB | `pose-mcp/internal/cli/assess.go`, `pose-mcp/internal/cli/capability_triggers.go`, `pose-mcp/internal/cli/changelog_fill.go`, `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/closeout_verdict_cache.go`, `pose-mcp/internal/cli/delegate.go`, `pose-mcp/internal/cli/docs_review.go`, `pose-mcp/internal/cli/doctor.go`, `pose-mcp/internal/cli/init.go`, `pose-mcp/internal/cli/init_delegation.go`, `pose-mcp/internal/cli/install.go`, `pose-mcp/internal/cli/maintenance.go`, `pose-mcp/internal/cli/release_lifecycle.go`, `pose-mcp/internal/cli/settings_cmd.go`, `pose-mcp/internal/cli/stack_seed.go`, `pose-mcp/internal/pose/action_resolution.go`, `pose-mcp/internal/pose/agent_project_context.go`, `pose-mcp/internal/pose/artifact_ref.go`, `pose-mcp/internal/pose/capability_catalog.go`, `pose-mcp/internal/pose/changelog_policy.go`, `pose-mcp/internal/pose/closeout_plan.go`, `pose-mcp/internal/pose/delegated_review_adoption.go`, `pose-mcp/internal/pose/delegated_review_request.go`, `pose-mcp/internal/pose/delegation_handoff.go`, `pose-mcp/internal/pose/delegation_policy.go`, `pose-mcp/internal/pose/delegation_routing.go`, `pose-mcp/internal/pose/delivery_integrity.go`, `pose-mcp/internal/pose/delivery_surface.go`, `pose-mcp/internal/pose/design_delta.go`, `pose-mcp/internal/pose/dor_policy.go`, `pose-mcp/internal/pose/federated_acceptance.go`, `pose-mcp/internal/pose/index_generation.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/legacy_inventory.go`, `pose-mcp/internal/pose/obligation_projection.go`, `pose-mcp/internal/pose/principal_keys.go`, `pose-mcp/internal/pose/release_candidate.go`, `pose-mcp/internal/pose/release_lifecycle.go`, `pose-mcp/internal/pose/release_manifest_integrity.go`, `pose-mcp/internal/pose/review_bands.go`, `pose-mcp/internal/pose/review_bundle.go`, `pose-mcp/internal/pose/review_closeout.go`, `pose-mcp/internal/pose/review_dispatch.go`, `pose-mcp/internal/pose/review_policy_baseline.go`, `pose-mcp/internal/pose/review_run_provenance.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/pose/settings.go`, `pose-mcp/internal/pose/state.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go` |
| `project.json` | `.pose/project.json` | 1 arq., 0 KiB | 1 arq., 0 KiB | 1 arq., 0 KiB | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/install.go`, `pose-mcp/internal/cli/update_layout.go`, `pose-mcp/internal/pose/delegated_review_adoption.go`, `pose-mcp/internal/pose/delivery_surface.go`, `pose-mcp/internal/pose/design_delta.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/layout_barrier.go`, `pose-mcp/internal/pose/layout_migration.go`, `pose-mcp/internal/pose/project_file.go`, `pose-mcp/internal/pose/relocation_journal.go`, `pose-mcp/internal/pose/review_run_provenance.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `public` | `.pose/delivery/public` | 1 arq., 6 KiB | 1 arq., 2 KiB | — | `pose-mcp/internal/cli/publicclaims.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `releases` | `.pose/delivery/releases` | 262 arq., 1121 KiB | — | — | `.github/workflows/release.yml`, `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/publicclaims.go`, `pose-mcp/internal/cli/release_lifecycle.go`, `pose-mcp/internal/cli/release_withdraw.go`, `pose-mcp/internal/pose/changelogs.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/obligation_projection.go`, `pose-mcp/internal/pose/release_archive.go`, `pose-mcp/internal/pose/release_lifecycle.go`, `pose-mcp/internal/pose/release_manifest_integrity.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go` |
| `relocations` | `.pose/project/relocations` | 18 arq., 7 KiB | — | — | `pose-mcp/internal/pose/delivery_integrity.go`, `pose-mcp/internal/pose/index_generation.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/layout_migration.go`, `pose-mcp/internal/pose/relocation_journal.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `reports` | `.pose/knowledge/reports` | 560 arq., 7741 KiB | 312 arq., 3252 KiB | 0 arq., 0 KiB | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/closeout_plan.go`, `pose-mcp/internal/cli/harness_evidence.go`, `pose-mcp/internal/cli/historycheck.go`, `pose-mcp/internal/cli/init.go`, `pose-mcp/internal/cli/insights.go`, `pose-mcp/internal/cli/maintenance.go`, `pose-mcp/internal/cli/portfolio_projection.go`, `pose-mcp/internal/cli/recurrence_effect.go`, `pose-mcp/internal/cli/release_lifecycle.go`, `pose-mcp/internal/cli/report.go`, `pose-mcp/internal/cli/semantic_suggest.go`, `pose-mcp/internal/cli/state_providers.go`, `pose-mcp/internal/mcpserver/server.go`, `pose-mcp/internal/pose/design_basis.go`, `pose-mcp/internal/pose/governance_outcomes.go`, `pose-mcp/internal/pose/insights.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/pointers.go`, `pose-mcp/internal/pose/premise_validity.go`, `pose-mcp/internal/pose/recorded_change_sets.go`, `pose-mcp/internal/pose/reports.go`, `pose-mcp/internal/pose/review_closeout.go`, `pose-mcp/internal/pose/review_plan.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/pose/spec_facts.go` |
| `results` | `.pose/delivery/results` | 260 arq., 15422 KiB | 32 arq., 877 KiB | — | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/closeout_plan.go`, `pose-mcp/internal/cli/doctor.go`, `pose-mcp/internal/cli/review_batch.go`, `pose-mcp/internal/cli/validate_results.go`, `pose-mcp/internal/pose/delegated_verdicts.go`, `pose-mcp/internal/pose/delivery_surface.go`, `pose-mcp/internal/pose/design_basis.go`, `pose-mcp/internal/pose/git_snapshot_integrity.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/material_binding.go`, `pose-mcp/internal/pose/premise_validity.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go` |
| `review-attempts` | `.pose/execution/review-attempts` | 2580 arq., 918 KiB | 54 arq., 20 KiB | — | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/close_commit.go`, `pose-mcp/internal/cli/historycheck.go`, `pose-mcp/internal/cli/review_batch.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_attempt_ledger.go`, `pose-mcp/internal/pose/review_closeout.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `review-attestations` | `.pose/evidence/review-attestations` | 2559 arq., 19858 KiB | 213 arq., 1360 KiB | — | `pose-mcp/internal/cli/close_commit.go`, `pose-mcp/internal/cli/closeout_plan.go`, `pose-mcp/internal/cli/doctor.go`, `pose-mcp/internal/pose/closeout_plan.go`, `pose-mcp/internal/pose/governance_outcomes.go`, `pose-mcp/internal/pose/governance_replay.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/remediation_lineage.go`, `pose-mcp/internal/pose/review_bundle.go`, `pose-mcp/internal/pose/review_closeout.go`, `pose-mcp/internal/pose/review_reuse_provenance.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `review-attribution-supplements` | `.pose/evidence/review-attribution-supplements` | 16 arq., 12 KiB | — | — | `pose-mcp/internal/cli/close_commit.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_attribution.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `review-bundles` | `.pose/evidence/review-bundles` | 2928 arq., 322658 KiB | 223 arq., 17008 KiB | — | `pose-mcp/internal/cli/close_commit.go`, `pose-mcp/internal/cli/closeout_plan.go`, `pose-mcp/internal/cli/closeout_verdict_cache.go`, `pose-mcp/internal/cli/doctor.go`, `pose-mcp/internal/cli/review_batch.go`, `pose-mcp/internal/pose/closeout_plan.go`, `pose-mcp/internal/pose/delegated_review_adoption.go`, `pose-mcp/internal/pose/governance_outcomes.go`, `pose-mcp/internal/pose/governance_replay.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/remediation_lineage.go`, `pose-mcp/internal/pose/review_bundle.go`, `pose-mcp/internal/pose/review_closeout.go`, `pose-mcp/internal/pose/review_operation_view.go`, `pose-mcp/internal/pose/review_reuse_provenance.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `review-conclusions` | `.pose/evidence/review-conclusions` | 1082 arq., 481 KiB | 19 arq., 8 KiB | — | `pose-mcp/internal/cli/close_commit.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_conclusions.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `review-continuations` | `.pose/execution/review-continuations` | 30 arq., 8 KiB | — | — | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/close_commit.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_run_continuity.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `review-ledgers` | `.pose/evidence/review-ledgers` | — | 1 arq., 30 KiB | — | `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/legacy_ledger.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `review-private` | `(fica onde está; ver ADR)` | — | 47349 arq., 6837883 KiB | — | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/delegate_wait.go`, `pose-mcp/internal/pose/layout_migration.go`, `pose-mcp/internal/pose/review_run_continuity.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `review-profiles` | `.pose/governance/review-profiles` | 8 arq., 8 KiB | 12 arq., 14 KiB | 8 arq., 8 KiB | `pose-mcp/internal/cli/doctor.go`, `pose-mcp/internal/cli/stack_seed.go`, `pose-mcp/internal/pose/capability_catalog.go`, `pose-mcp/internal/pose/design_delta.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_bundle.go`, `pose-mcp/internal/pose/review_closeout.go`, `pose-mcp/internal/pose/review_plan.go`, `pose-mcp/internal/pose/review_policy_baseline.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go` |
| `review-run-ledger` | `.pose/evidence/review-run-ledger` | 1305 arq., 447 KiB | 27 arq., 9 KiB | — | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/close_commit.go`, `pose-mcp/internal/cli/historycheck.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_attempt_ledger.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `review-run-proofs` | `.pose/evidence/review-run-proofs` | 995 arq., 1167 KiB | 12 arq., 13 KiB | — | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/close_commit.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_run_provenance.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `review-runs` | `.pose/evidence/review-runs` | 3914 arq., 783910 KiB | 81 arq., 10647 KiB | — | `pose-mcp/internal/cli/close_commit.go`, `pose-mcp/internal/cli/delegate_wait.go`, `pose-mcp/internal/cli/historycheck.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_dispatch.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `review-triage` | `.pose/evidence/review-triage` | 545 arq., 1423 KiB | — | — | `pose-mcp/internal/cli/close_commit.go`, `pose-mcp/internal/cli/review_batch_triage.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `reviews` | `.pose/evidence/reviews` | 155 arq., 189 KiB | 41 arq., 54 KiB | — | `pose-mcp/internal/cli/closeout_plan.go`, `pose-mcp/internal/cli/doctor.go`, `pose-mcp/internal/cli/review_closeout.go`, `pose-mcp/internal/pose/governance_outcomes.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/obligation_projection.go`, `pose-mcp/internal/pose/review_closeout.go`, `pose-mcp/internal/pose/review_subject_classes.go` |
| `roadmaps` | `.pose/project/roadmaps` | 28 arq., 149 KiB | 19 arq., 94 KiB | 0 arq., 0 KiB | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/closeout_plan.go`, `pose-mcp/internal/cli/doctor.go`, `pose-mcp/internal/cli/index_generation_build.go`, `pose-mcp/internal/cli/init.go`, `pose-mcp/internal/cli/portfolio_projection.go`, `pose-mcp/internal/cli/review_closeout.go`, `pose-mcp/internal/cli/scaffold.go`, `pose-mcp/internal/mcpserver/server.go`, `pose-mcp/internal/pose/artifact_ref.go`, `pose-mcp/internal/pose/closeout_adr_associations.go`, `pose-mcp/internal/pose/index_federated_material.go`, `pose-mcp/internal/pose/index_generation.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_bundle.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/pose/roadmaps.go`, `pose-mcp/internal/pose/spec_transfer.go`, `pose-mcp/internal/pose/techdebt.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go` |
| `rules` | `.pose/governance/rules` | 9 arq., 15 KiB | 12 arq., 28 KiB | 7 arq., 12 KiB | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/doctor.go`, `pose-mcp/internal/cli/extension.go`, `pose-mcp/internal/cli/init.go`, `pose-mcp/internal/cli/machinery.go`, `pose-mcp/internal/cli/report.go`, `pose-mcp/internal/cli/rule_extension_resolver.go`, `pose-mcp/internal/cli/suggest.go`, `pose-mcp/internal/cli/validate_results.go`, `pose-mcp/internal/mcpserver/server.go`, `pose-mcp/internal/pose/artifacts.go`, `pose-mcp/internal/pose/design_delta.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/recorded_change_sets.go`, `pose-mcp/internal/pose/reports.go`, `pose-mcp/internal/pose/review_bundle.go`, `pose-mcp/internal/pose/review_closeout.go`, `pose-mcp/internal/pose/review_plan.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go` |
| `schema-version` | `.pose/schema-version` | 1 arq., 0 KiB | 1 arq., 0 KiB | 1 arq., 0 KiB | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/cli.go`, `pose-mcp/internal/cli/doctor.go`, `pose-mcp/internal/cli/init.go`, `pose-mcp/internal/cli/install.go`, `pose-mcp/internal/cli/maintenance.go`, `pose-mcp/internal/pose/federated_acceptance.go`, `pose-mcp/internal/pose/layout_barrier.go`, `pose-mcp/internal/pose/layout_migration.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go` |
| `specs` | `.pose/project/specs` | 718 arq., 6299 KiB | 465 arq., 4830 KiB | 1 arq., 4 KiB | `pose-mcp/internal/cli/adoption_metrics.go`, `pose-mcp/internal/cli/amend.go`, `pose-mcp/internal/cli/artifact_integrity.go`, `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/cli.go`, `pose-mcp/internal/cli/closeout_plan.go`, `pose-mcp/internal/cli/configuration_review.go`, `pose-mcp/internal/cli/followups.go`, `pose-mcp/internal/cli/help_catalog.go`, `pose-mcp/internal/cli/import.go`, `pose-mcp/internal/cli/index_generation_build.go`, `pose-mcp/internal/cli/init.go`, `pose-mcp/internal/cli/insights.go`, `pose-mcp/internal/cli/knowledge_usage.go`, `pose-mcp/internal/cli/lintspec.go`, `pose-mcp/internal/cli/onboarding.go`, `pose-mcp/internal/cli/portfolio_projection.go`, `pose-mcp/internal/cli/recurrence_effect.go`, `pose-mcp/internal/cli/release_lifecycle.go`, `pose-mcp/internal/cli/scaffold.go`, `pose-mcp/internal/cli/semantic_suggest.go`, `pose-mcp/internal/cli/spec_format.go`, `pose-mcp/internal/cli/specs_cmd.go`, `pose-mcp/internal/cli/surface_check.go`, `pose-mcp/internal/mcpserver/server.go`, `pose-mcp/internal/pose/delivery_integrity.go`, `pose-mcp/internal/pose/followups_parse.go`, `pose-mcp/internal/pose/governance_replay.go`, `pose-mcp/internal/pose/index_federated_material.go`, `pose-mcp/internal/pose/index_generation.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/legacy_inventory.go`, `pose-mcp/internal/pose/release_lifecycle.go`, `pose-mcp/internal/pose/release_manifest_integrity.go`, `pose-mcp/internal/pose/remediation_lineage.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/pose/roadmaps.go`, `pose-mcp/internal/pose/settings.go`, `pose-mcp/internal/pose/spec.go`, `pose-mcp/internal/pose/spec_need.go`, `pose-mcp/internal/pose/spec_transfer.go`, `pose-mcp/internal/pose/techdebt.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go`, `tests/release/compat.sh` |
| `starts` | `.pose/execution/starts` | 198 arq., 359 KiB | 19 arq., 27 KiB | — | `pose-mcp/internal/cli/start.go`, `pose-mcp/internal/pose/closeout_plan.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/pose/start.go`, `pose-mcp/internal/pose/start_lock.go` |
| `state` | `.pose/knowledge/state` | 11 arq., 1375 KiB | 38 arq., 832 KiB | 1 arq., 7 KiB | `pose-mcp/internal/cli/assess.go`, `pose-mcp/internal/cli/cli.go`, `pose-mcp/internal/cli/closeout_plan.go`, `pose-mcp/internal/cli/contribute.go`, `pose-mcp/internal/cli/delegate.go`, `pose-mcp/internal/cli/help_catalog.go`, `pose-mcp/internal/cli/init.go`, `pose-mcp/internal/cli/machinery.go`, `pose-mcp/internal/cli/policy_keys.go`, `pose-mcp/internal/cli/review_batch.go`, `pose-mcp/internal/cli/runtime_cmd.go`, `pose-mcp/internal/cli/setup.go`, `pose-mcp/internal/cli/state.go`, `pose-mcp/internal/cli/state_refresh.go`, `pose-mcp/internal/cli/update_dryrun.go`, `pose-mcp/internal/cli/usage.go`, `pose-mcp/internal/mcpserver/delegate_tools.go`, `pose-mcp/internal/mcpserver/server.go`, `pose-mcp/internal/mcpserver/validate_orchestration.go`, `pose-mcp/internal/pose/action_presence.go`, `pose-mcp/internal/pose/action_presentation.go`, `pose-mcp/internal/pose/action_request.go`, `pose-mcp/internal/pose/assessment_freshness.go`, `pose-mcp/internal/pose/capability_catalog.go`, `pose-mcp/internal/pose/closeout_plan.go`, `pose-mcp/internal/pose/contract_nodes.go`, `pose-mcp/internal/pose/delegation_hook.go`, `pose-mcp/internal/pose/delegation_list.go`, `pose-mcp/internal/pose/delegation_routing.go`, `pose-mcp/internal/pose/delegation_task.go`, `pose-mcp/internal/pose/delegation_wait.go`, `pose-mcp/internal/pose/design_delta.go`, `pose-mcp/internal/pose/discovery.go`, `pose-mcp/internal/pose/git_snapshot_integrity.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/integration.go`, `pose-mcp/internal/pose/material_binding.go`, `pose-mcp/internal/pose/obligation_projection.go`, `pose-mcp/internal/pose/readiness_phases.go`, `pose-mcp/internal/pose/release_lifecycle.go`, `pose-mcp/internal/pose/review_attribution.go`, `pose-mcp/internal/pose/review_bundle.go`, `pose-mcp/internal/pose/review_conclusions.go`, `pose-mcp/internal/pose/review_plan.go`, `pose-mcp/internal/pose/review_reuse_provenance.go`, `pose-mcp/internal/pose/review_run_provenance.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/pose/spec_transfer.go`, `pose-mcp/internal/pose/start_lock.go`, `pose-mcp/internal/pose/state.go`, `pose-mcp/internal/pose/techdebt.go`, `scripts/bench_governance.py` |
| `templates` | `.pose/governance/templates` | 7 arq., 12 KiB | 15 arq., 35 KiB | 7 arq., 12 KiB | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/extension.go`, `pose-mcp/internal/cli/init.go`, `pose-mcp/internal/cli/machinery.go`, `pose-mcp/internal/cli/scaffold.go`, `pose-mcp/internal/pose/design_delta.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go` |
| `transfers` | `.pose/execution/transfers` | 31 arq., 79 KiB | 61 arq., 188 KiB | 1 arq., 0 KiB | `pose-mcp/internal/pose/git_snapshot_integrity.go`, `pose-mcp/internal/pose/governance_write_guard.go`, `pose-mcp/internal/pose/index_generation.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/layout_barrier.go`, `pose-mcp/internal/pose/layout_migration.go`, `pose-mcp/internal/pose/legacy_inventory.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/pose/spec_transfer.go`, `pose-mcp/internal/pose/spec_transfer_locks.go` |
| `workflows` | `.pose/governance/workflows` | 8 arq., 28 KiB | 9 arq., 36 KiB | 8 arq., 28 KiB | `pose-mcp/internal/cli/check.go`, `pose-mcp/internal/cli/extension.go`, `pose-mcp/internal/cli/init.go`, `pose-mcp/internal/cli/insights.go`, `pose-mcp/internal/cli/machinery.go`, `pose-mcp/internal/mcpserver/server.go`, `pose-mcp/internal/pose/artifacts.go`, `pose-mcp/internal/pose/design_delta.go`, `pose-mcp/internal/pose/instance_layout.go`, `pose-mcp/internal/pose/review_plan.go`, `pose-mcp/internal/pose/review_subject_classes.go`, `pose-mcp/internal/scaffold/distpolicy/distpolicy.go` |

## Consumidores fora do motor

Arquivos rastreados de cada repositório, fora do código do motor, dos registros da instância, de sites gerados e de artefatos de execução, que citam um caminho do layout 1 sob `.pose/` que a migração move. A documentação (Markdown) é do gate de documentação e só é contada. Um consumidor de código, script, teste, CI ou extensão lê o caminho diretamente, não pelo resolvedor de layout: muda junto com a migração (R10).

### pose-dist (`a970a2b342e130d720764789440652042af84e21`)

30 consumidores fora da documentação; 61 arquivos de documentação.

| Arquivo | Tipo | Caminhos do layout 1 citados |
|---|---|---|
| `.github/workflows/ci.yml` | CI | `indexes`, `reports` |
| `.github/workflows/release.yml` | CI | `releases` |
| `.github/workflows/security.yml` | CI | `reports` |
| `.gitignore` | configuração do repositório | `bin`, `indexes`, `starts`, `transfers` |
| `.gitleaks.toml` | configuração do repositório | `actions`, `state` |
| `.gitleaksignore` | configuração do repositório | `results` |
| `examples/demo/capture.py` | teste | `reports` |
| `examples/demo/record.sh` | teste | `specs` |
| `extensions/pose-rule-backend-dotnet/extension.json` | extensão | `rules` |
| `extensions/pose-rule-backend-go/extension.json` | extensão | `rules` |
| `extensions/pose-rule-backend-java/extension.json` | extensão | `rules` |
| `extensions/pose-rule-backend-python/extension.json` | extensão | `rules` |
| `extensions/pose-rule-backend-rust/extension.json` | extensão | `rules` |
| `extensions/pose-rule-cicd-github-actions/extension.json` | extensão | `rules` |
| `extensions/pose-rule-frontend-react/extension.json` | extensão | `rules` |
| `extensions/pose-rule-frontend-svelte/extension.json` | extensão | `rules` |
| `extensions/pose-rule-frontend-vue/extension.json` | extensão | `rules` |
| `extensions/pose-rule-infra-docker/extension.json` | extensão | `rules` |
| `extensions/pose-rule-infra-terraform/extension.json` | extensão | `rules` |
| `extensions/pose-rule-kubernetes/extension.json` | extensão | `rules` |
| `extensions/pose-rule-serverless-cloudflare/extension.json` | extensão | `rules` |
| `scripts/bench_governance.py` | script | `indexes/validation-matrix.json` |
| `tests/e2e/review-bundle/run.sh` | teste | `policy`, `results`, `specs` |
| `tests/import/migration-guides.sh` | teste | `specs` |
| `tests/install/run.sh` | teste | `specs` |
| `tests/journeys/install-and-upgrade.sh` | teste | `policy`, `review-attestations`, `specs` |
| `tests/quickstart/first-governed-loop.sh` | teste | `specs` |
| `tests/quickstart/measure-clean-environment.sh` | teste | `reports` |
| `tests/release/compat.sh` | teste | `specs` |
| `tests/release/independent-verify.sh` | teste | `rules` |

### harne8 (`0f1ccfb991469e806c83a19e5dde20a05fdd8472`)

110 consumidores fora da documentação; 70 arquivos de documentação.

| Arquivo | Tipo | Caminhos do layout 1 citados |
|---|---|---|
| `.github/workflows/ci.yml` | CI | `reports` |
| `.github/workflows/h8-desktop-release.yml` | CI |  |
| `.gitignore` | configuração do repositório | `bin`, `indexes`, `reports`, `transfers` |
| `agent-desktop/release_contract_test.go` | teste | `indexes/validation-matrix.json` |
| `agent/pkg/client/client.go` | código do produto |  |
| `agent/pkg/pack/manifest_test.go` | teste | `specs` |
| `agent/pkg/pack/pack_test.go` | teste | `specs` |
| `conductor/.pose/reports/sonar/a5ccc2aa6542057068de40b1ba95e4642c643262.sarif.json` | código do produto |  |
| `conductor/cmd/conductor/main.go` | código do produto | `audit-redaction.yaml`, `indexes` |
| `conductor/internal/api/server.go` | código do produto | `investigations`, `specs` |
| `conductor/internal/api/server_test.go` | teste | `specs` |
| `conductor/internal/assembler/assembler.go` | código do produto | `indexes`, `specs`, `workflows` |
| `conductor/internal/assembler/assembler_test.go` | teste | `indexes`, `rules`, `specs` |
| `conductor/internal/audit/policy.go` | código do produto | `audit-redaction.yaml` |
| `conductor/internal/ingest/ingest_test.go` | teste | `specs` |
| `conductor/internal/policy/evaluator.go` | código do produto | `policy` |
| `conductor/internal/readmodel/agents_test.go` | teste | `specs` |
| `conductor/internal/readmodel/readmodel.go` | código do produto | `roadmaps` |
| `conductor/internal/routines/recurrence.go` | código do produto | `reports`, `specs`, `workflows` |
| `conductor/internal/routines/recurrence_test.go` | teste | `workflows` |
| `conductor/internal/workflows/releasecut.go` | código do produto | `changelogs` |
| `conductor/internal/workflows/retrospective.go` | código do produto | `reports` |
| `conductor/internal/workflows/specrefinement_devserver_test.go` | teste | `specs` |
| `conductor/internal/workflows/specrefinement_test.go` | teste | `specs` |
| `conductor/internal/workflows/taskorchestration.go` | código do produto | `specs` |
| `conductor/internal/workflows/taskorchestration_test.go` | teste | `rules`, `specs` |
| `contracts/conductor/postgres/001_read_model.sql` | código do produto | `roadmaps` |
| `contracts/samples/v1/context-package.sample.json` | código do produto | `rules`, `specs`, `workflows` |
| `docker-compose.prod.yaml` | código do produto |  |
| `docs-site/mkdocs.yml` | código do produto | `specs` |
| `extensions/playwright-validation/extension.json` | extensão | `rules`, `templates` |
| `extensions/playwright-validation/files/.pose/templates/e2e-playwright.sh` | script | `reports`, `templates` |
| `extensions/sonarqube-validation/extension.json` | extensão | `rules`, `templates` |
| `extensions/sonarqube-validation/files/.pose/templates/sonar-project.properties.example` | extensão | `templates` |
| `extensions/sonarqube-validation/files/.pose/templates/sonar-scan.sh` | script | `reports`, `templates` |
| `harness/internal/governance/pose/action_request.go` | código do produto | `actions` |
| `harness/internal/governance/pose/action_resolution.go` | código do produto | `policy` |
| `harness/internal/governance/pose/agent_project_context.go` | código do produto | `policy` |
| `harness/internal/governance/pose/amendments.go` | código do produto | `specs` |
| `harness/internal/governance/pose/artifacts.go` | código do produto | `rules`, `workflows` |
| `harness/internal/governance/pose/capabilities.go` | código do produto | `capabilities` |
| `harness/internal/governance/pose/capability_catalog.go` | código do produto | `policy` |
| `harness/internal/governance/pose/changelog_policy.go` | código do produto | `policy` |
| `harness/internal/governance/pose/changelogs.go` | código do produto | `changelogs` |
| `harness/internal/governance/pose/closeout_adr_associations.go` | código do produto | `adr`, `roadmaps` |
| `harness/internal/governance/pose/closeout_plan.go` | código do produto | `closeout-plans`, `indexes`, `review-attestations`, `review-bundles`, `starts` |
| `harness/internal/governance/pose/delegated_review_adoption.go` | código do produto | `policy` |
| `harness/internal/governance/pose/delegated_verdicts.go` | código do produto | `adjudications`, `results` |
| `harness/internal/governance/pose/delegation_policy.go` | código do produto | `policy` |
| `harness/internal/governance/pose/delegation_task.go` | código do produto | `delegate-runs` |
| `harness/internal/governance/pose/delivery_integrity.go` | código do produto | `specs` |
| `harness/internal/governance/pose/design_delta.go` | código do produto | `adr`, `indexes/module-metadata.json`, `indexes/validation-matrix.json`, `policy`, `review-profiles`, `rules`, `templates`, `workflows` |
| `harness/internal/governance/pose/discovery.go` | código do produto | `assessments`, `indexes`, `indexes/module-metadata.json`, `state` |
| `harness/internal/governance/pose/docs.go` | código do produto | `docs-review.jsonl`, `docs.json` |
| `harness/internal/governance/pose/dor_policy.go` | código do produto | `policy` |
| `harness/internal/governance/pose/extensions.go` | código do produto | `indexes` |
| `harness/internal/governance/pose/federated_acceptance.go` | código do produto | `indexes/validation-matrix.json`, `policy` |
| `harness/internal/governance/pose/followups_parse.go` | código do produto | `specs` |
| `harness/internal/governance/pose/git_snapshot_integrity.go` | código do produto | `assessments`, `indexes`, `results`, `state`, `transfers` |
| `harness/internal/governance/pose/index_generation.go` | código do produto | `indexes`, `indexes/module-metadata.json`, `indexes/validation-matrix.json`, `policy`, `roadmaps`, `specs` |
| `harness/internal/governance/pose/legacy_ledger.go` | código do produto | `review-ledgers` |
| `harness/internal/governance/pose/material_binding.go` | código do produto | `assessments`, `indexes`, `indexes/validation-matrix.json`, `results`, `state` |
| `harness/internal/governance/pose/obligation_projection.go` | código do produto | `capabilities`, `docs.json`, `investigations`, `releases`, `reviews` |
| `harness/internal/governance/pose/pointers.go` | código do produto | `adr`, `reports`, `specs` |
| `harness/internal/governance/pose/principal_keys.go` | código do produto | `policy` |
| `harness/internal/governance/pose/readiness.go` | código do produto | `policy` |
| `harness/internal/governance/pose/release_archive.go` | código do produto | `changelogs`, `releases` |
| `harness/internal/governance/pose/release_candidate.go` | código do produto | `policy` |
| `harness/internal/governance/pose/release_claimed_fragments.go` | código do produto | `changelogs` |
| `harness/internal/governance/pose/release_lifecycle.go` | código do produto | `policy` |
| `harness/internal/governance/pose/release_manifest_integrity.go` | código do produto | `changelogs`, `policy`, `releases` |
| `harness/internal/governance/pose/remediation_lineage.go` | código do produto | `review-attestations`, `review-bundles`, `specs` |
| `harness/internal/governance/pose/reports.go` | código do produto | `reports` |
| `harness/internal/governance/pose/review_attempt_ledger.go` | código do produto | `review-attempts`, `review-run-ledger` |
| `harness/internal/governance/pose/review_attribution.go` | código do produto | `review-attribution-supplements` |
| `harness/internal/governance/pose/review_bands.go` | código do produto | `policy` |
| `harness/internal/governance/pose/review_bundle.go` | código do produto | `actions`, `adjudications`, `adr`, `assessments`, `capabilities`, `changelogs`, `closeout-plans`, `contributions`, `delegate-runs`, `docs-review.jsonl`, `docs.json`, `events`, `feedback`, `indexes`, `indexes/module-metadata.json`, `indexes/validation-matrix.json`, `investigations`, `parity`, `policy`, `public`, `releases`, `reports`, `results`, `review-attempts`, `review-attestations`, `review-attribution-supplements`, `review-bundles`, `review-closeouts`, `review-conclusions`, `review-continuations`, `review-ledgers`, `review-profiles`, `review-run-ledger`, `review-run-proofs`, `review-runs`, `reviews`, `roadmaps`, `rules`, `specs`, `starts`, `state`, `templates`, `transfers`, `workflows` |
| `harness/internal/governance/pose/review_closeout.go` | código do produto | `policy`, `reports`, `reviews` |
| `harness/internal/governance/pose/review_conclusions.go` | código do produto | `review-conclusions` |
| `harness/internal/governance/pose/review_dispatch.go` | código do produto | `policy`, `review-runs` |
| `harness/internal/governance/pose/review_operation_view.go` | código do produto | `review-bundles` |
| `harness/internal/governance/pose/review_plan.go` | código do produto | `indexes`, `indexes/module-metadata.json`, `reports`, `review-profiles`, `state`, `workflows` |
| `harness/internal/governance/pose/review_policy_baseline.go` | código do produto | `policy`, `review-profiles`, `rules` |
| `harness/internal/governance/pose/review_run_continuity.go` | código do produto | `review-continuations` |
| `harness/internal/governance/pose/review_run_provenance.go` | código do produto | `review-run-proofs` |
| `harness/internal/governance/pose/spec.go` | código do produto | `specs` |
| `harness/internal/governance/pose/spec_facts.go` | código do produto | `indexes`, `reports` |
| `harness/internal/governance/pose/spec_transfer.go` | código do produto | `specs` |
| `harness/internal/governance/pose/state.go` | código do produto | `policy`, `state` |
| `harness/internal/governance/pose/techdebt.go` | código do produto | `roadmaps`, `specs`, `state` |
| `harness/internal/governance/readiness.go` | código do produto | `specs` |
| `harness/smoke/context-package.semql-analytics.json` | código do produto | `rules`, `specs`, `workflows` |
| `scripts/check-741-closeout-policy.sh` | script | `policy` |
| `scripts/check-abm-authority-reconciliation.py` | script | `indexes`, `reports`, `results`, `review-attestations`, `review-bundles`, `review-runs`, `transfers` |
| `scripts/check-commit-trailer.sh` | script | `specs` |
| `scripts/check-instance-health.py` | script | `state` |
| `scripts/pose-hook.sh` | script | `bin` |
| `scripts/prepare-abm-pilot-fixture.sh` | script | `policy`, `review-attestations`, `review-bundles`, `specs` |
| `scripts/test-pose-hook.sh` | script | `bin`, `policy` |
| `scripts/validate-abm-composition.py` | script | `results` |
| `site/assets/site.css` | código do produto | `specs` |
| `site/assets/site.js` | código do produto | `specs` |
| `site/platform.html` | código do produto | `specs` |
| `site/pose.html` | código do produto | `specs` |
| `tests/e2e/08-degraded-mode.sh` | teste | `indexes` |
| `tests/e2e/app-public/playwright.config.js` | teste | `reports` |
| `tests/e2e/app-public/run.sh` | teste | `reports` |
| `tests/e2e/pose-multirepo/journey.sh` | teste | `policy`, `review-bundles`, `specs`, `templates`, `transfers` |
| `tests/e2e/pose-multirepo/reconciliation.sh` | teste | `policy`, `reports`, `roadmaps`, `specs`, `transfers` |
| `tests/install/run.sh` | teste | `specs` |

