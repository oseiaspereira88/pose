---
slug: pose-mcp-server-thin-adapter
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-delivery-and-index-leave-the-cli, pose-validate-leaves-the-cli
remediates:
priority: 36
components: pose-mcp
task_type: refactor
delivers: capability:mcp-server-thin-adapter
surface: standard
---

# Spec: Servidor MCP como adaptador fino

## 1. Intent

### Goal

`mcpserver/server.go` (3.829 linhas) é dividido em transporte, autenticação e despacho, e cada ferramenta chama um caso de uso tipado, sem o registro de comandos em processo.

### Business value

O MCP alcança parte das capacidades por nome e argumentos de texto; a paridade CLI/MCP depende de convenção. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Transporte, autenticação e despacho ficam em arquivos ou pacotes separados.
- R2: Nenhuma ferramenta MCP usa `RegisterInProcessCommand`.
- R3: Um teste de paridade compara saída da CLI e do MCP para cada capacidade comum.

## 3. Technical Plan

### Artifacts

- modified: pose-mcp/internal/pose/extensions.go
- created: pose-mcp/internal/mcpserver/common_reads_parity_test.go
- created: .pose/execution/starts/pose-mcp-server-thin-adapter.json
- modified: pose-mcp/internal/mcpserver/server.go
- created: pose-mcp/internal/mcpserver/authentication.go
- created: pose-mcp/internal/mcpserver/transport.go
- modified: pose-mcp/internal/pose/cli.go
- modified: pose-mcp/internal/pose/common_operation.go
- modified: pose-mcp/internal/pose/common_operation_test.go
- modified: pose-mcp/internal/cli/common_operation_register.go
- created: pose-mcp/internal/cli/mcp_adapter_parity_test.go
- modified: pose-mcp/ARCHITECTURE.md
- created: pose-mcp/internal/cli/mcp_route_parity_test.go
- modified: pose-mcp/internal/delivery/index_schema.go
- created: .pose/project/changelogs/unreleased/pose-mcp-server-thin-adapter.md

### Delivery targets
- capability:mcp-server-thin-adapter module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 5. Decisions

### Decision D1
- Basis: R3
- Cada ferramenta anunciada tem uma única resposta: o teste que a compara com a CLI, ou o motivo de não haver comando. O teste lê o catálogo anunciado, então uma ferramenta nova sem resposta falha.

### Decision D2
- Basis: R3
- Onde um canal envolve o documento em outro, compara-se a parte comum, nomeada no caso. Instantes e custos da chamada ficam fora; a ordem entre saída e erro de `check` também.

### Decision D3
- Basis: R3
- A divergência encontrada é corrigida, e não registrada como exceção: um índice sem arestas é lido como foi escrito, com lista vazia. É a única mudança de saída desta spec.

## 6. Validation

### Strategy

R1 inspeciona arquivos e executa testes HTTP, stdio e autenticação. R2 verifica ausência de registro aberto no código de produção, paridade das operações de leitura, concorrência, cancelamento e fallback. R3 compara consultas CLI e MCP em fixture e enumera lacunas por rota.

### Execution log

- self-review: at=2027-01-01T21:10:24Z session=same passes=2 findings=2 fixed=2 stop=clean

2027-01-01 · R3 completo. TestEveryMCPToolHasAParityAnswer cobre as 69 ferramentas
anunciadas: 44 comparadas com a CLI e 25 com motivo declarado para não haver comando.
TestMCPRouteParity acrescenta 22 casos sobre projetos de teste e
TestMCPRefusalsAreTheCLIs compara seis recusas. Achado: `pose_delivery_integrity`
devolvia `edges: null` para um índice sem arestas, e `surface-check --json` devolvia `[]`;
corrigido em ExpandIndex. Segundo achado, no próprio teste: o índice da fixture não era o
do motor, e a comparação passou a usar um projeto indexado. Passaram internal/delivery,
internal/mcpserver e os testes de entrega e superfície de internal/cli.
Suíte completa aprovada sobre 758e48eca e o commit seguinte da CLI. Windows e macOS nativos não foram exercitados.

2026-12-28 · Continuidade 13. TestActionOpenHTTPCLI compara a gravação de ações em raízes independentes, campos do pedido, efeitos e alvos. Uma categoria desconhecida produz erro sem persistência nos dois canais. Duas rodadas passaram junto com TestCommonReadsHTTPCLI. Outras mutações continuam pendentes. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. A matriz HTTP/CLI compara solicitações abertas, filtradas e individuais, catálogo vazio e instalado, estatísticas, insights, uso e os vereditos de skills-check e lint-spec. A projeção MCP ordena extensões e arquivos por nome. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12, a partir de knowledge:pose-continuation-11. TestCommonReadsHTTPCLI compara duas páginas HTTP de specs em rascunho com a seleção completa da CLI, incluindo ordem e dependências. Verificações e limites em knowledge:pose-continuation-12.

2026-12-28 — R3. TestMCPBoundReadParity passou em nove casos HTTP/CLI.
Três consultas next, listagem por status, estado de início e estado de
release complementam suggest e followups. Para as rotas diretas o contador
de CLI interna permanece constante. A lista compara conteúdo e contagens,
o início compara o status da resposta composta. Faltam outras ferramentas
e os demais campos exclusivos dos envelopes.

Separados autenticação por token, transporte HTTP/SSE e stdio e despacho.
As duas operações locais usam vínculos fixos com parâmetros tipados.
O registro por nome existe apenas como fixture de teste. Preservados
limite de concorrência, cancelamento e fallback quando o binário muda.
Na comparação com a versão anterior, initialize, tools/list e pose_suggest
coincidiram nos 62408 bytes. O teste de paridade cobre suggest e followups
abertos e completos, e ignora somente generated_at. Outras capacidades
têm testes próprios, sem paridade exaustiva do inventário de rotas.

### Requirement trace

- R1 [satisfied] test:TestTokenAuthRejectsNoHeader
- R2 [satisfied] test:TestMCPBoundReadParity test:TestCommonReadsHTTPCLI
- R3 [satisfied] test:TestEveryMCPToolHasAParityAnswer test:TestMCPRouteParity test:TestMCPRefusalsAreTheCLIs test:TestMCPBoundReadParity test:TestCommonReadsHTTPCLI

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
