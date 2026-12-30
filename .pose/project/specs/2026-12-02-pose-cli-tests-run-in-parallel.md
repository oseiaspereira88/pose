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
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 passa diretório e ambiente à entrada da CLI e testa fallback, versão, roteamento e uso. R2 migra testes sem alterar variáveis globais ou diretório. R3 compara a fatia migrada e registra o que ainda exigir a suíte completa.

### Execution log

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

- R1 [deferred-integration: faltam subcomandos e demais efeitos globais] test:TestInvocationIsolatesRootsAndRouting test:TestInvocationRejectsUnregisteredChild test:TestNativeBatchChildRegistration
- R2 [deferred-integration: migração parcial de testes globais] test:TestCLILocaleSelectionAndFallback test:TestABatchChildWaitsForItsRegistration test:TestVersionWorksOutsideRepo test:TestUnknownCommandExit2 test:TestDoctorFixApplyAppliesAndRechecksAndIsIdempotent test:TestDoctorRecommendsTheCommitGraph
- R3 [deferred-integration: falta medição da suíte inteira] test:TestVersionWithPathArgReportsRecordedEngineVersion

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
