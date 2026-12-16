---
slug: pose-lint-spec-reads-what-its-gates-read
status: done
created_at: 2026-12-08
completed_at: 2026-12-11
supersedes:
depends_on:
remediates:
priority: 1
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:lint-spec-reads-what-its-gates-read
---

# Spec: O lint de uma spec lê o que os gates dela leem

## 1. Intent

### Goal

O `pose lint-spec` de uma spec em andamento acusa o que o `pose index` e o `pose roadmap-check` vão recusar nela, e aceita uma citação de teste que já existe no worktree, mesmo antes do `git add`.

### Business value

Na triagem da rodada 14 do lote (2026-12-08), duas leituras divergiram. Primeiro, uma spec em andamento com o mesmo caminho declarado como `created` e `modified` passou no lint e só parou no `roadmap-check`: o lint só lê a seção Artifacts das specs `done`. Segundo, uma citação `test:` de um teste recém-escrito falhou no lint como "names no test" até o arquivo ser adicionado ao Git, porque o catálogo de testes lista só arquivos rastreados. O primeiro deixa passar um erro e o segundo acusa um erro que não existe.

### Constraints

O `pose close` continua resolvendo citações só contra arquivos rastreados: o fechamento julga o que foi commitado.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O lint de uma spec que não está `done` lê a seção Artifacts como o índice a lê, e uma ação duplicada ou contraditória para um caminho é erro do lint, com o diagnóstico do índice.
- R2: O lint resolve uma citação `test:` contra os arquivos rastreados e os não rastreados e não ignorados do worktree, inclusive os escritos depois de uma primeira leitura no mesmo processo; o catálogo do `pose close` continua só com os rastreados.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-lint-spec-reads-what-its-gates-read.md
- modified: pose-mcp/internal/cli/lintspec.go
- modified: pose-mcp/internal/pose/test_catalog.go
- modified: pose-mcp/internal/pose/test_catalog_test.go
- modified: pose-mcp/internal/pose/cache_lifetime_test.go
- modified: pose-mcp/internal/cli/lint_delivery_profiles_test.go

### Delivery targets
- capability:lint-spec-reads-what-its-gates-read module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/lintspec.go

## 4. Tasks

- [x] Artifacts lidos em toda spec não concluída (R1)
- [x] Catálogo de testes do worktree para o lint (R2)

## 5. Decisions
- D1: O lint lê o worktree e o fechamento lê o histórico. O lint serve a quem está editando a spec, e o `close` sela o que foi commitado; por isso o catálogo tem duas formas, e só o lint usa a do worktree.
- D2: A chave do cache do catálogo do worktree inclui nome, tamanho e data de cada arquivo não rastreado, então um teste escrito depois de uma primeira leitura é lido sem desligar o cache para o `lint --all`.

## 6. Validation

### Strategy
Testes que reprovam sem a correção: o lint de uma spec em andamento com `created` e `modified` do mesmo caminho falha com o diagnóstico do índice; uma citação de um teste não rastreado resolve no lint, depois de o mesmo teste provar que um nome inventado é recusado; o catálogo do `close` não lê o arquivo não rastreado, e nenhum dos dois lê um arquivo ignorado.

### Requirement trace
- R1 [satisfied] test:TestLintCatchesWhatIndexRefusesBeforeDone
- R2 [satisfied] test:TestLintCatchesWhatIndexRefusesBeforeDone test:TestTheWorktreeCatalogReadsUntrackedTests

## 7. Final Report

### Delivered scope
O lint acusa ações de artefato duplicadas em qualquer spec não concluída e resolve testes ainda não adicionados ao Git.

### Execution log
- 2026-12-08: as duas lacunas apareceram na triagem da rodada 14. Cada parte do teste foi rodada sem a sua correção e reprovou.
- 2026-12-09 (rodada 20): corrigidos F1, F2 e F3. Uma política de artefatos ilegível é erro de lint, como o index a reporta, e não motivo para pular a checagem de Artifacts (`TestAnUnreadableArtifactPolicyIsALintError`). A chave do catálogo do worktree inclui os arquivos não rastreados dos repositórios aninhados registrados, que o builder lê (F1). Uma listagem de não rastreados que falha deixa o catálogo indisponível, nunca vazio (F3) (`TestTheWorktreeCatalogSeesNestedUntrackedTests`). As três mutações reprovam.
- 2026-12-10 (rodada 22, LR3-Unavailable): num projeto Git, uma listagem do worktree que falha devolve erro do catálogo de testes do worktree, que o lint reporta; fora do Git continua sem catálogo e sem erro (`TestAnUnlistableWorktreeIsAnError`; a mutação reprova).
- 2026-12-10 (rodada 23): N41 — a chave do catálogo do worktree passou a incluir também a lista de arquivos rastreados de cada repositório lido. Assim, um teste adicionado ao stage depois da primeira leitura é lido pela seguinte (`TestTheWorktreeCatalogSeesAStagedTest`; a mutação reprova). N42 — no modo worktree, um repositório aninhado registrado cuja listagem rastreada falha anula o catálogo, que não sai mais parcial. Não há teste dedicado para N42: provocar a falha de listagem exige quebrar o Git do repositório aninhado, e a mudança é o retorno no ramo de erro.
- 2026-12-10 (rodada 24, N501): a chave do catálogo de testes do worktree passou a incluir também o tamanho e o mtime dos arquivos rastreados, não só a lista deles. Um teste acrescentado a um arquivo de teste já rastreado depois da primeira leitura é lido na seguinte. O mutante sem o estado reprova o teste.

### Follow-ups

- [open] Read the artifact policy from the instance root of either layout instead of lintProjectRoot (batch round 20, F4): waits because layout 2 is not published in any instance, so every spec today resolves under .pose/specs, where lintProjectRoot is the project root (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] List untracked files inside initialized Git submodules that are not registered module overrides (batch round 22, LR3-Submodules): waits because a test in an unregistered submodule is not run by any registered check either, so lint and the gate it mirrors agree (owner:@pose-maintainers crit:low review:2027-01-31)
