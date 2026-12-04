# Inventário das instâncias `.pose/` (layout de propósito)

Gerado por `python3 -I .pose/reports/2026-12-04-instance-layout-inventory.py <motor> pose-dist=<raiz> harne8=<raiz> fresh=<raiz>`.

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

| Entrada (layout 1) | Destino (layout 2) | pose-dist | harne8 | fresh | Leitores e escritores no motor |
|---|---|---|---|---|---|
| `LICENSE` | `.pose/LICENSE` | 1 arq., 11 KiB | 1 arq., 11 KiB | 1 arq., 11 KiB | distpolicy.go, install.go, layout_migration.go, review_subject_classes.go |
| `NOTICE` | `.pose/NOTICE` | 1 arq., 0 KiB | 1 arq., 0 KiB | 1 arq., 0 KiB | distpolicy.go, install.go, layout_migration.go, review_subject_classes.go |
| `actions` | `.pose/execution/actions` | 10 arq., 18 KiB | 12 arq., 19 KiB | — | action_request.go, check.go, instance_layout.go, policy_keys.go, review_subject_classes.go, update_dryrun.go |
| `adr` | `.pose/project/adr` | 108 arq., 538 KiB | 43 arq., 151 KiB | 0 arq., 0 KiB | closeout_adr_associations.go, design_basis.go, design_delta.go, init.go, instance_layout.go, lintspec.go e mais 5 |
| `archive` | `.pose/project/archive` | — | 8 arq., 45 KiB | — | delegation_policy.go, extension_catalog.go, instance_layout.go, maintenance.go, release_lifecycle.go |
| `assessments` | `.pose/project/assessments` | 8 arq., 29 KiB | 37 arq., 72 KiB | 0 arq., 0 KiB | assessment_freshness.go, design_basis.go, discovery.go, git_snapshot_integrity.go, init.go, instance_layout.go e mais 7 |
| `audit-redaction.yaml` | `.pose/governance/audit-redaction.yaml` | — | 1 arq., 2 KiB | — | instance_layout.go |
| `bin` | `.pose/cache/bin` | — | 1786812 arq., 70996229 KiB | — | instance_layout.go |
| `cache` | `.pose/cache` | 3 arq., 81 KiB | — | 2 arq., 0 KiB | closeout_verdict_cache.go, delivery_surface.go, instance_layout.go, layout_migration.go, review_subject_classes.go, trailer_patch_digest_cache.go |
| `capabilities` | `.pose/project/capabilities` | 2 arq., 17 KiB | 2 arq., 11 KiB | — | capabilities.go, capability_triggers.go, instance_layout.go, obligation_projection.go, review_adapter_containment.go, review_subject_classes.go e mais 3 |
| `changelogs` | `.pose/project/changelogs` | 494 arq., 422 KiB | 207 arq., 92 KiB | 0 arq., 0 KiB | changelogs.go, check.go, init.go, instance_layout.go, maintenance.go, release_archive.go e mais 6 |
| `closeout-plans` | `.pose/execution/closeout-plans` | 2 arq., 0 KiB | — | — | check.go, closeout_plan.go, instance_layout.go, review_subject_classes.go |
| `contributions` | `.pose/knowledge/contributions` | 1 arq., 0 KiB | — | — | check.go, contribute.go, instance_layout.go, review_subject_classes.go |
| `docs-review.jsonl` | `.pose/evidence/docs-review.jsonl` | — | 1 arq., 26 KiB | — | docs_review.go, instance_layout.go, review_subject_classes.go |
| `docs.json` | `.pose/governance/docs.json` | — | 1 arq., 16 KiB | — | check.go, docs.go, instance_layout.go, obligation_projection.go, policy_keys.go, review_subject_classes.go |
| `feedback` | `.pose/knowledge/feedback` | 2 arq., 2 KiB | 5 arq., 22 KiB | 0 arq., 0 KiB | check.go, cli.go, init.go, instance_layout.go, report_limitation.go, review_subject_classes.go e mais 1 |
| `indexes/delivery-integrity.json` | `.pose/index/delivery-integrity.json` | 1 arq., 13020 KiB | 1 arq., 2111 KiB | 1 arq., 4 KiB | distpolicy.go, review_closeout.go, review_subject_classes.go, spec_facts.go |
| `indexes/extensions.lock.json` | `.pose/governance/extensions.lock.json` | 1 arq., 1 KiB | 1 arq., 2 KiB | 1 arq., 0 KiB | distpolicy.go, extension.go, extensions.go, instance_layout.go |
| `indexes/generation.json` | `.pose/index/generation.json` | 1 arq., 2 KiB | 1 arq., 2 KiB | 1 arq., 2 KiB | closeout_verdict_cache.go |
| `indexes/generations` | `.pose/index/generations` | 21 arq., 47782 KiB | 21 arq., 12100 KiB | 14 arq., 5 KiB | closeout_plan.go |
| `indexes/module-metadata.json` | `.pose/governance/module-metadata.json` | 1 arq., 0 KiB | 1 arq., 3 KiB | 1 arq., 0 KiB | delivery_surface.go, design_delta.go, discovery.go, distpolicy.go, doctor.go, index.go e mais 8 |
| `indexes/packages.json` | `.pose/index/packages.json` | 1 arq., 1 KiB | 1 arq., 5 KiB | 1 arq., 0 KiB | distpolicy.go |
| `indexes/releases.json` | `.pose/index/releases.json` | 1 arq., 1335 KiB | 1 arq., 131 KiB | 1 arq., 0 KiB | distpolicy.go, review_subject_classes.go |
| `indexes/repo-map.json` | `.pose/index/repo-map.json` | 1 arq., 2 KiB | 1 arq., 10 KiB | 1 arq., 0 KiB | distpolicy.go, review_subject_classes.go |
| `indexes/roadmaps.json` | `.pose/index/roadmaps.json` | 1 arq., 749 KiB | 1 arq., 1387 KiB | 1 arq., 0 KiB | distpolicy.go |
| `indexes/services.json` | `.pose/index/services.json` | 1 arq., 0 KiB | 1 arq., 0 KiB | 1 arq., 0 KiB | distpolicy.go |
| `indexes/spec-graph.json` | `.pose/index/spec-graph.json` | 1 arq., 818 KiB | 1 arq., 479 KiB | 1 arq., 0 KiB | distpolicy.go, review_subject_classes.go |
| `indexes/task-map.json` | `.pose/index/task-map.json` | 1 arq., 7 KiB | 1 arq., 5 KiB | 1 arq., 7 KiB | check.go, review_subject_classes.go, suggest.go |
| `indexes/validation-matrix.json` | `.pose/governance/validation-matrix.json` | 1 arq., 110 KiB | 1 arq., 20 KiB | 1 arq., 4 KiB | assessment_freshness.go, check.go, design_delta.go, distpolicy.go, doctor.go, federated_acceptance.go e mais 11 |
| `investigations` | `.pose/execution/investigations` | 2 arq., 5 KiB | 5 arq., 21 KiB | — | instance_layout.go, obligation_projection.go, review_subject_classes.go |
| `knowledge` | `.pose/knowledge` | 31 arq., 139 KiB | 19 arq., 108 KiB | 0 arq., 0 KiB | design_basis.go, init.go, instance_layout.go, knowledge.go, knowledge_usage.go, layout_migration.go e mais 8 |
| `parity` | `.pose/evidence/parity` | 1 arq., 6 KiB | — | — | instance_layout.go, review_subject_classes.go |
| `policy` | `.pose/governance/policy` | 15 arq., 43 KiB | 21 arq., 31 KiB | 11 arq., 6 KiB | action_resolution.go, agent_project_context.go, artifact_ref.go, assess.go, capability_catalog.go, capability_triggers.go e mais 41 |
| `project.json` | `.pose/project.json` | 1 arq., 0 KiB | 1 arq., 0 KiB | 1 arq., 0 KiB | check.go, delegated_review_adoption.go, design_delta.go, instance_layout.go, layout_migration.go, project_file.go e mais 3 |
| `public` | `.pose/delivery/public` | 1 arq., 5 KiB | 1 arq., 2 KiB | — | instance_layout.go, publicclaims.go, review_subject_classes.go |
| `releases` | `.pose/delivery/releases` | 261 arq., 1121 KiB | — | — | changelogs.go, check.go, distpolicy.go, instance_layout.go, obligation_projection.go, publicclaims.go e mais 5 |
| `reports` | `.pose/knowledge/reports` | 550 arq., 7678 KiB | 312 arq., 3252 KiB | 0 arq., 0 KiB | check.go, design_basis.go, governance_outcomes.go, harness_evidence.go, historycheck.go, init.go e mais 19 |
| `results` | `.pose/delivery/results` | 260 arq., 15406 KiB | 32 arq., 877 KiB | — | check.go, delegated_verdicts.go, design_basis.go, distpolicy.go, doctor.go, git_snapshot_integrity.go e mais 5 |
| `review-attempts` | `.pose/execution/review-attempts` | 662 arq., 225 KiB | 54 arq., 20 KiB | — | check.go, historycheck.go, instance_layout.go, review_attempt_ledger.go, review_closeout.go, review_subject_classes.go |
| `review-attestations` | `.pose/evidence/review-attestations` | 1808 arq., 11683 KiB | 213 arq., 1360 KiB | — | closeout_plan.go, doctor.go, governance_outcomes.go, governance_replay.go, instance_layout.go, remediation_lineage.go e mais 4 |
| `review-attribution-supplements` | `.pose/evidence/review-attribution-supplements` | 16 arq., 12 KiB | — | — | instance_layout.go, review_attribution.go, review_subject_classes.go |
| `review-bundles` | `.pose/evidence/review-bundles` | 1940 arq., 139933 KiB | 223 arq., 17008 KiB | — | closeout_plan.go, delegated_review_adoption.go, doctor.go, governance_outcomes.go, governance_replay.go, instance_layout.go e mais 6 |
| `review-conclusions` | `.pose/evidence/review-conclusions` | 266 arq., 123 KiB | 19 arq., 8 KiB | — | instance_layout.go, review_conclusions.go, review_subject_classes.go |
| `review-continuations` | `.pose/execution/review-continuations` | 2 arq., 0 KiB | — | — | check.go, instance_layout.go, review_run_continuity.go, review_subject_classes.go |
| `review-ledgers` | `.pose/evidence/review-ledgers` | — | 1 arq., 30 KiB | — | instance_layout.go, legacy_ledger.go, review_subject_classes.go |
| `review-private` | `(fica onde está; ver ADR)` | 209 arq., 9 KiB | 47349 arq., 6837883 KiB | — | check.go, delegate_wait.go, review_run_continuity.go, review_subject_classes.go |
| `review-profiles` | `.pose/governance/review-profiles` | 8 arq., 8 KiB | 12 arq., 14 KiB | 8 arq., 8 KiB | capability_catalog.go, design_delta.go, distpolicy.go, doctor.go, instance_layout.go, review_bundle.go e mais 5 |
| `review-run-ledger` | `.pose/evidence/review-run-ledger` | 332 arq., 114 KiB | 27 arq., 9 KiB | — | check.go, historycheck.go, instance_layout.go, review_attempt_ledger.go, review_subject_classes.go |
| `review-run-proofs` | `.pose/evidence/review-run-proofs` | 244 arq., 286 KiB | 12 arq., 13 KiB | — | check.go, instance_layout.go, review_run_provenance.go, review_subject_classes.go |
| `review-runs` | `.pose/evidence/review-runs` | 996 arq., 250605 KiB | 81 arq., 10647 KiB | — | delegate_wait.go, historycheck.go, instance_layout.go, review_dispatch.go, review_subject_classes.go |
| `reviews` | `.pose/evidence/reviews` | 155 arq., 189 KiB | 41 arq., 54 KiB | — | doctor.go, governance_outcomes.go, instance_layout.go, obligation_projection.go, review_closeout.go, review_closeout.go e mais 1 |
| `roadmaps` | `.pose/project/roadmaps` | 27 arq., 146 KiB | 19 arq., 94 KiB | 0 arq., 0 KiB | artifact_ref.go, check.go, closeout_adr_associations.go, distpolicy.go, doctor.go, index_federated_material.go e mais 13 |
| `rules` | `.pose/governance/rules` | 9 arq., 15 KiB | 12 arq., 28 KiB | 7 arq., 11 KiB | artifacts.go, check.go, design_delta.go, distpolicy.go, doctor.go, extension.go e mais 14 |
| `schema-version` | `.pose/schema-version` | 1 arq., 0 KiB | 1 arq., 0 KiB | 1 arq., 0 KiB | check.go, cli.go, distpolicy.go, doctor.go, federated_acceptance.go, init.go e mais 4 |
| `specs` | `.pose/project/specs` | 648 arq., 5320 KiB | 462 arq., 4821 KiB | 1 arq., 4 KiB | adoption_metrics.go, amend.go, artifact_integrity.go, check.go, cli.go, configuration_review.go e mais 35 |
| `starts` | `.pose/execution/starts` | 174 arq., 323 KiB | 19 arq., 27 KiB | — | closeout_plan.go, instance_layout.go, review_subject_classes.go, start.go, start.go, start_lock.go |
| `state` | `.pose/knowledge/state` | 11 arq., 1375 KiB | 38 arq., 832 KiB | 1 arq., 7 KiB | action_presence.go, action_presentation.go, action_request.go, assess.go, assessment_freshness.go, capability_catalog.go e mais 43 |
| `templates` | `.pose/governance/templates` | 7 arq., 12 KiB | 15 arq., 35 KiB | 7 arq., 12 KiB | check.go, design_delta.go, distpolicy.go, extension.go, init.go, instance_layout.go e mais 3 |
| `transfers` | `.pose/execution/transfers` | 31 arq., 79 KiB | 61 arq., 188 KiB | 1 arq., 0 KiB | git_snapshot_integrity.go, governance_write_guard.go, index_generation.go, instance_layout.go, legacy_inventory.go, review_subject_classes.go e mais 2 |
| `workflows` | `.pose/governance/workflows` | 8 arq., 26 KiB | 9 arq., 36 KiB | 8 arq., 26 KiB | artifacts.go, check.go, design_delta.go, distpolicy.go, extension.go, init.go e mais 6 |
