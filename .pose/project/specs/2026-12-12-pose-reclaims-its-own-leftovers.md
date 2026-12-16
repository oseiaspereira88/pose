---
slug: pose-reclaims-its-own-leftovers
status: done
created_at: 2026-12-12
completed_at: 2026-12-15
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:engine-reclaims-its-own-leftovers
---

# Spec: O POSE recolhe o que ele mesmo deixa no disco

## 1. Intent

### Goal

Tudo o que o motor cria fora do repositório para trabalhar passa a ter dono, prazo e uma limpeza. Isso inclui os diretórios de runtime das revisões, os worktrees e branches dos lotes, os stores privados de gitlinks e os registros de worktree no repositório. No modo adiado, a limpeza acontece sozinha nos pontos do fluxo em que o motor já sabe que o trabalho terminou. Fora deles, `pose doctor` mostra quanto há para recolher e `pose cleanup` recolhe.

### Business value

Em 2026-12-12, o TMPDIR desta máquina tinha cerca de 21 mil entradas e 100 GiB. Entre elas havia milhares de `pose-review-run-*` e `.pose-dispatch-fixture-*`, além de worktrees de revisão ainda registrados no clone. A falta de memória que interrompeu um `verify_push` veio junto com esse acúmulo. O usuário observou que, para quem adota o POSE em outro projeto, isso aparece como um defeito do POSE: o disco enche com o uso normal das revisões delegadas e dos lotes, sem nenhum comando que diga o que é seguro apagar.

### Constraints

Nada é apagado sem prova de que pertence ao motor e de que nenhum run vivo o usa. A prova é o nome no formato do motor, mais a ausência de marcador ativo e de lock mantido. Uma sessão retomável mantém o seu diretório até a retomada, ou até o prazo, e o prazo é uma setting. A limpeza segue os limites que o motor já impõe ao reaper: não segue links e não sai do diretório de origem. Remover um registro de worktree usa `git worktree remove` e `prune`, nunca apaga `.git` à mão.

### Non-goals

Limpar o cache de compilação do Go, que é do Go e tem sua própria poda, nem clones que o operador fez à mão. Mudar onde os diretórios de runtime ficam.

## 2. Requirements

- R1: Cada família que o motor cria fora do repositório tem um reconhecedor que diz se a entrada é do motor, se está viva e se é retomável. As famílias são os runtimes `pose-review-run-*` e `pose-task-run-*`, os diretórios de rascunho de `pose index`, `pose publish` e do catálogo de extensões, e os registros de worktree que apontam para um diretório que não existe mais. Os stores de gitlink vivem dentro do runtime e saem com ele; os worktrees de lote já são removidos pelo `finish` e pelo `--abandon`.
- R2: `pose cleanup [--json] [--apply]` lista, por família, as entradas recolhíveis com tamanho e motivo, e só remove com `--apply`. Uma entrada viva ou retomável dentro do prazo aparece como mantida, com o motivo.
- R3: `pose review batch finish`, quando termina o lote, e `prepare`, quando encontra o lote anterior já terminado, recolhem sozinhos o que `housekeeping.auto_cleanup` permite (ADR `2026-12-12-engine-reclaims-leftovers-within-the-flow`). Com o padrão `proven`, só saem as entradas cujo dono registrado acabou. Com `retention`, também as sem dono depois da retenção. Com `off`, nada sai. O resultado informa quanto foi recolhido, e o journal de atividade registra cada remoção.
- R4: `pose doctor` avisa quando as sobras do motor passam de um limite em contagem ou bytes e mostra o comando `pose cleanup --apply`.
- R5: Um runtime registra o processo dono; enquanto ele roda, a entrada nunca é recolhida, e quando ele acaba, ela é. Uma entrada sem dono registrado (de rascunho, ou de um motor anterior) só é recolhida depois de `housekeeping.unowned_retention_hours` sem mudança, com padrão de 72 horas. Uma revisão retomada não precisa do runtime antigo: ela recria o checkout e se recusa a começar enquanto o caminho está ocupado.
- R6: Os testes do pose-dist não deixam sobras. O `TestMain` de cada pacote que dispara runs aponta `TMPDIR` para um diretório próprio e o remove ao final, e um teste guarda recusa um pacote que crie runtimes fora dele.

## 3. Technical Plan

Primeiro, medir. Num TMPDIR de uso real, contar cada família e separar quantas entradas vieram de runs interrompidos, quantas de falhas de limpeza e quantas dos testes.

Os reconhecedores reaproveitam o que o motor já tem: `reviewRuntimeNameRE`, os marcadores de `markDelegationActive`, o ledger de attempts para saber se uma sessão é retomável, e o registro do lote para os worktrees. O `gc` usa a mesma remoção confinada do reaper.

R3 é uma decisão de arquitetura: o motor apaga sozinho dentro do fluxo do usuário. A ADR, aceita em 2026-12-12, escolheu recolher automaticamente só o que tem prova de dono e de fim, nos fechamentos do lote, e deixar o resto para `pose cleanup`.

R6 sozinho resolve a maior parte do acúmulo desta máquina e não muda nenhum contrato, então pode ir primeiro.

### Artifacts
- created: .pose/specs/2026-12-12-pose-reclaims-its-own-leftovers.md
- created: .pose/starts/pose-reclaims-its-own-leftovers.json
- created: pose-mcp/internal/pose/housekeeping.go
- created: pose-mcp/internal/pose/housekeeping_unix.go
- created: pose-mcp/internal/pose/housekeeping_other.go
- created: pose-mcp/internal/pose/housekeeping_test.go
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/delegation_task.go
- created: pose-mcp/internal/cli/cleanup.go
- created: pose-mcp/internal/cli/cleanup_test.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/doctor.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/usage.go
- modified: docs-site/docs/cli.md
- modified: docs-site/docs/settings.md
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: pose-mcp/internal/testgit/testgit.go
- modified: pose-mcp/internal/testgit/testgit_test.go
- created: .pose/adr/2026-12-12-engine-reclaims-leftovers-within-the-flow.md
- created: .pose/adr/2026-12-15-local-disk-operations-trust-the-same-user.md
- modified: pose-mcp/internal/cli/review_batch.go
- created: pose-mcp/internal/cli/review_batch_cleanup_test.go
- modified: pose-mcp/internal/pose/activity.go
- modified: pose-mcp/internal/pose/activity_delivery.go
- created: pose-mcp/internal/pose/housekeeping_names_round31_test.go
- created: pose-mcp/internal/pose/housekeeping_round32_test.go
- created: pose-mcp/internal/cli/review_batch_cleanup_round32_test.go
- created: pose-mcp/internal/cli/cleanup_round33_test.go
- created: pose-mcp/internal/pose/housekeeping_round33_test.go
- created: pose-mcp/internal/cli/delegate_task_claim_round33_test.go
- modified: pose-mcp/internal/cli/extension_catalog.go
- modified: pose-mcp/internal/cli/publish.go
- modified: pose-mcp/internal/pose/git_worktree_reads.go
- modified: pose-mcp/internal/pose/review_adapter_containment.go
- modified: pose-mcp/internal/testgit/coverage_test.go
- created: pose-mcp/internal/cli/delegate_task_retry_round34_test.go
- created: pose-mcp/internal/cli/reclaims_round34_test.go
- created: pose-mcp/internal/pose/housekeeping_round34_test.go
- created: pose-mcp/internal/pose/housekeeping_windows.go
- created: pose-mcp/internal/pose/rename_noreplace_linux.go
- created: pose-mcp/internal/pose/rename_noreplace_other.go
- created: pose-mcp/internal/scaffold/distpolicy/isolate_main_test.go
- created: pose-mcp/internal/scaffold/isolate_main_test.go
- created: pose-mcp/internal/version/isolate_main_test.go
- created: pose-mcp/internal/pose/housekeeping_round35_test.go
- created: pose-mcp/internal/cli/cleanup_round35_test.go
- created: pose-mcp/internal/cli/review_batch_cleanup_round35_test.go
- modified: pose-mcp/internal/pose/review_reap_linux.go
- modified: pose-mcp/internal/pose/review_reap_other.go
- created: pose-mcp/internal/pose/housekeeping_round36_linux_test.go
- created: pose-mcp/internal/cli/cleanup_round36_unix_test.go
- modified: pose-mcp/internal/pose/start_lock.go
- created: pose-mcp/internal/pose/housekeeping_round38_test.go
- created: pose-mcp/internal/cli/review_batch_cleanup_round38_test.go
- modified: pose-mcp/internal/pose/start_lock_other.go
- modified: pose-mcp/internal/pose/start_lock_linux.go
- created: pose-mcp/internal/pose/start_lock_darwin.go
- created: pose-mcp/internal/pose/start_lock_windows.go
- created: pose-mcp/internal/pose/process_start_darwin.go
- created: pose-mcp/internal/pose/process_start_windows.go
- created: pose-mcp/internal/pose/start_lock_round38_platform_test.go
- created: pose-mcp/internal/cli/followups_round38_test.go
- created: pose-mcp/internal/cli/review_batch_cleanup_round39_test.go
- created: pose-mcp/internal/pose/housekeeping_round39_unix_test.go
- created: pose-mcp/internal/pose/path_identity_other.go
- created: pose-mcp/internal/pose/path_identity_unix.go
- created: pose-mcp/internal/pose/path_identity_windows.go
- created: pose-mcp/internal/testgit/leak_round39_unix_test.go
- created: pose-mcp/internal/testgit/testdata/leak/leak_test.go
- created: pose-mcp/internal/cli/cleanup_round40_test.go
- created: pose-mcp/internal/pose/housekeeping_round40_unix_test.go
- created: pose-mcp/internal/pose/housekeeping_round41_unix_test.go
- created: pose-mcp/internal/cli/cleanup_round43_test.go
- created: pose-mcp/internal/cli/cleanup_round44_test.go
- created: pose-mcp/internal/cli/registration_fence_lock_unix.go
- created: pose-mcp/internal/cli/registration_fence_lock_other.go
- created: pose-mcp/internal/cli/cleanup_round45_test.go
- created: pose-mcp/internal/cli/registration_fence_lock_windows.go

### Delivery targets
- capability:engine-reclaims-its-own-leftovers module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

### Accepted limits
- L1: Um processo do mesmo usuário que renomeia o diretório pai de um runtime e restaura o checkout ali enquanto o `git worktree remove` roda faz o Git apagar o HEAD e o index desse checkout; os arquivos ficam. O motor detecta a troca do pai depois da remoção e avisa o que foi afetado (rodada 44, V1; rodada 45, A1). Aceito porque a ADR `2026-12-15-local-disk-operations-trust-the-same-user` confia no mesmo usuário: o motor não pode travar um diretório contra o próprio dono, o `git worktree prune` vive com a mesma corrida, e dois cleanups do motor são serializados pelo lock do fence (rodada 45, A2).

## 6. Validation

### Strategy
Cada requisito tem um teste que reprova antes da mudança: uma entrada viva, retomável ou fora do formato do motor nunca é removida, e uma sobra provada é. R6 tem um guarda que reprova um pacote que deixe runtimes no TMPDIR comum.

### Requirement trace
- R1 [satisfied] test:TestLeftoversAreJudgedByOwnerOrRetention test:TestRemoveLeftoverIsConfined
- R2 [satisfied] test:TestCleanupListsThenApplies
- R3 [satisfied] test:TestAutoCollectFollowsTheSetting test:TestTheBatchFlowCollectsLeftoversAsTheSettingAllows
- R4 [satisfied] test:TestDoctorWarnsAboutLeftovers
- R5 [satisfied] test:TestRuntimeOwnerNamesThisProcess test:TestLeftoversAreJudgedByOwnerOrRetention
- R6 [satisfied] test:TestIsolateGivesTheSuiteAPrivateTempDir

## 7. Final Report

### Execution log

- 2026-12-12: R3, depois que o operador aceitou a opção 2 da ADR. `AutoCollectLeftovers` aplica `housekeeping.auto_cleanup` (`proven`, `retention`, `off`) sobre a mesma varredura de `pose cleanup`; cada entrada diz se foi decidida pelo dono ou pela retenção. O `finish` que termina o lote e o `prepare` que encontra o anterior terminado recolhem, mostram `review_batch.cleanup.*` e registram `housekeeping.leftover.collected` por remoção. Testes: `TestAutoCollectFollowsTheSetting` e `TestTheBatchFlowCollectsLeftoversAsTheSettingAllows`; cinco mutações (os dois ganchos, o journal, o filtro de prova e o `off`) os reprovam.

- 2026-12-12: R1, R2, R4 e R5. `pose cleanup` (o nome `gc` não passa no leitor da ajuda, que exige três letras) lista por família, decide por dono ou retenção e só remove com `--apply`, de forma confinada; os runtimes de revisão e de tarefa gravam `.pose-owner.json`; `pose doctor` avisa em `housekeeping.leftovers`. R3 espera a ADR: o motor apagar sozinho dentro do fluxo é decisão do operador.
- 2026-12-12: R6 primeiro. `testgit.Isolate`, que o `TestMain` de todo pacote que roda Git já chama (o guarda de cobertura de `testgit` exige), passa a dar à suíte um TMPDIR próprio e a removê-lo no fim, inclusive diretórios sem permissão de escrita; os processos pose que os testes iniciam herdam o TMPDIR. Teste: `TestIsolateGivesTheSuiteAPrivateTempDir`.
- 2026-12-12: aberta como rascunho a pedido do operador, depois de liberar 90 GiB de sobras no TMPDIR desta máquina.
- 2026-12-12: Opened as a draft at the operator's request on 2026-12-12, after 90 GiB of engine and test leftovers were removed from TMPDIR by hand.
- 2026-12-12: testgit.Isolate, which every package that runs Git already calls from TestMain, now points TMPDIR at a directory of its own and removes it at the end, read-only directories included; the pose processes the tests start inherit it. Full suite green with -timeout 30m.
- 2026-12-12: Review and task runtimes record their owner; pose cleanup lists the engine's leftovers by family, collects a dead owner's directory or an unowned one past housekeeping.unowned_retention_hours, removes only with --apply and prunes dangling worktree registrations; pose doctor warns under housekeeping.leftovers. R3 (automatic collection in batch finish) waits for the proposed ADR.
- 2026-12-12: R3 after the operator accepted option 2 of the ADR: housekeeping.auto_cleanup (proven by default, retention, off) decides what a finish that ends the batch, and a prepare that finds the previous one finished, collect under TMPDIR; each removal is reported in the batch result and recorded as housekeeping.leftover.collected.
- 2026-12-12: Round 30 did not seal the scope: no requirement trace, and the delivery root had no declaration.
- 2026-12-12: Round 31 Names: the review-runtime leftover family is a MkdirTemp decimal suffix or an attempt's ten hex digits, so pose-review-run-backup and long alphanumeric suffixes are never collected. Test TestRetentionTakesOnlyGeneratedReviewRuntimeNames (mutation: FAIL).
- 2026-12-12: Round 31 follow-ups triaged fix. Status: a git worktree prune that fails makes cleanup --apply exit 1 (TestCleanupFailsWhenThePruneFails, mutation: FAIL). Threshold: doctor warns past 20 entries or 1 GiB, as docs-site/docs/cli.md says, not at them (TestDoctorWarnsAboutLeftovers extended, mutation: FAIL).
- 2026-12-13: Round 32 N15 (follow-up triaged fix): AutoCollectLeftovers carries the scan's problems, the entries it kept without judging, and the batch renders them as review_batch.cleanup.kept, as pose cleanup already reports them. Test TestAutoCollectReportsWhatItCannotJudge (mutation: FAIL).
- 2026-12-13: Round 32 blocker N3: a leftover family takes only os.MkdirTemp's canonical uint32 decimal suffix, and the ten hex digits of an attempt only for review runtimes; a longer decimal, one past uint32 or with a leading zero is not the engine's (TestOnlyCanonicalLeftoverNamesBelongToAFamily, mutation: FAIL). The doctor fixture names canonical leftovers.
- 2026-12-13: Round 32 blockers N12 and N13: each leftover removal carries a fresh removal identity in its payload and its event identity, so the same resumed name removed again at an unchanged HEAD is recorded again (N12, TestEachRemovalIsItsOwnRecord, mutation: FAIL); a prepare collects only when a record reads as a finished batch, beside loadOpenBatch's refusal of a record with no state (N406), which already stopped the reported case; the new check is defense in depth and its mutation survives behind that refusal (N13, TestOnlyAFinishedRecordLetsThePrepareCollect).
- 2026-12-13: Round 32 blocker N7: the tests that collect leftovers set TMPDIR, TMP and TEMP to their own directory and fail before collecting unless os.TempDir answers it, so on Windows, where TMPDIR is ignored, they never apply against the real temporary area (isolateTempDir; vet for windows passes, not run natively).
- 2026-12-13: Round 32 blocker N8: on platforms without a Unix owner, a leftover is the user's only when the scanned temporary directory is inside the user's own profile, the per-user default; under a shared override every entry is uncertain and kept, at the scan and again before the removal (insideUserProfile, TestOnlyTheProfileTempDirIsTheUsers, mutation: FAIL; vet for windows passes, not run natively).
- 2026-12-13: Round 32 blocker N5: the retention reads the newest modification time of the whole tree under an unowned entry, links not followed, so a file a run edits at worktree/sub/file keeps it; a tree that cannot be inspected in full is kept (TestADeepChangeKeepsAnUnownedEntry, mutation: FAIL; the inspection-error path has no dedicated test).
- 2026-12-13: Round 32 blocker N2: pose cleanup lists as prunable only registrations whose worktree is gone, that are not locked and that the engine created (a checkout under a leftover directory, or a batch worktree by its prepare name), and forgets each one by git worktree remove --force, which still refuses a locked one; a batch abandon or finish forgets only its own worktree's registration. git worktree prune, which also dropped a user's worktree on an unmounted volume, is no longer run (TestCleanupForgetsOnlyTheEnginesRegistrations; mutations of the engine filter, the lock filter and the targeted removal: FAIL).
- 2026-12-13: Round 32 blockers N4 and N6: an owner file collects its directory only when it has the schema the engine writes, names that directory's own runtime resource and the operation of its family; a copied or foreign owner keeps the entry (N4, TestACopiedOwnerFileProvesNothing, mutation: FAIL). A delegated review or task run whose owner file cannot be written does not start, so a quiet live run never ages out under the retention (N6; no dedicated test for the failed write). The active-marker and lock checks the finding also names are not added.
- 2026-12-13: Round 32 blocker N1: a scan keeps the object it judged; the removal first moves the entry aside under a name no run creates, then checks it is that very object, same file and unchanged modification time, and otherwise puts it back, so a directory a resume created at the name after another collector removed the first is never deleted; an entry already gone is ErrLeftoverGone, neither counted as a removal nor reported as a failure (TestARemovalTakesOnlyTheScannedObject; mutations of the identity check and of the gone report: FAIL). The move aside is the serialization; no lock is shared with the creation.
- 2026-12-13: Round 32 blocker N10: a prepare that finds the previous batch finished collects after its preflight and preparation succeed, so a refused prepare removes nothing and every removal is reported in the result of the batch it opened (TestARefusedPrepareCollectsNothing, mutation: FAIL).
- 2026-12-13: Round 32 blocker N9: where the platform cannot prove a recorded owner gone, a runtime directory with an owner file is judged by housekeeping.unowned_retention_hours instead of being kept forever; on Linux an owner that cannot be checked is still kept. The settings reference states the platform limit and that the age reads the whole tree (N5); the page is regenerated (TestAnUnprovableOwnerFallsToTheRetention, mutation: FAIL).
- 2026-12-13: Round 33 N2/N3: a registration qualifies only as a batch worktree by name or as the worktree directory of a review-runtime leftover directly in the temporary directory; an engine-shaped ancestor elsewhere no longer qualifies a user's worktree (N2). The prune removes only the registration's administrative directory, after checking it unlocked and the worktree absent again, never the checkout: a volume remounted meanwhile keeps its files (N3). Tests TestCleanupForgetsOnlyTheEnginesRegistrations (extended) and TestAWorktreePresentAgainKeepsItsRegistrationAndFiles; mutations fail.
- 2026-12-13: Round 33 N1/N4/N5/N6/N7: a run holds a lock in its runtime directory for its whole life on every platform; held, the directory is kept even when its recorded owner is gone (N4); free, the run ended. An owner without a lock whose liveness cannot be proven is kept, never aged out (N5; settings text corrected). The removal checks identity before moving, holds the lock through the move (N1), and after the move aside re-walks the tree against the scan's newest change, putting it back when written to since (N6). Outside Unix the profile check resolves links and junctions (N7). Tests housekeeping_round33_test.go and round 32 N9 updated; mutations fail.
- 2026-12-13: Round 33 mediums fixed on merit: N8, testgit.Isolate points TMPDIR, TMP and TEMP at the isolated directory, checks os.TempDir and restores all three; N10, a task continuation that stops before any run of it is recorded gives its .continued claim back while it is still its own; N11, a tree a removal moved aside and could not finish keeps its run's family and is found and collected again; N14, cleanup's text output names each registration --apply would forget. Tests TestIsolateSetsEveryTempVariable, TestAContinuationThatNeverStartsGivesItsClaimBack, TestAStrandedCollectingTreeIsFoundAgain, TestCleanupTextNamesEachCandidate; mutations fail.
- 2026-12-13: Round 33: the mediums of this scope not fixed in the round were judged on merit and recorded under ### Follow-ups, each with why it waits.
- 2026-12-13: Round 33 follow-up N12 (low, fixed on merit): outside a Git repository cleanup no longer asks Git for worktree registrations from the fallback directory, so neither the listing nor --apply exits for a Git error after removing entries. TestCleanupOutsideGitChecksNoRegistration; mutation fails.
- 2026-12-13: Batch round 34: C1 (a free lock proves an end only with the published owner; a start waits out a probe), C2 (collectors serialized, put back never replaces), C3 (teardown holds the lock until the registration is gone), C4 (registrations removed with git, locks kept), C5 and C8 (batch and publish registrations recognized by place and record), C6 (no forced removal in recovery), C7 and C10 (ownership read at the moved object; Windows owner SID), C9 (any child or engine use requires isolation), C11 (scratch producers hold an owner and lock), C19 (registration size and reason), C20 (a prelaunch failure frees the attempt), C21 (each removal journaled as it succeeds).
- 2026-12-13: Batch round 34 C2 follow-through: TestARemovalTakesOnlyTheScannedObject counts the entries other than the collectors' lock, as the round 33 test already does.
- 2026-12-13: Batch round 35: J1 (the collectors' lock is per account, so a shared TMPDIR's first user never refuses the others), J2 (the review teardown holds the runtime lock until the runtime is removed, except on Windows, which cannot unlink a locked file), J3 (the collectors' lock is held through the deletion of the aside), J4 (a lockless runtime an active delegation marker of the project names is kept, whatever owner or age it shows; cleanup, doctor and the batch's auto-collection scan for their project). J3 has no dedicated test.
- 2026-12-13: Batch round 35: J7 (only a directory Git calls no repository uses the default retention; Git missing, a refused project or an unreadable retention setting keep every retention-based entry), J16 (the listing and the prune share one eligibility check; a registration the prune would refuse, or whose administrative directory cannot be found, is said kept instead of listed with size zero).
- 2026-12-13: Batch round 35: J6 (a batch worktree's registration is the engine's only if the record at its name parses as this batch's, with its branch, an origin and this worktree), J5 (forgetting the batch worktree uses the prune's check: a checkout present at the path, or a locked registration, is never removed), J17 (the recovery retires the gone worktree's registration before deleting the merged branch). J17 is tested on the helper, not the recovery path.
- 2026-12-13: Batch round 35: J19 (a run that could not confirm its processes ended marks its runtime before its lock is released, and the collectors keep a marked runtime whatever its lock or age), J8 (the test isolation guard resolves the name os/exec is imported under, alias or dot import). J8 checks syntax only; no child creating a runtime outside isolation is run.
- 2026-12-13: Batch round 35 J9: each automatic removal writes its intent (synced, exclusive) under the instance's housekeeping/removals before it runs; the intent is dropped once the removal's record is journaled, or once the removal did not happen. The next collection journals, under the removal's own identity, every intent whose entry is gone, and drops one whose entry is still there. An entry whose intent cannot be written is left in place. Also: the outside-Git cleanup test looked for 128 anywhere in the output, which a random temporary path can hold; it now looks for Git's exit status.
- 2026-12-13: Batch round 35 follow-ups J12 (forgetting the batch worktree returns why a listed registration was kept or could not be removed, and the recovery says so with the remedy instead of reporting a clean end) and J15 (the CLI reference says every engine leftover records its owner and lock, and that an unconfirmed termination keeps its runtime).
- 2026-12-13: Batch round 36: K1 (the mark is written before anything launches and cleared only once the run's processes are confirmed ended, so neither a full disk at the end nor a killed run loses it; the collectors keep a marked runtime unless, on Linux, a complete scan finds no process that inherited its TMPDIR or sealed checkout, counting unreadable processes older than the mark as not the run's), K19 (the mark is created exclusively through the runtime's root and never follows a link), K9 (a task run whose process group could not be confirmed ended keeps its runtime, marked). K9 has no dedicated test (its mutation survives the task tests); other platforms keep every marked runtime, cross-compiled only.
- 2026-12-13: Batch round 36: K2 (a lockless review runtime is checked against the active runs of the project its owner names, and of the project the scan runs for; markers that cannot all be read, or an unknown project, keep it), K20 (a free runtime lock with a valid owner collects only when that owner is proven gone: a run whose lock file was replaced still holds the old one).
- 2026-12-13: Batch round 36: K6 (the intents live in a directory opened through the instance's root, are written by a staged rename, read bounded as regular files, and only a record of the engine's own form, a fresh removal ID and a leftover's name of its family, is journaled or removed), K4 (a removal is recorded done before it is journaled, so a name a resume recreated does not cancel its record), K5 (the journal keeps the removal's ID, and the reconciliation journals a removal only if no event carries that ID, whatever the head).
- 2026-12-13: Batch round 36 K3: while Git removes the registration of an engine runtime's checkout, a file of this process holds the gone runtime's name, so no checkout is created or mounted below it and Git forgets only the metadata; a runtime directory still there is uncertain and keeps its registration. The batch worktree, a sibling of the project, is not held: its registration is removed only after the prune's check, with Git's own window between its check and the removal.
- 2026-12-13: Batch round 36 K10: the listing passes the branch Git registered for each worktree, and a batch-like registration qualifies only on the branch its batch record names; one Git lists on no branch does not qualify.
- 2026-12-13: Batch round 36 K7: a package isolates only when its TestMain assigns a cleanup from a call to Isolate, then runs the tests, then calls that cleanup, in its own statements; a mention of Isolate, a call after m.Run or a cleanup never called is refused. The guard checks syntax; no leaking child is run.
- 2026-12-13: Batch round 36 K8: where the runtime lock is released before the teardown ends (Windows, which cannot remove a locked file), the collectors' lock of the runtime's directory is taken first and held until the runtime is removed, so no collector moves it meanwhile. Cross-compiled only.
- 2026-12-13: Batch round 36 K20 follow-through: flock and LockFileEx are per open file, so a lock this process takes freely is not held by this process through another file; an owner naming this very process (pid, host, boot, namespace, start) is therefore ended, as a publication's scratch released before the collection in the same process. Restores TestALiveScratchProducerIsKept (C11), which K20 had broken; the K20 test now uses a live child process as the owner and moved to a Linux-only file.
- 2026-12-13: Batch round 36 follow-up K11 (fixed on merit): worktreeAdminDir reads each gitdir through readGitdirFile, which opens only a regular file without blocking and reads at most 64 KiB, so a FIFO or a huge file in the admin directory cannot stall or exhaust the cleanup.
- 2026-12-14: Batch round 37 reclaims S1: beyond the TMPDIR and sealed-checkout environment tags, runtimeProcessesProvenEnded scans every process of this user for the runtime in its command line, as its working directory, or under an open file; one that cannot be inspected and started after the termination mark counts as the run's. Tested with a clean-environment helper naming the runtime in argv and one working in it; mutant killed.
- 2026-12-14: Batch round 37 reclaims S2: a lockless review runtime with no valid owner naming its project may belong to another project sharing TMPDIR, whose markers this scan does not read; it is kept with that reason instead of being judged by this project's markers. Tested; mutant killed.
- 2026-12-14: Batch round 37 reclaims S3: a runtime owner records the identity of the directory it was written in (directory, device:inode where the platform gives one), and an owner that does not bind the current directory is not its run's on the free-lock and lockless paths, so a dead owner copied into a later same-name directory collects nothing; a review runtime whose free lock would collect it is kept while an active delegation marker of the project names its run or the markers cannot all be read. Tested (copied owner into a new inode; free lock with an active marker); mutants on the binding and the marker check killed (the lockless-path check alone is also covered by the S2 rule).
- 2026-12-14: Batch round 37 reclaims S4: a gone registration outside an engine runtime (the batch worktree, a sibling of the project) is removed with its path reserved by a directory of this process holding only a .git file that names the registration, which Git validates and deletes with the metadata (forced only over that reservation; a locked registration is still refused), so a clean checkout that comes back during the removal is never deleted; forgetBatchWorktree uses the same removal. S9: the inventory says a registration kept while its engine runtime is still there and not collected by this run, instead of listing it prunable and failing the apply. Both tested; mutants killed.
- 2026-12-14: Batch round 37 reclaims S5: a removal intent records the identity (device:inode) of the directory removed; an unfinished intent whose name now holds another directory is journaled, since the one removed is gone (a reused inode would still read as the same directory, disclosed). S6: before journaling, a collection stopped between its move aside and the deletion is finished (FinishInterruptedCollection, under the collectors' lock, by identity) and recorded once under the original intent. S7: an intent must name a nonempty family, so an unknown entry's empty family no longer passes. Tested; mutants killed.
- 2026-12-14: Batch round 37 reclaims S8: the startup guard counts an Isolate lifecycle only for a call resolved to the testgit package by its import name (aliased, dot import, or the package itself), so another package's Isolate returning a no-op cleanup no longer passes; the loop over repositoryVariables counts only in package testgit. Syntax cases added; both mutants killed. The suggested child-that-leaks exercise is not added (the existing guard test runs a child without isolation).
- 2026-12-14: Batch round 37 follow-up reclaims S13, fixed on merit: the three fixtures that point the temporary directory elsewhere set TMPDIR, TMP and TEMP, since Windows reads the latter two; cross-vetted, not run on Windows.
- 2026-12-14: Batch round 38 reclaims W8: the lifecycle guard rejects a TestMain whose run statement exits (os.Exit(m.Run())), or that exits, returns, panics or calls log.Fatal after the run and before calling the cleanup, since the cleanup is then unreachable; an exit before the run is still allowed. Syntax cases added; both mutants killed. The suggested leaking-child exercise is still not added.
- 2026-12-14: Batch round 38 reclaims W3: no process scan proves an unconfirmed termination stale, since a helper with a clean environment can hold the runtime's path where no scan reads it; the round 36 K1 scan and the round 37 S1 reference scan are removed, and the mark keeps the runtime until manual removal, as the CLI reference already says. Tested; mutant killed.
- 2026-12-14: Batch round 38 reclaims W4: a review runtime whose lock is free is checked against its own project's active runs too, not only the lockless ones, so an aged review in project A is not collected by B while A's marker names it. W20: a runtime whose owner ended is looked up in its project's review history; when its attempt was interrupted resumably and no run continued it, or the history cannot all be read, it is kept until the retention passes. Tested with a recorded resumable run and in-memory chains; four mutants killed.
- 2026-12-14: Batch round 38 reclaims W1, W5, W6, W7. An intent now names the exact aside its removal moves the entry to (from its removal ID) and records once the aside is verified, before deletion. Recovery acts only for intents of the trusted TMPDIR and only on that aside, rechecked as a directory of this user: an unverified aside is put back, a verified one deleted, and a completed record deletes nothing (W1). Whether the removal happened follows from those records, with no inode (W6). The deletion runs only when housekeeping.auto_cleanup is not off, and removals finished by the recovery count in the collection's totals (W5). An aside an unsettled intent names is skipped by the flow and kept by pose cleanup (W7). Intents of an earlier engine are journaled by identity, and nothing is deleted for them. Tested; eight mutants killed.
- 2026-12-14: Batch round 38 reclaims W2: the reservation is built beside the name, with its .git file and read-only, and moved to the name only while it is free, so nothing can be written into it for the forced removal to delete. Git cannot delete the read-only reservation but retires the registration; the registration gone is the outcome, and the reservation is then removed by its own identity. Tested with a write attempted after the reservation; two mutants killed. On Windows a read-only mode does not stop new entries in a directory (cross-vetted only).
- 2026-12-14: Batch round 38 reclaims W9: on macOS and Windows the owner a run publishes records its process start (kern.proc.pid start time; process creation time), and a runtime whose lock is free is collected when that pid is not running, has exited, or now runs a process started at another time, on the same host. A start lock is still judged only on Linux; other platforms keep the earlier behavior. Platform test added for darwin and windows; cross-vetted only, not run here.
- 2026-12-14: Batch round 38 reclaims W20: the cleanup reference says a runtime whose review was interrupted and can still be resumed is kept for the retention after its process ends.
- 2026-12-14: Batch round 38 reclaims follow-ups fixed on merit. W10: a failed scan warns, and entries it could not judge keep the check from reading as clean. W13/SR107: with the retention unreadable, doctor counts nothing by age, as pose cleanup. W16: a failed unconfirmed mark closes the runtime root and removes the runtime. W17: every page of the intents directory is read. W12: the retry fixture restores TMP and TEMP with TMPDIR. W15/SR103/SR105: the settings and cleanup references say what keeps a review runtime (its project's active runs, a resumable run, an unconfirmed end, no owner naming its project), that a collector's own released scratch needs no owner proof, and the macOS/Windows owner proof. Fit116: the accumulation comment names the configured cap. W13, W17 tested with mutants killed; W10's problems branch and W16 have no dedicated test.
- 2026-12-14: The W10 test was removed before commit 78cccf50b and left its time import, which fails the package's test build.
- 2026-12-14: Round 39 Z10: review_reap_round37_linux_test.go, deleted in 79cb04fca, is declared removed, so the strict action and existence checks hold.
- 2026-12-14: Round 39 Z1-Z9: a recovery deletes only the aside whose identity it verified, after its runtime lock is checked again (Z1); a gone checkout's registration is retired by removing its administrative directory, never touching the path (Z2); a continued round's runtime is matched by runtimeSourceOf (Z3); the intent persists the collection basis and the mode at the recovery must allow it (Z4); a deletion is counted once by the collection that made it and recorded done before its journal (Z5); asides are reserved beside them for every collector, stale once the reserving intent is gone (Z6); the isolation guard resolves aliased exits and the package's production files, and a real leaking child is exercised (Z7); owners bind only a real directory identity, read by handle on Windows (Z8, cross-compiled); a run in this process keeps its runtime until it releases its own lock hold (Z9).
- 2026-12-14: Round 39 Z16 and Z17 (follow-ups fixed now): a recovery that cannot settle an interrupted removal warns with its reason, the entry staying reserved; the start-lock platform test kills and waits for its child on every path out.
- 2026-12-14: Round 40 N1: the Z2 retirement deleted the administrative directory by hand, against the constraint; now git worktree repair moves the registration to a path in a private directory of this process, which is emptied, and git worktree remove forgets only the metadata. The worktree's path is never touched: a checkout that comes back keeps its files and is said; a registration locked meanwhile is refused by Git and keeps its HEAD and index; a runtime still there keeps its registration.
- 2026-12-14: Round 40 N2: a recovery counted an aside already gone (SettleEnded) as its own deletion, so a replay after a failed save counted it again, even under off; only SettleDeleted is counted now, and a record that cannot be saved done is said.
- 2026-12-14: Round 40 N3: a recovery released the runtime lock before deleting by name, and ignored a termination-unconfirmed mark made since; both the recovery and the collection now delete everything but the lock while holding it, then release it and remove the directory, and the recovery keeps an aside whose run marked its end unconfirmed.
- 2026-12-14: Round 41 N1 and N4: the private directory a gone registration is repaired into keeps the path it came from; a checkout back there before Git removes the registration gets it back by git worktree repair, with HEAD and index (staged content and git status tested), and a removal Git refuses, or an interrupted one, stays recognized and the next pose cleanup removes it or gives it back. The private directory is removed entry by entry.
- 2026-12-14: Round 41 N2 and N3: the aside is checked by Lstat and opened once, the handle's identity checked against the verified directory, and every chmod, listing and removal goes through that handle, so a link swapped in at the name is never followed; the runtime lock is retired while held, and the directory is then removed nonrecursively, so whatever a new holder puts in it after the release stays.
- 2026-12-14: gofmt of the round 41 N1/N4 tests.
- 2026-12-14: Round 41 N14 (fixed now): review_reap_round37_linux_test.go was created and deleted within this spec's range, so it has no net change; its removed declaration (round 39 Z10) made artifact-check --strict fail with action-mismatch, and without it the strict check and lint-spec pass.
- 2026-12-14 — batch round 42, reclaims L1, L2 and L4: the aside's record carries a header, the original path and the administrative directory Git keeps for it, which must be the one this repository holds for the aside, in a private directory that is no link; a checkout restored once the aside was emptied, right before git worktree remove, gets its registration back; the emptied runtime aside goes only as the directory verified, by rmdir. Tests in cleanup_round40_test.go and housekeeping_round41_unix_test.go.
- 2026-12-14 — batch round 42, reclaims L14 (follow-up fixed now): when Git moved a registration aside and the check cannot confirm it, the private record of the original path stays and the error says how to repair it. Test TestAnUnconfirmedMoveKeepsTheOriginalPath.
- 2026-12-14: round 43: Q1 and Q2 fixed; original is fenced by an own file from the last look until Git is done, and the private directories are emptied through pinned handles
- 2026-12-14: round 44: V1 (said), V2, V3, V4 and V20 fixed
- 2026-12-14: round 45: A2 a fence is locked by the cleanup that holds it, and a recovery leaves a held fence; A3 the private directory emptied is the one made and its record goes only while it is the one written; A4 a fence is recovered through its parent pinned, never a link; mutants a2, a3a, a3b and a4 killed
- 2026-12-15: round 45: A1 recorded under Accepted limits (L1), per the ADR local-disk-operations-trust-the-same-user, decided by the maintainer
- 2026-12-14: o teste N4 passa a usar um worktree de runtime do motor, que um registro posto de lado precisa nomear desde a correção V20 da rodada 44; pacote internal/cli inteiro passou.
- 2026-12-14: rodada 45, A2/A3/A4.
- 2026-12-15: ADR de modelo de ameaça decidida pelo mantenedor; A1 em Accepted limits L1.
- 2026-12-15: rodada 46 F1 (L1 selada no formato 'Aceito porque') e F2 (LockFileEx no Windows; o teste A2 deixa de pular o Windows); compilação de teste windows ok, execução no Windows não observada
- 2026-12-15: rodada 46 F9 (vale a maior retenção entre coletor e projeto dono; dono ilegível mantém) e F16 (cleanup e doctor sem idade quando a retenção não se lê); mutantes f9a/f9b mortos; f16d (fiação do doctor) sobreviveu: coberto só pelo teste de pacote da retenção ilimitada

### Follow-ups
- [open] Round 33 N9: a package calling delegation through Go without a literal Git command bypasses the coverage test, waits because it is a heuristic over the tests' own sources, and a producer fixture to exercise it is test-of-tests work with little to protect beyond the isolation the suites already have (owner:@pose-maintainers crit:medium review:2027-01-31)
