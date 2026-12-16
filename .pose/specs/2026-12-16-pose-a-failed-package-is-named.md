---
slug: pose-a-failed-package-is-named
status: in-progress
created_at: 2026-12-16
completed_at:
supersedes:
depends_on:
remediates:
priority: 20
components: pose-mcp
task_type: bugfix
surface: minimal
---

# Spec: Um pacote que falhou sem teste é nomeado

## 1. Intent

### Goal

Quando um pacote de `go test` falha sem nenhum `--- FAIL` (o binário saiu por `os.Exit`, `log.Fatal` ou corrida detectada), o resumo do validate nomeia o pacote e o trecho mostra as linhas que precederam o seu resultado.

### Business value

Em 2026-12-16 o passo `test` (`rest`) do publish falhou e o resumo só disse `failed: pose-mcp/go/test`; o trecho mostrou as últimas linhas, todas `ok`, e o pacote que falhou não apareceu nem no `validation.log` guardado. Rodado sozinho, o passo passou, e não houve como saber o que falhou sem rodar de novo, o que o R5 e o R6 de `pose-operator-flow-gaps-of-2026-12-15` deviam evitar.

### Constraints

Um pacote cujos testes falharam continua nomeado pelos testes, não pelo pacote. O trecho segue limitado a 40 linhas.

### Non-goals

Guardar a saída inteira de cada check (o `validation.log` guarda a saída do validate).

## 2. Requirements

- R1: Uma linha `FAIL <pacote> <tempo>` sem `--- FAIL` antes dela no mesmo pacote nomeia o pacote no resumo, e o trecho mostra até 15 linhas desde o resultado do pacote anterior até ela.

## 3. Technical Plan

`goTestPackageFailure` e `goTestPackageResult` em `validate.go`, usados por `failedTestsIn` e `failureExcerpt`.

### Artifacts
- modified: pose-mcp/internal/cli/validate.go
- modified: pose-mcp/internal/cli/validation_cost_test.go
- created: .pose/starts/pose-a-failed-package-is-named.json

## 6. Validation

### Strategy

Teste com saída de três pacotes (um que passou, um que saiu sem teste, um com teste falho) e mutantes mortos (pacote nomeado mesmo com testes, falta do recuo, recuo que atravessa o pacote anterior).

### Requirement trace
- R1 [satisfied] test:TestAPackageThatFailedWithNoTestIsNamed test:TestAFailedCheckShowsItsFailuresNotItsLastLines

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.

### Execution log
- 2026-12-16: R1: the publish of 2026-12-16 failed in the rest step with no package named.
