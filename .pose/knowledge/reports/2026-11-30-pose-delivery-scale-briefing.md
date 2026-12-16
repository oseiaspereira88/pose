# Briefing — Escalar a entrega sob governança no POSE

**Data** 2026-11-30, consolidado em 2026-12-02 · **Estado** Proposta para decisão de produto · **Público** Mantenedores do POSE e responsáveis por produto e engenharia.

## Pergunta de produto

Como o POSE mostra ao responsável pelo produto (PO) quando um projeto,
módulo ou roadmap deve terminar, quais decisões mudam esse prazo e quanto
paralelismo vale a pena adotar? O PO define resultados, escopo, prioridades
e capacidade. O POSE explica o impacto dessas escolhas e opera dentro da
política adotada.

O rascunho de 2026-11-30 levantou as opções: previsão probabilística,
simulação de capacidade, política de fluxo e visão versionada. Esta versão
consolida o que os dados do próprio pose-dist mostraram desde então e
propõe uma ordem.

## O que os dados mostram (pose-dist, 2026-12-02)

- **Ritmo.** Foram 173 specs fechadas em outubro e 97 em novembro, no fluxo
  de uma spec por vez, até o aceite.
- **O gargalo é o gate, não a implementação.** Uma rodada de revisão
  delegada levou p50 de 8 min de revisor (p85 28 min, 282 runs). A rodada
  completa levava ~1 h: até quatro `pose index` de 4–6 min, a matriz em
  ~14 min, o `check --strict` em ~280 s e o próprio revisor.
- **Rodadas por escopo têm cauda longa.** Dos 70 escopos revisados por
  delegação:

  | Rodadas | Escopos |
  |---|---|
  | 1 | 20 |
  | 2–3 | 23 |
  | 4–9 | 21 |
  | 12–26 | 6 |

  O número de rodadas, e não o tamanho da spec, é o que mais move a data.
  A causa recorrente das rodadas longas foi regra implícita (brief, gates)
  descoberta pelo revisor, não defeito de implementação.
- **Paralelismo e lote já foram testados.** Em 2026-12-02 o mantenedor
  adotou o modo de gates adiados: specs implementadas e commitadas, revisão
  e fechamento acumulados em lote. Em uma sessão, nove specs de
  desempenho foram implementadas e publicadas. No mesmo dia:
  - `pose index`: de 258 s para 146 s;
  - `check --strict`: de ~280 s para ~222 s;
  - suíte Go do motor: em fatias paralelas, 143 s.
- **O que já existe no motor:**
  - `pose settings` com `gates.mode` (`full`/`deferred`) e
    `gates.batch_ceiling`;
  - `work.max_parallel_specs` com `pose specs parallel-plan`, que planeja
    lotes de specs independentes por artefatos declarados e dependências;
  - `pose specs worktree`, um worktree por spec;
  - `machine.jobs`, o uso da máquina.

## Proposta

### 1. Medir as fases antes de prever

Hoje só 170 das 527 specs `done` têm arquivo de início, 242 abrem e fecham
no mesmo dia, e nada registra quando uma spec ficou "implementação pronta".
Sem isso, qualquer P50/P85 é ruído.

Propor um **evento de fase por spec**, gravado pelos próprios comandos:
`start`, implementação pronta (o commit que fecha as tasks),
`review-round` (com número, resultado e duração, já presentes nos runs),
`accepted` e `closed`. Os registros de run já têm início, fim, agente e
interrupções; falta ligá-los à fase. Isso também alimenta B26 (métricas de
condição e trabalho) sem segunda fonte.

### 2. Previsão por ritmo, com rodadas modeladas

Primeira versão de `pose estimate <escopo>`:
- Monte Carlo sobre o ritmo histórico de fechamento (por semana, incluindo
  semanas vazias) para o recorte comprometido.
- Dois marcos, implementação pronta e entrega aceita, cada um com P50 e P85.
- Mostra a amostra, a cobertura e o que mudou desde a previsão anterior.

O diferencial em relação a um Monte Carlo genérico é modelar as rodadas
de revisão como uma distribuição medida do projeto (a tabela acima), porque
elas dominam o prazo. Uma spec sem histórico comparável recebe a
distribuição do projeto, e o resultado sinaliza isso.

A simulação por grafo (vagas por perfil, ambientes, conflitos) e a
pergunta inversa ("quantos agentes para reduzir 50%") ficam para depois
de calibrada a primeira versão com previsões passadas recriadas.

### 3. Política de fluxo como configuração

Generalizar o que o modo adiado já faz em uma política de fluxo em
`pose settings`:

| Política | Comportamento |
|---|---|
| `sequential` | o fluxo atual (`gates.mode full`) |
| `batched` | o modo adiado, com teto por quantidade e, novo, por idade da spec mais antiga |
| `continuous` | revisão contínua com fila limitada (WIP de revisão) |

Cada uma combina com `work.max_parallel_specs`. O despacho continua
manual nesta fase. O motor só diz o que está pronto para revisão, a idade
da fila e por que um novo start deveria esperar. O despacho automático
vem depois de qualificados o isolamento de worktrees e a revalidação de
evidência após mudança de base.

### 4. Briefing como artefato; visão depois

Os briefings já existem na prática, como handoffs de knowledge e
relatórios como este. Propor o briefing como tipo de knowledge, com as
cinco perguntas do rascunho:
1. Problema e para quem.
2. Evidência e hipóteses.
3. Opções e trade-offs.
4. Como saber se funcionou.
5. Quem decidiu e o que resultou.

A promoção de um briefing gera o vínculo à spec, ADR ou roadmap
resultante. A visão versionada do projeto fica para depois. Sem as fases
medidas, ela não tem como ser avaliada pela evidência de resultado.

## Sequência proposta

1. `pose-spec-phase-events`: eventos de fase por spec, ligados aos runs
   existentes.
2. `pose-estimate-throughput`: previsão por ritmo, com rodadas modeladas,
   dois marcos e calibração retroativa.
3. `pose-flow-policy-settings`: política de fluxo (`sequential`,
   `batched` com teto por idade, `continuous` com WIP) sobre o modo adiado.
4. Depois, com dados: simulação de capacidade, pergunta inversa e briefing
   como tipo de knowledge.

As três primeiras entram depois das specs de desempenho e de arquitetura
em curso: elas reduzem o próprio custo que a previsão vai medir.

## Decisões (mantenedor, 2026-12-02)

- **Piloto:** o lote de desempenho de 2026-12-02. Suas datas são
  reconstruídas dos commits e dos runs da revisão em lote, enquanto os
  eventos de fase não existem.
- **"Implementação pronta":** inferida das tasks marcadas e do último
  commit com trailer, o que vale também retroativamente. Um comando
  opcional sobrescreve quando a inferência erra.
- **Teto por idade:** só avisa, como o teto por quantidade. Um
  `flow.enforce: warn|block` pode vir depois, com `warn` como padrão.

## Reuso

| Fonte | Uso |
|---|---|
| [Espera e retrabalho](../specs/2026-10-04-pose-governance-wait-rework-observability.md), [readiness por fase](../specs/2026-10-04-pose-phase-scoped-readiness.md) | `stats governance`, esperas e elegibilidade por fase |
| [B24](../specs/2026-10-13-pose-residual-nature-commitment-and-effect.md), [B25](../specs/2026-10-13-pose-residual-triage-and-risk-acceptance.md) | recorte comprometido |
| [B26 — métricas de condição e trabalho](../specs/2026-10-13-pose-condition-response-and-work-metrics.md) | semântica de espera e duração; consumidor dos eventos de fase |
| [B27 — próxima ação proporcional](../specs/2026-10-13-pose-proportional-next-action.md) | decisões que pedem intervenção humana |
| [Configurações e modo adiado](../specs/2026-12-02-pose-settings-and-deferred-gates-mode.md), [specs em paralelo](../specs/2026-12-02-pose-parallel-spec-execution.md) | base da política de fluxo |
| [Gates de milestone e membros externos](../specs/2026-09-26-pose-roadmap-gate-scopes-milestones-and-external-members.md) | recortes por roadmap e milestone |

Referências externas mantidas do rascunho:
[The Kanban Guide](https://kanbanguides.org/the-kanban-guide/2025.5/pdf/kanban-guide.v2025.5.en.pdf) ·
[Previsão probabilística de fluxo](https://github.com/ProKanban/professional-kanban) ·
[GAO Schedule Assessment Guide](https://www.gao.gov/products/gao-16-89g) ·
[Pesquisa da METR](https://arxiv.org/abs/2503.14499)
