# ADR: Trabalho ativo na CLI e descoberta negociada no MCP

## Status

Accepted em 18/12/2026. O mantenedor aprovou nesta sessão o contrato `spec-discovery/v2` com CLI ativa por padrão, histórico explícito e MCP v2 opt-in. Esta decisão complementa o [catálogo por operação](2026-12-17-scope-the-spec-catalogue-to-one-authorized-operation.md). A parte de arquivo físico da [proposta original](2026-11-17-separate-active-spec-discovery-from-historical-artifact-resolution.md) continua em discussão.

## Context

Na amostra de 706 specs de 17/12, 605 já eram históricas. Uma consulta de trabalho aberto e um cálculo de prazos dependem de seleções diferentes. O Conductor envia apenas projeto e status opcional. Gantt precisa do universo completo, métricas usam datas e a retrospectiva lê o texto com as datas de conclusão. Em erro da ferramenta, Gantt responde com erro, as métricas podem perder datas e a retrospectiva registra a lacuna. Nenhum desses clientes negocia v2. A busca em scripts e workflows locais não encontrou consumidor da CLI sem filtros dependente do universo completo.

## Decision

Adotar a [matriz de seleção](../specs/2026-11-17-pose-spec-discovery-selects-active-work.md) nas entradas de descoberta do POSE 8. A CLI começa em `active/any`. O MCP exige `discovery_contract=spec-discovery/v2` e confirma o contrato na resposta. Ausência ou `spec-discovery/v1` preserva o universo completo, filtros e formato legados. Os leitores de identidade, obrigações, roadmaps e gates mantêm sua leitura completa.

A CLI com `--json` entrega um array. Com `--envelope` e no MCP v2, devolver `selection`, `coverage.complete`, `count_basis=exact`, `excluded_terminal` (terminais excluídas pela visão ativa antes dos demais filtros), `specs[].storage.archived` e a consulta de pendências. A cobertura insuficiente ou a ambiguidade interrompe a consulta, inclusive se o filtro ocultaria o problema. Seleção inválida dá erro de uso (2), falha de leitura dá erro operacional (1). O MCP devolve erro da ferramenta. A paginação mantém o limite de 500 e vincula ainda seleção, contrato e catálogo de metadados completo.

## Consequences

Scripts que esperam todas as specs devem indicar `--visibility all`. Os modos de revisão compartilham a descoberta. O leitor qualificado é o de árvore. Uma consulta histórica por armazenamento arquivado pode retornar zero. Conteúdo em área reservada sem provider habilitado impede certificar cobertura. Habilitar relocação exige a qualificação do journal e da resolução histórica na spec de arquivo. Não se movem ou expiram artefatos.
