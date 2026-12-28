---
slug: pose-settings-inventory-separates-settings-from-policy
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
delivers: capability:pose-settings-inventory-separates-settings-from-policy
---

# Spec: Inventário de settings separa setting de policy

## 1. Intent

### Goal
Um critério escrito decide o que é setting (preferência do operador que não muda o que conta como evidência) e o que é policy (contrato que muda o que conta como evidência), e um inventário aplica esse critério aos comportamentos hoje fixos no código ou em memória de agente.

### Business value
A sessão de 2026-12-11 encontrou preferências que só existiam como hábito do agente: não esperar o CI, faixa de correção separada do lote, tamanho máximo de grupo. Algumas viraram settings; outras continuam implícitas, e não há regra para decidir quando uma escolha deve ser setting, policy ou nenhuma das duas.

### Constraints
Settings vivem em `.pose/policy/settings.json` e passam por `pose settings`; nenhuma setting rebaixa um piso de policy.

### Non-goals
Transformar policy existente em setting.

## 2. Requirements

- R1: Um ADR registra o critério: setting é escolha do operador que não muda o resultado de um gate nem o que conta como evidência; policy muda; um piso de policy limita uma setting (como `review.independence_default` acima do piso de `review.json`).
- R2: Um inventário em `docs-site/docs/` lista cada setting atual e cada candidato (comportamento fixo no código, flag repetida em todo uso, preferência em memória de agente), com a classificação e o motivo.
- R3: Cada candidato classificado como setting vira requisito de uma spec própria ou desta; os classificados como policy ou nenhum dos dois ficam com o motivo no inventário.
- R4: `pose settings --json` expõe, por setting, padrão, valor, origem e se um piso de policy a limita.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-settings-inventory-separates-settings-from-policy.json
- created: .pose/project/adr/2026-12-27-settings-and-policy-boundaries.md
- created: docs-site/docs/settings-inventory.md
- modified: docs-site/mkdocs.yml
- modified: pose-mcp/internal/cli/settings_cmd.go
- modified: pose-mcp/internal/cli/settings_cmd_test.go

### Decisions

[Settings and policy boundaries](../adr/2026-12-27-settings-and-policy-boundaries.md)

### Delivery targets

- capability:pose-settings-inventory-separates-settings-from-policy module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Registrar o critério e as alternativas no ADR.
- [x] Conferir inventário com o registro da engine.
- [x] Rastrear candidatos e motivar descartes.
- [x] Expor e testar o piso na listagem JSON.

## 6. Validation

### Strategy
Cada requisito tem um teste ou uma verificação determinística que reprova antes da mudança.

### Requirement trace

- R1 [satisfied] report:.pose/project/adr/2026-12-27-settings-and-policy-boundaries.md
- R2 [satisfied] test:TestSettingsInventoryFollowsRegistry
- R3 [satisfied] test:TestSettingsInventoryFollowsRegistry report:docs-site/docs/settings-inventory.md
- R4 [satisfied] test:TestSettingsListPolicyFloor

## 7. Final Report

### Execution log
- 2026-12-27. R4. TestSettingsListPolicyFloor falhou antes por campo ausente e passou após a mudança. Sete testes da CLI, go vet ./internal/cli e go build ./cmd/pose passaram. pose settings --json mostrou preferência vendor e piso session nesta instância. O campo policy_floor usa none quando ausente e unknown para política ilegível. Sem revisão ou fechamento.
- 2026-12-27. R2 e R3. Conferência das 14 chaves contra pose settings --json e das referências de candidatos contra as specs versionadas. A faixa de correção já é um fluxo explícito de pose fixes.
- 2026-12-27. R1. Início atômico registrado. Verificação textual do critério, evidência, precedência e exemplo de piso no ADR passou.

- 2026-12-11: aberta como rascunho a pedido do operador, depois da triagem da rodada 26.
