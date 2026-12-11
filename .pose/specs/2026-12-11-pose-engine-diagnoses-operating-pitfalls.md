---
slug: pose-engine-diagnoses-operating-pitfalls
status: draft
created_at: 2026-12-11
completed_at:
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
---

# Spec: O motor diagnostica as armadilhas de operação antes do custo

## 1. Intent

### Goal

As armadilhas que hoje só um agente experiente evita passam a ser detectadas pelo motor, no ponto mais barato, com o motivo e a ação a tomar.

### Business value

Na rodada 26, uma preparação de lote foi perdida por um shell sem o marcador de sessão do agente, e duas specs falharam no selo por falta de declaração de entrega, depois de quase uma hora de preparação. Outras armadilhas (locale, roots de projeto no ambiente, evidência fora do `results_path`) já custaram rodadas antes. Um agente novo, ou de outro projeto, cai em todas.

### Constraints

Cada diagnóstico roda onde é barato: antes da validação do lote, no lint, no `pose doctor`. Os que mudariam um resultado hoje aceito começam advisory. Nada aqui muda o significado de evidência, aprovação ou closeout.

### Non-goals

Práticas de um ambiente de agente específico (shell, sandbox, CI de um projeto).

## 2. Requirements

- R1: `pose review batch prepare` verifica, antes de qualquer close ou validação, que o selo terá a execução de implementação (o marcador da sessão do agente está no ambiente); sem ele, recusa com a causa e a correção.
- R2: `pose lint-spec` de uma spec em andamento avisa quando um caminho declarado fica numa raiz de entrega sem declaração de entrega, a mesma condição que hoje só o selo recusa.
- R3: `pose validate` executa seus subprocessos Git com locale C, e avisa quando `POSE_PROJECT_ROOT`, `POSE_PROJECT_ROOTS` ou `POSE_DEFAULT_PROJECT_ID` do ambiente apontam para outro projeto.
- R4: `pose doctor` avisa quando o diretório temporário fica num sistema de arquivos com cota menor que a necessária para a validação.
- R5: `pose close` recusa evidência de validação gravada fora do `results_path` da policy, dizendo o comando que a grava no lugar certo.
- R6: `pose settings set --apply` e qualquer edição de policy feita pelo motor avisam quando um lote está aberto, porque o digest de contrato muda e runs interrompidos deixam de poder ser retomados.
- R7: `pose index` avisa quando um change set inclui commit que o HEAD não alcança.
- R8: O lint aponta, em `### Artifacts` e `### Delivery targets`, linhas de lista que não são uma claim ou um alvo válidos.

## 3. Technical Plan

Cada requisito é um diagnóstico no comando citado, com o texto da causa e da ação. Antes de implementar cada um, verificar se o motor já o faz em outro ponto e reaproveitar a regra existente.

### Artifacts
- created: .pose/specs/2026-12-11-pose-engine-diagnoses-operating-pitfalls.md

## 4. Tasks

- [ ] R1 a R8

## 5. Decisions
- D1: Diagnosticar no motor vale mais que documentar: o diagnóstico chega a quem não leu o manual.

## 6. Validation

### Strategy
Uma fixture por armadilha, reproduzindo a condição que causou a perda, com o diagnóstico esperado; mutações que desligam cada diagnóstico reprovam o teste.

## 7. Final Report

### Delivered scope

### Execution log
- 2026-12-11: spec aberta a pedido do usuário, a partir das armadilhas levantadas nas rodadas 20 a 26.
