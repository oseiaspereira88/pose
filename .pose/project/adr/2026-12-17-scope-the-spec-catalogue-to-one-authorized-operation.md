# ADR: Catálogo de specs por operação autorizada

## Status

Accepted em 17/12/2026. O mantenedor aprovou nesta sessão somente o catálogo em memória e a leitura completa com memória limitada. Esta decisão separa o contrato `catalogue/v1` da [proposta de descoberta e arquivo](2026-11-17-separate-active-spec-discovery-from-historical-artifact-resolution.md), que continua em proposta.

## Context

Consultas repetidas pelo slug copiam e percorrem a lista inteira. Uma pasta sem layout reconhecido e um link para fora do projeto produziram a mesma saída de descoberta de uma árvore íntegra. Uma identidade oculta pode tornar incorreta uma resposta de ausência ou unicidade. A [medição com até 50 mil specs](../../knowledge/reports/pose-storage-retention/2026-12-17/scale.md) exige um caminho para conjuntos maiores que o orçamento de retenção.

## Decision

A [spec do catálogo](../specs/2026-11-17-pose-spec-catalogue-indexed-by-identity.md) qualifica o leitor de árvore nos layouts 1 e 2. Cada operação autorizada captura metadados e localizações por projeto, raiz, revisão e contexto de leitura. A identidade local é o slug dentro dessa captura. A consulta valida contenção e abre o corpo solicitado. Uma chave repetida mantém a ambiguidade. Um cache nunca concede autorização.

O contrato interno agrupa entradas, posições por identidade, cobertura e perdas com caminho e razão. A operação admite até 10 mil registros e 8 MiB de metadados retidos. Uma leitura admite 128 MiB de entrada, subordinados ao orçamento da operação pai. Acima do limite de retenção, descarte a tabela parcial e percorra todo o inventário com memória limitada para a consulta pontual. A lista completa mantém o custo de materializar a resposta solicitada. Se a leitura não puder completar, reporte `catalogue-incomplete` e impeça a certificação. Preserve os erros de conflito, mudança dos insumos e contrato desconhecido. Uma auditoria final verifica novamente a captura.

Reconheça README, journals auxiliares e assets de layouts conhecidos. Uma localização não qualificada, inclusive material sob o prefixo reservado de arquivo, impede certificar unicidade. Duas localizações físicas continuam distintas. Não existe provedor de arquivo aprovado.

## Consequences

- A tabela em memória economiza percursos repetidos dentro de uma operação. Uma consulta após o limite de retenção pode custar outra passagem completa.
- Um índice persistente por HEAD não cobriria edições locais. Uma lista truncada ocultaria identidades. Aumentar o teto sem limite transferiria o crescimento para a memória.
- Os consumidores devem tratar cobertura insuficiente explicitamente. Listagens válidas preservam os filtros e o formato atuais. Não há mudança de seleção padrão, movimentação, substituição, exclusão, expiração ou adoção de perfil.
- Permanecem as garantias do [contrato de ciclo de vida](2026-12-17-storage-lifecycle-and-historical-verification.md). Esta decisão não aprova os demais contratos da proposta de novembro.
