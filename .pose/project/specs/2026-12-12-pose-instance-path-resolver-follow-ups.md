---
slug: pose-instance-path-resolver-follow-ups
status: draft
created_at: 2026-12-12
completed_at:
supersedes:
depends_on: pose-instance-path-resolver
remediates:
priority: 3
components: pose-mcp
task_type: fix
surface: minimal
delivers: capability:instance-path-resolver-follow-ups
---

# Spec: O resolvedor de caminhos admite a raiz escolhida e mantém o remédio

## 1. Intent

### Goal

`pose context --project-id` admite o layout da raiz que seleciona, um redirect para um layout mais novo mantém o diagnóstico de atualização, e a saída humana mostra esse diagnóstico.

### Business value

A rodada 31 aprovou o `pose-instance-path-resolver` com três follow-ups (Select14, Redirect14 e Text14). Os três afetam o leitor comum: um contexto produzido sem admissão do layout e uma recusa que perde a instrução de atualização, tanto em JSON quanto em texto. Pelo mérito, valem a correção. Ficam numa spec própria para que a aprovação do resolvedor já revisado não volte à revisão.

### Constraints

Os estados de recusa continuam os de hoje. Cada correção tem um teste que reprova sem ela.

### Non-goals

Mudar o formato da revisão de contexto.

## 2. Requirements

- R1: `pose context --project-id B` admite o layout da raiz de B antes de ler qualquer coisa dela (Select14).
- R2: Um redirect de spec para um layout mais novo devolve o diagnóstico de atualização, também em JSON (Redirect14).
- R3: A saída humana de uma recusa mostra o diagnóstico com a instrução de atualização (Text14).
- R4: No layout 2 com os dois pais presentes, `pose check --cpu-profile` e `--json-out` comparam os mesmos nomes antes de publicar qualquer um (Profile15).

## 3. Technical Plan

As mudanças ficam em `agent_project_context.go`, `artifact_ref.go` e `cli/project_context.go`.

### Artifacts
- created: .pose/specs/2026-12-12-pose-instance-path-resolver-follow-ups.md

### Delivery targets
- capability:instance-path-resolver-follow-ups module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [ ] R1
- [ ] R2
- [ ] R3
- [ ] R4

## 6. Validation

### Strategy
Um teste por requisito, cada um reprovado por uma mutação que desfaz a correção.

### Requirement trace

## 7. Final Report

### Execution log

- 2026-12-12: aberta a partir dos follow-ups Select14, Redirect14 e Text14 da rodada 31, julgados pelo mérito como correções que valem a pena.
- 2026-12-13: a rodada 32 repetiu R1–R3 (Selection15, Redirect15, Text15) e acrescentou Profile15 como R4.
