---
slug: pose-review-batch-prepare-reuses-and-parallelizes
status: done
created_at: 2026-12-11
completed_at: 2026-12-14
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
delivers: capability:review-batch-prepare-reuse
---

# Spec: O prepare do batch reaproveita a validação, indexa uma vez e sela num só processo

## 1. Intent

### Goal

`pose review batch prepare` deixa de refazer o que já sabe. A validação carrega (`--carry`) os módulos que a mudança desde a última validação inteira não tocou; o índice é regenerado uma vez, e não duas; os selos rodam num só processo, que lê o catálogo de specs, o índice de integridade e os cabeçalhos dos bundles uma vez para todos.

### Business value

A rodada 28 levou 22 minutos no prepare: 427 s de validação inteira, duas regenerações do índice (~3 min cada numa árvore nova) e 31 selos de ~15 s, um processo por selo. O usuário pediu, em 2026-12-11, as três otimizações.

### Constraints

O resultado do batch continua sendo um resultado canônico com `material_clean`, `git_head` no head do batch e a mesma matriz; quando o carry não se aplica (outra matriz, outro motor, motor sujo, sem `results_path`), a validação roda inteira como antes. Nenhum selo passa a ser gravado fora do guard de governança.

### Non-goals

Selos simultâneos: o guard de escrita de governança admite um selo por projeto de cada vez e recusa o segundo (`governance-write-guard-busy`); relaxá-lo é outra decisão. Mudar o que um selo verifica.

## 2. Requirements

- R1: Uma validação inteira (sem filtro de módulo, stack, workspace ou intervalo), limpa e não cancelada é guardada no diretório Git comum (`pose-validations/`), as 8 mais novas; o prepare semeia o `results_path` do worktree com a guardada no mesmo modo cujo head é o ancestral mais próximo do head do batch e valida com `--carry`. Um head que não é ancestral (outro branch, ou à frente do HEAD) nunca semeia.
- R2: O prepare commita os resultados da validação e regenera o índice uma única vez, a partir desse commit.
- R3: Os selos do prepare rodam no processo do prepare, um depois do outro, e são gravados na ordem dos escopos; a recusa por falta da execução implementadora continua parando a preparação inteira.

## 3. Technical Plan

`keepValidationForCarry` e `seedValidationCarry` em `validate.go`; o prepare chama a semente quando a policy declara `results_path`. O laço de índice duplo vira commit dos resultados + um `pose index` + commit. `sealInBatch` chama `Store.SealReviewBundleLead` direto e devolve código e saída no formato de `pose review bundle --seal`.

### Artifacts
- created: .pose/specs/2026-12-11-pose-review-batch-prepare-reuses-and-parallelizes.md
- modified: pose-mcp/internal/cli/validate.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_batch_test.go
- created: pose-mcp/internal/cli/validate_carry_cache_test.go
- created: .pose/starts/pose-review-batch-prepare-reuses-and-parallelizes.json
- created: pose-mcp/internal/cli/validate_carry_cache_round30_unix_test.go
- modified: pose-mcp/internal/cli/review_batch_parallel_round31_test.go
- created: pose-mcp/internal/cli/validate_carry_base_round31_test.go
- created: pose-mcp/internal/cli/validate_carry_cache_round31_test.go
- modified: pose-mcp/internal/pose/relocation_journal.go
- created: pose-mcp/internal/cli/validate_prefix_round32_test.go
- created: pose-mcp/internal/cli/git_common_dir_round33_unix_test.go
- created: pose-mcp/internal/cli/validate_carry_round34_test.go
- modified: pose-mcp/internal/cli/validate_carry.go
- created: pose-mcp/internal/cli/validate_carry_round36_test.go

### Delivery targets
- capability:review-batch-prepare-reuse module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_batch.go

## 4. Tasks

- [x] Cache de validações inteiras e semente do carry no prepare (R1)
- [x] Um índice só (R2)
- [x] Selos no processo do prepare (R3)

## 5. Decisions
- D1: O cache fica no diretório Git comum, não em `.pose/`: é compartilhado pelos worktrees do batch, nunca é commitado e some com o clone.
- D2: Os selos não rodam em paralelo. Medido em 2026-12-11: o segundo selo simultâneo é recusado pelo guard de governança, que cobre o selo inteiro. No mesmo processo, metade do custo de um selo (ler os cabeçalhos de todos os bundles) fica memoizada: o primeiro selo leva ~7,7 s e os seguintes ~3,5 s, contra ~9 s por processo separado.
- D3: O selo no processo não registra a linha de uso por comando que `pose review bundle --seal` registraria; o evento `review.bundle.sealed` do journal de atividade continua emitido pelo store.

## 6. Validation

### Strategy
Testes do cache (ancestral mais próximo, modo, head fora da história, poda, caminho inseguro) com mutações; o teste do batch prova a ordem dos commits e que a validação do batch fica guardada; o teste de prepare com `results_path` prova o carry.

### Requirement trace
- R1 [satisfied] test:TestAKeptValidationSeedsTheCarryOfADescendant
- R2 [satisfied] test:TestTheEngineRunsAReviewBatch
- R3 [satisfied] test:TestTheEngineRunsAReviewBatch

## 7. Final Report

### Delivered scope
O cache de validações inteiras no diretório Git comum e a semente do carry no prepare; um único `pose index` depois do commit dos resultados; os selos do prepare no próprio processo, em ordem.

### Execution log
- 2026-12-11: spec aberta a pedido do usuário depois da medição do prepare da rodada 28.
- 2026-12-11: Validation cache with carry seeding, a single index, in-process seals; tests and mutations.
- 2026-12-12: Round 29 SealComment.
- 2026-12-12: Round 29 CarrySignal: the hint promised a carry validate may refuse; the prepare test now reads carry.used from the batch results.
- 2026-12-12: Round 30 N1: the seed is published as validate publishes its results, the delivery policy read again under the governance guard and the file replaced whole, never written through a link. N2: a kept run is published whole into the cache through PublishIn, so concurrent writers never mix JSON. N3: a cache entry is named by a full commit id and a mode, and its payload must record that head and mode. N4: the cache is opened as a root; an entry is read only when it is a regular file, bounded, without blocking on a FIFO, and only names the cache owns are pruned. N6: a results path outside the administrative records is not seeded, since the seed would make the material unclean before the validation reads it. The seed test now writes the delivery policy it publishes under. Test TestTheCarryCacheAndSeedStayInTheirFiles; a mutation fails N1, N3, N4 pruning and N6 (the regular-file check of N4 is a second layer under the non-blocking open, whose mutation survives alone).
- 2026-12-12: Round 31 Stop3: runBatchSeals checks each result and returns after a seal without the implementing execution, so a fatal first result makes one call. Test TestAFatalSealStopsTheOtherSeals (mutation: FAIL).
- 2026-12-12: Round 31 Base3: seedValidationCarry sorts every applicable kept run by distance and seeds from the first that reads, so a malformed or foreign nearer entry no longer empties the seed. Test TestAnUnreadableNearerRunGivesWayToTheNextOne (mutation: FAIL).
- 2026-12-12: Round 31 Root3, Dir3 and Prune3: a project below the Git top keeps its runs in a directory keyed by its path from the top (git rev-parse --show-prefix), so sub/ never seeds the top; each cache directory opened must be the one Lstat checked (os.SameFile), refusing a link swapped in between; and publication with retention runs under the pose-validations.lock beside the cache (posemodel.LockFileAt), so a keep never prunes the entry another keep republished. Tests in validate_carry_cache_round31_test.go (mutations: FAIL).
- 2026-12-13: Round 32 Hook4 (follow-up triaged fix): sealInBatch no longer checks a batchSealer hook no test sets; the batchSeal variable remains the one seam the fatal-stop test replaces.
- 2026-12-13: Round 32 Proof4 (follow-up triaged fix): TestAPrepareKeepsAResumableRunUnlessToldOtherwise reads the results the batch committed, not the working copy, and requires at least one check carried from the kept validation; the fixture gains a module the matrix checks, since without one carry.used held with nothing carried (the stricter assertion failed on the old fixture).
- 2026-12-13: Round 32 blockers Prefix4, Distance4, Base4 and Claim4: the validation cache key strips only Git's line terminator from --show-prefix, so a directory named with spaces never shares the top-level key (Prefix4, TestASpacedPrefixKeepsItsOwnKey); candidates are ranked by the shortest parent path from HEAD, so at a merge the parent outranks a grandparent on a long side (Distance4); a kept run that is not of the current schema, filtered, cancelled or unclean gives way to the next candidate instead of being published as a seed the carry refuses (Base4); fixtures keep whole runs, and TestTheSeedIsTheNearestWholeRunByParentPath covers both (mutations: FAIL); the Artifacts list declares review_batch_parallel_round31_test.go as modified, since another spec created it (Claim4).
- 2026-12-13: Round 33 Common5: the validation cache and batch record directories strip only Git's line ending, so a separate Git directory named 'repo.git ' is not mapped to a sibling 'repo.git'. Test TestACommonDirectoryEndingInASpaceIsKept; mutation restoring TrimSpace fails.
- 2026-12-13: Round 33 Whole5 (medium, fixed on merit): a kept validation run is a seed only when it also records its matrix digest, engine version, a parseable generation time and its checks, as its producer always writes them; a nearer object without them gives way to the next whole run instead of ending the search with a seed the carry refuses. TestTheSeedIsTheNearestWholeRunByParentPath extended, carry cache fixtures record the producer's fields; mutation of both conditions fails.
- 2026-12-13: The round 31 Base3 fixture keeps a run with the fields keptRunWhole requires since Whole5 (7a659cdb3); the full suite in verify_push had caught the stale fixture. Carry tests pass.
- 2026-12-13: Batch round 34: N601 (a kept run with a repeated or empty check id is not whole, so the seed search goes on to the farther whole run), N602 (gitOutputLine strips the CR only on Windows, so a common directory ending in a carriage return never aliases its sibling).
- 2026-12-13: Batch round 35: N701 (a prior check record is carried only with an outcome the engine writes and the severity the matrix declares now; otherwise its module runs again) and N706 (the prune keeps the entry just published, then orders by time and, on a tie, by the time the run records).
- 2026-12-13: Batch round 36 prepare: N808 the cache keeps each run without any check's output (an inherited value a passing check prints never reaches it) in an owner-only file; N807 a run whose kept form exceeds the reader's bound is not kept, so it never takes a slot; N801 the publication order is kept under the cache lock beside it (bounded, 64 names) and ranks the newest eight before mod time and recorded time, tested over consecutive prunes with tied times.
- 2026-12-14: Batch round 37 prepare N901: the publication order file is per project cache (the root's beside the lock, a nested project's under its prefix key), so a nested project's keep never reorders the root's entries; tested with interleaved root and sub keeps. N902: readKeptValidation strips every check's output, so a cache file an earlier engine kept with output never reaches the seed or a later commit; tested with a legacy synthetic marker. Mutants killed.
- 2026-12-14: Batch round 37 follow-up prepare N908, fixed on merit: Windows reports only 0666 or 0444 for regular files, so the owner-only mode assertion is skipped there (access is its ACLs'); cross-vetted, not run on Windows.
