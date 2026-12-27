---
slug: pose-runtime-resource-limits-per-command
status: in-progress
created_at: 2026-11-10
completed_at:
supersedes:
depends_on: pose-worktree-runtime-qos-and-measurement
remediates:
priority: 4
components: pose-mcp
task_type: feature
delivers: capability:pose-runtime-resource-limits-per-command
---

# Spec: Limites de CPU, memória e E/S por comando hospedado

## 1. Intent

### Goal

O runtime limita a CPU, a memória e a E/S que um comando hospedado pode consumir, onde a plataforma oferece (cgroups no Linux), e declara o que é suportado, configurado e efetivo.

### Business value

O runtime limita o que admite (faixas, filas) e o que guarda (o memo), mas não o que cada comando consome; o ADR declarou cota e afinidade de CPU como não entregues.

### Constraints

Rascunho escrito em 2026-11-10 a partir das pendências da sessão da B35; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Um limite por faixa de CPU e de memória, aplicado onde há cgroup v2, e reportado como efetivo ou não no status.
- R2: A afinidade de CPU (conjunto de CPUs de cada faixa) e um limite de E/S (`io.max` no cgroup v2) são configuráveis e reportados como efetivos ou não, como a CPU e a memória.
- R4: A medição inclui a CPU, a memória e a E/S sob o limite e um comando que o excede.
- R3: ADR: o limite é do processo do runtime ou de um filho por comando.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-runtime-resource-limits-per-command.json
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/runtime_cmd.go
- modified: pose-mcp/internal/cli/runtime_lanes.go
- modified: pose-mcp/internal/cli/runtime_host.go
- created: pose-mcp/internal/cli/runtime_limits.go
- created: pose-mcp/internal/cli/runtime_limits_linux.go
- created: pose-mcp/internal/cli/runtime_limits_other.go
- created: pose-mcp/internal/cli/runtime_limits_test.go
- created: pose-mcp/internal/cli/runtime_limits_linux_test.go
- modified: pose-mcp/internal/worktreeruntime/runtime.go
- created: .pose/project/adr/2026-12-27-hosted-command-resource-limits.md

### Delivery targets

- capability:pose-runtime-resource-limits-per-command module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [ ] R1. Aplicar CPU e memória por comando conforme a faixa.
- [ ] R2. Configurar e conferir afinidade e limites de E/S.
- [x] R3. Registrar o isolamento por processo em ADR.
- [ ] R4. Medir uso e excesso num cgroup delegado.

- [ ] Revisão independente e fechamento em etapa posterior.

## 6. Validation

### Strategy

Testar parâmetros, propagação para serve, estado efetivo e falha sem delegação. Conferir controles e métricas com testes de contrato e medição optativa em Linux delegado. Verificar compilação em outra plataforma.

### Requirement trace

- R1 [deferred-integration: falta executar em cgroup delegado] test:TestRuntimeLimitsParseAndPropagate test:TestRuntimeLimitsFailClosedOutsideCgroup test:TestRuntimeControlValues
- R2 [deferred-integration: falta conferir o kernel com delegação de cpuset e io] test:TestRuntimeAffinityAndIOReadback test:TestRuntimeAffinityAndIOFlags
- R3 [satisfied] report:.pose/project/adr/2026-12-27-hosted-command-resource-limits.md
- R4 [deferred-integration: Cloud sem cgroup gravável] test:TestMeasureRuntimeResourceLimits

## 7. Final Report

### Execution log

- 2026-12-27. R1. TestRuntimeLimitsParseAndPropagate, TestRuntimeLimitsFailClosedOutsideCgroup e TestRuntimeControlValues passaram. O Cloud monta cgroup2 somente para leitura. A execução de clone3 num grupo delegado ainda requer Linux com delegação.
- 2026-12-27. R2. TestRuntimeAffinityAndIOFlags e TestRuntimeAffinityAndIOReadback passaram, inclusive máscara parcial, dispositivo incorreto e chave duplicada.
- 2026-12-27. R3. ADR Hosted command resource limits proposto. Um filho por comando limitado preserva o processo servidor e o isolamento entre faixas.
- 2026-12-27. R4. TestMeasureRuntimeResourceLimits coleta cpu.stat, memory.peak e io.stat e exige throttling e escrita debitada ao dispositivo. Executar com POSE_TEST_CGROUP_PARENT delegado, POSE_TEST_IO_DEVICE major:minor e TMPDIR no dispositivo. O teste foi pulado neste Cloud. A leitura de resultados incompletos é coberta por TestRuntimeMeasurementRequiresThrottlingAndDeviceWrites. Nenhum resultado real de limitação inferido do teste de contrato.
- 29 testes locais passaram com e sem -race (17 na CLI e 12 em worktreeruntime), um teste optativo pulado. go vet, build Linux, compilação cruzada Windows amd64 e lint estrito passaram.
