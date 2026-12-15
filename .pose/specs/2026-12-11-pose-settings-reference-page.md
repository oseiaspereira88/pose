---
slug: pose-settings-reference-page
status: done
created_at: 2026-12-11
completed_at: 2026-12-14
supersedes:
depends_on: pose-review-batch-parallelism-follows-its-groups
remediates:
priority: 3
components: pose-mcp
task_type: feature
delivers: capability:settings-reference
---

# Spec: Página de referência das settings, gerada do registro do motor

## 1. Intent

### Goal

Uma página `docs-site/docs/settings.md` documenta cada chave de `.pose/policy/settings.json`: o que faz, os valores aceitos, o padrão, o comportamento nos limites, as interações com outras chaves e quando mudá-la. A página é gerada a partir do registro de settings do motor, e um teste reprova quando ela fica para trás.

### Business value

Hoje o detalhe de cada chave está espalhado: uma linha em `pose settings list`, exemplos só de `gates.*` no `--help`, parágrafos soltos no POSE.md. Comportamentos como o de um `review.batch_parallel_groups` acima do número de grupos (despacha todos e termina, sem falha) só se descobrem lendo o código. O usuário pediu a página em 2026-12-11.

### Constraints

A fonte é o registro (`settingDefinitions`), não um texto mantido à mão em paralelo. A descrição de uma linha que `pose settings list` mostra não muda. A página é em inglês, como o resto do docs-site.

### Non-goals

Traduzir a página. Mudar o comportamento de alguma setting, com duas exceções autorizadas: o teto de `housekeeping.unowned_retention_hours` (D3) e o diretório com lock livre e dono ilegível, que a retenção deixa de coletar (D4).

## 2. Requirements

- R1: Cada definição do registro ganha um texto de referência (valores, limites, interações e quando mudar), além da descrição de uma linha; onde uma exceção autorizada mudou o comportamento (D3, D4), o texto o declara.
- R2: `go generate` escreve `docs-site/docs/settings.md` a partir do registro, com uma seção por chave em ordem, incluindo tipo, valores aceitos, mínimo e padrão; a página entra na navegação do docs-site.
- R3: Um teste reprova quando a página não é a que o gerador produz agora, e quando uma definição do registro não tem texto de referência.
- R4: `pose settings --help`, a linha da CLI em `cli.md` e as menções no POSE.md apontam para a página.

## 3. Technical Plan

Campo `Reference` em `SettingDefinition`, preenchido para as chaves atuais. Gerador junto ao do scaffold (`go generate ./internal/scaffold`) renderiza a página. Teste de drift no mesmo pacote do registro. Entrada `Settings: settings.md` no `mkdocs.yml`.

### Artifacts
- created: .pose/specs/2026-12-11-pose-settings-reference-page.md
- modified: pose-mcp/internal/pose/settings.go
- created: pose-mcp/internal/pose/settings_reference.go
- created: pose-mcp/internal/pose/settings_reference_test.go
- created: pose-mcp/internal/pose/settingsdoc/main.go
- created: docs-site/docs/settings.md
- modified: docs-site/mkdocs.yml
- modified: docs-site/docs/cli.md
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: pose-mcp/internal/cli/help_catalog.go
- created: pose-mcp/internal/cli/settings_reference_pointers_test.go
- created: .pose/starts/pose-settings-reference-page.json
- modified: .pose/public/claims.json
- created: pose-mcp/internal/pose/settings_reference_round30_test.go
- modified: pose-mcp/internal/pose/housekeeping.go
- created: pose-mcp/internal/pose/settings_reference_round31_test.go
- modified: pose-mcp/internal/pose/housekeeping_test.go
- modified: pose-mcp/internal/pose/housekeeping_round34_test.go
- created: pose-mcp/internal/pose/review_groups_round35_test.go
- created: pose-mcp/internal/cli/settings_round40_test.go

### Delivery targets
- capability:settings-reference module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/settings_cmd.go

## 4. Tasks

- [x] Texto de referência por chave (R1)
- [x] Gerador e página (R2)
- [x] Teste de drift e de cobertura (R3)
- [x] Ponteiros no help, na CLI e no manual (R4)

## 5. Decisions
- D1: O texto de referência fica em `SettingDefinition.Reference`, ao lado da descrição de uma linha, e a página é renderizada por `SettingsReferencePage` no pacote do registro; o gerador (`go generate ./internal/pose`) só grava o resultado. Assim o teste de drift compara com a mesma função, sem rodar o gerador.
- D2: Os ponteiros do manual e do help usam a URL publicada (`https://docs.harne8.com/POSE/settings/`), porque uma instância instalada não tem o docs-site; a tabela da CLI no docs-site usa o link relativo.
- D3: `housekeeping.unowned_retention_hours` acima de 2.562.047 horas passou a ser lido como 2.562.047 (fe62873e8). Antes, a conversão para duração estourava e uma retenção enorme virava negativa, coletando na hora diretórios recentes. É uma mudança de comportamento autorizada como correção de segurança, fora do non-goal; a página a declara. Aceito no lote da rodada 31 (Ref34).
- D4: Um diretório sob TMPDIR com o runtime lock livre ao lado de um arquivo de dono que não pode ser lido, ou que nomeia outra execução, é mantido até ser removido à mão, como o caso sem lock o mantém; a retenção julga só o diretório sem arquivo de dono (4d8601f8, lote da rodada 35, N73). Antes, `pose cleanup --apply` e `auto_cleanup=retention` coletavam esse diretório depois da retenção. É uma mudança de comportamento autorizada como correção de segurança (um dono ilegível não prova o fim da execução), fora do non-goal; a página a declara e o R1 a descreve. Autorizada pelo usuário em 2026-12-13, em resposta ao bloqueador N81 do lote da rodada 36.
- D1: A página é gerada, não escrita à mão, porque as chaves mudam com o motor e uma página à mão já ficou para trás (o help só cita `gates.*`).

## 6. Validation

### Strategy
O teste de drift compara a página com a saída do gerador. O teste de cobertura falha com uma definição sem referência. Uma mutação que remove a seção de uma chave reprova o primeiro.

### Requirement trace
- R1 [satisfied] test:TestTheSettingsPageFollowsTheRegistry
- R2 [satisfied] test:TestTheSettingsPageFollowsTheRegistry
- R3 [satisfied] test:TestTheSettingsPageFollowsTheRegistry
- R4 [satisfied] test:TestTheSettingsPointersReachThePage

## 7. Final Report

### Delivered scope
A página `docs-site/docs/settings.md`, gerada do registro, com uma seção por chave; o teste que reprova a página atrasada e a definição sem texto; os ponteiros no help de `pose settings`, na tabela da CLI e no POSE.md.

### Execution log
- 2026-12-11: spec aberta a pedido do usuário, depois da pergunta sobre o paralelismo acima do número de grupos mostrar que o comportamento das settings só se lia no código.
- 2026-12-11: Reference text per key, the generated page, its drift test and the pointers committed with pose commit.
- 2026-12-11: The settings page declared current-only in public/claims.json; its release-line banner failed the claims test.
- 2026-12-12: Round 29 S6 and S7.
- 2026-12-12: Round 30 N1: review.batch_grouping's reference names accumulation, the value the setting accepts. N2: activity.actor says an invalid value fails pose settings get and list and that the journal then falls back to the agent or Git name. N3: the pseudonym pattern, the sink limits (eight sinks, unique names, token variable pattern, URL exclusions, loopback http, the kinds) and the surface glob limits are stated. N4: machine.jobs states the 1.5 GiB per worker bound, the ceiling of four for an unknown or unresolved budget, an example and the --verbose override. N5: the grouping setting is the deferred-mode proposal; batch prepare always forms its groups as pose review groups does over the sealed specs, which join by dependency, paths and overlapping declared artifacts. N6: the one-line description pose settings list prints for review.batch_group_max_members is restored. N7: a retention past 2,562,047 hours is read as that, instead of wrapping negative and collecting fresh directories, and the reference says where age counts from. The page is regenerated. Tests TestTheValuesLineNamesTheAcceptedValues, TestTheReferenceStatesTheValidators and TestAHugeRetentionKeepsAFreshDirectory; they fail on the earlier texts, and a mutation fails N7.
- 2026-12-12: Round 31 Ref31-Ref36: the generated page says pose settings and get fail on an invalid value, how pose review groups links specs (dependency or a quarter of non-common declared artifacts), that a later sink receives earlier events with their recorded actor and empty kinds deliver all, that retention judges ownerless directories by age, and which worker override reaches check or validate (with the quoted machine.jobs number); D3 amends the non-goal for the retention ceiling. Test TestTheSettingsReferenceStatesTheEnginesBehavior (mutation: FAIL).
- 2026-12-13: Round 32 N43 (follow-up triaged fix): HousekeepingRetentionHours clamps an hour count past what a duration holds, so pose cleanup and pose doctor report the retention they apply; the settings page says settings get shows the value as written. Test TestTheStatedRetentionIsTheClampedOne (mutation: FAIL).
- 2026-12-13: Round 32 blockers N41 and N42: the page no longer promises that every command falls back to the default: activity.sinks says pose activity status and flush fail on an invalid value, and review.independence_default that routing, --independence and the handoff stop on it; the batch_grouping row (a page-only summary, so pose settings lists the same line) and the deferred_mode interactions say the groups are the deferred mode's proposal and that pose review batch prepare groups as pose review groups does. Page regenerated. Test TestTheSettingsPageQualifiesItsReaders (mutation: FAIL).
- 2026-12-13: Round 33 N51 (medium, fixed on merit): the work.contract_surfaces section says a glob outside its rules, such as ["../api"], is not ignored: pose suggest --changes stops with exit 1 naming it, and how to correct it (a path relative to the instance root, such as api/**, or removal). settings.md regenerated.
- 2026-12-13: Batch round 34: N61 (the retention text puts the runtime lock first, then the owner, and says only ownerless entries age out) and N62 (the grouping text describes both passes; a pair sharing only a common path is grouped by the second), page regenerated.
- 2026-12-13: Batch round 35: N71 (auto_cleanup's reference says the process guarantee is the lockless case's, and a free lock proves an end only with its owner published), N72 (the grouping reference names the distinct slug words that score and that pose-alpha and pose-beta stay apart; tested), N73 (a free runtime lock beside an owner file that cannot be read or names another run keeps the directory, as without a lock; the retention judges only a directory without one). settings.md regenerated.
- 2026-12-13: Batch round 36 settings N81: the non-goal now names two authorized exceptions, D3 (retention ceiling) and D4 (a free runtime lock beside an owner file that cannot be read, or names another run, keeps the directory until removed by hand; retention judges only a directory without an owner file), authorized by the user on 2026-12-13; R1 requires the reference to declare such exceptions, and TestTheSettingsReferenceStatesTheEnginesBehavior checks the D4 sentence.
- 2026-12-13: Batch round 36 follow-ups N85 and N82 (fixed on merit), and alignment with reclaims K20: auto_cleanup and unowned_retention_hours now say a free runtime lock with its owner published proves the run ended once the owner's process is no longer running, while a free lock whose owner still runs keeps the directory (the summary already required a gone owner); the retention ceiling says pose settings get shows the value as stored. Page regenerated; the reference test checks both sentences.
- 2026-12-13: gofmt of the N82 sentence in settings.go; no text change.
- 2026-12-14: Round 39 Doc113 and Doc118 (follow-ups fixed now): the summary and both references say a directory released by the collecting process itself is collected once that process released its hold; the auto cleanup reference says how an interrupted collection is finished and counted; the advice to choose retention names the scratch of an earlier engine, its ownerless review runtimes being kept until removed by hand.
- 2026-12-14: Round 40 N120: the Doc113 fix had changed the one-line description pose settings list shows, against the constraint; it is restored, and the same-process exception lives in the page summary only. Tested in text and JSON.
- 2026-12-14: Round 40 N121 to N126 (follow-ups fixed now): the page says what pose check and pose settings print about the ceiling; that a stored independence below a later floor stays and routing starts at the floor; that a member cap of 0 is the default with a problem and exit 1; that --max overrides work.max_parallel_specs and an unreadable value's source is named; that an unreadable parallel setting is hinted and --parallel above it refused; and, in the page summary only, that a group stays one session while each continuation is accepted.
- 2026-12-14: Round 41 Ref131 to Ref133 (follow-ups fixed now): the grouping texts no longer send readers to pose check, which warns only with count, ceiling and due status; the independence page summary says pose settings set refuses a value below a floor while a stored one stays and routing starts at the floor; the auto_cleanup reference says Linux, too, judges a free lock's recorded owner, also by boot and PID namespace.
- 2026-12-14 — batch round 42, settings Retention141 (follow-up fixed now): the unowned retention entry says a review runtime whose owner is gone but whose interrupted run can still be resumed is kept while the retention runs, then becomes collectible; settings.md regenerated.
- 2026-12-14: round 43 follow-up LegacyOwner15 fixed: retention text says older owner records without directory identity are kept
