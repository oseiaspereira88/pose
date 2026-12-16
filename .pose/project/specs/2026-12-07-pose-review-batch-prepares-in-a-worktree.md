---
slug: pose-review-batch-prepares-in-a-worktree
status: done
created_at: 2026-12-07
completed_at: 2026-12-11
supersedes:
depends_on:
remediates:
priority: 1
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:review-batch-prepare
---

# Spec: O motor prepara o lote de revisão num worktree do próprio repositório

## 1. Intent

### Goal

`pose review batch prepare` monta um lote de revisão completo — validação única, índice, selagem dos escopos pendentes, grupos — num worktree do próprio repositório, registrado em `.pose/review-batches/<id>.json`, sem clone e sem passos deixados ao agente.

### Business value

ADR `engine-runs-the-review-batch`: o preparo vivia em scripts do agente líder; cada regra que eles aprenderam custou rodadas, e outro agente não as teria.

### Constraints

Nada do lote reescreve histórico publicado; o HEAD do lote e os bundles selados ficam sempre no histórico.

### Non-goals

Despachar revisões e fechar escopos (spec `pose-review-batch-runs-and-closes`).

## 2. Requirements

- R1: `pose review batch prepare` cria um worktree ao lado do repositório, num branch de lote a partir do HEAD, roda a validação uma vez (`--json-out` nos resultados canônicos), indexa e commita na ordem que os portões de fechamento pedem, com o trailer do lote; o worktree de origem não muda.
- R2: Sela todo escopo em andamento ainda a revisar; pula, dizendo por quê, o escopo já aprovado, o que carrega o trailer do próprio lote, ou o retido por um run interrompido que ainda retoma no HEAD do lote; um selo recusado fica no lote com a razão. Como a validação nova supera o bundle de todo run interrompido, o preparo recusa enquanto algum ainda retoma, e só sela esses escopos de novo com `--supersede-interrupted`; no `run`, um run que não retoma mais tem o escopo selado de novo no HEAD do lote, num grupo próprio.
- R3: Grava o lote (HEAD, worktree, bundles, grupos propostos e o estado de cada escopo) no diretório git comum do repositório, fora de todo worktree; `pose review batch status` o lê.
- R4: Um preparo com um lote anterior ainda aberto recusa, até `pose review batch finish`, que leva o branch do lote ao branch de origem sem reescrever nada e remove o worktree e o branch; um preparo que falha antes de selar não deixa nada.
- R5: Um selo sem a execução implementadora recusa o preparo antes de qualquer revisão.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-07-pose-review-batch-prepares-in-a-worktree.md
- created: .pose/adr/2026-12-07-engine-runs-the-review-batch.md
- created: pose-mcp/internal/cli/review_batch.go
- created: pose-mcp/internal/cli/review_batch_test.go
- modified: pose-mcp/internal/cli/review_closeout.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: docs-site/docs/cli.md
- created: pose-mcp/internal/pose/exclusive_lock.go
- modified: pose-mcp/internal/cli/review_batch_finish_round21_test.go
- modified: pose-mcp/internal/cli/review_batch_reset_test.go
- created: pose-mcp/internal/cli/review_batch_capture_test.go

### Delivery targets
- capability:review-batch-prepare module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_closeout.go

## 4. Tasks

- [x] Registro do lote e worktree (R1, R3)
- [x] Selagem com pulos explicados (R2, R5)
- [x] Lote aberto e finish (R4)

## 5. Decisions
- D1: Worktree em vez de clone (ADR, decisão 2).
- D2: O lote chama os passos existentes no próprio processo, dentro do worktree, em vez de reimplementá-los: as mesmas recusas e o mesmo registro valem para o lote e para quem roda os passos à mão.

## 6. Validation

### Strategy
Repositório temporário com duas specs em andamento: o preparo valida, indexa e sela no worktree com o trailer do lote, explica o selo recusado, não toca o worktree de origem; um segundo preparo recusa; o finish leva o branch sem reescrita e remove worktree e branch. Os pulos de aprovado e de run retomável são medidos no primeiro lote real do pose-dist.

### Requirement trace
- R1 [satisfied] test:TestTheEngineRunsAReviewBatch
- R2 [satisfied] test:TestTheEngineRunsAReviewBatch test:TestAPrepareKeepsAResumableRunUnlessToldOtherwise test:TestAPrepareClosesACurrentApprovalFirst
- R3 [satisfied] test:TestTheEngineRunsAReviewBatch
- R4 [satisfied] test:TestTheEngineRunsAReviewBatch test:TestAFinishStoppedAfterTheWorktreeCompletes
- R5 [satisfied] test:TestTheEngineRunsAReviewBatch

## 7. Final Report

### Delivered scope
`pose review batch prepare`, `status` e `finish`.

### Execution log
- 2026-12-08 (rodada 14 do lote, primeiro lote pelo motor, sob a regra de convergência da política): corrigidos F01, F03, F09, F10, F14; 6 achado(s) julgados pelo mérito ficam follow-ups (nenhum é alto do código desta spec nem regressão declarada das correções recentes).
- 2026-12-07: o registro foi para o diretório git comum e o worktree para o lado do repositório (nada do lote aparece no status da origem nem é lido como diretório oculto); um preparo que falha antes de selar remove o que criou.
- 2026-12-08: no primeiro lote real (rodada 14), as 13 retomadas da rodada 13 foram recusadas por bundle superado: a validação do lote supera todo bundle anterior. O preparo passou a recusar enquanto há run retomável, e o `run` sela de novo o escopo cujo run não retoma mais. O `finish` passou a recusar enquanto um escopo espera, porque remover o worktree apaga a sessão privada dos runs interrompidos (`--abandon` desiste deles), e os registros de um run parado são commitados no lote, que antes deixava o worktree sujo e o `finish` recusado.
- 2026-12-08 — follow-up F06 da rodada 14, rejulgado por mérito, corrigido: o finish é retomável depois de uma parada entre a remoção do worktree e o registro do lote.
- 2026-12-08 — follow-ups F02 e F04 da rodada 14, rejulgados por mérito, corrigidos: a limpeza do prepare cobre a criação do worktree, e uma aprovação vigente é fechada antes da validação do lote, que a substituiria.
- 2026-12-08 — achado ao preparar a rodada 15: uma validação reprovada dizia só a contagem de passos; a recusa agora nomeia os passos que falharam.
- 2026-12-08 — o prepare da rodada 15 recusou o selo por um artefato não declarado; pose-mcp/internal/pose/exclusive_lock.go passa a constar em Artifacts.
- 2026-12-09 (rodada 20): corrigidos BP201 e BP203. O prepare grava o lote como `preparing` até o inventário de escopos e grupos ficar completo; run, finish e um novo prepare recusam um lote nesse estado, e só `finish --abandon` o remove (`TestAStoppedPrepareIsNotRun`). Cada passo do lote parte de um worktree limpo (`requireCleanStep`) e commita só as saídas que declara (`commitStepUnder`: resultados e índices na validação, bundles nos selos), recusando qualquer outro caminho, mesmo dentro da instância (`TestABatchStepCommitsOnlyItsOutputs`). Mutações das duas guardas reprovam os testes.
- 2026-12-10 (rodada 23): N501 — o registro do lote em preparo passou a ser salvo antes de criar o worktree. Um preparo interrompido entre os dois passos é reconhecido pelo próximo prepare, e `finish --abandon` remove o que ficou, branch incluído (`TestAPreparationStoppedBeforeItsWorktreeIsAbandoned`). N502 — a recuperação com o worktree ausente agora exige o branch de origem e o head preparado: no branch do lote, quando ele existe, ou na origem, quando ele sumiu. Sem isso, só `--abandon` encerra o lote (`TestAGoneBatchIsNotFinishedOverAnOriginWithoutItsHead`). As mutações dos dois reprovam.
- 2026-12-10 (rodada 24, N601): o rollback de um prepare que falhou (`rollbackPreparation`) só apaga o registro preparing quando o worktree e o branch já não existem. Uma limpeza que falhou mantém o registro e diz o que ficou: o próximo prepare recusa e `finish --abandon` limpa. Antes o registro saía de qualquer jeito, e o estado Git órfão passava despercebido. O mutante que apaga sempre reprova o teste.
- 2026-12-10 (follow-up N604 da rodada 24): `batchStep` e `batchGit` passam a capturar a saída em `batchCapture`, que guarda até 16 MiB por stream e registra o excesso sem falhar a escrita do produtor. Um passo cuja saída foi cortada sai com código diferente de zero e com a nota do corte. Um comando Git cortado vira erro, de modo que uma resposta JSON truncada nunca é lida como inteira. Coberto em review_batch_capture_test.go.
- 2026-12-11 (lacuna vista na rodada 26): uma preparação parada por um selo recusado deixava um bundle sem commit no worktree, e o `finish --abandon` a recusava pelo worktree sujo. Abandonar uma preparação passa a remover o worktree com `--force` e apagar o branch, porque uma preparação incompleta não guarda nada que valha manter. Coberto em review_batch_test.go, com mutação.

### Follow-ups
- [done] R4: Cleanup is installed after worktree creation and the first save, so either can fail after creating Git state with no cleanup (batch review round 14, F02). Feito em 2026-12-08: a limpeza é instalada antes de criar o worktree. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R2: Approval is checked after validation and index refresh can supersede it (batch review round 14, F04). Feito em 2026-12-08: uma aprovação vigente é fechada no worktree antes da validação do lote (TestAPrepareClosesACurrentApprovalFirst, que reprova sem a correção). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2: The run inventory drops read errors and coverage losses, while resumableRun checks only the recorded interruption flag and continuation links (batch review round 14, F05). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] R4: If worktree removal succeeds and branch deletion or the final record write fails, finish leaves an open batch whose next finish aborts when it tries to inspect the removed worktree (batch review round 14, F06). Feito em 2026-12-08: um finish que parou depois de remover o worktree é completado pelo próximo, que apaga o branch já integrado e registra o lote (TestAFinishStoppedAfterTheWorktreeCompletes, que reprova sem a correção). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R5: Implementer execution is inferred from warning text after the seal has been written (batch review round 14, F07). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1/R2: An instance without a declared or explicitly bound project ID derives it from the directory name (batch review round 14, F08). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Report failed cleanup and keep recoverable state until a seal exists (batch round 20, BP202): waits because a failed prepare leaves a worktree the next prepare refuses with guidance (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Fail closed when the eligibility of a prior approval is unknown (batch round 20, BP204): waits because validation superseding a retained approval only costs a re-review (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Distinguish unreadable run history from a superseded run in prepare (batch round 20, BP205): waits for the same reason as BP204 (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Check the original branch and the prepared head before marking a missing worktree finished (batch round 20, BP206): waits because finish of a missing worktree only happens after an operator removed it (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Validate the typed execution identity before publishing the batch (batch round 20, BP207): waits because the identity refusal is reported by the seal step before any review runs (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Bind the origin project identity in the worktree for undeclared projects (batch round 20, BP208): waits because every batch instance declares its project id (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Verify the stored worktree shares the origin common Git directory and pin the integrated tip at merge (batch round 20, BP213): waits because prepare registers the worktree itself and finish checks branch and ancestry (owner:@pose-maintainers crit:medium review:2027-01-31)
