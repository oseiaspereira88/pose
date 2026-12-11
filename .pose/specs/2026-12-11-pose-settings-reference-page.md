---
slug: pose-settings-reference-page
status: draft
created_at: 2026-12-11
completed_at:
supersedes:
depends_on: pose-review-batch-parallelism-follows-its-groups
remediates:
priority: 3
components: pose-mcp
task_type: feature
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

Traduzir a página. Mudar o comportamento de alguma setting.

## 2. Requirements

- R1: Cada definição do registro ganha um texto de referência (valores, limites, interações e quando mudar), além da descrição de uma linha.
- R2: `go generate` escreve `docs-site/docs/settings.md` a partir do registro, com uma seção por chave em ordem, incluindo tipo, valores aceitos, mínimo e padrão; a página entra na navegação do docs-site.
- R3: Um teste reprova quando a página não é a que o gerador produz agora, e quando uma definição do registro não tem texto de referência.
- R4: `pose settings --help`, a linha da CLI em `cli.md` e as menções no POSE.md apontam para a página.

## 3. Technical Plan

Campo `Reference` em `SettingDefinition`, preenchido para as chaves atuais. Gerador junto ao do scaffold (`go generate ./internal/scaffold`) renderiza a página. Teste de drift no mesmo pacote do registro. Entrada `Settings: settings.md` no `mkdocs.yml`.

### Artifacts
- created: .pose/specs/2026-12-11-pose-settings-reference-page.md

## 4. Tasks

- [ ] Texto de referência por chave (R1)
- [ ] Gerador e página (R2)
- [ ] Teste de drift e de cobertura (R3)
- [ ] Ponteiros no help, na CLI e no manual (R4)

## 5. Decisions
- D1: A página é gerada, não escrita à mão, porque as chaves mudam com o motor e uma página à mão já ficou para trás (o help só cita `gates.*`).

## 6. Validation

### Strategy
O teste de drift compara a página com a saída do gerador. O teste de cobertura falha com uma definição sem referência. Uma mutação que remove a seção de uma chave reprova o primeiro.

## 7. Final Report

### Delivered scope

### Execution log
- 2026-12-11: spec aberta a pedido do usuário, depois da pergunta sobre o paralelismo acima do número de grupos mostrar que o comportamento das settings só se lia no código.
