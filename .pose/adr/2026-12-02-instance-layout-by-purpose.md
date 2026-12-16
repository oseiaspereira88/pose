# ADR: The .pose/ instance layout is organized by purpose

## Status
Proposed — 2026-12-02. Fecha a decisão da spec `pose-instance-layout-decision`,
a partir do briefing `knowledge:pose-instance-layout-and-migration`. A
implementação segue o roadmap `pose-instance-layout`.

## Context

Uma instância POSE guarda tudo no mesmo nível de `.pose/`. São 37 diretórios
no pose-dist, 34 no Harne8 e 17 numa instalação nova (16 com o motor da base desta decisão), misturando cinco coisas:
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
| `review-bundles/`, `review-attestations/`, `review-conclusions/`, `review-runs/`, `review-run-ledger/`, `review-run-proofs/`, `review-attribution-supplements/`, `review-triage/`, `review-ledgers/`, `reviews/`, `review-closeouts/`, `adjudications/`, `events/`, `docs-review.jsonl`, `parity/` | `evidence/` (ver item 3) |
| `review-private/` | fica onde está até `pose-review-private-placement` decidir; o migrador o lista como entrada que fica e não o move (no Harne8 são 47 mil arquivos e 6,8 GB, ignorados pelo Git) |
| `private-evidence/` (no pose-dist, só `private-evidence/legacy-cleanup/` é ignorado pelo Git; o diretório inteiro não tem regra própria) | fica onde está, como `review-private/`, até a mesma spec decidir; nada do motor o lê, e a proteção do diretório inteiro, se for a intenção, é decisão dessa spec |
| `releases/`, `public/`, resultados de validação citados por selos | `delivery/` |
| `knowledge/` | `knowledge/` (fica onde está; é a raiz da família) |
| `reports/`, `feedback/`, `contributions/`, `state/` | `knowledge/<mesmo nome>/` |
| `indexes/` (conjunto publicado e `generation.json`) | `index/` |
| `indexes/task-map.json` (entregue pelo scaffold e mantido à mão; nenhum comando o regenera, e fica fora da geração publicada) | `index/task-map.json`, movido com o diretório; continua fora da geração até uma spec o incluir |
| `indexes/generations/` (histórico de gerações) | `index/generations/`, movido com o diretório. A spec `pose-instance-layout-switch` decide se vai para `cache/` (confirmando que nenhum leitor fixado precisa de gerações antigas) e move junto as regras do `.gitignore` e os locks do runtime que citam o caminho antigo |
| `results/` (todos) | `delivery/results/`: o migrador não distingue um resultado citado por selo de um não citado, e um resultado só é descartável quando nenhum selo, bundle ou índice o cita; a retenção dos não citados fica para uma spec de retenção (decisão da revisão em lote de 2026-12-04, que substitui a divisão entre `delivery/` e `cache/`) |
| memos do runtime, veredito reaproveitado, `bin/` (Harne8) | `cache/` |

O inventário medido das três instâncias (pose-dist, Harne8 e uma instalação nova de 2026-12-04), com arquivos, bytes, família, autoridade, sigilo, retenção e os leitores e escritores do motor de cada entrada, está em [`.pose/reports/2026-12-04-instance-layout-inventory.md`](../reports/2026-12-04-instance-layout-inventory.md), gerado pelo script ao lado dele.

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
- digest do conteúdo, para um arquivo; para um diretório inteiro, que é o
  que o migrador move, a entrada grava `directory` e não confere conteúdo;
- operação e commit.

O conteúdo de um caminho selado movido com o diretório é conferido pelo
selo que o cita, lido no caminho novo pelo journal, e não pela entrada do
journal.

O journal vale tanto para a migração quanto para o arquivamento de specs.
A verificação histórica resolve por ele qualquer caminho gravado num
registro selado, e nenhum registro selado é reescrito. A precedência de
busca de um caminho gravado é:
1. o próprio caminho gravado, quando ainda existe e o layout não o grafa
   em outro lugar;
2. a cadeia do journal, cujo fim tem de ter o digest que o journal
   registra, o mesmo em todos os saltos de arquivo; um diretório movido
   inteiro vale para os arquivos dentro dele;
3. a grafia do layout da instância, para um caminho do vocabulário do
   layout 1 que nenhuma entrada do journal nomeia.

Um caminho que o journal move para dois lugares é recusado
(`ErrRelocationConflict`), e um destino cujo conteúdo não tem o digest
registrado também; nunca se cai em outra grafia depois de uma recusa.

### 5. Migração

Três estratégias foram comparadas:

| Estratégia | Custo | Cobertura | Risco |
|---|---|---|---|
| Só instalações novas nascem no layout 2 | nenhum código de migração | nenhuma instância existente (pose-dist, Harne8 e as adotantes ficam no layout 1 para sempre) | dois layouts para manter indefinidamente em todo leitor |
| Migração explícita (`pose migrate layout`) | o migrador, sua prévia e retomada | as instâncias cujo operador roda o comando | instâncias esquecidas no layout 1; leitores dos dois layouts sem prazo |
| Migração explícita, também invocada pelo `pose update` quando inequívoca | o migrador mais a integração com o update | toda instância que atualiza o motor | uma migração automática que pare no meio; mitigado por plano com digest, retomada e recusa diante de conflito |

Escolhida a terceira: tem a cobertura de que o resolvedor precisa para um dia
deixar de ler o layout 1, com o mesmo migrador da segunda.


- **Migrador único**: `pose migrate layout --dry-run` mostra o plano e o
  digest dele; `pose migrate layout --apply --plan-digest <digest>` aplica
  esse plano, e a mesma invocação, com o digest gravado, retoma uma
  aplicação interrompida (não há `--resume`). Plano versionado, digest das
  entradas e etapas retomáveis.
- **O `pose update` invoca o mesmo plano** quando ele é inequívoco, e para
  com instruções diante de conflitos: arquivos fora da convenção, links,
  árvore suja, worktrees em outra versão, MCP residente.
- **A `layout_version: 2`** só é publicada depois de verificados os
  movimentos: o migrador (`pose-instance-layout-migrator` R2) verifica,
  antes de publicar, cada movimento — o destino, o tipo, o fingerprint
  aprovado e o registro no journal, inclusive os feitos numa execução
  anterior. A verificação histórica dos registros selados não roda na
  publicação: é o ensaio do R4 da mesma spec, em cópias reais, e é um gate
  anterior e separado — a adoção numa instância exige esse ensaio verde, e
  a aplicação só deixa de ser recusada com a spec
  `pose-instance-layout-switch`.
- **Barreira para motores anteriores (parcial, medida em 2026-12-04).** Um
  motor já distribuído ignora `layout_version`, mas recusa um
  `.pose/project.json` com `schema_version` diferente de 1 onde resolve a
  identidade do projeto, e o `pose check` recusa um `.pose/schema-version`
  maior que o seu. A migração do `pose-instance-layout-migrator` publica
  só `layout_version: 2` e não muda `schema_version` nem
  `.pose/schema-version`. Publicar `schema_version: 2` no `project.json` e
  `2` em `.pose/schema-version` fica adiado, junto com os arquivos-barreira
  abaixo, para a spec `pose-instance-layout-switch` (R7). Medido com o motor
  da base (84415dc) numa instância que já os tivesse:
  - `new-spec`, `index` e `check` param;
  - `state init`, `new-adr` e `new-roadmap` terminam com sucesso e gravam
    em `.pose/state`, `.pose/adr` e `.pose/roadmaps`;
  - `knowledge-check` e `followups` leem sem recusar.

  Esse comportamento não impede que um motor anterior grave caminhos do
  layout 1 numa instância migrada. **Decisão (mantenedor, 2026-12-04):** a
  migração deixa, no caminho antigo de cada diretório movido, um arquivo
  regular com o texto do destino. Um motor anterior não consegue criar o
  diretório no lugar desse arquivo, então falha ao gravar, e um leitor
  anterior encontra um arquivo onde esperava um diretório. O motor novo
  ignora esses arquivos e os recusa como conteúdo. A implementação é da spec
  `pose-instance-layout-switch` (R7), antes de a migração automática ser
  ligada.
- **Instalações novas** nascem na versão 2, com `schema_version: 2` e os
  mesmos arquivos-barreira da migração. **Decisão (mantenedor,
  2026-12-16):** o schema 2 sozinho não basta numa instalação nova. Medido
  com o v7.4.1 numa instalação nova no layout 2 sem barreira, `new-spec`,
  `index` e `check` recusam, mas `state init` grava `.pose/state`. Com os
  arquivos-barreira, ele falha (`mkdir .pose/state: not a directory`). O
  `pose check` e o `pose update` exigem a barreira em toda instância no
  layout 2, migrada ou nova.

### 6. Compatibilidade

- Durante uma versão de transição, os leitores aceitam as duas versões,
  pelo resolvedor de caminhos (spec `pose-instance-path-resolver`), e os
  escritores gravam só na versão da instância.
- Um motor que não conhece a `layout_version` não recusa por ela: ele a
  ignora (seção 5). Só os comandos que conferem `schema_version` recusam, e
  os arquivos-barreira fazem uma gravação nos caminhos do layout 1 falhar
  com um erro comum do sistema de arquivos, não com a instrução de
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
