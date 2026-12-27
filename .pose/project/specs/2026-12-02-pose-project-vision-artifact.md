---
slug: pose-project-vision-artifact
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-knowledge-briefing-type, pose-spec-phase-events
remediates:
priority: 42
components: pose-mcp
task_type: feature
delivers: surface:project-vision-artifact
surface: standard
---

# Spec: Visão versionada do projeto

## 1. Intent

### Goal

Um artefato de visão versionado declara frentes com resultados observáveis, responsáveis e vínculos aos roadmaps, avaliadas pela evidência de resultado.

### Business value

Uma frente atravessa vários roadmaps e deve ser medida pelo resultado, não pelo número de specs fechadas. Proposta do briefing `.pose/reports/2026-11-30-pose-delivery-scale-briefing.md` (consolidado em 2026-12-02).

### Constraints

Só compromissos reconhecidos pelas fontes canônicas entram na previsão padrão.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `.pose/` (família `project/`) tem um artefato de visão com frentes, resultados, responsáveis e roadmaps.
- R2: O `pose check` acusa roadmap ligado a frente inexistente.
- R3: Uma frente mostra a evidência de resultado declarada e sua fonte.

## 3. Technical Plan

### Artifacts
- created: .pose/project/vision.json
- created: .pose/execution/starts/pose-project-vision-artifact.json
- created: pose-mcp/internal/cli/vision.go
- created: pose-mcp/internal/cli/vision_test.go
- modified: pose-mcp/internal/cli/check.go
- modified: docs-site/docs/cli.md

### Delivery targets
- surface:project-vision-artifact module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 valida o arquivo versionado e seus campos em fixture. R2 exercita roadmap ligado a frente ausente e referências divergentes. R3 confere resultado, evidência e fonte sem adicionar compromissos à previsão.

### Execution log

2026-12-27 — A visão registra uma frente ligada ao roadmap de previsão
existente e uma observação do handoff. Responsável conforme o handoff.
O check compara vision_front com os vínculos declarados e exige fonte em
cada evidência. Nenhuma frente cria compromissos no estimador.

### Requirement trace

- R1 [satisfied] test:TestVisionRecord
- R2 [satisfied] test:TestVisionLinks
- R3 [satisfied] test:TestVisionRecord test:TestVisionLinks

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
