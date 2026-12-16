---
slug: pose-review-batch-asks-a-disposition-per-follow-up
status: done
created_at: 2026-12-08
completed_at: 2026-12-14
supersedes:
depends_on: pose-review-batch-runs-and-closes
remediates: spec:pose-follow-ups-judged-on-merit@defect-fix
priority: 1
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:review-batch-follow-up-disposition
---

# Spec: O lote de revisão pede uma decisão por follow-up antes de seguir

## 1. Intent

### Goal

Para cada follow-up de uma conclusão, o `pose review batch` pede uma decisão explícita do implementador e a grava no registro do lote: **corrigir agora** ou **esperar, com o motivo**. A regra de convergência decide o que bloqueia a aprovação. Quem decide o que se corrige é o implementador, pelo mérito, seja qual for a severidade e cite o achado um requisito ou não.

### Business value

A regra foi decidida em 2026-12-06 (spec `pose-follow-ups-judged-on-merit`), mas no lote do motor ela virou uma linha informativa. O próximo passo diz "fix what was requested", e uma spec aprovada fecha na hora. Na rodada 14 do pose-dist todos os achados médios e baixos foram para o backlog sem ser julgados, embora vários fossem corretos, pequenos e dentro do escopo (observação do mantenedor, 2026-12-08).

### Constraints

O que bloqueia a aprovação não muda. Nenhum follow-up é corrigido sem decisão do implementador, e o motor não julga o mérito. Uma aprovação continua fechando sem nova validação do lote: o close só espera as decisões.

### Non-goals

Classificar o mérito automaticamente. Mudar o formato da conclusão registrada.

## 2. Requirements

- R1: `pose review batch status` e `run` listam, por scope, os follow-ups ainda sem decisão. Enquanto houver algum, o próximo passo é `pose review batch triage`, e não "fix what was requested".
- R2: `pose review batch triage <slug> <follow-up> fix|wait --reason <texto>` grava a decisão no registro do lote e num registro de revisão (`review-triage/<slug>/<run>.json` do diretório da instância), commitado sob o trailer do lote. A spec não é editada: uma edição dela depois da aprovação é material e derrubaria a aprovação. Sem `--reason`, a decisão é recusada.
- R3: Um scope aprovado com follow-ups sem decisão não é fechado: fica aprovado, com o motivo e o comando da triagem. Quando todos estão em `wait`, o close segue na hora. Quando algum está em `fix`, o scope passa a pedir mudanças, e a correção é revista na rodada seguinte.
- R4: Quando todos os grupos foram revistos e todo follow-up tem decisão, o próximo passo lista, por scope com mudanças pedidas, os bloqueios e os follow-ups em `fix` como uma única lista de correção, e pede que os follow-ups em `wait` desses scopes sejam escritos em `### Follow-ups` com o motivo durante a correção, já que essas specs serão editadas de qualquer forma.
- R5: `pose review batch finish` recusa enquanto houver follow-up sem decisão, salvo com `--abandon`.
- R6: A skill `pose-delegate` e o workflow de revisão, em inglês e pt-BR, descrevem a triagem como passo do lote.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-review-batch-asks-a-disposition-per-follow-up.md
- created: pose-mcp/internal/cli/review_batch_triage.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_batch_test.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/review_conclude.go
- created: pose-mcp/internal/cli/review_batch_triage_write_test.go
- created: pose-mcp/internal/cli/review_batch_triage_carry_test.go
- modified: pose-mcp/internal/cli/close_commit.go
- modified: pose-mcp/internal/pose/instance_layout.go
- modified: pose-mcp/internal/pose/review_subject_classes.go
- modified: .agents/skills/pose-delegate/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-delegate/SKILL.md
- modified: .pose/workflows/review.md
- modified: locales/pt-BR/.pose/workflows/review.md
- modified: pose-mcp/internal/scaffold/dist/.pose/workflows/review.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/review.md
- created: pose-mcp/internal/cli/review_batch_triage_round20_test.go
- created: pose-mcp/internal/cli/review_batch_finish_round22_test.go
- created: pose-mcp/internal/cli/review_batch_waits_test.go
- created: pose-mcp/internal/cli/review_batch_wait_reason_test.go
- modified: docs-site/docs/cli.md
- created: pose-mcp/internal/cli/review_batch_triage_read_test.go
- created: pose-mcp/internal/cli/review_batch_triage_round36_test.go

### Delivery targets
- capability:review-batch-follow-up-disposition module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_closeout.go

## 4. Tasks

- [x] Decisões no registro e verbo `triage` (R1, R2)
- [x] Close de aprovados espera a triagem (R3)
- [x] Lista de correção (R4)
- [x] `finish` (R5)
- [x] Skill e workflow (R6)

## 5. Decisions
- D1: Segue a ADR `engine-runs-the-review-batch` e a decisão do mantenedor registrada em `pose-follow-ups-judged-on-merit`.
- D2: Fechar a aprovação na hora continua sendo a regra, mas passa a ser "assim que a triagem termina". Um follow-up em `fix` muda o change set, e isso exige uma confirmação, que custa menos que uma spec nova só para ele.

## 6. Validation

### Strategy
Lote de fixture com um scope aprovado com dois follow-ups baixos (o fixture aceita risco baixo). Em dois casos: o run não fecha o aprovado e pede a triagem; o `finish` recusa; uma decisão sem motivo é recusada; a primeira decisão é commitada sob o trailer do lote sem tocar em spec; depois da segunda, `wait` fecha o scope e `fix` o devolve com a lista de correção; o `finish` passa.

### Requirement trace
- R1 [satisfied] test:TestABatchAsksADecisionPerFollowUp test:TestABatchListsTheFollowUps
- R2 [satisfied] test:TestABatchAsksADecisionPerFollowUp test:TestAPartialTriageSurvivesAnAbandonedBatch test:TestATriageRecordOverTheReadBoundIsNotWritten
- R3 [satisfied] test:TestABatchAsksADecisionPerFollowUp test:TestAPartialTriageSurvivesAnAbandonedBatch
- R4 [satisfied] test:TestABatchAsksADecisionPerFollowUp
- R5 [satisfied] test:TestABatchAsksADecisionPerFollowUp
- R6 [satisfied] test:TestLocaleCoverage

## 7. Final Report

### Delivered scope

2026-12-11 (rodada 27, N903): o caso legado (só FollowUps, sem Triage) era testado só em undecided() sobre um escopo construído. TestFinishHoldsTheTriageGate ganha esse caso pelos comandos públicos: finish recusa e --abandon desiste. A mutação do ramo legado de undecided() reprova.

2026-12-11 (rodada 27, N902): os quatro leitores do registro de triagem usavam os.ReadFile sem limite e seguindo links. Agora readTriageRecord lê um arquivo regular, sem seguir o link final, até 4 MiB; um registro ilegível ou grande demais conta como nenhuma decisão, a leitura conservadora em que todo follow-up continua indeciso. TestATriageRecordIsReadAsABoundedRegularFile; a mutação reprova.

2026-12-11 (rodada 27, N901): uma aprovação vigente com follow-ups que nenhum batch decidiu (por exemplo depois de finish --abandon) virava skipped com só uma contagem; status e run não listavam os achados nem aceitavam triagem, e a sugestão de editar a spec e fechar direto arriscava invalidar a aprovação. O prepare passa a trazê-la para o batch como aprovada, com o run aprovador e os follow-ups não decididos como triagem; status os lista, triage os decide, e run fecha a aprovação quando cada um tem decisão. TestAPrepareDoesNotCloseAnApprovalWithUndecidedFollowUps cobre o caminho abandon -> prepare -> status -> triage -> run; desligar o transporte reprova.

2026-12-11 (rodada 26): a triagem da rodada 26 adiou todos os follow-ups das specs aprovadas com uma frase só, sobre a regra de convergência, e o motor aceitou; o usuário notou. Agora o triage recusa um wait cujo motivo é o mesmo de outro follow-up do lote (gravado ou na mesma chamada, comparando sem caixa nem espaços) ou que só repete por que ele não bloqueia (convergence rule, does not break a requirement, nor a contract, it is low). Workflow de review (en, pt-BR e dist) e docs/cli dizem isso. TestAWaitReasonJudgesItsFollowUp, duas mutações mortas.

2026-12-11 (rodada 26, N801): só as esperas do registro de triagem eram lidas; um fix virava 'sem decisão' no lote seguinte, que mandava registrar o follow-up e fechar. Agora o prepare lê os fixes do registro do run que aprovou: não fecha a aprovação e diz para commitar a correção, que o próximo lote revisa. TestAFixDecisionOutlivesItsBatch (finish seguido de prepare), mutação morta.

2026-12-10 (follow-up N604 da rodada 24): `review batch status` passa a escapar o texto, a disposição e a razão de cada decisão de triagem com `escapeFindingText`, de modo que uma razão com controles ou quebra de linha não forja linhas nem mexe no terminal. Coberto em review_batch_test.go.

2026-12-10 (rodada 24): N601 e N602. A leitura das decisões de uma aprovação anterior aplica a mesma regra da adoção: um wait com motivo em branco não é decisão (`recordedWaits`). O next_action de um batch com close a refazer e triagem pendente em outro escopo diz as duas coisas. Os dois mutantes reprovam os testes.

2026-12-10 (rodada 23, N501, segunda parte): o prepare passou a ler o registro de triagem commitado do run aprovador. Um follow-up decidido como `wait` conta como decidido. Um `fix` devolve a aprovação, então não conta. Assim, uma aprovação triada num lote anterior, cujo close parou, fecha no próximo prepare, e só a que tem follow-up sem decisão é pulada. `TestAPrepareClosesAnApprovalAnEarlierBatchTriaged` cobre o caso, e a mutação reprova.

2026-12-10 (rodada 23): N501 — o prepare passou a fechar antes da validação só as aprovações correntes sem follow-ups. Uma aprovação com follow-ups registrados (accepted-risk, within-limit ou open) é pulada, com o motivo e o caminho: registrar cada um em ### Follow-ups e fechar com `pose close`. Assim nenhuma aprovação fecha sem a disposição do implementador (R3). `TestAPrepareDoesNotCloseAnApprovalWithUndecidedFollowUps` cobre o caso, e a mutação reprova.

2026-12-10 (rodada 23): N502 — o `next_action` da triagem e do batch passou a listar os membros com `follow_ups_unknown`, junto com a recuperação (reparar a conclusão e revisar de novo, ou `finish --abandon`). Antes, ele dizia que todo follow-up tinha decisão. `TestUnknownFollowUpsAreTheNextAction` cobre o caso, e a mutação reprova. N501 (prepare aceita aprovações delegadas fora do lote) continua em julgamento.

2026-12-10 (rodada 22): L409 — sem o worktree, o finish recusa follow-ups sem decisão, a menos que receba --abandon. L410 — um membro cujos follow-ups não puderam ser lidos fica marcado (`follow_ups_unknown`) e conta como decisão pendente no finish (`TestFinishHoldsTheTriageGate`; as duas mutações reprovam). L401–L405 repetem BT201–BT206 da rodada 20 e continuam como follow-ups.

2026-12-09 (rodada 21): N303 — a triagem commitada só é adotada com o schema da triagem, o id do lote e exatamente os follow-ups (id e texto) que a cópia lista (`TestOnlyAValidCommittedTriageIsAdopted` com seis casos novos). N305 — uma conclusão sem bundle ou run, ou um run cujo rascunho não se lê, dá erro de follow-ups não lidos, não lista vazia (`TestAConclusionWithoutARunHasUnreadFollowUps`); as mutações reprovam. N301, N302, N304 e N306 repetem BT201, BT202, BT206 e BT205 da rodada 20 e continuam como follow-ups.
Rascunho: nada entregue ainda.

Rodada 20 (2026-12-09): corrigidos BT203 e BT204. Um registro de triagem commitado só decide follow-ups quando é do escopo e do run do membro, com decisão `fix` ou `wait` e motivo (`TestOnlyAValidCommittedTriageIsAdopted`). Follow-ups que não puderam ser lidos aparecem como `follow_ups_unread` na conclusão, e o lote marca o membro como falho em vez de assentá-lo sem nada a decidir (`TestUnreadFollowUpsAreSaid`). As mutações do filtro de identidade, do vocabulário, do run ausente e do campo do documento reprovam. A mutação do ramo de erro de leitura dos runs sobrevive, porque o teste não provoca essa falha.

### Follow-ups

- [open] Reconstruct legacy batches whose follow-ups predate triage when batch run is suggested, instead of only holding them (batch round 20, BT201): waits because no open batch predates triage; the hold already refuses to settle them (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Reconcile from committed history before status, run and finish rather than the worktree copy (batch round 20, BT202): waits because one batch worktree is the only writer and finish commits every record before merging (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Publish triage records through instance-owned directory handles (batch round 20, BT205): waits because the batch worktree is engine-created and its instance directories are not links (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Load the outstanding follow-up decisions of approvals prepare closes before closing them (batch round 20, BT206): waits because prepare closes only approvals whose triage was recorded in an earlier batch (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Validate that triage records are published in the instance directory of the batch worktree, refusing ambiguous linked parents (batch round 22, L403): waits with BT205; the worktree is engine-created and owned by the batch (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Validate adopted triage against the verified conclusion, severity included, not the cached inventory (batch round 22, L404): waits because adoption already checks schema, batch and the exact id and text inventory, and the severity does not change which decisions are owed (owner:@pose-maintainers crit:low review:2027-01-31)

### Execution log
- 2026-12-11: Round 28 Triage10MixedFix: prepare carries the undecided siblings beside the follow-ups chosen to fix; the approval does not close before the fix.
- 2026-12-12: Round 28 Triage10Carry: the next prepare carries the approval's whole inventory, earlier waits with their reason and time, so the rewritten record keeps them. Triage10ReadLimit: a record over the 4 MiB read bound is refused before it is published.
- 2026-12-12: Round 28 Triage10Carry: the next prepare carries the approval's whole inventory, earlier waits with their reason and time, so the rewritten record keeps them. Triage10ReadLimit: a record over the 4 MiB read bound is refused before it is published.
- 2026-12-12: Round 28 Triage10Reason: a wait that restates the classification is refused only when it names no dependency, rollout or cost. Triage10Context: a carried approval's follow-ups take the run draft's summary and location. Triage10Docs: the CLI reference says approvals with undecided follow-ups come in for triage, close after it, and that triage takes scopes with changes requested.
- 2026-12-12: Round 29 Skip11.
- 2026-12-12: Round 30 Carry12: a fix decided in an abandoned batch keeps its reason and time when the next batch carries the approval and rewrites the record. Result12: a triage refused at the record bound, or failing to write or commit, undoes the decisions of every scope whose record was not committed, so the result shows the durable state. Wait12: a policy name is no spec slug and a scheduled external event is a cause. Docs12: cli.md describes what prepare does with decided approvals. Tests TestACarriedFixKeepsItsReasonAndTime, TestARefusedTriageReportsTheDurableState, TestAWaitReasonNamesARealCause; mutations of the carry and the undo fail them.
- 2026-12-13: Batch round 34 follow-ups: Wait16 (the wait reason is normalized before it is matched, so doubled spacing does not hide a restatement), Docs16 (the CLI reference and the bilingual help say an approval closes when its follow-ups are all waits, and a fix sends it back for review).
- 2026-12-13: Batch round 35 follow-up Json17: a missing or non-UTF-8 --reason with --json writes the error document, as a refused file does.
- 2026-12-13: Batch round 36 follow-up Json18 (fixed on merit): --json is read before the arguments are parsed, so a missing --reason value, or any other usage refusal, writes the JSON error document under --json instead of text usage alone.
