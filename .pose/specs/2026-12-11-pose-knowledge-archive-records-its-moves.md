---
slug: pose-knowledge-archive-records-its-moves
status: in-progress        # draft | in-progress | done | superseded | abandoned; blocked = operational wait, not terminal
created_at: 2026-12-11
completed_at:        # stamped on the transition to status: done
supersedes:          # slug of the superseded spec (when applicable)
depends_on:          # prerequisites, inline list: other-spec, milestone:<roadmap>/<id>, roadmap:<slug>
remediates:          # optional explicit links: spec:slug@defect-fix, finding:rva-<16hex>/F1@revert (never inferred from depends_on)
priority:            # integer >= 0 (lower = higher priority); ordering preference, not a blocker
components: pose-mcp # optional, inline comma-separated list: modules/components touched (e.g. mcp-server, cli) — used by pose_list_specs' `components` filter
task_type: bugfix # optional: feature | bugfix | refactor — a key of taskTypes in .pose/policy/dor.json; selects the sections the Definition of Ready requires (default: defaultTaskType)
surface: minimal # optional: minimal | standard | full (default) — minimal drops Tasks and derivable report sections; `pose specs facts <slug>` derives them
delivers: capability:knowledge-archive-records-its-moves
---

# Spec: Arquivar conhecimento e relatórios registra o movimento

## 1. Intent

### Goal
`pose knowledge-housekeeping archive-expired` e `pose reports-housekeeping archive-stale` registram cada movimento no journal de realocação, e o expurgo mantém um arquivo arquivado para o qual o journal resolve um caminho registrado.

### Business value
Em 2026-12-11, o `knowledge-check --strict` do pose-dist reprovou com 18 entradas vencidas. A prévia do arquivamento moveria arquivos que bundles de revisão selados citam pelo caminho (por exemplo `rvb-74e332810598f825` cita uma decision log de 2026-08-13), sem entrada no journal: a verificação histórica desses bundles perderia os bytes. O expurgo apagaria de vez o que o arquivamento só tinha movido.

### Constraints
O journal e a resolução histórica são os de `pose-instance-relocation-journal`; um movimento que não pode ser registrado é desfeito, como no `spec-format`.

### Non-goals
Mudar os prazos de vencimento ou de expurgo.

## 2. Requirements

- R1: Arquivar um artefato vencido de `knowledge/` ou um relatório antigo de `reports/` registra o movimento no journal; o caminho antigo resolve para o arquivado; um registro que falha desfaz o movimento e a execução falha.
- R2: O expurgo de arquivados mantém, e reporta como `KEPT`, um arquivo que o journal nomeia como destino de um movimento; um journal ilegível mantém o arquivo.
- R3: Uma citação `knowledge:<slug>` de um artefato arquivado continua resolvendo no `knowledge-check`.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-11-pose-knowledge-archive-records-its-moves.md
- modified: pose-mcp/internal/cli/maintenance.go
- modified: pose-mcp/internal/cli/knowledge_usage.go
- created: pose-mcp/internal/cli/knowledge_archive_journal_test.go
- modified: pose-mcp/internal/cli/testdata/direct-print-sites.json
- created: pose-mcp/internal/cli/knowledge_archive_round31_test.go
- created: pose-mcp/internal/cli/knowledge_archive_moves_round31_test.go
- created: pose-mcp/internal/cli/knowledge_purge_round32_test.go
- modified: .pose/rules/knowledge-governance.md
- modified: pose-mcp/internal/scaffold/dist/.pose/rules/knowledge-governance.md
- modified: locales/pt-BR/.pose/rules/knowledge-governance.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/rules/knowledge-governance.md
- created: pose-mcp/internal/cli/knowledge_archive_round32_unix_test.go
- created: pose-mcp/internal/cli/knowledge_archive_round33_unix_test.go
- modified: pose-mcp/internal/pose/read_closure.go
- created: pose-mcp/internal/cli/knowledge_archive_round33_test.go
- removed: pose-mcp/internal/cli/archive_move_linux.go
- created: pose-mcp/internal/cli/archive_move_other.go
- created: pose-mcp/internal/cli/knowledge_archive_round34_linux_test.go
- modified: pose-mcp/internal/pose/relocation_journal.go
- created: pose-mcp/internal/cli/knowledge_archive_round36_test.go
- modified: pose-mcp/internal/pose/delivery_integrity.go
- created: pose-mcp/internal/cli/archive_move_fd.go
- created: pose-mcp/internal/cli/archive_rename_linux.go
- created: pose-mcp/internal/cli/archive_rename_darwin.go
- modified: pose-mcp/internal/cli/validate_carry_round36_test.go
- created: pose-mcp/internal/pose/delivery_removed_round39_test.go
- created: pose-mcp/internal/cli/archive_move_windows.go
- created: pose-mcp/internal/cli/knowledge_archive_round39_test.go
- created: pose-mcp/internal/cli/knowledge_archive_round39_unix_test.go
- created: pose-mcp/internal/cli/knowledge_archive_round39_fifo_unix_test.go
- created: pose-mcp/internal/cli/knowledge_archive_round40_unix_test.go
- created: pose-mcp/internal/cli/knowledge_purge_round40_test.go
- created: pose-mcp/internal/cli/knowledge_archive_round41_test.go
- created: pose-mcp/internal/cli/knowledge_archive_round42_test.go
- created: pose-mcp/internal/cli/knowledge_archive_round43_unix_test.go

### Delivery targets
- capability:knowledge-archive-records-its-moves module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 6. Validation

### Strategy
Um repositório de fixture arquiva uma nota vencida, resolve o caminho antigo pelo journal e expurga mantendo o arquivo; duas mutações (sem registro, sem a guarda do expurgo) reprovam o teste.

### Requirement trace
- R1 [satisfied] test:TestKnowledgeArchiveRecordsItsMoves
- R2 [satisfied] test:TestKnowledgeArchiveRecordsItsMoves
- R3 [satisfied] test:TestKnowledgeArchiveRecordsItsMoves

## 7. Final Report

### Execution log

- 2026-12-11: o arquivamento de knowledge e de reports registra cada movimento no journal (desfaz o movimento se o registro falha), e o expurgo mantém arquivos que o journal resolve. Achado ao preparar o arquivamento das 18 entradas vencidas do pose-dist.

- 2026-12-11: arquivar as 18 entradas vencidas fez o `knowledge-check --strict` reprovar a citação `knowledge:escalation-validate-native` de uma spec; o check passa a reconhecer os slugs arquivados (R3).
- 2026-12-12: Round 29 could not seal the spec: b6d0bd158 changed testdata/direct-print-sites.json without a claim.
- 2026-12-12: Round 30 seal refused the scope: pose-mcp/internal/cli changed without a delivery declaration.
- 2026-12-12: Round 31 Slug: archived artifacts are read with readFlatFrontmatter, as live ones are, so a quoted slug still matches knowledge:<slug>. Test TestAQuotedArchivedSlugStillResolves (mutation: FAIL).
- 2026-12-12: Round 31 Overwrite, Race, Escape and Chain: the archive move and its rollback are a link that fails on an occupied name then the source's removal, both through an os.Root of the project, so a linked archive directory takes nothing out and no prior archive is replaced; the move through its rollback and each purge's check through its removal run under one knowledge-archive lock; and the purge keeps a file the journal resolves a recorded path to through later moves, a directory hop included. Tests in knowledge_archive_moves_round31_test.go (mutations: FAIL).
- 2026-12-13: Round 32 N5, N6, N7, N9 (follow-ups triaged fix): a failed removal prints FAILED, not PURGED, and an unreadable relocation journal is said as such instead of as a resolution; the journal's chains are resolved once per journal content, not once per candidate; the archive lock lives in the Git-ignored instance cache, so a purge leaves the checkout clean; the knowledge-governance rule says the purge keeps, as KEPT, what the journal holds or cannot rule out, in both languages and the scaffold. Tests TestAPurgeSaysWhatReallyHappened, TestThePurgeResolvesTheJournalOncePerContent, TestTheArchiveLockLeavesTheCheckoutClean (mutations: FAIL).
- 2026-12-13: Round 32 N4 (follow-up triaged fix): the archive scan counts only regular files in a real archive directory, read without following a link or waiting on a FIFO and within 4 MiB, so an outside file cannot lend its slug to a citation and a FIFO cannot stall the check. Test TestAnArchivedLinkDoesNotResolveACitation (unix); the Lstat check and the bounded read are two layers: removing either alone is covered by the other, removing both FAILs.
- 2026-12-13: Round 32 blockers N1-N3: journaled holds a file under any directory the journal recorded or resolved, so a pre-journal archive moved whole by a layout migration is not purged (N1); purgeLabel keeps, as KEPT, a file whose directory between the project root and it is a link or cannot be read, so the journal is checked against the path removed (N2); archiveRecorded refuses outside Git or before the first commit, before anything moves, since the move could not be recorded (N3). Tests TestAMovedDirectoryHoldsItsChildrenAndALinkedParentIsKept and TestAnUnrecordableArchiveMovesNothing (mutations: FAIL).
- 2026-12-13: Round 33 N1/N2/N4: an archive move is refused when a directory on either side is a link, so nothing is journaled under an alias the purge does not resolve (N1, test TestArchivingThroughALinkedArchiveIsRefused, mutation fails); a purge removes through the archive directory opened component by component without following a link, so a parent swapped for a link after the check refuses the open (N2); the move is one exclusive step (renameNoReplace), not a link then a removal that would delete a save made in between (N4).
- 2026-12-13: Round 33 N3 (medium, fixed on merit): the citation check reads the first 64 KiB of an archived artifact, through the new ReadRegularFilePrefix (no link followed, no FIFO waited on, the opened object the one listed), so a cited note larger than the former 4 MiB whole-file bound keeps resolving; a frontmatter longer than the bound leaves the citation reported, never dropped silently. TestALargeArchivedNoteStillResolves; mutation fails.
- 2026-12-13: Batch round 34: Move4 (on Linux both parents are opened without following a link and the move and its undo go through those descriptors; after the move both paths are checked again on every platform), Header4 (an archived note's frontmatter is streamed through its closing line within the relocation bound, not cut at 64 KiB), Encoding4 (a path that is not valid UTF-8 is refused before anything moves). The check after the move has no test of its own on Linux, where the pinned parents refuse first.
- 2026-12-13: Batch round 35 Identity5: on Linux the source is opened without following a link and held through the move; the journal records the digest read through that descriptor (new posemodel RecordRelocationOfDigest), the entry is retracted when the destination no longer holds the moved object after publication, and the undo moves back only that object, leaving a replacement in place and failing.
- 2026-12-13: Batch round 35 follow-up Prefix5.
- 2026-12-13: Batch round 36 knowledge: Source6 claims the source under a private name and checks it is the opened object, putting a save back; Undo6 claims the destination before moving back; Portable6 does both through os.Root handles, hashes through a handle checked to be the moved object and offers stillMoved; Directory6 retracts an entry that no longer resolves to the destination; Windows6 is covered by the handle-confined Windows move (Win18). The portable path is exercised on Linux only.
- 2026-12-13: Batch round 36 follow-up Retract6 (fixed on merit): where the journal already held an equivalent entry the record returns no retraction; the refusal now says that entry stays rather than claiming it was retracted. Message-only change; no dedicated test.
- 2026-12-14: Batch round 37 knowledge Rollback7: both paths must pass the resolver's path syntax (ValidateArtifactPathSyntax, no glob characters such as brackets) before anything moves; an entry retracted because it no longer resolves undoes the move while the destination still holds the moved object, so the only copy is never left unjournaled. Length7: the claim name is a fixed-length random basename (.pose-archiving-<16 hex>), so a name that fits its directories is archived whatever its length. Tested; mutants killed.
- 2026-12-14: Batch round 38 knowledge InPlace8: identity is checked apart from metadata (held); an archived note only touched after its entry was published is the same object, so the retraction undoes the move instead of leaving the only copy unjournaled (tested, mutant killed). Portable8: the descriptor-held move, its undo and the identity check now run on Darwin as on Linux (renameatx_np with RENAME_EXCL), so an archive directory renamed aside and recreated does not stop the undo; Darwin is cross-vetted only, not run; the portable path remains for other platforms. Also gofmt of a round 37 test import.
- 2026-12-14: Round 39 relocation-journal seal: archive_move_linux.go, created and later deleted here after pose-instance-relocation-journal changed it, is declared removed; the action check accepts a removal on the spec's attributed deleting commit when its net change set shows nothing, so the later removal supersedes the other spec's change.
- 2026-12-14: Round 39 Save9 and Windows9: on a failed check the original is moved back before its journal entry is retracted, and the entry stays when it cannot be; an undo over a recreated source puts the original beside it under a recovery name, out of the archive; on Windows both parents are held open without sharing deletion through the move and its undo (cross-compiled only).
- 2026-12-14: Round 39 Open9 and Recovery9 (follow-ups fixed now): the portable move's identity and digest reads open without blocking and refuse a non-regular object, so a FIFO at the name never stalls the lock holder; an undo that finds both the source and the recovery name taken says both.
- 2026-12-14: Round 40 Scope10: the Round 39 exception of the action-mismatch gate admitted any attributed deletion; it now needs that deletion to have proven superseding another spec's declared change to the path, the case of archive_move_linux.go over pose-instance-relocation-journal, so a transient file with no claim in between still needs an observed action.
- 2026-12-14: Round 40 Access10: a destination that could not be inspected after publication (a parent without search permission) read as replaced, so the entry was retracted without undo and a purge could delete the note's only copy; only another object proven at the name is a replacement now, and any other inspection failure keeps the entry, at the check after publication and at the entry's resolution.
- 2026-12-14: Round 40 Where10: an undo before publication, after a save took the source's name, sent the original beside it under a recovery name but said only that the move was undone; both undos now share the diagnostic that names where it went.
- 2026-12-14: Round 40 Expiry10: the purge judged a file's expiry before waiting for the archive lock and then deleted by name; under the lock it now claims the file under a private name, checks it is the object judged, unchanged, and, for knowledge, still eligible by its own frontmatter, and otherwise puts it back and keeps it.
- 2026-12-14: Round 40 Long10: with a source name near NAME_MAX the recovery suffix made the name too long, so a failed publication's undo put the original back in the archive with no journal entry, where a purge would delete it; recovery names are now cut, at a whole character, to fit, and an original the undo cannot move back is renamed in the archive to a name that does not end in .md, which no purge reads, and said.
- 2026-12-14: Round 40 follow-ups fixed now: Read10, the archive and purge listings read only regular notes, bounded, never waiting on a FIFO; Recovery10, an undo that can neither move the original out nor put it back at a refilled name says the private claim it is left at; Comment10, the archive comment describes the one-step rename.
- 2026-12-14: Round 41 Identity11, Size11 and Protection11: the knowledge purge judges the object read for its listing and the reports purge keeps what it cannot Lstat as one regular file, and a purge with no judged object keeps it; listing, archive and purge read only a note's frontmatter, streamed, so a large note is judged like any other, and an unreadable one is said; a purge guard is written durably before an archive move and removed once it is recorded or undone, so an original a failed move leaves unjournaled in the archive is kept by every purge (dry run and under the lock) until the guard is removed.
- 2026-12-14: verify_push for chain 42 failed TestDirectPrintSitesOnlyShrink: the Size11 and Identity11 lines added two direct prints to maintenance.go; they now go through cliout's ContractLine.
- 2026-12-14 — batch round 42, knowledge Guard12 and Retry12: the purge guard is created, synced and removed through the destination directory the move pins, so a directory rotated meanwhile takes the guard along with the moved original; a guard that cannot be written, and one written before a refused move, is removed and the failure says so. Tests in knowledge_archive_round42_test.go.
- 2026-12-14: round 43: Rotate13 fixed; the original is renamed aside and checked through the destination's pinned directory before its guard goes

### Follow-ups
