---
slug: pose-instance-layout-decision
status: done
created_at: 2026-12-02
completed_at: 2026-12-12
supersedes:
depends_on: 
remediates:
priority: 15
components: pose-mcp
task_type: feature
surface: standard
delivers: governance:instance-layout-decision
---

# Spec: Decisão do layout da instância .pose/

## 1. Intent

### Goal

Uma ADR fixa a taxonomia do `.pose/` por propósito, o mapa de caminho antigo para novo, a estratégia de migração e um journal de realocação único para a instância.

### Business value

O `.pose/` do pose-dist tem 37 diretórios no mesmo nível, misturando configuração, execução, evidências e derivados; os nomes de evidências não dizem a que escopo pertencem, o que custa ~um quarto da CPU do `check`. Briefing `knowledge:pose-instance-layout-and-migration`, com as contribuições de 2026-12-02.

### Constraints

Decisão antes de código: esta spec entrega a ADR, o inventário por família (dono, autoridade, volatilidade, sigilo, retenção, versionamento, leitores, escritores) e o mapa antigo → novo. O arquivamento de specs e a migração de layout usam o mesmo journal de realocação.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A ADR compara as três estratégias do briefing (layout novo só para novas instâncias; migrador explícito; migrador acionado pelo `pose update` em planos inequívocos) e escolhe uma.
- R2: O inventário cobre todos os diretórios de `.pose/` do pose-dist, do Harne8 e de uma instalação nova, com família, autoridade e consumidores.
- R3: O mapa antigo → novo é versionado e define como a verificação histórica resolve caminhos gravados em registros selados (bundles, runs, atestações).
- R4: A taxonomia separa uma família `cache/` ignorada pelo Git das entradas editáveis de `indexes/`.

## 3. Technical Plan

### Artifacts
- created: .pose/adr/2026-12-02-instance-layout-by-purpose.md
- created: .pose/reports/2026-12-04-instance-layout-inventory.md
- created: .pose/reports/2026-12-04-instance-layout-inventory.py
- created: .pose/knowledge/2026-12-02-handoff-pose-instance-layout-and-migration.md
- created: .pose/knowledge/2026-12-02-handoff-pose-dist-architecture-and-capability-map.md
- created: .pose/roadmaps/pose-instance-layout.md
- modified: .pose/specs/2026-12-02-pose-instance-layout-switch.md

### Delivery targets
- governance:instance-layout-decision module:pose-mcp profile:structural-delta entrypoint:.pose/adr/2026-12-02-instance-layout-by-purpose.md

## 5. Decisions
- D1: Migrador único acionado pelo `pose update` em planos inequívocos (a terceira estratégia do briefing).
- D2: O conjunto publicado do índice continua versionado, numa família `index/`; o briefing propunha mandá-lo para `cache/`, o que contradiz a ADR de gerações verificadas.
- D3: Um journal de realocação único para migração e arquivamento.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Escrever a ADR e o mapa
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Inventário de `.pose/` no pose-dist, no Harne8 e no scaffold de uma instalação nova, comparado com o mapa da ADR.

### Requirement trace
- R1 [satisfied] report:.pose/adr/2026-12-02-instance-layout-by-purpose.md
- R2 [satisfied] report:.pose/reports/2026-12-04-instance-layout-inventory.md
- R3 [satisfied] report:.pose/adr/2026-12-02-instance-layout-by-purpose.md
- R4 [satisfied] report:.pose/adr/2026-12-02-instance-layout-by-purpose.md

### Execution log
- 2026-12-07 (revisão em lote, rodada 10, de confirmação: só bloqueia achado alto ou regressão das correções recentes; o resto fica follow-up): migration-command-contract — a ADR e o handoff passam a mostrar `pose migrate layout --dry-run` e `--apply --plan-digest <digest>`, que também retoma (não há `--resume`). inventory-misses-consumers e downgrade-markers-miss-absent-paths não são regressões e ficam follow-ups até o migrador automático ser ligado, com os baixos.
- 2026-12-04 (revisão em lote, rodada 3, revisor Sonnet 5.5, run rrn-b9569602780627b2): F1 — a ADR deixa de afirmar que a barreira para motores anteriores é completa e registra o comportamento medido (com o motor da base, `state init`, `new-adr` e `new-roadmap` ainda gravam no layout 1); fechar a barreira fica como decisão em aberto da spec `pose-instance-layout-switch`, antes de a migração automática ser ligada; F2 — handoffs e roadmap declarados como criados; F3 — o inventário lista sem corte os arquivos que citam cada caminho, incluindo comando, scripts, testes de release e CI, e diz o limite do método (não separa leitor de escritor nem vê consumidores só pelo resolvedor); F4 — contagem da instalação nova corrigida (17; 16 com o motor da base); F5 — o task-map é entregue pelo scaffold e nenhum comando o regenera; F6 — os handoffs passam a seguir a ADR: sete famílias, `project.json` na raiz, `review-private/` fora de `evidence/`, a sequência completa do roadmap, e a migração sem pré-requisito na arquitetura; F7 — a seção 4 diz que uma realocação de diretório grava `directory` e que o conteúdo é conferido pelo selo; F8 — o histórico de gerações fica em `index/` até a spec do switch decidir, junto com as regras do `.gitignore` e os locks; F10 — o handoff manda todos os results para `delivery/results/`. F9 (16 knowledge vencidos no repositório) fica como follow-up.
- 2026-12-04 (revisão em lote, run rrn-65649a4c9ac0494d): a ADR compara as três estratégias de migração (F1); o inventário medido das três instâncias, com família, autoridade, sigilo, retenção e leitores e escritores por entrada, é gerado por script em `.pose/reports/` (F2); `task-map.json`, `private-evidence/` e o tratamento provisório de `review-private/` estão explícitos (F3); a precedência de busca e a recusa por conflito ou digest estão na seção 4 (F4); a barreira para motores anteriores (`schema_version` 2 no `project.json` e em `.pose/schema-version`) está na seção 5 e virou a R7 de `pose-instance-layout-switch` (F5); os handoffs dão uma só sequência e ganharam Estado atual e Próximas verificações (F6, F9); o espaço sobrando no roadmap saiu (F8).
- 2026-12-02: inventário das três instâncias (pose-dist 37 diretórios, Harne8 34 mais arquivos na raiz como `docs.json`, `audit-redaction.yaml`, `docs-review.jsonl`, e uma instalação nova com 7). Todos os itens têm destino na ADR; `review-private` e a retenção de `indexes/generations/` ficam com decisão explícita. A revisão e o fechamento aguardam o lote.
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: corrigidos N9 (o roadmap ganha o marco layout-switched antes de instances-migrated, porque a aplicação da migração só é liberada depois da troca; o gate de instances-migrated passa a dizer adoção, não ensaio), N11 (a ADR diz quais verificações rodam antes de publicar o layout 2 e que spec é dona de cada uma) e N10 (a ADR registra o escopo real do ignore de private-evidence/); o resto espera, com o motivo abaixo.
- 2026-12-10 (rodada 24, KnowledgeMap): o mapa normativo da ADR mandava `knowledge/` para `knowledge/knowledge/`. Agora diz que `knowledge/` fica onde está, como raiz da família, e que só `reports/`, `feedback/`, `contributions/` e `state/` entram nela. Assim a ADR concorda com o mapeamento versionado (`instance_layout.go`), com o inventário medido e com a spec do migrador.
- 2026-12-10 (rodada 25, N8Dependency e N8Timing, mediums de contrato de governança): o roadmap passa a ter o marco layout-tooling (migrador e docs-and-scaffold) antes de layout-switched, que absorve o gate do antigo layout-documented. Assim as dependências da spec de virada ficam em marcos anteriores. A ADR deixa de prometer a verificação histórica na publicação da `layout_version`: a publicação verifica os movimentos, e o ensaio histórico em cópias é um gate anterior e separado, exigido para a adoção.
- - 2026-12-11 (rodada 26, Layout9TriageInventory): `.pose/review-triage/` (190 arquivos, 876 KiB no pose-dist; ausente no Harne8 e numa instalação nova) entrou no inventário de R2 e na lista de famílias de evidência do ADR, alinhados ao mapa normativo de `instance_layout.go`, que já o levava a `evidence/review-triage`.
- 2026-12-11 (rodada 26, rejulgamento por mérito): Layout9History o histórico de gerações fica em index/ também no texto; Layout9Journal a entrada de diretório grava directory e o selo confere o conteúdo; Layout9HandoffTiming a verificação histórica é ensaio separado, não passo da publicação; Layout9Barrier a ADR decidiu os marcadores, a implementação é da switch R7; Layout9Sequence review-private-placement entra no marco da decisão; Layout9Architecture o briefing de arquitetura diz que a migração de pacotes e a política de imports não são desta spec. Layout9Knowledge (18 entradas vencidas no knowledge-check --strict) vai para uma passada de housekeeping própria nesta mesma sessão.
- 2026-12-12: Round 28 Layout11ArchiveStep: default archiving comes after the switch, not in the migration. Layout11LegacyGuidance: an older engine ignores layout_version. Layout11JournalLog: a directory marker, the citing seal checks the file. Layout11SnapshotPins: the inventory recipe prints the measured revisions. Layout11ReadmeGate: the roadmap names the instance README.

## 7. Final Report

### Delivered scope
A ADR `instance-layout-by-purpose` com famílias, mapa antigo → novo, evidência por escopo, journal, migração e compatibilidade.

### Files and modules changed
`.pose/adr/` e o briefing de layout.

### Validation executed
Inventário das três instâncias contra o mapa. Revisão e fechamento aguardam o lote.

### Residual risks
O mapa pode não cobrir diretórios de instâncias que este inventário não viu; o migrador recusa o que não reconhece.
- 2026-12-08 (revisão em lote, rodada 15, run rrn-0942841a571d6e63): N9, N10 e N11 já estavam corrigidos no main (commit `56d5cb86b`: o switch precede a migração no roadmap; o ADR nomeia as verificações antes da publicação e a regra de ignore do `private-evidence`). N1 e N8 (inventário de consumidores em YAML de CI e no Harne8) e N2 (o contrato legado de `.pose/adr` aceitar criar o diretório) são requisitos de `pose-instance-layout-switch`, que é quem muda o layout ativo; reclassificados como follow-up dela.

### Follow-ups
- [covered: pose-instance-layout-switch] The consumer inventory omits CI, benchmark and instance consumers (rounds 10 inventory-misses-consumers, 14 N1 and N8, 20 LayoutInventoryForms and LayoutInventoryInstances): R10 of the switch regenerates it before the migration is enabled. (owner:@pose-maintainers crit:medium review:2027-01-31)
- [covered: pose-instance-layout-switch] The old-engine barrier covers only directories moved, not absent legacy destinations (rounds 10 downgrade-markers-miss-absent-paths, 14 N2, 20 LayoutBarrierAbsent): R9 of the switch. (owner:@pose-maintainers crit:medium review:2027-01-31)
- [done] The handoffs disagree with the ADR on generation retention, the barrier decision, the journal description, historical verification and the sequence (rounds 10 handoff-generation-retention-conflict, roadmap-handoff-order-mismatch, handoff-downgrade-decision-stale, 14 N3 to N7 and N12, 27 N10B, N10H, N10J, N10Q, N10T): the layout handoff keeps generation history in index/, cites the ADR's marker barrier with the switch implementing it, records a directory marker for a moved directory, and the citing seal checks the referenced file's content (ADR section 4; round 28 Layout11JournalLog), separates historical rehearsal from publication, and lists review-private-placement in step 2. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The architecture proposal is attributed to the layout scope (rounds F7, 10 architecture-handoff-scope, 27 N10A): the handoff is the reference of roadmap pose-engine-capabilities and its nine package specs; this spec keeps only its creation, with the inventory link. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Overdue knowledge made knowledge-check --strict fail (rounds 3 F9, 10 knowledge-overdue-backlog, 27 N10K): the 18 overdue entries were archived on 2026-12-11 and an archived slug still resolves (pose-knowledge-archive-records-its-moves R3); the strict check passes with 0 overdue and 0 reference failures. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The review-triage inventory row reported 876 KiB (round 27 N10Size): the 190 files sum 410 KiB at 259c8a729 and at the current head, measured from the Git blobs as the script's lstat sizes do. (owner:@pose-maintainers crit:low review:2027-01-31)
