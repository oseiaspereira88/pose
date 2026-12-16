---
slug: pose-dispatch-git-guard-is-scoped
status: done
created_at: 2026-12-08
completed_at: 2026-12-10
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:dispatch-git-guard-scoped
---

# Spec: A guarda de Git antigo do despacho olha só o que o despacho lê

## 1. Intent

### Goal

A guarda que impede um Git antigo de buscar objetos durante o despacho de uma revisão inspeciona só os repositórios que a operação lê, antes da primeira leitura de objeto, no relógio de setup compartilhado e com o executor limitado, e garante o no-fetch onde os objetos são lidos.

### Business value

A rodada 14 (N1, N2, N4, N10) mostrou que a guarda visita repositórios alheios ao escopo selado (e recusa o despacho por eles), roda probes sem limite de tempo nem de saída, e observa a configuração antes de outras leituras a reabrirem.

### Constraints

Nada muda para um Git que já respeita o no-fetch. O índice de um projeto sem submódulos não paga a guarda.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A guarda inspeciona só os repositórios do escopo selado e os que a operação lê, antes da primeira leitura de objeto deles.
- R2: Um marcador `.git` ausente é distinto de uma falha ao inspecioná-lo.
- R3: Cada probe roda no relógio de setup compartilhado, com o executor limitado (grupo de processos, captura de saída limitada), e a varredura de diretórios para no limite de entradas.
- R4: O no-fetch é imposto no comando que lê os objetos (ou o despacho exige um Git que o respeita), então uma mudança de configuração entre a guarda e a leitura não busca na origem.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-dispatch-git-guard-is-scoped.md
- modified: pose-mcp/internal/pose/git_snapshot_integrity.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- created: pose-mcp/internal/pose/dispatch_git_guard_scoped_test.go
- created: pose-mcp/internal/pose/dispatch_git_probe_round20_test.go

### Delivery targets
- capability:dispatch-git-guard-scoped module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] R1: o despacho não inspeciona repositório nenhum: exige um Git que respeite `GIT_NO_LAZY_FETCH` (D2), então nenhum repositório fora do escopo selado recusa um despacho.
- [x] R2: sem probe de marcador `.git` no despacho, não há falha de inspeção a confundir com ausência.
- [x] R3: sem probe, não há probe fora do relógio de setup; a verificação é a sonda de versão única por processo.
- [x] R4: toda leitura de objeto do despacho roda com `GIT_NO_LAZY_FETCH=1`, e o despacho exige um Git que o respeite: uma mudança de configuração entre o planejamento e a leitura não busca na origem.

## 5. Decisions
- D1: D1: Impor o no-fetch onde se lê, em vez de confiar numa observação anterior da configuração.
- D2: O despacho exige um Git que respeite `GIT_NO_LAZY_FETCH` (2.44.1, 2.45.1, 2.46 ou posterior), a opção que R4 prevê. Os probes de repositório deixam o despacho; continuam no índice e na coleta de artefatos, que não são deste escopo. Motivo: cada rodada de 5 a 14 achou um caminho novo entre a observação da configuração e a leitura; com o Git que respeita a variável, o próprio comando que lê se recusa a buscar. Custo aceito: um Git anterior a essas versões não despacha revisões e recebe a mensagem de atualização.

## 6. Validation

### Strategy
Com D2, o teste `TestADispatchNeedsAGitThatNeverFetches` cobre o despacho recusado no planejamento e na execução por um Git que buscaria, e o controle segue com um Git que não busca; os testes da guarda em si (`git_no_lazy_fetch_guard_test.go`) seguem cobrindo o índice.

### Requirement trace

Com D2, o despacho não inspeciona repositórios: R1 e R2 valem porque nenhum probe de repositório roda no despacho, e a guarda que fica no índice falha fechada.

- R1 [satisfied] test:TestADispatchNeedsAGitThatNeverFetches
- R2 [satisfied] test:TestNoLazyFetchGuardFollowsNestedGitlinksAndFailsClosed
- R3 [satisfied] test:TestTheGitProbeRunsOnTheCallersClock test:TestAWaitForTheGitProbeEndsWithTheCallersContext
- R4 [satisfied] test:TestADispatchNeedsAGitThatNeverFetches

## 7. Final Report

### Delivered scope
Ainda não implementada.

### Execution log
- 2026-12-10 (rodada 23): o close do lote recusou a spec aprovada por falta de `### Requirement trace`. A seção liga cada requisito aos testes da estratégia e do log; a edição é material, então a spec volta à revisão.
- 2026-12-09 (rodada 19): o selo recusou as mudanças em `pose-mcp/` sem alvo de entrega; a spec declara a capacidade `dispatch-git-guard-scoped`, composta pelo binário `pose`.
- 2026-12-08: spec aberta a partir dos follow-ups em espera da rodada 14 do lote.
- 2026-12-08: `RequireGitNeverFetches` substitui os cinco probes do despacho (`planReviewDispatch`, execução, setup, `checkDispatchOrigin`, `ReviewRunStillGoverns`); o teste reprova com a exigência desligada (mutação).
- 2026-12-09 (rodada 20): corrigido N1. O probe de versão roda no relógio de quem chama: o despacho passa o contexto de setup (`RequireGitNeverFetchesContext`), pelo executor de setup (grupo de processos, morto no cancelamento) e com captura limitada a 4 KiB. Só um probe que leu a versão fica guardado; um cortado pelo contexto responde false e é tentado de novo (`TestTheGitProbeRunsOnTheCallersClock`). A mutação reprova.
- 2026-12-09 (rodada 21): DispatchPreflightContext — o preflight de `RunReviewDispatchContext` passou a usar o contexto do chamador, não o de fundo. ProbeLockContext — a trava do probe virou um canal de uma vaga, e quem espera desiste quando o próprio contexto termina; os dez segundos contam desde a chamada (`TestAWaitForTheGitProbeEndsWithTheCallersContext`; a mutação trava até o timeout).

### Follow-ups

- [open] Start the shared two-minute setup clock before the cold execution version probe (batch round 22, N3SetupClock): waits because the probe is itself bounded by ten seconds and the parent context, so the setup can exceed its allowance by at most that, never hang (owner:@pose-maintainers crit:low review:2027-01-31)
