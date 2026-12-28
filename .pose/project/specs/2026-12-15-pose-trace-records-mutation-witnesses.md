---
slug: pose-trace-records-mutation-witnesses
status: in-progress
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

A CLI trace-replay resolve um commit local, aplica uma substituição por checkout e guarda observações locais por identidade da spec e do mutante. A leitura do trace nunca executa testes.

### Artifacts

- created: .pose/execution/starts/pose-trace-records-mutation-witnesses.json
- modified: pose-mcp/internal/pose/trace.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/validate.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/review_batch.go
- created: pose-mcp/internal/pose/trace_mutations.go
- created: pose-mcp/internal/pose/trace_mutations_test.go
- created: pose-mcp/internal/cli/trace_replay.go
- created: pose-mcp/internal/cli/trace_replay_test.go
- modified: .pose/governance/validation-matrix.json

### Delivery targets
- capability:trace-records-mutation-witnesses module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/check.go

## 4. Tasks

- [x] Interpretar mutantes como sufixo JSON no trace.
- [x] Repetir em checkouts isolados com seletor da matriz do commit.
- [x] Exibir os resultados locais no check e no lote.

## 6. Validation

### Strategy

Testar gramática, limites e ausência de referências falsas, depois executar contra repositório temporário com casos de falha, sobrevivência e ambiguidade. Conferir check e lote sem revisão.

### Requirement trace

- R1 [satisfied] test:TestTraceMutationsBindOnlyExplicitTests mutants:[{"file":"pose-mcp/internal/pose/trace_mutations.go","test":"TestTraceMutationsBindOnlyExplicitTests","original":"item[\"replacement\"] == nil","replacement":"item[\"replacement\"] == nil && false"}]
- R2 [satisfied] test:TestTraceReplayIsolatedAndPinned, test:TestTraceReplayRejectsAmbiguousAndMissingOutcomes
- R3 [satisfied] test:TestTraceReplayCheckAndBatchReadLastObservation

## 7. Final Report

### Execution log
- 2026-12-15: aberta como rascunho, de prioridade baixa, por decisão do mantenedor: aproveitar a verificação por mutantes que o agente faz à mão, mas sem trazer a ferramenta do agente para o POSE.

- 2026-12-27. Quatro testes do parser e três da CLI passaram. A fixture usa sh via matriz, observa um mutante detectado e um sobrevivente e demonstra que um erro sem falha do teste não mata o mutante. A leitura no check e no lote apresenta o SHA local e o aviso, sem executar o teste.

- 2026-12-27. Em b5cc1fde0 o comando pose trace-replay desta spec registrou killed para R1. A troca retirou a exigência de replacement. O teste passou na base e falhou no checkout alterado. 13 testes localizados passaram com e sem -race, além de build e vet de cli e pose.

### Follow-ups
