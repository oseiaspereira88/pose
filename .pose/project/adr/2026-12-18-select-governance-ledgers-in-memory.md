# ADR: Seleção de registros de revisão por operação

## Status

Accepted em 18/12/2026 pelo mantenedor para `ledger-selection/v1` da [spec de leitura por escopo](../specs/2026-11-17-pose-governance-ledgers-indexed-by-scope.md). A decisão se restringe à leitura em memória. O restante da [proposta de arquivamento](2026-11-17-separate-active-spec-discovery-from-historical-artifact-resolution.md) segue separado.

## Context

Medição antes da mudança no motor de 10502d25c, com a memoização por filtro habilitada. Um teste Go por overlay criou um Git temporário por célula, N atestações sintéticas com donos diferentes e K consultas por IDs ausentes. Contamos entradas no decoder de cabeçalho, cópias do resultado, aberturas de arquivos de atestação pelo adaptador Files e auditoria final da operação.

| N | Decodificações no legado para K de 1, 8 e 32 | Aberturas na captura e na auditoria | Decodificações e aberturas no layout 2 |
|---|---|---|---|
| 8 | 8, 64, 256 | 8 + 8 | 0 |
| 32 | 32, 256, 1.024 | 32 + 32 | 0 |
| 256 | 256, 2.048, 8.192 | 256 + 256 | 0 |

Todas as consultas retornaram vazio completo e a auditoria não apontou divergências. Houve K cópias por passagem e zero verificações de payload selecionado. Repetir os mesmos filtros dentro da operação só repetiu as cópias. A contagem do layout 2 exclui o trabalho de listar e auditar diretórios. O experimento isola seleção, sem estimar a latência de um gate completo.

## Decision

Usar o mapa nativo do layout 2, o leitor por escopo dos runs e a captura existente de cabeçalhos de bundles. Para as atestações no diretório legado compartilhado, selecionar por dono uma vez por operação, raiz e produtor. Guardar apenas referências ordenadas e perdas. Respeitar a autorização e a auditoria da vista. Limitar a seleção derivada a 10.000 registros por coleção, 128 MiB de entrada e 8 MiB de metadados ou limites menores da operação. Recusar cobertura insuficiente sem publicar prefixos. Sem vista compartilhada, ler diretamente. Verificar o registro canônico de cada candidato. Preservar a leitura global de payloads, inclusive registros sem dono, nas auditorias.

## Consequences

Não há índice persistente, nova autoridade, mudança de schema público ou escrita de provas. Uma nova operação recaptura as fontes. A auditoria de frescor e o custo das cópias independentes permanecem. A seleção pode falhar explicitamente quando não for possível garantir a cobertura da coleção.
