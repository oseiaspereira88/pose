# ADR: Ciclo de vida do armazenamento e verificação histórica

## Status

Accepted — contrato base aprovado em 17/12/2026 pela resposta `base` à [ação de decisão](../../execution/actions/act-bb2c742770d8a132.jsonl), revisão 2, identidade declarada. O aceite cobre as cinco classes, a medição e as três garantias de verificação. A substituição de originais, a expiração de provas e os perfis padrão exigem decisões futuras. Vinculada ao [roadmap de sustentabilidade](../roadmaps/pose-storage-sustainability.md). A decisão não ativa expiração, migração ou coleta. As decisões em vigor sobre imutabilidade e compatibilidade permanecem aplicáveis.

## Context

O [censo da revisão e049d2984](../../knowledge/reports/pose-storage-retention/2026-12-17/levantamento-retencao-pose.md) mediu 1.217 MB versionados. Dos 1.157 MB de evidências, a compressão reversível em memória deixou 196 MB antes de metadados. A hipótese de apagar integralmente a evidência de specs fechadas há 90 dias pouparia só 9,64 MB. Faltou um único transcript de uma conclusão recusada e o histórico deixou de verificar no ensaio isolado.

A [decisão de layout](2026-12-02-instance-layout-by-purpose.md) agrupa pela finalidade. A [proposta de arquivo](2026-11-17-separate-active-spec-discovery-from-historical-artifact-resolution.md) preserva a descoberta por identidade. Ainda é preciso decidir quais dados serão necessários depois da entrega, como recuperá-los e quem tem autoridade para mudar essa garantia.

## Decision

Separe quatro operações. O arquivamento muda a localização. A compactação muda a representação e preserva os bytes. A consolidação acrescenta uma declaração verificável sobre a entrega. O expurgo retira material e pode reduzir o que é possível demonstrar. Nenhuma autorização implica a seguinte.

### Contrato do produtor

| Classe | Exemplos e responsável | Conservação e marco de saída |
|---|---|---|
| Permanente | Projeto e governança mantêm intenção, ADRs, requisitos, emendas e política histórica | Preservar por identidade e revisão. A descoberta pode arquivar sem apagar. |
| Probatória | Revisão e entrega mantêm recusas, tentativas, aprovações, selos, resultados referenciados e recibos | Preservar a garantia original. Aceitar outra representação apenas com equivalência e restauração demonstradas. |
| Operacional | Execução mantém checkpoints, sessões, trabalho pendente e diagnóstico | Apurar término confirmado, dono, retomada e referências antes de liberar. Promover a prova antes de publicar um vínculo. |
| Temporária | O escritor mantém staging e sobras locais | Exigir identidade de operação, término, confinamento e ausência de leitor. Aplicar limites por tempo e espaço. |
| Derivada | O publicador mantém índices, caches e projeções | Recriar de fonte canônica demonstrada. Preservar descritores exigidos, gerações em uso e snapshots históricos. |

A classe segue o tipo e sua história. Um resultado pode ser promovido, uma entrada no journal pode proteger um relatório vencido e uma tentativa em execution pode ser probatória. Tipos desconhecidos, retenções explícitas, conflitos e lacunas de autoridade ficam protegidos. Uma nova espécie de arquivo exige regra, dono, leitores, sensibilidade, fonte, política Git e teste de cobertura.

### Matriz de consumo e custódia

Toda leitura precisa identificar o projeto e a revisão. As garantias mínimas abaixo limitam a decisão de retenção, inclusive quando os arquivos saem da vista de trabalho ativo.

| Operação | Fonte de autoridade e material exigido | Se a cobertura estiver incompleta |
|---|---|---|
| Descoberta por CLI e MCP | Catálogo de identidades e referências, com política de visibilidade explícita | Informar a lacuna e manter acesso direto às identidades conhecidas. Não autorizar descarte. |
| Revisão e fechamento | Bundle, testemunhos, histórico ordenado de recusas, política selada e bytes vinculados | Recusar o fechamento afetado. Uma decisão de outro escopo não supre a ausência. |
| CI e publicação | Revisão Git fixada, geração, resultados consumidos, manifestos e arquivos duráveis necessários | Interromper a publicação se não for possível reconstruir em clone limpo. |
| Consulta federada | Projeto proprietário, revisão do consumidor e resolução no pin, inclusive após realocação | Conservar a origem até o consumidor ser qualificado. Descoberta não transfere direito de escrita. |
| Retomada local | Estado da operação, proprietário e baseline, sem exportar sessões privadas | Bloquear coleta até comprovar término e ausência de continuação. |
| Suporte e auditoria | Autoridade do emissor, histórico de revogações, compromisso selado e nível solicitado | Registrar o que permanece verificável e recusar o nível que perdeu um pré-requisito. |

**Como medir.** Conte arquivos diretos e agregue os descendentes uma vez. Separe nomes lógicos de objetos únicos, árvore no disco, blobs do commit, estimativa histórica e transferência medida. A duração de um diagnóstico não define a idade de uma prova. Uma consulta incompleta nunca certifica bytes recuperáveis.

### Limites de confiança

| Pergunta | Material mínimo a qualificar | Se faltar |
|---|---|---|
| Qual decisão foi emitida e por quem? | Comprovante autorizado, vínculo ao evento de fechamento, política, ordem, obrigações e cadeia de julgamentos | Informar que a decisão não pôde ser autenticada. |
| Consigo auditar a decisão em detalhe? | Originais exatos ou representação integral restaurável, testemunhos, índices de cobertura e provas | Recusar auditoria completa e explicar se houve perda, indisponibilidade ou expiração autorizada. |
| Consigo reproduzir a execução? | Além dos bytes, revisão, entradas, ferramentas e ambiente reproduzíveis | Indicar os pré-requisitos ausentes. Uma assinatura não torna um serviço externo reproduzível. |

O evento `spec-close-record/v1` pertence ao journal de fechamento e realocação. O novo `spec-closure/v1` proposto vincula a esse evento requisitos, emendas, commits, validações, achados, rejeições, aprovações, política e obrigações. Primeiro persista a identidade da transição. Depois vincule a ela o comprovante sem incluir o digest futuro no evento já publicado. Uma falha intermediária deixa consolidação pendente, com as provas originais preservadas. Proibir emissão retroativa de aprovação e distinguir uma observação histórica de uma decisão emitida no momento da entrega.

O verificador existente continua exigindo os seus insumos. Uma consulta explícita de decisão consolidada jamais altera o resultado de auditoria exigido por um leitor antigo. O verificador deve separar a validade no fechamento da revogação ou reabertura posterior. A aprovação original não autoriza nova entrega. A ausência de uma recusa anterior continua detectável.

### Armazenamento e autoridade

Manter no Git o material durável exigido no contrato da instância. Separar estado local reproduzível de material necessário por outra máquina. Um clone autossuficiente deve funcionar sem serviço proprietário. Oferecer transporte compartilhado opcional com identificação do projeto e verificação integral no destino. Uma cópia em cache não é fonte de autoridade. Não exportar segredos, sessões privadas ou chaves.

Qualificar publicação em fases. Inventariar fontes e consumidores, calcular plano vinculado à revisão, verificar uma cópia independente, publicar o vínculo de forma durável e só então considerar substituir réplicas. Registrar a transição que explica cada caminho ausente e verificar o conjunto exato de alterações no Git. Conservar leitura nos pins históricos. Não reescrever história, eliminar quota, ocultar ausências desconhecidas ou confundir exclusão do checkout com eliminação de todas as cópias.

### Escolhas ainda abertas

1. **Substituição reversível.** Decidir separadamente depois de medir custo de leitura, pico de migração e recuperação em máquina limpa. Se houver veto, manter originais e deixar a função restrita à cópia.
2. **Expiração com perda de capacidade.** Decidir por contrato prospectivo e projeto. A alternativa conservadora preserva todos os bytes. Uma aceitação exige declaração anterior à produção, leitores qualificados, prazo, confirmação específica, liberação de retenções, quarentena e recibo. Um veto é um resultado admissível. Em nenhum caso aplicar a contratos legados.
3. **Perfis.** Simular Essential, Balanced e Audit antes de escolher um padrão para instalações novas. Não mudar contratos via upgrade. Uma organização pode exigir retenção mais longa. Ausência de regra mantém o comportamento atual.

### Alternativas consideradas

- **Prazo único a partir de done.** Desconsidera pendências e perde rejeições de rodadas anteriores.
- **Conservar só a última aprovação.** Impede demonstrar a sequência de objeções e o consumo de tentativas.
- **Empacotar tudo em um arquivo mutável.** Aumenta o custo de consulta pontual, reescrita e concorrência.
- **Dependência obrigatória de serviço externo.** Prejudica adoção offline e recuperação independente.
- **Guardar todos os bytes soltos por padrão indefinidamente.** É compatível com o legado e serve de controle, mas mantém o custo crescente por checkout.

## Consequences

Haverá mais código de resolução, medição e recuperação. A primeira cópia pode aumentar o uso de disco. O histórico de engenharia continuará crescendo. O produto deverá mostrar separadamente os bytes no checkout, no armazenamento de provas e no histórico Git. Consultas de escopo não devem varrer a história completa. Uma auditoria global deve declarar o custo e a cobertura.

Reavaliar o contrato se o custo líquido piorar, se uma revisão histórica mudar de veredito, se uma recusa desaparecer, se o clone depender de credenciais não declaradas ou se uma falha de cobertura permitir expurgo. Bloquear a capacidade afetada até reproduzir e corrigir a divergência.
