---
slug: pose-operator-scripts-become-verbs
status: done
created_at: 2026-12-11
completed_at: 2026-12-14
supersedes:
depends_on: pose-engine-diagnoses-operating-pitfalls
remediates:
priority: 3
components: pose-mcp
task_type: feature
delivers: capability:review-batch-triage-file
---

# Spec: Os scripts recorrentes de operação viram verbos do motor

## 1. Intent

### Goal

Os três scripts que a operação diária repete viram verbos do POSE: publicar com todos os gates, commitar sob uma spec registrando no execution log, e triar um lote a partir de um arquivo.

### Business value

Os scripts carregam conhecimento que não está no motor: a ordem build, validação, index, check e push; o trailer contíguo e o registro no execution log; a triagem em massa sem reler o lote a cada chamada (triar 27 follow-ups levou mais de 10 minutos em 2026-12-11). Outro agente não tem esses scripts.

### Constraints

Cada verbo mostra o plano antes de agir e não esconde passos com efeito externo: o push continua pedindo o mesmo consentimento. Os verbos reusam os comandos existentes, sem nova regra de gate.

### Non-goals

Orquestrar o lote inteiro num verbo só. CI remoto.

## 2. Requirements

- R1: `pose publish [--spec <slug>]` roda, em ordem, build, `pose validate --strict`, `pose lint-spec` da spec, o commit do index, `pose check --strict` e o push, e para no primeiro passo que falha, dizendo qual.
- R2: `pose commit --spec <slug> -m <mensagem> [--log <texto>] <caminhos>` commita os caminhos com o bloco de trailers contíguo, recusa o trailer de uma spec já fechada, e acrescenta o texto ao execution log da spec no mesmo commit.
- R3: `pose review batch triage --from <arquivo>` aplica as disposições de um arquivo (slug, follow-up, disposição, motivo, separados por tab) numa única leitura do lote, validando todas antes de gravar qualquer uma, com um commit por spec, e só depois fecha as aprovações que elas liberam.
- R4: O lote não roda `pose close` numa spec aprovada cujas dependências não estão concluídas: diz por quais ela espera, e um run posterior a fecha quando estiverem; essa aprovação não impede o finish do lote.
- R5: Medir se um close depende do índice regenerado pelo close anterior; se não depender, regenerar o índice uma vez depois de uma série de closes.
- R6: `pose fixes start [--name <lane>]` abre (ou retoma) uma faixa de correção: um worktree num branch próprio, atualizado com o `origin/main` antes de qualquer edição, fora do checkout de quem está revisando ou fechando um lote.
- R7: `pose fixes commit` é o `pose commit` da R2 dentro da faixa: os caminhos são relativos ao módulo ou ao repositório, e uma spec fechada recebe o commit sem trailer.
- R8: `pose fixes publish` junta o `origin/main` na faixa, avança o checkout de publicação por fast-forward só quando nenhum lote está rodando nele (diz qual está, e não avança), reconstrói o binário e roda a sequência da R1 a partir dele.

## 3. Technical Plan

Verbos finos sobre os comandos existentes. O R3 lê o registro do lote uma vez e grava as disposições numa só escrita.

### Artifacts
- created: .pose/specs/2026-12-11-pose-operator-scripts-become-verbs.md
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_batch_triage.go
- created: pose-mcp/internal/cli/review_batch_triage_file_test.go
- created: pose-mcp/internal/cli/review_batch_close_waits_test.go
- modified: docs-site/docs/cli.md
- created: pose-mcp/internal/cli/commit.go
- created: pose-mcp/internal/cli/commit_test.go
- created: pose-mcp/internal/cli/publish.go
- created: pose-mcp/internal/cli/publish_test.go
- created: pose-mcp/internal/cli/fixes.go
- created: pose-mcp/internal/cli/fixes_test.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/pose/engine_reads_raw_history_test.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: pose-mcp/internal/cli/help_catalog.go
- created: pose-mcp/internal/cli/commit_round28_test.go
- created: pose-mcp/internal/cli/publish_round28_test.go
- created: pose-mcp/internal/cli/fixes_round28_test.go
- modified: pose-mcp/internal/cli/review_batch_triage_carry_test.go
- created: pose-mcp/internal/cli/publish_remote_round30_test.go
- created: pose-mcp/internal/cli/review_batch_triage_file_round30_test.go
- created: pose-mcp/internal/cli/commit_claims_round30_test.go
- created: pose-mcp/internal/cli/commit_claims_round31_test.go
- created: pose-mcp/internal/cli/commit_round31_test.go
- modified: pose-mcp/internal/pose/spec.go
- created: pose-mcp/internal/cli/fixes_round32_test.go
- created: pose-mcp/internal/cli/review_batch_triage_round32_test.go
- created: pose-mcp/internal/cli/publish_isolated_round32_test.go
- created: pose-mcp/internal/cli/commit_index_round32_test.go
- created: pose-mcp/internal/cli/commit_hook_output_round33_test.go
- created: pose-mcp/internal/cli/fixes_alias_round33_unix_test.go
- created: pose-mcp/internal/cli/review_batch_triage_round33_test.go
- created: pose-mcp/internal/cli/commit_ita_round33_test.go
- created: pose-mcp/internal/cli/operator_round34_test.go
- modified: pose-mcp/internal/cli/close_commit.go
- modified: pose-mcp/internal/cli/review_batch_triage_round20_test.go
- modified: pose-mcp/internal/cli/validate_results.go
- created: pose-mcp/internal/cli/tail_buffer_round35_test.go
- modified: pose-mcp/internal/pose/index_generation.go
- created: pose-mcp/internal/cli/review_batch_triage_round35_test.go
- created: pose-mcp/internal/cli/fixes_round35_test.go
- created: pose-mcp/internal/cli/publish_round35_test.go
- created: pose-mcp/internal/cli/publish_round36_test.go
- created: pose-mcp/internal/pose/index_digests_round36_test.go
- created: pose-mcp/internal/cli/review_batch_triage_round36_unix_test.go
- created: pose-mcp/internal/cli/publish_remote_round38_test.go

### Delivery targets
- capability:review-batch-triage-file module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_closeout.go

## 4. Tasks

- [x] `pose publish` (R1)
- [x] `pose commit --spec` (R2)
- [x] Triagem por arquivo (R3)
- [x] Close espera as dependências sem rodar (R4)
- [x] Um índice por série de closes (R5)
- [x] Faixa de correção: `pose fixes start`, `commit`, `publish` (R6–R8)

## 5. Decisions
- D1: Um verbo de publicação, e não um hook, porque o operador decide quando publicar.
- D2: O `pose commit` também declara no `### Artifacts` os caminhos que a spec ainda não nomeia (created, modified ou removed, lidos do HEAD e do working tree), como o script que ele substitui fazia: sem a claim, o `pose artifact-check` não atribui o commit. Os trailers extras (`--trailer`) entram no mesmo bloco, depois de `POSE-Spec`, e o próprio `POSE-Spec` não é aceito como extra.
- D3: O `pose publish` roda cada passo como processo do binário que construiu (ou do próprio motor, fora do repositório do motor), para medir o que o CI mede; um índice alterado sem `--spec` para a publicação em vez de virar commit sem trailer.
- D4: R5 medido: um close depende do índice regenerado pelo anterior. A transição muda uma spec que o índice lê, e o close seguinte no mesmo worktree para numa geração obsoleta (rodada 20, "governance read view is unknown"; reproduzido em 2026-12-11 como `index input specs changed since generation`). Por isso o lote continua reindexando depois de cada close (`reindexAfterClose`), e uma regeneração única depois da série não se aplica.
- D5: A faixa fica ao lado do checkout de publicação (`.<repo>.pose-fixes-<faixa>`), como o worktree de um lote, e o branch é `pose-fixes/<faixa>`. "Lote rodando" é um comando de lote segurando a trava, um lote preparando, ou grupos em andamento; nesses casos o `publish` para antes de tocar no checkout. A faixa nunca usa `pull --rebase`: junta o main do remoto por merge, para não reescrever commits já publicados.
- D6 (rodada 28, F01–F03): invocar o verbo é o consentimento (D1); o `pose publish` diz o plano (passos e o commit e a ref de destino) antes do primeiro passo, e `--dry-run` só diz o plano. A publicação vale para um commit limpo: árvore suja ou HEAD destacado param antes do build, e o push envia esse commit (ou o commit do índice feito sobre ele), recusando um HEAD que andou durante os passos. O `pose fixes publish` segura a trava dos lotes da checagem de estado até o push, de modo que um comando de lote espera a publicação.

## 6. Validation

### Strategy
Fixtures de repositório para cada verbo, incluindo a falha de cada passo do `publish`, o trailer de spec fechada no `commit` e um arquivo de triagem com uma linha inválida, que não grava nada.

### Requirement trace
- R1 [satisfied] test:TestPublishRunsTheStepsInOrder
- R2 [satisfied] test:TestPoseCommitUnderASpec
- R3 [satisfied] test:TestATriageFileRecordsEveryDecisionOrNone
- R4 [satisfied] test:TestAnApprovalWhoseDependenciesAreOpenIsNotClosed
- R5 [satisfied] test:TestTheReindexAfterACloseCommitsOnlyTheIndex
- R6 [satisfied] test:TestAFixLaneCommitsAndPublishesBesideABatch
- R7 [satisfied] test:TestAFixLaneCommitsAndPublishesBesideABatch
- R8 [satisfied] test:TestAFixLaneCommitsAndPublishesBesideABatch

## 7. Final Report

### Delivered scope
Os verbos `pose publish`, `pose commit` e `pose fixes start|commit|publish`, a triagem por arquivo e o close que espera as dependências. O R5 foi medido e mantido como está (D4): cada close continua seguido da regeneração do índice.

### Execution log
- 2026-12-11: R3 e R4 adiantados a pedido do usuário, antes do fechamento da rodada 26. Medição da triagem da rodada: as decisões de uma spec são gravadas no mesmo segundo; o custo vinha do close disparado pela última decisão de cada spec aprovada (cerca de 6 minutos por close bem-sucedido, mais 2 da regeneração do índice) e de closes tentados sobre dependências abertas (2 minutos cada, para parar no passo de contexto).
- 2026-12-11: spec aberta a pedido do usuário, para que os scripts da sessão (verify_push, fixcommit, triagem por arquivo) deixem de ser conhecimento local.
- 2026-12-11: pose commit, pose publish and pose fixes start|commit|publish committed with pose commit itself; R5 measured and kept (D4).
- 2026-12-11: Round 28 F01-F03: the plan is said before the first step (--dry-run only says it); a dirty tree or a moved HEAD is refused and the checked commit is pushed; fixes publish holds the batch lock through the push.
- 2026-12-12: Round 28 F04: a POSE-Spec line in the message is refused. F05: paths are literal pathspecs and a directory is refused. F06: Git checks the paths before the spec changes; a failed commit restores the spec and unstages what it staged. F12: a spec with no ### Artifacts section is refused. F15: --log takes one line. F18: the spec is published only over the bytes read.
- 2026-12-12: Round 28 F11: a step keeps a 64 KiB sanitized tail of its output. F13: only a confirmed absence of the engine source skips the build. F14: a closed spec is refused before the index is regenerated. F16: the index commit takes only paths of the generation it produced, the names the index generates and its removals.
- 2026-12-12: Round 28 F07: an existing lane path must be a worktree Git registers on the lane branch before any Git change; a dirty lane that lacks upstream commits is reported as a failure.
- 2026-12-12: Round 28 F08: closeWaitsOn resolves spec:<slug> through CloseoutMemberTarget, falling back to the local slug when the store has no project identity; another project's dependency stays with the close.
- 2026-12-12: Round 28 F09: a repeated scope and follow-up is refused, and committed decisions are adopted before the wait reasons are checked. F10: the triage file and every prospective record are measured against the 4 MiB bound before anything is written.
- 2026-12-12: gofmt only.
- 2026-12-12: Round 28 F17: fixes start checks refs/heads/fixes/<name> with git check-ref-format before fetching.
- 2026-12-12: Round 29 N12.
- 2026-12-12: Round 30 N2: the index commit is pinned, must be a child of the start that changes only the index paths, and is the only tip pushed; an amended child or a reset back is a move. N10: publish and fixes publish name only a remote the repository configures, so a credentialed URL never reaches a plan. N6/N25: Git and hook output is shown bounded, without terminal controls and with URL credentials redacted, in publish and in the fix-lane Git helper. N8: the lane's tip is pinned and the publishing checkout must equal it after the fast-forward, so commits it already had are never pushed. N17: the publishing checkout on a lane-named branch is not a lane. N18: the remote's main is fetched by its full ref and merged by the fetched object id. N9: the branch comes from the full symbolic ref, so a same-name tag does not change the ref pushed. N24: the push sends no tag (--no-follow-tags). Tests TestPublishNamesOnlyConfiguredRemotesAndSanitizesGit, TestPublishPushesOnlyThePinnedIndexCommit, TestPublishPushesTheBranchRefAndNoTags, and N8/N17/N18 cases in TestAFixLaneCommitsAndPublishesBesideABatch; a mutation fails each.
- 2026-12-12: Round 30 N11/N13/N14: after declaring, pose commit reads the spec back with the artifact reader; a section that no longer parses (a none declaration beside a file claim) or a claim that does not come back as itself (a pattern-like name, a claim outside the section) refuses before anything changes, and the section ends where the reader ends it, at a heading of any level. N12: a CRLF spec is edited in LF and written back with its own endings. N20: a triage reason that is not valid UTF-8 is refused, with its line number in a file. N21: a triage file that cannot be read answers --json with a JSON document. F05's test now expects the refusal of a pattern-like name. Tests TestPoseCommitDeclaresClaimsTheReaderReads, TestATriageFileIsReadAsWrittenAndAnswersJSON, TestPoseCommitRefusesBeforeItChangesAnything; a mutation fails each (the parse-error layer and the per-claim layer each refuse N14 alone).
- 2026-12-12: Round 31 N14: a second edit to a file created under the spec keeps its created claim; only the claims declareArtifacts adds are read back. Test TestASecondEditKeepsTheCreatedClaim (mutation: FAIL).
- 2026-12-12: Round 31 N17 and N20: appendExecutionLog ends an empty section at a heading at body offset zero, and pose commit and pose fixes commit share parseCommitArgs, so a path after -- may start with a dash in the lane too. Tests TestAnEmptyExecutionLogTakesTheEntry and TestAFixLaneCommitTakesTheEndOfOptions (mutations: FAIL).
- 2026-12-12: Round 31 N8: a split spec's claims go to the section file holding ### Artifacts and its log to the one holding ### Execution log (else the last section but STATUS.md); each edited section is published over its read bytes, staged, and restored on a failed commit. Test TestPoseCommitEditsASplitSpecsSections (mutation: FAIL).
- 2026-12-13: Round 32 blockers N4, N9, N10, N11, N13, N14, N15, N16 and N17. fixes start takes only a configured remote name, never fetching or echoing a URL (N11), fetches refs/heads/main and uses the object id fetched throughout (N10); fixes commit and publish require a registered lane worktree other than the publishing checkout before any change (N9); publish checks the publishing checkout is attached and clean under the lock before the fast-forward (N17); the index commit is preceded by a check that HEAD is still the planned branch at the start, and the commit pinned is read from that branch and must have the start as sole parent and the staged tree (N15, N16); pose commit holds the spec lifecycle lock from the status read through the commit and restores a spec only over the bytes it wrote (N4); a triage commit the hooks reject restores the record as HEAD holds it (N13); the batch record holding every decision is measured before any record is committed (N14). Tests TestTheLaneVerbsCheckBeforeTheyChangeAnything (N9-N11) and TestARejectedOrOversizedTriageLeavesNothingBehind (N13, N14), mutations: FAIL. N4, N15, N16 and N17 have no dedicated test: the full publish and commit suites pass.
- 2026-12-13: Round 32 blocker operator N2: pose publish builds the engine and runs validate --strict and lint-spec in a checkout detached at the pinned start, and runs check --strict in one detached at the commit it pushes, the index commit when one was made; only the index is generated in the live checkout, where it is committed. An edit made in the live checkout while the gates run, even reverted before the next check, is not what they judged. The checkouts live in the publish scratch directory and are unregistered when the publication ends (TestThePublishGatesRunInTheirOwnCheckout; mutations of the validation and the check checkouts: FAIL).
- 2026-12-13: Round 32 N3: a commit a hook rejects restores the staged entries of its paths (ls-files -s snapshot, update-index --index-info), not a reset to HEAD; both the spec commit and the closed-spec plain commit. Mutations of either restore fail TestARejectedCommitRestoresTheIndexEntries.
- 2026-12-13: Round 33 N9: git add and git commit failures, hook output included, go through sanitizeGitDiagnostic (URL credentials redacted, terminal controls removed, bounded). Test TestARejectingHookIsShownSanitized; mutation fails.
- 2026-12-13: Round 33 N11: fixes start refuses a lane path that is a link, and one resolving to the publishing checkout, before any merge. Test TestALaneLinkToThePublishingCheckoutIsRefused; mutation fails.
- 2026-12-13: Round 33 N4: before any triage record is written, each record path is checked against HEAD (status, staged and untracked); a dirty one is refused, so the rollback of a rejected commit cannot discard it. Test TestATriageRefusesADirtyRecord; mutation fails.
- 2026-12-13: Round 33 operator N13 (medium, fixed on merit): pose commit refuses, before anything is staged, a path whose index entry was added with intent to add (git add -N), naming it and how to resolve it; a rejected commit could not put such an entry back with its flag and would leave a staged empty file. Detection compares the cached additions with intent-to-add entries visible and invisible. TestAnIntentToAddPathIsRefusedBeforeStaging; mutation fails.
- 2026-12-13: Round 33 operator N2 (medium, fixed on merit): before reasons are compared, the triage adopts the committed record of every scope with follow-ups, not only the targeted ones, so a decision another scope committed before its batch record was saved counts as a reason already given and a retry cannot reuse it. The triage tests pass; no dedicated test: the batch fixture gives follow-ups to one scope only. Operator N3 is already closed by 8402847dc (round 33 N4): a retry over a written, uncommitted record is refused before any write.
- 2026-12-13: Round 33 operator N12 (medium, fixed on merit): fixes start and sync fetch the remote's main by its full ref into a ref of the operation (refs/pose/fetch/main-<random>), without writing FETCH_HEAD, pin its object id and remove the ref, so another fetch in the same worktree cannot substitute a different branch before it is read. TestAFixLaneCommitsAndPublishesBesideABatch extended; mutation fails.
- 2026-12-13: Round 33: the mediums of this scope not fixed in the round were judged on merit and recorded under ### Follow-ups, each with why it waits.
- 2026-12-13: Round 33 follow-up N15 (low, fixed on merit): the usage error names --remote for fixes start, as the parser accepts and the help documents.
- 2026-12-13: Batch round 34: Output7 and Hook7 (step and hook diagnostics scrub URL credentials), Ignored7 (an ignored triage record is refused), Authority7 and Revision7 (the committed triage record is read from HEAD and is authoritative).
- 2026-12-13: Batch round 34: Inventory7 (a removal belongs to the prior generation, a write to the new one with its digest), Checkout7 (check always runs in a fresh checkout of the tip), Prefix7 and Lane7 (a nested project's index commit and lane publish compare project paths), Claim7 (HEAD lookups are project-relative).
- 2026-12-13: Batch round 35: Tail8 (a trimmed tail drops its cut leading token before redaction), Blob8 (each staged index blob must carry the generation's recorded digest, or with none published the bytes read at inventory; otherwise it is unstaged and nothing is committed; new posemodel PublishedIndexDigests), Recover8 (a scope whose decision was adopted from an unsaved earlier triage is settled too), Path8 (HEAD:./rel in a nested module), Tag8 (lane read from the full refs/heads ref), Relative8 (index-commit diff forced --no-relative).
- 2026-12-13: Batch round 35 follow-up Last8: the last twelve lines are chosen before the diagnostic's size cut, so a long validation log keeps its final error.
- 2026-12-13: Batch round 36 operator Tail9: when publishTail drops earlier output, the first token of what is kept may be a URL cut after its scheme, which the redaction would miss; it is dropped, as tailBuffer does. Round-28 F11 fixture now separates its last token.
- 2026-12-13: Batch round 36 operator Trailer9: pose commit, the publish index commit, the close commit and the batch bring-in commit pass --cleanup=verbatim, so commit.cleanup=strip with core.commentChar=P cannot drop POSE-Spec; pose commit also reads the message back and fails if a POSE-Spec line is missing (defence in depth: its mutant survives because verbatim already keeps the line).
- 2026-12-13: Batch round 36 operator Digest9: PublishedIndexDigestsVerified tells an unreadable descriptor from none (ErrNoIndexGeneration); publish refuses the index commit on a read failure, or when a generation published before is gone, and binds files to the bytes read now only where no generation was ever published. Index9: each removal is checked absent from the index after the add; a file recreated at its name is unstaged and nothing is committed. The publish path of Digest9 has no end-to-end test (the helper is tested).
- 2026-12-13: Batch round 36 operator Wait9: a local milestone or roadmap dependency is no longer read as a spec and skipped; closeWaitsOn resolves it through SpecReadiness, the aggregate resolution readiness uses, and names each one still waiting; a readiness that cannot be computed is a wait, not a pass.
- 2026-12-13: Batch round 36 follow-ups fixed on merit: Last9, the size cut of a failed step's diagnostic keeps the end, so a long progress line before a short fatal one no longer pushes the error out; Pipe9, pose review batch triage --from opens only a regular file, without blocking, and checks the handle is what was named, so an idle FIFO is refused at once.
- 2026-12-14: Batch round 37 operator Rollback10 (regression from f9acd3a85): gitCommitPaths says whether the commit was made; a failure after it, such as a commit-msg hook that removed POSE-Spec, no longer restores the spec and the index over what the commit recorded, and the failure says the commit was made and how to restore the trailer (git commit --amend). Tested with a hook that drops the trailer; mutant killed.
- 2026-12-14: Batch round 37 follow-up operator Message10, fixed on merit: after the pinned index commit's parent check, its message must keep POSE-Spec for the spec (commitCarriesTrailers), so a commit-msg hook that removed it fails the publish before check and push. Tested with such a hook; mutant killed.
- 2026-12-14: Batch round 38 operator Remote11: requireConfiguredRemote no longer matches the empty name the listing's trailing newline yields, so fixes publish --remote '' is a usage error. Tested; mutant killed.
- 2026-12-14: Round 39 Push12 (follow-up fixed now): the publication's push passes --recurse-submodules=no, so a configured only or on-demand never replaces the planned branch nor pushes other repositories.
- 2026-12-14: Round 40 Dirty13 (follow-up fixed now): every lane checkout check reads status with --untracked-files=normal, as the publication does, so status.showUntrackedFiles=no no longer lets a fast-forward pass a checkout publish then refuses.

### Follow-ups
- [open] Round 33 N1: spec writes, staging, fetches and triage writes precede an announced plan, waits because announcing paths, lanes and decisions first is a change to every verb's output contract (text and JSON), better done as one pass over the verbs than piecemeal in a review round (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N5: an open federated prerequisite triggers close and blocks finish, waits because no batch of this project uses federated acceptance yet; wiring federated_acceptance status into both decisions needs a federated fixture first (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N6: a removal below indexes or a generated name absent from the verified inventory can carry an unrelated concurrent deletion into the commit, waits because it needs prior-membership tracking for removals in the publication inventory, and the window is a second writer deleting index files during one publication (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N7: a same-tip branch switch during write-tree sends the index commit to the sibling before it is detected, waits because binding the ref update atomically needs commit-tree and update-ref, which skip the project's commit hooks; the switch is detected before anything is pushed (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N8: Git output is buffered without a bound in publish, fixes and commit, and step output admits C1 controls, waits because bounded streaming of every step's diagnostics is one change across the three verbs' runners, cost beyond this round (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N10: the failing-step fixture skips build and omits commit and push rejection, waits because each needs its own failing toolchain or remote fixture; the stop path they share is covered by the steps already tested (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N14: with no index commit, check judges the validation checkout, which a validation step may have edited, waits because always checking a fresh pinned checkout adds a second full checkout and check to every publication, and the validation steps of the matrix are not expected to edit tracked files (owner:@pose-maintainers crit:medium review:2027-01-31)
