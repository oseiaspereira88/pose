---
slug: pose-capability-package-pilot-settings
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-settings-and-deferred-gates-mode
remediates:
priority: 18
components: pose-mcp
task_type: refactor
delivers: capability:capability-package-pilot-settings
surface: standard
---

# Spec: Piloto de pacote por capacidade: settings

## 1. Intent

### Goal

As configurações do projeto saem de `internal/pose` para um pacote próprio por capacidade, com README, casos de uso tipados usados pela CLI e por `pose check`, e um teste que verifica a direção dos imports.

### Business value

Primeiro passo do briefing `knowledge:pose-dist-architecture-and-capability-map`: mede o custo e o padrão de uma extração num código novo e sem legado, antes de mexer em capacidades críticas.

### Constraints

Sem mudança de comportamento: a saída de `pose settings` e de `pose check` é idêntica antes e depois.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O pacote de settings não importa `internal/pose` nem `internal/cli`; um teste de imports falha se isso mudar.
- R2: A CLI e o check usam as funções do pacote; `internal/pose` só reexporta o que outros pacotes ainda precisam, marcado para remoção.
- R3: O pacote tem um README com finalidade, casos de uso, efeitos e specs de origem.
- R4: A spec registra o custo da extração (arquivos tocados, tempo) para estimar as seguintes.

## 3. Technical Plan

### Artifacts
- modified: docs-site/docs/settings.md

- modified: pose-mcp/internal/cli/check_parallel.go
- modified: pose-mcp/internal/cli/review_groups.go
- modified: pose-mcp/internal/pose/settings_fifo_unix_test.go
- modified: pose-mcp/internal/pose/settings_null_round28_test.go
- modified: pose-mcp/internal/cli/activity.go
- modified: pose-mcp/internal/cli/activity_after_command_test.go
- modified: pose-mcp/internal/cli/activity_flush_test.go
- modified: pose-mcp/internal/cli/cleanup_round35_test.go
- modified: pose-mcp/internal/cli/delegate.go
- modified: pose-mcp/internal/cli/delegate_handoff.go
- modified: pose-mcp/internal/cli/delegate_handoff_test.go
- modified: pose-mcp/internal/cli/followups_round38_test.go
- modified: pose-mcp/internal/cli/operation_results_test.go
- modified: pose-mcp/internal/cli/policy_keys.go
- modified: pose-mcp/internal/cli/publish.go
- modified: pose-mcp/internal/cli/publish_ci.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_batch_cleanup_round32_test.go
- modified: pose-mcp/internal/cli/review_batch_cleanup_round35_test.go
- modified: pose-mcp/internal/cli/review_batch_cleanup_round38_test.go
- modified: pose-mcp/internal/cli/review_batch_cleanup_round39_test.go
- modified: pose-mcp/internal/cli/review_batch_cleanup_test.go
- modified: pose-mcp/internal/cli/review_batch_parallel.go
- modified: pose-mcp/internal/cli/review_closeout.go
- modified: pose-mcp/internal/cli/reviewer_independence_round30_test.go
- modified: pose-mcp/internal/cli/reviewer_independence_round31_test.go
- modified: pose-mcp/internal/cli/reviewer_independence_routing_test.go
- modified: pose-mcp/internal/cli/settings_cmd_test.go
- modified: pose-mcp/internal/cli/validate.go
- modified: pose-mcp/internal/mcpserver/activity_delivery_round23_test.go
- modified: pose-mcp/internal/pose/activity_delivery_round21_test.go
- modified: pose-mcp/internal/pose/activity_delivery_test.go
- modified: pose-mcp/internal/pose/activity_fifo_round20_test.go
- modified: pose-mcp/internal/pose/activity_journal_round19_test.go
- modified: pose-mcp/internal/pose/activity_sink_round19_test.go
- modified: pose-mcp/internal/pose/activity_sink_round20_unix_test.go
- modified: pose-mcp/internal/pose/activity_test.go
- modified: pose-mcp/internal/pose/delegated_review_adoption_test.go
- modified: pose-mcp/internal/pose/flow_policy_test.go
- modified: pose-mcp/internal/pose/housekeeping_round38_test.go
- modified: pose-mcp/internal/pose/housekeeping_test.go
- modified: pose-mcp/internal/pose/instance_io_consumers_unix_test.go
- modified: pose-mcp/internal/pose/instance_layout.go
- modified: pose-mcp/internal/pose/parallel_specs.go
- modified: pose-mcp/internal/pose/review_attestation_level_round31_test.go
- modified: pose-mcp/internal/pose/review_bundle_attest.go
- modified: pose-mcp/internal/pose/review_bundle_seal.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_group_max_members_test.go
- modified: pose-mcp/internal/pose/review_plan.go
- modified: pose-mcp/internal/pose/review_policy_baseline.go
- modified: pose-mcp/internal/pose/reviewer_levels_floor_test.go
- modified: pose-mcp/internal/pose/reviewer_levels_test.go
- modified: pose-mcp/internal/pose/settings_enum_or_int_test.go
- modified: pose-mcp/internal/pose/settings_observation_error_test.go
- modified: pose-mcp/internal/pose/settings_reference.go
- modified: pose-mcp/internal/pose/settings_reference_round30_test.go
- modified: pose-mcp/internal/pose/settings_reference_test.go
- modified: pose-mcp/internal/pose/spec_need_test.go
- modified: pose-mcp/internal/pose/spec_phases.go
- modified: pose-mcp/internal/pose/spec_phases_test.go
- modified: pose-mcp/internal/pose/start.go
- modified: pose-mcp/internal/pose/storage_maintenance.go
- modified: pose-mcp/internal/pose/storage_maintenance_test.go
- modified: pose-mcp/internal/pose/next_work.go
- created: pose-mcp/internal/settings/storage_test.go
- created: pose-mcp/internal/settings/storage.go
- created: pose-mcp/internal/settings/document.go
- modified: pose-mcp/internal/pose/settings_test.go
- modified: pose-mcp/internal/pose/strict_json_test.go
- modified: pose-mcp/internal/pose/trace_mutations.go
- modified: pose-mcp/internal/pose/residual_decision.go
- modified: pose-mcp/internal/cli/vision.go
- modified: pose-mcp/internal/pose/activity.go
- modified: pose-mcp/internal/pose/housekeeping.go
- modified: pose-mcp/internal/pose/reviewer_levels.go
- created: pose-mcp/internal/settings/README.md
- created: .pose/execution/starts/pose-capability-package-pilot-settings.json
- created: pose-mcp/internal/settings/settings.go
- created: pose-mcp/internal/settings/settings_test.go
- created: pose-mcp/internal/settings/sinks.go
- created: pose-mcp/internal/settings/flow.go
- created: pose-mcp/internal/settings/registry.go
- created: pose-mcp/internal/core/jsoncheck/strict.go
- created: pose-mcp/internal/core/jsoncheck/keys.go
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/pose/flow_policy.go
- modified: pose-mcp/internal/pose/spec_need.go
- modified: pose-mcp/internal/pose/activity_delivery.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/strict_json.go
- modified: pose-mcp/internal/cli/settings_cmd.go
- modified: pose-mcp/internal/cli/check.go

### Delivery targets
- capability:capability-package-pilot-settings module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 restringe imports do pacote por teste. R2 compara settings e check com a CLI anterior na mesma árvore e exercita erros de validação em fixtures. R3 documenta operações e efeitos. R4 registra arquivos tocados e tempo observado.

### Execution log

2026-12-30 · Continuidade 14. Alinhada a renderização dos valores do registro e a referência de configurações. Evidências e limites em knowledge:pose-continuation-14.

2026-12-28 · Continuidade 13. No clone independente em 3a97c048f, show/3 foi reproduzido com zlib-ng 2.2.5 e a reconstrução resolveu os seis vínculos de geração. A prévia passou a current e needs-validation. O digest anterior da integração abm-atomic-start-integration está desatualizado. ABMAtomicStart passou nos três pacotes da candidata, sem publicação de evidência estruturada. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. Foram removidos os atalhos de leitura, escrita, limite de grupo e machine.jobs em pose. Reader.ReviewGroupLimit e Disk.Replace mantêm os diagnósticos e o caminho de publicação. TestSettingsAdapterSurface verifica a ausência das funções retiradas. A passagem incluiu 28 arquivos de módulo. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12, após knowledge:pose-continuation-11. R2 e R4. Migração de consumidores e remoção de aliases do registro, tipos e parsers em 71 arquivos Go e um README, em cerca de quatro minutos. A compilação de todos os pacotes e testes passou. A comparação com 6f39abff2 em seis fixtures produziu 48 pares iguais em stdout, stderr, código e estado do arquivo de settings. Os checks das fixtures incompletas recusaram ambas as versões. Verificações em knowledge:pose-continuation-12.

2026-12-28 — knowledge:pose-continuation-10. R2. Removidas as reexportações sem consumidores CIObservationWatch, ActivityActorAgentOrGitName e MachineJobsChoice. Em instalação nova criada pelo binário 2e797b7e5, check --strict --json passou com stdout, stderr e código idênticos nas duas versões para ausência, full e deferred.

2026-12-28 — knowledge:pose-continuation-10. R2 e R4. Reader e Disk em settings assumem leitura confinada, captura, atualização sob trava, repetição em conflito e resolução de machine.jobs. TestSettingsPublicationConflict confere reexecução e limite de oito tentativas. Nove arquivos de código, testes e README em cerca de cinco minutos. Comparação de 36 pares com o binário 2e797b7e5, incluindo ausente, full, deferred, duplicata, versão e limite. Saídas, erros, códigos, bytes e permissões iguais. Seis checks estritos em fixtures incompletas retornaram 1.

2026-12-28 — R2. Leitura por função injetada, validação estrita comum à
leitura e à atualização e cálculo de lotes no pacote de settings. O adaptador
ainda abre descritores confinados, publica alterações e consulta o catálogo.
A fixture inicial usou accumulate e o registro a recusou. Corrigida para
accumulation sem alterar os valores aceitos.
Seis arquivos em aproximadamente quatro minutos. 37 testes localizados
com e sem race, vet e build passaram. Comparação com fbcff36f3 em seis
fixtures, 24 pares idênticos de stdout, stderr e código de saída. Os seis
checks estritos retornaram 1 nas duas versões. A geração de índice em
fixture própria retornou 0 com os oito JSON idênticos.

2026-12-27 — De 23:11:51 a 23:16:30 UTC, aproximadamente 279 s no Cloud,
25 arquivos incluindo spec e registro de início. 196b155d8 separou a validação
JSON, fb296c124 extraiu o registro, parsing e resolução. A regra de leitores
estritos passou a seguir a localização do helper e quatro leitores passaram
a usá-lo sem novas exceções. Acesso confinado, publicação e observação de
lotes continuam no adaptador. 34 testes passaram normais e com race, vet e
build passaram. Comparação com 2cce5d15e na mesma árvore, 13 pares de códigos
e saídas idênticos, incluindo settings real e check em fixtures full, deferred
e inválida. Os checks das fixtures incompletas retornaram 1 nos dois binários.

### Requirement trace

- R1 [satisfied] test:TestSettingsImportBoundary
- R2 [satisfied] test:TestSettingsAdapterSurface test:TestSettingsPublicationConflict test:TestSettingsDefaultRoundtrip test:TestSettingsDeferredReadBoundary test:TestCheckReportsSettingsAndTheDeferredBatch
- R3 [satisfied] code:pose-mcp/internal/settings/README.md
- R4 [satisfied] code:pose-mcp/internal/settings/settings.go

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
