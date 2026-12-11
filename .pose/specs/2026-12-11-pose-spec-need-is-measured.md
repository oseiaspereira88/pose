---
slug: pose-spec-need-is-measured
status: in-progress
created_at: 2026-12-11
completed_at:
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
delivers: capability:spec-need-criteria
---

# Spec: A necessidade de spec é medida a partir da mudança

## 1. Intent

### Goal

Uma demanda pequena não abre spec por reflexo. O manual diz quando uma mudança precisa de spec, quando reaproveita uma spec em andamento e quando dispensa spec. `pose suggest --changes` mede isso a partir dos caminhos tocados, e `pose check` avisa quando uma mudança sem spec toca um contrato declarado.

### Business value

A regra era "spec para mudança não-trivial", sem dizer o que é trivial. Na prática, quase toda mudança virava spec, e cada spec nova custa uma revisão e um closeout no lote (na rodada 26, cerca de 8 minutos de revisão por spec). O usuário definiu o critério em 2026-12-11: ajuste fino ou implementação simples, sem relação com spec em andamento ou ligada a uma demanda já fechada, não justifica spec por si só.

### Constraints

O nível é calculado a partir de fatos que o motor mede (caminhos tocados, artefatos declarados pelas specs, superfícies de contrato), não da descrição em prosa da demanda. O que depende de julgamento (decisão arquitetural, impacto de segurança, contradição com requisito de spec fechada) é perguntado, nunca decidido pelo motor. O aviso de contrato é advisory: um caminho de contrato pode mudar sem mudar o contrato, e bloquear empurraria o agente a abrir specs cosméticas, o contrário do objetivo.

### Non-goals

Revisar mudanças feitas sem spec; a revisão em lote continua sendo de specs. Mudar o modo deferred ou o lote. Classificar a demanda antes de qualquer código existir.

## 2. Requirements

- R1: `AGENTS.md` e `POSE.md` (EN, pt-BR e cópias distribuídas) dizem quando uma mudança exige spec (requisito novo ou alterado, contrato público, decisão arquitetural, impacto de segurança, contradição com requisito de spec fechada), quando reaproveita a spec em andamento (commit com o trailer dela e registro no execution log), quando se liga a uma spec fechada (sem spec nova e sem o trailer dela) e quando dispensa spec; e que o trailer de uma spec fechada nunca entra num commit posterior.
- R2: `pose suggest --changes [<range>]` lê os caminhos tocados (o working tree contra HEAD, ou os commits do intervalo) e informa, para cada caminho, as specs em andamento e as specs fechadas cujo `### Artifacts` o declara, e as superfícies de contrato tocadas. Recomenda um nível: `spec` (contrato tocado), `reuse:<slug>` (uma única spec em andamento declara os caminhos), `closed:<slug>` (só specs fechadas os declaram; sem spec nova e sem trailer), `none` (nenhuma spec os declara) ou `choose` (mais de uma spec em andamento os declara, listadas). Fora de `spec`, lista sempre as três perguntas de julgamento. Saída em texto e `--json`.
- R3: As superfícies de contrato são os globs da setting `work.contract_surfaces` (array JSON, padrão vazio), mais os provedores que os detectores de `pose assess integrate` encontram (OpenAPI, proto, ferramentas MCP, rotas, tópicos). O pose-dist declara as suas: schemas, catálogo de ajuda da CLI, registro de settings e registro de ferramentas MCP.
- R4: `pose check` avisa (advisory), com a lista, sobre commits sem linha `POSE-Spec:` desde a última tag de release que tocam uma superfície de contrato declarada. Um commit com o trailer de uma spec já fechada antes dele é erro; se o motor já recusa esse caso, o requisito cita o check existente em vez de duplicá-lo.
- R5: As skills e workflows de feature, bugfix e refactor mandam rodar `pose suggest --changes` antes de abrir uma spec nova.

## 3. Technical Plan

R1 entrega já o texto do manual. R2 a R4 estendem `pose suggest` e `pose check` com um leitor compartilhado de "caminho → specs que o declaram", construído do índice de delivery integrity, que já conhece as claims de cada spec. A setting do R3 entra no registro de settings. O R4 usa o mesmo leitor de commits que o índice usa (`RawHistoryGit`), para medir o que o motor mede. A parte de "mudança trivial autorizada" do R4 da spec em rascunho `pose-proportional-next-action` passa a ser coberta aqui; o rascunho guarda o resto.

### Artifacts
- created: .pose/specs/2026-12-11-pose-spec-need-is-measured.md
- modified: AGENTS.md
- modified: locales/pt-BR/AGENTS.md
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/AGENTS.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/AGENTS.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md


### Delivery targets
- capability:spec-need-criteria module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/suggest.go

## 4. Tasks

- [x] Critérios no manual (R1)
- [ ] Leitor caminho → specs e `pose suggest --changes` (R2)
- [ ] Setting e superfícies de contrato do pose-dist (R3)
- [ ] Aviso no `pose check` e verificação do trailer de spec fechada (R4)
- [ ] Skills e workflows (R5)

## 5. Decisions
- D1: O nível sai de fatos (caminhos, claims, superfícies), não da descrição: uma descrição não se verifica, e a mesma demanda seria classificada de jeitos diferentes por agentes diferentes.
- D2: Arquitetura, segurança e contradição com requisito fechado ficam como perguntas: não se decidem a partir de caminhos.
- D3: O aviso de contrato é advisory, pelas razões nas restrições.
- D4: A rota de mudança trivial sai do R4 do rascunho `pose-proportional-next-action` e vem para cá, recortada; o rascunho mantém as demais rotas.

## 6. Validation

### Strategy
R1: os testes de paridade EN/pt-BR e de cópia distribuída. R2 a R4: fixtures com uma spec em andamento, uma fechada, duas em andamento sobre o mesmo caminho e um caminho de contrato declarado, uma para cada nível; mutações que trocam o nível ou desligam o aviso reprovam os testes.

### Requirement trace
- R1 [satisfied] test:TestManualLocaleParity test:TestEmbeddedDistMatchesPoseDist

## 7. Final Report

### Delivered scope
2026-12-11: o manual passa a dizer quando uma mudança precisa de spec (R1).

### Execution log
- 2026-12-11: spec aberta a pedido do usuário, depois de revisar a proposta inicial. A revisão trocou a classificação pela descrição da demanda (que não se verifica) pela medição dos caminhos tocados, separou o que é julgamento (pergunta) do que é fato (nível), tornou advisory o aviso de contrato para não induzir specs cosméticas, e acrescentou a regra de que o trailer de uma spec fechada não entra em commit posterior.
