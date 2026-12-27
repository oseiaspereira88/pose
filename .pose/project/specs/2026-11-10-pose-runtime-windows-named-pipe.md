---
slug: pose-runtime-windows-named-pipe
status: in-progress
created_at: 2026-11-10
completed_at:
supersedes:
depends_on: pose-optional-worktree-runtime
remediates:
priority: 4
components: pose-mcp
task_type: feature
delivers: capability:pose-runtime-windows-named-pipe
---

# Spec: Named pipe com ACL do dono para o runtime no Windows

## 1. Intent

### Goal

O runtime opcional funciona no Windows por um named pipe com a ACL do dono, com a mesma identidade, handshake e fallback standalone.

### Business value

O runtime reporta `unsupported` no Windows porque a biblioteca padrão não tem named pipe e o repositório não toma dependência para isso; a emenda do ADR de 2026-11-09 deixou o named pipe como follow-up.

### Constraints

Rascunho escrito em 2026-11-10 a partir das pendências da sessão da B35; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Um endpoint por named pipe com ACL só do dono e a credencial do par checada pelo sistema.
- R2: Mesmo handshake, ciclo de vida e fallback dos demais sistemas, com os testes do pacote rodando no Windows.
- R3: ADR: escolher a dependência (ou a chamada de sistema) antes do código.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-runtime-windows-named-pipe.json
- created: .pose/project/adr/2026-12-27-windows-runtime-transport.md
- modified: pose-mcp/internal/worktreeruntime/runtime.go
- modified: pose-mcp/internal/worktreeruntime/runtime_test.go
- modified: pose-mcp/internal/worktreeruntime/peercred_other.go
- created: pose-mcp/internal/worktreeruntime/endpoint_unix.go
- created: pose-mcp/internal/worktreeruntime/endpoint_unix_test.go
- created: pose-mcp/internal/worktreeruntime/endpoint_windows.go
- created: pose-mcp/internal/worktreeruntime/endpoint_windows_test.go
- created: pose-mcp/internal/worktreeruntime/pipe_policy.go
- created: pose-mcp/internal/worktreeruntime/pipe_policy_test.go

### Delivery targets

- capability:pose-runtime-windows-named-pipe module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] R3. Escolher a API em ADR antes do código.
- [ ] R1. Proteger o pipe local com ACL do dono e verificar credenciais do par.
- [ ] R2. Usar o protocolo e ciclo de vida comuns e validar no Windows.

- [ ] Revisão independente e fechamento em etapa posterior.

## 6. Validation

### Strategy

Exercitar o contrato de identidade e ACL e os testes do protocolo comum no Linux. Compilar testes e CLI para Windows amd64. Reservar a validação de credenciais, ACL e ciclo de vida no kernel Windows para execução nativa.

### Requirement trace

- R1 [deferred-integration: ACL e SID precisam de execução nativa] test:TestPipePolicyIsLocalAndOwnerOnly test:TestWindowsPipeHasOnlyOwnerAccess
- R2 [deferred-integration: testes de ciclo de vida precisam de execução no Windows] test:TestTheLifecycleDrainsRestartsWithANewEpochAndIdlesOut test:TestAutomaticRoutingPreservesCheckResults
- R3 [satisfied] report:.pose/project/adr/2026-12-27-windows-runtime-transport.md

## 7. Final Report

### Execution log

- 2026-12-27. R3. ADR Windows runtime transport proposto antes do código. API Win32 pelo módulo x/sys já presente.
- 2026-12-27. R1. TestPipePolicyIsLocalAndOwnerOnly aprovado no Linux. TestWindowsPipeHasOnlyOwnerAccess requer Windows. A separação do transporte moveu dois testes de inode e modo para o arquivo Unix.
- 2026-12-27. R2. 33 testes Linux passaram com e sem race (13 de transporte e 20 da CLI), um teste de cgroup pulado. Build Linux e Windows amd64, testes dos dois pacotes compilados para Windows, vet local e vet Windows de worktreeruntime e lint estrito passaram. Sem execução nativa Windows.
