---
slug: pose-gates-run-in-process
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on:
remediates:
priority: 6
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:pose-gates-run-in-process
---

# Spec: Os gates rodam no processo em vez de abrir subprocessos

## 1. Intent

### Goal

Os gates que as operações chamam por subprocesso (`check`, `skills-check`, `lint-spec`) rodam no mesmo processo quando isso é seguro, com caminho de cancelamento.

### Business value

Cada spawn recarrega o motor e relê o projeto; o follow-up de `pose-common-domain-and-cli-mcp-handoff` pede medir o número de spawns e a latência por operação e decidir.

### Constraints

Rascunho escrito em 2026-12-02 a partir de `pose-common-domain-and-cli-mcp-handoff`, na sequência do modo de gates adiados; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A medição registra os spawns e a latência por operação no corpus real.
- R2: Onde a medição justifica, o gate roda no processo, com cancelamento por contexto e a mesma saída e código de saída.
- R3: A decisão (rodar no processo ou manter o spawn) fica registrada por gate.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-gates-run-in-process.json
- modified: pose-mcp/internal/cli/common_operation_register.go
- modified: pose-mcp/internal/cli/skills_check.go
- created: pose-mcp/internal/cli/skills_gate_process_test.go
- modified: pose-mcp/internal/mcpserver/common_domain_handoff_test.go
- modified: pose-mcp/internal/pose/cli.go

### Delivery targets

- capability:pose-gates-run-in-process module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Implementar e testar localmente
- [ ] Revisão independente e fechamento

## 6. Validation

### Strategy

Testes Go localizados e comparação de comportamento em repositório Git.

### Requirement trace

- R1 [satisfied] test:TestSkillsGateRepositoryTiming
- R2 [satisfied] test:TestSkillsGateInProcessParity
- R3 [satisfied] test:TestTheGatesKeepTheProcessBoundary

## 7. Final Report

### Delivered scope

No POSE f574f7123 o skills-check passou de 1 spawn POSE e 63,16 ms para zero e 10,81 ms, com saída e código iguais. A varredura verifica cancelamento entre skills. O lint-spec gastou 1,486 s com 1 spawn. No Harne8, check iniciou 1 processo e esgotou o limite do wrapper em 30,05 s.

### Residual risks

Check e lint-spec mantêm isolamento para interrupção forte de leituras longas. Skills-check recorre ao binário com POSE_EXECUTABLE ou troca de versão. Uma leitura síncrona iniciada pode terminar após o cancelamento.

### Execution log

Implementação e testes locais, sem fechamento.
- Rodada local 07. No POSE f574f7123 o skills-check passou de 1 spawn POSE e 63,16 ms para zero e 10,81 ms, com saída e código iguais. A varredura verifica cancelamento entre skills. O lint-spec gastou 1,486 s com 1 spawn. No Harne8, check iniciou 1 processo e esgotou o limite do wrapper em 30,05 s.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
