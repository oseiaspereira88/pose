---
slug: pose-validate-derives-integration-checks
status: in-progress
created_at: 2026-12-16
completed_at:
supersedes:
depends_on:
remediates:
priority: 20
components: pose-mcp
task_type: improvement
surface: minimal
---

# Spec: O validate responde os checks de integração pelas fatias

## 1. Intent

### Goal

Um check de integração que é só `go test <pacotes> -run <padrão> -count=1` não roda de novo os testes que as fatias da suíte já rodaram e passaram na mesma execução: o validate o responde pelas fatias e diz quais.

### Business value

No validate completo (medido em 2026-12-16), 206 checks assim gastavam 1764 s de CPU repetindo testes que as fatias `pose-K-of-4`, `cli-K-of-4` e `rest` acabavam de rodar, numa máquina já saturada: a parede era 321 s e a soma dos checks 4750 s.

### Constraints

Só deriva o que é exatamente o mesmo teste na mesma árvore e no mesmo modo: sem `-race`, sem flag a mais, sem ambiente próprio, sem `GOFLAGS`, sem subteste no padrão. Uma fatia que falhou, cobertura incompleta, registro ilegível ou seleção vazia não respondem nada: o check roda como antes. O resultado derivado diz de quais checks veio.

### Non-goals

Derivar os checks `-race` (outro modo de build). Mudar a matriz ou as fatias.

## 2. Requirements

- R1: Um check que não é o próprio `go` recebe em `POSE_VALIDATE_TEST_RECORD` um arquivo onde pode listar os testes que rodou (cabeçalho, `shard k n` opcional, saída de `go test -list`); `scripts/test-engine-go.sh` o escreve nas fatias e no `rest`, e os testes não o veem. Um registro com qualquer outra linha é ilegível.
- R2: Um pacote conta como rodado quando um check que passou o rodou inteiro, ou quando todas as n fatias dele passaram.
- R3: Só é derivável um `go test` de pacotes `./…` do módulo com `-run` e `-count=1` e nada mais.
- R4: Um check derivável espera os outros; se todos os seus pacotes foram rodados e o padrão seleciona ao menos um teste deles, passa com `derived_from`; senão roda.
- R5: No validate completo do motor, os checks derivados somam o mesmo veredito (244 aprovados) e a parede e a CPU caem, medidas.

## 3. Technical Plan

`validate_derive.go` lê o registro, monta a cobertura e responde o check; o dispatch adia os checks deriváveis até o fim dos outros. O script grava o registro só depois que a fatia passou. POSE.md (e pt-BR) documenta o contrato.

### Artifacts
- created: pose-mcp/internal/cli/validate_derive.go
- created: pose-mcp/internal/cli/validate_derive_test.go
- modified: pose-mcp/internal/cli/validate.go
- modified: pose-mcp/internal/cli/validate_results.go
- modified: scripts/test-engine-go.sh
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- created: .pose/starts/pose-validate-derives-integration-checks.json

## 6. Validation

### Strategy

Testes unitários por requisito, mutantes (8 de 9 mortos; o sobrevivente era uma recusa redundante, removida, e o caso `-count=2` foi acrescentado) e um validate completo medido antes e depois.

### Requirement trace
- R1 [satisfied] test:TestATestRecordIsReadStrictly
- R2 [satisfied] test:TestOnlyAWholePackageCoversAPlainCheck
- R3 [satisfied] test:TestOnlyAPlainGoTestIsDerived
- R4 [satisfied] test:TestAPlainCheckIsAnsweredByTheSlicesOrRuns
- R5 [satisfied] manual: validate --strict completo: 203 checks derivados, 244 aprovados; parede 321 s → 212 s, soma dos checks 4750 s → 2317 s

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.

### Execution log
- 2026-12-16: R1-R5: slices record what they ran; plain integration checks are answered by them; full validate 321 s → 212 s wall, 4750 s → 2317 s checks.
- 2026-12-16: R1-R5: slices record what they ran; plain integration checks are answered by them; full validate 321 s -> 212 s wall, 4750 s -> 2317 s checks
