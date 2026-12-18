# Visão e posicionamento do POSE

**18 de dezembro de 2026** · Análise de produto para mantenedores e colaboradores · [Guia de adoção em inglês](docs-site/docs/product-vision.md)

**O POSE é um framework open source de governança de engenharia de software.**
Sua especialidade é a entrega de software com agentes de IA. Pessoas, agentes
e CI usam as regras do projeto, versionadas no Git, para decidir quando uma
mudança pode começar, como verificá-la e quem ainda precisa se manifestar.

**Da intenção à evidência.** Quem assume uma mudança deve conseguir entender
o que foi pedido, reproduzir as verificações aplicáveis e descobrir o que
continua pendente, mesmo que a sessão de quem implementou já tenha terminado.

## A pergunta que explica o produto

O teste da exportação CSV passou. Podemos entregar o arquivo para a auditoria?

No [tutorial](docs-site/docs/quickstart.md), `TestCustomerExportWritesCSV`
confere que dois valores viram a linha `a,b`. A função recebe a lista pronta.
O exemplo não implementa a seleção dos clientes. Para decidir se o arquivo
atende à auditoria, precisamos saber se ele deve incluir clientes inativos e
onde o código aplica essa decisão.

| Pergunta | Onde buscar a resposta | O que ainda exige julgamento |
|---|---|---|
| O que prometemos entregar? | O requisito `R1` da spec descreve a exportação. | A equipe precisa esclarecer quais clientes entram no arquivo. |
| Quem pode decidir? | A solicitação vinculada a `R1` registra as opções. No exercício, o mantenedor assina a decisão de incluir os inativos. | O projeto determina quem tem autoridade para responder. |
| O que o código demonstrou? | O resultado do teste e seu vínculo explícito com `R1` explicam o que foi verificado. | Para provar a seleção de clientes, seria preciso verificar também quem monta a lista. |
| A mudança pode ser aceita? | O plano de fechamento aponta exigências da política e a revisão que ainda falta. | Quem revisa avalia se o escopo e as evidências bastam. |

O POSE consegue recusar o fechamento por uma decisão pendente ou por um
requisito sem vínculo com evidência. Um revisor ainda pode pedir o teste que
faltou. Essa separação entre decisão, execução, prova e aceite é o motivo
para usar a categoria **governança de engenharia**.

## Como o SDD se encaixa

A [formulação de setembro](.pose/project/specs/2026-09-06-pose-canonical-positioning.md)
destacava o Spec-Driven Development (SDD). Ela resolveu um problema de adoção
que continua relevante. Depois de importar e revisar uma spec, o projeto
precisa de uma única autoridade para seus requisitos, dependências, prontidão
e fechamento. Os importadores de [Spec Kit](docs-site/docs/migrate/spec-kit.md)
e [OpenSpec](docs-site/docs/migrate/openspec.md) servem à migração.

O SDD continua sendo o método para transformar intenção em requisitos
verificáveis. A equipe também precisa tomar decisões quando a implementação
já existe, o agente mudou, o revisor encontrou um risco ou a mesma falha
voltou. Quem chega com uma entrega bloqueada pode começar pelas pendências
do projeto. Quem mantém a CI pode começar pela cobertura das verificações.
Uma correção pequena pode seguir o fluxo previsto no [contrato do projeto](AGENTS.md)
sem abrir uma spec nova.

A [revisão de dezembro](https://github.com/oseiaspereira88/pose/commit/e049d2984cc57ad6fa342b13b9ed8b45cf4e5c83)
registrou essa responsabilidade mais ampla na [descrição pública do produto](.pose/delivery/public/claims.json).
A categoria descreve o alcance do motor. Em cada projeto, a política adotada
continua determinando quais controles se aplicam a uma entrega.

## O que diferencia o POSE na prática

O ciclo de referência é **descobrir → especificar → iniciar → executar →
comprovar → revisar → concluir → aprender**. O fluxo aplicável depende da
tarefa, da versão do motor e da política efetiva de cada projeto.

- **O contrato acompanha o código.** Uma pessoa pode consultar a CLI, um
  agente pode usar o MCP e a CI pode repetir as verificações da matriz.
  A identidade, a autorização e o escopo de cada operação continuam relevantes.
  Veja a [arquitetura](docs-site/docs/architecture.md).
- **A pendência aponta para sua origem.** Uma dependência pertence à spec,
  uma decisão à solicitação e um parecer à revisão. A [visão de obrigações](docs-site/docs/obligations.md)
  reúne esses sinais. Resolva a causa na fonte. Se uma fonte faltar, uma lista
  vazia pode ser inconclusiva.
- **A revisão tem um objeto identificável.** Quando a política exige revisão
  selada, o pacote fixa o conteúdo e os critérios avaliados. A atestação
  registra o julgamento separadamente. O projeto determina o grau de
  independência exigido do revisor. Veja [revisão e confiança](docs-site/docs/review-and-trust.md).
- **A entrega pode ser verificada em mais de um nível.** Atribuir um arquivo
  a uma spec responde o que mudou. Para uma capacidade declarada, verificar o
  caminho a partir do ponto de entrada ajuda a detectar código que existe mas
  nunca é chamado. O alcance dessa verificação depende dos alvos e das provas
  declarados. Veja os [níveis de evidência](docs-site/docs/concepts.md#evidence-has-two-levels).
- **O trabalho continua depois do aceite.** Uma pendência pode seguir aberta
  com responsável e prazo de triagem. Uma recorrência pode justificar uma
  regra ou um teste. Conhecimento com validade explícita reduz o risco de
  transmitir orientação obsoleta ao próximo agente. Veja a
  [memória operacional](docs-site/docs/concepts.md#operational-memory).

## Para quem vale a pena

| Situação | Primeiro uso recomendado | Sinal de valor |
|---|---|---|
| Mantenedor de projeto open source recebe uma contribuição gerada por IA | Escolha uma mudança e peça a outra pessoa que reconstrua a decisão pelo repositório. | O revisor encontra o requisito, a prova e o responsável sem pedir a conversa original. |
| Equipe alterna agentes, modelos ou turnos | Comece a próxima sessão pela política ativa e pelas pendências. | O novo responsável identifica o que pode executar e o que aguarda autorização. |
| Responsável pela CI mantém vários módulos | Compare a matriz com os comandos reais e examine a primeira falha de cobertura. | A equipe consegue explicar qual módulo foi verificado e qual ficou de fora. |
| Revisores recebem várias entregas simultâneas | Compare revisão individual e em lote em uma cópia de desenvolvimento. | Cada spec conserva um resultado próprio, inclusive quando outra do lote é recusada. |
| Equipes compartilham dependências entre repositórios | Identifique o projeto que governa cada tarefa e a revisão consultada. | O consumidor encontra a decisão na origem e reconhece quando a origem está indisponível. |

Há custo de adoção. Alguém precisa manter os comandos da matriz, decidir quem
pode aprovar e cuidar de pendências. Para uma experiência descartável ou para
quem só precisa redigir uma proposta, esse custo pode superar o benefício.
Comece com uma mudança real e compare o esforço de revisão e retomada antes de
expandir a política.

## Onde termina a responsabilidade do produto

| Ferramenta ou papel | O que permanece com ele | O que o POSE acrescenta |
|---|---|---|
| Editor, modelo e agente | Produzir código, explorar alternativas e executar tarefas autorizadas. | Contexto comum e condições de início, validação e aceite que sobrevivem à troca de ferramenta. |
| Planejamento e gestão de issues | Priorizar demandas, distribuir pessoas e estimar capacidade. | Identificar dependências, prontidão e obrigações de engenharia. |
| CI e ferramentas de teste | Executar os comandos e produzir resultados no ambiente escolhido. | Associar resultados à mudança, ao módulo e aos critérios aplicáveis. |
| Mantenedores e revisores | Escolher escopo, aceitar riscos e avaliar a suficiência das provas. | Exigir e registrar decisões conforme a política. Uma assinatura vincula uma identidade à resposta. |
| Harne8 | Oferecer orquestração de tarefas, execução gerenciada e contexto de código compartilhado. | Fornecer o motor de governança usado pela plataforma e disponível de forma independente. |

O POSE roda localmente sob licença Apache-2.0 e dispensa conta no Harne8.
O uso [entre projetos](docs-site/docs/multiple-projects.md) também preserva
a autoridade de cada repositório. Descobrir um projeto não concede permissão
de escrita. Comandos de validação e integrações podem depender da rede e das
ferramentas escolhidas pela equipe.

## Como apresentar o POSE a públicos diferentes

- **Para quem desenvolve**, mostre como retomar uma tarefa que outro agente
  iniciou. Rode `pose state --attention`, confira a cobertura e abra o pedido
  de decisão original com `pose action show <id>`. Explique o que a pessoa
  pode continuar fazendo enquanto aguarda a resposta.
- **Para quem revisa**, mostre o teste do CSV e peça que a pessoa identifique
  qual parte do comportamento ainda precisa de prova. Mostre onde registrar
  o parecer e como o autor saberá o que corrigir.
- **Para quem mantém a plataforma de engenharia**, escolha um módulo e compare
  o que a política pede, o que a matriz executa e o que a CI registrou. Depois
  mostre como repetir a verificação localmente e localizar lacunas de cobertura.

Use a [operação da instância](docs-site/docs/operate.md) para preparar a
demonstração. Confira a versão e as permissões antes de apresentar uma ação
como disponível para aquele público.

## Oportunidades de adoção a testar

As oportunidades abaixo são hipóteses de produto. Para avaliá-las, compare
mudanças de escopo semelhante e registre também o custo dos novos controles.

1. **Projetos que recebem contribuições de agentes.** Teste se um mantenedor
   consegue revisar uma contribuição sem buscar contexto no chat. Registre o
   tempo até localizar a decisão e quantas perguntas precisou devolver ao autor.
2. **Equipes que já usam SDD.** Importe uma spec em uma cópia e confira IDs,
   dependências e aceite. Verifique se a equipe consegue encerrar a mudança
   sem manter duas versões concorrentes do estado.
3. **Equipes com fila de revisão.** Compare o tempo entre implementação e
   parecer, o retrabalho após recusas e os itens que envelhecem na fila.
   Na branch de desenvolvimento, `full` conduz a revisão individual ao concluir
   a implementação. `deferred` mantém trabalho em aberto e permite revisar
   separadamente ou em lote. Consulte os [modos de entrega](docs-site/docs/review-and-trust.md#delivery-modes).

Uma adoção saudável permite explicar uma recusa e resolvê-la. Acompanhe também
quantas recusas foram causadas por configuração desatualizada. Separe uso da
ferramenta, adoção do processo e desempenho em produção. As
[métricas de entrega](docs-site/docs/analytics.md) dependem de eventos reais
de implantação e incidentes.

## Critérios para evoluir sem perder o foco

Ao avaliar uma proposta, peça um exemplo verificável de como ela melhora uma
decisão de engenharia. Use estas perguntas na discussão do roadmap.

- **A pessoa que recebe uma recusa sabe como agir?** Mostre o motivo, a origem
  e uma próxima ação segura. Se o controle só acrescenta um formulário, reveja
  o desenho.
- **Outra pessoa consegue verificar o resultado?** Preserve o vínculo com a
  revisão avaliada, inclusive em tentativas recusadas. Mantenha sessões,
  credenciais e logs privados fora dos artefatos compartilhados.
- **O projeto continua utilizável com outra ferramenta?** Preserve o caminho
  local, a escolha de agente e a autoridade do repositório. Valide também o
  fluxo de quem não usa a plataforma Harne8.
- **O custo continua aceitável depois de anos?** Meça tempo de consulta,
  crescimento do Git, espaço local e capacidade de reconstruir o histórico.
  O [roadmap de sustentabilidade](.pose/project/roadmaps/pose-storage-sustainability.md)
  separa descoberta, arquivamento, compactação e descarte. Uma simulação de
  retenção não autoriza apagar provas.
- **A documentação deixa claro o que já está disponível?** Distinga a
  [versão publicada e a branch de desenvolvimento](docs-site/docs/command-compatibility.md),
  a política efetiva da instância e as propostas ainda em estudo.

Para apresentar o POSE, comece pela decisão que o público precisa tomar.
Demonstre um bloqueio real, a evidência que permite avançar e o que continua
sob responsabilidade de uma pessoa. Esse é o teste prático da proposta
de valor do produto.
