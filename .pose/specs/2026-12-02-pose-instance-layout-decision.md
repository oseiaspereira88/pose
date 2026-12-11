---
slug: pose-instance-layout-decision
status: in-progress
created_at: 2026-12-02
completed_at:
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
- [open] R2's consumer inventory omits known path users within the stated scan scope (batch review round 10, inventory-misses-consumers). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Commit 83fe453d0 changes the old-engine barrier from an open question to a rule covering only directories moved (batch review round 10, downgrade-markers-miss-absent-paths). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Align the handoff paragraph with the ADR (batch review round 10, handoff-generation-retention-conflict). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Reconcile the announced sequence with the roadmap and state any deliberately parallel work (batch review round 10, roadmap-handoff-order-mismatch). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Point the handoff at the final barrier design and distinguish the measured baseline from the remaining implementation (batch review round 10, handoff-downgrade-decision-stale). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Attribute the modularization proposal to its own scope and retain the joint inventory reference here (batch review round 10, architecture-handoff-scope). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Renew or retire overdue knowledge artifacts and rerun the strict gate (batch review round 10, knowledge-overdue-backlog). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Renew or retire the 16 overdue knowledge entries that make knowledge-check --strict fail repository-wide (batch review round 3, F9). (owner:@pose-maintainers crit:low review:2026-12-31)
- [open] Attribute the engine modularization roadmap and its handoff to their own scope, linking it from the layout ADR for inventory context (batch review F7). (owner:@pose-maintainers crit:low review:2026-12-31)
- [open] The ADR inventory lists the CI YAML consumers of spec-graph.json and roadmaps.json and the revision-qualified benchmark read of validation-matrix.json, and the inventory script discovers Harne8's own consumers (batch round 14, N1 and N8): waits because both are fixed by regenerating the inventory with a consumer scan of each instance, which the switch spec needs anyway. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The ADR says how a migrated instance refuses a layout-1 .pose/adr write by an earlier engine when the directory is absent (batch round 14, N2): waits because the marker rule belongs to pose-instance-layout-switch, which implements the markers. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The handoffs and the spec's overdue follow-ups are aligned with the ADR and the roadmap, or retired (batch round 14, N3 to N7 and N12: lows the reviewer accepted). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Add the CI and benchmark consumers of the validation matrix (.github/workflows/ci.yml, scripts/bench_governance.py) to the R2 inventory and regenerate it (batch round 20, LayoutInventoryForms): waits because layout 2 is not published; the inventory is regenerated before the migration is enabled (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Survey the consumers of each instance, Harne8 included, not only the engine (batch round 20, LayoutInventoryInstances): waits for the same gate as LayoutInventoryForms (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Specify a marker rule covering absent legacy destinations before the migration is enabled (batch round 20, LayoutBarrierAbsent): waits because the migration is not enabled; it is a precondition of enabling it (owner:@pose-maintainers crit:medium review:2027-01-31)
