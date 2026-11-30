# Briefing inicial — Escalar a entrega sob governança no POSE

**Data** 2026-11-30 · **Estado** Em exploração · **Público** Mantenedores do POSE e responsáveis por produto e engenharia.

## Pergunta de produto

Como o POSE pode mostrar ao responsável pelo produto (PO) quando um projeto, módulo ou roadmap deve terminar, quais decisões mudam esse prazo e quanto paralelismo vale a pena adotar? A visão é dar à pessoa uma leitura do andamento e dos compromissos. O PO define resultados, escopo, prioridades e capacidade. O POSE explica o impacto dessas escolhas e opera dentro da política adotada.

O fluxo de referência discutido tem um implementador e um revisor independente, com uma spec passando por implementação, revisão e closeout antes de o trabalho seguinte começar. A hipótese é que sobrepor etapas de specs independentes pode reduzir o prazo com a capacidade atual. Adicionar implementadores e revisores pode acelerar mais, até os limites impostos por dependências, integração, ambientes e decisões humanas. Este briefing registra opções para avaliação e está pendente de decisão de produto.

## Previsão de entrega com `pose estimate`

Distinguir **implementação pronta** de **entrega aceita**. A primeira indica que a implementação e as verificações exigidas para encaminhá-la à revisão estão prontas no recorte observado. A segunda exige os gates de aceite aplicáveis, incluindo revisão independente, integração ou closeout quando requeridos. Projetar ambos os marcos para o mesmo escopo, com as evidências e limitações de cada um.

Oferecer recortes por projeto, módulo, roadmap e milestone. Usar o trabalho comprometido e suas dependências como recorte padrão proposto. Oferecer cenários para todo o backlog aberto, incluindo itens opcionais e drafts, e consultas por data-alvo para estimar a chance de cumprir o compromisso e quais milestones cabem no prazo. Resolver dependências externas e federadas, contar specs compartilhadas uma vez no agregado e indicar itens sem classificação ou sem cobertura. [Gates de milestone e membros externos](../specs/2026-09-26-pose-roadmap-gate-scopes-milestones-and-external-members.md)

Quando os dados sustentarem, apresentar P50 e P85 para os dois marcos, data de referência, tamanho e cobertura da amostra, capacidade assumida e principais restrições. Mostrar o que mudou desde a previsão anterior por escopo, capacidade, dependência ou retrabalho. Vínculos às fontes e à revisão consultada devem permitir reproduzir a comparação. Quando uma restrição decisiva estiver sem dado, publicar cenário condicionado ou data indeterminada e apontar qual informação ajudaria a resolver a incerteza.

### Dados e método

No [snapshot remoto de 2026-11-29](https://github.com/oseiaspereira88/pose/commit/da4c7840b0bcb3083a4869dcffbfbe55b80983d8), a contagem exploratória encontrou 527 specs `done` com data de fechamento. Dessas, 170 tinham um arquivo de início correspondente e 242 tinham criação e fechamento no mesmo dia. A contagem de arquivos dá uma base para estudar o ritmo de fechamento. A granularidade diária e a cobertura desigual limitam a medição de tempo ativo. Os registros de tentativas de delegação já trazem início, término, agente, modelo quando disponível e interrupções. [Registros de tentativas](../../pose-mcp/internal/pose/delegation_list.go) · [Delegação de tarefas](../specs/2026-10-26-pose-delegation-task.md)

- **Ritmo de entrega.** Reamostrar períodos históricos comparáveis com Monte Carlo, incluindo períodos sem fechamentos. Para trabalho em andamento, usar itens históricos que ainda estavam abertos na mesma fase e idade. [The Kanban Guide](https://kanbanguides.org/the-kanban-guide/2025.5/pdf/kanban-guide.v2025.5.en.pdf) · [Previsão probabilística de fluxo](https://github.com/ProKanban/professional-kanban)
- **Grafo de entrega.** Simular as fases restantes com dependências, vagas por perfil, agendas humanas, CI e ambientes compartilhados, conflitos de integração e retrabalho. Comparar com o ritmo histórico e apontar as atividades que mais frequentemente determinam a data. [GAO Schedule Assessment Guide](https://www.gao.gov/products/gao-16-89g)
- **Desenvolvimento agêntico.** Vincular observações à identidade da spec e à fase, inclusive em sessões externas à delegação nativa. Medir separadamente tempo ativo, espera, tentativas, handoffs, rodadas de revisão, retrabalho e intervenção humana até o aceite. Registrar horário, origem, perfil quando conhecido e resultado, com privacidade de prompts e transcrições. Preservar interrupções e casos ainda abertos ao calibrar. O horizonte de tarefas da METR inspira a análise de confiabilidade por perfil. A previsão de prazo usa o desempenho observado no projeto. Para specs grandes sem casos comparáveis, sugerir decomposição em entregas verificáveis. [Pesquisa da METR](https://arxiv.org/abs/2503.14499)
- **Calibração.** Recriar previsões passadas com os dados disponíveis em cada data e comparar os percentis com as entregas observadas. Verificar cobertura, viés e desempenho perante o modelo simples de ritmo histórico. Quando só houver experiência sequencial, tratar o resultado com maior concorrência como cenário até medir o fluxo correspondente.

### Capacidade e metas de prazo

Comparar a capacidade atual com cenários de mais implementadores, mais revisores, outra janela humana ou menor escopo opcional. Para uma pergunta inversa como «quantos agentes para reduzir o prazo em 50%?», buscar as combinações de menor custo ou menor capacidade adicional que atinjam a meta no mesmo escopo e percentil. Se a meta estiver fora do alcance dos cenários, informar a restrição e a menor data estimada. Sintaxe ilustrativa para discutir a UX:

```text
pose estimate roadmap:<slug> --implementers 2 --reviewers 1
pose estimate roadmap:<slug> --reduce-by 50% --against current
```

Exemplo calculado com seis specs independentes, dois dias de implementação e um de revisão por spec, sem esperas extras nem disputa de recursos:

| Implementadores | Revisores | Fluxo | Última implementação pronta | Última entrega aceita |
| ---: | ---: | --- | ---: | ---: |
| 1 | 1 | Sequencial até o aceite | dia 17 | dia 18 |
| 1 | 1 | Implementação e revisão sobrepostas | dia 12 | dia 13 |
| 2 | 1 | Sobreposto | dia 6 | dia 8 |
| 2 | 2 | Sobreposto | dia 6 | dia 7 |
| 3 | 2 | Sobreposto | dia 4 | dia 6 |

Nesse exemplo, dois implementadores e um revisor atingem a redução de 50% a partir do fluxo sequencial. A partir da referência de 13 dias, o menor total para atingir 50% é cinco agentes, em um arranjo de três implementadores e dois revisores. No fluxo real, a capacidade adicional pode antecipar a última implementação e só alongar a fila de revisão.

## Política de fluxo por projeto

Permitir adoção explícita de fluxo sequencial, revisão contínua com fila limitada ou revisão por janela ou lote. Configurar vagas simultâneas por papel, quantidade e idade máximas de specs à espera, gatilhos de despacho e exceções críticas. Um exemplo seria despachar ao atingir três specs independentes prontas, quando a mais antiga completar um dia ou quando uma delas destravar uma entrega prioritária. Ao atingir o limite, priorizar o escoamento da fila e tornar visível por que novos starts aguardam.

Agrupar o despacho mantém o escopo, a evidência e o julgamento de cada spec. A revisão da integração verifica a composição do conjunto segundo a política do milestone ou roadmap. Uma spec pronta em fila ainda pode ter dependentes restritos pelo aceite. Trabalho especulativo sobre uma base pendente pode ser avaliado como opção separada, com revalidação e custo de retrabalho na previsão. Antes de automatizar despacho ou integração, qualificar isolamento de worktrees, sobreposição de contratos ou arquivos, revalidação de evidência após mudança de base e recuperação sem duplicar tentativas. [Roteamento de revisão independente](../specs/2026-10-26-pose-delegation-routing.md) · [Política de revisão de escopos agregados](../adr/2026-11-12-closeout-review-policy-by-cost-and-benefit.md)

## Visão e briefings como artefatos

Explorar uma **visão versionada** do projeto e frentes com resultados observáveis, responsáveis e vínculos aos roadmaps que entregam partes desses resultados. Um roadmap organiza resultados intermediários e compromissos. Uma spec descreve a unidade de trabalho verificável. Uma frente pode atravessar vários roadmaps e ser avaliada pela evidência de resultado, como redução da espera por revisão, além do número de specs concluídas.

Usar o **briefing** como registro leve para transformar brainstorming em uma proposta discutível. Um molde inicial teria cinco perguntas:

1. Qual problema ou oportunidade observamos e para quem?
2. Que evidência temos e quais hipóteses ainda precisam ser verificadas?
3. Quais opções avaliamos e que trade-offs importam?
4. Como saberemos se a mudança funcionou?
5. Quem decidiu, com qual justificativa, e que artefato ou experimento resulta da decisão?

O resultado pode ser uma investigação, uma spec que muda um módulo ou introduz uma capacidade, um ADR, uma alteração de roadmap, uma revisão da visão ou o arquivamento da ideia. Registrar autoridade, decisão e vínculos na promoção. Manter a exploração livre e permitir simular seu impacto antes de comprometer o roadmap. Somente compromissos reconhecidos pelas fontes canônicas entram na previsão padrão. [Reconciliação da narrativa de planejamento](../specs/2026-10-13-pose-planning-and-release-narrative-reconciliation.md)

## Reuso e hipóteses para qualificação

| Fonte existente ou planejada | Uso proposto |
| --- | --- |
| [Espera e retrabalho](../specs/2026-10-04-pose-governance-wait-rework-observability.md) e [readiness por fase](../specs/2026-10-04-pose-phase-scoped-readiness.md) | Reaproveitar `stats governance`, esperas observadas, restrições e elegibilidade por fase. |
| [B24 — natureza, compromisso e efeito](../specs/2026-10-13-pose-residual-nature-commitment-and-effect.md) e [B25 — triagem e risco](../specs/2026-10-13-pose-residual-triage-and-risk-acceptance.md) | Usar a classificação canônica do trabalho residual e a triagem para definir o recorte comprometido. |
| [B26 — métricas de condição e trabalho](../specs/2026-10-13-pose-condition-response-and-work-metrics.md) | Reaproveitar a semântica de resposta, espera e duração da restrição. |
| [B27 — próxima ação proporcional](../specs/2026-10-13-pose-proportional-next-action.md) | Mostrar quais decisões pedem intervenção humana e o impacto provável da espera. |
| [B42 — piloto integrado](../specs/2026-10-14-pose-integrated-agency-and-runtime-pilot.md) | Reusar a abordagem de baseline, comparação entre jornadas humanas e agênticas e medição de esforço, espera e retrabalho. |

Uma spec futura deve declarar os pré-requisitos efetivos de cada entrega e atribuir a lacuna de observação do tempo de implementação. Para avaliar viabilidade, comparar em um roadmap real os fluxos sequencial, sobreposto com a mesma capacidade e paralelo com limites. Medir tempo até implementação pronta e até entrega aceita, idade da fila, conflitos, refações e custo de capacidade. Usar o piloto para testar se a antecipação de código se converte em entrega aceita mais cedo.

As entregas candidatas são a simulação de capacidade com previsão calibrada, a política de fluxo com paralelismo opcional e a visão versionada com briefings vinculados. A UX de produto pode evoluir a partir de quatro perguntas: o que mudou desde a última previsão, onde uma decisão minha muda a data, o que cabe até a data-alvo e onde vale acrescentar capacidade. A próxima decisão de produto é escolher o roadmap piloto e quais respostas serão necessárias para avaliar a primeira entrega.
