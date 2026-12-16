---
slug: pose-operator-flow-gaps-of-2026-12-15
status: in-progress
created_at: 2026-12-15
completed_at:        # stamped on the transition to status: done
supersedes:          # slug of the superseded spec (when applicable)
depends_on:          # prerequisites, inline list: other-spec, milestone:<roadmap>/<id>, roadmap:<slug>
remediates:          # optional explicit links: spec:slug@defect-fix, finding:rva-<16hex>/F1@revert (never inferred from depends_on)
priority: 1
components: pose-mcp
task_type: bugfix
surface: minimal
delivers:            # optional typed refs: surface:id, contract:id, capability:id, infrastructure:id, governance:id
---

# Spec: As lacunas do fluxo do operador vistas em 2026-12-15

## 1. Intent

### Goal
Duas lacunas dos verbos nativos, vistas ao fechar as specs de 2026-12-15, deixam de exigir trabalho à mão: o commit de uma remoção e a leitura de uma validação que falhou no publish.

### Business value
- Em 2026-12-15 a remoção dos `held_image_*.go` teve de ser comitada com `git commit` à mão, porque o `pose fixes commit` recusou os caminhos (`pathspec ... did not match any files`).
- Na rodada 47 um `pose publish` falhou na validação e mostrou só as contagens; o check que falhou e a sua saída se perderam com o checkout isolado, e foi preciso rodar a validação de novo para achá-lo.

### Constraints
Nenhuma garantia do commit muda: os caminhos continuam um a um, o trailer contíguo e a recusa antes de qualquer mudança.

### Non-goals
Permitir um commit de índice sem spec no publish: é uma decisão de governança, registrada como follow-up.

## 2. Requirements

### Functional
- R1: Quando um caminho nomeado já foi removido da árvore e do índice (como o `git rm` deixa) e o HEAD ainda o tem, o `pose commit` e o `pose fixes commit` comitam a remoção e a declaram como `removed:` nos artefatos.
- R2: Quando checks falham, o resumo final das etapas os nomeia depois das contagens, e o `pose validate` os nomeia pelo ID completo (`<módulo>/<stack>/<check>`), de modo que as últimas linhas que um publish mostra na falha os contêm.
- R3: Quando o processo que roda um passo do publish ou a validação do `review batch prepare` recebe SIGINT ou SIGTERM, o passo recebe SIGTERM para rodar o próprio cancelamento, e é morto se não terminar em 30 s; nenhuma validação filha sobrevive ao pai que remove o seu scratch (follow-up N1 da spec pose-validation-and-review-cost-less, fechada).
- R4: Nenhum teste entrega a um código que fecha descritores um número que outro `*os.File` ainda possui; o flake de EBADF (`bad file descriptor` ao gravar o perfil de CPU, entre outros) deixa de ocorrer.
- R5: Um check `go test` que falha nomeia, na linha `failed:` do resumo, os testes que falharam, os pacotes que não compilaram e um panic (até cinco, depois `+N`), e mostra cada falha com as linhas que ela imprimiu, até 40, em vez das últimas 10 linhas do check.
- R6: O publish guarda a saída inteira da sua validação em `<git-dir>/pose-publish/validation.log` do checkout vivo, que sobrevive ao checkout isolado, e na falha diz o caminho; uma validação que passa não deixa o arquivo. Uma falha do publish se lê ali, sem rodar os testes de novo.

## 3. Technical Plan

R1 muda `commit.go`: um helper `stagedPathsToAdd` tira do `git add` os caminhos já removidos do índice que o HEAD tem; o `git commit -- <caminhos>` continua recebendo todos. R2 muda `cliout/steps.go` (lista dos passos que falharam, nome opcional por passo) e `validate.go` (cada check nomeado pelo seu ID). R3 muda o `publishRunner` de `publish.go`, que o prepare também usa: `signal.NotifyContext` mais `exec.CommandContext`, com `Cancel` mandando SIGTERM e `WaitDelay` de 30 s. R4 corrige `TestABatchChildWaitsForItsRegistration`: o portão fechava o descritor do pipe, e o `*os.File` original fechava o mesmo número de novo ao ser finalizado, quando ele já podia ser de outro arquivo; o portão passa a receber um `dup` próprio. R5 muda `validate.go`: `failedTestsIn` dá os nomes que a linha `failed:` acrescenta ao ID do check, e `failureExcerpt` substitui as últimas 10 linhas pelo trecho de cada falha. R6 muda `publish.go`: o runner copia a saída do passo para `publishStepKeep`, que o publish aponta para o arquivo no git-dir só durante a validação.

### Artifacts
- modified: pose-mcp/internal/cli/commit.go
- created: pose-mcp/internal/cli/commit_staged_removal_test.go
- modified: pose-mcp/internal/cli/cliout/catalog.go
- modified: pose-mcp/internal/cli/cliout/steps.go
- modified: pose-mcp/internal/cli/cliout/cliout_test.go
- modified: pose-mcp/internal/cli/validate.go
- modified: pose-mcp/internal/cli/validation_cost_test.go
- modified: pose-mcp/internal/cli/publish.go
- created: pose-mcp/internal/cli/publish_signal_unix_test.go
- modified: pose-mcp/internal/cli/batch_child_gate_round32_test.go
- modified: pose-mcp/internal/cli/validate_carry_test.go
- modified: pose-mcp/internal/cli/publish_test.go
- created: .pose/starts/pose-operator-flow-gaps-of-2026-12-15.json

## 6. Validation

### Strategy

Cada requisito tem um teste que falha sem a mudança e um mutante morto.

### Requirement trace
- R1 [satisfied] test:TestPoseCommitTakesARemovalGitRmStaged
- R2 [satisfied] test:TestStepsArePlainLinesWithoutATerminal test:TestValidateNamesItsFailedChecksLast
- R3 [satisfied] test:TestAStepGetsTheTerminationItsParentGot
- R4 [satisfied] test:TestABatchChildWaitsForItsRegistration test:TestCheckCPUProfileIsPublishedWhole
- R5 [satisfied] test:TestValidateNamesItsFailedChecksLast test:TestFailedTestsInBoundsItsList test:TestAFailedCheckShowsItsFailuresNotItsLastLines
- R6 [satisfied] test:TestAFailedPublishNamesWhereItsValidationIsKept test:TestAStepsWholeOutputReachesTheKeep

## 7. Final Report

### Execution log
- 2026-12-15: R1 e R2 implementados; mutantes c1, f1, f2 e f3 mortos
- 2026-12-15: R3 (follow-up N1 da spec de custo, fechada): passo recebe SIGTERM do pai, WaitDelay 30 s; mutante s1 morto; vet em windows, darwin e freebsd
- 2026-12-15: R4: o flake de EBADF vinha do teste do portão (fd do pipe fechado duas vezes, a segunda pelo finalizador); o subconjunto Publish|Batch|... falhava 3/3, passa 2/2
- 2026-12-15: R5 e R6, pedidos pelo mantenedor depois de um publish que só disse `failed: pose-mcp/go/test, pose-mcp/go/test-cli-2` e exigiu rodar os pacotes de novo; o `--json-out` fora do projeto é recusado pelo validate, por isso a saída é guardada pelo publish; mutantes v1 a v5 e p1 a p4 mortos

### Follow-ups
- [done] Every `pose publish` that regenerates the index after its validation needs an open spec for the index commit's trailer, so once every spec is closed the operator borrows an unrelated open one (2026-12-15: pose-batch-review-checks-out-the-batch-head). Whether an administrative index commit may carry no spec is a governance decision for the maintainer. Decided by the maintainer on 2026-12-15 (ADR 2026-12-15-an-index-commit-carries-pose-index-not-a-spec): an index commit carries `POSE-Index: <generation-id>` and no spec; applied by spec pose-index-commits-carry-pose-index.
