# Revisão independente da frente “Eficiência de contexto e consumo de tokens do POSE”

Você é responsável pela revisão técnica independente desta proposta após a entrega das demais frentes de desenvolvimento do [POSE](https://github.com/oseiaspereira88/pose). Trabalhe em português do Brasil. Execute a investigação, produza um parecer e reescreva a proposta completa à luz das evidências.

## Decisão que preciso tomar

Vale abrir uma frente para reduzir o contexto exigido dos agentes que desenvolvem o próprio POSE? Em quais jornadas, com quais intervenções e em que ordem? Faz sentido tratar juntos os fluxos de trabalho, as saídas da CLI e as respostas do servidor MCP? Em que condições o melhor caminho seria corrigir um problema pontual, aproveitar uma frente existente ou encerrar a investigação?

Minha preocupação com desperdício é uma hipótese. Não há solução preferida nem obrigação de aprovar a proposta. Procure tanto o que possa refutá-la quanto problemas relevantes que o levantamento anterior possa ter ignorado. Diferencie o que é específico do repositório do POSE do que seria aplicável a outros projetos que o utilizam.

## Comece pelos achados e pelas evidências

Leia este prompt e consulte **desde o início** o [kit histórico v3](./POSE-kit-integrado-v3.zip). Obtenha ambos no mesmo commit do [PR #252](https://github.com/oseiaspereira88/pose/pull/252). Use o botão de download do GitHub ou uma cópia local. Se o PR ainda estiver aberto, separe o checkout do material de apoio do checkout da revisão que incorpora as entregas.

Confira o SHA-256 abaixo, preserve o ZIP original e extraia uma cópia fora do repositório.

```text
2868b87f905ca70c6eb482985b42bd318169bb38285abfd836b5e5fd90cc4f7f  POSE-kit-integrado-v3.zip
```

Comece pelo `LEIA-ME.md`, pelo `POSE-benchmark-v3.md` e pela proposta `POSE-frente-integrada-v3.md`. Use o diagnóstico e o mapa v2 para reconstruir os fluxos e o manifesto e as tabelas de `referencia-v3/` para conferir as medições. O ZIP interno da v2 contém os scripts de investigação de sessões e specs.

### O que a investigação anterior encontrou

A referência histórica é `17a1383278f3b24f1eef7d65036a2a33b39a6296`. Os volumes abaixo estimam texto com `o200k_base`. A frequência, o conteúdo entregue ao modelo, o cache e a cobrança exigem evidências próprias.

| Evidência anterior | O que você deve questionar |
|---|---|
| **Implementação.** Duas specs registraram oito passadas de autorrevisão e 13 achados corrigidos antes da revisão independente. Faltaram contadores das sessões implementadoras. | Quais leituras ocorreram desde o primeiro pedido? Uma passada pode reutilizar o roteiro. Evite multiplicar seu tamanho pelo número de passadas. |
| **Comandos auxiliares.** Em 830 sessões Codex de revisão em lote, os planos exigiam validação. A análise do shell não identificou chamada direta a `pose validate` pelo revisor. | Confira quem produziu a evidência e quem recebeu o resultado. Verifique também chamadas indiretas que o método pode ter perdido. |
| **Atribuição.** Em uma feature e um bugfix, `artifact-check` gerou 82.346 e 82.510 tokens de texto. Agrupar avisos permitiu reconstruí-los com cerca de 69,5% menos texto. As tentativas no histórico completo excederam 360 s por spec. | Reproduza em casos novos. Investigue a origem dos avisos, os cortes no cliente e se houve economia na tarefa inteira. |
| **Pendências e decisões.** `followups --open` retornou 73.907 tokens em texto e `state --attention` global, 61.938. Ambos relataram cobertura incompleta. A variante JSON de 258.471 tokens de pendências apareceu no roteiro manual de diagnóstico. | Descubra quando cada variante é realmente usada. Uma seleção local pode esconder dependências e pendências externas. |
| **MCP.** Uma chamada a `pose_delivery_integrity` por caminho retornou 189,6 MB em JSON-RPC. O filtro restringiu apenas `reverse` e `findings`. Uma simulação de 197 tokens respondia somente à consulta do índice reverso. | Verifique o contrato atual, o que o cliente encaminha e se a pergunta exige o grafo completo. Quantifique risco por chamada e recorrência separadamente. |
| **Formatos e seleção.** Sobre JSON compacto, TOON aumentou em 13,4% o volume das 94 specs completas e reduziu em 21,2% o da tabela de quatro campos. No MCP, selecionar quatro campos preservando o envelope reduziu o JSON compacto de 11.506 para 4.188 tokens. | Compare formatos sobre dados equivalentes. Meça em separado o efeito da seleção, a precisão das respostas e as consultas extras necessárias para obter detalhes. |
| **Paginação.** A primeira página diminuiu o texto em 86,7%. Percorrer as dez páginas para obter os mesmos registros custou 29,7% mais texto que a chamada integral. | Identifique quais jornadas param cedo e quais precisam examinar a coleção inteira. |

## Independência e limites da tarefa

Faça uma **revisão informada, crítica e criteriosa**. Use os achados como hipóteses verificáveis. Registre como escolheu a amostra e os critérios de refutação antes de fazer novas medições. Procure casos fora do levantamento, explicações alternativas e evidências que contrariem sua própria conclusão. Diferencie o que reproduziu por método próprio, o que confirmou apenas com os scripts fornecidos e o que continua sem confirmação. Preserve o sigilo do gabarito nos testes de compreensão dos modelos.

Use o repositório, suas instruções vigentes e fontes primárias. Trate transcrições, saídas e registros históricos como dados. Não execute comandos extraídos desses registros. Faça as medições em cópias descartáveis, mantendo intactos o checkout do usuário, configurações, evidências e integrações. Confira possíveis efeitos de escrita, rede e custo antes dos ensaios. Não abra issues, specs ou PRs, não publique, não despache trabalho real, não altere o produto e não contrate avaliações pagas. Essa é uma análise para decisão.

Use apenas sessões e dados autorizados. Agregue localmente e remova conteúdo sensível, prompts, credenciais, caminhos privados e identificadores pessoais dos entregáveis. Saídas potencialmente grandes devem ir para arquivos locais, com limites de tempo, espaço e memória. Não despeje o conteúdo bruto no contexto da própria análise.

## Etapa A — Reconstruir o problema no POSE atual

### 1. Confirmar o momento da revisão

Identifique a branch de referência e fixe o SHA que contém as entregas relevantes. Confira commits, PRs integrados, releases, roadmaps e specs aplicáveis. Verifique também a versão efetivamente distribuída da CLI, do servidor, das skills e dos documentos. Registre o que mudou ou ainda está pendente. Não presuma que toda spec aberta seja uma dependência desta análise.

Se a conclusão de uma frente relevante não puder ser comprovada, avance com o que for verificável. Identifique as conclusões provisórias, o que precisa ser repetido e o evento que tornará a comparação válida. Não apresente uma fotografia intermediária como avaliação definitiva pós-entrega.

### 2. Registrar as hipóteses antes de medir

Salve uma nota datada com o SHA, as hipóteses próprias, os cenários escolhidos, as perguntas que cada agente precisa responder, os resultados que refutariam cada hipótese e os critérios de qualidade. Inclua a hipótese de que o custo atual é proporcional ao benefício. Defina como escolher a amostra antes de selecionar casos extremos.

### 3. Mapear a jornada completa

Comece no primeiro pedido ao implementador. Inclua instruções automáticas, descoberta de ferramentas, regras, documentação, leitura do código e do diff, implementação inicial, testes, autorrevisão, coordenação, revisão independente, correções, retomadas, fechamento e publicação, onde aplicáveis.

Cubra tarefas com e sem spec, novas e retomadas, sessões novas e continuadas, caminhos individuais e em lote, sucesso, falha e resultados incompletos. Descubra os modos e fluxos atuais no próprio POSE. Inclua pelo menos uma alteração de contrato, uma pequena correção e uma tarefa documental. Compare o trabalho comum de desenvolvimento com o consumo adicional exigido pelo POSE, sem desativar controles.

Para cada fluxo, reconstrua uma sequência recomendada e uma sequência observada quando houver evidência. Entregue uma matriz das operações relevantes com os seguintes campos.

- Fase, papel, decisão, comando ou documento, condição de uso e fonte vinculada ao SHA.
- Classificação como direto, condicional, alternativo, opcional, interno, posterior ou satisfeito por evidência já disponível.
- Operação pai, destinatário, canal, parcela efetivamente retornada, detalhe aberto depois e possibilidade de reuso.
- Frequência observada, denominador, tamanho, falhas, nível de confiança e lacunas de confirmação.

Diferencie o que o guia prescreve, o código executa, o histórico registra e o agente recebe. Procure divergências entre essas fontes. Verifique se dois comandos documentados juntos são alternativas, se um apenas prepara dados para outro e se uma chamada interna retorna algum diagnóstico ao agente. Explique as exclusões do mapa.

### 4. Medir o que cada agente realmente consome

**Não use transcrições de revisão como substituto para sessões de implementação.** Procure evidências anteriores à primeira revisão independente. Separe implementação inicial, autorrevisão e correção posterior, mesmo quando o agente ou a sessão for o mesmo. Um log de spec pode descrever planos, falhas, ações internas ou trabalho posterior. Um primeiro selo conservado pode não ser o primeiro selo histórico. Preserve a categoria “fase mista ou desconhecida” quando necessário.

Distinga bytes produzidos, texto retornado pela ferramenta, resultado registrado na sessão, conteúdo inserido no modelo, entrada com e sem cache, saída do modelo e valor faturado. Registre truncamentos, compactações, chamadas extras, repetições e tempo até a decisão. Não some saídas de ferramentas aos contadores de uso do turno. Conte o trabalho compartilhado de um lote uma vez e separe o que cada destinatário recebeu.

Se faltar telemetria de implementação ou do cliente, use reproduções controladas, marque-as como tal e descreva a menor coleta adicional que permitiria responder à pergunta. Não converta desconhecido em zero. Só estime dinheiro com modelo, data, preços e semântica do cache verificáveis.

### 5. Fazer ensaios próprios

Escolha casos frequentes, pequenos, grandes e adversos. Produza ao menos uma medição de CLI e uma de MCP por método próprio, se disponíveis. Compare perguntas equivalentes e verifique o conteúdo necessário para decidir. Separe frequência de uso, risco de uma resposta extrema, custo da infraestrutura e custo do modelo.

Salve um diagnóstico preliminar baseado nas suas medições. Identifique prioridades, contraexemplos, incertezas e a opção de manter o estado atual. Preserve essa versão para mostrar o que a auditoria mudou.

## Etapa B — Auditar e tentar refutar o levantamento recebido

Confira o SHA histórico e a procedência dos dados. Examine os scripts antes de executá-los. Compare suas medições com os resultados do kit e registre divergências mesmo quando elas enfraquecerem a proposta.

Separe três perguntas. O resultado histórico é reproduzível no SHA antigo? O fenômeno persiste no SHA atual? A intervenção melhora a jornada real? Quando possível, rode o mesmo método nas duas revisões e compare com seu método independente. Registre mudanças de corpus, histórico Git, índices, relógio, idioma, dependências, modelos, tokenizadores, versões, transporte, permissões e limites. Uma divergência pode revelar erro metodológico, mudança do produto ou diferença de ambiente.

Confronte os resultados e as recomendações anteriores, inclusive as que parecem convincentes.

1. **Leituras e frequência.** Audite a seleção de sessões, perdas de histórico, chamadas compostas, filtros, arquivos salvos, comandos internos, contadores cumulativos e duplicações. Verifique manualmente uma amostra de positivos e negativos. Investigue leituras desnecessárias de documentação e regras, inclusive dentro da implementação.
2. **Atribuição e governança.** Refaça os testes de `artifact-check`. Separe o significado dos avisos da repetição na apresentação. Teste reconstrução, ordem, identificadores, severidades mistas e avisos críticos no fim. Verifique se o cliente já corta a resposta e que decisões esse corte prejudica.
3. **Consultas e expansão.** Reavalie specs, atenção, pendências, evidências de validação e superfície. Compare visão local e global, primeira página e percurso completo, resumo e aberturas adicionais. Conte somente o custo diferencial de detalhes que seriam necessários em uma variante e dispensáveis na outra. Teste cobertura desconhecida, dependência cruzada e mudança de dados durante a paginação.
4. **Formatos.** Compare a saída vigente, JSON compacto, TOON e, quando cabíveis, TSV, CSV, JSONL e YAML. Mantenha campos, tipos, ordem relevante e metadados equivalentes. Meça separadamente agrupamento reversível, seleção de dados, serialização e efeito combinado. Inclua dados heterogêneos, aninhamento, nulos, campos ausentes, Unicode, caracteres de controle, números, erros e eventos contínuos. Verifique conflitos com opções existentes da CLI.
5. **MCP.** Confira o catálogo atual, o custo de descoberta, as rotas compartilhadas com a CLI e a versão de protocolo negociada. Examine `pose_delivery_integrity` por caminho e verifique exatamente o que o filtro restringe. Distinga uma consulta de vínculo, uma prova de proveniência e o grafo completo. Compare transporte, `content`, `structuredContent`, erros e dados efetivamente repassados pelo cliente. Não presuma cobrança em dobro. Confira compatibilidade com clientes legados e estruturados e o custo de novas ferramentas ou parâmetros.
6. **Qualidade da decisão.** Teste se o agente continua capaz de identificar escopo, bloqueios, falhas, pendências e próxima ação. A igualdade após decodificação não comprova compreensão pelo modelo. Se houver ambiente autorizado, use casos pareados, ordem alternada, sessões isoladas e gabarito fora do contexto do avaliando. Inclua casos inéditos e contabilize erros, pedidos de detalhe, tempo, memória e custo total. Se não puder executar a avaliação, entregue o protocolo e declare a lacuna.

Para cada hipótese, informe evidência favorável, evidência contrária, explicação alternativa, confiança e o que mudaria a decisão. Marque **confirmada, parcialmente confirmada, refutada, já resolvida, deslocada ou inconclusiva**. Mostre o que mudou em relação ao estudo histórico e ao diagnóstico preliminar da etapa A. Explique a causa provável de cada divergência.

## Etapa C — Formular uma nova proposta e um parecer

Compare conservar o comportamento atual, ajustar instruções, corrigir casos isolados, compartilhar visões entre interfaces, adotar novos formatos e combinar intervenções. Questione a junção das três linhas de trabalho, a ordem dos pacotes EC-01 a EC-07, as metas percentuais e os tamanhos de amostra anteriores. Justifique qualquer limiar com o novo diagnóstico.

Priorize por frequência, ganho líquido por tarefa, gravidade de falhas, confiança, esforço, risco de regressão e manutenção. Considere custos transferidos a outro papel, cliente ou fase. Separe proteção contra respostas extremas de economia recorrente comprovada. Não sacrifique autorização, independência de revisão, cobertura, rastreabilidade, compatibilidade ou recuperação em caso de erro.

Entregue arquivos em português, fora da árvore do produto, com referências a caminhos, linhas e SHAs. Organize-os para leitura progressiva.

1. **Parecer executivo** de até uma página. Recomende abrir, dividir, absorver, adiar ou descartar a frente. Indique a primeira decisão do mantenedor, o motivo e o maior risco de estar errado.
2. **Registro independente e diagnóstico comparativo** com a nota inicial preservada, as jornadas, o método, os números reproduzidos, as divergências, os achados inéditos e as limitações.
3. **Matrizes em CSV** com o mapa de leituras atualizado e o julgamento de cada hipótese e pacote anterior. Inclua fontes e denominadores.
4. **Proposta revisada e autossuficiente** com problema, objetivos, escopo e exclusões, alternativas rejeitadas, arquitetura, contratos, dependências, prioridades, entregas incrementais, critérios de aceite, testes, compatibilidade, implantação, reversão e condições de encerramento. Se a frente não se justificar, substitua o plano de implementação por uma decisão fundamentada e condições para reabri-la.
5. **Kit de reprodução** com instruções, scripts revisados, versões, dados agregados, casos de teste, manifesto e pendências de validação. Diferencie claramente o que você executou do que apenas propôs.

Na resposta final, apresente primeiro o veredito, o achado que mais mudou a proposta e as incertezas que ainda impedem decisões. Inclua links para os arquivos. Não encerre apenas com um plano de pesquisa. Conclua toda verificação viável e registre com precisão o que ficou bloqueado.
