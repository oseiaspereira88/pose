---
slug: pose-settings-and-deferred-gates-mode
status: done
created_at: 2026-12-02
completed_at: 2026-12-10
depends_on:
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:settings-and-deferred-gates-mode
---

# Spec: Project settings and a deferred-gates mode

## 1. Intent

### Goal

A project reads and changes its operating settings through `pose settings`,
and one of them puts the project in a deferred-gates mode: specs are
implemented and committed while their review and closeout gates accumulate,
and the engine says how many specs wait and when the batch is due.

### Business value

Per-spec ceremony (the full matrix per round, `pose index` per step, delegated
review rounds, closeout seals and bindings) costs about an hour per review
round and up to a dozen rounds per spec. The engine improvements that would
cut that cost wait behind the same ceremony. The maintainer decided
(2026-12-02) to batch reviews and closeouts while those improvements land, and
asked for the mode and its ceiling to be engine settings rather than an
agreement held outside the project. Later specs (machine use, parallel specs)
add their own settings to the same surface.

### Constraints

- A setting has a registered key, kind, default and description; an unknown
  key or an invalid value is reported, never silently read as the default.
- `pose settings set` previews unless `--apply`, as every POSE write does.
- Deferred gates never make a record claim a gate passed: the specs that wait
  stay `in-progress`, and the engine reports them as waiting.
- With the file absent every setting is its default, and the default mode is
  `full`: projects that never touch settings see no change.

### Non-goals

Running the batch review or closeout itself (the existing commands do it);
parallel spec execution and machine-use settings (their own specs); an MCP
tool for settings.

## 2. Requirements

- R1: `pose settings` lists every registered setting with its value, default and source (`default` or the settings file); `pose settings get <key>` prints one value; both accept `--json`.
- R2: `pose settings set <key> <value>` validates the value against the setting's kind (an allowed value for an enum, an integer not below its minimum) and writes `.pose/policy/settings.json` only with `--apply`; `pose settings unset <key> --apply` returns the setting to its default; an unknown key is refused.
- R3: The registry starts with `gates.mode` (`full` or `deferred`, default `full`) and `gates.batch_ceiling` (integer, minimum 1, default 5).
- R4: With `gates.mode` `deferred`, `pose check` warns how many specs are `in-progress` waiting for their batch review and closeout and the ceiling; above the ceiling the warning says the batch closeout is due; `pose settings` shows the same status. With `full`, nothing changes.
- R6: In deferred mode, `pose start` accepts a spec whose only waits are local or qualified spec dependencies that are in progress, and lists them as `pending_dependencies`; in full mode it still waits. `pose close` of a spec refuses while a local spec dependency is not done, in every mode (decision of the maintainer, 2026-12-08).
- R5: `pose check` reports an unknown key in the settings file as a warning and an invalid value or unreadable file as an error; `pose doctor`'s policy-key check knows the file.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/start.go
- modified: pose-mcp/internal/pose/start_test.go
- modified: pose-mcp/internal/pose/readiness.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/pose/open_regular_other.go
- modified: pose-mcp/internal/pose/open_regular_unix.go
- modified: pose-mcp/internal/pose/relocation_journal.go
- modified: pose-mcp/internal/cli/doctor.go
- created: pose-mcp/internal/pose/settings_fifo_unix_test.go
- created: pose-mcp/internal/pose/settings.go
- created: pose-mcp/internal/pose/settings_test.go
- created: pose-mcp/internal/cli/settings_cmd.go
- created: pose-mcp/internal/cli/settings_cmd_test.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/usage.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/policy_keys.go
- modified: pose-mcp/internal/scaffold/distpolicy/distpolicy.go
- modified: docs-site/docs/cli.md
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- created: .pose/policy/settings.json
- modified: pose-mcp/internal/pose/spec_transfer_lock_unix.go
- modified: pose-mcp/internal/pose/spec_transfer_lock_windows.go
- modified: pose-mcp/internal/pose/spec_transfer_lock_other.go
- created: pose-mcp/internal/pose/lock_contended_unix_test.go
- created: pose-mcp/internal/pose/lock_instance_dir_test.go
- modified: pose-mcp/internal/pose/instance_layout.go

### Delivery targets
- capability:settings-and-deferred-gates-mode module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/settings_cmd.go

### API/contract changes
New command `pose settings [list|get|set|unset]`; new optional policy file `.pose/policy/settings.json` (`schema_version`, `values` keyed by setting). New `pose check` warnings for the deferred-gates status.

### Data/storage changes
`.pose/policy/settings.json`, optional.

### Technical risks
A project left in deferred mode accumulates unreviewed specs; the ceiling warning is the guard, and it is a warning by design (the maintainer chose the mode).

## 4. Tasks
- [x] Settings registry, file read/write and validation.
- [x] `pose settings` command, help, docs.
- [x] Deferred-gates status in `pose check` and `pose settings`.

## 5. Decisions
- D1: Settings live in one file with a flat `values` map keyed by dotted setting names, validated against a registry in the engine. Rationale: later specs add a setting by registering it, without a new file, struct or doctor entry.
- D2: The specs that wait in deferred mode are the `in-progress` ones; no separate ledger. Rationale: the status of a spec already says it is not closed; a second record of the same fact could disagree with it.
- D4: `settings.json` is never shipped in the embedded scaffold: it states one project's operating choices, and a fresh install reads every default. Rationale: the full suite found the generator would have copied this repository's deferred mode into every instance.
- D3: This spec is implemented in the deferred-gates mode it introduces (maintainer, 2026-12-02): tests of the touched packages, gofmt and vet run; its review and closeout wait for the batch.

## 6. Validation

### Strategy
Unit tests of the registry and the file; CLI tests of list/get/set/unset, preview and apply, refusals, and the check warnings in both modes.

### Requirement trace
- R1 [satisfied] test:TestSettingsCommandPreviewsAppliesAndUnsets
- R2 [satisfied] test:TestSettingsCommandRefusesUnknownKeysAndBadValues test:TestASettingsUpdateKeepsTheFileMode
- R3 [satisfied] test:TestSettingsDefaultWithoutAFile
- R4 [satisfied] test:TestDeferredGatesCountsInProgressSpecs
- R5 [satisfied] test:TestCheckReportsSettingsAndTheDeferredBatch
- R6 [satisfied] test:TestADeferredStartAcceptsAnInProgressDependency

### Execution log
- 2026-12-08 (R6, decisão do mantenedor): no modo `deferred`, o `start` aceita uma spec cujas únicas esperas são dependências de spec in-progress. A readiness passa o status da dependência em `Detail`, e o plano as lista em `pending_dependencies`. O `close` recusa enquanto uma dependência de spec local não está done, em qualquer modo (`openSpecDependencies`). Dois mutantes provados: aceitar qualquer status e ignorar o modo.
- 2026-12-08 (rodada 14 do lote, primeiro lote pelo motor, sob a regra de convergência da política): corrigidos N504; 12 achado(s) julgados pelo mérito ficam follow-ups (nenhum é alto do código desta spec nem regressão declarada das correções recentes).
- 2026-12-08 (rodada 14 do lote, de confirmação): N504 — um valor configurado nomeia o arquivo onde o layout do projeto o põe (`.pose/governance/policy/settings.json` no layout 2), e o preview do `set` também. Os demais achados não são regressão das correções recentes e ficam follow-ups.
- 2026-12-07 (revisão em lote, rodada 12, de confirmação; os runs que o limite interrompeu foram retomados na própria sessão): nenhum achado é alto ou regressão das correções recentes (o N34 da autocrlf aponta o commit 075f43443, de 2026-12-04, anterior a elas); todos ficam follow-ups.
- 2026-12-07 (revisão em lote, rodada 10, de confirmação: só bloqueia achado alto ou regressão das correções recentes; o resto fica follow-up): regressões da rodada 6 corrigidas — N1: os campos do documento colidem por dobra Unicode simples, como o `encoding/json` os casa; N2: chaves dentro de `values` são comparadas exatamente, então uma grafia não registrada vira aviso de configuração desconhecida, não erro de documento (teste); N8: o lock é conferido antes de abrir e aberto sem seguir link.
- 2026-12-06 (follow-ups da rodada 6 julgados pelo mérito, spec `pose-follow-ups-judged-on-merit`): corrigidos os quatro baixos: a leitura respeita o limite enquanto lê, o `check` conta as specs em espera pela própria visão, o `settings set --apply` relata a transição que aplicou e um valor recusado aparece limitado (teste).
- 2026-12-06 (revisão em lote, rodada 6, run rrn-dfb7bd9f643936dc, sob a regra de convergência): settings-update-has-no-writer-lock — a atualização roda sob um lock de arquivo do sistema operacional, no cache; settings-publisher-can-exceed-reader-limit — o documento é medido antes de ser publicado; settings-mkdir-before-confinement — os ancestrais existentes do diretório da política são conferidos antes de criar algo; settings-doctor-bypasses-bounded-reader — o `doctor` lê os arquivos de política só como regulares e limitados; settings-case-aliased-json-fields-overwrite — chaves que só diferem na caixa colidem (testes). Os não bloqueantes ficam como follow-ups.
- 2026-12-04 (revisão em lote, run rrn-400d938cb2d604ef): set e unset publicam só sobre os bytes lidos e leem de novo num conflito (`UpdateProjectSettings`); um inteiro guardado como string é recusado; uma chave repetida é recusada; o diretório da política tem de estar dentro do projeto, e só um arquivo regular de até 1 MiB é lido; a referência descreve o teto como limiar de aviso. A leitura mista de arquivos em `checkSettings` fica como follow-up.
- 2026-12-02: spec written; implemented under D3. The whole `pose-mcp` suite passed but for the strict-JSON guard, which required `DecodeStrictJSON`; fixed and its test passes. The command prints through `cliout` (the print guard) and is listed in help and the manuals. `gates.mode` set to `deferred` in this repository with the built engine. Review and closeout wait for the batch.
- 2026-12-08 — follow-ups N510, N511 e N513 da rodada 14, rejulgados por mérito, corrigidos: o arquivo de settings é declarado, uma atualização preserva o modo do arquivo, e WriteProjectSettings passa pelo caminho de atualização limitado e serializado.
- 2026-12-08 — follow-up N509 da rodada 14 corrigido: um erro permanente de lock não é mais esperado até o prazo nem reportado como contenção.
- 2026-12-08 — medium N601 da rodada 15 corrigido: uma chave vazia repetida é duplicata, e a varredura não para dentro dela deixando passar um campo values repetido (TestARepeatedEmptyKeyIsADuplicate, que reprova sem a correção).

## 7. Final Report

### Delivered scope
`pose settings` (list, get, set, unset) sobre `.pose/policy/settings.json`, validado por um registro de configurações; `gates.mode` e `gates.batch_ceiling`; o aviso do `pose check` no modo adiado.

### Files and modules changed
`pose-mcp` (`internal/pose/settings.go`, o comando, o check, o doctor), o manual nas duas línguas e a referência da CLI no site.

### Validation executed
Testes de `internal/pose` e `internal/cli`; a suíte inteira do `pose-mcp` antes da correção do leitor JSON estrito. Revisão e fechamento aguardam o lote.

### Residual risks
O aviso de lote vencido é só aviso: um projeto pode ficar muito tempo no modo adiado.

### Follow-ups
- [open] R5. An empty duplicate key is indistinguishable from the no-duplicate sentinel. Returning it early leaves the token walk inside the child, so it can miss a duplicate top-level values field and accept a later valid value in place of an invalid one (batch review round 14, N501). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-instance-io-is-bound-to-the-checked-object] R2. The lock create is not bound to the checked cache directory object. Unix no-follow protects only the final component, and the non-Unix fallback has no atomic final-component guard. A concurrent directory replacement can direct creation outside the project before post-open checks (batch review round 14, N502). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-instance-io-is-bound-to-the-checked-object] R2. The policy parent is checked separately from MkdirAll and publication. A concurrent parent replacement can redirect creation, staging or replacement outside the project. The lock-file fix alone cannot confine these writes (batch review round 14, N503). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-instance-io-is-bound-to-the-checked-object] The initial reader limits bytes after opening, but validation is separate from the open (batch review round 14, N505). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The update callback corrects the JSON before field only when the replacement value resolves successfully (batch review round 14, N506). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Unknown keys can consume most of the settings file and appear verbatim in diagnostics (batch review round 14, N507). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Doctor silently skips unreadable policies, including policy-file symlinks the previous scanner followed (batch review round 14, N508). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Permanent advisory-lock errors are retried until the deadline and reported as contention (batch review round 14, N509). Feito em 2026-12-08: só a contenção é esperada; outro erro de lock volta na hora (TestOnlyAnotherHolderIsWaitedFor). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The artifact list omits .pose/policy/settings.json even though this scope adds it and changes its deferred-gate ceiling (batch review round 14, N510). Feito em 2026-12-08: o artefato está declarado. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Replacing a restrictive settings file requests mode 0644, widening access (batch review round 14, N511). Feito em 2026-12-08: a substituição preserva o modo do arquivo (TestASettingsUpdateKeepsTheFileMode, que reprova sem a correção). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-instance-io-is-bound-to-the-checked-object] The post-open check validates the pathname's type without comparing it with the open descriptor (batch review round 14, N512). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The exported WriteProjectSettings helper bypasses the bounded, confined and serialized update path (batch review round 14, N513). Feito em 2026-12-08: WriteProjectSettings delega ao caminho de atualização. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R5 (batch review round 12, N301). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2 (batch review round 12, N302). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A concurrent replacement after the file-type check can change the opened object or block the read (batch review round 12, N303). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] After a same-key concurrent write, the text result reports the preview value as the prior value (batch review round 12, N304). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Unknown keys can occupy most of the admissible settings file and are emitted in full (batch review round 12, N305). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Doctor silently skips policy inputs it cannot read, including policy symlinks the former scanner followed (batch review round 12, N306). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Permanent advisory-lock errors are retried and reported as another writer (batch review round 12, N307). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The artifact list omits the attributed .pose/policy/settings.json that selects deferred gates and sets the project ceiling (batch review round 12, N308). Feito em 2026-12-08: o artefato está declarado. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Settings updates request mode 0644 even on an existing more restrictive file (batch review round 12, N309). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The byte limit holds during the initial read, but the open is separate from the type and containment checks (batch review round 10, N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A concurrent same-key write can leave the human-readable apply result reporting the initial preview value (batch review round 10, N4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Unknown keys are printed at full length and rejected values still disclose their first 64 bytes (batch review round 10, N5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The shared doctor scanner now silently drops existing policy-key checks when a policy is unreadable by the new bounded regular-file reader, including previously followed policy-file symlinks (batch review round 10, N6). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Permanent file-lock errors are retried as contention, then reported as another writer (batch review round 10, N7). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] checkSettings counts the waiting specs through the same Files view it reads the settings with (batch review settings-mixed-file-view). (owner:@pose-maintainers crit:low review:2026-12-31)
- [open] Publish settings through the checked project directory handle (batch round 22, SettingsWriteBoundary): waits because the settings file lives in the instance the user runs the command in, a directory the engine does not share with another writer, and publication already refuses a non-regular target (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Acquire the settings lock through a verified parent directory (batch round 22, SettingsLockBoundary): waits for the same reason as SettingsWriteBoundary; the lock file is opened without following links (owner:@pose-maintainers crit:low review:2027-01-31)
