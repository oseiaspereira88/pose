---
slug: pose-engine-diagnoses-operating-pitfalls
status: done
created_at: 2026-12-11
completed_at: 2026-12-13
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
delivers: capability:operating-pitfall-diagnoses
---

# Spec: O motor diagnostica as armadilhas de operação antes do custo

## 1. Intent

### Goal

As armadilhas que hoje só um agente experiente evita passam a ser detectadas pelo motor, no ponto mais barato, com o motivo e a ação a tomar.

### Business value

Na rodada 26, uma preparação de lote foi perdida por um shell sem o marcador de sessão do agente, e duas specs falharam no selo por falta de declaração de entrega, depois de quase uma hora de preparação. Outras armadilhas (locale, roots de projeto no ambiente, evidência fora do `results_path`) já custaram rodadas antes. Um agente novo, ou de outro projeto, cai em todas.

### Constraints

Cada diagnóstico roda onde é barato: antes da validação do lote, no lint, no `pose doctor`. Os que mudariam um resultado hoje aceito começam advisory. Nada aqui muda o significado de evidência, aprovação ou closeout.

### Non-goals

Práticas de um ambiente de agente específico (shell, sandbox, CI de um projeto).

## 2. Requirements

- R1: `pose review batch prepare` verifica, antes de qualquer close ou validação, que o selo terá a execução de implementação (o marcador da sessão do agente está no ambiente); sem ele, recusa com a causa e a correção.
- R2: `pose lint-spec` de uma spec em andamento avisa quando um caminho declarado fica numa raiz de entrega sem declaração de entrega, a mesma condição que hoje só o selo recusa.
- R3: `pose validate` executa seus subprocessos Git com locale C, e avisa quando `POSE_PROJECT_ROOT`, `POSE_PROJECT_ROOTS` ou `POSE_DEFAULT_PROJECT_ID` do ambiente apontam para outro projeto.
- R4: `pose doctor` avisa quando o diretório temporário fica num sistema de arquivos com cota menor que a necessária para a validação.
- R5: `pose close` recusa evidência de validação gravada fora do `results_path` da policy, dizendo o comando que a grava no lugar certo.
- R6: `pose settings set --apply` e qualquer edição de policy feita pelo motor avisam quando um lote está aberto, porque o digest de contrato muda e runs interrompidos deixam de poder ser retomados.
- R7: `pose index` avisa quando um change set inclui commit que o HEAD não alcança.
- R8: O lint aponta, em `### Artifacts` e `### Delivery targets`, linhas de lista que não são uma claim ou um alvo válidos.

## 3. Technical Plan

Cada requisito é um diagnóstico no comando citado, com o texto da causa e da ação. Antes de implementar cada um, verificar se o motor já o faz em outro ponto e reaproveitar a regra existente.

### Artifacts
- created: .pose/specs/2026-12-11-pose-engine-diagnoses-operating-pitfalls.md
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_batch_prepare_followups_test.go
- modified: pose-mcp/internal/pose/delivery_surface.go
- created: pose-mcp/internal/pose/delivery_undeclared_claims_test.go
- modified: pose-mcp/internal/cli/lintspec.go
- modified: pose-mcp/internal/cli/validate.go
- created: pose-mcp/internal/cli/validate_foreign_env_test.go
- modified: pose-mcp/internal/cli/doctor.go
- created: pose-mcp/internal/cli/doctor_temp_space_test.go
- created: pose-mcp/internal/pose/temp_space_unix.go
- created: pose-mcp/internal/pose/temp_space_other.go
- modified: pose-mcp/internal/cli/settings_cmd.go
- created: pose-mcp/internal/cli/settings_open_batch_test.go
- created: pose-mcp/internal/cli/lint_section_bullets_test.go
- created: .pose/starts/pose-engine-diagnoses-operating-pitfalls.json
- created: pose-mcp/internal/cli/lint_accepted_limits_open_test.go
- created: pose-mcp/internal/cli/review_batch_lookup_round30_unix_test.go
- modified: pose-mcp/internal/pose/delivery_integrity.go
- created: pose-mcp/internal/cli/shell_operand_round31_test.go
- created: pose-mcp/internal/cli/review_batch_record_round31_test.go
- created: pose-mcp/internal/pose/git_locale_round31_test.go
- modified: pose-mcp/internal/pose/git_snapshot_integrity.go
- created: pose-mcp/internal/cli/settings_open_batch_round31_test.go
- modified: pose-mcp/internal/cli/identity.go
- created: pose-mcp/internal/cli/review_batch_state_round32_test.go
- created: pose-mcp/internal/cli/results_operand_round32_test.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- created: pose-mcp/internal/cli/validate_hint_round32_test.go

### Delivery targets
- capability:operating-pitfall-diagnoses module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/doctor.go

## 4. Tasks

- [x] R1 a R8

## 5. Decisions
- D1: R5 medido antes de implementar: o `pose close` já regenera a evidência no `results_path` (passo `evidence`, `validate --json-out <results_path>`) antes de selar, e a frescura vem do digest de proveniência. A armadilha real é anterior: um `pose validate --report` ou `--json-out <outro arquivo>` que o operador toma por evidência. O diagnóstico fica no ponto mais barato, o próprio `validate`, que diz qual arquivo o close e o selo leem e o comando que o grava.
- D2: R7 já é o comportamento do motor desde a spec `pose-attribution-follows-head`: o log de trailers segue só o HEAD, e um commit que só outra ref alcança não entra em change set. A rastreabilidade aponta o teste dela.
- D3: R8 já era um erro do lint (`malformed artifact claim`, `malformed delivery target`), sem teste próprio; o teste novo o fixa.
- D4: R3 não remove as variáveis de projeto do ambiente dos checks, porque uma instância federada (Harne8) as exporta de propósito; o `validate` diz quando elas apontam para outro projeto. O locale C vale para todo check, e o `env` do próprio check vence.
- D5: R4 usa 4 GiB livres como o mínimo da validação (cache de build, binários de teste e fixtures da suíte Go); a leitura do espaço existe em Linux e macOS, e nas outras plataformas o `doctor` não diz nada.
- D6: R6 cobre o `pose settings set|unset` e o `pose identity add|remove`, os caminhos pelos quais o motor edita a policy. O digest de policy de um run é o do diretório de policy inteiro (`review_dispatch.go`, `dispatchBundleAndPolicyHold`), e o `actions.json` que a identidade grava está nele: mudar uma identidade também impede a retomada, então avisa antes de gravar (rodada 31, Policy, corrigindo a leitura da rodada 30, N4). As outras policies são editadas à mão, e o aviso de digest de contrato do lote já existe no `run`.
- D1: Diagnosticar no motor vale mais que documentar: o diagnóstico chega a quem não leu o manual.

## 6. Validation

### Strategy
Uma fixture por armadilha, reproduzindo a condição que causou a perda, com o diagnóstico esperado; mutações que desligam cada diagnóstico reprovam o teste.

### Requirement trace
- R1 [satisfied] test:TestABatchSealedOutsideTheImplementingSessionIsRefused
- R2 [satisfied] test:TestClaimsInADeliveryRootWithoutADeclarationAreNamed
- R3 [satisfied] test:TestValidateRunsChecksInTheCLocale
- R4 [satisfied] test:TestDoctorWarnsAboutASmallTemporaryDirectory
- R5 [satisfied] test:TestValidationResultsOutsideTheResultsPathAreNamed
- R6 [satisfied] test:TestASettingChangeWarnsAboutAnOpenBatch
- R7 [satisfied] test:TestAttributionFollowsHead
- R8 [satisfied] test:TestLintNamesProseBulletsInParsedSections

## 7. Final Report

### Delivered scope
O `prepare` do lote recusa antes de validar quando falta a sessão de implementação; o lint avisa claims numa raiz de entrega sem declaração; o `validate` roda os checks em locale C, nomeia variáveis de projeto de outro projeto e diz quando os resultados não são a evidência do fechamento; o `doctor` avisa diretório temporário pequeno; o `pose settings` avisa lote aberto. R7 e R8 já eram do motor e ganharam rastreabilidade.

### Execution log
- 2026-12-12: o lint comum de uma spec aberta recusa um limite aceito que não está escrito como `- L<N>: ...`. Antes, só a checagem de prontidão via isso, e a revisão julgava a spec sem o limite: os limites `L-harne8` e `L-historical` do migrator nunca foram selados (rodada 29, N12History).
- 2026-12-11: spec aberta a pedido do usuário, a partir das armadilhas levantadas nas rodadas 20 a 26.
- 2026-12-11: R1 to R6 diagnosed where cheapest, R7 and R8 traced to the engine's existing behaviour, committed with pose commit.
- 2026-12-12: A limit not written as '- L<N>: ...' in an open spec failed only the readiness check; the review then judged the spec without it (round 29 N12History).
- 2026-12-12: Round 30: N1 an empty Delivery targets heading declares nothing, so lint still names claims in a delivery root. N2 POSE_DEFAULT_PROJECT_ID is compared with .pose/project.json with or without a roots map, and a map alias does not override the declaration. N5 the suggested validate command takes results_path as one shell operand. N6 the open-batch lookup reads each record bounded and regular and looks past one that does not read. N7/N10 the undeclared-delivery warning quotes and bounds each claim and says the seal refuses unless the spec predates the policy. N8 a malformed accepted limit is a warning in the plain lint, which keeps its exit, as the Intent's advisory start asks. N9 a * or + list item under Artifacts or Delivery targets is malformed, not skipped. N11 environment values are quoted in the hints. D6 notes that actions.json is outside the run contract (N4). Each fix has a test a mutation fails.
- 2026-12-12: Round 31 Operand: shellOperand prefixes ./ to a path starting with a dash, so --json-out --results.json is suggested as --json-out ./--results.json. Test TestAShellOperandIsNeverAnOption (mutation: FAIL).
- 2026-12-12: Round 31 Record: saveBatch refuses a record above the 16 MiB the reader takes, saving nothing, and loadOpenBatch names an existing oversized record with the command that sets it aside. Test TestABatchRecordIsBoundedOnWrite (mutations: FAIL).
- 2026-12-12: Round 31 Grammar and Lists: the claim and target readers skip a *, +, tab-separated or ordered list item again, as before round 30, and lint-spec warns about each in ### Artifacts and ### Delivery targets (UnreadListItems), so the rollout stays advisory and every Markdown list marker is named. TestLintWarnsAboutOtherListMarkersInParsedSections replaces the round 30 fatal test (mutations: FAIL).
- 2026-12-12: Round 31 Locale: gitCommandContext, behind RawGit and RawHistoryGit, sets LC_ALL=C and LANGUAGE=C, so the HEAD probe and every direct Git call read untranslated messages, not only the matrix commands. Test TestEngineGitCallsSpeakTheCLocale (mutation: FAIL).
- 2026-12-12: Round 31 Timing and Lookup: settingsOpenBatchWarning runs before UpdateProjectSettings, in preview, text and JSON, and an unreadable batch record yields a warning that the batch state is unknown. Test TestTheOpenBatchAdviceComesBeforeTheWrite (mutations: FAIL).
- 2026-12-12: Round 31 Policy: pose identity add and remove warn before writing actions.json while a batch is open (or its state is unknown), since the run's policy baseline is the whole policy directory; D6 is corrected. Test TestAnIdentityChangeWarnsAboutAnOpenBatch (mutation: FAIL).
- 2026-12-12: Round 31 Binding: foreignProjectEnv names this project's id mapped to another root, this root bound to an id other than the declared one, and a root bound to more than one id, as the artifact resolver refuses them. Test TestBothDirectionsOfTheBindingAreChecked (mutations: FAIL).
- 2026-12-13: Round 32 N406, N407, N408 (follow-ups triaged fix): only a finished batch record counts as closed, so a missing or unknown state is reported instead of hiding an open batch; the policy-change warning escapes the batch id and the read error; doctor escapes TMPDIR in both temp-space messages. Tests TestABatchRecordWithAnUnknownStateIsNotClosed and TestDoctorWarnsAboutASmallTemporaryDirectory (mutations: FAIL).
- 2026-12-13: Round 32 blocker N401: batch prepare and the closeout evidence step pass the results path to validate through pathOperand, which prefixes ./ to a path that starts with a dash, so a valid layout-1 --results.json is regenerated instead of refused as an option. TestADashedResultsPathIsAnOperand (mutation: FAIL).
- 2026-12-13: Round 32 blocker N402: validate names the canonical closeout command before dispatching the checks instead of at the end, so a run whose checks, export or --emit-plan fail after an off-path JSON still tells the operator how to record the evidence. TestTheEvidenceAdviceSurvivesALaterFailure (the previous placement: FAIL).
