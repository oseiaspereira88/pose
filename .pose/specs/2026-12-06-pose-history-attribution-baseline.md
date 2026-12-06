---
slug: pose-history-attribution-baseline
status: draft
created_at: 2026-12-06
completed_at:
supersedes: pose-retroactive-attribution-record
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:history-attribution-baseline
---

# Spec: A linha de base de histórico substitui o manifesto de atribuição assinado

## 1. Intent

### Goal

O motor julga a atribuição de caminhos só a partir de um commit de linha de base registrado na política de artefatos; mudanças anteriores a ele aparecem como informação, sem chave nem assinatura, e commits sem trailer continuam livres.

### Business value

O manifesto assinado de `pose-retroactive-attribution-record` exige gestão de chaves em todo projeto e tem autoridade circular (revisão em lote, F1); a mesma situação, histórico anterior às regras, aparece em todo projeto que atualiza o POSE.

### Constraints

Nenhum gate recusa um commit por não ter trailer. A linha de base não avança sem uma action request respondida.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A política de artefatos aceita `history_baseline` (um commit); uma mudança de caminho feita pela linha de base ou por um ancestral dela não gera erro `undeclared`, e sim um achado informativo `pre-baseline`, contado no relatório; mudanças posteriores são julgadas como antes.
- R2: `pose install` registra o `HEAD` como linha de base ao instalar num repositório com histórico; `pose update` oferece registrá-la quando liga uma regra de atribuição mais rígida.
- R3: `pose check --strict` recusa uma linha de base que não é ancestral do `HEAD` ou que avançou sem a action request respondida que a política nomeia; voltar a linha de base é sempre permitido.
- R4: Um commit sem trailer não é atribuído a nenhuma spec nem recusado por nenhum gate.
- R5: No pose-dist, a linha de base cobre o histórico que o manifesto cobria, o `pose check --strict` passa sem o manifesto, e o manifesto, sua assinatura e o leitor dele são removidos.

## 3. Technical Plan

### Artifacts
- created: .pose/adr/2026-12-06-history-attribution-baseline.md
- created: .pose/specs/2026-12-06-pose-history-attribution-baseline.md
- modified: pose-mcp/internal/pose/delivery_integrity.go
- modified: pose-mcp/internal/pose/delivery_integrity_cache.go
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/install.go
- created: pose-mcp/internal/cli/history_baseline_test.go
- modified: pose-mcp/internal/cli/surface_check.go
- modified: pose-mcp/internal/pose/index_generation.go
- modified: pose-mcp/internal/scaffold/distpolicy/distpolicy.go
- modified: pose-mcp/internal/scaffold/distpolicy/distpolicy_test.go
- removed: pose-mcp/internal/cli/artifact_attributions.go
- removed: pose-mcp/internal/cli/artifact_attributions_test.go
- removed: pose-mcp/internal/pose/artifact_attribution_index_test.go
- modified: .pose/policy/artifacts.json
- removed: .pose/policy/artifact-attributions.json
- removed: .pose/policy/artifact-attributions.json.sig

### Delivery targets
- capability:history-attribution-baseline module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/artifact_integrity.go

## 4. Tasks

- [x] ADR
- [x] Implementar R1–R4 com testes
- [x] Registrar a linha de base do pose-dist e remover o manifesto (R5)

## 5. Decisions
- D1: A linha de base vive na política de artefatos, ao lado de `adopted_at`, e não num arquivo próprio: é a mesma decisão de adoção, para commits.

## 6. Validation

### Strategy
Testes com repositório temporário: mudança anterior e posterior à linha de base, commit sem trailer, linha de base avançada com e sem action request; `pose check --strict` do pose-dist sem o manifesto.

### Requirement trace
- R1 [satisfied] test:TestHistoryBaselineJudgesOnlyLaterChanges
- R2 [satisfied] test:TestInstallRecordsTheHistoryBaseline
- R3 [satisfied] test:TestHistoryBaselineMovesForwardOnlyWithAnAnswer
- R4 [satisfied] test:TestHistoryBaselineJudgesOnlyLaterChanges
- R5 [satisfied] report:.pose/policy/artifacts.json

## 7. Final Report

### Delivered scope
A linha de base de histórico: política, julgamento só de mudanças posteriores, registro na instalação e o `check` que recusa um avanço sem action request respondida. Falta a troca no pose-dist (R5).

### Execution log
- 2026-12-06 (R5): o pose-dist registra a linha de base em f7b2fcc7, o commit que o manifesto cobria; num clone de ensaio, sem o manifesto, `pose index` e `pose check --strict` passam com os mesmos 77 avisos e 0 erros. O manifesto, a assinatura, o leitor e os testes dele foram removidos; o registro da chave em `actions.json` fica, sem uso pelo motor.
- 2026-12-06: R1–R4 implementados; o cálculo dos caminhos anteriores à linha de base fica no resolvedor compartilhado de change sets, então vale para `index`, `check` e `artifact-check`. O `pose update` ainda não oferece registrar a linha de base (parte da R2), que fica para o passo da R5.
