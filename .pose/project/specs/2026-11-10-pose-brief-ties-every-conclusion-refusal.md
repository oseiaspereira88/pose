---
slug: pose-brief-ties-every-conclusion-refusal
status: in-progress
created_at: 2026-11-10
completed_at:
supersedes:
depends_on: pose-review-brief-states-the-conclusion-rules
remediates:
priority: 3
components: pose-mcp
task_type: bugfix
delivers: capability:pose-brief-ties-every-conclusion-refusal
---

# Spec: O brief da revisão declara toda regra que recusa uma conclusão

## 1. Intent

### Goal

O teste de amarração entre as mensagens de recusa e o brief cobre todas as fontes de recusa de uma conclusão, e o brief declara as regras que faltam.

### Business value

A spec do brief amarrou só as quatro funções do preflight; ficaram de fora as regras de mapeamento de causalidade, de decisão de finding, de reuso, o protocolo de rodada e `ParseReviewDraft`, entre elas três ou mais mapeamentos numa base com a mesma justificativa, uma base que não alcança requisito e uma linha `decision:` fora do bloco que discorda dele.

### Constraints

Rascunho escrito em 2026-11-10 a partir das pendências da sessão da B35; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O teste de amarração lê as mensagens de todas as fontes de recusa de uma conclusão (e não só as quatro funções do preflight).
- R2: O brief declara as regras ainda não declaradas, em uma versão nova do template (a anterior é imutável).
- R3: Cada mensagem tem uma frase do brief que a declara ou uma isenção justificada.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-brief-ties-every-conclusion-refusal.json
- modified: pose-mcp/internal/pose/review_brief_preflight_tie_test.go
- modified: pose-mcp/internal/pose/review_brief.go
- modified: pose-mcp/internal/pose/review_brief_conclusion_rules_test.go
- modified: pose-mcp/internal/pose/review_brief_test.go
- modified: pose-mcp/internal/pose/review_validate_sealed_test.go
- modified: pose-mcp/internal/pose/testdata/review_brief_template_digests.json

### Delivery targets

- capability:pose-brief-ties-every-conclusion-refusal module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Ampliar a coleta de mensagens e detectar fontes ausentes.
- [x] Acrescentar regras ao próximo template sem alterar versões anteriores.
- [x] Associar cada mensagem a uma frase ou justificar a isenção.

- [ ] Revisão independente e fechamento em etapa posterior.

## 6. Validation

### Strategy

Reproduzir lacunas pelo teste de extração AST. Exercitar as regras, versões, digests históricos, parser e protocolo de rodadas. Validar o pacote com vet e compilar a CLI.

### Requirement trace

- R1 [satisfied] test:TestEveryMessageThePreflightCanRefuseWithIsStatedByTheBriefOrExempt
- R2 [satisfied] test:TestEveryReviewBriefTemplateVersionRendersWhatItRenderedWhenItWasPublished test:TestTheBriefStatesEveryRuleThePreflightEnforces
- R3 [satisfied] test:TestEveryMessageThePreflightCanRefuseWithIsStatedByTheBriefOrExempt

## 7. Final Report

### Execution log

- 2026-12-27. R1. O teste ampliado apontou inicialmente 294 fragmentos sem regra ou justificativa, incluindo constantes e trechos curtos. Acrescentei também a admissão, a atribuição e a conclusão de atestações. Cada função selecionada precisa existir. A coleta é sintática, por lista explícita de funções, e não executa uma revisão.
- 2026-12-27. R2. O template /24 declara a ligação ao requisito, a recusa de justificativas repetidas para três ou mais fatos da mesma base, a coerência das linhas decision fora do bloco e os limites do draft. UPDATE_BRIEF_GOLDEN acrescentou somente o digest /24. As versões históricas passaram sem alteração.
- 2026-12-27. R3. Cada literal não vazio das fontes selecionadas precisa de trecho presente no brief ou justificativa explícita. Testes de preflight e versões passaram.
- 28 testes localizados passaram com e sem -race. go vet ./internal/pose, build da CLI e lint estrito passaram.
