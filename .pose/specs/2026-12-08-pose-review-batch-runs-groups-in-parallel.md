---
slug: pose-review-batch-runs-groups-in-parallel
status: done
created_at: 2026-12-08
completed_at: 2026-12-14
supersedes:
depends_on: pose-review-batch-runs-and-closes
remediates:
priority: 3
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:review-batch-parallel-groups
---

# Spec: O lote de revisão pode revisar grupos em paralelo, por configuração

## 1. Intent

### Goal

`pose review batch run` revisa até N grupos ao mesmo tempo, com N vindo de uma configuração do projeto (`pose settings`). O padrão continua sendo um grupo por vez.

### Business value

Os scripts que o motor substituiu revisavam três grupos simultâneos: um lote de 40 specs terminava em uma fração do tempo. Quem tem cota folgada no agente revisor quer esse adiantamento; quem tem uma licença básica quer a sequência, porque grupos simultâneos esgotam a cota mais cedo e param juntos no limite.

### Constraints

O padrão (1) mantém o comportamento atual. As conclusões, os commits de registros e os closes continuam em série, na ordem dos grupos: só o despacho dos agentes é paralelo. Um limite de uso em qualquer grupo impede que outro grupo comece; os que já rodam terminam ou param no limite deles. O paralelismo não muda o brief: cada grupo renderiza a mesma versão que renderizaria em série (a partir de `review-brief/18`, spec pose-review-brief-18-names-the-refusal-cause).

### Non-goals

Paralelizar membros dentro de um grupo (um grupo é uma sessão do agente). Escolher N automaticamente pela cota do agente.

## 2. Requirements

- R1: Uma configuração `review.batch_parallel_groups` (inteiro ≥ 1, padrão 1) é registrada em `pose settings`; `pose review batch run --parallel <n>` a sobrepõe numa execução, sem passar do teto que a configuração declara.
- R2: Com N > 1, o run despacha até N grupos pendentes ao mesmo tempo; cada grupo que termina libera a vaga para o próximo.
- R3: Conclusões, commits sob o trailer do lote, closes e a gravação do registro do lote acontecem em série, um grupo por vez, depois que o despacho do grupo termina; o registro do lote nunca é gravado por dois grupos ao mesmo tempo.
- R4: Um grupo que para no limite de uso impede que novos grupos comecem; o run espera os grupos em andamento, assenta o que concluíram e para com o horário de liberação.
- R5: `pose review batch status` mostra os grupos em andamento e o paralelismo em uso.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-review-batch-runs-groups-in-parallel.md
- created: pose-mcp/internal/cli/review_batch_parallel.go
- created: pose-mcp/internal/cli/review_batch_parallel_test.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/pose/parallel_specs.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: docs-site/docs/cli.md
- modified: pose-mcp/internal/pose/engine_reads_raw_history_test.go
- modified: pose-mcp/internal/cli/review_batch_test.go
- created: pose-mcp/internal/cli/review_batch_parallel_setting_problem_test.go
- modified: pose-mcp/internal/cli/proc_unix.go
- modified: pose-mcp/internal/cli/proc_windows.go
- created: pose-mcp/internal/cli/review_batch_parallel_stop_unix_test.go
- created: pose-mcp/internal/cli/review_batch_records_of_runs_test.go
- created: pose-mcp/internal/cli/proc_batch_linux.go
- created: pose-mcp/internal/cli/proc_batch_other.go
- created: pose-mcp/internal/cli/review_batch_children_linux_test.go
- modified: pose-mcp/internal/pose/review_dispatch_unix.go
- created: pose-mcp/internal/pose/review_dispatch_lifetime_linux.go
- created: pose-mcp/internal/pose/review_dispatch_lifetime_other.go
- created: pose-mcp/internal/cli/review_batch_round3_status_test.go
- created: pose-mcp/internal/cli/review_batch_children_round30_linux_test.go
- modified: pose-mcp/internal/cli/close_commit.go
- created: pose-mcp/internal/cli/proc_descendants_round32_linux_test.go
- created: pose-mcp/internal/cli/batch_child_gate_round32_test.go
- modified: pose-mcp/internal/cli/cli.go
- created: pose-mcp/internal/pose/review_batch_hold.go
- created: pose-mcp/internal/pose/review_batch_hold_linux.go
- created: pose-mcp/internal/pose/review_batch_hold_other.go
- created: pose-mcp/internal/pose/review_batch_hold_round32_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- created: pose-mcp/internal/cli/proc_kill_round33_linux_test.go
- created: pose-mcp/internal/cli/batch_child_hold_round33_linux_test.go
- modified: pose-mcp/internal/pose/review_shim.go
- modified: pose-mcp/internal/pose/review_shim_linux.go
- created: pose-mcp/internal/pose/review_shim_gate_round33_linux_test.go
- created: pose-mcp/internal/cli/review_batch_parallel_round33_test.go
- created: pose-mcp/internal/cli/review_batch_parallel_round34_test.go
- created: pose-mcp/internal/cli/review_batch_children_round34_linux_test.go
- created: pose-mcp/internal/cli/review_batch_parallel_round35_test.go
- created: pose-mcp/internal/pose/review_batch_hold_round36_test.go
- created: pose-mcp/internal/cli/review_batch_parallel_round37_unix_test.go
- created: pose-mcp/internal/pose/review_shim_round37_linux_test.go
- created: pose-mcp/internal/cli/review_batch_parallel_round38_linux_test.go
- created: pose-mcp/internal/pose/review_batch_hold_round39_linux_test.go
- modified: pose-mcp/internal/pose/housekeeping.go
- created: pose-mcp/internal/cli/review_batch_parallel_round39_linux_test.go
- created: pose-mcp/internal/pose/review_batch_records.go
- created: pose-mcp/internal/pose/review_batch_records_round40_test.go
- created: pose-mcp/internal/pose/review_batch_records_round40_unix_test.go
- created: pose-mcp/internal/cli/review_batch_parallel_round40_test.go
- created: pose-mcp/internal/pose/review_batch_hold_round41_unix_test.go

### Delivery targets
- capability:review-batch-parallel-groups module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_closeout.go

## 4. Tasks

- [x] Configuração e flag (R1)
- [x] Despacho paralelo com assentamento em série (R2, R3)
- [x] Parada no limite (R4)
- [x] Status (R5)

## 5. Decisions
- D1: Segue a ADR `engine-runs-the-review-batch`; os scripts anteriores provaram que despachos simultâneos no mesmo clone são suportados pelo motor (rodadas 4 a 13).
- D2: O teto vem da configuração, como `work.max_parallel_specs`: a flag não passa dele, para que um projeto com cota curta não seja esgotado por engano.
- D3 (rodada 28, Round3Ownership): o lote mantém a posse dos filhos até um encerramento verificado. No Linux, cada filho e cada adaptador recebem o sinal de morte do pai, de modo que uma saída forçada do comando os encerra; ao fim da carência, os descendentes do filho são lidos antes de ele morrer e cada um é morto com seu grupo, com o fim verificado. Cada filho em execução fica registrado ao lado do lock do lote (com o instante de início do pid), e um sobrevivente continua registrado: o `run` seguinte recusa enquanto algum registrado estiver vivo, em vez de limpar `Running` e assentar sobre trabalho em curso. Fora do Linux vale o comportamento anterior (grupo do filho), conforme a ADR de guardrails.

## 6. Validation

### Strategy
O agendador é provado com um despacho substituto que registra início e fim de três grupos: com N = 2 no máximo dois se sobrepõem, com N = 1 nenhum, com N = 3 os três; um limite no primeiro grupo impede o terceiro de começar. O lote de fixture roda com N = 2 pelo binário `pose` real como processo filho e assenta igual ao run em série. Mutações do teto de vagas, da parada no limite e do teto da configuração reprovam os testes.

### Requirement trace
- R1 [satisfied] test:TestTheBatchParallelismIsBoundedByTheSetting
- R2 [satisfied] test:TestBatchGroupsAreDispatchedUpToTheParallelism
- R3 [satisfied] test:TestAParallelBatchRunSettlesAsTheSerialOne
- R4 [satisfied] test:TestBatchGroupsAreDispatchedUpToTheParallelism
- R5 [satisfied] test:TestAParallelBatchRunSettlesAsTheSerialOne

## 7. Final Report

### Delivered scope

2026-12-11 (rodada 27, N6): uma falha ao gravar o registro do lote enquanto outro despacho rodava era ignorada, e uma gravação posterior bem-sucedida a escondia. Agora a primeira falha para a admissão, os despachos em curso terminam e o passe devolve o erro. N4 (diagnóstico da configuração) e N5 (ledger ilegível distinto de limite) já estavam resolvidos na rodada 26. TestAFailedIntermediateSaveIsReported, com -race; a mutação reprova.

2026-12-11 (rodada 27, N3): depois de um passe paralelo, o primeiro membro assentado varria para o seu commit os registros de todos os grupos, e R3 pede commits de registros um grupo por vez, na ordem dos grupos. O commit de registros de um membro passa a levar só os registros dos seus runs: nomeados pelo run, pelo bundle, pelo run que ele continua, ou que citam o run no conteúdo (atestado, resultado de tentativa, com o diretório da tentativa inteiro). O que nenhum run nomeia vai num commit único depois dos grupos, ou depois de cada grupo no modo serial. TestAMembersRecordsAreItsRunsOnly e TestAMembersRecordCommitLeavesTheOtherGroups; tirar o filtro ou a leitura do conteúdo reprova.

2026-12-11 (rodada 27, N2): o dreno não bloqueante rodava só logo após receber um fim; um despacho que terminava no limite enquanto o coordenador tratava e gravava o resultado anterior não era visto, e o próximo grupo começava. A admissão de cada grupo agora absorve antes todo despacho já terminado e reavalia o limite. TestALimitReachedDuringPublicationKeepsTheSlotEmpty (atraso depois do tratamento e da gravação, não antes do dreno); tirar a absorção na admissão reprova; os testes paralelos passam com -race.

2026-12-11 (rodada 27, N1 high): parar uma passada paralela matava só o grupo do processo pose filho, e o adaptador de revisão, que roda num grupo próprio, continuava. Agora cada filho recebe SIGTERM no grupo (o delegate cancela o contexto e mata o grupo do adaptador) e, depois de batchChildGrace (20 s), o grupo de quem não terminou é morto. TestStoppingAPassLetsEachChildEndItsDescendants: um filho que limpa ao receber TERM deixa o marcador; um que ignora TERM é morto depois da graça; trocar o TERM por KILL reprova.

2026-12-11 (rodada 26, rejulgamento por mérito): F07 um valor inválido ou ilegível de review.batch_parallel_groups vira hint com o problema e o recuo para um grupo (batchParallelismOf, TestAnInvalidParallelismSettingIsReported); F08 um ledger ilegível ainda para a passada, mas o hint nomeia o erro de leitura em vez de uma cota.

2026-12-11 (rodada 26): F03 — a passada recebe todos os despachos já terminados antes de preencher uma vaga, então um limite já alcançado impede o próximo grupo (TestALimitAlreadyReachedKeepsTheFreedSlotEmpty, mutação morta). F06 — --parallel acima do teto é recusado antes de qualquer close ou retomada (TestAParallelismAboveTheCeilingIsRefusedBeforeAnyStep, mutação de reordenação morta). F04 — o run serial grava parallel=1 e o grupo em andamento (mesmo teste). F02 e N34 de pose-review-resumes-an-unengaged-session — uma passada parada por limite não dispara a recursão dos nudges; os nudges esperam o próximo run. F05 reclassificado como follow-up: os registros de outro grupo entram num commit cuja mensagem nomeia o grupo assentado, mas todos levam o trailer do lote e nenhum é perdido; não quebra R3.

2026-12-11 (rodada 26, F01, high): um sinal que encerrava só o processo pai do lote deixava os filhos despachando grupos e liberava o lock. A passada paralela passa a capturar SIGINT e SIGTERM: nada mais começa, o grupo de processos de cada filho é encerrado, e a passada espera todos saírem antes de devolver o controle. Um SIGKILL no pai não pode ser capturado e continua deixando os filhos órfãos; fica como limite, porque o run interrompido de cada um é retomável. Coberto em TestASignalStopsTheParallelChildren, com duas mutações.

2026-12-10: o guard `TestEngineStartsGitOnlyThroughTheRawReader` reprovou o verify_push. `batchChildStep` inicia um programa que o código não nomeia, e agora está declarado como este binário, um por grupo despachado.
2026-12-10: implementado a pedido do usuário, que liberou o paralelismo depois da mudança de licença do Codex (limites maiores, sem janela de 5 h). Foram entregues a configuração `review.batch_parallel_groups` (padrão 1) e a flag `--parallel` em `review batch run`, que só reduz o valor. O run prepara todos os grupos antes de despachar, despacha até N em processos `pose` próprios no worktree do lote, porque o despacho em processo muda o diretório de trabalho, e assenta em série na ordem dos grupos depois que os despachos terminam. Assim nenhum commit do lote cai no worktree enquanto um despacho escreve nele. Um limite de uso impede novos grupos de começar, e o registro do lote mostra `parallel` e `running`. O caminho com N = 1 continua o mesmo de antes, despacho em processo e grupo a grupo.

### Execution log
- 2026-12-11: Round 28 Round3Ownership: parent-death signal for children and adapters, descendant walk before the kill with verified end, child records beside the batch lock, and a run that refuses while a recorded child lives.
- 2026-12-12: Round 28 Round3Admission: a limit absorbed while an admission is saved withdraws it before launch. Round3UnreadableResult: a missing or truncated group report reads the ledger for a usage limit since the dispatch started, and an unreadable ledger stops admission. Round3RetryRecords: a member's retried run is committed with its records. Round3Close: approvals left open by later members' records are closed once the pass's records are committed. Round3ResetAdvice: the advice is the latest future reset. Round3StaleStatus: status shows groups as running only while a batch command holds the lock. Timing tests now let g1 end after both admissions.
- 2026-12-12: Round 28 Round3Admission: g1's limit can arrive while g2's admission is saved, and g2 is then withdrawn; the R4 assertion only requires that g3 never starts.
- 2026-12-12: Round 28 Round3BoundedRead: the record matcher opens each candidate without following a link, bounded at 4 MiB, and a record whose owner cannot be told stops the commit with its name. Round3CeilingDiagnostic: --parallel above a fallback ceiling says the setting problem that made it the fallback.
- 2026-12-12: Round 30 Join5: the signal watcher is joined before the child registry is reset and the batch lock released, so a stop under way finishes recording survivors first (no dedicated test: the window is a race between two goroutines). Registry5: a pass that cannot locate its child records dispatches nothing; a child whose record cannot be written is stopped before it works; a record that cannot be read, or that names another pid, refuses the run instead of being deleted; /proc data that cannot be read is not taken for death. Finish5: finish, abandon included, checks for live recorded children before it changes anything. Kill5: after the grace, a descendant is killed only while it is the life the snapshot read, and its process group only when every member of the group is owned. Tests TestOnlyOwnedProcessesAreKilled and TestFinishWaitsForRecordedChildren; a mutation fails Kill5's group ownership, Registry5 and Finish5 (Kill5's identity check is doubled before the kill, so its mutation survives alone).
- 2026-12-13: Round 31 Read6 (follow-up triaged fix): the batch's record split decodes no JSON record past the 4 MiB bound its owner match reads; a larger regular record under the 64 MiB ceiling stays a candidate the match keeps by its run's name or reports as unresolved, as before. Test TestTheBatchSplitDoesNotDecodeAnOversizedRecord (mutation: FAIL).
- 2026-12-13: Round 32 N10 (follow-up triaged fix): commitRecordsUnder no longer runs the 64 MiB split before the 4 MiB one when it commits a member's runs, so no oversized record is decoded first. Test TestAMembersRecordCommitDoesNotDecodeAnOversizedRecord (mutation: FAIL).
- 2026-12-13: Round 32 N11 (follow-up triaged fix): the parallel batch groups paragraph says the upfront preparation and the subprocess dispatches are the parallel run's, and that with one group at a time (the default) each group is prepared, dispatched, concluded and committed before the next; in English and Portuguese and the scaffold copies.
- 2026-12-13: Round 32 blocker N3: the descendant scan returns each process with the start time read in the same pass as its parent link; the kill, the survivor wait and the survivor record use that start, never one read later, so a PID reused before the kill is not signalled nor recorded; a process group with a member whose record cannot be read is not owned, and is not signalled (TestTheDescendantScanBindsEachLife, mutation: FAIL; the unreadable-member path has no dedicated test).
- 2026-12-13: Round 32 N3 follow-up: the test committed in 89c674fb3 did not build (a cleanup line was cut while it was edited); it now runs its child in a process group of its own and kills that group, without pkill. Test passes; mutation of the scan's start: FAIL.
- 2026-12-13: Round 32 blocker N2: a batch child is started with a gate descriptor and waits on it before any work; its pass writes the byte only after the child's record is written and the child is held in the registry, and a pass that dies or fails to record it closes the gate unopened, so the child ends without doing work no record shows (awaitBatchChildGate, TestABatchChildWaitsForItsRegistration, mutation: FAIL; the batch and parallel tests pass). Windows passes no extra descriptor, so there the record still precedes the registration without the gate. The unresolved-marker part of the finding is not changed.
- 2026-12-13: Round 32 blocker runs N1: a dispatch a batch runs records its review process, the shim with the adapter under it, in the batch's children directory, with its PID and start, from its start until it was waited for; the batch passes the directory to its children and the dispatch strips it from the reviewer's environment. A recovery that finds the dispatcher dead therefore still sees the shim while it reaps, and refuses to settle over it (holdBatchReviewProcess, TestABatchDispatchHoldsItsReviewProcess, mutation: FAIL; no end-to-end test of a lost dispatcher).
- 2026-12-13: Round 32 runs N12 (medium, taken on its merit: it guards the review record file contract): a record past the 4 MiB owner-match bound, kept by its run's name and not decoded before the match (N10), is decoded after it, in a stream bounded by the 64 MiB ceiling, before it is committed: it must be one JSON object, with its identifier field where its name prefix has one, as every other record; otherwise the member's record commit stops and names it (oversizedReviewRecordValid, TestAnOversizedRecordIsValidatedBeforeItsCommit, mutation: FAIL).
- 2026-12-13: Round 33 N3: killOwnedProcess opens a pidfd, checks the start time after it and signals through it, so a reused pid is never signalled; the numeric group kill is gone, since membership can change between any check and it, and each descendant is signalled on its own. Test TestAnOwnedProcessIsKilledAloneNotItsGroup; mutation re-adding the group kill fails.
- 2026-12-13: Round 33 N2: before a stopped child is killed its record is rewritten to list the descendants scanned, and done keeps it; it is removed only once recordSurvivors verifies them ended. A later run treats the record as live while any listed descendant runs, so a survivor that cannot be recorded still blocks recovery. Test TestAKilledChildsRecordStandsWhileADescendantRuns; two mutations fail.
- 2026-12-13: Round 33 runs N1: holdBatchReviewProcess returns an error when the run cannot be recorded; the dispatch admits a started run by registering it, then opens a gate pipe (fd 4, POSE_REVIEW_SHIM_GATE) the shim waits on before starting the adapter; a run that cannot be registered closes the gate unopened, is killed and fails, in the plain and the provenance paths. Tests TestTheShimWaitsForItsRegistrationGate and TestARunThatCannotBeRegisteredIsRefused; mutations fail.
- 2026-12-13: Round 33 N9 (medium, fixed on merit): when a dispatch that ended is absorbed after an admission was saved, the corrected running list is saved before the pass waits again, so status no longer shows the ended group running until another group ends. TestAnEndedGroupLeavesTheSavedRunningList; mutation fails.
- 2026-12-13: Round 33: the mediums of this scope not fixed in the round were judged on merit and recorded under ### Follow-ups, each with why it waits.
- 2026-12-13: Batch round 34: N1 (a child without a durable hold is not killed), N2 (a dispatch keeps its slot while the review shim it recorded runs), N3 (a parallel pass closes approvals after its records, in group order), N4 (a failed correction save stops admission), N5 (a child seen exited is reaped only after any stop signal).
- 2026-12-13: Batch round 35: Life10 (a child is marked exited before every reap, even when the wait without reaping fails, and a stop reads the child's end again under the reap lock before signalling), Slot10 (a children directory or record that cannot be read leaves the records, stops admission and fails the dispatch), Proof10 (a review shim writes a durable cleanup confirmation once every process of its run is verified ended; a dead shim without one keeps its record, stops admission, and a later run refuses until it is checked). Life10 has no dedicated test (a reap race).
- 2026-12-13: Batch round 35: Scan10 (a descendant scan that could not read a live process is incomplete, and the child is then not killed but left asked to stop, its record standing), Stop10 (a stop that left a child running releases the pass at once: the PID is said, the groups whose end was not received are reported left running, and the batch is saved), Order10 (after a parallel pass, approvals close by each dispatch's own pending members, never by a group's historical members). Order10 has no dedicated test.
- 2026-12-13: The round 34 N2 fixture recorded a shim that ended without the cleanup confirmation round 35 Proof10 requires of a dead shim, so the dispatch was taken as unresolved. The fixture's shim now writes its confirmation as it ends.
- 2026-12-13: Batch round 36: Unresolved11 (a pass whose dispatch left processes it could not verify ended returns errBatchUnresolved after draining, so nothing is settled, committed or closed over them), Release11 (a shim's hold is removed only with its cleanup confirmation), Reuse11 (the confirmation names the shim's start time and goes with the hold; one of another life of the PID proves nothing), Wait11 (only an exit the no-reap wait saw is marked, and a marked child's reap is awaited within the grace), Publish11 (child records and holds are published through a staged rename, and the readers take only .json records). Wait11 and Publish11 have no dedicated test; Wait11's non-Linux path was cross-compiled only.
- 2026-12-13: Batch round 36 follow-up Scan11 (fixed on merit): when a process's stat cannot be read, the scan stays complete only if its /proc entry is proven absent; any other Lstat failure marks the scan incomplete, so stopAll does not kill the supervisor without inventorying a possibly live descendant. No dedicated test (an Lstat failure other than absence is not reproducible without privileges).
- 2026-12-14: Batch round 37 runs Darwin12: records carry shim, and only a shim's record waits for its cleaned confirmation (hold release, awaitLeftProcesses, liveBatchChildren), so a direct adapter as on Darwin leaves no permanent hold. Start12: a shim whose adapter cannot start verifies its empty subtree and confirms, so the launch failure frees its slot. Proof12: a survivor that already has its own record (a shim's) keeps it rather than a PID/start-only one. Signal12: where the wait cannot leave the child unreaped (other Unix, failed waitid) the stop signals the child through its process handle only, never the numeric group. Each tested on Linux, mutants killed; Darwin not run (cross-vet only).
- 2026-12-14: Batch round 37 follow-up runs Identity12, fixed on merit: BatchShimCleanedFor requires a nonempty start, so an old marker without one never confirms a reused pid when both start lookups fail; the round 34 fixture now records the real start. Tested; mutant killed.
- 2026-12-14: Batch round 38 runs Legacy13 (regression of f9aeda568): the shim field is written always and read as optional; a dispatch record without it, from an engine before it, still needs the shim's confirmation on Linux. Hold13: a survivor never replaces an existing or unreadable record. Tree13: where the wait cannot leave the child unreaped, the forced stop kills it through its handle, signals no descendant and leaves it recorded. Snapshot13: once a listing removed an ended dispatch's record, the records are listed again until none is removed, so a hold published after the listing is found. Each tested on Linux; mutants killed.
- 2026-12-14: Round 39 N141: a hold is published without replacing a record; an earlier life of the PID is removed only when it is another start and, for a shim, confirmed cleaned, else the run is refused; a release removes only its own life's record and confirmation. N142: an ended record that cannot be removed is an error, not another listing.
- 2026-12-14: Round 39 N146 and N147 (follow-ups fixed now): a child record is read as a bounded regular file opened without waiting on a FIFO; a forced stop that leaves a child unconfirmed says its end was not confirmed and its record stands, never that it was not killed.
- 2026-12-14: Round 40 N151, N152, N153 and N158: every publication, retirement and removal of a batch child record takes the lock beside the records directory; a record is replaced only by its own life and removed only while it names the life judged, with that life's confirmation, so a dispatcher reusing a dead unconfirmed shim's PID is refused and a release never takes a later life's hold; writer and reader share one 1 MiB bound; hold release and collision read the record bounded, as a regular file.
- 2026-12-14: Round 40 follow-ups fixed now: N157, the bare signal error no longer claims the children stopped, which only a confirmed stop says, and the unconfirmed stop says how to resume; N159, an ended review process whose record cannot be removed leaves its dispatch's slot unresolved, said; the proof-before-hold order was fixed with N152 in a73a77c79.
- 2026-12-14: Round 40 N151-N158 regression found by the package run: the record lock created a missing children directory, so a dispatch whose batch is gone was registered instead of refused (round 32, runs N1); the lock now requires the directory to be there.
- 2026-12-14: Round 41 N161, N162 and N167: the shim stages its cleanup confirmation and renames it over the name, never opening a link or FIFO there; the confirmation is read through the checked handle, bounded and nonblocking, so a swapped FIFO never stalls the record lock holder; the slot cleanup takes a record only under its PID's own name, as the run's listing does.
- 2026-12-14 — batch round 42, runs N175 and N177 (follow-ups fixed now): a review record is read as the object judged at Lstat and opened without blocking; the results channel holds one slot per group, so a dispatch that ends after the pass stopped waiting never blocks on its send.
- 2026-12-14: round 43 follow-up N185 fixed: shim pipes closed on environment and draft-check setup failure

### Follow-ups
- [open] Round 33 N4: stderr blocked in Hint after drain lets another job finish at quota and the next one launch, waits because synchronizing completion publication with admission is a change to the scheduler's event loop that needs its own blocked-stderr fixture (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N5: truncated stdout leaves a durable limited run marked unstarted and its reset advice is lost, waits because recovering dispatch-bound runs before settlement needs the group report's run ids to survive truncation, a change to the child report format (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N6: with two independent approvals the first close can fail the clean check on later records while the last closes first, waits because queueing closes in group order after record commits reorders settlement, and a failed close already retries on the next run (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N7: a later 5 MiB transcript exceeds the first member's 4 MiB ownership read and aborts settlement, waits because using the authoritative run filenames alone for captures changes how settlement binds captures to members, which needs its own fixture (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N8: a free lock reports no running groups while registered children block recovery, waits because reporting pass and child identity with uncertainty needs the child registry in status, a status contract change (owner:@pose-maintainers crit:medium review:2027-01-31)
