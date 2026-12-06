---
slug: pose-history-attribution-baseline
status: draft
created_at: 2026-12-06
completed_at:
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: minimal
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

## 4. Tasks

- [ ] ADR
- [ ] Implementar R1–R4 com testes
- [ ] Registrar a linha de base do pose-dist e remover o manifesto (R5)

## 5. Decisions
- D1: A linha de base vive na política de artefatos, ao lado de `adopted_at`, e não num arquivo próprio: é a mesma decisão de adoção, para commits.

## 6. Validation

### Strategy
Testes com repositório temporário: mudança anterior e posterior à linha de base, commit sem trailer, linha de base avançada com e sem action request; `pose check --strict` do pose-dist sem o manifesto.

### Requirement trace

## 7. Final Report

### Delivered scope
Em rascunho: ADR registrado; implementação pendente.
