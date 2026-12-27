# O que foi publicado, o que está em desenvolvimento e o que falta comprovar

Em 27 de dezembro de 2026, a última publicação verificada no histórico deste
checkout era **v7.4.1**. A CLI compilada da branch se identifica como
`7.4.1-dev`. Para decidir se pode usar um recurso, confira a versão do seu
binário com `pose version` e o estado da instância com `pose doctor`.

Este inventário corresponde à revisão `b5cc1fde0ecc2b9243a7525535f102a187acd11b`
do POSE. A unidade B44 do [plano de implementação](../../delivery/results/pose-implementation-plan.json)
atualiza a leitura das divergências do [levantamento de outubro](2026-10-12-pose-front-10-consolidated-backlog.md).
Os links apontam para os documentos vivos. Para reconstruir a leitura histórica,
consulte esses caminhos na revisão indicada.

## Como interpretar os cortes anteriores

| Fonte e época | O que é possível concluir |
| --- | --- |
| [Veracidade dos registros](../../project/roadmaps/record-truthfulness.md), outubro, 6.3.x | O programa continua ativo. O corte [v6.3.0 foi retirado antes da criação da tag](../../delivery/releases/v6.3.0/withdrawn.json). O título identifica a onda de planejamento. |
| [Prontidão](../../project/roadmaps/agency-readiness.md), outubro, 6.4 | O roadmap está concluído. Para escolher o binário consulte o registro de publicação. O rótulo da onda não garante a existência de uma versão 6.4. |
| [Onboarding](../../project/roadmaps/pose-v7-onboarding-and-consolidation.md), outubro, 7.0 | O programa foi concluído. O [histórico de v7.0.0](../../delivery/releases/v7.0.0/events.jsonl) preserva os fatos daquele corte. |
| [Governança](../../project/roadmaps/governance-efficiency.md) e [ciclo de conhecimento](../../project/roadmaps/epistemic-lifecycle.md), outubro | Governança permanece em rascunho e o segundo programa consta concluído. Para encerrar uma etapa é preciso verificar o resultado pretendido e cada gate de saída, inclusive dependências e evidências pendentes. A contagem de specs concluídas não decide o resultado. |
| [Registro de v7.4.1](../../delivery/releases/v7.4.1/events.jsonl), 10 de outubro | Publicação e verificação registradas para `7ef3be2a44f0d0c2daceaf3f5c63e6840197023a`. Consulte `pose release status --version v7.4.1` e `pose public-claims --strict`. O status local indica confiança declarada. A próxima entrega segue em planejamento até haver evidência própria. |

## Decisões para quem opera a CLI de desenvolvimento

| Pergunta | Evidência e limite |
| --- | --- |
| O adaptador pode concluir a revisão? | O [ADR de 9 de outubro](../../project/adr/2026-10-09-delegated-review-is-an-adapter.md) foi aceito. O [contrato](../../project/specs/2026-10-09-pose-delegated-review-contract.md) e a [capacidade](../../project/specs/2026-10-09-pose-delegated-review-capability.md) constam concluídos no [programa de revisão delegada](../../project/roadmaps/delegated-review.md). O envelope transporta um rascunho. O run registra execução. Consulte o resultado governado para o escopo e bundle em questão antes de inferir aprovação. |
| Um ledger basta para publicar? | O [manual](../../../POSE.md) distingue preparação, publicação e verificação. O consumidor verifica escopo e suficiência das evidências de cada versão. Consulte o [contrato de suficiência](../../project/specs/2026-10-13-pose-release-shared-sufficiency-contract.md) e mantenha separada a [proposta de linhagem](../../project/adr/2026-10-14-release-temporal-evidence-and-attempt-lineage.md). |
| O runtime está em uso? | B35 entregou o [runtime opcional](../../project/specs/2026-10-14-pose-optional-worktree-runtime.md). O [ADR de domínio e runtime](../../project/adr/2026-10-14-shared-domain-and-optional-worktree-runtime.md) foi aceito em 10 de novembro no escopo entregue. MCP disponível não prova processo residente. Consulte `pose runtime status` no worktree. O [roteamento](../../project/specs/2026-11-10-pose-checks-route-to-the-runtime-by-default.md) desta branch admite execução local. [Limites](../../project/specs/2026-11-10-pose-runtime-resource-limits-per-command.md) dependem de delegação do cgroup e [pipes Windows](../../project/specs/2026-11-10-pose-runtime-windows-named-pipe.md) aguardam validação nativa. Não extrapole para o binário publicado. |
| A migração está disponível? | O [inventário de legado](../../project/specs/2026-10-04-pose-v7-legacy-cleanup-plan.md) é consultado por `pose migrate v7 --dry-run`. O verbo v7 não oferece apply. A migração de layout e a de evidências têm contratos próprios. |
| Uma consulta bem-sucedida autoriza agir? | Confira a cobertura, as limitações dos produtores e a autorização da fase. A [medição de Attention](../../project/specs/2026-12-02-pose-attention-read-under-a-second.md) é localizada ao corpus e ao ambiente descritos. Um tempo baixo pode coexistir com cobertura incompleta. |

## O que conferir antes de atribuir um benefício

1. Identifique a implementação e a versão que a distribui. Um commit pode estar disponível apenas na branch.
2. Verifique a configuração e a decisão de adoção da instância. Confira se a operação e a plataforma se enquadram e qual caminho foi realmente executado.
3. Compare o resultado observado com a linha de base do mesmo percurso. O [piloto integrado B42](../../project/specs/2026-10-14-pose-integrated-agency-and-runtime-pilot.md) permanece em rascunho. A eficácia conjunta continua desconhecida até a qualificação dos percursos e a decisão do operador.

Esta atualização só orienta a leitura. Ao citar um corte antigo, preserve o título
e vincule a fonte datada. Ao documentar o uso atual, indique a versão, o consumidor
e sua evidência. O histórico, os manifestos, as decisões de adoção e as políticas
permanecem intactos. Mudanças nas instruções distribuídas pertencem a B28.
