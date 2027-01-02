---
slug: pose-engine-core-package-and-import-rule
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-capability-package-pilot-settings
remediates:
priority: 28
components: pose-mcp
task_type: refactor
delivers: capability:engine-core-package-and-import-rule
surface: standard
---

# Spec: Núcleo do motor e regra de dependências

## 1. Intent

### Goal

Identidade de artefatos, `Files`, leitura governada, digests e journal de operação formam um pacote `core` que não importa nenhuma capacidade, e um teste de imports impõe a direção das dependências entre pacotes.

### Business value

Sem núcleo e sem regra verificada, cada extração por capacidade volta a acoplar. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist. Efeitos externos (Git, processos, rede, relógio) entram por interfaces pequenas.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O pacote `core` não importa `internal/pose`, `internal/cli` nem pacotes de capacidade.
- R2: Um teste falha quando uma capacidade importa outra contra a direção declarada.
- R3: Git, processos e relógio são acessados por interfaces de `core`, com implementações nativas.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/cli/vision.go
- created: pose-mcp/internal/core/instance.go
- modified: pose-mcp/internal/pose/governance_history_batch.go
- modified: pose-mcp/internal/pose/layout_report.go
- modified: pose-mcp/internal/pose/review_bundle_attest.go
- modified: pose-mcp/internal/pose/review_bundle_engine_dirs_test.go
- modified: pose-mcp/internal/pose/review_bundle_seal.go
- modified: pose-mcp/internal/pose/review_subject_classes.go
- modified: pose-mcp/internal/pose/storage_reference_sources.go
- modified: pose-mcp/internal/pose/testdata/pose_path_literals.json
- modified: pose-mcp/internal/scaffold/gen/main.go
- created: pose-mcp/internal/core/main_test.go
- modified: pose-mcp/internal/cli/action.go
- modified: pose-mcp/internal/cli/adopt.go
- modified: pose-mcp/internal/cli/adoption_metrics.go
- modified: pose-mcp/internal/cli/amend.go
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/assess.go
- modified: pose-mcp/internal/cli/capability_triggers.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/cleanup.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/cliout/steps.go
- modified: pose-mcp/internal/cli/close_commit.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/cli/closeout_verdict_cache.go
- modified: pose-mcp/internal/cli/commit.go
- modified: pose-mcp/internal/cli/configuration_review.go
- modified: pose-mcp/internal/cli/delegate.go
- modified: pose-mcp/internal/cli/delegate_handoff.go
- modified: pose-mcp/internal/cli/delegate_task.go
- modified: pose-mcp/internal/cli/docs_review.go
- modified: pose-mcp/internal/cli/docs_sync.go
- modified: pose-mcp/internal/cli/doctor_commit_graph.go
- modified: pose-mcp/internal/cli/dora_events.go
- modified: pose-mcp/internal/cli/dora_metrics.go
- modified: pose-mcp/internal/cli/estimate.go
- modified: pose-mcp/internal/cli/fixes.go
- modified: pose-mcp/internal/cli/followups.go
- modified: pose-mcp/internal/cli/governance_stats.go
- modified: pose-mcp/internal/cli/harness_evidence.go
- modified: pose-mcp/internal/cli/historycheck.go
- modified: pose-mcp/internal/cli/identity.go
- modified: pose-mcp/internal/cli/import.go
- modified: pose-mcp/internal/cli/init_delegation.go
- modified: pose-mcp/internal/cli/insights.go
- modified: pose-mcp/internal/cli/install.go
- modified: pose-mcp/internal/cli/issuer.go
- modified: pose-mcp/internal/cli/lintspec.go
- modified: pose-mcp/internal/cli/migrate_dryrun.go
- modified: pose-mcp/internal/cli/portfolio_projection.go
- modified: pose-mcp/internal/cli/recurrence_effect.go
- modified: pose-mcp/internal/cli/review_attribution.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_batch_triage.go
- modified: pose-mcp/internal/cli/review_closeout.go
- modified: pose-mcp/internal/cli/review_conclude.go
- modified: pose-mcp/internal/cli/review_draft_check.go
- modified: pose-mcp/internal/cli/review_groups.go
- modified: pose-mcp/internal/cli/review_request.go
- modified: pose-mcp/internal/cli/review_run_provenance.go
- modified: pose-mcp/internal/cli/runtime_host.go
- modified: pose-mcp/internal/cli/scaffold.go
- modified: pose-mcp/internal/cli/semantic_suggest.go
- modified: pose-mcp/internal/cli/settings_cmd.go
- modified: pose-mcp/internal/cli/setup.go
- modified: pose-mcp/internal/cli/spec_format.go
- modified: pose-mcp/internal/cli/specs_parallel.go
- modified: pose-mcp/internal/cli/state.go
- modified: pose-mcp/internal/cli/state_providers.go
- modified: pose-mcp/internal/cli/state_refresh.go
- modified: pose-mcp/internal/cli/storage_cleanup.go
- modified: pose-mcp/internal/cli/trace_replay.go
- modified: pose-mcp/internal/cli/usage.go
- modified: pose-mcp/internal/cli/validate_carry.go
- modified: pose-mcp/internal/cli/validate_progress.go
- modified: pose-mcp/internal/cli/validate_scope.go
- created: pose-mcp/internal/core/audit.go
- created: pose-mcp/internal/core/audit_test.go
- modified: pose-mcp/internal/mcpserver/pagination.go
- modified: pose-mcp/internal/mcpserver/server.go
- modified: pose-mcp/internal/mcpserver/transport.go
- modified: pose-mcp/internal/mcpserver/validate_orchestration.go
- modified: pose-mcp/internal/observability/log.go
- modified: pose-mcp/internal/pose/action_resolution.go
- modified: pose-mcp/internal/pose/activity.go
- modified: pose-mcp/internal/pose/bounded_cache.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/pose/delegated_review_adoption.go
- modified: pose-mcp/internal/pose/delegated_verdicts.go
- modified: pose-mcp/internal/pose/delegation_active.go
- modified: pose-mcp/internal/pose/delegation_events.go
- modified: pose-mcp/internal/pose/delegation_list.go
- modified: pose-mcp/internal/pose/delivery_integrity.go
- modified: pose-mcp/internal/pose/design_delta.go
- modified: pose-mcp/internal/pose/discovery.go
- modified: pose-mcp/internal/pose/docs.go
- modified: pose-mcp/internal/pose/docs_sync.go
- modified: pose-mcp/internal/pose/followup_candidates.go
- modified: pose-mcp/internal/pose/git_batch.go
- modified: pose-mcp/internal/pose/git_conversion.go
- modified: pose-mcp/internal/pose/git_worktree_reads.go
- modified: pose-mcp/internal/pose/governance_outcomes.go
- modified: pose-mcp/internal/pose/governance_read_view_d7_probe_test.go
- modified: pose-mcp/internal/pose/governance_read_view_git.go
- modified: pose-mcp/internal/pose/governance_read_view_integration_test.go
- modified: pose-mcp/internal/pose/governance_read_view_probe_test.go
- modified: pose-mcp/internal/pose/governance_read_view_stream.go
- modified: pose-mcp/internal/pose/governance_root_vector_files.go
- modified: pose-mcp/internal/pose/housekeeping.go
- modified: pose-mcp/internal/pose/insights.go
- modified: pose-mcp/internal/pose/instance_layout.go
- modified: pose-mcp/internal/pose/integration.go
- modified: pose-mcp/internal/pose/layout_migration.go
- modified: pose-mcp/internal/pose/layout_stage.go
- modified: pose-mcp/internal/pose/legacy_ledger.go
- modified: pose-mcp/internal/pose/next_work.go
- modified: pose-mcp/internal/pose/obligation_projection.go
- modified: pose-mcp/internal/pose/operation_git.go
- modified: pose-mcp/internal/pose/release_manifest_integrity.go
- modified: pose-mcp/internal/pose/relocation_journal.go
- modified: pose-mcp/internal/pose/review_batch_head.go
- modified: pose-mcp/internal/pose/review_batch_records.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_conclusions.go
- modified: pose-mcp/internal/pose/review_dispatch_gitlinks.go
- modified: pose-mcp/internal/pose/review_path_attribution.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- modified: pose-mcp/internal/pose/review_shim_linux.go
- modified: pose-mcp/internal/pose/review_tree_windows.go
- modified: pose-mcp/internal/pose/review_trust_time.go
- modified: pose-mcp/internal/pose/review_write_scope.go
- modified: pose-mcp/internal/pose/roots.go
- modified: pose-mcp/internal/pose/spec_need.go
- modified: pose-mcp/internal/pose/spec_phases.go
- modified: pose-mcp/internal/pose/spec_trailers.go
- modified: pose-mcp/internal/pose/start_lock.go
- modified: pose-mcp/internal/pose/state.go
- modified: pose-mcp/internal/pose/techdebt.go
- modified: pose-mcp/internal/pose/test_catalog.go
- modified: pose-mcp/internal/usage/verdict.go
- modified: pose-mcp/internal/validate/execute.go
- modified: pose-mcp/internal/worktreeruntime/endpoint_windows.go
- modified: pose-mcp/internal/worktreeruntime/runtime.go
- modified: pose-mcp/internal/pose/release_recovery.go
- modified: pose-mcp/internal/pose/release_sufficiency.go
- modified: pose-mcp/internal/pose/review_bundle_verify.go
- modified: pose-mcp/internal/pose/review_reap_linux.go
- modified: pose-mcp/internal/pose/storage_cleanup.go
- modified: pose-mcp/internal/pose/storage_inventory.go
- modified: pose-mcp/internal/pose/storage_maintenance.go
- modified: pose-mcp/internal/pose/storage_retention.go
- modified: pose-mcp/internal/cli/action_resolve.go
- modified: pose-mcp/internal/cli/contribute.go
- modified: pose-mcp/internal/cli/delegate_wait.go
- modified: pose-mcp/internal/cli/delegate_watch.go
- modified: pose-mcp/internal/cli/extension.go
- modified: pose-mcp/internal/cli/maintenance.go
- modified: pose-mcp/internal/cli/publish.go
- modified: pose-mcp/internal/cli/publish_ci.go
- modified: pose-mcp/internal/cli/report.go
- modified: pose-mcp/internal/cli/report_limitation.go
- modified: pose-mcp/internal/cli/review_batch_parallel.go
- modified: pose-mcp/internal/cli/runtime_cmd.go
- modified: pose-mcp/internal/cli/runtime_limits_linux.go
- modified: pose-mcp/internal/cli/validate.go
- modified: pose-mcp/internal/mcpserver/delegate_tools.go
- modified: pose-mcp/internal/pose/delegation_hook.go
- modified: pose-mcp/internal/pose/delegation_routing.go
- modified: pose-mcp/internal/pose/delegation_task.go
- modified: pose-mcp/internal/pose/review_attempt_ledger.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_dispatch_unix.go
- modified: pose-mcp/internal/pose/review_dispatch_windows.go
- modified: pose-mcp/internal/usage/usage.go
- modified: pose-mcp/internal/pose/cli.go
- modified: pose-mcp/internal/cli/doctor.go
- modified: pose-mcp/internal/pose/engine_reads_raw_history_test.go
- created: pose-mcp/internal/core/README.md
- created: .pose/execution/starts/pose-engine-core-package-and-import-rule.json
- created: pose-mcp/internal/core/effects.go
- created: pose-mcp/internal/core/identity.go
- created: pose-mcp/internal/core/files.go
- created: pose-mcp/internal/core/core_test.go
- modified: pose-mcp/internal/pose/spec.go
- modified: pose-mcp/internal/pose/artifact_ref.go
- modified: pose-mcp/internal/pose/operation_files.go
- modified: pose-mcp/internal/pose/git_snapshot_integrity.go
- modified: pose-mcp/internal/pose/spec_transfer.go
- modified: pose-mcp/internal/pose/governance_read_view.go

### Delivery targets
- capability:engine-core-package-and-import-rule module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 e R2 usam AST de imports e casos negativos. R3 exercita relógio fixo, cancelamento de processos e ambiente Git sob variáveis herdadas. Comparar saídas com o binário anterior sem alterar ou selar bundles reais.

### Execution log

- self-review: at=2027-01-01T22:47:41Z session=same passes=1 findings=0 fixed=0 stop=clean

2027-01-01 · R3. Comparação do binário de cada commit de código da spec com o do commit anterior, sem mudança de código nesta passagem. São sete commits. O de 4bda211ef gerou um executável idêntico ao anterior (mesmo SHA-256).

- Duas instâncias sintéticas, seis pares, 540 comandos executados com os dois binários, com índice reconstruído, bundles selados e verificados. Códigos, saídas e todos os arquivos gravados são iguais depois de normalizar horários, durações e identificadores de visão, que já variam entre duas execuções do mesmo binário. `state --attention` publica também os próprios tempos e um digest sobre eles. Sem esses campos, é igual nos seis pares. Em um par, `validate --strict` trocou a ordem de duas linhas de tempo.
- Clone deste repositório, três pares (4216ccb94→83be9a6d2, 387f0758b→c690bfc66, cc783158f→67d137704). Bundles e planos de revisão de quatro specs reais são idênticos byte a byte. `surface-check` recusa nos dois lados com a mesma mensagem, porque um conjunto de mudanças antigo não se verifica no clone.

Limites: a selagem foi comparada apenas nas instâncias sintéticas, sem alterar bundles reais. Os outros três pares não foram repetidos no clone, pelo custo.

### Decision D1
- Basis: R3
- A comparação é feita commit a commit contra o anterior. Entre o primeiro e o último commit da spec há entregas de outras specs que mudam saídas de propósito.

2026-12-30 · Continuidade 14. Centralizado o nome físico da instância em core. Reduzidas as ocorrências literais nos consumidores e mantida a grafia histórica dos registros. Evidências e limites em knowledge:pose-continuation-14.

2026-12-28 · Continuidade 13. A auditoria de processos voltou a localizar os dois executores extraídos em delegation e validate e recusa um segundo lançamento sob a mesma classificação. TestMain de core isola os testes Git. Passaram core, testgit, os testes de direção, relógio, limite de Store e lançamento de Git. Restam efeitos fora de core. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. O inventário por tipo identificou 215 chamadas de execução em *exec.Cmd no alvo Linux. Os adaptadores passam a usar Processes. A leitura do relógio e o valor de método Now passam por Clock. AuditBudget contabiliza reservas de auditoria entre raízes. TestCoreWallClockBoundary e TestCoreAuditBudget passaram sob race. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12, após knowledge:pose-continuation-11. R3. As 19 consultas de relógio em recuperação e avaliação de releases, inventário, retenção, limpeza e manutenção de armazenamento e verificação Linux usam core.Clock por engineEffects. A resolução de HEAD da projeção também usa Processes.Output. A auditoria dos demais comandos continua aberta. Verificações em knowledge:pose-continuation-12.

2026-12-28 — knowledge:pose-continuation-10. R1–3. Os 29 pontos diretos de construção de processos dos adaptadores internos usam core.Processes. TestCoreProcessConstruction verifica os imports de os/exec e os seletores em todas as plataformas. TestTheLaunchScanSeesEveryForm mantém a auditoria de Git, inclusive construtores usados como valor. TestCoreNativeProcesses cobre cancelamento e saída. Uma fixture de reviewBundleFixture sem bloqueios gerou a mesma saída de 12.551 bytes em review bundle spec:backend --json nos binários 2e797b7e5 e candidato, incluindo digest e identificador. Sem atestado de equivalência de todos os bundles reais.

2026-12-28 — R3. Execução das duas rotas de subprocesso da CLI por
Processes.Run, relógio de varredura da visão por Clock e custo dos metadados
dos diretórios compartilhado em core. A construção dos comandos continua
visível ao verificador de lançamentos. Em fixture proj.index-build,
index --no-reuse produziu oito arquivos JSON idênticos, mesma saída e
código 0 antes e depois. Faltam auditoria completa e paridade dos bundles.

2026-12-27 — Extraídos a gramática de identidade, digests, interfaces de arquivos,
entradas do journal de preview, metadados de leitura, Git de histórico bruto e
portas nativas. Permanecem no adaptador a auditoria e a execução do preview.
O teste de processos apontou o nome antigo de DelegationAvailabilityOfContext
e confundiu o lookup de dependências opcionais com outro Git em doctor.
A consulta agora discrimina literalmente bwrap e socat. O teste continua a
recusar duas chamadas Git pela mesma exceção. O piloto comparou respostas
MCP de initialize, tools/list e pose_next com projeto explícito, sem
revisão ou selagem real. Faltam equivalência completa de índices e bundles
re-selados e migração dos demais pontos de efeito.

### Requirement trace

- R1 [satisfied] test:TestCoreDirection
- R2 [satisfied] test:TestCoreDirection
- R3 [satisfied] test:TestCoreEffects test:TestCoreDirectoryAuditCharge test:TestGitCommandReadsRawHistory test:TestCoreWallClockBoundary test:TestCoreAuditBudget test:TestCoreProcessConstruction

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
