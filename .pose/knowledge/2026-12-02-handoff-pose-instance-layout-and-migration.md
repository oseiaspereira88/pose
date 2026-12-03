---
type: handoff
slug: pose-instance-layout-and-migration
owner: @pose-maintainers
sensitivity: public-internal
created_at: 2026-12-02
last_reviewed_at: 2026-12-02
expires_at: 2027-01-01
source_refs:
  spec: "spec:pose-v7-legacy-cleanup-plan"
  workflow: .pose/workflows/refactor.md
  commands:
    - "pose knowledge-check --strict"
    - "pose knowledge-housekeeping list-expired"
    - "pose knowledge-suggest reorganizar diretórios migração instância"
    - "pose migrate v7 --dry-run --json"
  external_sources: []
---

# Layout e migração da instância .pose/

## Contexto

**Briefing incompleto.** Reformular o layout persistido de `.pose/` para
agrupar artefatos por propósito, começando pelas hipóteses `project/` e
`execution/`. O usuário admite uma versão com quebra de retrocompatibilidade
e quer avaliar um comando de migração que o `pose update` possa acionar
automaticamente. Ainda é preciso decidir a taxonomia, o contrato de versão
e as condições para aplicar a migração.

Esta frente trata do layout das **instâncias POSE**. Coordene com o
[briefing de modularização do motor](2026-12-02-handoff-pose-dist-architecture-and-capability-map.md)
para compartilhar um inventário de capacidades e leitores/escritores.
Avalie os caminhos persistidos pelo ciclo de vida dos artefatos e a
estrutura Go pelas dependências dos casos de uso.

## Estado atual

Última revisão em 2026-12-02, com levantamento estático no checkout
`da0c5db6` do `pose-dist` e na instância do Harne8. Havia 36 diretórios
imediatos no `.pose/` do produto e 34 no do Harne8. As duas árvores
apresentavam configuração, planejamento, execução, evidências e material
derivado no mesmo nível. O manual descreve apenas parte dessa árvore.

- O layout atual declara `schema-version` igual a `1` no `pose-dist`.
  Mantenha um ponto fixo de descoberta da versão para que o motor encontre
  a instância antes de conhecer seus caminhos internos.
- O `pose update` já cuida da atualização do binário e da instância,
  entrega arquivos do motor, preserva conteúdo do projeto e oferece
  `--dry-run`. O novo layout precisa de um contrato próprio de
  planejamento, publicação e recuperação dentro desse fluxo.
- O `pose migrate v7 --dry-run` do checkout inspecionado inventaria o
  legado e informa o que uma migração converteria, manteria ou recusaria.
  Essa implementação recusa `--apply`. Reaproveite o que servir do
  inventário e confira as mudanças do lote que está em execução antes
  de decidir a interface. O dry-run dessa revisão encontrou 535 specs
  planas, 3 specs em pasta e 1.752 bundles selados. Esses números cobrem
  as classes do inventário atual, com escopo menor que a futura migração
  de layout.

### Hipóteses de agrupamento

| Família | Artefatos atuais para classificar | Critério a testar |
|---|---|---|
| `project/` | `project.json`, specs, roadmaps, ADRs, configuração e catálogo de capacidades | Identidade, intenção e decisões versionadas do projeto. Confira os históricos anexos a cada família. |
| `execution/` | Starts, actions, investigations, tentativas de review e closeout plans | Estado necessário para acompanhar ou retomar o trabalho. |
| `evidence/` | Bundles, atestações, conclusões, comprovantes e ledgers de review | Prova durável de uma operação e do seu resultado. Avalie retenção, sigilo e verificação histórica antes de mover. |
| `delivery/` | Changelogs e releases | Preparação, publicação e comprovação de entregas. |
| `governance/` | Rules, workflows, templates, políticas e matriz de validação | Regras de operação, com inventário de propriedade para separar sobreposições da instância de material distribuído. |
| `knowledge/` | Handoffs, notas e decision logs temporários | Memória operacional entre sessões, com referências aos artefatos de origem e retenção própria. |
| `indexes/` | Repo-map, gerações e outras projeções reconstruíveis | Separe as entradas editáveis por arquivo. A matriz de validação, os metadados de módulo e o estado curado precisam de destinos conforme sua autoridade. |

Decida onde entram avaliações, feedback, relatórios, dados
privados e arquivos auxiliares após mapear suas funções. Uma pasta existente
pode misturar fontes editáveis, registros append-only, logs descartáveis e
projeções reconstruíveis. Mantenha a história localizável por identidade e
catálogo de cada família. Avalie a profundidade pelo número de caminhos que
um agente precisa conhecer para responder a uma pergunta comum.

### Revisão como teste de mesa

Percorra a spec em `project/`, a política em `governance/`, a tentativa
ativa em `execution/`, o bundle e a atestação em `evidence/` e o vínculo
com a release em `delivery/`. Para um ledger que atende execução e auditoria,
teste mantê-lo em um único lugar canônico, com a visão operacional derivada
apontando para ele. Use o mesmo critério para distinguir um resultado de
validação usado no fechamento de um log temporário. A fronteira entre
estado retomável e prova durável ainda é uma hipótese para revisão.

Proponha um `.pose/README.md` que ensine percursos como retomar e verificar
uma revisão. Teste se CLI e MCP conseguem resolver referências a partir da
identidade da spec ou da operação, reduzindo paths físicos em prompts e scripts.

### Posição de trabalho sobre a migração

Avalie romper a compatibilidade dos caminhos e do motor em execução, com
preservação da interpretação e da verificabilidade do histórico. A opção
preferida para explorar é um migrador explícito que o `pose update` possa
invocar quando a aplicação estiver qualificada. Ambos usariam o mesmo plano
para mover, preservar ou reconstruir artefatos e para retomar após uma
interrupção. A decisão depende do inventário pós-merge e da revisão.

## Próximos checks

1. Fixe o SHA da `main` após o merge do lote em curso no `pose-dist`.
   Reconcilie o layout observado e os ADRs e specs sobre catálogo, arquivo
   histórico, ledgers, evidências e escala de inputs. Compare o inventário
   do produto, do Harne8 e de uma instalação nova.
2. Mapeie para cada família o dono, origem, autoridade, volatilidade,
   sensibilidade, retenção, versionamento, leitores, escritores e
   dependências. Inclua CLI, MCP, scaffold, extensões, CI, Action, docs,
   scripts e caminhos materializados em Git, bundles e referências
   entre projetos. Produza um mapa explícito de caminho antigo para novo.
3. Compare três estratégias em um ADR. Um layout novo para novas
   instalações com upgrade bloqueado para instâncias antigas. Um migrador
   executado explicitamente antes de habilitar o novo binário na instância.
   Um migrador que o `pose update` invoque automaticamente para planos
   inequívocos, com modo explícito para resolver conflitos. Trate a
   compatibilidade do motor em execução e a capacidade de transportar o
   histórico como decisões distintas.
4. Para a opção com migrador, desenhe um plano de operações versionado
   com `--dry-run`, destinos, conflitos e digests de entrada. Reaproveite
   os contratos de publicação e coordenação do POSE. Teste exclusão de
   escritas concorrentes, verificação do plano antes de aplicar, recuperação
   após interrupção, idempotência e recusa de downgrade incompatível.
   Publique a nova versão de layout só após verificar o estado migrado.
   Defina como fica acessível o binário compatível se o update interromper.
5. Após as entregas pendentes do Claude Code e a integração do lote na
   `main`, o usuário pretende pedir que o Claude Code revise e contribua
   com o briefing. Use o SHA pós-merge como referência. Peça que confronte
   a taxonomia com uma revisão real, identifique lacunas no inventário e
   examine a verificação histórica e a recuperação da migração. Registre
   os achados e as divergências antes de fechar o desenho.
6. Faça dogfood em cópias descartáveis das instâncias. Use instalações
   novas, instâncias legadas com customizações e casos multiprojeto.
   Compare as projeções CLI/MCP e a verificabilidade de evidências
   antigas, simule falhas entre etapas e prove retomada. Atualize o
   scaffold e a documentação de layout e de upgrade com a mesma spec.

## Riscos

- Paths podem integrar digests, recibos, referências e artefatos selados.
  Classifique quando um move preserva bytes e identidade lógica e quando
  a verificação precisa da resolução ou da revisão histórica original.
  Preserve as evidências e o histórico append-only.
- Índices podem carregar entradas editadas pelo operador. Regenerar um
  diretório inteiro pode apagar configuração. Faça distinção por arquivo
  e valide o destino antes de ativar o novo layout.
- Teste colisões, arquivos de usuário fora da convenção, permissões,
  links, working tree com alterações, worktrees em schema diferente e
  servidor MCP residente ainda vinculado ao layout anterior. Defina
  recusa segura e recuperação antes de cogitar aplicação automática.
- Um novo caminho pode quebrar consumidores por fora do motor. Atualize
  manuais, templates e exemplos que ensinam caminhos de `.pose/` e
  trate scripts e automações como consumidores do contrato.

## Próximo owner

`@pose-maintainers`. Retome após a integração do lote e antes de fixar uma
spec de implementação. Se a integração estiver pendente na revisão do
handoff, reavalie sua vigência.

Busque por `pose knowledge-suggest reorganizar diretórios migração instância`
ou por `knowledge:pose-instance-layout-and-migration`.

## Referências

- [Estrutura e contratos no manual POSE](../../POSE.md#3-structure)
- [Implementação atual de migrate](../../pose-mcp/internal/cli/migrate_dryrun.go)
- [Spec de inventário do legado](../specs/2026-10-04-pose-v7-legacy-cleanup-plan.md)
- [Spec de dry-run do update](../specs/2026-10-09-pose-update-dry-run-reports-the-whole-update.md)
- [Spec de coordenação de escritores e publicação](../specs/2026-10-13-pose-writer-coordination-and-atomic-publication.md)
