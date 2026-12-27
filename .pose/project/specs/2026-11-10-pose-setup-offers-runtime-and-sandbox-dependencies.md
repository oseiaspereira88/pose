---
slug: pose-setup-offers-runtime-and-sandbox-dependencies
status: in-progress
created_at: 2026-11-10
completed_at:
supersedes:
depends_on: pose-claude-sandboxed-profile
remediates:
priority: 3
components: pose-mcp
task_type: feature
delivers: capability:pose-setup-offers-runtime-and-sandbox-dependencies
---

# Spec: O pose setup oferece as dependências do runtime e do sandbox

## 1. Intent

### Goal

O `pose setup` trata as dependências opcionais (bubblewrap e socat para o perfil sandboxed do Claude, o runtime por worktree) como decisões de capacidade, mostra o que cada uma muda e como instalar.

### Business value

Hoje só o `pose doctor` avisa das dependências de um perfil (`delegation.requirements`); o onboarding do `pose setup` oferece só a capacidade `delegated-review`.

### Constraints

Rascunho escrito em 2026-11-10 a partir das pendências da sessão da B35; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O `pose setup` lista a capacidade com o que muda e o comando de instalação por plataforma.
- R2: Decidir, adiar e recusar ficam registrados como nas outras capacidades.
- R3: O `pose doctor` continua avisando quando a capacidade foi adotada e a dependência falta.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-setup-offers-runtime-and-sandbox-dependencies.json
- modified: pose-mcp/internal/pose/capability_catalog.go
- modified: pose-mcp/internal/pose/capability_catalog_test.go
- modified: pose-mcp/internal/cli/setup.go
- created: pose-mcp/internal/cli/setup_dependencies_test.go
- modified: pose-mcp/internal/cli/doctor.go

### Delivery targets

- capability:pose-setup-offers-runtime-and-sandbox-dependencies module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] R1. Mostrar efeitos e instalação por plataforma no setup.
- [x] R2. Usar o fluxo de adoção, adiamento e recusa.
- [x] R3. Avisar no doctor quando a dependência adotada faltar.

- [ ] Revisão independente e fechamento em etapa posterior.

## 6. Validation

### Strategy

Exercitar catálogo, setup em modo informativo e interativo, persistência, doctor com dependência ausente e sem adoção. Verificar que os testes não executam instaladores nem iniciam runtime.

### Requirement trace

- R1 [satisfied] test:TestSetupOffersOptionalDependencies
- R2 [satisfied] test:TestSetupOptionalDecisionsSurviveReload
- R3 [satisfied] test:TestDoctorWarnsForAdoptedOptionalDependencies

## 7. Final Report

### Execution log

- 2026-12-27. R1. TestSetupOffersOptionalDependencies passou em instalação nova, texto e JSON, com instruções Linux, macOS e Windows/WSL 2. O runtime acompanha a CLI.
- 2026-12-27. R2. TestSetupOptionalDecisionsSurviveReload e testes de catálogo e setup passaram. Adoções opcionais ficam em optional_tools no registro de decisões. Recusa e adiamento usam o fluxo existente. A política de revisão permaneceu idêntica. TestSetupOnAFreshInstallNamesTheNextStep precisou de GIT_CONFIG_NOSYSTEM=1 para isolar a identidade do host.
- 2026-12-27. R3. TestDoctorWarnsForAdoptedOptionalDependencies confirmou os avisos do runtime e do sandbox, sem criação de endpoint. O diagnóstico de perfis declarados foi preservado.
- 26 testes com e sem race passaram com GIT_CONFIG_NOSYSTEM=1. Vet, build e lint estrito passaram.
