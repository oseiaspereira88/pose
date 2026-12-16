---
slug: test-git-ignores-an-inherited-repository
status: done
created_at: 2026-12-10
components: pose-mcp
task_type: bugfix
surface: minimal
completed_at: 2026-12-12
---

# Spec: Testes não herdam o repositório de quem os roda

## 1. Intent

### Goal
Garantir que os comandos Git dos testes do pose-mcp ajam só sobre os repositórios temporários das fixtures.

### Business value
Em 2026-12-10, uma suíte rodada sob `git bisect run` herdou `GIT_DIR`. Um `git -C <temp> init --bare` de fixture reinicializou o clone do desenvolvedor como bare, e um `git config user.name` gravou a identidade da fixture no clone. Depois disso, `git status` e `pose review batch finish` falharam, e 35 commits saíram com o autor da fixture.

### Constraints
Manter o isolamento existente do config global (spec test-git-repos-run-no-background-maintenance).

### Non-goals
Mudar o comportamento do binário `pose` fora dos testes.

## 2. Requirements

- R1: O `TestMain` dos pacotes que criam repositórios remove as variáveis que apontam o Git para outro repositório (`GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`, diretórios de objetos, namespace, prefixo e config por ambiente) antes de rodar os testes.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-10-test-git-ignores-an-inherited-repository.md
- modified: pose-mcp/internal/testgit/testgit.go
- modified: pose-mcp/internal/testgit/testgit_test.go

O `testgit.Isolate`, que os pacotes `pose`, `cli` e `mcpserver` já chamam no `TestMain`, passa a remover essas variáveis.
- created: pose-mcp/internal/usage/main_test.go
- created: pose-mcp/internal/worktreeruntime/main_test.go
- created: pose-mcp/internal/testgit/coverage_test.go

## 6. Validation

### Strategy
`TestIsolateDropsAnInheritedRepository` define `GIT_DIR` apontando para um repositório, chama `Isolate` e cria um repositório bare de fixture. O repositório herdado continua com `core.bare=false`. `TestEveryPackageThatRunsGitIsIsolated` percorre os pacotes do módulo e recusa um cujos testes iniciam Git sem um `TestMain` que chame `Isolate`: o isolamento na partida de cada pacote é a parte da R1 que os testes do próprio `testgit` não estabelecem (rodada 27, N4-RequirementTrace).

### Requirement trace

- R1 [satisfied] test:TestIsolateDropsAnInheritedRepository test:TestIsolationCoversEveryRepositoryLocalVariable test:TestEveryPackageThatRunsGitIsIsolated

## 7. Final Report

### Execution log
- 2026-12-10: medido no clone do lote: o config mudou às 08:35:28 UTC, dez segundos depois de um `git bisect run`. O clone foi restaurado à mão (`core.bare=false`, seção `[user]` removida).
- 2026-12-10 (rodada 24, F1 high): o pacote `testgit` ganhou um `TestMain` que remove as `repositoryVariables` antes de qualquer teste. As próprias fixtures dele rodavam git antes do `Isolate` e sem ele. Prova: rodando o pacote com `GIT_DIR` apontado para um repositório externo, sem o `TestMain` o repositório externo ganha o commit `probe` da fixture de manutenção; com ele, fica sem commits.
- 2026-12-11 (rodada 26, RepoMetadataIsolation): `GIT_SHALLOW_FILE`, `GIT_GRAFT_FILE`, `GIT_IMPLICIT_WORK_TREE` e as variáveis de replace refs também apontam o git para metadados fora do fixture. A lista passa a cobrir tudo o que `git rev-parse --local-env-vars` nomeia; `TestIsolationCoversEveryRepositoryLocalVariable` compara com o próprio git (mutação morta).
- 2026-12-11 (rodada 26, rejulgamento por mérito): IsolationCoverage internal/usage e internal/worktreeruntime rodavam git init sem testgit.Isolate (sob git bisect run, reinicializariam o clone); ambos ganharam TestMain com Isolate, e TestEveryPackageThatRunsGitIsIsolated recusa um pacote cujos testes iniciam git sem esse TestMain (reprovou com usage sem o hook antes de passar).
- 2026-12-12: Round 28 N5-StartupGuard: the guard parses each test file: a git start is exec.Command/CommandContext with the literal git program, isolation is a call to Isolate in TestMain; comments and strings no longer count. N5-ConfigCleanup: the cleanup gives back GIT_CONFIG_GLOBAL.
- 2026-12-12: The created claim already covers the file.

### Follow-ups
