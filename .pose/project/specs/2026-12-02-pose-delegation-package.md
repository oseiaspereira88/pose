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

### Delivery targets
- capability:delegation-package module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 exercita seleção automática, identidade e bytes de provas, resultado terminal e ambiente sem sessão. R2 usa a guarda de imports. R3 verifica o contrato de despacho e limites MCP, incluindo prévia, recusas e espera, e goldens históricos de brief.

### Execution log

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

- R1 [deferred-integration: restam supervisão, despacho de revisão e provas nos adaptadores] test:TestTaskProcessChecksTermination test:TestReadHistoryOrdersAndKeepsLosses test:TestClaimContinuationReleasesOnlyUnrecordedOwner test:TestRouteDelegationStepsInOrder test:TestDelegationContinuitySelection
- R2 [satisfied] test:TestCoreDirection
- R3 [deferred-integration: o executor MCP ainda passa pelo subprocesso CLI] test:TestDelegateToolsOverMCPMatchTheCLI

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
