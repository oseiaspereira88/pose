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
    - "pose check --strict --timings"
    - "pose knowledge-suggest modularizar arquitetura capacidades"
  external_sources:
    - {url: "https://blog.cleancoder.com/uncle-bob/2012/08/13/the-clean-architecture.html", accessed_at: "2026-12-02"}
    - {url: "https://go.dev/doc/modules/layout", accessed_at: "2026-12-02"}
---

# Arquitetura e mapa de capacidades do pose-dist

## Contexto

A proposta é modularizar o motor por capacidade, explicitar as fronteiras
entre regras de governança e infraestrutura, e tornar a arquitetura
navegável para pessoas e agentes. Este briefing é a proposta consolidada,
escrita depois de integrado o lote de 2026-12-02. Ele substitui o rascunho
inicial, que levantava a direção sem medição.

A spec `pose-instance-layout-decision` registra este briefing porque o
inventário do layout cita o mapa de capacidades. A migração de pacotes Go e a
política de imports descritas aqui não fazem parte daquela spec nem do roadmap
`pose-instance-layout`; são proposta para a spec
`pose-common-domain-and-cli-mcp-handoff`, citada no frontmatter.

Coordene com o briefing de layout da instância
(`knowledge:pose-instance-layout-and-migration`): as famílias de artefatos
persistidos e os pacotes por capacidade compartilham o mesmo inventário.

## Diagnóstico (medido em 2026-12-02, `main` do pose-dist com o lote integrado)

- **Concentração.** `pose-mcp` tem ~135 mil linhas de Go de produção.
  - `internal/pose`: 78.666 linhas, 202 arquivos.
  - `internal/cli`: 48.042 linhas, 120 arquivos.
  - Juntos, são 94% do módulo.
  - `internal/mcpserver`: 5.309 linhas. Os demais pacotes têm menos de mil
    linhas cada.
- **Um tipo-deus.** `Store` tem 664 métodos e é o ponto de entrada de quase
  todas as capacidades: specs, revisão, delegação, entregas, releases,
  índices, federação e obrigações.
- **Revisão domina o motor.** 36 arquivos `review_*` somam 22.737 linhas,
  quase um terço de `internal/pose`. Os maiores arquivos de produção:
  - `review_bundle.go`: 5.056 linhas; coleta, digests, selagem, atestação e
    verificação.
  - `mcpserver/server.go`: 3.829; transporte, autenticação e despacho.
  - `governance_read_view.go`: 3.035.
  - `review_closeout.go` (pose): 3.018; `cli/review_closeout.go`: 2.619.
  - `review_dispatch.go`: 2.455.
- **Lógica de domínio na CLI.** A coleta de change sets, o grafo de
  entregas (`buildCurrentDeliveryGraphIn`) e a geração do índice ficam em
  `internal/cli/artifact_integrity.go` e `index.go`. O MCP não importa a
  CLI: alcança essas operações por um registro de comandos em processo
  (`RegisterInProcessCommand`), por nome e argumentos de texto. Isso deixa
  a fronteira CLI/MCP implícita e impede testar essas capacidades sem a
  CLI.
- **O custo aparece no tempo.** O perfil do `check --strict` mostra a
  verificação de fechamento refazendo leituras globais de cada ledger por
  escopo. Leitura, verificação e auditoria estão entrelaçadas no mesmo
  `Store`, e é difícil isolar uma delas para reaproveitar ou otimizar.
- **Testes.** Os testes de `internal/cli` usam 203 `t.Setenv` e estado
  global, por isso não rodam em paralelo (o diretório corrente não é o
  obstáculo: são 9 trocas). O lote contornou isso fatiando a suíte por nome
  na matriz, em 143 s.

## Proposta

### 1. Capacidades como pacotes, com um núcleo pequeno

Dividir `internal/pose` em pacotes por capacidade, cada um com tipos,
casos de uso e testes próprios, dependendo de um núcleo comum:

| Pacote | Capacidade | Hoje em |
|---|---|---|
| `core/` | identidade de artefatos, `Files`, leitura governada, digests, journal de operação | `operation_files`, `governance_read_view*`, `source_*` |
| `specs/`, `roadmaps/` | catálogo, parse, ciclo de vida, follow-ups, trace | `spec*`, `roadmap*`, `trace`, `followups` |
| `review/` | plano, bundle, brief, atestação, conclusão, fechamento | 36 arquivos `review_*` |
| `delegation/` | execução delegada, runs, provas, roteamento | `delegation*`, `delegated*`, `review_dispatch`, `review_run_*` |
| `delivery/` | change sets, artefatos, grafo de entregas, surface | `delivery*`, `artifact*` + `cli/artifact_integrity.go` |
| `index/` | geração, insumos, verificação | `index*` + `cli/index.go` |
| `release/` | release, changelog, pacotes | `release*`, `changelog*` |
| `federation/` | projetos, xref, aceitação federada, transferência | `federated*`, `spec_transfer`, `project_*` |
| `validate/` | matriz, seleção (carry), execução, resultados | `cli/validate*` |
| `settings/` | configuração do projeto e modos | `settings.go` |

A CLI e o MCP passam a ser adaptadores finos que chamam casos de uso
tipados. O registro de comandos em processo some à medida que cada
capacidade expõe sua função. `Store` vira um agregado de fachada temporário
que delega aos pacotes e encolhe a cada extração. Novos módulos Go só
quando houver consumo, versionamento ou isolamento independente; nada
indica isso hoje.

### 2. Regra de dependências

`core` não importa ninguém. Capacidades importam `core` e, quando
necessário, outras capacidades em direção única:
`specs → review → delegation`, `delivery → index`. A regra é verificada por
um teste de imports na suíte, como o motor já faz com o leitor de Git e
com os prints diretos. Efeitos externos (Git, processos, rede, relógio)
entram por interfaces pequenas em `core`, o que permite testar casos de
uso sem repositório real.

### 3. Leitura, verificação e reaproveitamento separados

A verificação de fechamento hoje lê, decide e audita no mesmo fluxo. Ao
extrair `review/`, separar:
- a seleção de insumos (quais registros cada veredito lê);
- a decisão (função pura sobre os insumos);
- a auditoria de frescor.

Isso é o que viabiliza o reaproveitamento por digest
(`pose-closeout-verdict-reused-by-input-digest`) e a leitura por escopo, e
casa com o layout `evidence/<kind>/<slug>/<bundle>/`.

### 4. Documentação navegável

- Um `README.md` por pacote de capacidade: finalidade, casos de uso
  públicos, entradas, efeitos, testes e specs de origem.
- Um `ARCHITECTURE.md` na raiz do `pose-mcp` com o mapa da tabela acima, a
  regra de dependências e os fluxos principais (fechamento, revisão
  delegada, índice).
- O README principal vira índice de capacidades.
- O que é desenho observado e o que é proposta fica em seções separadas.

## Sequência

1. **Piloto `settings/`** (pequeno, novo, sem legado): extrair para pacote
   próprio, com teste de imports e README. Mede o custo de uma extração.
2. **`delivery/` e `index/`:** tirar da CLI a coleta de change sets e o
   grafo, e eliminar os comandos em processo que o MCP usa para isso. É a
   fronteira mais errada hoje, e o `index` acabou de ser otimizado e
   está coberto por comparação byte a byte.
3. **`review/` em três partes** (seleção, decisão, auditoria), junto com
   `pose-closeout-verdict-reused-by-input-digest`.
4. As demais capacidades, uma spec por extração, sempre com o binário do
   commit-base e o candidato comparados sobre as mesmas fixtures e índices
   idênticos byte a byte.

A migração de layout da instância não depende destes passos: ela segue o
roadmap `pose-instance-layout`. Concentrar a leitura num ponto por família
só reduz o diff de quem vier depois.

## Decisões em aberto

- Se `followups` (sugerido no rascunho como piloto) entra antes ou depois
  de `settings/`. Ele toca a projeção de obrigações e tem mais legado.
- Se o teste de imports bloqueia a suíte desde o piloto ou começa como
  aviso.
- Onde ficam as interfaces de efeito: em `core/` ou num pacote `ports/`
  próprio.

## Riscos

- **Digests e selos:** mover código não pode mudar bytes selados nem a
  ordem de serialização. Cada extração compara índices e bundles
  re-selados byte a byte com o motor anterior.
- **Escopo:** extrair `review/` toca o caminho mais crítico do motor, então
  vai por último entre as três primeiras, com a suíte completa e as
  fixtures legadas.
- **Tamanho de arquivo** é sinal de dificuldade de navegação, não métrica de
  sucesso. A métrica é a direção dos imports e o tempo de um agente
  localizar a regra e rodar o primeiro teste relevante.

## Estado atual

Em 2026-12-04: proposta registrada; nenhuma extração de pacote começou. As
specs do roadmap de arquitetura estão em rascunho e não são pré-requisito
do layout da instância.

## Próximas verificações

- `pose knowledge-check --strict`.
- Medir de novo o acoplamento antes da primeira extração (spec
  `pose-capability-package-pilot-settings`).

## Próximo owner

`@pose-maintainers`. Retome pelo piloto `settings/`. Localize com
`pose knowledge-suggest modularizar arquitetura capacidades` ou por
`knowledge:pose-dist-architecture-and-capability-map`.

## Referências

- [ADR de domínio compartilhado e runtime opcional](../adr/2026-10-14-shared-domain-and-optional-worktree-runtime.md)
- [Spec de operações comuns e handoff CLI/MCP](../specs/2026-10-14-pose-common-domain-and-cli-mcp-handoff.md)
- [Spec de tempo de testes da CLI](../specs/2026-10-30-pose-cli-test-wall-time.md)
- [Spec das fatias de teste](../specs/2026-12-02-pose-cli-main-takes-working-directory.md)
- [Briefing de layout da instância](2026-12-02-handoff-pose-instance-layout-and-migration.md)
- [Workflow de refactor](../workflows/refactor.md)
