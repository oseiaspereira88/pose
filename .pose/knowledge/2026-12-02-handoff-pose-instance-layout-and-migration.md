---
type: handoff
slug: pose-instance-layout-and-migration
owner: @pose-maintainers
sensitivity: public-internal
created_at: 2026-12-02
last_reviewed_at: 2026-12-02
expires_at: 2027-01-01
source_refs:
  spec: "spec:pose-instance-layout-decision"
  workflow: .pose/workflows/refactor.md
  commands:
    - "pose knowledge-check --strict"
    - "pose check --strict --timings"
    - "pose migrate v7 --dry-run --json"
    - "pose knowledge-suggest reorganizar diretórios migração instância"
  external_sources: []
---

# Layout e migração da instância .pose/

## Contexto

O `.pose/` de uma instância guarda, no mesmo nível, configuração, intenção
do projeto, estado de execução, evidências seladas, entregas e material
derivado. O mantenedor quer reorganizá-lo por propósito, aceita quebrar a
compatibilidade de caminhos e quer que o `pose update` possa aplicar a
migração. Este briefing é a proposta consolidada para essa frente. Ele
substitui o rascunho inicial, que levantava hipóteses sem medição.

Coordene com o briefing de arquitetura do motor
(`knowledge:pose-dist-architecture-and-capability-map`): o layout persistido
e a divisão do código por capacidade compartilham o mesmo inventário de
leitores e escritores.

## Diagnóstico (medido em 2026-12-02, `main` do pose-dist com o lote integrado)

- **Dispersão.** São 37 diretórios imediatos em `.pose/` no pose-dist e 34
  no Harne8. Dezesseis começam com `review-` e pertencem a uma mesma família
  de evidência.
- **Volume.** `review-runs` tem 220 MiB: 184 MiB de transcripts, 30 MiB de
  eventos e 7 MiB de registros. `review-bundles` tem 131 MiB, `indexes`
  60 MiB (45 MiB em `generations/`), `results` 16 MiB e
  `review-attestations` 15 MiB.
- **O layout custa tempo.** Atestações (`rva-<hash>.json`), bundles e runs
  não têm no nome o escopo nem o bundle a que pertencem. Cada operação de
  escopo abre todos os registros para achar os seus. No `pose check --strict`
  isso é cerca de um quarto da CPU: ~500 specs fechadas × 1.782 atestações.
  Ler transcripts de todos os runs em cada escopo custava ainda mais. Já
  foi corrigido em `pose-review-scope-reads-its-own-transcripts`: o
  `check --strict` caiu de 280 s para 222 s.
- **Registros selados guardam caminhos.** Num bundle:
  `subject.entries[].path/old_path/new_path`, `scope.sections[].path`,
  `consumed_inputs[].path`, `evidence[].report`, `plan.components[].path`.
  Num run: `transcript_path`. Os digests cobrem esses bytes. Mover um
  arquivo não pode reescrever o registro, então a verificação histórica
  precisa resolver o caminho antigo.
- **Mistura de autoridade em `indexes/`.** `validation-matrix.json` e
  `module-metadata.json` são editados pelo operador. Os demais arquivos de
  `indexes/` são projeções regeneráveis. Regenerar o diretório inteiro
  apaga configuração.
- **Já existe uma realocação em desenho:** a spec de arquivamento de specs
  cria `.pose/archive/specs` com um journal próprio.

## Proposta

### 1. Sete famílias e um cache

| Família | Conteúdo | Versionado | Autoridade |
|---|---|---|---|
| `project/` | specs (ativas e `archive/`), roadmaps, ADRs, capacidades, changelogs, o journal de realocação; `project.json` fica na raiz de `.pose/` | sim | intenção e decisões do projeto |
| `governance/` | policies (incluindo `settings.json`), rules, workflows, templates, review-profiles, a matriz de validação e os metadados de módulo | sim | regras de operação; entradas editáveis do operador |
| `execution/` | starts, actions, investigations, transfers, closeout-plans, review-attempts, review-continuations | sim | estado retomável de trabalho em curso |
| `evidence/` | bundles, atestações, conclusões, runs (registro, testemunha, prova, transcript, eventos), atribuições; `review-private/` fica fora, onde está, até a spec `pose-review-private-placement` | sim | prova durável, append-only |
| `delivery/` | releases e todos os results de validação (`delivery/results/`), citados ou não por selo | sim | preparação e prova de entregas |
| `knowledge/` | handoffs, notas, decision logs, reports | sim | memória entre sessões |
| `index/` | o conjunto publicado do índice e sua geração corrente | sim | projeção verificada por geração |
| `cache/` | memos do runtime, veredito reaproveitado (o histórico de gerações fica em `index/` até a spec `pose-instance-layout-switch` decidir) | **não** (ignorado pelo Git) | nenhuma: tudo reconstruível |

`indexes/` se divide: as entradas editáveis vão para `governance/`; o
conjunto publicado continua versionado em `index/`, porque a ADR
`index-sets-are-published-as-verified-generations` exige isso; o histórico
de gerações fica em `index/`, e só os memos vão para `cache/`. A ADR
`instance-layout-by-purpose` (2026-12-02) fixa essa forma e o mapa completo.

### 2. Evidência agrupada por escopo e bundle

```
evidence/<kind>/<slug>/<bundle-id>/
  bundle.json
  attestations/<id>.json
  conclusions/<run-id>.json
  runs/<run-id>/{record.json, witness.json, proof.json, transcript, events.ndjson}
```

Uma operação de escopo lista um diretório em vez de abrir 1.782 arquivos.
O registro do run fica separado do transcript, de modo que listar ou
selecionar runs não toca os 184 MiB. `review-private` exige uma decisão de
sigilo antes de entrar aqui.

### 3. Um journal de realocação para a instância inteira

Arquivamento de specs e migração de layout são a mesma operação: mover um
artefato de caminho preservando identidade e bytes. Proponho um único
journal versionado (`project/relocations/` ou equivalente), com entradas
caminho antigo → novo, digest do conteúdo de um arquivo (um diretório
inteiro, que é o que o migrador move, grava `directory` e o conteúdo de um
caminho selado dentro dele é conferido pelo selo que o cita), operação e
commit. A
verificação histórica resolve qualquer caminho gravado num registro selado
por esse journal. Nada selado é reescrito. As R14 e R18 da spec de
arquivamento passam a valer para todo artefato movido.

### 4. Descoberta da versão em ponto fixo

O `.pose/project.json` continua na raiz de `.pose/` e declara
`layout_version`. Um motor que não conhece a versão para com uma instrução
clara, sem tentar ler caminhos internos. O `pose update` lê esse campo
antes de qualquer outra coisa.

### 5. Estratégia de migração: migrador único, acionado pelo update

Das três opções do rascunho, recomendo a terceira:
- Um **migrador explícito**: `pose migrate layout --dry-run` para ver o plano e o digest dele, e `pose migrate layout --apply --plan-digest <digest>` para aplicar ou retomar.
- O **`pose update` invoca o mesmo plano** quando ele é inequívoco, e para
  com instruções quando há conflito: arquivo de usuário fora da convenção,
  link, árvore suja, worktree em outra versão, servidor MCP residente.

O plano é versionado, tem o digest das entradas e é aplicado por etapas
retomáveis, com os contratos de publicação e coordenação de escritores que
o motor já tem. A nova `layout_version` só é publicada depois de verificar
cada movimento (destino, tipo, fingerprint aprovado e registro no journal).
A verificação histórica das evidências antigas não roda na publicação: é um
ensaio anterior e separado em cópias reais, que a adoção numa instância exige
verde (ADR, seção 5).
O arquivamento por padrão não roda nesta migração: ele é ligado depois da
virada, no último marco do roadmap, pela spec
`pose-spec-archive-preserves-reference-history`, cuja R1 arquiva a spec no
fechamento. O destino e o journal são os do layout 2, então nenhuma spec
migra duas vezes.

### 6. Compatibilidade

- **Leitores:** aceitam os dois layouts durante uma versão de transição.
  Escritores gravam só no novo depois da migração.
- **Projetos federados:** cada um declara sua `layout_version`, e o leitor
  de outro projeto resolve pelo layout dele.
- **Downgrade:** um motor antigo ignora `layout_version`. A barreira da
  ADR (seção 5) depende de `schema_version: 2`, e é parcial: medido em
  2026-12-04, `new-spec`, `index` e `check` param, mas `state init`,
  `new-adr` e `new-roadmap` ainda gravam caminhos do layout 1. A ADR já
  decidiu fechá-la com arquivos-marcadores no caminho antigo de cada
  diretório movido; a implementação fica com a spec
  `pose-instance-layout-switch` (R7). O `pose update`
  mantém acessível o binário anterior enquanto a migração não termina.

## Sequência (specs no pose-dist)

A sequência é a do roadmap `pose-instance-layout`; esta lista a acompanha:

1. `pose-closeout-verdict-reused-by-input-digest`, fora do roadmap: não
   depende do layout, e o registro fica em `cache/`.
2. `pose-instance-layout-decision`: ADR, inventário e mapa caminho antigo →
   novo; no mesmo marco, `pose-review-private-placement` decide o destino de
   `review-private/`.
3. `pose-instance-relocation-journal`: o journal de realocação.
4. `pose-instance-path-resolver`: o resolvedor de caminhos por layout.
5. `pose-instance-cache-family`: a família `cache/`.
6. `pose-instance-layout-migrator`: plano, prévia, aplicação, retomada e
   integração com o `pose update`.
7. `pose-instance-layout-docs-and-scaffold`: manuais e scaffold.
8. `pose-instance-layout-switch`: a barreira para motores anteriores e a
   ativação da migração.
9. `pose-evidence-ledgers-keyed-by-scope`: evidência por escopo e bundle,
   com leitores dos dois layouts.
10. `pose-spec-archive-preserves-reference-history`: reancorada no layout e
    no journal únicos.

## Decisões tomadas

A ADR `instance-layout-by-purpose` decidiu o que este briefing deixava em
aberto: `reports/` vai para `knowledge/reports`; o journal de realocação fica
em `project/relocations/`, porque é lido antes de qualquer outra família; e
`review-private/` fica onde está até a spec `pose-review-private-placement`.
A barreira para motores anteriores e a precedência de busca do journal estão
na seção 5 e na seção 4 da ADR.

## Riscos

- **Caminhos em registros selados:** sem o journal, a verificação
  histórica quebra. Os testes de migração usam cópias reais do pose-dist e
  do Harne8 e exigem verificação verde antes e depois.
- **Consumidores por fora do motor** (manuais, templates, scripts, CI,
  Action, Conductor do Harne8) ensinam caminhos de `.pose/`. Eles entram
  no inventário como consumidores do contrato e mudam na mesma spec.
- **Interrupção no meio da migração:** recusa segura, retomada
  idempotente, e a `layout_version` só é publicada no fim.
- **Escopo:** a migração toca quase todo leitor do motor. O resolvedor de
  caminhos já concentra os caminhos num ponto; a divisão por capacidade
  (briefing de arquitetura) não é pré-requisito da migração, só reduz o
  diff de quem vier depois. A sequência única é a do roadmap
  `pose-instance-layout`.

## Estado atual

Em 2026-12-04: a ADR está proposta e revisada no lote; resolvedor, journal,
cache, migrador e documentação estão implementados e em revisão; a virada
(`pose-instance-layout-switch`) espera o fim da revisão em lote.

## Próximas verificações

- `pose knowledge-check --strict` e `pose check --strict`.
- Rodar o inventário de novo antes da virada:
  `python3 -I .pose/reports/2026-12-04-instance-layout-inventory.py . pose-dist=. harne8=<raiz> fresh=<raiz>`.
- Conferir a barreira com um motor anterior numa cópia migrada.

## Próximo owner

`@pose-maintainers`. Retome pela spec `pose-instance-layout-decision`. Busque
por `pose knowledge-suggest reorganizar diretórios migração instância` ou por
`knowledge:pose-instance-layout-and-migration`.

## Referências

- [Estrutura e contratos no manual POSE](../../POSE.md#3-structure)
- [Implementação atual de migrate](../../pose-mcp/internal/cli/migrate_dryrun.go)
- [Spec de arquivamento de specs](../specs/2026-11-17-pose-spec-archive-preserves-reference-history.md)
- [ADR de descoberta ativa e resolução histórica](../adr/2026-11-17-separate-active-spec-discovery-from-historical-artifact-resolution.md)
- [Spec de leitura de transcripts por escopo](../specs/2026-12-02-pose-review-scope-reads-its-own-transcripts.md)
- [Spec de dry-run do update](../specs/2026-10-09-pose-update-dry-run-reports-the-whole-update.md)
- [Spec de coordenação de escritores e publicação](../specs/2026-10-13-pose-writer-coordination-and-atomic-publication.md)
