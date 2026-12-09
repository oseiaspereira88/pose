---
slug: pose-cli-main-takes-working-directory
status: done
created_at: 2026-12-02
completed_at: 2026-12-09
supersedes:
depends_on:
remediates:
priority: 4
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:engine-tests-in-parallel-slices
---

# Spec: Os testes Go do motor rodam em fatias paralelas

## 1. Intent

### Goal

Os testes Go do motor rodam, na matriz de validação, em fatias que a matriz executa ao mesmo tempo, em vez de um único processo que roda as suítes uma depois da outra.

### Business value

A check `test` da matriz do pose-dist rodava `test-engine-go.sh` sem argumento: `internal/cli` (~200 s, serial) e as duas metades de `internal/pose`, uma depois da outra, num único processo da matriz. Mesmo com `machine.jobs all`, essa check deixava a máquina ociosa e dominava a rodada (follow-up de `pose-cli-test-wall-time`).

### Constraints

O plano original desta draft era fazer o `Main` receber o diretório de trabalho para os testes de `internal/cli` usarem `t.Parallel()`. A medição de 2026-12-02 mostrou que o diretório não é o obstáculo: há 9 trocas de diretório em 7 arquivos de teste, mas 203 `t.Setenv` (que o Go recusa em teste paralelo) e estado global espalhados por 1.389 testes. Fatiar por nome de teste dá o paralelismo sem mudar teste nenhum; o `Main` com diretório explícito fica como follow-up. Os modos que o CI (`all`) e o Harne8 (`other`, `pose-0`, `pose-1`) usam continuam iguais.

### Non-goals

`t.Parallel()` dentro dos pacotes; mudar o CI, que roda `all`.

## 2. Requirements

- R1: `test-engine-go.sh` aceita `rest` (todos os pacotes menos `internal/pose` e `internal/cli`), `pose-K-of-N` e `cli-K-of-N` (a K-ésima de N fatias, por nome de teste em ordem), confere que o Go seleciona exatamente os testes da fatia e recusa modos inválidos.
- R2: As N fatias de um pacote cobrem todos os seus testes, cada um uma vez.
- R3: A matriz do pose-dist roda `test` (agora `rest`) e quatro fatias de cada pacote como checks separadas; o tempo da suíte cai, medido.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/version/engine_suite_cover_test.go
- created: .pose/reports/2026-12-05-engine-test-slices-timing.md
- modified: scripts/test-engine-go.sh
- modified: .pose/indexes/validation-matrix.json

### Delivery targets
- capability:engine-tests-in-parallel-slices module:pose-mcp profile:composed-capability entrypoint:scripts/test-engine-go.sh

## 5. Decisions
- D1: Fatias por nome de teste em vez de `t.Parallel()`. Motivo: o obstáculo é o `t.Setenv` e o estado global, não o diretório; fatiar não muda teste nenhum.
- D2: A check `test` continua existindo (agora roda `rest`), porque traces de specs citam `check:test`.
- D3: Quatro fatias por pacote: com 16 threads, as 9 checks cabem juntas e a mais lenta leva ~143 s.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Rodar as 9 fatias juntas; conferir que cada pacote é coberto exatamente uma vez; conferir que modos inválidos saem com 2.

### Requirement trace
- R1 [satisfied] check:test
- R2 [satisfied] test:TestValidationMatrixSlicesCoverEachPackageExactlyOnce
- R3 [satisfied] report:.pose/reports/2026-12-05-engine-test-slices-timing.md

### Execution log
- 2026-12-09 (rodada 19): `engine_suite_cover_test.go` passa de `modified` a `created`: ele nasce em a3da6c280, dentro do change set, e o selo o recusava como não declarado com a ação errada.
- 2026-12-06: o runner repete no fim, quando um pacote reprova, as linhas `--- FAIL` e `panic:`, porque a `validate` mostra só o fim da saída de uma check reprovada (uma falha do `mcpserver` sob a carga da `validate` não pôde ser identificada por isso, e não se reproduziu isolada).
- 2026-12-06 (follow-ups da rodada 6 julgados pelo mérito, spec `pose-follow-ups-judged-on-merit`): corrigidos slice-log-misclassified (a seleção vazia é lida da linha de resultado do pacote do Go), slice-platform-fallback (o comando sugerido roda da raiz do repositório), slice-matrix-cover (teste de que a matriz roda `rest` uma vez e cada fatia K de um único N exatamente uma vez, com controles de lacuna e duplicata), slice-requirement-trace (R2 aponta esse teste, R3 o relatório de tempos) e slice-json-inventory (resolvido pelo `GOENV=off`: nenhum flag gravado é lido, nem JSON nem outro). O mesmo arquivo de teste exige a suíte do motor nos dois pontos de entrada (shard-parity-removal da spec de shards).
- 2026-12-06 (revisão em lote, rodada 6, run rrn-a364cc9e329fb434): slice-saved-goflags-skip — o runner também desliga o arquivo de ambiente do Go (`GOENV=off`), então flags gravados com `go env -w` não alcançam as invocações; os demais já são follow-ups da rodada 5.
- 2026-12-05 (revisão em lote, rodada 5, run rrn-9444ac463ab7d304, sob a regra de convergência do mantenedor): slice-go-flags e slice-inventory-timeout — o runner ignora `GOFLAGS` inteiro, porque o Go aceita flags de seleção e de prazo em grafias que nenhum filtro de shell enumera, e a listagem do inventário tem prazo explícito. Os achados baixos ficam como follow-ups.
- 2026-12-05 (R3, rodada 4 F3): a mesma carga medida em dois arranjos, no commit 5b732fd3, em `.pose/reports/2026-12-05-engine-test-slices-timing.md`: 654,3 s em sequência e 192,2 s com as nove fatias da matriz ao mesmo tempo (3,4×).
- 2026-12-05 (revisão em lote, rodada 4, run rrn-c5e2a5519e0b9859): F1 — flags de seleção herdadas por `GOFLAGS` (`-run`, `-skip`, `-list`, `-bench`) são removidas, e uma seleção que não roda nenhum teste falha; F2 — o runner declara e aplica seu contrato de plataforma (Linux e macOS), recusando as outras com a instrução de rodar `go test ./...`; F3 (medição do ganho com a mesma carga e os mesmos workers) será refeita antes da rodada 5.
- 2026-12-04 (revisão em lote, rodada 3, run rrn-a29d47c2c147dcfd): B1 — `inherit_errexit` só é ligado onde o Bash o tem; cada substituição já confere o próprio status, então o Bash 3.2 do macOS faz as mesmas verificações.
- 2026-12-04 (revisão em lote, run rrn-8f0d93162e8e2e1b): F1 — `inherit_errexit` e o status de cada substituição propagam falhas de inventário; F2 — cada exclusão é resolvida uma vez, falha na consulta para o run, e toda exclusão tem de ser aplicada; F3 — o modo de fatia é casado inteiro, com decimais limitados, e modos como `cli-0-of-2-of-4` ou `pose-1-of-9999` saem com 2; F4 — as fatias voltam ao prazo de 10 minutos de cada processo. F5 e F6 ficam como follow-ups.
- 2026-12-02: as 9 fatias rodaram juntas em 143 s (rest 15 s; cli 74–83 s; pose 131–143 s). Inventário: `internal/cli` 348+347+347+347 = 1.389 testes; `internal/pose` 446+446+446+445 = 1.783. `cli-4-of-4`, `pose-x-of-2`, `cli-0-of-0` e um modo desconhecido saem com 2. Para comparação, `go test ./...` inteiro levava ~470 s, e a check `test` serial era a mais longa da matriz. A revisão e o fechamento aguardam o lote.
- 2026-12-08 — o prepare da rodada 15 recusou o selo por um artefato não declarado; pose-mcp/internal/version/engine_suite_cover_test.go passa a constar em Artifacts.

## 7. Final Report

### Delivered scope
Fatias `rest`, `cli-K-of-N` e `pose-K-of-N` no script de testes do motor e nove checks paralelas na matriz.

### Files and modules changed
`scripts/test-engine-go.sh`, `.pose/indexes/validation-matrix.json`.

### Validation executed
As nove fatias juntas; o inventário de cobertura; os modos inválidos. Revisão e fechamento aguardam o lote.

### Residual risks
Um teste que dependa de outro rodar antes no mesmo processo pode passar a falhar numa fatia; nenhum falhou.

### Follow-ups
- [open] GOFLAGS=-json wraps the test names in JSON records, which the plain-name filter drops (batch review round 5, slice-json-inventory). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The substring check rejects a successful test that prints 'no tests to run' in ordinary output (batch review round 5, slice-log-misclassified). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The unsupported-platform message tells callers to run go test ./ (batch review round 5, slice-platform-fallback). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The configured slices cover every name today, but no collective guard detects replacing a required slice with a duplicate or omitting one (batch review round 5, slice-matrix-cover). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The trace cites rest for R1 and a single slice each for R2 and R3 (batch review round 5, slice-requirement-trace). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Check the combined slice indices the validation matrix configures, so a duplicated mode paired with a missing one fails before a green matrix (batch review F5). (owner:@pose-maintainers crit:low review:2026-12-31)
- [open] Trace each requirement to invalid-mode results, the combined inventories and the measured runs (batch review F6). (owner:@pose-maintainers crit:low review:2026-12-31)
- [open] Fazer o `Main` da CLI receber o diretório de trabalho e reduzir o `t.Setenv` e o estado global dos testes de `internal/cli`, para eles poderem usar `t.Parallel()` (follow-up de `pose-cli-test-wall-time`, adiado por esta spec). (owner:@pose-maintainers crit:low review:2027-01-31)
