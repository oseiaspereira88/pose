---
type: handoff
slug: pose-dist-architecture-and-capability-map
owner: @pose-maintainers
sensitivity: public-internal
created_at: 2026-12-02
last_reviewed_at: 2026-12-02
expires_at: 2027-01-01
source_refs:
  spec: "spec:pose-common-domain-and-cli-mcp-handoff"
  workflow: .pose/workflows/refactor.md
  commands:
    - "pose knowledge-check --strict"
    - "pose knowledge-housekeeping list-expired"
    - "pose knowledge-suggest modularizar arquitetura capacidades"
    - "pose check --strict"
  external_sources:
    - {url: "https://blog.cleancoder.com/uncle-bob/2012/08/13/the-clean-architecture.html", accessed_at: "2026-12-02"}
    - {url: "https://go.dev/doc/modules/layout", accessed_at: "2026-12-02"}
---

# Arquitetura e mapa de capacidades do pose-dist

## Contexto

O briefing é **incompleto**. A direção discutida é modularizar o motor do POSE
por capacidade, explicitar as fronteiras entre regras de governança e
infraestrutura e tornar a arquitetura navegável para pessoas e agentes.
Outro agente está implementando em lote specs que afetam módulos e componentes
existentes. Retome o levantamento sobre a `main` do `pose-dist` após confirmar
o merge do lote e identificar as specs e os commits que entraram.

## Estado atual

Última revisão do briefing em 2026-12-02. A leitura estática usou o checkout
local `da0c5db6` e comparou a concentração de código com o gitlink
`dec2e64c` fixado pelo Harne8. Use os números como referência histórica.

- `pose-mcp` é o módulo Go principal. O mesmo binário expõe a CLI e o servidor
  MCP via `pose serve`. `mcp-enforce` é o segundo módulo Go e oferece
  identidade, autorização e auditoria como biblioteca ou sidecar.
- Em `pose-mcp`, `internal/pose` concentra o motor compartilhado,
  `internal/cli` concentra comandos e parte da orquestração, e
  `internal/mcpserver` atende o protocolo e despacha ferramentas. Bootstrap,
  runtime opcional de worktree, scaffold, uso e observabilidade têm pacotes
  próprios. A distribuição também inclui Action, extensões e site de docs.
- Na revisão local, os dois módulos somavam 128.716 linhas físicas de Go de
  produção, excluídos testes, `testdata` e arquivos marcados como gerados.
  `internal/pose` tinha 74.134 linhas e `internal/cli`, 43.922. Juntos,
  representavam 91,7% do total. Havia 22 arquivos com pelo menos mil linhas.
- `review_bundle.go` combina coleta, digests, selagem, atestação e verificação.
  `mcpserver/server.go` combina transporte, autenticação e despacho.
  `Store` acumula acesso a arquivos e estado de várias operações. A spec de
  tempo da CLI registra que os testes compartilham o diretório corrente.
- A direção proposta usa a regra de dependências da Clean Architecture.
  Organize pacotes internos por capacidade, use contratos de dependência
  pequenos onde houver efeitos externos e compartilhe casos de uso tipados
  entre CLI e MCP. Avalie novos módulos Go ou processos quando houver consumo,
  versionamento ou isolamento operacional independente.
- O ADR de domínio compartilhado já oferece bases para essa direção. A
  arquitetura-alvo, o inventário completo e a ordem de migração dependem da
  releitura pós-merge. A análise inicial não executou a suíte nem mediu
  sessões de agentes.

## Próximos checks

1. Fixe o SHA da `main` pós-merge. Reconcilie as specs recém-integradas com
   os componentes, os pontos de entrada e o grafo de imports. Refaça a
   medição de concentração com a mesma metodologia.
2. Inventarie **todas as capacidades** a partir dos catálogos CLI e MCP, do
   código, de `.pose/capabilities/`, das specs e dos ADRs. Para cada capacidade,
   identifique finalidade, pacote responsável, entradas, contratos,
   dependências, efeitos, testes e evidências. Diferencie capacidade de
   produto, módulo Go, pacote e componente distribuído.
3. Dê a cada capacidade seu próprio `README.md`, no caminho canônico que o
   inventário indicar. Use o `README.md` principal como índice de capacidades
   e módulos. Crie um `architecture.md` geral e um `architecture.md` por
   módulo, com referências nos respectivos READMEs. Relacione a arquitetura
   geral às visões de módulo e documente responsabilidades, fluxos, direção
   dos imports e pontos de extensão. Distinga o desenho observado das
   propostas futuras e use links relativos para as fontes canônicas.
4. Após reavaliar as fronteiras, proponha a spec e o ADR da mudança
   estrutural. Considere `followups` como piloto de baixo risco, com consulta
   tipada, paridade CLI/MCP e coerência com a projeção de obrigações.
   Reavalie também a passagem explícita do diretório de execução da CLI.
5. Use o POSE para governar o piloto. Compare binários do commit-base e do
   candidato sobre as mesmas fixtures. Registre paridade, direção dos
   imports e tempo de validação. Em tarefas equivalentes de agente, meça
   tempo até localizar a regra e rodar o primeiro teste relevante, arquivos
   lidos e alterados e achados de revisão. Use os resultados para decidir
   a próxima extração.

## Riscos

- O lote em implementação pode alterar fronteiras e invalidar a ordem
  sugerida. Atualize o inventário a partir do SHA pós-merge.
- Em revisão e fechamento, proteja digests históricos, cobertura de
  fontes, autoridade por projeto, autorização de escrita e recibos.
  Preserve a fronteira de execução externa de checks. Use fixtures legadas
  e testes de paridade antes de mover esses fluxos.
- Meça redução de acoplamento e de custo de validação. Use o tamanho dos
  arquivos como sinal de dificuldade de navegação. Mantenha a documentação
  próxima dos responsáveis e evite descrições duplicadas.

## Próximo owner

`@pose-maintainers`. Retome após o merge do lote na `main` do `pose-dist`.
Se o merge ainda estiver pendente na revisão do handoff, atualize o
checkpoint e reavalie a vigência do registro.

Localize o registro com `pose knowledge-suggest modularizar arquitetura capacidades`
no checkout do `pose-dist` ou pelo identificador
`knowledge:pose-dist-architecture-and-capability-map`.

## Referências

- [ADR de domínio compartilhado e runtime opcional](../adr/2026-10-14-shared-domain-and-optional-worktree-runtime.md)
- [Spec de operações comuns e handoff CLI/MCP](../specs/2026-10-14-pose-common-domain-and-cli-mcp-handoff.md)
- [Spec de tempo de testes da CLI](../specs/2026-10-30-pose-cli-test-wall-time.md)
- [Spec de dogfood do produto standalone](../specs/2026-07-18-pose-standalone-dogfood.md)
- [Workflow de refactor](../workflows/refactor.md) e [workflow de documentação](../workflows/documentation-update.md)
- [CI do produto](../../.github/workflows/ci.yml) e [mapa de módulos](../indexes/repo-map.json)
