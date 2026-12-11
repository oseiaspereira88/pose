---
slug: pose-instance-layout-switch
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-layout-migrator, pose-instance-layout-docs-and-scaffold
remediates:
priority: 27
components: pose-mcp
task_type: feature
---

# Spec: Virada do layout 2

## 1. Intent

### Goal

O layout 2 passa a ser o padrão: a trava de prontidão é ligada, o próprio pose-dist migra, a documentação distribuída troca para os caminhos novos, a instância ganha um README por família e o gate de documentação acusa caminho de `.pose/` inexistente.

### Business value

O motor já lê, grava, valida e fecha no layout 2 (cópia migrada do pose-dist e instalação nova, 2026-12-02); falta a virada coordenada, que precisa acontecer numa release só. Herdado de `pose-instance-layout-docs-and-scaffold` (R1, R2, R4).

### Constraints

Depois do lote de revisões em andamento: migrar o pose-dist antes moveria a árvore descrita pelos bundles.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `layoutV2ReadersReady` é verdadeiro sem override; instalações novas nascem no layout 2 e o `pose update` migra.
- R2: O pose-dist migra para o layout 2 num commit próprio, com o journal de realocação, e passa no `index`, no `check --strict` e no `validate`.
- R3: POSE.md (nas duas línguas), templates, skills e AGENTS.md citam caminhos do layout 2, salvo na seção de transição.
- R4: `.pose/README.md` existe no scaffold e descreve cada família e três percursos comuns.
- R5: O gate de documentação acusa caminho de `.pose/` inexistente.
- R6: Uma cópia do Harne8 migra pelo `pose update` e passa nos gates.
- R7: A migração publica, com `layout_version: 2`, `schema_version: 2` no `project.json` e `2` em `.pose/schema-version`, e deixa no caminho antigo de cada diretório movido um arquivo regular com o destino; o motor novo lê os dois esquemas e ignora esses arquivos, e um motor anterior não grava caminhos do layout 1 numa instância migrada: `state init`, `new-adr`, `new-roadmap`, `new-spec`, `index` e `check` param, medido com o motor da base (barreira da ADR `instance-layout-by-purpose`, seção 5, decidida em 2026-12-04).
- R8: `review-private/` e `private-evidence/` ficam onde estão: o plano do migrador os lista como entradas que ficam, e não os recusa como desconhecidos.
- R9: A barreira para motores anteriores cobre também um diretório do layout 1 que não existia na instância: a migração deixa o marcador no caminho antigo mesmo quando nada foi movido dali, e um motor anterior não recria `.pose/adr`, `.pose/roadmaps` nem outro diretório movido (de `pose-instance-layout-decision`, rodadas 10, 14, 20 e 27).
- R10: Antes de ativar a migração, o inventário de consumidores é regenerado com os consumidores de fora do motor (CI em `.github/workflows/ci.yml`, `scripts/bench_governance.py`, scripts e o Conductor do Harne8) e com cada instância, o Harne8 incluído; um consumidor de caminho do layout 1 que não lê pelo resolvedor muda junto (de `pose-instance-layout-decision`, rodadas 10, 14, 20 e 27).

## 3. Technical Plan

Os artefatos e os alvos de entrega são fixados antes do start.

## 4. Tasks

- [ ] Completar a spec e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento

## 6. Validation

A estratégia e o rastreio dos requisitos são escritos antes do start.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
