---
slug: pose-retroactive-attribution-record
status: superseded
created_at: 2026-11-11
completed_at:
supersedes:
depends_on: 
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: minimal
changelog: none
delivers: capability:retroactive-attribution-record
---

# Spec: Registro de atribuição retroativa para histórico selado

## 1. Intent

### Goal

O motor aceita um registro assinado e versionado que reatribui caminhos de commits já publicados (compartilhados por vários trailers ou sem spec declarante) a uma spec, sem editar a seção Artifacts selada das specs fechadas.

### Business value

O `pose check --strict` do pose-dist falha com 19 erros "undeclared governed path" desde o fechamento do roadmap `pose-shared-runtime` (2026-11-10): o commit de congelamento `80b49143` cita seis specs e altera `resident_git_memo.go` e seu teste, que nenhuma spec fechada declara; `57e20957` (um trailer) alterou arquivos declarados por outras duas; `pose-project-agnostic-assessment-engines` tem dois casos próprios. Uma regra de motor para caminhos de commit compartilhado reduziu os erros de 19 para 14 mas não chega a verde (testado e descartado em 2026-11-11), e a seção Artifacts das specs fechadas é selada. O gap é de governança: o histórico publicado não pode ser reescrito, então a correção é um registro explícito, auditável e que não afrouxe o gate para commits futuros.

### Constraints

Preserve committed Artifacts sections and sealed provenance. Accept only a signature from a human principal explicitly registered as a maintainer.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: ADR primeiro: forma do registro (arquivo, assinatura, quem pode escrever), escopo (caminho + commit + spec declarante) e por que não uma regra implícita.
- R2: `pose index` e `pose artifact-check` leem o registro e deixam de reportar `undeclared` para o par (commit, caminho) reatribuído, com a razão e o autor visíveis no relatório.
- R3: O registro só cobre commits já existentes no momento da escrita; um commit novo com o mesmo problema continua reprovando.
- R4: Um registro que referencia commit ou spec inexistentes, ou um caminho que o commit não alterou, é recusado.
- R5: Os 19 erros do pose-dist são resolvidos por registros, e o `pose check --strict` do pose-dist passa.

## 3. Technical Plan

### Artifacts

- created: pose-mcp/internal/cli/artifact_attributions.go
- created: pose-mcp/internal/cli/artifact_attributions_test.go
- created: pose-mcp/internal/pose/artifact_attribution_index_test.go
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/surface_check.go
- modified: pose-mcp/internal/pose/index_generation.go
- modified: pose-mcp/internal/scaffold/distpolicy/distpolicy.go
- modified: pose-mcp/internal/scaffold/distpolicy/distpolicy_test.go
- created: .pose/policy/artifact-attributions.json
- created: .pose/policy/artifact-attributions.json.sig
- modified: .pose/policy/actions.json

### Tasks

- Verify the signed manifest and historical witnesses.
- Apply dispositions in the live delivery graph and scope checks.
- Register the production records following maintainer signature.
- Validate the full repository and request independent review.

### Delivery targets
- capability:retroactive-attribution-record module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/artifact_integrity.go

## 5. Decisions

See [the attribution ADR](../adr/2026-11-18-bind-retroactive-delivery-attribution-to-signed-git-ranges.md).

## 6. Validation

| Scenario | Required command | Expected evidence |
| --- | --- | --- |
| Verified record and unchanged provenance | `go -C pose-mcp test ./internal/cli -run '^TestRetroactiveAttribution' -count=1` | Only the exact undeclared finding is replaced with the signer and reason; the sealed provenance digest is unchanged. |
| Unknown path, missing or wrong key, bad signature, mismatched project or baseline, new range | Same command | Fail closed or leave the new finding in force as appropriate. |
| Index freshness | `go -C pose-mcp test ./internal/pose -run '^TestRetroactiveAttributionIndexBinding' -count=1` | Manifest appearance, changes and removal affect the binding; absent manifests preserve compatibility. |
| Repository integration | `pose index && pose index --verify && pose check --strict` | The 19 historical paths carry verified attribution records; the strict gate passes. |
| Affected module | `pose validate --strict --module pose-mcp --report` | Registered checks pass. |

### Requirement trace

- R1 [satisfied] adr:2026-11-18-bind-retroactive-delivery-attribution-to-signed-git-ranges
- R2 [satisfied] test:TestRetroactiveAttribution and test:TestRetroactiveAttributionIndexBinding
- R3 [satisfied] test:TestRetroactiveAttribution
- R4 [satisfied] test:TestRetroactiveAttribution
- R5 [satisfied] The maintainer's signed manifest covered the 19 strict findings. The candidate af5f01ef passed index verification and the strict structural gate with zero errors.

---

## 7. Final Report

### Delivered scope
The implementation verifies the maintainer's signature and applies the 19 historical dispositions. The independent review and CI are pending.

### Execution log
- 2026-12-06: substituída pela spec `pose-history-attribution-baseline` (ADR history-attribution-baseline), por decisão do mantenedor: a linha de base de histórico resolve o mesmo histórico sem chave nem assinatura e vale para todo projeto; F1 e F7 da revisão em lote deixam de se aplicar. O manifesto e o leitor foram removidos.
- 2026-12-04 (revisão em lote, run rrn-794f6248be7ddeca): F2 — o manifesto e a assinatura são lidos pelo resolvedor de layout; F3 — a leitura nativa abre sem seguir link e sem bloquear, e confere o objeto aberto; F4 — caracteres de controle no motivo são recusados; F5 — cada registro inválido devolve um erro tipado com índice, spec e campo; F6 — `witness_action` opcional vincula a ação do commit testemunha quando o intervalo a dobra (removido e recriado vira modificado). F1 (autoridade do assinante numa política independente da própria mudança) e F7 (os dois caminhos de pose-project-agnostic-assessment-engines) exigem a chave do mantenedor: matrícula autenticada e nova assinatura do manifesto. Ficam bloqueados até essa ação humana.
