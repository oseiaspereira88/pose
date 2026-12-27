---
slug: pose-checks-route-to-the-runtime-by-default
status: in-progress
created_at: 2026-11-10
completed_at:
supersedes:
depends_on: pose-worktree-runtime-qos-and-measurement
remediates:
priority: 3
components: pose-mcp
task_type: feature
delivers: capability:pose-checks-route-to-the-runtime-by-default
---

# Spec: Os checks vão para o runtime quando ele existe, sem pose runtime run

## 1. Intent

### Goal

Com o runtime do worktree rodando, compatível e disposto, `review-check`, `closeout-check`, `artifact-check` e `surface-check` rodam nele sem o chamador pedir, com a saída e o código de saída de sempre e o fallback standalone.

### Business value

O runtime só atende quem usa `pose runtime run`; o ganho (cerca de 25 s para cerca de 10 s no `review-check`) não chega a quem digita `pose review-check`. A decisão de rotear por padrão toca o contrato de cada comando e a saída com cor num terminal.

### Constraints

Rascunho escrito em 2026-11-10 a partir das pendências da sessão da B35; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Um comando hospedado roteia ao runtime quando há um compatível e o digest de ambiente confere, e roda standalone caso contrário, com a mesma saída e o mesmo código.
- R2: A saída num terminal mantém a renderização com cor do standalone.
- R3: Um chamador pode desligar o roteamento (flag e ambiente) e nada inicia o runtime por conta própria.
- R4: ADR: decidir o roteamento por padrão antes do código.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-checks-route-to-the-runtime-by-default.json
- created: .pose/project/adr/2026-12-27-default-check-routing.md
- modified: pose-mcp/internal/cli/runtime_host.go
- modified: pose-mcp/internal/cli/runtime_cmd.go
- modified: pose-mcp/internal/cli/usage.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/runtime_limits_linux.go
- modified: pose-mcp/internal/cli/cliout/profile.go
- created: pose-mcp/internal/cli/runtime_route_test.go
- modified: pose-mcp/internal/worktreeruntime/runtime.go

### Delivery targets

- capability:pose-checks-route-to-the-runtime-by-default module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] R4. Decidir o roteamento em ADR antes do código.
- [x] R1. Usar o runtime compatível com fallback anterior ao início.
- [x] R2. Preservar o perfil de cada fluxo do terminal.
- [x] R3. Permitir desativação por flag e ambiente.

- [ ] Revisão independente e fechamento em etapa posterior.

## 6. Validation

### Strategy

Comparar stdout, stderr e código de saída entre os modos, testar digest divergente, opt-out, terminais e ausência de runtime. Repetir com detector de corrida e executar build e vet.

### Requirement trace

- R1 [satisfied] test:TestAutomaticRoutingPreservesCheckResults test:TestACommandThatMayHaveRunIsNotRepeatedStandalone
- R2 [satisfied] test:TestAutomaticRoutingPreservesTerminalColorPerStream
- R3 [satisfied] test:TestAutomaticRoutingCanBeDisabledAndNeverStartsRuntime
- R4 [satisfied] report:.pose/project/adr/2026-12-27-default-check-routing.md

## 7. Final Report

### Execution log

- 2026-12-27. R4. ADR Default check routing proposto antes da implementação. O escopo cobre os cinco checks da lista vigente, incluindo roadmap-check.
- 2026-12-27. R1. TestAutomaticRoutingPreservesCheckResults passou para os cinco checks com ajuda e erro de argumentos, além do fallback com digest diferente.
- 2026-12-27. R2. TestAutomaticRoutingPreservesTerminalColorPerStream passou para os dois sentidos de redirecionamento. O digest inclui as variáveis do perfil e distingue versões sem informação de terminal.
- 2026-12-27. R3. TestAutomaticRoutingCanBeDisabledAndNeverStartsRuntime passou com POSE_NO_RUNTIME=1, --no-runtime, opção como valor e ausência de servidor.
- 32 testes passaram com e sem -race. Teste optativo de cgroup pulado. Vet nos dois pacotes, builds Linux e Windows amd64 e lint estrito passaram.
