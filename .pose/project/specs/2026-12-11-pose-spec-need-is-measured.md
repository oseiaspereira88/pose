---
slug: pose-spec-need-is-measured
status: done
created_at: 2026-12-11
completed_at: 2026-12-14
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
delivers: capability:spec-need-criteria
---

# Spec: A necessidade de spec é medida a partir da mudança

## 1. Intent

### Goal

Uma demanda pequena não abre spec por reflexo. O manual diz quando uma mudança precisa de spec, quando reaproveita uma spec em andamento e quando dispensa spec. `pose suggest --changes` mede isso a partir dos caminhos tocados, e `pose check` avisa quando uma mudança sem spec toca um contrato declarado.

### Business value

A regra era "spec para mudança não-trivial", sem dizer o que é trivial. Na prática, quase toda mudança virava spec, e cada spec nova custa uma revisão e um closeout no lote (na rodada 26, cerca de 8 minutos de revisão por spec). O usuário definiu o critério em 2026-12-11: ajuste fino ou implementação simples, sem relação com spec em andamento ou ligada a uma demanda já fechada, não justifica spec por si só.

### Constraints

O nível é calculado a partir de fatos que o motor mede (caminhos tocados, artefatos declarados pelas specs, superfícies de contrato), não da descrição em prosa da demanda. O que depende de julgamento (decisão arquitetural, impacto de segurança, contradição com requisito de spec fechada) é perguntado, nunca decidido pelo motor. O aviso de contrato é advisory: um caminho de contrato pode mudar sem mudar o contrato, e bloquear empurraria o agente a abrir specs cosméticas, o contrário do objetivo.

### Non-goals

Revisar mudanças feitas sem spec; a revisão em lote continua sendo de specs. Mudar o modo deferred ou o lote. Classificar a demanda antes de qualquer código existir.

## 2. Requirements

- R1: `AGENTS.md` e `POSE.md` (EN, pt-BR e cópias distribuídas) dizem quando uma mudança exige spec (requisito novo ou alterado, contrato público, decisão arquitetural, impacto de segurança, contradição com requisito de spec fechada), quando reaproveita a spec em andamento (commit com o trailer dela e registro no execution log), quando se liga a uma spec fechada (sem spec nova e sem o trailer dela) e quando dispensa spec; e que o trailer de uma spec fechada nunca entra num commit posterior.
- R2: `pose suggest --changes [<range>]` lê os caminhos tocados (o working tree contra HEAD, ou os commits do intervalo) e informa, para cada caminho, as specs em andamento e as specs fechadas cujo `### Artifacts` o declara, e as superfícies de contrato tocadas. Recomenda um nível: `spec` (contrato tocado), `reuse:<slug>` (uma única spec em andamento declara os caminhos), `closed:<slug>` (só specs fechadas os declaram; sem spec nova e sem trailer), `none` (nenhuma spec os declara) ou `choose` (mais de uma spec em andamento os declara, listadas). Fora de `spec`, lista sempre as três perguntas de julgamento. Saída em texto e `--json`.
- R3: As superfícies de contrato são os globs da setting `work.contract_surfaces` (array JSON, padrão vazio), mais os provedores que os detectores de `pose assess integrate` encontram (OpenAPI, proto, ferramentas MCP, rotas, tópicos). O pose-dist declara as suas: schemas, catálogo de ajuda da CLI, registro de settings e registro de ferramentas MCP.
- R4: `pose check` avisa (advisory), com a lista, sobre commits sem linha `POSE-Spec:` desde a última tag de release que tocam uma superfície de contrato declarada. Um commit com o trailer de uma spec já fechada antes dele é erro; se o motor já recusa esse caso, o requisito cita o check existente em vez de duplicá-lo.
- R5: As skills e workflows de feature, bugfix e refactor mandam rodar `pose suggest --changes` antes de abrir uma spec nova.

## 3. Technical Plan

R1 entrega já o texto do manual. R2 a R4 estendem `pose suggest` e `pose check` com um leitor compartilhado de "caminho → specs que o declaram", construído do índice de delivery integrity, que já conhece as claims de cada spec. A setting do R3 entra no registro de settings. O R4 usa o mesmo leitor de commits que o índice usa (`RawHistoryGit`), para medir o que o motor mede. A parte de "mudança trivial autorizada" do R4 da spec em rascunho `pose-proportional-next-action` passa a ser coberta aqui; o rascunho guarda o resto.

### Artifacts
- created: .pose/specs/2026-12-11-pose-spec-need-is-measured.md
- modified: AGENTS.md
- modified: locales/pt-BR/AGENTS.md
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/AGENTS.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/AGENTS.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- created: pose-mcp/internal/pose/spec_need.go
- created: pose-mcp/internal/pose/spec_need_test.go
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/cli/suggest.go
- created: pose-mcp/internal/cli/suggest_changes_test.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-bugfix/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-feature/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.pose/workflows/bugfix.md
- modified: pose-mcp/internal/scaffold/dist/.pose/workflows/feature.md
- modified: pose-mcp/internal/scaffold/dist/.pose/workflows/refactor.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-bugfix/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-feature/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/bugfix.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/feature.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/refactor.md
- modified: docs-site/docs/cli.md
- modified: .pose/policy/settings.json
- modified: .agents/skills/pose-bugfix/SKILL.md
- modified: .agents/skills/pose-feature/SKILL.md
- modified: .pose/workflows/bugfix.md
- modified: .pose/workflows/feature.md
- modified: .pose/workflows/refactor.md
- modified: locales/pt-BR/.agents/skills/pose-bugfix/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-feature/SKILL.md
- modified: locales/pt-BR/.pose/workflows/bugfix.md
- modified: locales/pt-BR/.pose/workflows/feature.md
- modified: locales/pt-BR/.pose/workflows/refactor.md
- created: pose-mcp/internal/pose/spec_need_round28_test.go
- created: pose-mcp/internal/pose/spec_need_round28b_test.go
- created: pose-mcp/internal/pose/spec_need_round30_test.go
- created: pose-mcp/internal/pose/spec_need_round31_test.go
- modified: pose-mcp/internal/pose/spec.go
- created: pose-mcp/internal/pose/spec_need_round33_test.go
- created: pose-mcp/internal/pose/spec_need_round33_unix_test.go
- created: pose-mcp/internal/pose/spec_need_round34_unix_test.go
- created: pose-mcp/internal/pose/spec_need_round35_test.go

### Delivery targets
- capability:spec-need-criteria module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/suggest.go

## 4. Tasks

- [x] Critérios no manual (R1)
- [x] Leitor caminho → specs e `pose suggest --changes` (R2)
- [x] Setting e superfícies de contrato do pose-dist (R3)
- [x] Aviso no `pose check` e verificação do trailer de spec fechada (R4)
- [x] Skills e workflows (R5)

## 5. Decisions
- D1: O nível sai de fatos (caminhos, claims, superfícies), não da descrição: uma descrição não se verifica, e a mesma demanda seria classificada de jeitos diferentes por agentes diferentes.
- D2: Arquitetura, segurança e contradição com requisito fechado ficam como perguntas: não se decidem a partir de caminhos.
- D3: O aviso de contrato é advisory, pelas razões nas restrições.
- D5: O motor não recusava trailer de spec fechada: medido em 2026-12-11 sobre o histórico desde v7.4.1, 136 commits carregavam o trailer de uma spec já concluída no pai e o `pose check` passava. O R4 cria a verificação. Erro retroativo deixaria a main vermelha por commits anteriores à regra, então o erro vale para commits com data de committer a partir de 2026-12-11 (`SpecTrailerRuleAdoptedAt`) e os anteriores somam um único aviso. Um commit só de saídas derivadas (`IsDerivedRegeneration`: o índice que o closeout regenera depois de fechar, que leva o trailer da spec por desenho) não é mudança posterior da spec e fica isento. O commit que fecha a spec leva o trailer dela e não conta: o pai ainda a tem em andamento.
- D6: Uma superfície de contrato tocada dá `spec` mesmo quando uma spec em andamento declara os caminhos; a saída lista essas specs como candidatas, porque a spec que o contrato exige pode ser ela.
- D4: A rota de mudança trivial sai do R4 do rascunho `pose-proportional-next-action` e vem para cá, recortada; o rascunho mantém as demais rotas.

## 6. Validation

### Strategy
R1: os testes de paridade EN/pt-BR e de cópia distribuída. R2 a R4: fixtures com uma spec em andamento, uma fechada, duas em andamento sobre o mesmo caminho e um caminho de contrato declarado, uma para cada nível; mutações que trocam o nível ou desligam o aviso reprovam os testes.

### Requirement trace
- R1 [satisfied] test:TestManualLocaleParity test:TestEmbeddedDistMatchesPoseDist
- R2 [satisfied] test:TestSpecNeedLevels test:TestChangedPathsReadsTheTreeAndARange test:TestSuggestChangesReportsTheLevel
- R3 [satisfied] test:TestSpecNeedLevels test:TestSurfaceGlobs
- R4 [satisfied] test:TestSpecTrailerAudit test:TestCheckAuditsSpecTrailersSinceTheTag
- R5 [satisfied] test:TestManualLocaleParity test:TestEmbeddedDistMatchesPoseDist

## 7. Final Report

### Delivered scope
2026-12-11: o manual passa a dizer quando uma mudança precisa de spec (R1). `pose suggest --changes [<range>]` mede os caminhos tocados contra as claims das specs em andamento e fechadas e contra as superfícies de contrato, e recomenda o nível (R2); a setting `work.contract_surfaces` (tipo `globs`) e os detectores de `pose assess integrate` definem as superfícies, e o pose-dist declara schemas, catálogo de ajuda, registro de settings e catálogo de ferramentas MCP (R3); o `pose check` avisa sobre commits sem trailer que tocam uma superfície declarada desde a última tag e reprova trailer de spec já fechada a partir da adoção (R4, D5); skills e workflows de feature, bugfix e refactor mandam rodar `pose suggest --changes` antes de abrir spec (R5).

### Execution log
- 2026-12-11: spec aberta a pedido do usuário, depois de revisar a proposta inicial. A revisão trocou a classificação pela descrição da demanda (que não se verifica) pela medição dos caminhos tocados, separou o que é julgamento (pergunta) do que é fato (nível), tornou advisory o aviso de contrato para não induzir specs cosméticas, e acrescentou a regra de que o trailer de uma spec fechada não entra em commit posterior.
- 2026-12-11: R2–R5 implementados. Medição no histórico real: desde v7.4.1 nenhum commit toca as superfícies declaradas sem trailer, e 136 commits anteriores à regra carregam o trailer de spec já fechada (D5); depois da isenção de saídas derivadas, nenhum a partir da adoção. Mutações do nível, dos detectores proto e MCP, dos não rastreados, da isenção, da leitura do pai, do `**`, da recusa de opção como intervalo, das perguntas e da severidade do erro reprovam os testes.
- 2026-12-11: suggest --changes, the trailer audit in check and work.contract_surfaces committed.
- 2026-12-12: Round 28 merge-commits-omitted and rename-source-omitted: paths come from --no-renames and first-parent merge diffs. provider-version-mismatch: a range path is also judged on its versions at the range boundaries, with the assessment's 4 MiB bound, generated-file and directory rules. provider-reads-outside-root: checkout reads go through os.OpenRoot. wrong-release-boundary: the baseline is the nearest v* release tag, and a failed history read is an error. audit-path-quoting: paths are NUL records kept byte for byte. closed-status-from-checkout: a trailer's spec is resolved at the commit's parent in any layout. malformed-claims-ignored: unreadable declarations are reported as incomplete ownership evidence. preflight-after-spec-creation: the preflight sits at the creation decision in the feature workflow and skill, sources, translations and scaffold.
- 2026-12-12: Round 28 git-error-missing-detail: gitStderr reads exec.ExitError's Stderr field. glob-match-work: the globstar matcher memoizes failed suffix states. The mutations (no stderr, no memo) fail the new tests (the second does not finish).
- 2026-12-12: Round 28 trailer-date-fixtures: suggestChangesRepo dates its commits after the rule's adoption, and a pre-adoption commit is counted in one warning.
- 2026-12-12: Round 29 N14.
- 2026-12-12: Round 30 M4: a tag the release glob takes that is no release name is excluded by name, so the nearest validated release is the trailer audit's baseline. M6: a spec at a parent is named as the catalogue names it, a flat file or a folder whose dateless name is the slug, never one that only ends with it, and a folder's spec.md takes precedence over its STATUS.md. M7: the frontmatter is read with SplitFrontmatter, comments cleaned. M9: claims and changed paths are compared in the layout-1 spelling, so .pose/project/specs/a.md matches a .pose/specs/a.md claim. M12: a spec file the catalogue could not read is listed as incomplete evidence, never an unqualified none. Tests TestTheTrailerAuditReadsSpecsAsTheCatalogue, TestAClaimMatchesItsPathInEitherLayout, TestAnUnreadableSpecMakesTheMeasureIncomplete and TestTheAuditBaselineIsTheNearestRelease; a mutation fails each.
- 2026-12-12: Round 31 Q13: specDoneAtParent reads STATUS.md as a status file only inside a split directory, with the catalogue's exact name; a flat status.md is judged by its frontmatter. Test TestAFlatStatusSpecIsReadByItsFrontmatter (mutation: FAIL).
- 2026-12-13: Round 31 Q11 (follow-up triaged fix): SpecNeedForRange works on a spec snapshot, so reading each owner's body no longer lists the whole catalogue again. Test TestSpecNeedListsTheCatalogueOnce (mutation: FAIL).
- 2026-12-13: Round 32 N11 (follow-up triaged fix): SpecNeedForRange reads owners' bodies through SpecLookup, built once over the listing, instead of GetSpec, which copied and scanned the whole memoized catalogue for every owner. Test TestSpecNeedScansTheCatalogueOnce (mutation: FAIL).
- 2026-12-13: Round 33 N1, N8 and N9 (medium, fixed on merit): without a range the measure also reads HEAD's version of each path, so a provider deleted from the working tree is still a contract surface (N1); a version that exists at a boundary and cannot be inspected (its size or content unreadable, or over the assessment bound) goes to the incomplete list instead of being dropped as if absent, as does an unresolvable range (N8); a spec folder that cannot be searched is said there too, never taken for no owner (N9). Tests TestATreeDeletionOfAProviderIsStillASurface, TestAnUninspectedVersionIsSaid, TestAnUnsearchableSpecFolderIsSaid; mutations fail.
- 2026-12-13: Round 33: the mediums of this scope not fixed in the round were judged on merit and recorded under ### Follow-ups, each with why it waits.
- 2026-12-13: Batch round 34: Read7 (an existing provider that cannot be read, or whose Git presence cannot be probed, is incomplete evidence) and Tag7 (a release tag is the lifecycle's stable vX.Y.Z).
- 2026-12-13: Batch round 35 Delimiter8: the closed-spec check reads a frontmatter whose delimiter lines carry surrounding spaces, as SplitFrontmatter, lint and the catalogue do, so a parent with '--- ' still counts as done.

### Follow-ups
- [open] Round 33 N2: endpoints miss a route added then removed inside the range and disk routes enter, waits because inspecting each commit and its first parent multiplies reads per path by the range length; the boundaries and, since round 33, HEAD are read (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N3: Markdown route examples, NUL data and historical proto symlinks can force a spec, waits because these are false positives on the conservative side: the measure recommends a spec where none is needed, never the reverse (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N4: the current InstanceRel hides closed specs in pre-migration parents under .pose/specs, waits because resolving the layout per parent commit belongs with the layout migrator's history work (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N5: a removed beta.md declaring slug alpha is skipped and a slugless beta can lend its status, waits because resolving the parent catalogue's identities needs a catalogue reader per commit, the same history work as N4 (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N6: a path containing 0x1e or message bytes 0x1e and 0x1f can drop paths or hide trailers, waits because framing the log fields unambiguously changes the trailer audit's git format strings, best done with its adversarial tests in one change (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Round 33 N7: parent verification failures count as roots and unreadable listed blobs are skipped, waits because distinguishing absence from failure there needs an incomplete-history channel in the trailer audit, which today reports only commits (owner:@pose-maintainers crit:medium review:2027-01-31)
