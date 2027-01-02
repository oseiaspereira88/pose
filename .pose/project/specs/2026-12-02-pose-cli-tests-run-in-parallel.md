---
slug: pose-cli-tests-run-in-parallel
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-validate-leaves-the-cli
remediates:
priority: 38
components: pose-mcp
task_type: refactor
delivers: capability:cli-tests-run-in-parallel
surface: standard
---

# Spec: Testes da CLI rodam em paralelo dentro do pacote

## 1. Intent

### Goal

O `Main` da CLI recebe o diretório de trabalho e o ambiente, os testes de `internal/cli` deixam `t.Setenv` e estado global, e os que podem rodam com `t.Parallel()`.

### Business value

São 203 `t.Setenv` e estado global; as fatias da matriz contornam, mas uma execução local de `go test ./internal/cli` segue serial (~200 s). Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento da CLI.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `Main` recebe diretório e ambiente explícitos; nenhum caminho de produção lê `os.Getenv` direto para decisões de comando.
- R2: Os testes não usam `t.Setenv` nem `os.Chdir`.
- R3: O tempo de `go test ./internal/cli` cai, medido.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/cli/accepted_limits_lint_test.go
- modified: pose-mcp/internal/cli/action_lifecycle_authority_test.go
- modified: pose-mcp/internal/cli/action_presence_parity_test.go
- modified: pose-mcp/internal/cli/action_read_proof_test.go
- modified: pose-mcp/internal/cli/action_recovery_preflight_test.go
- modified: pose-mcp/internal/cli/action_target_scoping_test.go
- modified: pose-mcp/internal/cli/action_test.go
- modified: pose-mcp/internal/cli/activity_flush_test.go
- modified: pose-mcp/internal/cli/adopt_catalog_test.go
- modified: pose-mcp/internal/cli/adopt_test.go
- modified: pose-mcp/internal/cli/adversarial_corpus_gates_test.go
- modified: pose-mcp/internal/cli/adversarial_corpus_test.go
- modified: pose-mcp/internal/cli/amend.go
- modified: pose-mcp/internal/cli/amend_flat_test.go
- modified: pose-mcp/internal/cli/amend_test.go
- modified: pose-mcp/internal/cli/amendment_history_close_test.go
- modified: pose-mcp/internal/cli/approval_outlives_other_specs_test.go
- modified: pose-mcp/internal/cli/artifact_integrity_test.go
- modified: pose-mcp/internal/cli/assess_sealed_test.go
- modified: pose-mcp/internal/cli/assess_test.go
- modified: pose-mcp/internal/cli/assessment_agnostic_test.go
- modified: pose-mcp/internal/cli/assessment_freshness_workflow_test.go
- modified: pose-mcp/internal/cli/attention_corpus_test.go
- modified: pose-mcp/internal/cli/b07_independent_probe_test.go
- modified: pose-mcp/internal/cli/b07_r2_probe_test.go
- modified: pose-mcp/internal/cli/b07_r3_probe_test.go
- modified: pose-mcp/internal/cli/b07_r4b_probe_test.go
- modified: pose-mcp/internal/cli/batch_child_hold_round33_linux_test.go
- modified: pose-mcp/internal/cli/blocked_semantics_test.go
- modified: pose-mcp/internal/cli/briefing_test.go
- modified: pose-mcp/internal/cli/brownfield_kits_test.go
- modified: pose-mcp/internal/cli/capability_stale_edit_test.go
- modified: pose-mcp/internal/cli/capability_triggers_test.go
- modified: pose-mcp/internal/cli/changelog_fill_test.go
- modified: pose-mcp/internal/cli/check_cpu_profile_test.go
- modified: pose-mcp/internal/cli/check_delivery_diagnostics_test.go
- modified: pose-mcp/internal/cli/check_parallel_test.go
- modified: pose-mcp/internal/cli/check_timings_test.go
- modified: pose-mcp/internal/cli/check_verdict_mode_test.go
- modified: pose-mcp/internal/cli/check_workers_memory_test.go
- modified: pose-mcp/internal/cli/check_workers_test.go
- modified: pose-mcp/internal/cli/cleanup.go
- modified: pose-mcp/internal/cli/cleanup_round33_test.go
- modified: pose-mcp/internal/cli/cleanup_round35_test.go
- modified: pose-mcp/internal/cli/cleanup_round36_unix_test.go
- modified: pose-mcp/internal/cli/cleanup_round45_test.go
- modified: pose-mcp/internal/cli/cleanup_test.go
- modified: pose-mcp/internal/cli/close_commit_guard_test.go
- modified: pose-mcp/internal/cli/close_commit_marker_test.go
- modified: pose-mcp/internal/cli/close_commit_record_names_test.go
- modified: pose-mcp/internal/cli/close_commit_round15_test.go
- modified: pose-mcp/internal/cli/close_commit_round20_test.go
- modified: pose-mcp/internal/cli/close_commit_round24_test.go
- modified: pose-mcp/internal/cli/close_commit_round28_test.go
- modified: pose-mcp/internal/cli/close_commit_staged_test.go
- modified: pose-mcp/internal/cli/close_commit_test.go
- modified: pose-mcp/internal/cli/close_plan_nonspec_test.go
- modified: pose-mcp/internal/cli/close_resume_commit_test.go
- modified: pose-mcp/internal/cli/close_trace_gate_test.go
- modified: pose-mcp/internal/cli/close_transition_state_round31_test.go
- modified: pose-mcp/internal/cli/closeout_commit_selection_test.go
- modified: pose-mcp/internal/cli/closeout_context_blocked_test.go
- modified: pose-mcp/internal/cli/closeout_file_digest_test.go
- modified: pose-mcp/internal/cli/closeout_names_missing_trailer_test.go
- modified: pose-mcp/internal/cli/closeout_outputs_results_test.go
- modified: pose-mcp/internal/cli/closeout_plan_test.go
- modified: pose-mcp/internal/cli/closeout_review_policy_test.go
- modified: pose-mcp/internal/cli/closeout_terminal_verification_test.go
- modified: pose-mcp/internal/cli/closeout_unstable_inputs_test.go
- modified: pose-mcp/internal/cli/closeout_verdict_clock_test.go
- modified: pose-mcp/internal/cli/closeout_verdict_parity_test.go
- modified: pose-mcp/internal/cli/command_catalog_parity_test.go
- modified: pose-mcp/internal/cli/commit.go
- modified: pose-mcp/internal/cli/commit_claims_round30_test.go
- modified: pose-mcp/internal/cli/commit_claims_round31_test.go
- modified: pose-mcp/internal/cli/commit_hook_output_round33_test.go
- modified: pose-mcp/internal/cli/commit_index_round32_test.go
- modified: pose-mcp/internal/cli/commit_ita_round33_test.go
- modified: pose-mcp/internal/cli/commit_round28_test.go
- modified: pose-mcp/internal/cli/commit_round31_test.go
- modified: pose-mcp/internal/cli/commit_staged_removal_test.go
- modified: pose-mcp/internal/cli/commit_test.go
- modified: pose-mcp/internal/cli/common_domain_handoff_test.go
- modified: pose-mcp/internal/cli/compat_test.go
- modified: pose-mcp/internal/cli/condition_work_metrics_test.go
- modified: pose-mcp/internal/cli/contract_lines_test.go
- modified: pose-mcp/internal/cli/contract_nodes_cli_test.go
- modified: pose-mcp/internal/cli/contribute_hints_test.go
- modified: pose-mcp/internal/cli/contribute_test.go
- modified: pose-mcp/internal/cli/control_plane_composition_test.go
- modified: pose-mcp/internal/cli/delegate.go
- modified: pose-mcp/internal/cli/delegate_fixture_test.go
- modified: pose-mcp/internal/cli/delegate_handoff.go
- modified: pose-mcp/internal/cli/delegate_handoff_test.go
- modified: pose-mcp/internal/cli/delegate_mcp_test.go
- modified: pose-mcp/internal/cli/delegate_observation_review_test.go
- modified: pose-mcp/internal/cli/delegate_requirements_test.go
- modified: pose-mcp/internal/cli/delegate_review_batch_head_test.go
- modified: pose-mcp/internal/cli/delegate_review_group_test.go
- modified: pose-mcp/internal/cli/delegate_rounds_test.go
- modified: pose-mcp/internal/cli/delegate_routing_test.go
- modified: pose-mcp/internal/cli/delegate_session_expiry_round31_test.go
- modified: pose-mcp/internal/cli/delegate_stale_reset_test.go
- modified: pose-mcp/internal/cli/delegate_task.go
- modified: pose-mcp/internal/cli/delegate_task_detach_test.go
- modified: pose-mcp/internal/cli/delegate_test.go
- modified: pose-mcp/internal/cli/delegate_wait.go
- modified: pose-mcp/internal/cli/delegate_wait_test.go
- modified: pose-mcp/internal/cli/delegate_watch_picker_test.go
- modified: pose-mcp/internal/cli/delegate_watch_test.go
- modified: pose-mcp/internal/cli/delegated_review_capability_test.go
- modified: pose-mcp/internal/cli/delegated_review_expired_session_test.go
- modified: pose-mcp/internal/cli/delegated_review_request_test.go
- modified: pose-mcp/internal/cli/delegated_verdicts_test.go
- modified: pose-mcp/internal/cli/delivery_graph_reuse_test.go
- modified: pose-mcp/internal/cli/delivery_integrity_index_test.go
- modified: pose-mcp/internal/cli/delivery_later_removal_test.go
- modified: pose-mcp/internal/cli/design_delta_test.go
- modified: pose-mcp/internal/cli/discovery_submodule_test.go
- modified: pose-mcp/internal/cli/distributed_instructions_parity_test.go
- modified: pose-mcp/internal/cli/docs_review_test.go
- modified: pose-mcp/internal/cli/docs_sync_test.go
- modified: pose-mcp/internal/cli/docs_test.go
- modified: pose-mcp/internal/cli/doctor_class_producers_test.go
- modified: pose-mcp/internal/cli/doctor_fixture_audit_test.go
- modified: pose-mcp/internal/cli/doctor_governance_residuals_test.go
- modified: pose-mcp/internal/cli/doctor_instance_config_test.go
- modified: pose-mcp/internal/cli/doctor_invisible_failures_test.go
- modified: pose-mcp/internal/cli/doctor_legacy_contract_cutoffs_test.go
- modified: pose-mcp/internal/cli/doctor_policy_keys_test.go
- modified: pose-mcp/internal/cli/doctor_profile_schema_test.go
- modified: pose-mcp/internal/cli/doctor_retired_machinery_test.go
- modified: pose-mcp/internal/cli/doctor_review_scope_trailer_test.go
- modified: pose-mcp/internal/cli/doctor_state_health_test.go
- modified: pose-mcp/internal/cli/doctor_temp_space_test.go
- modified: pose-mcp/internal/cli/doctor_workspace_execution_test.go
- modified: pose-mcp/internal/cli/dora_adoption_metrics_test.go
- modified: pose-mcp/internal/cli/effects_reported_test.go
- modified: pose-mcp/internal/cli/engine_reads_raw_history_test.go
- modified: pose-mcp/internal/cli/engine_version_binding_test.go
- modified: pose-mcp/internal/cli/estimate_test.go
- modified: pose-mcp/internal/cli/evidence_keyed_consumers_test.go
- modified: pose-mcp/internal/cli/extension_catalog_test.go
- modified: pose-mcp/internal/cli/extension_locale_test.go
- modified: pose-mcp/internal/cli/extension_test.go
- modified: pose-mcp/internal/cli/federated_acceptance_test.go
- modified: pose-mcp/internal/cli/fixes.go
- modified: pose-mcp/internal/cli/fixes_round32_test.go
- modified: pose-mcp/internal/cli/fixes_round35_test.go
- modified: pose-mcp/internal/cli/fixes_test.go
- modified: pose-mcp/internal/cli/flow_policy_test.go
- modified: pose-mcp/internal/cli/followup_candidates_test.go
- modified: pose-mcp/internal/cli/followups_owner_test.go
- modified: pose-mcp/internal/cli/fresh_install_health_test.go
- modified: pose-mcp/internal/cli/git_common_dir_round33_unix_test.go
- modified: pose-mcp/internal/cli/git_snapshot_integrity_test.go
- modified: pose-mcp/internal/cli/governance_dimensions_test.go
- modified: pose-mcp/internal/cli/governance_operation_performance_test.go
- modified: pose-mcp/internal/cli/governance_read_view_test.go
- modified: pose-mcp/internal/cli/governance_replay_test.go
- modified: pose-mcp/internal/cli/governance_stats_test.go
- modified: pose-mcp/internal/cli/governed_effects_test.go
- modified: pose-mcp/internal/cli/harness_evidence_test.go
- modified: pose-mcp/internal/cli/help_test.go
- modified: pose-mcp/internal/cli/history_baseline_test.go
- modified: pose-mcp/internal/cli/history_quiet_test.go
- modified: pose-mcp/internal/cli/historycheck.go
- modified: pose-mcp/internal/cli/identity_test.go
- modified: pose-mcp/internal/cli/import.go
- modified: pose-mcp/internal/cli/import_test.go
- modified: pose-mcp/internal/cli/index_generation_build_test.go
- modified: pose-mcp/internal/cli/index_generation_test.go
- modified: pose-mcp/internal/cli/index_partial_clone_test.go
- modified: pose-mcp/internal/cli/index_recorded_digests_test.go
- modified: pose-mcp/internal/cli/index_show2_seeded_round28_test.go
- modified: pose-mcp/internal/cli/index_test.go
- modified: pose-mcp/internal/cli/index_unreadable_publication_test.go
- modified: pose-mcp/internal/cli/init_install_test.go
- modified: pose-mcp/internal/cli/install.go
- modified: pose-mcp/internal/cli/install_declared_name_test.go
- modified: pose-mcp/internal/cli/install_layout_guard_test.go
- modified: pose-mcp/internal/cli/install_layout_ready_test.go
- modified: pose-mcp/internal/cli/install_layout_test.go
- modified: pose-mcp/internal/cli/install_locale_identity_test.go
- modified: pose-mcp/internal/cli/install_round20_test.go
- modified: pose-mcp/internal/cli/instance_cache_journey_test.go
- modified: pose-mcp/internal/cli/instance_readme_test.go
- modified: pose-mcp/internal/cli/integrated_agency_runtime_pilot_test.go
- modified: pose-mcp/internal/cli/journeys_script_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_journal_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_moves_round31_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_round31_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_round32_unix_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_round33_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_round33_unix_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_round34_linux_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_round36_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_round39_fifo_unix_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_round39_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_round39_unix_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_round40_unix_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_round41_test.go
- modified: pose-mcp/internal/cli/knowledge_archive_round42_test.go
- modified: pose-mcp/internal/cli/knowledge_purge_round32_test.go
- modified: pose-mcp/internal/cli/knowledge_usage_test.go
- modified: pose-mcp/internal/cli/launcher_parity_test.go
- modified: pose-mcp/internal/cli/ledger_sweep_policy_test.go
- modified: pose-mcp/internal/cli/lint_accepted_limits_open_test.go
- modified: pose-mcp/internal/cli/lint_all_catalog_once_test.go
- modified: pose-mcp/internal/cli/lint_delivery_profiles_test.go
- modified: pose-mcp/internal/cli/lint_slug_path_test.go
- modified: pose-mcp/internal/cli/lint_trace_diagnostic_test.go
- modified: pose-mcp/internal/cli/lintspec.go
- modified: pose-mcp/internal/cli/lintspec_design_basis_test.go
- modified: pose-mcp/internal/cli/lintspec_qualified_followup_test.go
- modified: pose-mcp/internal/cli/live_helper_coverage_test.go
- modified: pose-mcp/internal/cli/localization_docs_test.go
- modified: pose-mcp/internal/cli/machine_channel_test.go
- modified: pose-mcp/internal/cli/machinery_test.go
- modified: pose-mcp/internal/cli/maintenance.go
- modified: pose-mcp/internal/cli/managed_docs_test.go
- modified: pose-mcp/internal/cli/manual_layout_reference_test.go
- modified: pose-mcp/internal/cli/manual_respell_test.go
- modified: pose-mcp/internal/cli/mcp_route_parity_test.go
- modified: pose-mcp/internal/cli/mcp_self_update_test.go
- modified: pose-mcp/internal/cli/mcp_sigterm_test.go
- modified: pose-mcp/internal/cli/migrate_dryrun.go
- modified: pose-mcp/internal/cli/migrate_dryrun_round30_test.go
- modified: pose-mcp/internal/cli/migrate_dryrun_test.go
- modified: pose-mcp/internal/cli/migrate_evidence_test.go
- modified: pose-mcp/internal/cli/migrate_layout_args_test.go
- modified: pose-mcp/internal/cli/migrate_layout_stage_test.go
- modified: pose-mcp/internal/cli/milestone_closes_when_reached_test.go
- modified: pose-mcp/internal/cli/module_metadata_fifo_unix_test.go
- modified: pose-mcp/internal/cli/module_metadata_typed_fields_test.go
- modified: pose-mcp/internal/cli/monorepo_recipes_test.go
- modified: pose-mcp/internal/cli/multirepo_agent_flow_test.go
- modified: pose-mcp/internal/cli/native_only_test.go
- modified: pose-mcp/internal/cli/next_work_test.go
- modified: pose-mcp/internal/cli/onboarding_context_test.go
- modified: pose-mcp/internal/cli/operation_results_test.go
- modified: pose-mcp/internal/cli/operator_round34_test.go
- modified: pose-mcp/internal/cli/output_contract_test.go
- modified: pose-mcp/internal/cli/patch_digest_compression_test.go
- modified: pose-mcp/internal/cli/path_cmd_test.go
- modified: pose-mcp/internal/cli/policy_keys_test.go
- modified: pose-mcp/internal/cli/policy_scope_validation_test.go
- modified: pose-mcp/internal/cli/portfolio_projection_test.go
- modified: pose-mcp/internal/cli/print_guard_test.go
- modified: pose-mcp/internal/cli/proc_descendants_round32_linux_test.go
- modified: pose-mcp/internal/cli/proc_kill_round33_linux_test.go
- modified: pose-mcp/internal/cli/progressive_review_test.go
- modified: pose-mcp/internal/cli/proportional_next_action_test.go
- modified: pose-mcp/internal/cli/publicclaims_provenance_test.go
- modified: pose-mcp/internal/cli/publicclaims_test.go
- modified: pose-mcp/internal/cli/publish_ci_test.go
- modified: pose-mcp/internal/cli/publish_remote_round30_test.go
- modified: pose-mcp/internal/cli/publish_remote_round38_test.go
- modified: pose-mcp/internal/cli/publish_round28_test.go
- modified: pose-mcp/internal/cli/publish_round35_test.go
- modified: pose-mcp/internal/cli/publish_round36_test.go
- modified: pose-mcp/internal/cli/publish_signal_unix_test.go
- modified: pose-mcp/internal/cli/quickstart_script_test.go
- modified: pose-mcp/internal/cli/ready_check_trace_test.go
- modified: pose-mcp/internal/cli/reclaims_round34_test.go
- modified: pose-mcp/internal/cli/recovery_integrity_test.go
- modified: pose-mcp/internal/cli/recovery_lock_linux_test.go
- modified: pose-mcp/internal/cli/recurrence_check_clusters_test.go
- modified: pose-mcp/internal/cli/recurrence_effect_test.go
- modified: pose-mcp/internal/cli/release_compatibility_test.go
- modified: pose-mcp/internal/cli/release_evidence_replay_test.go
- modified: pose-mcp/internal/cli/release_lifecycle_test.go
- modified: pose-mcp/internal/cli/release_line_claims_test.go
- modified: pose-mcp/internal/cli/release_manifest_tag_integrity_test.go
- modified: pose-mcp/internal/cli/release_manifests_test.go
- modified: pose-mcp/internal/cli/release_review_regression_test.go
- modified: pose-mcp/internal/cli/release_sufficiency_test.go
- modified: pose-mcp/internal/cli/release_surface_coverage_test.go
- modified: pose-mcp/internal/cli/release_withdraw_test.go
- modified: pose-mcp/internal/cli/remaining_surfaces_coverage_test.go
- modified: pose-mcp/internal/cli/remediation_lineage_test.go
- modified: pose-mcp/internal/cli/rename_confined_round34_unix_test.go
- modified: pose-mcp/internal/cli/report_changed_files_test.go
- modified: pose-mcp/internal/cli/report_limitation_test.go
- modified: pose-mcp/internal/cli/residual_dimensions_test.go
- modified: pose-mcp/internal/cli/residual_triage_test.go
- modified: pose-mcp/internal/cli/residuals_after_1128_test.go
- modified: pose-mcp/internal/cli/resolver_followups_test.go
- modified: pose-mcp/internal/cli/results_operand_round32_test.go
- modified: pose-mcp/internal/cli/review_adapter_containment_test.go
- modified: pose-mcp/internal/cli/review_assurance_cli_test.go
- modified: pose-mcp/internal/cli/review_assurance_proof_cli_test.go
- modified: pose-mcp/internal/cli/review_attempt_ledger_test.go
- modified: pose-mcp/internal/cli/review_attest_preflight_test.go
- modified: pose-mcp/internal/cli/review_attribution_cli_test.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_batch_capture_test.go
- modified: pose-mcp/internal/cli/review_batch_children_linux_test.go
- modified: pose-mcp/internal/cli/review_batch_children_round30_linux_test.go
- modified: pose-mcp/internal/cli/review_batch_children_round34_linux_test.go
- modified: pose-mcp/internal/cli/review_batch_cleanup_round32_test.go
- modified: pose-mcp/internal/cli/review_batch_cleanup_round35_test.go
- modified: pose-mcp/internal/cli/review_batch_cleanup_round38_test.go
- modified: pose-mcp/internal/cli/review_batch_close_rerun_test.go
- modified: pose-mcp/internal/cli/review_batch_close_waits_test.go
- modified: pose-mcp/internal/cli/review_batch_decision_test.go
- modified: pose-mcp/internal/cli/review_batch_families_round32_test.go
- modified: pose-mcp/internal/cli/review_batch_families_round33_test.go
- modified: pose-mcp/internal/cli/review_batch_finish_index_test.go
- modified: pose-mcp/internal/cli/review_batch_finish_round21_test.go
- modified: pose-mcp/internal/cli/review_batch_finish_round22_test.go
- modified: pose-mcp/internal/cli/review_batch_groups_fit_test.go
- modified: pose-mcp/internal/cli/review_batch_instant_test.go
- modified: pose-mcp/internal/cli/review_batch_limit_no_reset_test.go
- modified: pose-mcp/internal/cli/review_batch_lookup_round30_unix_test.go
- modified: pose-mcp/internal/cli/review_batch_nudge_test.go
- modified: pose-mcp/internal/cli/review_batch_parallel_groups_run_test.go
- modified: pose-mcp/internal/cli/review_batch_parallel_round31_test.go
- modified: pose-mcp/internal/cli/review_batch_parallel_round34_test.go
- modified: pose-mcp/internal/cli/review_batch_parallel_round35_test.go
- modified: pose-mcp/internal/cli/review_batch_parallel_round38_linux_test.go
- modified: pose-mcp/internal/cli/review_batch_parallel_round39_linux_test.go
- modified: pose-mcp/internal/cli/review_batch_parallel_round40_test.go
- modified: pose-mcp/internal/cli/review_batch_parallel_setting_problem_test.go
- modified: pose-mcp/internal/cli/review_batch_parallel_test.go
- modified: pose-mcp/internal/cli/review_batch_prepare_followups_test.go
- modified: pose-mcp/internal/cli/review_batch_record_round31_test.go
- modified: pose-mcp/internal/cli/review_batch_records_of_runs_test.go
- modified: pose-mcp/internal/cli/review_batch_recovery_test.go
- modified: pose-mcp/internal/cli/review_batch_refit_round30_test.go
- modified: pose-mcp/internal/cli/review_batch_refused_round21_test.go
- modified: pose-mcp/internal/cli/review_batch_reset_test.go
- modified: pose-mcp/internal/cli/review_batch_resume_refusal_test.go
- modified: pose-mcp/internal/cli/review_batch_round3_status_test.go
- modified: pose-mcp/internal/cli/review_batch_run_followups_test.go
- modified: pose-mcp/internal/cli/review_batch_settlement_test.go
- modified: pose-mcp/internal/cli/review_batch_stash_note_round30_test.go
- modified: pose-mcp/internal/cli/review_batch_stash_note_test.go
- modified: pose-mcp/internal/cli/review_batch_state_round32_test.go
- modified: pose-mcp/internal/cli/review_batch_test.go
- modified: pose-mcp/internal/cli/review_batch_trace_gate_test.go
- modified: pose-mcp/internal/cli/review_batch_triage_carry_test.go
- modified: pose-mcp/internal/cli/review_batch_triage_file_round30_test.go
- modified: pose-mcp/internal/cli/review_batch_triage_file_test.go
- modified: pose-mcp/internal/cli/review_batch_triage_read_test.go
- modified: pose-mcp/internal/cli/review_batch_triage_round20_test.go
- modified: pose-mcp/internal/cli/review_batch_triage_round32_test.go
- modified: pose-mcp/internal/cli/review_batch_triage_round33_test.go
- modified: pose-mcp/internal/cli/review_batch_triage_round35_test.go
- modified: pose-mcp/internal/cli/review_batch_triage_round36_test.go
- modified: pose-mcp/internal/cli/review_batch_triage_round36_unix_test.go
- modified: pose-mcp/internal/cli/review_batch_triage_write_test.go
- modified: pose-mcp/internal/cli/review_batch_unengaged_test.go
- modified: pose-mcp/internal/cli/review_batch_wait_reason_test.go
- modified: pose-mcp/internal/cli/review_batch_waits_test.go
- modified: pose-mcp/internal/cli/review_check_history_test.go
- modified: pose-mcp/internal/cli/review_closeout_test.go
- modified: pose-mcp/internal/cli/review_conclude_test.go
- modified: pose-mcp/internal/cli/review_convergence_flow_test.go
- modified: pose-mcp/internal/cli/review_convergence_round33_test.go
- modified: pose-mcp/internal/cli/review_convergence_test.go
- modified: pose-mcp/internal/cli/review_criterion_disposition_test.go
- modified: pose-mcp/internal/cli/review_dispatch_layout2_test.go
- modified: pose-mcp/internal/cli/review_dispatch_test.go
- modified: pose-mcp/internal/cli/review_domain_preflight_test.go
- modified: pose-mcp/internal/cli/review_draft_check_test.go
- modified: pose-mcp/internal/cli/review_follow_ups_test.go
- modified: pose-mcp/internal/cli/review_independence_wording_test.go
- modified: pose-mcp/internal/cli/review_policy_adoption_test.go
- modified: pose-mcp/internal/cli/review_reap_test.go
- modified: pose-mcp/internal/cli/review_run_continuity_test.go
- modified: pose-mcp/internal/cli/review_run_provenance_test.go
- modified: pose-mcp/internal/cli/review_scope_operation_view_test.go
- modified: pose-mcp/internal/cli/review_seal_readiness_test.go
- modified: pose-mcp/internal/cli/review_self_test.go
- modified: pose-mcp/internal/cli/review_trust_reuse_cli_test.go
- modified: pose-mcp/internal/cli/reviewer_independence_round30_test.go
- modified: pose-mcp/internal/cli/reviewer_independence_round31_test.go
- modified: pose-mcp/internal/cli/reviewer_independence_round32_test.go
- modified: pose-mcp/internal/cli/reviewer_independence_routing_test.go
- modified: pose-mcp/internal/cli/roadmap_check_gate_test.go
- modified: pose-mcp/internal/cli/rule_extension_resolver_test.go
- modified: pose-mcp/internal/cli/runtime_host_test.go
- modified: pose-mcp/internal/cli/runtime_limits_linux_test.go
- modified: pose-mcp/internal/cli/runtime_limits_test.go
- modified: pose-mcp/internal/cli/schema_of_layout_test.go
- modified: pose-mcp/internal/cli/self_update_handoff_test.go
- modified: pose-mcp/internal/cli/self_update_release_test.go
- modified: pose-mcp/internal/cli/semantic_suggest_test.go
- modified: pose-mcp/internal/cli/setup_test.go
- modified: pose-mcp/internal/cli/shell_operand_round31_test.go
- modified: pose-mcp/internal/cli/shipped_profiles_schema_test.go
- modified: pose-mcp/internal/cli/skills_check_test.go
- modified: pose-mcp/internal/cli/skills_link_layout_test.go
- modified: pose-mcp/internal/cli/source_coverage_parity_test.go
- modified: pose-mcp/internal/cli/spec_facts_binding_test.go
- modified: pose-mcp/internal/cli/spec_format_replace_round31_test.go
- modified: pose-mcp/internal/cli/spec_format_round20_test.go
- modified: pose-mcp/internal/cli/spec_format_test.go
- modified: pose-mcp/internal/cli/spec_phases_test.go
- modified: pose-mcp/internal/cli/spec_surface_test.go
- modified: pose-mcp/internal/cli/spec_transfer_test.go
- modified: pose-mcp/internal/cli/specs_cmd_test.go
- modified: pose-mcp/internal/cli/specs_parallel_test.go
- modified: pose-mcp/internal/cli/stack_catalog_test.go
- modified: pose-mcp/internal/cli/stack_manifest_test.go
- modified: pose-mcp/internal/cli/stack_seed_test.go
- modified: pose-mcp/internal/cli/start_test.go
- modified: pose-mcp/internal/cli/state_attention_test.go
- modified: pose-mcp/internal/cli/state_governance_test.go
- modified: pose-mcp/internal/cli/state_hooks_integration_test.go
- modified: pose-mcp/internal/cli/state_hooks_test.go
- modified: pose-mcp/internal/cli/state_test.go
- modified: pose-mcp/internal/cli/storage_cleanup_batch_test.go
- modified: pose-mcp/internal/cli/storage_cleanup_test.go
- modified: pose-mcp/internal/cli/storage_producers_test.go
- modified: pose-mcp/internal/cli/storage_retention_test.go
- modified: pose-mcp/internal/cli/storage_scale_test.go
- modified: pose-mcp/internal/cli/storage_test.go
- modified: pose-mcp/internal/cli/suggest_changes_test.go
- modified: pose-mcp/internal/cli/suggest_review_regression_test.go
- modified: pose-mcp/internal/cli/supervisor_log_test.go
- modified: pose-mcp/internal/cli/surface_check_test.go
- modified: pose-mcp/internal/cli/tail_buffer_round35_test.go
- modified: pose-mcp/internal/cli/telemetry.go
- modified: pose-mcp/internal/cli/trace_lint_test.go
- modified: pose-mcp/internal/cli/trace_replay_test.go
- modified: pose-mcp/internal/cli/trace_test_refs_test.go
- modified: pose-mcp/internal/cli/typed_diagnostics_test.go
- modified: pose-mcp/internal/cli/update_dryrun_test.go
- modified: pose-mcp/internal/cli/update_layout_test.go
- modified: pose-mcp/internal/cli/update_preview_test.go
- modified: pose-mcp/internal/cli/update_reports_delivered_state_test.go
- modified: pose-mcp/internal/cli/upgrade_test.go
- modified: pose-mcp/internal/cli/usage_test.go
- modified: pose-mcp/internal/cli/validate_carry_base_round31_test.go
- modified: pose-mcp/internal/cli/validate_carry_cache_round30_unix_test.go
- modified: pose-mcp/internal/cli/validate_carry_cache_round31_test.go
- modified: pose-mcp/internal/cli/validate_carry_cache_test.go
- modified: pose-mcp/internal/cli/validate_carry_round34_test.go
- modified: pose-mcp/internal/cli/validate_carry_round36_test.go
- modified: pose-mcp/internal/cli/validate_carry_test.go
- modified: pose-mcp/internal/cli/validate_cgroup_containment_test.go
- modified: pose-mcp/internal/cli/validate_concurrent_test.go
- modified: pose-mcp/internal/cli/validate_foreign_env_test.go
- modified: pose-mcp/internal/cli/validate_guardrails_test.go
- modified: pose-mcp/internal/cli/validate_hint_round32_test.go
- modified: pose-mcp/internal/cli/validate_index_residuals_test.go
- modified: pose-mcp/internal/cli/validate_jobs_progress_test.go
- modified: pose-mcp/internal/cli/validate_machine_jobs_test.go
- modified: pose-mcp/internal/cli/validate_material_worktree_test.go
- modified: pose-mcp/internal/cli/validate_output_alias_test.go
- modified: pose-mcp/internal/cli/validate_prefix_round32_test.go
- modified: pose-mcp/internal/cli/validate_progress_test.go
- modified: pose-mcp/internal/cli/validate_reads_index_test.go
- modified: pose-mcp/internal/cli/validate_results_link_round33_unix_test.go
- modified: pose-mcp/internal/cli/validate_results_test.go
- modified: pose-mcp/internal/cli/validate_root_and_nodemodules_test.go
- modified: pose-mcp/internal/cli/validate_scope_test.go
- modified: pose-mcp/internal/cli/validation_cost_test.go
- modified: pose-mcp/internal/cli/validation_matrix_patterns_test.go
- modified: pose-mcp/internal/cli/vision_test.go
- modified: pose-mcp/internal/cli/workspace_alias_test.go
- modified: pose-mcp/internal/cli/writer_publication_test.go
- modified: pose-mcp/internal/cli/settings_open_batch_round31_test.go
- modified: pose-mcp/internal/cli/settings_open_batch_test.go
- modified: pose-mcp/internal/cli/settings_reference_pointers_test.go
- modified: pose-mcp/internal/cli/settings_round40_test.go
- modified: pose-mcp/internal/cli/doctor_commit_graph.go
- modified: pose-mcp/internal/cli/doctor.go
- modified: pose-mcp/internal/cli/doctor_commit_graph_test.go
- modified: pose-mcp/internal/cli/doctor_remediation_test.go
- modified: pose-mcp/internal/cli/project_id_directory_name_test.go
- modified: pose-mcp/internal/cli/settings_cmd_test.go
- modified: pose-mcp/internal/cli/review_batch_parallel.go
- modified: pose-mcp/internal/cli/batch_child_gate_round32_test.go
- modified: pose-mcp/cmd/pose/main.go
- created: .pose/execution/starts/pose-cli-tests-run-in-parallel.json
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/usage.go
- modified: pose-mcp/internal/cli/runtime_host.go
- modified: pose-mcp/internal/cli/cli_test.go
- created: pose-mcp/internal/cli/invocation_test.go
- modified: pose-mcp/internal/cli/locale.go

### Delivery targets
- capability:cli-tests-run-in-parallel module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 passa diretório e ambiente à entrada da CLI e testa fallback, versão, roteamento e uso. R2 migra testes sem alterar variáveis globais ou diretório. R3 compara a fatia migrada e registra o que ainda exigir a suíte completa.

### Execution log

- self-review: at=2027-01-02T00:11:12Z session=same passes=2 findings=3 fixed=3 stop=clean

2027-01-01 · R1, R2 e R3. Sobre 758e48eca.

- Comandos que procuravam o projeto pelo diretório do processo agora partem da invocação: amend, cleanup, commit, delegate, fixes, history-check, import, lint-spec e telemetry. O lote de revisão deixou de trocar o diretório do processo a cada passo. Nenhum código de produção da CLI chama `os.Chdir`.
- `--parallel`, `--independence` e a retenção de fechamentos do lote eram variáveis do pacote e passaram a pertencer à execução. O catálogo de `lint-spec --all` passou a valer só para a raiz lida.
- Os testes trocaram o auxiliar que mudava o diretório por `invocationIn`. De 2.096 testes, 1.581 rodam em paralelo. Antes eram 47.
- Os auxiliares de lote e de proveniência definiam um cofre de chaves e uma sessão por teste. `TestMain` passou a definir os dois uma vez, fora do cofre da pessoa.
- Medição em máquina de 4 CPUs, pacote inteiro: 794 s antes e 426 s depois. Os testes convertidos passaram sob o detector de corridas, em ordem embaralhada.

Achados da própria revisão, todos corrigidos. Um teste convertido rodava dentro de outro e chamava `Parallel` duas vezes. A retenção global de fechamentos deixava um lote segurar o fechamento de outro, o que só aparecia sob carga. Dois testes dependiam de não haver sessão conhecida e agora declaram isso.

Limites: restam 291 `t.Setenv` e 11 trocas de diretório. Parte é o próprio objeto do teste (`PATH`, `TMPDIR`, variáveis do Git e processos filhos). O restante depende de funções de `internal/pose` que leem o ambiente, sobretudo as de resolução de projeto.

### Decision D1
- Basis: R3
- A cobertura foi mantida integralmente. Testes que trocam funções do pacote, o ambiente ou o diretório continuam seriais, porque o Go os executa antes do lote paralelo e eles não interferem nele.

### Decision D2
- Basis: R1
- O estado de uma execução do lote viaja com ela, em `batchRunOptions` e no escopo, sem entrar no registro gravado.

2026-12-28 · Continuidade 13. Cinco testes adicionais de settings executam em paralelo. Os dois de alteração com lote aberto usam Invocation e repositórios separados, sem trocar o diretório global nem a data dos commits do processo. Quatro rodadas passaram com parallel=5. Restam testes que dependem de inDir e do ambiente. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. A série alternada revelou interferência no limite mutável de histórico Git. doctorInvocation recebe o limite por chamada, com constante 500 em produção. A série com interferência foi descartada. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12. O diagnóstico inicial e a reverificação após doctor --fix usam a mesma Invocation. As fixtures de remediação e commit-graph recebem o próprio diretório. Há 27 novos testes paralelos. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12, a partir de knowledge:pose-continuation-11. Cinco testes de settings executam em paralelo com diretórios privados. O teste que executa check permanece serial. Verificações e limites em knowledge:pose-continuation-12.

2026-12-28 — R1 e R2. A invocação injetada misturava idiomas no comando
desconhecido e ignorava um registro de filho vazio. O renderer passou a
consultar o ambiente injetado. Só a entrada nativa consome o descritor
herdado. A primeira comparação do binário detectou que a entrada ainda
construía uma invocação sem o leitor nativo e recusava o byte 1. Corrigida
a entrada e adicionado teste do executável. Nove pares idênticos contra
2b1f68f6b, incluindo três localidades, ausência de registro, byte 1, byte 0,
EOF, valor vazio e descritor negativo. Sem executar revisão. R3 pendente.

A entrada Invocation.Main recebe diretório, ambiente e consulta de variáveis.
A entrada legada fornece os valores do processo. O dispatcher, o roteamento,
a localidade e o registro de uso passaram a usar a invocação. O protocolo
de registro de filhos e subcomandos nativos ainda dependem do processo.
Quatro casos de versão e comando inválido passaram a executar em paralelo.

### Requirement trace

- R1 [deferred-integration: restam leituras diretas do ambiente em subcomandos e em internal/pose, e argumentos de arquivo relativos em comandos que recebem só a raiz] test:TestInvocationIsolatesRootsAndRouting test:TestInvocationRejectsUnregisteredChild test:TestNativeBatchChildRegistration
- R2 [deferred-integration: restam 291 t.Setenv e 11 trocas de diretório] test:TestCLILocaleSelectionAndFallback test:TestABatchChildWaitsForItsRegistration test:TestVersionWorksOutsideRepo test:TestUnknownCommandExit2 test:TestDoctorFixApplyAppliesAndRechecksAndIsIdempotent test:TestDoctorRecommendsTheCommitGraph
- R3 [satisfied] test:TestVersionWithPathArgReportsRecordedEngineVersion

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
