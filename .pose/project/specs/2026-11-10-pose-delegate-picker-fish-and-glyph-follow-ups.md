---
slug: pose-delegate-picker-fish-and-glyph-follow-ups
status: in-progress
created_at: 2026-11-10
completed_at:
supersedes:
depends_on: pose-delegate-picker-and-claude-runs
remediates:
priority: 3
components: pose-mcp
task_type: bugfix
delivers: capability:pose-delegate-picker-fish-and-glyph-follow-ups
---

# Spec: Follow-ups do seletor de runs: fish, glifos e a matriz

## 1. Intent

### Goal

O seletor de `pose delegate watch` escapa `\\` num caminho do pose sob fish, mede largura em células e tem o teste novo na matriz.

### Business value

A revisão do seletor deixou quatro follow-ups baixos: o caminho do pose com barra invertida é alterado pelo fish dentro de aspas simples; o teste do fish é pulado em silêncio onde ele não existe; os glifos da lista têm largura ambígua em terminais CJK e a largura é contada em pontos de código; o padrão `-run` do `delegate-picker-integration` não inclui `TestThePickerRowsAlignEveryStateAndTheArgumentsHideTheID`.

### Constraints

Rascunho escrito em 2026-11-10 a partir das pendências da sessão da B35; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O comando do preview resiste a um caminho com `\\` sob um shell de login fish (testado onde há fish, com falha explícita em CI).
- R2: A largura da coluna de estado conta células e não pontos de código.
- R3: O padrão `-run` da matriz cobre os testes do seletor.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-delegate-picker-fish-and-glyph-follow-ups.json
- modified: pose-mcp/internal/cli/delegate_watch.go
- modified: pose-mcp/internal/cli/delegate_watch_picker_test.go
- modified: .pose/governance/validation-matrix.json

### Delivery targets

- capability:pose-delegate-picker-fish-and-glyph-follow-ups module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Testar e corrigir o caminho do preview para fish e sh.
- [x] Medir células da coluna por largura Unicode e localidade.
- [x] Cobrir todos os testes do seletor na matriz.

- [ ] Revisão independente e fechamento em etapa posterior.

## 6. Validation

### Strategy

Executar o preview com caminhos contendo espaços, aspas e barras invertidas em sh e fish. Conferir alinhamento em CJK e caracteres combinantes. Rodar o padrão exato da matriz com race e verificar o pacote.

### Requirement trace

- R1 [satisfied] test:TestThePickerPreviewIsOnePOSIXWordTheLoginShellCanParse
- R2 [satisfied] test:TestThePickerCellsRespectWideCombiningAndAmbiguousGlyphs
- R3 [satisfied] test:TestThePickerRowsAlignEveryStateAndTheArgumentsHideTheID

## 7. Final Report

### Execution log

- 2026-12-27. R1. O caminho com barras consecutivas, apóstrofo, espaço, dólar e barra final falhou no fish 4.0.2 por aspas desbalanceadas. Com as barras escapadas fora das aspas, sh e fish executaram o preview. O teste com CI=true passou e exige fish em CI.
- 2026-12-27. R2. TestThePickerCellsRespectWideCombiningAndAmbiguousGlyphs e os testes de linhas, estado e seleção passaram sob LC_ALL=ja_JP.UTF-8. A largura ambígua usa LC_ALL, LC_CTYPE ou LANG. TestDelegateWatchPicksARun precisou de XDG_STATE_HOME privado fora do sandbox, que remapeia o dono de /.
- 2026-12-27. R3. Os cinco testes de delegate-picker-integration passaram via argumentos da matriz com -race e CI=true. Build e vet da CLI passaram.
