---
slug: pose-delivery-ci-observation-is-a-setting
status: in-progress
created_at: 2026-12-11
completed_at:        # stamped on the transition to status: done
supersedes:          # slug of the superseded spec (when applicable)
depends_on:          # prerequisites, inline list: other-spec, milestone:<roadmap>/<id>, roadmap:<slug>
remediates:          # optional explicit links: spec:slug@defect-fix, finding:rva-<16hex>/F1@revert (never inferred from depends_on)
priority:            # integer >= 0 (lower = higher priority); ordering preference, not a blocker
components: pose-mcp # optional, inline comma-separated list: modules/components touched (e.g. mcp-server, cli) — used by pose_list_specs' `components` filter
task_type: feature # optional: feature | bugfix | refactor — a key of taskTypes in .pose/policy/dor.json; selects the sections the Definition of Ready requires (default: defaultTaskType)
surface: minimal # optional: minimal | standard | full (default) — minimal drops Tasks and derivable report sections; `pose specs facts <slug>` derives them
delivers: capability:pose-delivery-ci-observation-is-a-setting
---

# Spec: A observação do CI é uma setting

## 1. Intent

### Goal
`delivery.ci_observation` diz se a publicação espera o CI depois do push (`watch`) ou segue sem esperar (`skip`), e o relatório da entrega diz o que aconteceu.

### Business value
Desde 2026-11-01 a instância pose-dist publica sem esperar o CI, por decisão do operador; essa preferência vive só em memória de agente e em texto de relatório ("CI não observado"). Outra instância pode querer o contrário. Como setting, a escolha fica declarada, visível em `pose settings` e aplicada pelo `pose publish` da spec pose-operator-scripts-become-verbs.

### Constraints
Settings vivem em `.pose/policy/settings.json` e passam por `pose settings`; nenhuma setting rebaixa um piso de policy.

### Non-goals
Mudar os gates locais (`validate`, `check --strict`, gitleaks), que rodam em qualquer valor.

## 2. Requirements

- R1: `pose settings` aceita `delivery.ci_observation` = `skip` | `watch` (padrão `watch`), com descrição, e recusa outro valor.
- R2: Com `watch`, `pose publish` acompanha as execuções de CI do commit publicado até concluírem e falha se alguma falha, nomeando a execução; com `skip`, termina depois do push.
- R3: O relatório de publicação e o closeout dizem "CI observado: <resultado>" ou "CI não observado (delivery.ci_observation=skip)"; nunca afirmam CI verde sem tê-lo observado.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-delivery-ci-observation-is-a-setting.json
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/cli/settings_cmd_test.go
- modified: docs-site/docs/settings.md
- modified: docs-site/docs/settings-inventory.md
- modified: pose-mcp/internal/cli/publish.go
- created: pose-mcp/internal/cli/publish_ci.go
- created: pose-mcp/internal/cli/publish_ci_test.go

### Delivery targets

- capability:pose-delivery-ci-observation-is-a-setting module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Registrar e validar a escolha entre skip e watch.
- [x] Acompanhar o SHA enviado e propagar falhas.
- [x] Relatar o resultado observado no passo e no resumo de fechamento da publicação.

## 6. Validation

### Strategy
Cada requisito tem um teste ou uma verificação determinística que reprova antes da mudança.

### Requirement trace

- R1 [satisfied] test:TestSettingsCIObservation
- R2 [satisfied] test:TestPublishCIWaitsForPinnedRuns test:TestPublishCIRefusesUnobservedSuccess test:TestPublishCISkipAfterPinnedPush
- R3 [satisfied] test:TestPublishCIReportAndCloseout test:TestPublishCISkipAfterPinnedPush

## 7. Final Report

### Execution log
- 2026-12-27. R3. publish.ci e publish.closeout usam a mesma observação. O resumo inclui o SHA publicado. 26 testes localizados da CLI passaram, inclusive remoto Git local em fixture, gh simulado, falha e skip. Build e go vet ./internal/cli ./internal/pose passaram. A interpretação de closeout é o resumo da publicação. O veredito formal da spec não recebe evidência de CI. O adaptador cobre github.com. Outras origens reportam CI não observado. Sem acompanhamento de CI real.
- 2026-12-27. R2. Preferência lida no checkout isolado do commit. Para github.com, gh api consulta o SHA enviado. Testes com listagens simuladas, mudanças de estado, falhas, cancelamento e identidade errada. 23 testes de publicação e settings passaram. Nenhuma execução real de CI acompanhada.
- 2026-12-27. R1. Registro e referência gerada com go generate -run settingsdoc. TestSettingsCIObservation verificou watch como padrão, ambos os valores e a recusa de valor inválido. Testes Settings e TestTheSettingsPageFollowsTheRegistry passaram.

- 2026-12-11: aberta como rascunho a pedido do operador, depois da triagem da rodada 26.
