---
slug: pose-store-facade-retired
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-review-package-selection-decision-audit, pose-delegation-package, pose-specs-and-roadmaps-package, pose-release-package, pose-federation-package
remediates:
priority: 37
components: pose-mcp
task_type: refactor
delivers: capability:store-facade-retired
surface: standard
---

# Spec: Aposentadoria do Store como agregado

## 1. Intent

### Goal

`Store` deixa de concentrar métodos de capacidades: cada capacidade expõe seus casos de uso, e `Store` fica só com raiz e arquivos, ou é removido.

### Business value

`Store` tem 664 métodos e é o ponto de acoplamento do motor. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `Store` não tem métodos de capacidade.
- R2: Nenhum pacote de capacidade recebe `Store` inteiro quando só precisa de raiz e arquivos.
- R3: A contagem de métodos é registrada antes e depois.

## 3. Technical Plan

### Artifacts
- modified: .pose/delivery/public/claims.json
- modified: POSE.md
- modified: composition-contract.json
- modified: docs-site/docs/operating-practices.md
- modified: docs-site/docs/operating-practices.pt-BR.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/command_catalog_parity_test.go
- modified: pose-mcp/internal/cli/dora_events.go
- modified: pose-mcp/internal/cli/fresh_install_health_test.go
- modified: pose-mcp/internal/cli/output.go
- modified: pose-mcp/internal/cli/release_review_regression_test.go
- modified: pose-mcp/internal/cli/runtime_limits.go
- modified: pose-mcp/internal/cli/runtime_limits_linux.go
- modified: pose-mcp/internal/cli/scaffold.go
- modified: pose-mcp/internal/cli/setup_test.go
- modified: pose-mcp/internal/cli/storage_cleanup.go
- modified: pose-mcp/internal/cli/testdata/direct-print-sites.json
- modified: pose-mcp/internal/pose/operation_files_test.go
- modified: pose-mcp/internal/scaffold/cli_surface_test.go
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/practices/catalog.go
- modified: pose-mcp/internal/version/composition_contract_test.go
- modified: tests/hygiene/temp-cleanup.pins
- modified: pose-mcp/internal/cli/approval_outlives_other_specs_test.go
- modified: pose-mcp/internal/cli/close_commit_test.go
- modified: pose-mcp/internal/cli/closeout_unstable_inputs_test.go
- modified: pose-mcp/internal/cli/evidence_keyed_consumers_test.go
- modified: pose-mcp/internal/cli/project_context.go
- modified: pose-mcp/internal/cli/review_batch_cleanup_round39_test.go
- modified: pose-mcp/internal/cli/review_batch_parallel_round31_test.go
- modified: pose-mcp/internal/cli/review_batch_triage_round20_test.go
- modified: pose-mcp/internal/pose/layout_barrier.go
- modified: pose-mcp/internal/pose/principal_keys.go
- modified: pose-mcp/internal/pose/governance_root_vector_files_test.go
- created: pose-mcp/internal/pose/governance_scoped_write_test.go
- modified: pose-mcp/internal/pose/roots.go

- modified: pose-mcp/internal/pose/governance_read_view_git.go
- modified: pose-mcp/internal/cli/adopt.go
- modified: pose-mcp/internal/cli/init_delegation.go
- modified: pose-mcp/internal/cli/mcp_adapter_parity_test.go
- modified: pose-mcp/internal/cli/reviewer_independence_routing_test.go
- modified: pose-mcp/internal/cli/spec_transfer.go
- modified: pose-mcp/internal/mcpserver/contract_nodes_test.go
- modified: pose-mcp/internal/mcpserver/default_root_read_view_test.go
- modified: pose-mcp/internal/mcpserver/delegate_tools_test.go
- modified: pose-mcp/internal/mcpserver/delivery_integrity_tool_test.go
- modified: pose-mcp/internal/mcpserver/docs_tool_test.go
- modified: pose-mcp/internal/mcpserver/followup_routing_parity_test.go
- modified: pose-mcp/internal/mcpserver/layout_guard_test.go
- modified: pose-mcp/internal/mcpserver/observability_test.go
- modified: pose-mcp/internal/mcpserver/operation_results_test.go
- modified: pose-mcp/internal/mcpserver/pagination_test.go
- modified: pose-mcp/internal/mcpserver/policy_scope_validation_test.go
- modified: pose-mcp/internal/mcpserver/recovery_integrity_test.go
- modified: pose-mcp/internal/mcpserver/release_status_tool_test.go
- modified: pose-mcp/internal/mcpserver/release_sufficiency_test.go
- modified: pose-mcp/internal/mcpserver/review_adapter_containment_test.go
- modified: pose-mcp/internal/mcpserver/review_attempt_ledger_test.go
- modified: pose-mcp/internal/mcpserver/review_attest_test.go
- modified: pose-mcp/internal/mcpserver/review_run_continuity_test.go
- modified: pose-mcp/internal/mcpserver/source_coverage_parity_test.go
- modified: pose-mcp/internal/mcpserver/spec_discovery_contract_test.go
- modified: pose-mcp/internal/mcpserver/start_test.go
- modified: pose-mcp/internal/mcpserver/state_tool_test.go
- modified: pose-mcp/internal/mcpserver/surface_assurance_tool_test.go
- modified: pose-mcp/internal/mcpserver/trace_tool_test.go
- modified: pose-mcp/internal/mcpserver/validate_orchestration_test.go
- modified: pose-mcp/internal/pose/federated_source_proof_memo_test.go
- modified: pose-mcp/internal/pose/governance_root_vector_files.go
- modified: pose-mcp/internal/pose/index_federated_material_test.go
- created: pose-mcp/internal/pose/operation_context.go
- created: pose-mcp/internal/pose/operation_context_test.go
- modified: pose-mcp/internal/pose/settings_capture_identity_test.go
- modified: pose-mcp/internal/pose/spec_transfer_test.go
- modified: pose-mcp/internal/cli/governed_effects_test.go
- modified: pose-mcp/internal/cli/stack_seed.go
- modified: pose-mcp/internal/cli/validate_results.go
- modified: pose-mcp/internal/pose/project_file.go
- created: pose-mcp/internal/pose/review_context_test.go
- modified: pose-mcp/internal/pose/storage_maintenance.go
- modified: pose-mcp/internal/cli/action_target_scoping_test.go
- modified: pose-mcp/internal/pose/extensions.go
- modified: pose-mcp/internal/pose/extensions_test.go
- modified: pose-mcp/internal/pose/governance_git_pure_test.go
- modified: pose-mcp/internal/pose/governance_read_view_audit_timeout_test.go
- modified: pose-mcp/internal/pose/governance_read_view_git_test.go
- modified: pose-mcp/internal/pose/governance_read_view_stream_test.go
- modified: pose-mcp/internal/pose/index_material_kept.go
- modified: pose-mcp/internal/pose/index_material_kept_test.go
- modified: pose-mcp/internal/pose/read_closure_test.go
- modified: pose-mcp/internal/pose/resident_git_memo_test.go
- modified: pose-mcp/internal/pose/spec_facts_test.go
- modified: pose-mcp/internal/cli/index_batched_allowance_test.go
- modified: pose-mcp/internal/cli/index_path_failure_publication_test.go
- modified: pose-mcp/internal/cli/multirepo_agent_flow_test.go
- modified: pose-mcp/internal/cli/patch_reuse_state_test.go
- modified: pose-mcp/internal/cli/review_policy_adoption_test.go
- modified: pose-mcp/internal/cli/runtime_host_test.go
- modified: pose-mcp/internal/mcpserver/closeout_terminal_verification_test.go
- modified: pose-mcp/internal/pose/accepted_limits_test.go
- created: pose-mcp/internal/pose/closeout_state_operations.go
- modified: pose-mcp/internal/pose/design_delta_test.go
- modified: pose-mcp/internal/pose/doctor_resolver_specs_test.go
- modified: pose-mcp/internal/pose/governance_read_view_capture.go
- modified: pose-mcp/internal/pose/governance_read_view_capture_test.go
- modified: pose-mcp/internal/pose/instance_io_round20_unix_test.go
- modified: pose-mcp/internal/pose/inventory_audit_ctime_round31_test.go
- modified: pose-mcp/internal/pose/review_assurance_test.go
- modified: pose-mcp/internal/pose/review_closeout_test.go
- created: pose-mcp/internal/pose/review_evaluation_operations.go
- created: pose-mcp/internal/pose/review_input_operations.go
- modified: pose-mcp/internal/pose/review_policy_baseline_test.go
- modified: pose-mcp/internal/pose/review_read_view_retention_test.go
- modified: pose-mcp/internal/pose/review_scope_index_inputs_test.go
- modified: pose-mcp/internal/cli/activity_after_command_test.go
- modified: pose-mcp/internal/cli/activity_flush_test.go
- modified: pose-mcp/internal/cli/artifact_ref_test.go
- modified: pose-mcp/internal/cli/estimate.go
- modified: pose-mcp/internal/cli/governance_replay.go
- modified: pose-mcp/internal/cli/governance_stats.go
- modified: pose-mcp/internal/cli/insights.go
- modified: pose-mcp/internal/cli/next_work.go
- modified: pose-mcp/internal/cli/review_brief.go
- modified: pose-mcp/internal/cli/specs_cmd.go
- modified: pose-mcp/internal/cli/specs_parallel.go
- modified: pose-mcp/internal/cli/state_governance.go
- modified: pose-mcp/internal/cli/surface_check_test.go
- modified: pose-mcp/internal/cli/trace_replay.go
- modified: pose-mcp/internal/mcpserver/activity_delivery_round23_test.go
- modified: pose-mcp/internal/mcpserver/next_work_test.go
- modified: pose-mcp/internal/pose/activity_delivery_round21_test.go
- modified: pose-mcp/internal/pose/activity_delivery_test.go
- modified: pose-mcp/internal/pose/activity_fifo_round20_test.go
- created: pose-mcp/internal/pose/activity_operations.go
- modified: pose-mcp/internal/pose/activity_sink_round19_test.go
- created: pose-mcp/internal/pose/flow_operations.go
- modified: pose-mcp/internal/pose/flow_policy.go
- modified: pose-mcp/internal/pose/flow_policy_test.go
- created: pose-mcp/internal/pose/governance_reports.go
- modified: pose-mcp/internal/pose/insights_test.go
- modified: pose-mcp/internal/pose/readiness_blocked_test.go
- modified: pose-mcp/internal/pose/readiness_test.go
- created: pose-mcp/internal/pose/spec_discovery_operations.go
- modified: pose-mcp/internal/pose/spec_discovery_projection_test.go
- modified: pose-mcp/internal/pose/spec_lookup_test.go
- modified: pose-mcp/internal/pose/storage_provider_test.go
- created: pose-mcp/internal/pose/verdict_operations.go
- created: pose-mcp/internal/pose/work_operations.go
- modified: pose-mcp/internal/cli/artifact_integrity_test.go
- modified: pose-mcp/internal/cli/delivery_integrity_index_test.go
- modified: pose-mcp/internal/cli/index.go
- modified: pose-mcp/internal/cli/index_generation_build_test.go
- modified: pose-mcp/internal/cli/index_generation_test.go
- modified: pose-mcp/internal/cli/index_show2_seeded_round28_test.go
- modified: pose-mcp/internal/cli/patch_inputs_test.go
- modified: pose-mcp/internal/cli/portfolio_projection.go
- modified: pose-mcp/internal/cli/progressive_review_test.go
- modified: pose-mcp/internal/cli/state_attention.go
- modified: pose-mcp/internal/cli/state_attention_test.go
- modified: pose-mcp/internal/cli/surface_check.go
- modified: pose-mcp/internal/mcpserver/generation_cursor_linux_test.go
- modified: pose-mcp/internal/mcpserver/generation_cursor_test.go
- modified: pose-mcp/internal/mcpserver/governance_operation_performance_test.go
- modified: pose-mcp/internal/mcpserver/governance_read_view_parity_test.go
- modified: pose-mcp/internal/mcpserver/index_generation_test.go
- modified: pose-mcp/internal/mcpserver/pagination.go
- created: pose-mcp/internal/pose/aggregate_operations.go
- modified: pose-mcp/internal/pose/assumption_validity_test.go
- created: pose-mcp/internal/pose/conclusion_operations.go
- modified: pose-mcp/internal/pose/delivery_integrity_cache.go
- modified: pose-mcp/internal/pose/delivery_integrity_cache_test.go
- modified: pose-mcp/internal/pose/delivery_integrity_compact_test.go
- modified: pose-mcp/internal/pose/falsifier_observation_test.go
- modified: pose-mcp/internal/pose/governance_read_view_index_test.go
- modified: pose-mcp/internal/pose/governance_read_view_test.go
- modified: pose-mcp/internal/pose/index_commit.go
- modified: pose-mcp/internal/pose/index_federated_material.go
- created: pose-mcp/internal/pose/index_operations.go
- created: pose-mcp/internal/pose/index_operations_test.go
- created: pose-mcp/internal/pose/obligation_operations.go
- modified: pose-mcp/internal/pose/obligation_projection_probe_test.go
- modified: pose-mcp/internal/pose/obligation_projection_test.go
- modified: pose-mcp/internal/pose/project_file_test.go
- modified: pose-mcp/internal/pose/readiness_phases.go
- modified: pose-mcp/internal/pose/release_claimed_fragments.go
- modified: pose-mcp/internal/pose/review_conclusion_local_edits_test.go
- modified: pose-mcp/internal/pose/review_current_fixture_test.go
- modified: pose-mcp/internal/pose/spec_facts_binding_test.go
- modified: pose-mcp/internal/pose/spec_facts_review_regression_test.go
- modified: pose-mcp/internal/pose/storage_index_cost_test.go
- modified: pose-mcp/internal/cli/delegate_review_group_signed_test.go
- modified: pose-mcp/internal/cli/index_generation_build.go
- modified: pose-mcp/internal/cli/publicclaims.go
- modified: pose-mcp/internal/cli/release_lifecycle.go
- modified: pose-mcp/internal/cli/review_batch_reset_test.go
- modified: pose-mcp/internal/pose/activity_test.go
- created: pose-mcp/internal/pose/delegation_operations.go
- modified: pose-mcp/internal/pose/dispatch_caller_test.go
- modified: pose-mcp/internal/pose/dispatch_git_guard_scoped_test.go
- created: pose-mcp/internal/pose/dispatch_operations.go
- created: pose-mcp/internal/pose/dispatch_operations_test.go
- modified: pose-mcp/internal/pose/index_inputs.go
- created: pose-mcp/internal/pose/release_operations.go
- modified: pose-mcp/internal/pose/release_recovery_test.go
- modified: pose-mcp/internal/pose/release_review_r2_test.go
- modified: pose-mcp/internal/pose/release_review_r6_test.go
- modified: pose-mcp/internal/pose/release_review_regression_test.go
- modified: pose-mcp/internal/pose/release_selection_test.go
- modified: pose-mcp/internal/pose/resume_residuals_after_1128_test.go
- modified: pose-mcp/internal/pose/review_dispatch_setup_clock_test.go
- modified: pose-mcp/internal/pose/update_preview_release_test.go
- modified: pose-mcp/internal/cli/close_commit.go
- modified: pose-mcp/internal/cli/close_commit_guard_test.go
- modified: pose-mcp/internal/cli/close_trace_gate_test.go
- modified: pose-mcp/internal/cli/followups.go
- modified: pose-mcp/internal/cli/lintspec.go
- modified: pose-mcp/internal/cli/migrate_evidence_test.go
- modified: pose-mcp/internal/cli/spec_phases.go
- modified: pose-mcp/internal/cli/update_layout.go
- modified: pose-mcp/internal/mcpserver/common_domain_handoff_test.go
- modified: pose-mcp/internal/mcpserver/git_snapshot_integrity_test.go
- modified: pose-mcp/internal/mcpserver/residual_triage_test.go
- modified: pose-mcp/internal/pose/amendment_history_close_test.go
- modified: pose-mcp/internal/pose/closeout_checkpoint_read_round30_unix_test.go
- created: pose-mcp/internal/pose/closeout_operations.go
- modified: pose-mcp/internal/pose/closeout_own_attestation_test.go
- modified: pose-mcp/internal/pose/closeout_terminal_verification_test.go
- modified: pose-mcp/internal/pose/followup_candidates_test.go
- modified: pose-mcp/internal/pose/layout_barrier_test.go
- modified: pose-mcp/internal/pose/layout_fingerprint_place_test.go
- modified: pose-mcp/internal/pose/layout_followups_test.go
- modified: pose-mcp/internal/pose/layout_migration.go
- modified: pose-mcp/internal/pose/layout_migration_preview_binds_test.go
- modified: pose-mcp/internal/pose/layout_stage_test.go
- modified: pose-mcp/internal/pose/residual_triage.go
- modified: pose-mcp/internal/pose/residual_triage_test.go
- modified: pose-mcp/internal/pose/spec_phases_test.go
- modified: pose-mcp/internal/cli/action.go
- modified: pose-mcp/internal/cli/action_lifecycle_authority_test.go
- modified: pose-mcp/internal/cli/action_recovery_preflight_test.go
- modified: pose-mcp/internal/cli/action_resolve.go
- modified: pose-mcp/internal/cli/adversarial_corpus_test.go
- modified: pose-mcp/internal/cli/configuration_review.go
- modified: pose-mcp/internal/cli/configuration_review_test.go
- modified: pose-mcp/internal/cli/issuer_test.go
- modified: pose-mcp/internal/cli/review_request.go
- modified: pose-mcp/internal/cli/setup.go
- modified: pose-mcp/internal/cli/state_hooks_test.go
- modified: pose-mcp/internal/mcpserver/action_fulfil_test.go
- modified: pose-mcp/internal/mcpserver/action_lifecycle_authority_test.go
- modified: pose-mcp/internal/mcpserver/action_open_test.go
- modified: pose-mcp/internal/mcpserver/action_presence_parity_test.go
- modified: pose-mcp/internal/mcpserver/action_read_proof_test.go
- modified: pose-mcp/internal/mcpserver/action_recovery_preflight_test.go
- modified: pose-mcp/internal/mcpserver/action_resolve_test.go
- modified: pose-mcp/internal/mcpserver/action_target_scoping_test.go
- modified: pose-mcp/internal/mcpserver/common_reads_parity_test.go
- modified: pose-mcp/internal/mcpserver/obligations_test.go
- modified: pose-mcp/internal/mcpserver/proportional_next_action_test.go
- modified: pose-mcp/internal/mcpserver/residual_decision_test.go
- modified: pose-mcp/internal/pose/action_answer_read_test.go
- created: pose-mcp/internal/pose/action_operations.go
- modified: pose-mcp/internal/pose/action_presence_policy_test.go
- modified: pose-mcp/internal/pose/action_presentation_test.go
- modified: pose-mcp/internal/pose/action_resolution_test.go
- modified: pose-mcp/internal/pose/action_target_scoping_test.go
- modified: pose-mcp/internal/pose/escalation_prepare_cancel_test.go
- modified: pose-mcp/internal/pose/governed_effects_test.go
- modified: pose-mcp/internal/pose/pointers_test.go
- modified: pose-mcp/internal/pose/principal_keys_test.go
- modified: pose-mcp/internal/pose/readiness_phases_test.go
- modified: pose-mcp/internal/pose/recovery_integrity_test.go
- modified: pose-mcp/internal/pose/residual_decision_test.go
- modified: pose-mcp/internal/pose/spec_transfer_actions_test.go
- modified: pose-mcp/internal/pose/start_test.go
- modified: pose-mcp/internal/pose/state_test.go
- modified: pose-mcp/internal/pose/writer_publication_test.go
- modified: pose-mcp/internal/cli/amend.go
- modified: pose-mcp/internal/cli/suggest.go
- modified: pose-mcp/internal/mcpserver/closeout_review_policy_test.go
- modified: pose-mcp/internal/pose/amendments.go
- modified: pose-mcp/internal/pose/bundle_finding_contract_test.go
- modified: pose-mcp/internal/pose/reuse_and_signing_gates_test.go
- created: pose-mcp/internal/pose/review_verification_readers.go
- modified: pose-mcp/internal/pose/spec_need_round33_test.go
- modified: pose-mcp/internal/pose/spec_need_round33_unix_test.go
- modified: pose-mcp/internal/pose/spec_need_round34_unix_test.go
- modified: pose-mcp/internal/cli/assess_sealed_test.go
- modified: pose-mcp/internal/cli/capability_triggers.go
- modified: pose-mcp/internal/cli/capability_triggers_test.go
- modified: pose-mcp/internal/cli/docs_sync.go
- modified: pose-mcp/internal/cli/docs_test.go
- modified: pose-mcp/internal/cli/state_test.go
- modified: pose-mcp/internal/pose/capabilities.go
- modified: pose-mcp/internal/pose/capabilities_test.go
- modified: pose-mcp/internal/pose/docs_pose_path_test.go
- modified: pose-mcp/internal/pose/docs_review_test.go
- modified: pose-mcp/internal/pose/docs_sync_test.go
- modified: pose-mcp/internal/pose/docs_test.go
- modified: pose-mcp/internal/pose/index_commit_test.go
- modified: pose-mcp/internal/pose/spec_need_round28_test.go
- modified: pose-mcp/internal/pose/spec_need_test.go
- modified: pose-mcp/internal/cli/adversarial_corpus_gates_test.go
- modified: pose-mcp/internal/cli/assess.go
- modified: pose-mcp/internal/cli/design_delta.go
- modified: pose-mcp/internal/cli/engine_version_binding_test.go
- modified: pose-mcp/internal/cli/review_assurance_proof_cli_test.go
- modified: pose-mcp/internal/cli/review_trust_reuse_cli_test.go
- modified: pose-mcp/internal/cli/source_coverage_parity_test.go
- modified: pose-mcp/internal/pose/activity_journal_round19_test.go
- modified: pose-mcp/internal/pose/assessment_agnostic_test.go
- modified: pose-mcp/internal/pose/assessment_freshness_test.go
- modified: pose-mcp/internal/pose/b07_r2_probe_test.go
- modified: pose-mcp/internal/pose/diagnostic_codes_test.go
- modified: pose-mcp/internal/pose/discovery_test.go
- modified: pose-mcp/internal/pose/done_spec_sealed_plan_test.go
- modified: pose-mcp/internal/pose/effective_governance_test.go
- modified: pose-mcp/internal/pose/governance_outcomes_test.go
- modified: pose-mcp/internal/pose/governance_waits_test.go
- modified: pose-mcp/internal/pose/issuer_key_test.go
- modified: pose-mcp/internal/pose/judged_follow_ups_test.go
- modified: pose-mcp/internal/pose/missing_change_set_test.go
- modified: pose-mcp/internal/pose/remediation_lineage_test.go
- modified: pose-mcp/internal/pose/reuse_equivalence_test.go
- modified: pose-mcp/internal/pose/review_attest_signed_test.go
- modified: pose-mcp/internal/pose/review_brief_test.go
- modified: pose-mcp/internal/pose/review_path_attribution_test.go
- created: pose-mcp/internal/pose/review_publication.go
- modified: pose-mcp/internal/pose/review_scope_operation_view_test.go
- modified: pose-mcp/internal/pose/review_subject_capabilities_test.go
- modified: pose-mcp/internal/pose/review_subject_later_removal_test.go
- modified: pose-mcp/internal/cli/historycheck.go
- modified: pose-mcp/internal/cli/review_domain_preflight_test.go
- modified: pose-mcp/internal/cli/validate_reads_index_test.go
- modified: pose-mcp/internal/pose/legacy_ledger_test.go
- created: pose-mcp/internal/pose/review_archive.go
- modified: pose-mcp/internal/pose/review_ledger_budget_round20_test.go
- modified: pose-mcp/internal/pose/review_ledger_index.go
- modified: pose-mcp/internal/pose/spec_snapshot_test.go
- modified: pose-mcp/internal/cli/b07_independent_probe_test.go
- modified: pose-mcp/internal/cli/b07_r2_probe_test.go
- modified: pose-mcp/internal/cli/b07_r3_probe_test.go
- modified: pose-mcp/internal/cli/b07_r4b_probe_test.go
- modified: pose-mcp/internal/cli/delegate_handoff_test.go
- modified: pose-mcp/internal/cli/delegate_review_batch_head_test.go
- modified: pose-mcp/internal/cli/delegate_review_group_test.go
- modified: pose-mcp/internal/cli/delegate_rounds_test.go
- modified: pose-mcp/internal/cli/delegate_routing_test.go
- modified: pose-mcp/internal/cli/delegated_review_request_test.go
- modified: pose-mcp/internal/cli/delegated_verdicts_test.go
- modified: pose-mcp/internal/cli/git_snapshot_integrity_test.go
- modified: pose-mcp/internal/cli/review_adapter_containment_test.go
- modified: pose-mcp/internal/cli/review_batch_limit_no_reset_test.go
- modified: pose-mcp/internal/cli/review_batch_test.go
- modified: pose-mcp/internal/cli/review_convergence_test.go
- modified: pose-mcp/internal/cli/review_dispatch_test.go
- modified: pose-mcp/internal/cli/review_draft_check_test.go
- modified: pose-mcp/internal/cli/review_reap_test.go
- modified: pose-mcp/internal/cli/review_run_provenance.go
- modified: pose-mcp/internal/cli/review_run_provenance_test.go
- modified: pose-mcp/internal/mcpserver/review_run_provenance_test.go
- modified: pose-mcp/internal/pose/b07_r3_probe_test.go
- modified: pose-mcp/internal/pose/b07_r4b_probe_test.go
- modified: pose-mcp/internal/pose/evidence_keyed_runs_test.go
- modified: pose-mcp/internal/pose/retained_run_approval_test.go
- modified: pose-mcp/internal/pose/review_run_governs_no_fetch_test.go
- created: pose-mcp/internal/pose/review_run_readers.go
- modified: pose-mcp/internal/pose/run_verification_pins_brief_inputs_test.go
- modified: pose-mcp/internal/cli/adopt_catalog_test.go
- modified: pose-mcp/internal/cli/adopt_test.go
- modified: pose-mcp/internal/cli/closeout_review_policy_test.go
- modified: pose-mcp/internal/cli/delegate_test.go
- modified: pose-mcp/internal/cli/docs.go
- modified: pose-mcp/internal/cli/docs_review.go
- modified: pose-mcp/internal/cli/docs_review_test.go
- modified: pose-mcp/internal/cli/doctor_invisible_failures_test.go
- modified: pose-mcp/internal/cli/doctor_state_health_test.go
- modified: pose-mcp/internal/cli/review_closeout_test.go
- modified: pose-mcp/internal/cli/review_draft_check.go
- modified: pose-mcp/internal/cli/review_run_continuity.go
- modified: pose-mcp/internal/cli/review_run_continuity_test.go
- modified: pose-mcp/internal/cli/reviewer_independence_round30_test.go
- modified: pose-mcp/internal/cli/roadmap_reviews_findings_test.go
- modified: pose-mcp/internal/cli/state.go
- modified: pose-mcp/internal/cli/state_hooks.go
- modified: pose-mcp/internal/cli/state_refresh.go
- modified: pose-mcp/internal/cli/writer_publication_test.go
- modified: pose-mcp/internal/pose/authority_project_test.go
- modified: pose-mcp/internal/pose/capability_catalog.go
- modified: pose-mcp/internal/pose/capability_catalog_test.go
- modified: pose-mcp/internal/pose/causality_cutoff_test.go
- modified: pose-mcp/internal/pose/contract_nodes.go
- modified: pose-mcp/internal/pose/delegation_routing_review_test.go
- modified: pose-mcp/internal/pose/docs_review.go
- modified: pose-mcp/internal/pose/effects_reported_test.go
- modified: pose-mcp/internal/pose/governed_capabilities_test.go
- modified: pose-mcp/internal/pose/legacy_inventory.go
- created: pose-mcp/internal/pose/review_readers_test.go
- modified: pose-mcp/internal/pose/reviewer_levels.go
- modified: pose-mcp/internal/pose/source_coverage_round2_test.go
- modified: pose-mcp/internal/pose/source_coverage_round3_test.go
- modified: pose-mcp/internal/pose/source_coverage_round4_test.go
- modified: pose-mcp/internal/pose/source_coverage_round5_test.go
- modified: pose-mcp/internal/pose/start_cutoff_test.go
- modified: pose-mcp/internal/scaffold/distpolicy/distpolicy_test.go
- modified: pose-mcp/internal/cli/common_domain_handoff_test.go
- modified: pose-mcp/internal/cli/delegate_mcp_test.go
- modified: pose-mcp/internal/cli/delegate_observation_review_test.go
- modified: pose-mcp/internal/cli/delegate_task.go
- modified: pose-mcp/internal/cli/delegate_task_claim_round33_test.go
- modified: pose-mcp/internal/cli/delegate_task_detach_test.go
- modified: pose-mcp/internal/cli/delegate_task_retry_round34_test.go
- modified: pose-mcp/internal/cli/delegate_task_test.go
- modified: pose-mcp/internal/cli/delegate_watch.go
- modified: pose-mcp/internal/cli/delegated_review_capability_test.go
- modified: pose-mcp/internal/cli/doctor.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_conclude.go
- modified: pose-mcp/internal/cli/skills_gate_process_test.go
- modified: pose-mcp/internal/cli/start.go
- modified: pose-mcp/internal/cli/state_providers.go
- modified: pose-mcp/internal/pose/delegation_events.go
- modified: pose-mcp/internal/pose/delegation_events_test.go
- modified: pose-mcp/internal/pose/delegation_routing.go
- modified: pose-mcp/internal/pose/housekeeping.go
- modified: pose-mcp/internal/pose/knowledge_test.go
- modified: pose-mcp/internal/pose/operation_result_test.go
- modified: pose-mcp/internal/pose/pointers.go
- modified: pose-mcp/internal/pose/recovery_lock_linux_test.go
- modified: pose-mcp/internal/pose/reports_test.go
- modified: pose-mcp/internal/pose/review_private_placement_test.go
- modified: pose-mcp/internal/pose/review_result_before_marker_test.go
- modified: pose-mcp/internal/pose/start_lock.go
- modified: pose-mcp/internal/mcpserver/server_test.go
- modified: pose-mcp/internal/pose/accepted_limits_residuals_test.go
- modified: pose-mcp/internal/pose/artifacts_test.go
- modified: pose-mcp/internal/pose/review_bundle_roadmap_path_test.go
- modified: pose-mcp/internal/pose/approval_carry_reason_round32_test.go
- modified: pose-mcp/internal/pose/approval_carry_reviewed_checkout_test.go
- modified: pose-mcp/internal/pose/estimate_test.go
- modified: pose-mcp/internal/pose/instance_io_consumers_unix_test.go
- modified: pose-mcp/internal/pose/instance_io_unix_test.go
- modified: pose-mcp/internal/pose/transcript_stream_round20_test.go
- modified: pose-mcp/internal/pose/closeout_judges_manifest_test.go
- modified: pose-mcp/internal/pose/estimate.go
- modified: pose-mcp/internal/pose/federated_pin_move_test.go
- modified: pose-mcp/internal/pose/milestone_review_proportional_test.go
- modified: pose-mcp/internal/pose/parallel_specs.go
- modified: pose-mcp/internal/pose/parallel_specs_test.go
- modified: pose-mcp/internal/pose/roadmap_close_keeps_approvals_test.go
- modified: pose-mcp/internal/pose/approval_outlives_other_specs_test.go
- modified: pose-mcp/internal/pose/b07_independent_probe_test.go
- modified: pose-mcp/internal/pose/git_snapshot_integrity_test.go
- modified: pose-mcp/internal/pose/governance_read_view.go
- modified: pose-mcp/internal/pose/governance_write_guard_test.go
- modified: pose-mcp/internal/pose/action_preflight.go
- modified: pose-mcp/internal/pose/action_recovery_preflight_test.go
- modified: pose-mcp/internal/pose/proportional_next_action_test.go
- modified: pose-mcp/internal/pose/residual_decision.go
- modified: pose-mcp/internal/pose/review_trust_time_test.go
- modified: pose-mcp/internal/pose/action_scoping.go
- modified: pose-mcp/internal/pose/completed_review_retention_test.go
- modified: pose-mcp/internal/pose/delegated_review_adoption_test.go
- modified: pose-mcp/internal/pose/delegated_review_request_test.go
- modified: pose-mcp/internal/pose/federated_acceptance_test.go
- modified: pose-mcp/internal/pose/governance_read_view_integration_test.go
- modified: pose-mcp/internal/pose/governance_replay_test.go
- modified: pose-mcp/internal/pose/governed_effects.go
- modified: pose-mcp/internal/pose/insights.go
- modified: pose-mcp/internal/pose/review_assurance_proof_test.go
- modified: pose-mcp/internal/pose/review_authority_test.go
- modified: pose-mcp/internal/pose/review_conclusion_republish_test.go
- modified: pose-mcp/internal/pose/review_reuse_provenance_test.go
- modified: pose-mcp/internal/pose/source_coverage_integrity_test.go
- modified: pose-mcp/internal/pose/storage_reference_sources.go
- modified: pose-mcp/internal/pose/accepted_limits.go
- modified: pose-mcp/internal/pose/activity.go
- modified: pose-mcp/internal/pose/assessment_freshness.go
- modified: pose-mcp/internal/pose/causality_closeout_test.go
- modified: pose-mcp/internal/pose/condition_metrics.go
- modified: pose-mcp/internal/pose/condition_work_metrics_test.go
- modified: pose-mcp/internal/pose/delegated_verdicts_test.go
- modified: pose-mcp/internal/pose/governance_waits.go
- modified: pose-mcp/internal/pose/judged_follow_ups.go
- modified: pose-mcp/internal/pose/judged_follow_ups_round28_test.go
- modified: pose-mcp/internal/pose/next_work_process_test.go
- modified: pose-mcp/internal/pose/release_lifecycle.go
- modified: pose-mcp/internal/pose/release_manifest_tag_integrity_test.go
- modified: pose-mcp/internal/pose/release_review_r4_test.go
- modified: pose-mcp/internal/pose/residual_identity_test.go
- modified: pose-mcp/internal/pose/residual_nature_commitment_test.go
- modified: pose-mcp/internal/pose/review_brief_conclusion_rules_test.go
- modified: pose-mcp/internal/pose/review_seal_readiness.go
- modified: pose-mcp/internal/pose/review_structure.go
- modified: pose-mcp/internal/pose/review_validate_sealed_test.go
- modified: pose-mcp/internal/pose/spec_discovery_projection.go
- modified: pose-mcp/internal/pose/causality_closeout.go
- modified: pose-mcp/internal/pose/escalation_lock_cancel_test.go
- modified: pose-mcp/internal/pose/falsifier_observation.go
- modified: pose-mcp/internal/pose/governing_contracts_test.go
- modified: pose-mcp/internal/pose/obligation_sources.go
- modified: pose-mcp/internal/pose/obligation_sources_test.go
- modified: pose-mcp/internal/pose/review_conclusions_test.go
- modified: pose-mcp/internal/pose/review_guard_in_place_test.go
- modified: pose-mcp/internal/pose/review_plan_test.go
- modified: pose-mcp/internal/pose/review_resume_race_test.go
- modified: pose-mcp/internal/pose/review_rounds.go
- modified: pose-mcp/internal/pose/review_run_runtime_dir_test.go
- modified: pose-mcp/internal/pose/start.go
- modified: pose-mcp/internal/pose/live_policy_reads_test.go
- modified: pose-mcp/internal/pose/action_lifecycle.go
- modified: pose-mcp/internal/pose/action_lifecycle_authority_test.go
- modified: pose-mcp/internal/pose/action_recovery.go
- modified: pose-mcp/internal/pose/action_request.go
- modified: pose-mcp/internal/pose/action_request_test.go
- modified: pose-mcp/internal/pose/action_resolution.go
- modified: pose-mcp/internal/pose/action_write_scope.go
- modified: pose-mcp/internal/pose/artifact_ref_test.go
- modified: pose-mcp/internal/pose/artifacts.go
- modified: pose-mcp/internal/pose/assessment_scan.go
- modified: pose-mcp/internal/pose/claude_sandboxed_review_test.go
- modified: pose-mcp/internal/pose/cli.go
- modified: pose-mcp/internal/pose/closeout_adr_associations.go
- modified: pose-mcp/internal/pose/closeout_receipt.go
- modified: pose-mcp/internal/pose/closeout_review_policy_test.go
- modified: pose-mcp/internal/pose/common_operation.go
- modified: pose-mcp/internal/pose/common_operation_test.go
- modified: pose-mcp/internal/pose/delegation_policy.go
- modified: pose-mcp/internal/pose/delegation_policy_test.go
- modified: pose-mcp/internal/pose/discovery.go
- modified: pose-mcp/internal/pose/docs.go
- modified: pose-mcp/internal/pose/docs_sync.go
- modified: pose-mcp/internal/pose/doctor_closeout_memo.go
- modified: pose-mcp/internal/pose/doctor_closeout_memo_test.go
- modified: pose-mcp/internal/pose/effective_governance.go
- modified: pose-mcp/internal/pose/federated_acceptance.go
- modified: pose-mcp/internal/pose/followup_candidates.go
- modified: pose-mcp/internal/pose/followups_parse.go
- modified: pose-mcp/internal/pose/git_snapshot_budget_test.go
- modified: pose-mcp/internal/pose/git_spawn_cache_test.go
- modified: pose-mcp/internal/pose/governance_scoped_write.go
- modified: pose-mcp/internal/pose/governance_write_guard.go
- modified: pose-mcp/internal/pose/governed_capabilities.go
- modified: pose-mcp/internal/pose/history_readers_raw_test.go
- modified: pose-mcp/internal/pose/housekeeping_round35_test.go
- modified: pose-mcp/internal/pose/housekeeping_round38_test.go
- modified: pose-mcp/internal/pose/index_generation.go
- modified: pose-mcp/internal/pose/index_generation_test.go
- modified: pose-mcp/internal/pose/integration.go
- modified: pose-mcp/internal/pose/knowledge.go
- modified: pose-mcp/internal/pose/layout_two_governance_loading_test.go
- modified: pose-mcp/internal/pose/legacy_ledger.go
- modified: pose-mcp/internal/pose/limit_lines_test.go
- modified: pose-mcp/internal/pose/milestone_closes_when_reached_test.go
- modified: pose-mcp/internal/pose/module_metadata_test.go
- modified: pose-mcp/internal/pose/next_work_test.go
- modified: pose-mcp/internal/pose/obligation_projection.go
- modified: pose-mcp/internal/pose/premise_validity.go
- modified: pose-mcp/internal/pose/progressive_review_test.go
- modified: pose-mcp/internal/pose/project_label_test.go
- modified: pose-mcp/internal/pose/proportional_next_action.go
- modified: pose-mcp/internal/pose/read_closure.go
- modified: pose-mcp/internal/pose/read_closure_clock_test.go
- modified: pose-mcp/internal/pose/readiness.go
- modified: pose-mcp/internal/pose/release_selection.go
- modified: pose-mcp/internal/pose/release_sufficiency.go
- modified: pose-mcp/internal/pose/removal_witness_freshness_test.go
- modified: pose-mcp/internal/pose/reports.go
- modified: pose-mcp/internal/pose/results_report_namespace_test.go
- modified: pose-mcp/internal/pose/review_adapter_containment.go
- modified: pose-mcp/internal/pose/review_adapter_containment_regression_test.go
- modified: pose-mcp/internal/pose/review_adapter_containment_test.go
- modified: pose-mcp/internal/pose/review_assurance.go
- modified: pose-mcp/internal/pose/review_attempt_ledger_test.go
- modified: pose-mcp/internal/pose/review_closeout_contract_test.go
- modified: pose-mcp/internal/pose/review_contract_legacy_test.go
- modified: pose-mcp/internal/pose/review_group_release_combined_test.go
- modified: pose-mcp/internal/pose/review_groups_test.go
- modified: pose-mcp/internal/pose/review_inventory_budget.go
- modified: pose-mcp/internal/pose/review_inventory_budget_test.go
- modified: pose-mcp/internal/pose/review_inventory_federated_test.go
- modified: pose-mcp/internal/pose/review_inventory_mixed_test.go
- modified: pose-mcp/internal/pose/review_inventory_round23_test.go
- modified: pose-mcp/internal/pose/review_ledger_memo_test.go
- modified: pose-mcp/internal/pose/review_operation_view_test.go
- modified: pose-mcp/internal/pose/review_plan.go
- modified: pose-mcp/internal/pose/review_policy_baseline.go
- modified: pose-mcp/internal/pose/review_result_return_paths_test.go
- modified: pose-mcp/internal/pose/review_run_engagement_round31_test.go
- modified: pose-mcp/internal/pose/review_run_provenance_test.go
- modified: pose-mcp/internal/pose/review_scope_memo_shared_test.go
- modified: pose-mcp/internal/pose/review_structure_test.go
- modified: pose-mcp/internal/pose/review_subject_head_newest_test.go
- modified: pose-mcp/internal/pose/review_transcript_object_test.go
- modified: pose-mcp/internal/pose/review_trust_time.go
- modified: pose-mcp/internal/pose/reviewer_levels_test.go
- modified: pose-mcp/internal/pose/roadmap_scope_prefix_test.go
- modified: pose-mcp/internal/pose/source_coverage_review_test.go
- modified: pose-mcp/internal/pose/spec_facts.go
- modified: pose-mcp/internal/pose/spec_need_round30_test.go
- modified: pose-mcp/internal/pose/spec_need_round31_test.go
- modified: pose-mcp/internal/pose/spec_transfer.go
- modified: pose-mcp/internal/pose/spec_transfer_locks.go
- modified: pose-mcp/internal/pose/state.go
- modified: pose-mcp/internal/pose/storage_cleanup.go
- modified: pose-mcp/internal/pose/storage_residue.go
- modified: pose-mcp/internal/pose/storage_residue_test.go
- created: pose-mcp/internal/pose/store_surface_test.go
- modified: pose-mcp/internal/pose/subject_evidence_test.go
- modified: pose-mcp/internal/pose/task_engagement_round30_test.go
- modified: pose-mcp/internal/pose/techdebt.go
- modified: pose-mcp/internal/pose/update_preview_confinement_test.go
- modified: pose-mcp/internal/pose/update_preview_facts_test.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/cli/closeout_verdict_cache.go
- modified: pose-mcp/internal/cli/delegate.go
- modified: pose-mcp/internal/cli/delegate_handoff.go
- modified: pose-mcp/internal/cli/delegate_wait.go
- modified: pose-mcp/internal/cli/knowledge_archive_journal_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_moves_round31_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_round39_unix_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_round40_unix_test.go
- modified: pose-mcp/internal/cli/knowledge_purge_round32_test.go
- modified: pose-mcp/internal/cli/maintenance.go
- modified: pose-mcp/internal/cli/migrate_dryrun.go
- modified: pose-mcp/internal/cli/review_attempt_ledger_test.go
- modified: pose-mcp/internal/cli/review_attribution.go
- modified: pose-mcp/internal/cli/review_closeout.go
- modified: pose-mcp/internal/cli/spec_format.go
- modified: pose-mcp/internal/cli/spec_format_test.go
- modified: pose-mcp/internal/cli/storage_cleanup_test.go
- modified: pose-mcp/internal/pose/abm_review_soundness_test.go
- modified: pose-mcp/internal/pose/cache_followups_test.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/pose/closeout_review_policy.go
- modified: pose-mcp/internal/pose/delegated_review_adoption.go
- modified: pose-mcp/internal/pose/delegated_review_escalation.go
- modified: pose-mcp/internal/pose/delegated_review_request.go
- modified: pose-mcp/internal/pose/delegated_verdicts.go
- modified: pose-mcp/internal/pose/delegation_routing_test.go
- modified: pose-mcp/internal/pose/delivery_integrity.go
- modified: pose-mcp/internal/pose/delivery_relocated_artifact_test.go
- modified: pose-mcp/internal/pose/delivery_surface.go
- modified: pose-mcp/internal/pose/evidence_gate_test.go
- modified: pose-mcp/internal/pose/evidence_keyed.go
- modified: pose-mcp/internal/pose/evidence_keyed_consumers_test.go
- modified: pose-mcp/internal/pose/evidence_keyed_test.go
- modified: pose-mcp/internal/pose/evidence_migration.go
- modified: pose-mcp/internal/pose/evidence_migration_test.go
- modified: pose-mcp/internal/pose/governance_outcomes.go
- modified: pose-mcp/internal/pose/governance_replay.go
- modified: pose-mcp/internal/pose/issuer_key.go
- modified: pose-mcp/internal/pose/layout_migration_test.go
- modified: pose-mcp/internal/pose/release_recovery.go
- modified: pose-mcp/internal/pose/relocation_authority_round31_test.go
- modified: pose-mcp/internal/pose/relocation_chain_round33_test.go
- modified: pose-mcp/internal/pose/relocation_journal.go
- modified: pose-mcp/internal/pose/relocation_journal_capacity_test.go
- modified: pose-mcp/internal/pose/relocation_journal_round20_test.go
- modified: pose-mcp/internal/pose/relocation_journal_test.go
- modified: pose-mcp/internal/pose/relocation_publication_round31_test.go
- modified: pose-mcp/internal/pose/relocation_recovery_round32_test.go
- modified: pose-mcp/internal/pose/relocation_undo_round32_test.go
- modified: pose-mcp/internal/pose/remediation_lineage.go
- modified: pose-mcp/internal/pose/review_approval_follows_children_test.go
- modified: pose-mcp/internal/pose/review_attempt_ledger.go
- modified: pose-mcp/internal/pose/review_attestation_level_round31_test.go
- modified: pose-mcp/internal/pose/review_attestation_level_round33_test.go
- modified: pose-mcp/internal/pose/review_attribution.go
- modified: pose-mcp/internal/pose/review_attribution_test.go
- modified: pose-mcp/internal/pose/review_batch_head.go
- modified: pose-mcp/internal/pose/review_brief.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_bundle_attest.go
- modified: pose-mcp/internal/pose/review_bundle_seal.go
- modified: pose-mcp/internal/pose/review_bundle_test.go
- modified: pose-mcp/internal/pose/review_bundle_verify.go
- modified: pose-mcp/internal/pose/review_closeout.go
- modified: pose-mcp/internal/pose/review_conclusions.go
- modified: pose-mcp/internal/pose/review_domain_preflight_helpers_test.go
- modified: pose-mcp/internal/pose/review_domain_preflight_test.go
- modified: pose-mcp/internal/pose/review_draft_check.go
- modified: pose-mcp/internal/pose/review_ledger_index_test.go
- modified: pose-mcp/internal/pose/review_matrix.go
- modified: pose-mcp/internal/pose/review_matrix_test.go
- modified: pose-mcp/internal/pose/review_policy_scope_test.go
- modified: pose-mcp/internal/pose/review_release_archive_test.go
- modified: pose-mcp/internal/pose/review_reuse_provenance.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- modified: pose-mcp/internal/pose/review_write_scope.go
- modified: pose-mcp/internal/pose/spec_phases.go
- modified: pose-mcp/internal/pose/storage_inventory.go
- modified: pose-mcp/internal/pose/storage_promotion_test.go
- modified: pose-mcp/internal/pose/storage_provider.go
- modified: pose-mcp/internal/pose/delegation_active.go
- modified: pose-mcp/internal/pose/delegation_active_test.go
- modified: pose-mcp/internal/pose/delegation_events_codex_round31_test.go
- modified: pose-mcp/internal/pose/delegation_handoff.go
- modified: pose-mcp/internal/pose/delegation_handoff_test.go
- modified: pose-mcp/internal/pose/delegation_hook.go
- modified: pose-mcp/internal/pose/delegation_list.go
- modified: pose-mcp/internal/pose/delegation_live.go
- modified: pose-mcp/internal/pose/delegation_live_test.go
- modified: pose-mcp/internal/pose/delegation_marker_stop_test.go
- modified: pose-mcp/internal/pose/delegation_observation_review_test.go
- modified: pose-mcp/internal/pose/delegation_release.go
- modified: pose-mcp/internal/pose/delegation_release_test.go
- modified: pose-mcp/internal/pose/delegation_supervision_linux_test.go
- modified: pose-mcp/internal/pose/delegation_task.go
- modified: pose-mcp/internal/pose/delegation_task_state_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/review_run_continuity_test.go
- modified: pose-mcp/internal/pose/roadmaps.go
- modified: pose-mcp/internal/settings/document.go
- modified: pose-mcp/internal/cli/settings_cmd.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/pose/next_work.go
- modified: pose-mcp/internal/pose/settings_test.go
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/pose/artifact_ref.go
- modified: pose-mcp/internal/pose/spec_catalogue_test.go
- created: pose-mcp/internal/specs/listed.go
- created: pose-mcp/internal/specs/listed_test.go
- modified: pose-mcp/internal/pose/spec.go
- modified: pose-mcp/internal/pose/spec_catalogue.go
- modified: pose-mcp/internal/pose/spec_need.go
- modified: pose-mcp/internal/pose/review_operation_view.go
- modified: pose-mcp/internal/pose/governance_read_view_d7_probe_test.go
- created: .pose/execution/starts/pose-store-facade-retired.json
- modified: pose-mcp/internal/pose/changelogs.go
- modified: pose-mcp/internal/pose/changelogs_test.go
- created: pose-mcp/internal/release/read.go
- created: pose-mcp/internal/release/read_test.go
- modified: pose-mcp/internal/mcpserver/server.go
- modified: pose-mcp/internal/release/README.md
- modified: pose-mcp/internal/settings/registry.go
- modified: pose-mcp/internal/pose/instance_io_linux.go
- modified: pose-mcp/internal/federation/locks.go
- modified: pose-mcp/internal/pose/governance_history_batch.go
- modified: pose-mcp/internal/settings/settings.go
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/delivery/graph.go
- modified: pose-mcp/internal/validate/matrix.go
- modified: pose-mcp/internal/validate/validate_test.go
- created: pose-mcp/internal/delegation/records_test.go
- modified: pose-mcp/internal/specs/README.md
- modified: pose-mcp/internal/pose/review_subject_classes.go
- created: pose-mcp/internal/specs/roadmap_catalogue.go
- modified: pose-mcp/internal/cli/patch_inputs.go
- modified: pose-mcp/internal/cli/vision.go
- modified: pose-mcp/internal/index/publisher.go
- modified: docs-site/docs/settings.md
- modified: pose-mcp/internal/scaffold/gen/main.go
- created: pose-mcp/internal/settings/storage_test.go
- modified: pose-mcp/internal/federation/helpers_test.go
- created: pose-mcp/internal/specs/lifecycle_test.go
- created: pose-mcp/internal/delegation/records.go
- modified: pose-mcp/internal/pose/instance_io.go
- modified: pose-mcp/internal/pose/layout_report.go
- modified: pose-mcp/internal/delegation/README.md
- modified: pose-mcp/internal/settings/README.md
- modified: pose-mcp/internal/pose/instance_layout.go
- created: pose-mcp/internal/specs/lifecycle.go
- created: pose-mcp/internal/settings/storage.go
- modified: pose-mcp/internal/pose/review_bundle_engine_dirs_test.go
- modified: pose-mcp/internal/pose/instance_io_other.go
- created: pose-mcp/internal/core/instance.go
- modified: pose-mcp/internal/cli/index_reuse_bypass_round28_test.go
- modified: pose-mcp/internal/cli/validate_progress.go
- modified: pose-mcp/internal/cli/blocked_semantics_test.go
- modified: pose-mcp/internal/cli/close_commit_round20_test.go
- modified: pose-mcp/internal/cli/closeout_plan_test.go
- modified: pose-mcp/internal/cli/closeout_terminal_verification_test.go
- modified: pose-mcp/internal/cli/index_test.go
- modified: pose-mcp/internal/cli/issuer.go
- modified: pose-mcp/internal/cli/validate.go
- modified: pose-mcp/internal/cli/validate_results_test.go
- modified: pose-mcp/internal/pose/spec_test.go

### Delivery targets
- capability:store-facade-retired module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

Contar métodos e campos por AST em todas as plataformas. Verificar os tipos concretos dos coordenadores, inclusive aliases, coleções, instâncias genéricas e retornos de callbacks. Comparar com a mesma revisão em pose-dist em fixtures privadas de CLI, MCP, índices, briefs e nova selagem. Exercitar relógio, orçamento, diagnóstico, reabertura de capturas e autorização de escrita em mais de um projeto. Preservar as provas anteriores e registrar separadamente a validação do módulo.

### Execution log

- self-review: at=2027-01-01T22:14:28Z session=same passes=1 findings=0 fixed=0 stop=clean

2027-01-01 · R2. Conferência sobre 758e48eca, sem mudança de código. `Store` tem apenas Root e FS. Os pacotes de capacidade extraídos não importam `internal/pose`, portanto não têm como receber `Store`. Nenhuma ocorrência de `Store` em cmd, bootstrap, mcpserver, scaffold e worktreeruntime. Passaram TestStoreMethodBudget, TestStoreParameterScope, TestStoreGenericInputScope e TestCoreDirection.

### Decision D1
- Basis: R2
- As 22 funções da CLI que recebem `ProjectRead` continuam assim. Elas precisam da autorização federada ou da captura da operação, portanto ficam fora do caso "só precisa de raiz e arquivos" descrito no requisito.

2026-12-31 · Continuidade 14. R1–3. Sobre 48b489f8a, TestStoreGenericInputScope cobre parâmetros limitados por readInput, conversões por projectRead, cópias e sombreamento. TestBoundCataloguesReopenAfterReview verifica a renovação de configurações e catálogos. TestIndexFederatedMaterialBindsReferencedSemanticsOnly reproduziu uma leitura de roadmaps pela visão finalizada. A construção adiada agora prepara a leitura no uso e evita o cache da operação encerrada. TestIndexMaterialRetirementPreservesExplicitAuthority impede a ampliação de autorização vazia. debtReaderFor e specDependencyReaderFor compartilham catálogos por leitor. Guarda de transferência, material de revisão, reservas, manifesto e resultados de smoke usam dependências menores. Mantidos os três construtores de catálogos de aceitação, transferência e ações porque ligam consultas ao snapshot do projeto. Foram aprovados 126 testes e subtestes selecionados. A medição com go/types passou de 211 para 206 funções e de 58 para 57 com capturas diretas. Store manteve zero métodos. A qualificação integral de consumidores e a revisão independente continuam pendentes.

2026-12-31 · Continuidade 14. R1–3. Revisão de internal/pose em 550028c3c com go/types. Das 211 declarações, 84 aceitam readInput, 126 recebem ProjectRead por valor (63 com proofWalk) e uma por ponteiro. Há 58 com captura lexical direta, sem inferência de escape. O predicado de TestStoreParameterScope deixa passar uma conversão genérica limitada à raiz em controle isolado. Priorizar essa cobertura e a renovação tardia de SettingsReader e materialSourceFor. Reavaliar catálogos repetidos em debtReaderFor e specDependencyReaderFor. Nenhuma mudança de API. A execução anterior ao registro desta revisão passou 254 de 254. A publicação exige repetir a matriz sobre este registro. A integração pose-mcp/go/abm-atomic-start-integration deriva de nove verificações. Permanecem a qualificação dos consumidores e a revisão independente.

2026-12-30 · Continuidade 14. R1–3. Nova passagem A–K sobre 78d3dbce3. Store permaneceu com zero métodos e passou de quatro campos adicionais para zero. ProjectRead associa raiz, arquivos, autorização e captura. A travessia e o diagnóstico seguem separadamente em proofWalk. Os produtores retomam apenas os dados de continuidade. A CLI vincula consultas e comandos dentro da guarda. O MCP recebe a origem da página e a consulta local de redirecionamento. O histórico de runs não carrega o resolvedor nem o relógio. Reconciliados os 34 caminhos anteriores com as ações do conjunto cs-6eceb7530a5e e declarados os arquivos da passagem. As baterias de arquitetura e de leitura passaram. A bateria de CLI e MCP passou em diretórios privados após recusas de confiança em /tmp e /home. Contexto anterior em knowledge:pose-continuation-14.

2026-12-30 · Continuidade 14. Corrigidas regressões da qualificação de Store. Adaptadores, referências e testes passam a verificar a invocação real, as recusas de escrita e os contratos em vigor. A guarda do espelhamento continua ativa. Evidências e limites em knowledge:pose-continuation-14.

2026-12-30 · Continuidade 14. R1–3. Grupos A a K sobre 8514adb5b. Store manteve zero métodos. A captura vincula os leitores após fixar a visão. A guarda vincula os escritores somente depois de validar a autorização. As declarações de funções da CLI com Store como parâmetro direto caíram de 65 para 29. Os callbacks de internal/pose passaram de 23 para 10. A verificação por AST alcança subpacotes, aliases locais, coleções e dependências dos domínios. A comparação CLI/MCP de uso valida cada horário no intervalo da respectiva chamada. Os 93 testes com detector de corridas passaram. As 95 falhas da suíte geral se reproduziram no merge e na candidata. Evidências e limites em knowledge:pose-continuation-14.

2026-12-29 · Continuidade 13. R1–3. Trigésima terceira passagem com zero métodos e quatro campos adicionais antes e depois. A publicação de revisões usa serviços específicos após conferir os projetos sob a guarda. O catálogo executa callbacks sem parâmetros e encerra a visão ao sair. A decisão de repetir uma captura usa o resultado e a auditoria da visão, sem receber Store. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Trigésima segunda passagem com zero métodos e quatro campos adicionais antes e depois. Os 12 produtores vinculam as consultas antes da execução e seus callbacks não recebem Store. Projeção e restrições de escrita compartilham a interface de ações. A verificação por AST agora limita os nomes e tipos dos campos e dispensa a exceção de obligationFiles. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Trigésima primeira passagem com zero métodos e quatro campos adicionais antes e depois. A prova federada usa consultas específicas. Produtores isolam os catálogos por execução e preservam a geração de índice. Guardas operam com vínculos por projeto. A CLI usa aquisição individual. As 18 ocorrências de []Store em produção em internal/pose caíram para três no adaptador público. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Trigésima passagem com zero métodos e quatro campos adicionais antes e depois. As 11 ocorrências de map[string]Store deram lugar a catálogos e alvos de trava nas transferências e a consultas de roadmaps na aceitação federada. O inventário de impactos continua separado da autorização de escrita. Testes cobrem os vínculos das guardas, bloqueios por projeto e o orçamento de mapas por AST. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Vigésima nona passagem com zero métodos e quatro campos adicionais antes e depois. Roots deixou de guardar Store por projeto. A aquisição e a reutilização da guarda compartilham o roteamento de arquivos e a restrição de autorização. Testes cobrem liberação, isolamento de leituras e autorização de transferências. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Vigésima oitava passagem com zero métodos e quatro campos adicionais antes e depois. Removidos quatro campos Store dos coordenadores de leitura e revisão. Simplificados o catálogo, a auditoria de raízes, o consumo de índices e os repasses de autorização por escopo. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Vigésima sétima passagem com zero métodos antes e depois. Dez callbacks de domínio passaram a usar dois adaptadores de arquivos. ProjectBinding isola catálogos por produtor. Os quatro campos adicionais agrupam vínculos, captura, revisão e fechamento. TestStoreParameterScope inclui callbacks. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Vigésima sexta passagem com zero métodos antes e depois. Removidos parâmetros Store de 33 funções do motor, CLI e MCP. TestStoreParameterScope vigia o uso direto de raiz e arquivos. O observador de verificação passou a reviewContext e o teto de campos adicionais caiu de oito para sete. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Vigésima quinta passagem de um método para zero. O teste por AST exige uma declaração de Store e recusa novos métodos. O teto de campos adicionais passou de 12 para 8. A aceitação de insumos de índice ganhou um leitor específico. Seis campos foram reorganizados em três pares com ciclos de vida explícitos. TestProjectBindingIsolatesProducerSnapshots e TestReviewCaptureRenewsRetiredAllowance cobrem isolamento e renovação. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Vigésima quarta passagem de 15 métodos para um único auxiliar privado de arquivos. Saíram os sete métodos públicos e sete privados. O teto por AST passou a zero públicos, um privado e 12 campos adicionais. Três campos migraram para seus consumidores. Quatro campos passaram a compor dois contextos por valor. TestReviewContextClockAndInventoryLifetime, TestHistoryScanOwnsKeyedCache e TestBatchHeadIsLocalToDispatchPlan cobrem a separação. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Vigésima terceira passagem de 28 para 15 métodos. AG–AK retiraram 9 métodos públicos e 4 privados. O teto por AST passou a 7 públicos, 8 privados e 17 campos adicionais. TestSpecFactReaderKeepsGenerationUntilNextCall cobre os fatos, TestEffectReaderRechecksRestrictions a reavaliação de efeitos e TestGovernanceProducerBindingSeparatesReviewState a separação entre produtor e operação. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Vigésima segunda passagem de 47 para 28 métodos. AB, AC e AD separam planejamento, verificação, fechamento e preparação dos bundles. AF transfere a coordenação para funções de composição e reúne a auditoria dos escopos e do coordenador. Permanecem 16 métodos públicos, 12 privados e 17 campos adicionais. TestReviewReadersPinPerOperation verifica a geração do plano e das evidências entre publicações. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Vigésima primeira passagem de 77 para 47 métodos. Os grupos V, Z, X, Y, W, AA e AE retiraram 23 métodos públicos e 7 privados. O teto por AST passou a 27 públicos, 20 privados e 17 campos adicionais. TestSpecDiscoveryReopensRetiredCatalogue cobre a renovação do catálogo após a operação. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Vigésima passagem de 119 para 77 métodos. Saíram 26 públicos e 16 privados nos grupos N, S, O, P, T, U e Q. O teto por AST passou a 50 públicos, 27 privados e 17 campos adicionais. TestIndexConsumersKeepProjectionPin verifica a geração lida por entrega e obrigações após nova publicação. TestIndexWriterRejectsRetiredGuard verifica que a escrita com trava expirada preserva o conjunto original. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Décima nona passagem de 150 para 119 métodos. Migrados 28 públicos e três privados para releases, delegação, planejamento, despacho e recuperação de tentativas. A contagem por AST limita Store a 76 públicos, 43 privados e 17 campos adicionais. Cobertos cancelamento, inventário por operação, expiração da trava de publicação e disputa entre processos. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Décima oitava passagem de 173 para 150 métodos. Saíram 18 públicos e cinco privados para planejamento de fechamento, checkpoints, triagem residual, migração de layout, candidatos a acompanhamento, emendas e fases de implementação. A proteção por AST limita a superfície a 104 públicos, 46 privados e 17 campos adicionais. TestCheckpointServiceRejectsReleasedGuard cobre a reutilização de uma trava expirada. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Décima sétima passagem de 200 para 173 métodos. Migrados 21 públicos e seis privados para início de specs, solicitações de ação, estado do projeto e resolução de referências. Testes novos cobrem retomada após transição, revogação de autoridade entre prévia e resolução e evidência visível apenas na prévia. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Décima sexta passagem de 225 para 200 métodos. Migrados 12 públicos e 13 privados para verificação de bundles e atestados, rodadas, adoção de políticas, decisões de fechamento e medição de necessidade de spec. TestBundleVerifierObservesChildRejectionOnNextRequest cobre a invalidação da aprovação entre chamadas do mesmo verificador. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Décima quinta passagem de 244 para 225 métodos. Migrados 18 públicos e um privado para análise de dívida técnica, integrações, capacidades, documentos e auditoria de commits. TestDocsAndCapabilityEvidenceUseOperationPreview verifica a visibilidade das evidências e o relógio da prévia. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Décima quarta passagem de 275 para 244 métodos. Migrados 29 públicos e dois privados para preparação e selagem de bundles, escrita de atestados e avaliação de componentes. TestAttestationImportRereadsInsideGuard cobre a substituição do envelope entre a prévia e a leitura sob bloqueio. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Décima terceira passagem de 300 para 275 métodos. Migrados 18 públicos e sete privados para leitura de bundles, atestados e testemunhos, tratamento do registro legado e ciclo de recibos. TestReviewArchiveKeepsLossesLocalToTheOperation cobre um atestado truncado, o isolamento do resultado e a recusa após o encerramento da operação. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Décima segunda passagem de 318 para 300 métodos. ReviewRunReader, RunProvenance e DraftReviewer receberam 14 métodos públicos e quatro privados. TestRunProvenanceReaderKeepsInventoryAndClockLocal cobre a renovação do orçamento e o isolamento do relógio entre verificações. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Décima primeira passagem de 343 para 318 métodos. Migrados 25 métodos públicos de histórico de delegações, política, registros de revisão e caminhos de projeto. TestDelegationHistoryInventoryLifetime verifica a duração do orçamento de leitura. TestReviewReadersRespectPreviewLosses cobre a política inválida e o histórico incompleto em memória. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Décima passagem de 375 para 343 métodos. Migrados 32 métodos públicos de delegação, comandos, conhecimento, relatórios e bloqueios de início, com os consumidores CLI e MCP. O limite por AST passou para 259 públicos e 84 privados. TestKnowledgeCatalogueUsesOperationFiles verifica a leitura em memória e o filtro de conteúdo restrito. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Nona passagem de 400 para 375 métodos. Os seis métodos públicos de leitura de workflows, regras e skills passaram para MarkdownCatalogue. Os consumidores MCP usam a raiz selecionada. Também saíram 19 métodos privados de revisão, evidências, conclusões e dívida técnica. TestStoreMethodBudget fixa 291 públicos, 84 privados e 17 campos além de Root e FS. Os binários de 400 e 375 métodos deram 42 respostas MCP idênticas byte a byte. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Oitava passagem de 425 para 400 métodos. Foram separados o ciclo de vida dos escopos, a composição do encerramento, consultas de aprovação, remediação, localização de evidências e verificação de transcrições. TestStoreMethodBudget limita os métodos a 297 públicos e 103 privados e os campos além de Root e FS a 17. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Sétima passagem de 450 para 425 métodos. Os leitores de membros canônicos, dependências, histórico de revisões, recibos e manifestos passaram a receber dependências explícitas. A proteção da decisão de encerramento usa um planejador que evita reentrar na mesma decisão. O teste por AST limita Store a 297 métodos públicos, 128 privados e 17 campos além de Root e FS. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Sexta passagem de 474 para 450 métodos. A coordenação de gravações de revisão repete a descoberta de projetos sob o bloqueio e recusa alterações de escopo. actionMaterial devolve identidade e leitores de catálogo. Também saíram observação da geração de índice, verificação da origem do despacho, vereditos, reservas e projeções de obrigações. O teste por AST limita Store a 297 métodos públicos, 153 privados e 17 campos além de Root e FS. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Quinta passagem de 500 para 474 métodos. Diário, despacho, resolução, projeção e leitura de materiais das ações têm dependências próprias. A autoridade de revisão compartilha o relógio da operação. Permanecem 297 métodos públicos, 177 privados e 17 campos além de Root e FS. O teto privado caiu para 177. Testes de recusa cobrem conflito de revisão, nova verificação da execução sob bloqueio e resolução sem autorização. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Quarta passagem de 550 para 500 métodos. A leitura de revisão, a avaliação de reutilização e o histórico de tentativas receberam componentes próprios. A projeção de ações recebe titular e instante por operação. O teste de arquitetura passou a limitar separadamente métodos públicos (297), privados (203) e campos além de Root e FS (17, antes 19). Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Terceira passagem, de 600 para 550 métodos. O teste por AST fixa o novo teto. Saíram 50 métodos privados de revisão, catálogo de specs, recuperação de ações, obrigações, governança e releases. A seleção de briefs preserva a rodada original. A admissão recusada não cria reserva e históricos incompletos impedem isenção. A superfície pública está preservada. Evidências e limites em knowledge:pose-continuation-13.

2026-12-29 · Continuidade 13. R1–3. Segunda passagem de 636 para 600 métodos privados e públicos no total. Saíram 36 métodos privados ligados a revisões, continuidades, conclusões, obrigações, governança e índices. Leituras injetadas preservam o momento da consulta e a vista do chamador. TestStoreMethodBudget limita o total a 600. Passaram 154 testes do motor, dez da CLI e cinco MCP. Três falhas de ReviewRounds já reproduzidas na base continuam abertas. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 13. A suíte revelou que TestOnlyTheSigningGateIsReadFromLivePolicy buscava apenas a forma de método. A auditoria agora reconhece também a função extraída e rejeita confusão com uma variável local homônima. Passaram os testes do leitor, os gates selados, o limite por AST e a compilação Linux 386. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 13. R1–3. TestStoreMethodBudget conta por AST todos os arquivos de produção de internal/pose, inclusive variantes de plataforma. De 763 na base 3a97c048f para 636. Revisão, ações, delegação, governança, releases e índices passam a usar funções com dependências explícitas. A superfície pública restante ainda requer migração. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. A contagem AST de métodos de produção de Store e *Store passou de 828 para 811 com a 14.07 e para 764 neste lote. EvidenceLedger recebe raiz, arquivos, limites e cache da operação. A consulta, leitura e migração de evidências por escopo, a carga de bundles e atestações e o diário de movimentações usam essa visão. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12, a partir de knowledge:pose-continuation-11. Contagem por AST dos receptores Store e *Store em internal/pose, excluindo testes e incluindo todas as plataformas, passou de 841 para 828. Onze saíram do grupo de delegação e continuidade e dois do grupo de roadmaps. Verificações e limites em knowledge:pose-continuation-12.

2026-12-28 — knowledge:pose-continuation-10. R1–3. Transferência de DeferredGates para settings.Reader. Contagem AST nos arquivos de produção de internal/pose em todas as plataformas, sem testes, passou de 842 em e9109c33a para 841. A função de leitura preserva a visão de specs da operação.

2026-12-28 — knowledge:pose-continuation-08. R1–3. A chave de leitura recebe somente Files, a perda de cobertura recebe a raiz e a consulta de catálogo recebe o leitor e a função de varredura. Contagem AST em internal/pose, todas as plataformas, excluídos testes, passa de 845 na base 9f71e97dc para 842. TestSpecCatalogueFallbackRetainsNoPrefix verifica troca de entradas e duplicação após uso do caminho alternativo.

2026-12-28 — R1–3. Antes do lote, 847 métodos de produção em internal/pose
com receptor Store ou *Store por AST. Depois, 845. O leitor de entradas do
catálogo em specs recebe arquivos, verificação de contenção, seções, parser
de arquivo e observação da leitura. Não recebe Store. Doze pares de saídas,
erros e códigos idênticos nas fixtures de specs divididas contra d442fcea8.
e914720cf acrescentou apenas teste e registro de paridade.

Contagem AST de declarações de método em arquivos de produção diretamente
em internal/pose, receptores Store e *Store, sem testes. A main b080b4a4 tem
833, o início da frente 14 em 2cce5d15e e a revisão 4508decf1 têm 847.
A remoção de GetChangelog e changelogsDir reduz a contagem para 845.
A capacidade recebe somente leitura de arquivos e diretórios, diretório
resolvido, versão e parser. A fachada ainda atende outras capacidades.
A contagem de 664 do briefing não corresponde à base atual.

### Requirement trace

- R1 [satisfied] test:TestStoreMethodBudget test:TestGetChangelogUnreleasedAndReleases
- R2 [satisfied] test:TestCoreDirection test:TestStoreGenericInputScope test:TestBoundCataloguesReopenAfterReview test:TestIndexMaterialRetirementPreservesExplicitAuthority test:TestIndexFederatedMaterialBindsReferencedSemanticsOnly test:TestReadBindingBudget test:TestReadBindingRetention test:TestGuardedServiceBindsOnlyWithinMatchingLease test:TestStoreBoundaryRules test:TestEvidenceLedgerScanBudget test:TestChangelogReadPort test:TestListedReaderChecksSectionsBeforeObservation test:TestMarkdownCatalogueMCP test:TestKnowledgeCatalogueUsesOperationFiles test:TestDelegationHistoryInventoryLifetime test:TestReviewReadersRespectPreviewLosses test:TestRunProvenanceReaderKeepsInventoryAndClockLocal test:TestReviewArchiveKeepsLossesLocalToTheOperation test:TestAttestationImportRereadsInsideGuard test:TestDocsAndCapabilityEvidenceUseOperationPreview test:TestBundleVerifierObservesChildRejectionOnNextRequest test:TestStartReadersRecoverPublishedTransition test:TestActionWriterRechecksAuthorityAfterPreflight test:TestStatePointersUsePreviewWithoutPublishingEvidence test:TestCheckpointServiceRejectsReleasedGuard test:TestDispatchInventoryPerOperation test:TestDispatchCancellationPrecedesInventory test:TestReleaseWriterRejectsRetiredGuard test:TestQueueDispatchProcess test:TestIndexConsumersKeepProjectionPin test:TestIndexWriterRejectsRetiredGuard test:TestSpecDiscoveryReopensRetiredCatalogue test:TestReviewReadersPinPerOperation test:TestSpecFactReaderKeepsGenerationUntilNextCall test:TestEffectReaderRechecksRestrictions test:TestGovernanceProducerBindingSeparatesReviewState test:TestReviewContextClockAndInventoryLifetime test:TestHistoryScanOwnsKeyedCache test:TestBatchHeadIsLocalToDispatchPlan test:TestProjectBindingIsolatesProducerSnapshots test:TestReviewCaptureRenewsRetiredAllowance test:TestStoreParameterScope test:TestReadCaptureAndCloseoutLifetimes test:TestProjectBindingPinsIndependentCatalogues test:TestFileCallbacksUseSuppliedView test:TestReadCoordinatorsDoNotRetainStore test:TestReviewScopeResumesOriginalInputs test:TestOrdinaryReviewViewCannotOpenScope test:TestGuardedProjectsShareAndReleaseLease test:TestGuardedProjectsDetachReadState test:TestGuardedProjectsUnwrapOnlyReadView test:TestGuardedTransferRequiresExplicitAuthorization test:TestStoreProjectMaps test:TestTransferLockRequiresSharedProjectBindings test:TestFederatedOwnershipUnavailableProjects test:TestObligationProducerInputsShareOnlyPinnedGeneration test:TestObligationProducerContextLifetimes test:TestReviewWriteScopeConclusionUsesGuardedFiles test:TestReviewOperationViewRetiresAfterPanic test:TestGovernanceCaptureRetryRenewsPinsAndPreservesFailure test:TestGovernanceReadViewRegistryFinalAuditReachesProjection test:TestGovernanceWriteGuardPreservesDuplicateInputs test:TestGovernanceWriteGuardSingleRejectsNestedAcquisition test:TestFederatedSourceProofIsComputedOncePerOperation
- R3 [satisfied] test:TestStoreMethodBudget commit:4508decf1 code:pose-mcp/internal/pose/changelogs.go

## 7. Final Report

### Delivered scope

Store passou de 763 métodos em 3a97c048f para zero. Desde 78d3dbce3 também perdeu os quatro campos adicionais. Restam Root e FS. A autorização federada explícita e as capturas pertencem a ProjectRead. A entrada local não fornece autorização implícita adicional. O relógio, o observador e a cadeia de ancestrais sobrevivem à renovação de leitura. A travessia de verificação e o diagnóstico não acompanham guardas nem produtores novos.

A medição inclui parâmetros diretos de Store, ProjectRead e o parâmetro genérico limitado a essas entradas. Entre 78d3dbce3 e esta passagem as declarações da CLI passaram de 29 para 22, as do MCP de duas para zero e as de internal/pose de 173 para 211. O aumento interno inclui construtores que recebem a travessia explicitamente. Os callbacks ficaram em dez em internal/pose e passaram de onze para dez na CLI. A superfície de composição continua sujeita a revisão. A contagem isolada de Store deixou de representar essa superfície.

A AST impede métodos nas duas entradas, retenção de vínculos em estruturas e coleções e importações de adaptadores pelos domínios cobertos. O único lote de ProjectRead admitido permanece no adaptador público da guarda. A reflexão examina tipos concretos e retornos nos coordenadores cobertos. Essas verificações não inspecionam todas as capturas de closures. O fechamento depende também da integração e da revisão das specs antecedentes.
