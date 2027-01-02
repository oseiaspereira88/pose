---
slug: pose-validate-leaves-the-cli
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-engine-core-package-and-import-rule
remediates:
priority: 35
components: pose-mcp
task_type: refactor
delivers: capability:validate-leaves-the-cli
surface: standard
---

# Spec: A validação sai da CLI

## 1. Intent

### Goal

Matriz, seleção (carry), execução e resultados de validação formam um pacote de capacidade fora de `internal/cli`.

### Business value

`internal/cli/validate*.go` concentra a execução da matriz; o MCP e o runtime não a alcançam por caso de uso tipado. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A execução e a seleção da matriz moram no pacote.
- R2: A CLI só interpreta flags e imprime.
- R3: O teste de imports cobre o pacote.

## 3. Technical Plan

### Artifacts
- modified: .pose/governance/validation-matrix.json
- modified: pose-mcp/internal/cli/validate_progress.go
- created: pose-mcp/internal/validate/resolution_test.go
- modified: pose-mcp/internal/cli/check_parallel.go
- modified: pose-mcp/internal/cli/check_workers_memory_test.go
- modified: pose-mcp/internal/cli/check_workers_test.go
- modified: pose-mcp/internal/cli/close_commit.go
- modified: pose-mcp/internal/cli/tail_buffer_round35_test.go
- modified: pose-mcp/internal/cli/validate_carry_test.go
- modified: pose-mcp/internal/cli/validate_cgroup_containment_test.go
- modified: pose-mcp/internal/cli/validate_concurrent_test.go
- removed: pose-mcp/internal/cli/validate_derive.go
- modified: pose-mcp/internal/cli/validate_empty_go_checks_test.go
- modified: pose-mcp/internal/cli/validate_machine_jobs_test.go
- modified: pose-mcp/internal/cli/validate_results_test.go
- modified: pose-mcp/internal/cli/validate_root_and_nodemodules_test.go
- created: pose-mcp/internal/validate/cache.go
- created: pose-mcp/internal/validate/execute.go
- created: pose-mcp/internal/validate/execution_test.go
- created: pose-mcp/internal/validate/plan.go
- created: pose-mcp/internal/validate/reports.go
- created: pose-mcp/internal/validate/resources.go
- created: pose-mcp/internal/validate/result.go
- created: pose-mcp/internal/validate/run.go
- created: pose-mcp/internal/validate/selection_test.go
- modified: pose-mcp/internal/cli/validate_results.go
- created: pose-mcp/internal/validate/publication.go
- created: pose-mcp/internal/validate/reuse.go
- created: pose-mcp/internal/validate/carry.go
- created: pose-mcp/internal/validate/carry_test.go
- modified: pose-mcp/internal/cli/validate_carry.go
- removed: pose-mcp/internal/cli/validate_scope.go
- created: .pose/execution/starts/pose-validate-leaves-the-cli.json
- modified: pose-mcp/internal/cli/validate.go
- created: pose-mcp/internal/validate/matrix.go
- created: pose-mcp/internal/validate/dispatch.go
- created: pose-mcp/internal/validate/validate_test.go
- created: pose-mcp/internal/validate/README.md
- modified: pose-mcp/ARCHITECTURE.md
- created: pose-mcp/internal/validate/usecase.go
- created: pose-mcp/internal/validate/usecase_test.go
- created: pose-mcp/internal/validate/entry.go
- created: pose-mcp/internal/validate/checkout.go
- created: pose-mcp/internal/validate/carry_tree.go
- created: pose-mcp/internal/validate/scope.go
- created: pose-mcp/internal/validate/cache_place.go
- created: pose-mcp/internal/validate/record.go
- created: pose-mcp/internal/validate/record_test.go
- created: pose-mcp/internal/validate/identity.go
- created: pose-mcp/internal/validate/identity_test.go
- created: pose-mcp/internal/validate/rules.go
- created: pose-mcp/internal/cli/validate_adapter.go
- created: pose-mcp/internal/cli/validate_adapter_test.go
- modified: pose-mcp/internal/cli/trace_replay.go
- modified: pose-mcp/internal/cli/cleanup.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/git_common_dir_round33_unix_test.go
- modified: pose-mcp/internal/cli/residuals_after_1128_test.go
- modified: pose-mcp/internal/cli/review_batch_test.go
- modified: pose-mcp/internal/cli/storage_producers_test.go
- modified: pose-mcp/internal/cli/validate_carry_base_round31_test.go
- modified: pose-mcp/internal/cli/validate_carry_cache_round30_unix_test.go
- modified: pose-mcp/internal/cli/validate_carry_cache_round31_test.go
- modified: pose-mcp/internal/cli/validate_carry_cache_test.go
- modified: pose-mcp/internal/cli/validate_carry_round34_test.go
- modified: pose-mcp/internal/cli/validate_carry_round36_test.go
- modified: pose-mcp/internal/cli/validate_index_residuals_test.go
- modified: pose-mcp/internal/cli/validate_jobs_progress_test.go
- modified: pose-mcp/internal/cli/validate_material_worktree_test.go
- modified: pose-mcp/internal/cli/validate_prefix_round32_test.go
- modified: pose-mcp/internal/cli/validate_reads_index_test.go
- modified: README.md
- modified: pose-mcp/internal/cli/testdata/direct-print-sites.json
- removed: pose-mcp/internal/cli/validate_derive_test.go
- removed: pose-mcp/internal/cli/validate_engine_identity_test.go
- modified: pose-mcp/internal/pose/storage_producers_test.go

### Delivery targets
- capability:validate-leaves-the-cli module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 5. Decisions

### Decision D1
- Basis: R2
- A CLI continua sendo o ponto de composição. `validate_adapter.go` liga Git, processos, travas, grafo de entrega e publicação sob guarda às portas do pacote, e não decide o que roda nem o que é reaproveitado. Levar essas ligações ao pacote faria a capacidade importar `internal/pose`, o que R3 proíbe.

## 6. Validation

### Strategy

R1 cobre matrizes, filtros, concorrência, barreira exclusiva, cancelamento e derivação por cobertura. R2 compara resultados da CLI em fixture e verifica o adaptador de processo. R3 executa a guarda de imports.

### Execution log

- self-review: at=2027-01-01T14:43:38Z session=same passes=1 findings=2 fixed=2 stop=clean

2027-01-01 · `pose index` recusou a árvore: pose-validation-and-review-cost-less, já
fechada, declara `internal/cli/validate_carry.go` como ponto de entrada, e a mudança
tinha removido o arquivo. As ligações da CLI com o reaproveitamento voltaram a esse
caminho; as regras continuam em `internal/validate`.

2027-01-01 · R2. `Project.Run` recebe portas e um observador e faz a execução inteira: fixa o HEAD, lê a matriz, seleciona ou reaproveita, executa e vincula o material. Inspeção de Git, seleção por escopo, registros de testes, identidade do motor e lugar do cache saíram da CLI, que ficou com flags e impressão. Comparado com o motor de cd44ad6eb em 71 execuções sobre uma fixture, em inglês e português, com filtros, escopo alterado, reaproveitamento, exportações e oito matrizes ou árvores inválidas: código, stdout, stderr e arquivos iguais, fora horários e durações. A revisão própria recolocou comentários que a divisão anterior deixou soltos.

2026-12-30 · Continuidade 14. Restaurada a leitura da chave mutationTest e a seleção dos testes movidos para validate. Verificação de ida e volta incluída. Evidências e limites em knowledge:pose-continuation-14.

2026-12-28 · Continuidade 13. A CLI delega ResolveJobs e BindMaterial. Os recortes de jobs, cache, material e reaproveitamento passaram em validate e cli. TestRunMaterialWitness recusa movimento com pontas iguais. Persistência sob guarda e apresentação continuam no adaptador. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. O pacote recebe a matriz e os efeitos de processo, calcula recursos, planeja uma vez, executa, agrega resultados e projeta JUnit e SARIF. PlanCarry decide a reutilização. Cache e Seed retêm e recuperam execuções completas. A captura de stdout e stderr usa uma trava por execução. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12, a partir de knowledge:pose-continuation-11. A capacidade verifica IDs duplicados e a severidade para reutilização, confere o caminho após a trava e promove o resultado pelo diretório verificado. O adaptador fornece a política e a operação de promoção. Verificações e limites em knowledge:pose-continuation-12.

2026-12-28 — R1 e R2. Detecção de aliases de diretório, cruzamento
de dependências declaradas e proteção contra exclusões no carry migraram
para validate. Em fixture com check obrigatório passando ou falhando, a
primeira comparação de sucesso diferiu sem diagnóstico completo da saída.
Três repetições de seis pares contra fe5ad288e deram stdout, stderr e
código iguais, inclusive recusa de jobs inválidos e carry sem política.
A equivalência temporal não está demonstrada.

Extraídos tipos e leitura de matriz, overrides, filtros, condições, limites e
agendamento concorrente com exclusividade e segunda fase para checks derivados.
A CLI ainda gere subprocessos, seleção por carry, persistência e apresentação.
Em fixture com dois checks e jobs=2 as versões antiga e nova devolveram 0 e 1
nos cenários de sucesso e falha respectivamente. SHA-256 do campo engine_version
conferido contra cada executável. Fora da identidade do binário e dos horários
e durações, os relatórios JSON coincidiram.

### Requirement trace

- R1 [satisfied] test:TestMatrixPlanAndTally test:TestPlanCarryMissingCancelledAndDuplicate test:TestExecuteConcurrentStreams test:TestDispatchDeferredAndCancelled test:TestCarryDeclaredBoundaries
- R2 [satisfied] test:TestRunIsATypedUseCase test:TestRunRefusalsNameTheirStage test:TestValidateKeepsMatrixOrderAndOutcomes
- R3 [satisfied] test:TestCoreDirection

## 7. Final Report

### Delivered scope
A validação roda por um caso de uso tipado em `internal/validate`, sem passar pela linha de comando. Os comandos respondem como antes.
