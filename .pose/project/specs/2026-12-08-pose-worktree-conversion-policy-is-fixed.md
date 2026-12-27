---
slug: pose-worktree-conversion-policy-is-fixed
status: in-progress
created_at: 2026-12-08
completed_at:
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: 
---

# Spec: A verificação do worktree usa uma política de conversão fixa

## 1. Intent

### Goal

O checkout de revisão e a verificação do worktree materializam e comparam os arquivos rastreados sob uma única política de conversão de fim de linha, que exclui atributos e configuração do ambiente e mantém a conversão que o projeto declara.

### Business value

A rodada 14 (N41 a N44) mostrou que `core.autocrlf` pessoal, atributos de fora do commit e o caminho de staged/untracked podem fazer a mesma árvore parecer diferente, ou diferenças reais parecerem iguais, conforme a máquina.

### Constraints

A evidência de staged e untracked continua. Nenhuma conversão pedida pelo `.gitattributes` commitado é perdida.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O checkout e a verificação usam a mesma política, montada de configuração fixa (`core.autocrlf=false`, `core.eol` padrão, sem `core.attributesFile`, sem `GIT_ATTR_SOURCE`) mais o `.gitattributes` commitado.
- R2: Os atributos do ambiente (arquivo global, `info/attributes`, variáveis) não alteram o resultado da verificação.
- R3: Arquivos rastreados são comparados com os bytes que a política fixa materializa, não com o índice bruto.
- R4: Staged e untracked continuam reportados como hoje.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-worktree-conversion-policy-is-fixed.json
- modified: .pose/knowledge/state/components/pose-mcp.json
- modified: .pose/project/assessments/README.md
- modified: .pose/project/assessments/consolidated.md
- modified: .pose/project/assessments/pose-mcp.md
- created: pose-mcp/internal/pose/git_conversion.go
- modified: pose-mcp/internal/pose/git_snapshot_integrity.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_dispatch_gitlinks.go
- modified: pose-mcp/internal/pose/worktree_autocrlf_test.go

### Delivery targets

## 4. Tasks

- [x] R1
- [x] R2
- [x] R3
- [x] R4

## 5. Decisions
- D1: D1: Uma política, não duas: o leitor do snapshot e o do worktree chamam o mesmo construtor de ambiente Git.

## 6. Validation

### Strategy
Matriz de conversão como fixture (autocrlf true/input/false, eol=crlf declarado, atributo global, `info/attributes`) com o mesmo veredito em todas; cada teste reprova sem a correção.

### Requirement trace

- R1 [satisfied] test:TestFixedReviewConversion test:TestCommittedAttributeConversionIsTheCheckout
- R2 [satisfied] test:TestFixedReviewConversion test:TestPersonalAttributesDoNotDecideTheComparison
- R3 [satisfied] test:TestWorktreeDivergenceRejectsPersonalConversion test:TestNormalizedBytesAreNotACheckout
- R4 [satisfied] test:TestFixedReviewConversion

## 7. Final Report

### Delivered scope

Checkout de revisão e comparação em ambiente Git isolado. Atributos do commit governam os bytes. Configuração pessoal, info/attributes e GIT_ATTR_SOURCE ficam fora da conversão. Staged e untracked permanecem visíveis.

### Residual risks

Atributos que dependem de drivers de filtro instalados apenas na máquina não carregam configurações pessoais. Checkout pessoal com conversão diferente da política passa a divergir.

### Execution log

- 2026-12-08: spec aberta a partir dos follow-ups em espera da rodada 14 do lote.
- Rodada local 04. Checkout de revisão e comparação em ambiente Git isolado. Atributos do commit governam os bytes. Configuração pessoal, info/attributes e GIT_ATTR_SOURCE ficam fora da conversão. Staged e untracked permanecem visíveis.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
