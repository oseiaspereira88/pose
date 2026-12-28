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
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 e R2 usam AST de imports e casos negativos. R3 exercita relógio fixo, cancelamento de processos e ambiente Git sob variáveis herdadas. Comparar saídas com o binário anterior sem alterar ou selar bundles reais.

### Execution log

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
- R3 [deferred-integration: adaptadores nativos em uso no caminho Git e relógio de arquivos, demais processos ainda diretos] test:TestCoreEffects test:TestCoreDirectoryAuditCharge test:TestGitCommandReadsRawHistory

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
