# ADR: The .pose/ instance layout is organized by purpose

## Status
Proposed — 2026-12-02. Fecha a decisão da spec `pose-instance-layout-decision`,
a partir do briefing `knowledge:pose-instance-layout-and-migration`. A
implementação segue o roadmap `pose-instance-layout`.

## Context

Uma instância POSE guarda tudo no mesmo nível de `.pose/`. São 37 diretórios
no pose-dist, 34 no Harne8 e 7 numa instalação nova, misturando cinco coisas:
- intenção do projeto;
- regras de operação;
- estado retomável;
- prova selada;
- material derivado.

Isso tem três custos medidos:
1. **Desempenho.** Os nomes de evidências não dizem a que escopo pertencem,
   então cada operação de escopo abre todos os registros. Era ~um quarto
   da CPU do `pose check --strict` (2026-12-02).
2. **Autoridade misturada.** `indexes/` junta entradas que o operador
   edita (`validation-matrix.json`, `module-metadata.json`) com projeções
   que o motor regenera.
3. **Navegação.** Um agente precisa conhecer dezenas de diretórios para
   responder a perguntas comuns.

Já existem duas decisões que este layout precisa respeitar:
- O conjunto do índice é publicado e verificado por geração (ADR
  `index-sets-are-published-as-verified-generations`). O índice publicado
  continua versionado.
- A descoberta ativa é separada da resolução histórica (ADR
  `separate-active-spec-discovery-from-historical-artifact-resolution`).
  Mover um artefato não muda sua identidade nem transfere autoridade.

## Decision

### 1. Famílias

| Família | Propósito | Versionado |
|---|---|---|
| `project/` | intenção e decisões do projeto | sim |
| `governance/` | regras de operação e entradas editadas pelo operador | sim |
| `execution/` | estado retomável de trabalho em curso | sim |
| `evidence/` | prova durável, append-only | sim |
| `delivery/` | preparação e prova de entregas | sim |
| `knowledge/` | memória entre sessões e relatórios | sim |
| `index/` | conjunto publicado do índice e sua geração corrente | sim |
| `cache/` | tudo reconstruível e local | **não** |

Ficam na raiz de `.pose/`, como ponto fixo de descoberta:
- `project.json`, que passa a declarar `layout_version`;
- `schema-version`;
- `LICENSE` e `NOTICE`;
- `README.md`, novo.

### 2. Mapa antigo → novo

| Hoje | Layout 2 |
|---|---|
| `specs/`, `roadmaps/`, `adr/`, `capabilities/`, `changelogs/`, `assessments/` | `project/<mesmo nome>/` |
| specs `done` (arquivamento por padrão) | `project/specs/archive/` |
| `archive/` (Harne8) | `project/archive/` |
| `policy/`, `rules/`, `workflows/`, `templates/`, `review-profiles/` | `governance/<mesmo nome>/` |
| `indexes/validation-matrix.json`, `indexes/module-metadata.json`, `indexes/extensions.lock.json` | `governance/` |
| `docs.json`, `audit-redaction.yaml` (raiz, Harne8) | `governance/` |
| `starts/`, `actions/`, `investigations/`, `transfers/`, `closeout-plans/`, `review-attempts/`, `review-continuations/`, `delegate-runs/` | `execution/<mesmo nome>/` |
| `review-bundles/`, `review-attestations/`, `review-conclusions/`, `review-runs/`, `review-run-ledger/`, `review-run-proofs/`, `review-attribution-supplements/`, `review-ledgers/`, `reviews/`, `review-closeouts/`, `adjudications/`, `events/`, `docs-review.jsonl`, `parity/` | `evidence/` (ver item 3) |
| `review-private/` | decidido em `pose-review-private-placement` |
| `releases/`, `public/`, resultados de validação citados por selos | `delivery/` |
| `knowledge/`, `reports/`, `feedback/`, `contributions/`, `state/` | `knowledge/<mesmo nome>/` |
| `indexes/` (conjunto publicado e `generation.json`) | `index/` |
| `indexes/generations/` (histórico de gerações) | `cache/index-generations/`, depois de confirmado que nenhum leitor fixado precisa de gerações antigas; senão fica em `index/` com retenção |
| `results/` não citados por selo, memos do runtime, veredito reaproveitado, `bin/` (Harne8) | `cache/` |

### 3. Evidência por escopo e bundle

```
evidence/<kind>/<slug>/<bundle-id>/
  bundle.json
  attestations/<id>.json
  conclusions/<run-id>.json
  runs/<run-id>/{record.json, witness.json, proof.json, transcript, events.ndjson}
```

Os registros sem escopo (`events/`, `parity/`, ledgers legados) ficam em
`evidence/<nome>/`. A implementação é a spec
`pose-evidence-ledgers-keyed-by-scope`.

### 4. Um journal de realocação

Toda realocação do motor grava uma entrada no journal
`project/relocations/` (spec `pose-instance-relocation-journal`):
- caminho antigo e caminho novo;
- digest do conteúdo;
- operação e commit.

O journal vale tanto para a migração quanto para o arquivamento de specs.
A verificação histórica resolve por ele qualquer caminho gravado num
registro selado, e nenhum registro selado é reescrito.

### 5. Migração

- **Migrador único**, `pose migrate layout --dry-run | --apply | --resume`,
  com plano versionado, digest das entradas e etapas retomáveis.
- **O `pose update` invoca o mesmo plano** quando ele é inequívoco, e para
  com instruções diante de conflitos: arquivos fora da convenção, links,
  árvore suja, worktrees em outra versão, MCP residente.
- **A `layout_version: 2`** só é publicada depois de verificado o estado
  migrado, inclusive a verificação histórica.
- **Instalações novas** nascem na versão 2.

### 6. Compatibilidade

- Durante uma versão de transição, os leitores aceitam as duas versões,
  pelo resolvedor de caminhos (spec `pose-instance-path-resolver`), e os
  escritores gravam só na versão da instância.
- Um motor que não conhece a `layout_version` recusa com a instrução de
  atualizar.
- Projetos federados declaram cada um sua versão.

## Consequences

- O custo de leitura das evidências por escopo deixa de crescer com o total
  de registros do projeto.
- `.pose/README.md` passa a ensinar os percursos comuns por família.
- Todo consumidor de caminhos de `.pose/` (motor, CLI, MCP, scaffold,
  extensões, CI, Action, docs, scripts e o Conductor e o Harness do Harne8)
  é atualizado pelas specs do roadmap. Ver `harne8-adopt-instance-layout`.
- A migração toca quase todo leitor. Por isso o resolvedor de caminhos vem
  antes do migrador.

## Falsifiers

- Uma verificação histórica que passa antes e falha depois da migração na
  mesma evidência.
- Uma instância migrada cujo `pose check --strict` dá achados diferentes do
  estado anterior, fora os caminhos.
- Uma pergunta comum (retomar uma spec, verificar uma revisão, achar a
  evidência de uma entrega) que exija mais caminhos que antes.
