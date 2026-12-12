---
slug: pose-reclaims-its-own-leftovers
status: in-progress
created_at: 2026-12-12
completed_at:
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: minimal
delivers:
---

# Spec: O POSE recolhe o que ele mesmo deixa no disco

## 1. Intent

### Goal

Tudo o que o motor cria fora do repositório para trabalhar passa a ter dono, prazo e uma limpeza. Isso inclui os diretórios de runtime das revisões, os worktrees e branches dos lotes, os stores privados de gitlinks e os registros de worktree no repositório. No modo adiado, a limpeza acontece sozinha nos pontos do fluxo em que o motor já sabe que o trabalho terminou. Fora deles, `pose doctor` mostra quanto há para recolher e `pose gc` recolhe.

### Business value

Em 2026-12-12, o TMPDIR desta máquina tinha cerca de 21 mil entradas e 100 GiB. Entre elas havia milhares de `pose-review-run-*` e `.pose-dispatch-fixture-*`, além de worktrees de revisão ainda registrados no clone. A falta de memória que interrompeu um `verify_push` veio junto com esse acúmulo. O usuário observou que, para quem adota o POSE em outro projeto, isso aparece como um defeito do POSE: o disco enche com o uso normal das revisões delegadas e dos lotes, sem nenhum comando que diga o que é seguro apagar.

### Constraints

Nada é apagado sem prova de que pertence ao motor e de que nenhum run vivo o usa. A prova é o nome no formato do motor, mais a ausência de marcador ativo e de lock mantido. Uma sessão retomável mantém o seu diretório até a retomada, ou até o prazo, e o prazo é uma setting. A limpeza segue os limites que o motor já impõe ao reaper: não segue links e não sai do diretório de origem. Remover um registro de worktree usa `git worktree remove` e `prune`, nunca apaga `.git` à mão.

### Non-goals

Limpar o cache de compilação do Go, que é do Go e tem sua própria poda, nem clones que o operador fez à mão. Mudar onde os diretórios de runtime ficam.

## 2. Requirements

- R1: Cada família que o motor cria fora do repositório tem um reconhecedor que diz se a entrada é do motor, se está viva e se é retomável. As famílias são os runtimes `pose-review-run-*`, os worktrees de lote ao lado do repositório, os stores de gitlink e os registros de worktree que apontam para um runtime que não existe mais.
- R2: `pose gc [--json] [--apply]` lista, por família, as entradas recolhíveis com tamanho e motivo, e só remove com `--apply`. Uma entrada viva ou retomável dentro do prazo aparece como mantida, com o motivo.
- R3: No modo adiado, `pose review batch finish`, e também `prepare` quando encontra um lote anterior já terminado, recolhem o que os runs daquele lote deixaram. O resultado informa quanto foi recolhido.
- R4: `pose doctor` avisa quando as sobras do motor passam de um limite em contagem ou bytes e mostra o comando `pose gc --apply`.
- R5: O prazo para sessões retomáveis é a setting `housekeeping.resumable_retention`, com padrão de 7 dias. Uma entrada com marcador ativo ou lock mantido nunca é recolhida.
- R6: Os testes do pose-dist não deixam sobras. O `TestMain` de cada pacote que dispara runs aponta `TMPDIR` para um diretório próprio e o remove ao final, e um teste guarda recusa um pacote que crie runtimes fora dele.

## 3. Technical Plan

Primeiro, medir. Num TMPDIR de uso real, contar cada família e separar quantas entradas vieram de runs interrompidos, quantas de falhas de limpeza e quantas dos testes.

Os reconhecedores reaproveitam o que o motor já tem: `reviewRuntimeNameRE`, os marcadores de `markDelegationActive`, o ledger de attempts para saber se uma sessão é retomável, e o registro do lote para os worktrees. O `gc` usa a mesma remoção confinada do reaper.

R3 é uma decisão de arquitetura: o motor apaga sozinho dentro do fluxo do usuário. Ela pede uma ADR antes de implementar. A recomendação é recolher automaticamente só o que tem prova de dono e de fim, e deixar o resto para `pose gc`.

R6 sozinho resolve a maior parte do acúmulo desta máquina e não muda nenhum contrato, então pode ir primeiro.

### Artifacts
- created: .pose/specs/2026-12-12-pose-reclaims-its-own-leftovers.md
- created: .pose/starts/pose-reclaims-its-own-leftovers.json
- modified: pose-mcp/internal/testgit/testgit.go
- modified: pose-mcp/internal/testgit/testgit_test.go

## 6. Validation

### Strategy
Cada requisito tem um teste que reprova antes da mudança: uma entrada viva, retomável ou fora do formato do motor nunca é removida, e uma sobra provada é. R6 tem um guarda que reprova um pacote que deixe runtimes no TMPDIR comum.

## 7. Final Report

### Execution log

- 2026-12-12: R6 primeiro. `testgit.Isolate`, que o `TestMain` de todo pacote que roda Git já chama (o guarda de cobertura de `testgit` exige), passa a dar à suíte um TMPDIR próprio e a removê-lo no fim, inclusive diretórios sem permissão de escrita; os processos pose que os testes iniciam herdam o TMPDIR. Teste: `TestIsolateGivesTheSuiteAPrivateTempDir`.
- 2026-12-12: aberta como rascunho a pedido do operador, depois de liberar 90 GiB de sobras no TMPDIR desta máquina.
- 2026-12-12: Opened as a draft at the operator's request on 2026-12-12, after 90 GiB of engine and test leftovers were removed from TMPDIR by hand.
- 2026-12-12: testgit.Isolate, which every package that runs Git already calls from TestMain, now points TMPDIR at a directory of its own and removes it at the end, read-only directories included; the pose processes the tests start inherit it. Full suite green with -timeout 30m.
