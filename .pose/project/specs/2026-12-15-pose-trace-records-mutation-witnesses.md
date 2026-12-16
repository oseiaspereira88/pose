---
slug: pose-trace-records-mutation-witnesses
status: draft
created_at: 2026-12-15
completed_at:
supersedes:
depends_on:
remediates:
priority: 4
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:trace-records-mutation-witnesses
---

# Spec: O trace registra mutantes que o teste pega

## 1. Intent

### Goal

Um requisito do trace pode trazer, além do teste que o satisfaz, um ou mais mutantes: uma troca pequena no código do requisito que faz esse teste falhar. O POSE registra o mutante como evidência e sabe repeti-lo num checkout isolado, de modo que o revisor e o `pose check` conferem que o teste discrimina, e não só que existe e passa.

### Business value

Hoje o trace prova que um teste existe e passa (`R1 [satisfied] test:X`), não que ele falharia se o requisito quebrasse. Os revisores apontam essa fraqueza com frequência. Na rodada 45, o A9 diz que o teste do trace do R5 de `pose-reclaims-its-own-leftovers` pode passar por cima da prova de PID, e várias specs registram em `### Accepted limits` guardas sem teste que falhe. O agente que implementa já verifica isso à mão, aplicando uma troca, rodando o teste e restaurando o arquivo, e anota "mutantes mortos" no execution log. Ninguém consegue conferir essa anotação.

### Constraints

O mutante é escolhido por quem implementa, um ou dois por requisito; o POSE não gera mutantes. A ferramenta com que cada agente faz a verificação é dele e continua com ele: o POSE registra e confere o resultado, não impõe a ferramenta. A repetição nunca edita o worktree de quem trabalha: roda num checkout isolado, como os gates do `pose publish`. O comando de teste vem da matriz de validação do módulo, com um padrão de seleção do teste, para não ficar preso a Go.

### Non-goals

Gerar mutantes automaticamente ou medir cobertura de mutação. Tornar o mutante obrigatório: é uma evidência a mais do trace, opcional.

## 2. Requirements

- R1: Uma linha do requirement trace pode citar mutantes, cada um com o arquivo, o trecho original, o trecho trocado e o teste do trace que deve falhar com a troca.
- R2: Um verbo repete os mutantes de uma spec num checkout isolado do commit pedido. Para cada mutante, ele confere que o trecho original existe uma única vez, que o teste passa sem a troca e falha com ela, e diz o resultado.
- R3: O `pose check` e a revisão em lote mostram, por requisito, se há mutante registrado e o resultado da última repetição. Um mutante que deixou de falhar o teste aparece como aviso.

## 3. Technical Plan

A definir quando a spec sair do rascunho. Ponto de partida: o checkout isolado do `pose publish` e o comando de teste por stack da matriz de validação.

### Artifacts

### Delivery targets
- capability:trace-records-mutation-witnesses module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/check.go

## 6. Validation

### Strategy

A definir quando a spec sair do rascunho.

### Requirement trace

## 7. Final Report

### Execution log
- 2026-12-15: aberta como rascunho, de prioridade baixa, por decisão do mantenedor: aproveitar a verificação por mutantes que o agente faz à mão, mas sem trazer a ferramenta do agente para o POSE.

### Follow-ups
