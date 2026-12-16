---
slug: pose-review-batch-groups-fit-the-workers
status: done
created_at: 2026-12-11
completed_at: 2026-12-14
supersedes:
depends_on: pose-review-batch-parallelism-follows-its-groups
remediates:
priority: 3
components: pose-mcp
task_type: feature
delivers: capability:review-batch-group-max-members
---

# Spec: Os grupos do lote cabem nos revisores disponíveis

## 1. Intent

### Goal

O tamanho máximo de um grupo de revisão passa a ser a setting `review.batch_group_max_members`, e não uma constante. Quando o paralelismo disponível é maior que o número de grupos, a divisão parte os grupos maiores, para que nenhum revisor fique ocioso enquanto um grupo longo segue sozinho.

### Business value

Os membros de um grupo são revisados um depois do outro, na mesma sessão, então o grupo maior dita a duração da rodada. Na rodada 26, os 8 grupos tinham 1, 2, 2, 3, 3, 5, 5 e 6 specs: o grupo de 6 leva umas seis revisões seguidas enquanto o de 1 termina logo. O limite de 6 é a constante `ReviewGroupMaxMembers` e não se ajusta. O usuário pediu os dois itens em 2026-12-11.

### Constraints

O agrupamento existe para que specs relacionadas dividam o contexto de uma sessão. Partir um grupo custa a releitura desse contexto, então só se parte quando há revisor ocioso para receber a parte. O padrão continua 6, e sem paralelismo nada muda. As duas formas de agrupar (`auto` e `accumulate`) respeitam o mesmo máximo.

### Non-goals

Mudar o critério de correlação que junta as specs. Paralelizar os membros dentro de um grupo.

## 2. Requirements

- R1: `review.batch_group_max_members` (inteiro, mínimo 1, padrão 6) limita o tamanho dos grupos em `pose review groups` e nas duas formas de `review.batch_grouping`; `ReviewGroupMaxMembers` deixa de ser o limite.
- R2: Quando o paralelismo resolvido do run é maior que o número de grupos, a preparação parte o maior grupo em duas partes até que o número de grupos alcance o paralelismo ou nenhum grupo tenha mais de um membro; os membros de cada parte mantêm a ordem e as ligações que os juntaram.
- R3: A divisão final, com o motivo de cada parte (`split to fit N workers`), aparece no registro do lote e em `pose review batch status`.

## 3. Technical Plan

Setting no registro e leitura em `ProposeReviewGroups` e no agrupamento por acumulação. A divisão do R2 roda na preparação, depois do agrupamento, com o paralelismo resolvido por `batchParallelism`; com o valor `groups` ela não se aplica, porque o paralelismo já segue os grupos. Antes de implementar o R2, medir na rodada 26 o tempo de cada grupo para confirmar quanto um grupo grande atrasa.

### Artifacts
- created: .pose/specs/2026-12-11-pose-review-batch-groups-fit-the-workers.md
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/pose/review_groups.go
- modified: pose-mcp/internal/cli/review_groups.go
- modified: pose-mcp/internal/pose/review_batch_head_test.go
- created: pose-mcp/internal/pose/review_group_max_members_test.go
- modified: pose-mcp/internal/cli/review_batch.go
- created: pose-mcp/internal/cli/review_batch_groups_fit_test.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: docs-site/docs/cli.md
- created: pose-mcp/internal/cli/review_batch_refit_round30_test.go
- created: pose-mcp/internal/cli/review_batch_parallel_round31_test.go
- modified: pose-mcp/internal/cli/review_batch_prepare_followups_test.go
- created: pose-mcp/internal/cli/review_batch_families_round32_test.go
- created: pose-mcp/internal/cli/review_batch_families_round33_test.go

### Delivery targets
- capability:review-batch-group-max-members module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_groups.go

## 4. Tasks

- [x] Medir o tempo por grupo da rodada 26
- [x] Setting do tamanho máximo (R1)
- [x] Divisão dos grupos maiores pelo paralelismo (R2)
- [x] Registro e status da divisão (R3)

## 5. Decisions
- D1: A parte vai para o maior grupo primeiro, porque é ele que determina a duração da rodada.
- D2: Com `review.batch_parallel_groups=groups` não há divisão: o paralelismo acompanha os grupos e não existe revisor ocioso a ocupar.
- D3: A divisão escolhe partes ligadas pelas arestas que formaram o grupo (`edges` na proposta de `pose review groups --json`, campo aditivo); quando as ligações não permitem duas partes ligadas, ou o grupo não registra nenhuma, ela corta no meio da ordem dos membros.
- D4: O `run` reajusta aos workers que resolve os grupos dos quais nenhum membro começou: partes de um mesmo grupo, todas frescas, voltam a ser o grupo original e são divididas de novo; um grupo iniciado mantém nome e membros.

## 6. Validation

### Strategy
Fixture com grupos de 6, 5 e 1 membros e 8 revisores: a preparação produz grupos menores, em ordem, e o maior não passa do necessário. Com um revisor, a divisão é a de hoje. Mutações que ignoram a setting ou desligam a divisão reprovam os testes.

### Requirement trace
- R1 [satisfied] test:TestTheGroupSizeFollowsTheSetting
- R2 [satisfied] test:TestGroupsAreSplitToFitTheWorkers test:TestBatchGroupsFitTheResolvedParallelism
- R3 [satisfied] test:TestGroupsAreSplitToFitTheWorkers test:TestBatchGroupsFitTheResolvedParallelism

## 7. Final Report

### Delivered scope
2026-12-11: `review.batch_group_max_members` limita os grupos (R1); a preparação do lote parte o maior grupo em dois, em ordem, até os grupos alcançarem o paralelismo resolvido ou nenhum ter mais de um membro, e não parte nada com `groups` (R2, D1, D2); cada parte registra `split to fit N workers` no lote e aparece em `pose review batch status` como `review_batch.group.<nome>` (R3).

### Execution log
- 2026-12-11: R2 e R3 entregues: `preparedBatchGroups` reúne o agrupamento da preparação e chama `fitBatchGroups` com `batchParallelismOf`; `splitGroupsToFit` parte o maior grupo (metade para cima na primeira parte) e nomeia as partes `<grupo>-a`/`-b` (encurtadas por hash quando o nome passaria de 64). A ligação que juntou os membros fica na ordem de cada parte; o lote não guarda as ligações, então a divisão é pela ordem. Mutações da escolha do maior grupo, do ajuste na preparação e da exibição reprovam os testes.
- 2026-12-11: R1 entregue: `review.batch_group_max_members` (padrão 6) limita `pose review groups` (ProposeReviewGroupsOf) e a acumulação; TestTheGroupSizeFollowsTheSetting, duas mutações mortas. O usuário adotou 3 na instância pose-dist, por preferir esperar uns 30 minutos pela revisão do lote inteiro (em torno de 8 minutos por spec).
- 2026-12-11: medição da rodada 26 (8 grupos, 8 revisores, 27 specs): cerca de 8 minutos por spec em todos os grupos (7 a 9). O grupo de 6 levou 47 minutos, os de 5 levaram 39 e 35, e o de 1 levou 9. O run inteiro levou 1h14, ou seja, uns 27 minutos além do grupo mais longo, gastos em preparar os grupos e liquidar os resultados. Com as 27 specs repartidas em 8 grupos de até 4, o grupo mais longo cairia para uns 31 minutos; a duração cresce de forma linear com o tamanho do grupo, o que confirma o R2.
- 2026-12-11: spec aberta a pedido do usuário, ao ver que o tamanho do grupo limita o paralelismo das revisões.
- 2026-12-11: prepare splits the largest group until the groups fit the workers, and names why.
- 2026-12-12: Round 28 F2: pose review groups records each group's links as edges; the batch carries them and splits so both parts stay linked, else at the middle of the order. F1: run joins back the parts no member started and splits them again for the workers it resolves (--parallel, a changed setting); a started group keeps its identity. D3 and D4 record the rules.
- 2026-12-12: Round 28 F3: review groups reports a member cap the resolver rejects, or unreadable settings, and uses the default only with that report. F4: the English and Portuguese manuals, their distributed copies and the CLI reference document review.batch_group_max_members, the prepare-time split and its status reason.
- 2026-12-12: Round 30 G31: before the refit, a group an earlier run was dispatching or whose members have a run in the ledger since the batch opened keeps its identity, so a crash between dispatch and settlement does not hide that run from recovery; a ledger that cannot be read refits nothing. G32: the ceiling that follows the groups counts the groups still to do, so a resumed run does not split a fresh group into a worker a done group held (no dedicated test: the groups-mode ceiling is reached only through a full run). G33: a split names the workers the run has, not the room left beside groups under way. Test TestARefitKeepsStartedGroupsAndNamesTheWorkers; a mutation fails G31 and G33.
- 2026-12-12: Round 31 Fit41: batchRunParallelism validates --parallel against the batch's group count and, when the ceiling follows the groups, limits the dispatch to the groups still to do. Test TestARepeatedParallelIsCheckedAgainstTheBatchsGroups (mutation: FAIL).
- 2026-12-12: Round 31 Fit43: runReviewBatch returns the first ledger read error instead of skipping the refit, so a later successful read cannot dispatch the prepare's split unfitted. Test TestAnUnreadLedgerStopsTheRunBeforeTheRefit (mutation: FAIL).
- 2026-12-12: Round 31 Fit42: freshRefitPlan, shared by refitFreshGroups and batchRunParallelism, joins all-fresh split families back before the workers are counted, and the run reads the ledger and the started groups before the parallelism, so a quartet a numeric ceiling of 4 split is one group again when the ceiling follows the groups. Test TestAFreshSplitFamilyRejoinsWhenTheCeilingFollowsTheGroups (mutation: FAIL).
- 2026-12-12: Round 31 Fit42: the first test was satisfied by the undone bound alone (mutation of the group count survived); it now also refuses --parallel 2 against the parts of one fresh family (mutation: FAIL).
- 2026-12-13: Round 31 Fit44 (follow-up triaged fix): with --json, pose review groups reports its problems on stdout beside the proposal it still made; prepare now uses that proposal and names the problems, instead of empty parentheses and every scope alone. TestAnUnreadableGroupsProposalIsExplained extended (mutations: FAIL).
- 2026-12-13: Round 32 Fit53 (follow-up triaged fix): a failure that stops the groups proposal is carried in the document's error field; prepare now names it, and an exit with no reason says so instead of printing empty parentheses. TestAnUnreadableGroupsProposalIsExplained extended (mutations: FAIL).
- 2026-12-13: Round 32 blockers Fit51 and Fit52: the batch record holds each split family's original members and links once, in split_families, and the parts only name it, so a complete graph of 80 members split into 80 parts records and reads back (Fit52, TestASplitFamilyIsRecordedOnce); a group whose members a failed preflight left not started, with no run and no limit they wait for, is fitted again with the sealed ones, while the ledger and running guards still keep a group any run reached (Fit51, TestANeverStartedGroupIsFittedAgain). Mutations: FAIL.
- 2026-12-13: Round 33 follow-up Fit63 (low, fixed on merit: a crash): fresh split parts join back only when their family's original members are recorded and each is a scope of the batch; a missing family no longer rejoins as an empty group and an unknown member no longer reaches a nil scope. The parts are fitted again as they are. TestAnUnknownFamilyIsNotJoinedBack; both mutations fail.
