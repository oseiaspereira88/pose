---
slug: pose-delegation-package
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-review-package-selection-decision-audit
remediates:
priority: 31
components: pose-mcp
task_type: refactor
delivers: capability:delegation-package
surface: standard
---

# Spec: Pacote de delegação

## 1. Intent

### Goal

Execução delegada, runs, provas, roteamento e continuidade formam um pacote próprio que depende de revisão, e não o contrário.

### Business value

Delegação soma ~5 mil linhas espalhadas entre `delegation*`, `delegated*`, `review_dispatch` e `review_run_*`. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist. Isso inclui os briefs: cada versão de `review-brief/1` a `review-brief/18` (spec pose-review-brief-18-names-the-refusal-cause) renderiza os mesmos bytes, conferidos pelos goldens.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O pacote de delegação concentra dispatch, runs, provas, roteamento e continuidade.
- R2: Revisão não importa delegação.
- R3: A CLI e o MCP usam os casos de uso tipados do pacote.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/delegation/budget.go
- created: pose-mcp/internal/delegation/budget_test.go
- modified: pose-mcp/internal/mcpserver/review_run_provenance_test.go
- modified: pose-mcp/internal/pose/review_reap_linux.go
- modified: pose-mcp/internal/pose/review_reap_linux_test.go
- modified: pose-mcp/internal/cli/delegate_task_test.go
- created: pose-mcp/internal/core/capture.go
- created: pose-mcp/internal/delegation/claim.go
- created: pose-mcp/internal/delegation/claim_test.go
- created: pose-mcp/internal/delegation/history.go
- created: pose-mcp/internal/delegation/process.go
- created: pose-mcp/internal/delegation/process_test.go
- modified: pose-mcp/internal/pose/review_adapter_containment.go
- modified: pose-mcp/internal/pose/review_adapter_containment_test.go
- modified: pose-mcp/internal/pose/review_dispatch_gitlinks.go
- modified: pose-mcp/internal/pose/review_dispatch_unix.go
- created: pose-mcp/internal/delegation/records.go
- created: pose-mcp/internal/delegation/records_test.go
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
- modified: pose-mcp/internal/pose/resume_residuals_after_1128_test.go
- modified: pose-mcp/internal/pose/review_adapter_containment_regression_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_groups_test.go
- modified: pose-mcp/internal/pose/review_private_placement_test.go
- modified: pose-mcp/internal/pose/review_result_return_paths_test.go
- modified: pose-mcp/internal/pose/review_resume_race_test.go
- modified: pose-mcp/internal/pose/review_rounds.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/review_run_continuity_test.go
- created: pose-mcp/internal/delegation/continuity.go
- modified: pose-mcp/internal/cli/delegate.go
- created: .pose/execution/starts/pose-delegation-package.json
- modified: pose-mcp/internal/pose/delegation_identity.go
- modified: pose-mcp/internal/pose/delegation_env.go
- modified: pose-mcp/internal/pose/delegation_routing.go
- modified: pose-mcp/internal/pose/delegation_policy.go
- modified: pose-mcp/internal/pose/delegation_wait.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- created: pose-mcp/internal/delegation/routing.go
- created: pose-mcp/internal/delegation/env.go
- created: pose-mcp/internal/delegation/wait.go
- created: pose-mcp/internal/delegation/proof.go
- created: pose-mcp/internal/delegation/dispatch.go
- created: pose-mcp/internal/delegation/delegation_test.go
- modified: pose-mcp/internal/mcpserver/delegate_tools.go
- modified: pose-mcp/internal/cli/delegate_wait.go
- created: pose-mcp/internal/delegation/README.md
- modified: pose-mcp/ARCHITECTURE.md
- modified: README.md
- modified: .pose/governance/validation-matrix.json
- modified: pose-mcp/internal/cli/action.go
- modified: pose-mcp/internal/cli/close_commit_test.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/cli/closeout_terminal_verification_test.go
- modified: pose-mcp/internal/cli/closeout_unstable_inputs_test.go
- modified: pose-mcp/internal/cli/delegate_handoff.go
- modified: pose-mcp/internal/cli/delegate_review_group_test.go
- modified: pose-mcp/internal/cli/delegate_task_detach_test.go
- modified: pose-mcp/internal/cli/delegated_review_capability_test.go
- modified: pose-mcp/internal/cli/delegated_review_expired_session_test.go
- modified: pose-mcp/internal/cli/init_delegation.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_closeout.go
- created: pose-mcp/internal/cli/review_dispatch_layout2_test.go
- modified: pose-mcp/internal/cli/review_dispatch_test.go
- modified: pose-mcp/internal/cli/start.go
- created: pose-mcp/internal/core/digest.go
- created: pose-mcp/internal/core/operation.go
- created: pose-mcp/internal/core/owner.go
- created: pose-mcp/internal/delegation/attempts.go
- created: pose-mcp/internal/delegation/attempts_test.go
- created: pose-mcp/internal/delegation/claude_sandboxed_profile_test.go
- created: pose-mcp/internal/delegation/claude_sandboxed_review_test.go
- created: pose-mcp/internal/delegation/containment.go
- created: pose-mcp/internal/delegation/continuity_policy.go
- created: pose-mcp/internal/delegation/delegation_capture_failure_test.go
- created: pose-mcp/internal/delegation/delegation_events_codex_round31_test.go
- created: pose-mcp/internal/delegation/delegation_events_incomplete_test.go
- created: pose-mcp/internal/delegation/delegation_events_n84_round31_test.go
- created: pose-mcp/internal/delegation/delegation_events_n904_round31_test.go
- created: pose-mcp/internal/delegation/delegation_events_round30_test.go
- created: pose-mcp/internal/delegation/delegation_events_round32_test.go
- created: pose-mcp/internal/delegation/delegation_events_round33_test.go
- created: pose-mcp/internal/delegation/delegation_events_round34_test.go
- created: pose-mcp/internal/delegation/delegation_events_round36_test.go
- created: pose-mcp/internal/delegation/delegation_events_test.go
- created: pose-mcp/internal/delegation/delegation_handoff_test.go
- created: pose-mcp/internal/delegation/delegation_retry_at_test.go
- created: pose-mcp/internal/delegation/delegation_routing_test.go
- created: pose-mcp/internal/delegation/delegation_task_state_test.go
- created: pose-mcp/internal/delegation/enclosing_lines_test.go
- created: pose-mcp/internal/delegation/environment.go
- created: pose-mcp/internal/delegation/event_records.go
- created: pose-mcp/internal/delegation/events.go
- created: pose-mcp/internal/delegation/handoff.go
- created: pose-mcp/internal/delegation/identity.go
- created: pose-mcp/internal/delegation/interruption.go
- created: pose-mcp/internal/delegation/live.go
- created: pose-mcp/internal/delegation/policy.go
- created: pose-mcp/internal/delegation/proof_records.go
- created: pose-mcp/internal/delegation/refusal.go
- created: pose-mcp/internal/delegation/review_adapter_containment_regression_test.go
- created: pose-mcp/internal/delegation/review_adapter_containment_test.go
- created: pose-mcp/internal/delegation/review_run_engagement_round31_test.go
- created: pose-mcp/internal/delegation/review_run_engagement_test.go
- created: pose-mcp/internal/delegation/reviewers.go
- created: pose-mcp/internal/delegation/runs.go
- created: pose-mcp/internal/delegation/task.go
- created: pose-mcp/internal/delegation/task_run.go
- created: pose-mcp/internal/delegation/task_run_test.go
- created: pose-mcp/internal/delegation/task_state.go
- created: pose-mcp/internal/delegation/task_state_unix.go
- created: pose-mcp/internal/delegation/task_state_windows.go
- modified: pose-mcp/internal/mcpserver/review_adapter_containment_test.go
- modified: pose-mcp/internal/pose/action_lifecycle.go
- modified: pose-mcp/internal/pose/action_request.go
- modified: pose-mcp/internal/pose/action_resolution.go
- modified: pose-mcp/internal/pose/claude_sandboxed_profile_test.go
- modified: pose-mcp/internal/pose/claude_sandboxed_review_test.go
- created: pose-mcp/internal/pose/core_aliases.go
- modified: pose-mcp/internal/pose/delegated_review_adoption.go
- modified: pose-mcp/internal/pose/delegated_review_adoption_test.go
- modified: pose-mcp/internal/pose/delegated_review_request.go
- created: pose-mcp/internal/pose/delegation_aliases.go
- removed: pose-mcp/internal/pose/delegation_capture_failure.go
- modified: pose-mcp/internal/pose/delegation_capture_failure_test.go
- modified: pose-mcp/internal/pose/delegation_events.go
- modified: pose-mcp/internal/pose/delegation_events_incomplete_test.go
- removed: pose-mcp/internal/pose/delegation_events_n84_round31_test.go
- removed: pose-mcp/internal/pose/delegation_events_n904_round31_test.go
- removed: pose-mcp/internal/pose/delegation_events_round30_test.go
- modified: pose-mcp/internal/pose/delegation_events_round32_test.go
- removed: pose-mcp/internal/pose/delegation_events_round33_test.go
- modified: pose-mcp/internal/pose/delegation_events_round34_test.go
- modified: pose-mcp/internal/pose/delegation_events_round36_test.go
- modified: pose-mcp/internal/pose/delegation_events_test.go
- modified: pose-mcp/internal/pose/delegation_handoff_legacy.go
- modified: pose-mcp/internal/pose/delegation_policy_test.go
- modified: pose-mcp/internal/pose/delegation_refusal.go
- modified: pose-mcp/internal/pose/delegation_retry_at_test.go
- modified: pose-mcp/internal/pose/delegation_routing_test.go
- created: pose-mcp/internal/pose/delegation_task_runtime.go
- removed: pose-mcp/internal/pose/delegation_task_state_unix.go
- removed: pose-mcp/internal/pose/delegation_task_state_windows.go
- modified: pose-mcp/internal/pose/delegation_wait_test.go
- modified: pose-mcp/internal/pose/effects_reported_test.go
- removed: pose-mcp/internal/pose/enclosing_lines_test.go
- modified: pose-mcp/internal/pose/federated_acceptance.go
- created: pose-mcp/internal/pose/interruption_input.go
- modified: pose-mcp/internal/pose/judged_follow_ups.go
- modified: pose-mcp/internal/pose/obligation_projection.go
- modified: pose-mcp/internal/pose/operation_result.go
- modified: pose-mcp/internal/pose/operation_result_test.go
- modified: pose-mcp/internal/pose/principal_keys.go
- modified: pose-mcp/internal/pose/proof_references.go
- modified: pose-mcp/internal/pose/proof_references_test.go
- modified: pose-mcp/internal/pose/proportional_next_action.go
- modified: pose-mcp/internal/pose/release_recovery.go
- modified: pose-mcp/internal/pose/retry_at_clock_test.go
- modified: pose-mcp/internal/pose/retry_at_zone_test.go
- modified: pose-mcp/internal/pose/review_attempt_ledger.go
- modified: pose-mcp/internal/pose/review_attribution.go
- modified: pose-mcp/internal/pose/review_batch_head.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_bundle_seal.go
- modified: pose-mcp/internal/pose/review_conclusions.go
- created: pose-mcp/internal/pose/review_host.go
- modified: pose-mcp/internal/pose/review_ledger_memo.go
- modified: pose-mcp/internal/pose/review_ledger_memo_test.go
- modified: pose-mcp/internal/pose/review_private_placement.go
- modified: pose-mcp/internal/pose/review_run_engagement_round27_test.go
- modified: pose-mcp/internal/pose/review_run_engagement_round28_test.go
- modified: pose-mcp/internal/pose/review_run_engagement_round31_test.go
- modified: pose-mcp/internal/pose/review_run_engagement_test.go
- modified: pose-mcp/internal/pose/review_run_provenance_test.go
- modified: pose-mcp/internal/pose/start_lock.go
- modified: pose-mcp/internal/pose/storage_producers_test.go
- modified: pose-mcp/internal/pose/storage_provider.go
- modified: pose-mcp/internal/pose/strict_json_test.go
- modified: pose-mcp/internal/pose/testdata/pose_path_literals.json
- modified: pose-mcp/internal/pose/unix_instant_round24_test.go
- created: .pose/project/changelogs/unreleased/pose-delegation-package.md
- modified: pose-mcp/internal/core/README.md

### Delivery targets
- capability:delegation-package module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

### Decision D1
- Basis: R1
- O pacote executa uma tarefa inteira (`RunTask`) e recebe por `TaskRuntime` o que depende do projeto e da máquina: diretório do registro, marcador, dono do diretório temporário, arquivo ao vivo e encerramento do grupo. Assim a execução é testada sem projeto.

### Decision D2
- Basis: R1, R2
- O despacho de revisão continua no adaptador. Ele lê o bundle selado, o checkout e o ledger, que pertencem a revisão, e um pacote de capacidade não importa outro.

### Decision D3
- Basis: R3
- O MCP monta e valida a requisição tipada do pacote, aplica seus limites de tempo e seu resultado de espera, e executa num processo separado. A separação é a da spec pose-delegation-mcp: a execução sobrevive à sessão MCP e uma recusa é a mesma da CLI.

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 exercita seleção automática, identidade e bytes de provas, resultado terminal e ambiente sem sessão. R2 usa a guarda de imports. R3 verifica o contrato de despacho e limites MCP, incluindo prévia, recusas e espera, e goldens históricos de brief.

### Execution log

- self-review: at=2027-01-01T21:48:00Z session=same passes=3 findings=4 fixed=4 stop=clean

2027-01-01 · R1 a R3. A execução de tarefas, o estado privado, os eventos ao vivo e a leitura
dos registros passaram para internal/delegation; pose liga as portas e mantém o despacho de
revisão. Paridade com o binário anterior em duas fixtures: 334 comparações da CLI (tarefas,
destaque, cancelamento, retomada, passagem, revisões com limite, falha, token e prazo, e
árvores de arquivos) diferem só em relógio, ordem de linhas concorrentes e identificadores de
processo; a lista de ferramentas MCP e 38 chamadas são idênticas. Achados corrigidos: a
revisão delegada não iniciava, nem retomava, em projetos no layout 2 (commit próprio, com
teste); cinco testes perdidos na movimentação foram recuperados; duas guardas ainda
apontavam para o arquivo de origem. Suíte completa com os demais casos aprovados; um caso
falhou por falta de espaço em disco no ambiente, não pelo código. Windows e macOS: só vet.

2026-12-28 · Continuidade 13. R1. O orçamento de retomada e passagem entre agentes usa a origem da tentativa, desconsidera execuções substituídas e recusa histórico incompleto. TestContinuationBudgetAcrossAgents e recortes de Handoff e TaskResume passaram. Persistência e supervisão ainda têm adaptadores em pose. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. Depois de uma falha em dez execuções de TestRunProvenanceMCPReadsCurrentMachineProof, o diagnóstico distingue grupo de processos, varredura do checkout e relatório do shim. O fallback repete inventários completos dentro dos mesmos cinco segundos, sem aceitar resultados parciais nem repetir um encontro positivo. TestCheckoutInventoryUsesOriginalDeadline cobre as fronteiras com relógio controlado. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12. TaskProcess coordena o subprocesso, os canais com limites independentes e o encerramento do grupo. A captura compartilhada fica em core. ReadHistory, FindContinuation e ClaimContinuation ordenam os registros, identificam sucessores e liberam reservas sem registro. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12, a partir de knowledge:pose-continuation-11. A publicação de tarefas ordena anexos e grava o registro por último. TestPublishTaskCommitLast injeta falha em cada etapa. O adaptador mantém a publicação exclusiva e a autorização. Verificações e limites em knowledge:pose-continuation-12.

2026-12-28 — R1 e R3. Seleção por agente, acesso, label e lead e escolha
da continuação em delegation. Cinco testes com e sem race, vet e build.
Comparação com e9beaa855 em fixture sem runs, oito pares de stdout, stderr
e códigos idênticos. ls retornou 1 por ancestral sem propriedade confiável
(/home no padrão, / com XDG_STATE_HOME privado). resume --dry-run sem alvo
ou com referência ausente retornou 2. Faltam equivalência de sucesso e
medição no POSE. Nenhum despacho.

Rotas e espera usam observações explícitas, com ordem da política, tentativas
esgotadas e remoção de variáveis de sessão. O pacote também define os bytes
das provas e a requisição tipada de despacho. A CLI projeta a espera pelo
pacote. O MCP aplica a validação e o limite da operação antes de chamar o
executor isolado existente. Persistência, autenticação, execução e reconstrução
de handoff ainda passam pelos adaptadores. Goldens históricos sem atualização.

### Requirement trace

- R1 [deferred-integration: restam nos adaptadores o despacho de revisão, a verificação das provas e os marcadores de execução ativa] test:TestRunTaskRecordsThroughItsPorts test:TestRunTaskNeedsAnOwnedRuntime test:TestGroupAttemptsJoinsRunsMarkersAndReservations test:TestReviewDispatchResumesAndHandsOffOnLayout2 test:TestTaskProcessChecksTermination test:TestReadHistoryOrdersAndKeepsLosses test:TestClaimContinuationReleasesOnlyUnrecordedOwner test:TestRouteDelegationStepsInOrder test:TestDelegationContinuitySelection
- R2 [satisfied] test:TestCoreDirection
- R3 [satisfied] test:TestDelegationBoundaries test:TestDelegateToolsOverMCPMatchTheCLI

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
