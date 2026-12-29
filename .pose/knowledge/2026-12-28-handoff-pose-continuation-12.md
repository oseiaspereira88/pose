---
type: handoff
slug: pose-continuation-12
owner: @pose-maintainers
sensitivity: public-internal
created_at: 2026-12-28
last_reviewed_at: 2026-12-28
expires_at: 2027-01-27
source_refs:
  spec: "spec:pose-store-facade-retired"
  workflow: .pose/governance/workflows/feature.md
  commands:
    - "pose specs --json"
    - "pose state --attention --json"
    - "pose estimate project --json"
    - "pose assess integrate --no-persist"
    - "pose artifact-check --spec pose-delegation-package --strict --json"
  external_sources: []
---

# Continuidade 12 da modularização

## Context

A branch dev/pose-continuation-12 partiu de origin/main em
6f39abff220e44bb59a46605ff1c266dbb38c5d5, após o PR 239.
O inventário manteve 91 specs em andamento e dez em rascunho.
Não houve fechamento, aprovação, migração de instâncias ou alteração de provas.

## Current state

- 14.06 e 14.12 em 744251055 e ba0eeff63. A delegação publica os anexos
  antes do registro e mantém o escritor exclusivo do adaptador. As funções
  de continuidade, sessão e caminhos recebem a raiz ou os dados necessários.
  A contagem AST de métodos de Store e *Store nos arquivos de produção de
  internal/pose, incluindo todas as plataformas, passou de 841 para 828.
- 14.07 em ba0eeff63. O catálogo de roadmaps recebe a visão de arquivos.
  A transição de início compara os digests antes e depois, permite retomada
  e preserva o conflito de escrita. A transferência usa o mesmo editor.
- 14.04 e 14.09 em f0614b98f. O índice separa projetos referenciados e
  disponíveis. A federação prepara a projeção sem alterar a entrada.
- 14.08 e 14.10 em e669963d2 e afc67d0de. O diário de releases coordena
  repetição, validação e publicação. A validação controla conferências de
  reutilização e promoção pelo diretório aberto dentro da trava do adaptador.
- 14.11 e 14.13 em 2a663afc2. A concatenação de duas páginas HTTP de
  rascunhos reproduziu a seleção da CLI, inclusive a ordem. Cinco testes
  de configurações passaram a executar em paralelo.
- 14.01 em db2cad143. Consumidores do registro, tipos, constantes e
  parsers importam settings diretamente. O adaptador conserva operações
  de arquivo, resolução de layout e leitura de specs. Na 14.02, em e2c6c311e, 19 leituras
  de relógio e a obtenção do commit de checkout usam interfaces de core.
- 12.01 e 12.06 em d4ec34a1d. Testes de interrupção cobrem o segundo
  objeto de uma cópia e o cancelamento de recuperação e restauração.
  A verificação de cancelamento ocorre também antes de obter a trava.
- 13.02 em ba0eeff63. A base em checkout separado forneceu 601 specs
  históricas. Das 369 amostras de implementação e 138 de aceitação,
  11 e seis origens semanais admitiram comparação. Todas as primeiras
  entregas observadas ficaram dentro dos dois percentis. A amostra curta
  e sobreposta limita a interpretação. A fixture exclui dados futuros.

### Encerramento Linux

Na base, TestToolsCall_ActionFulfil falhou 18 vezes em 30 na preparação
da fixture. Instrumentação temporária identificou PIDs novos do mesmo
usuário com ambiente ilegível em /proc. A primeira versão de repetição
passou 30 vezes e voltou a falhar sob carga. Em 9e085ad68 a varredura
desconsidera zumbis confirmados e repete a leitura completa até dez vezes
no prazo original, com até 550 ms de espera acumulada. Um processo vivo
marcado ou a persistência da incerteza continuam impedindo a limpeza.
TestToolsCall_ActionFulfil e TestRunProvenanceMCPReadsCurrentMachineProof
passaram dez vezes cada. Isso não exclui recorrência.

### Attention

Harne8 em 1a523ef55d76f7aabae4348d81df1539d31a2480. Em ffc36d65b,
o produtor compartilha uma leitura bem-sucedida do commit de checkout
e confere HEAD ao final. Cada escopo continua avaliando suas mudanças.
O trace separado registrou 788 chamadas Git na base e 738 na candidata,
incluindo 62 e 13 consultas a HEAD^{commit}. A projeção normalizada
manteve 881 obrigações. A contagem anterior de 787 veio de outra sessão.

Primeira série com binários pré-compilados, antes das alterações finais
de settings e relógio. TestAttentionHarne8 comparou seis execuções por
binário e recusou a mediana quente. A série fria aproximada alternou
ABBAAB com POSIX_FADV_DONTNEED consultivo no clone de medição.

| Mediana | Base | Candidata |
| --- | ---: | ---: |
| Quente | 4,120 s | 4,341 s |
| Fria aproximada | 5,322 s | 4,603 s |

Uma segunda série com o binário final de e2c6c311e mediu 4,113 s na
base e 4,133 s na candidata, em medianas quentes. A projeção normalizada
permaneceu idêntica e o trace repetiu 738 chamadas. A redução de processos
não demonstrou ganho de latência quente. O teste de três segundos falhou.

### Integridade histórica

artifact-check estrito recusou cs-60bce30354f6 de
pose-clean-activation-evidence. O índice registra 61070054f585… para
show/3. A reprodução dos 11 commits em ordem, com os argumentos de
patchShowArgs, deu 71b14312740f… em Git 2.47.3 e 2.56.1. Nenhum nível
de core.loosecompression de 0 a 9 no Git 2.56.1 reproduziu o registro.
A variação entre níveis ficou restrita a 83279b6cd e 77715ed33, com
patches binários de demo.gif. Isso não localiza o primeiro byte divergente
da execução histórica. Para isso faltam os bytes originais ou um ambiente
que reproduza o registro. Nenhum digest foi substituído.

### Verificações e limites

Build Linux com Go 1.27.5, go vet ./... no módulo pose-mcp e lint estrito
das 16 specs passaram. A contagem de trailers distintos foi confirmada
com git log. O comando pose index --verify --json recusou a geração
gen-cf8c1297058887e2 por mudança dos insumos. A geração ficou intacta.

Os pacotes core, delegation, federation, index, release, settings, specs
e validate passaram com detector de corrida. A seleção de settings da
CLI passou três vezes com race antes da migração dos últimos consumidores.
As seleções de CLI, domínio e MCP passaram após a migração. A comparação
de 48 pares em seis fixtures incluiu stdout, stderr, código e bytes e modo
do arquivo. Os checks estritos em fixtures incompletas retornaram erro.
A avaliação de integração repetiu 69 contratos ativos de 72, com avisos
para /admin/refresh, /healthz e /mcp.

Cinco testes de delegação falharam também na base por propriedade de
/home ou /tmp. A seleção ampla da CLI recusou a fixture de execução
destacada pelo mesmo motivo. A seleção ampla de domínio atingiu o limite
de dez minutos. TestEditingAClosedRoadmapStalesItsMilestone estava ativo
e passou na seleção isolada. Não houve alteração de permissões, execução
integral da matriz ou qualificação de plataformas externas.

### Segunda passagem pela 14.07

Após b240dd1d9, Catalogue atende leituras pontuais, listagens e visitas
auditadas. Progress consulta marcos e precedências. StartPlan e StartJournal
decidem prontidão, escrita, recuperação e cancelamento. O adaptador fornece
a visão confinada, as travas, a política e a publicação condicional.
A contagem AST de métodos de Store caiu de 828 para 811.

Em três fixtures Git (rascunho, em andamento e slug duplicado), os dois
binários coincidiram em stdout, stderr e código de saída nas 24 comparações.
Foram usados specs com e sem filtro de rascunho, start com preview, status
e slug ausente, followups, lint-spec estrito e roadmap-check program em JSON.
Passaram go vet ./..., a compilação de testes de todos os pacotes, core e
specs com -race, a paridade de visão governada CLI/MCP e o lint estrito
da spec. A avaliação de integração manteve 69 de 72 contratos ativos.
Os recortes de início, catálogo e visão de revisão em pose e de início,
roadmap e MCP em cli passaram. O filtro amplo Start também selecionou
três falhas de delegação na CLI. Repetir com TMPDIR privado em /workspace
expôs a mesma recusa de confiança na raiz /, de proprietário nobody.
A amostra não qualifica o conjunto completo de bundles do pose-dist.
A spec permanece aberta para essa comparação e revisão independente.

### Segunda passagem pela 14.10

A seleção e a contagem de etapas usam um único plano. O pacote validate
executa os checks, serializa o acesso dos dois canais de saída ao limite
e à captura, decide reutilização e retenção, contabiliza cancelamentos,
calcula limites de paralelismo e produz os relatórios JSON, JUnit e SARIF.
A CLI ainda compõe a execução, inspeciona o repositório e fornece os
adaptadores de isolamento, publicação e evidência.

Passaram os 172 testes de topo em validate*test.go e check_workers*test.go
da CLI, core e validate com -race, go vet ./..., compilação dos testes
de todos os pacotes e lint estrito. Em fixture com dois jobs e dois checks,
os relatórios coincidiram com o binário da segunda passagem pela 14.07
nos casos pass, fail, error e skipped, com saídas 0, 1, 1 e 0. Conferiu-se
o hash de cada executável antes de retirar a identidade do motor, o horário
e as durações da comparação. Não houve qualificação de cgroup delegado.

### Segunda passagem pela 14.12

A extração de EvidenceLedger reduziu os métodos de Store de 811 para 764.
A visão usa somente a raiz, arquivos, limites e cache da operação para
evidências por escopo, movimentações, leitura de bundles e atestações e
migração. A contagem inclui receptores por valor e ponteiro de todas as
plataformas em internal/pose, sem arquivos de teste.

Passaram 60 testes de evidências, movimentações, limites e migração em
fixtures, go vet ./..., a compilação de todos os testes e o lint estrito.
O filtro amplo Keyed também inclui um teste de histórico de delegação
que falha pela propriedade de /tmp. A prévia migrate evidence --dry-run
--json no pose-dist coincidiu nos 281 bytes e no código 0 antes e depois,
sem movimentação e com uma atestação sem destino. Nenhuma migração foi
aplicada ao projeto. Inventário de 91 em andamento e 10 rascunhos.
A avaliação de integração manteve três alertas em 72 contratos.

### Segunda passagem pela 14.04

Collector lê as resoluções e aceitações para a geração. Reader verifica
descritor e arquivos. Publisher grava a geração, confere o material antes
do commit e remove gerações antigas com a política de retenção vigente.
O adaptador conserva travas, verificação de propriedade e gravação atômica.
A contagem AST de métodos de Store passou de 764 para 763.

Passaram 61 testes selecionados de índices, os recortes de CLI e domínio,
a guarda de JSON estrito, core e index com -race, go vet ./..., compilação
dos testes, lint estrito e diff --check. Em fixture Git, pose index --json
produziu os mesmos sete arquivos e descritor (4.627 bytes), stdout, stderr
e código zero. Em duas cópias de Harne8 1a523ef55 as duas versões recusaram
a geração pelo diretório ausente de surface:harne8-abm-insights. A igualdade
dos arquivos anteriores não comprova R3. Em duas cópias isoladas de
pose-dist d101850c1, as versões anterior e posterior à extração deram
código 1 e stdout e stderr idênticos. Ambas recusaram o digest show/3 de
pose-clean-activation-evidence e não produziram arquivos de índice. Essa
equivalência de falha não qualifica a geração. Provas seladas intactas.

### Segunda passagem pela 14.06

TaskProcess recebe comandos já validados e os efeitos da plataforma.
A execução verifica a terminação após a saída do líder. O histórico
preserva perdas de leitura e a ordem por horário e identificador.
A continuação só libera uma reserva sua quando não publicou registro.
O modo --record passou três vezes com agente de fixture, leitura do
registro e conferência do prompt. Core e delegation passaram duas vezes
com -race. Cinco testes de estado privado foram recusados pela propriedade
de /tmp. Dois testes MCP com execução destacada tiveram a partida recusada.
A integração de execução pelo MCP e a supervisão permanecem abertas.

Uma bateria sob carga teve 19 sucessos em 20 nos dois testes MCP de
encerramento. Após separar os diagnósticos e usar o prazo original de
cinco segundos como limite das tentativas, duas de 20 falharam na
varredura do checkout. Havia mais de 800 zumbis no ambiente. Verificar
primeiro o estado do processo evita abrir o ambiente de zumbis confirmados.
Uma incerteza de estado não autoriza ignorar o processo. A última série
passou 20 de 20, dez de TestToolsCall_ActionFulfil e dez de
TestRunProvenanceMCPReadsCurrentMachineProof. Passaram também os testes
Linux de recusa, prazo, contenção e inventário. Não há garantia de que
a intermitência esteja eliminada.

### Segunda passagem pela 14.08

InspectInventory e Inventory.Commit conferem a localização de cada
fragmento, arquivam sem substituir, revalidam as entradas e publicam o
recibo depois de conferir o snapshot. Check.Gaps seleciona a política
histórica ou atual e cruza a fila com o diário. TestCutResume interrompe
depois da movimentação, recusa um snapshot incompleto, retoma sem
duplicar publicações e detecta adulteração do arquivo. TestCheckReleaseInputs
cobre as duas políticas. Core e release passaram com -race.
A seleção das entradas, a leitura protegida e a ligação com Git ainda
passam pelos adaptadores. Nenhuma versão real foi publicada.
Build, go vet, seleções Release de pose e MCP e 56 testes CLI passaram.
O filtro amplo também selecionou TestDetachedFixtureCleanupReleasesAndJoinsEveryStart,
recusado pela propriedade de /tmp. Apenas ele ficou fora da repetição CLI.

### Segunda passagem pela 14.09

GovernanceSource verifica confinamento, limite de leitura e equivalência
com cada blob. LockRoots e LockSpecs ordenam os alvos, eliminam duplicados
e liberam em ordem inversa após erro. Os testes de falha na terceira
aquisição e divergência no segundo arquivo passaram sob -race com a guarda
de seletores ampliada e os testes de core. A guarda sintática cobre os
adaptadores enumerados e funções locais entre arquivos. Há limites por
seletor nas travas compartilhadas e na abertura somente de leitura. A
resolução de métodos por tipo, a
recuperação de transferências e a projeção de dependências seguem abertas.
Passaram 89 testes selecionados de pose, CLI e MCP, além de build e vet dos pacotes afetados.

### Segunda passagem pela 14.11

A matriz TestMCPBoundReadParity passou de nove para 20 cenários. Duas
execuções passaram nos 40 subtestes. Também passaram duas vezes a leitura
paginada, a comparação de governança e a leitura do catálogo. A lista de
extensões e seus arquivos agora têm ordem estável. A comparação projeta
os campos compartilhados da CLI e do MCP, preserva as contagens e confere
saída, código e veredito de skills-check e lint-spec. Outras capacidades
e os casos de erro ainda precisam de cobertura.

### Segunda passagem pela 14.13

O diagnóstico e a reverificação de doctor usam o diretório, idioma e
identidade da chamada. Passaram a rodar em paralelo 27 testes de remediação
e commit-graph. A primeira tentativa concorreu no limite global de histórico,
confirmado por -race. A série foi descartada. O limite passou a ser um
parâmetro por chamada com o padrão de produção constante em 500 commits.

Depois da correção, três rodadas embaralhadas de 82 testes passaram, cada
uma com código zero. Na série ABBAAB dos 27 testes alterados com quatro
vagas e binários compilados, as medianas foram 7,947 s e 2,817 s. As
últimas duas amostras coincidiram com a repetição dos 82 testes. As
primeiras quatro isoladas deram 7,947 e 7,088 s na base e 2,817 e 2,728 s
na candidata. A medição não cobre a suíte inteira de CLI.
Duas rodadas com -race, ordem aleatória e quatro vagas passaram em 40,243 s no total.

### Segunda passagem pela 14.01

Os consumidores usam Reader e Disk diretamente. pose/settings.go ficou
com a montagem dos adaptadores, resolução do caminho e leitura confinada.
TestSettingsAdapterSurface verifica funções que não devem voltar. Os quatro
requisitos têm rastreabilidade satisfeita. A passagem tocou 28 arquivos
de módulo. Passaram 49 testes em settings, pose e CLI, o teste MCP de
entrega de atividade e core e settings com -race. Em seis estados do arquivo
e oito comandos por estado os dois binários coincidiram em stdout, stderr,
código, bytes e permissões. A fixture mínima recusa check --strict nas duas
versões. A revisão e o fechamento continuam pendentes.

O primeiro plano de fechamento observou a troca de revisão durante a leitura.
A repetição de close --plan numa cópia limpa de 387f0758b observou 74.028
entradas e 44.070.995 bytes. A verificação recusou a geração
gen-cf8c1297058887e2 por divergências de federated-material, module-discovery,
release-status, roadmaps, specs e validation-matrix. Nenhum fechamento,
selo ou atestação foi aplicado.

### Segunda passagem pela 14.02

O inventário de tipos do alvo Linux identificou 215 chamadas em *exec.Cmd
de Start, Wait, Run, Output ou CombinedOutput. Elas usam Processes, mantendo
a criação, o contexto, o ambiente e os argumentos originais. A migração
de Now incluiu valores de método usados por callbacks. A guarda de relógio
percorre também os arquivos de outras plataformas. AuditBudget aplica
limites de quantidade, metadados e entrada à auditoria serial de todas as
raízes. O orçamento da captura continua separado. Os testes de core
passaram sob -race, inclusive a recusa sem consumo parcial de saldo.
O inventário não estabelece paridade integral de bundles nem qualificação
de ambientes nativos.

Nova varredura por tipo no Linux encontrou zero chamadas diretas das
cinco operações em *exec.Cmd fora de core. Passaram 61 testes de leitura
de governança, incluindo o limite de 150 mil registros. Passaram build
Linux, compilação de todos os testes, go vet e builds cruzados amd64 de
Windows e macOS. Os 48 pares de settings e check coincidiram. A integração
manteve 69 de 72 contratos ativos e os três avisos de consumidor ausente.
O inventário permaneceu em 91 specs em andamento e 10 rascunhos.
A seleção final de CLI, pose, MCP e core passou em 128 testes.

### Segunda passagem pelo Attention

Em Harne8 1a523ef55, a base c690bfc66 e a candidata compararam o mesmo
checkout. Diffs de pares imutáveis ficam na projeção, com limite de 64
pares e 8 MiB. Não se reutilizam falhas. Cada escopo classifica os caminhos
e o produtor ainda confere HEAD ao final. O trace em arquivo separado
passou de 738 para 686 processos Git. Merge-base e diff passaram de 62
para 36 cada. A primeira tentativa com trace no stderr foi interrompida
e excluída porque esse canal também é lido pelos comandos.

Os 32 testes selecionados passaram duas vezes, e três testes focados
passaram cinco vezes. Passou go vet. As 12 projeções quentes de
TestAttentionHarne8 coincidiram nas 881 obrigações fora dos campos de
tempo. As medianas foram 4,554 s e 4,224 s. A candidata falhou no limite
de três segundos. R2 voltou a ficar pendente para este ambiente.
A série fria aproximada em ABBAAB com POSIX_FADV_DONTNEED consultivo
manteve 881 obrigações e medianas de 4,926 s e 4,513 s.

### Nova passagem pela 11.07

Os testes reproduziram escrita no arquivo deslocado por rename mesmo
com um único vínculo. Supervisor e validação agora conferem a identidade
do nome e as permissões antes de prosseguir. O teste de falha de gravação
verificou o checkpoint antes e depois da publicação. Um subprocesso saiu
com código 73 logo após publicar e antes de liberar a trava. Em três
execuções, o processo seguinte recuperou o registro, repetiu a limpeza e
confirmou o mesmo digest terminal. Passaram duas rodadas de 35 testes.
Outros produtores, testes nativos de Windows e recuperação de registros
reais permanecem fora do ensaio.
Rotação, resíduos e interrupção também passaram com detector de corridas.

### Nova passagem pela 11.08

A conclusão de revisão verifica a reserva e o registro com publishProof.
Uma falha de durabilidade não vira replay. O inventário reconhece pelo
contrato relatórios JSON de validação com até 1 MiB e limite de 16 MiB
por passagem para os candidatos. O digest do relatório é conferido na
releitura. Permanecem prioritários o resultado declarado e as relocações.
Em storage status na árvore local, dos 260 resultados, um era o declarado,
37 eram relatórios reconhecidos (4.522.338 bytes) e 222 permaneceram sem
classificação ou auxiliares. Os dois findings e todos os resultados ficaram
protegidos. A classificação não promove arquivos legados a prova.

Passaram 50 testes de armazenamento e conclusões. O teste real opt-in
contou 913 escopos, 3.841 arestas, 129 referências históricas de resultados
e 22 associadas a releases. Relatou duas lacunas de follow-up, duas de
identidade, 66 ciclos, 11 indisponibilidades remotas e três produtores
desconhecidos. O censo não certifica a remoção de nenhum objeto.
Também passaram 29 testes de CLI.

### Nova passagem pela 12.01

ReadInventory permite recuperar um inventário canônico com o projeto
e o digest autorizados, sem conservar a estrutura em memória ou o
checkout original. O manifesto passa por limite, esquema, integridade
e autorização. A restauração continua verificando cada objeto. Em duas
rodadas de dez testes, a ausência de um objeto negou a restauração pela
origem e a cópia independente continuou restaurável. Permanecem os
limites de formatos públicos reconhecidos e do contrato de packs.

### Nova passagem pela 12.06

Quarentena e restauração de checkpoints compartilham diagnóstico limitado
por item com o arquivo. Recibos só permitem repetição após reconstrução
da prévia. Os 14 testes de limpeza e resíduos passaram. Duas rodadas dos
testes de resíduos incluíram a recusa após mudança de revisão. Faltam os
demais provedores e sua qualificação sob interrupção.

### Nova passagem pela 12.08

A segunda inspeção automática sob trava usa o prazo da rodada, número de
entradas e bytes do item. Duas rodadas focadas confirmaram remoção do
item estável e devolução diante de crescimento ou prazo esgotado.
A leitura de delegações ficou restrita a candidatos de revisão.
E/S bloqueante, remoção já iniciada e outros caches continuam pendentes.

### Nova passagem pela 13.01

A reconstrução de um roadmap aceita a base local de um milestone selado
sem filhos. Sete testes em duas rodadas cobriram a atribuição e a recusa
de cadeias quebradas, orçamento excedido e nomes federados ambíguos.
A cobertura continua parcial quando falta prova de composição.

### Nova passagem pela 13.02

Em 601 specs históricas, a implementação teve 11 origens comparáveis,
uma sem observação e nenhuma sem previsão. Para aceite foram seis,
uma e cinco, respectivamente. As 369 e 138 amostras mantiveram os
resultados anteriores. Duas rodadas de testes de estimativa e calibração
passaram. As origens sobrepostas ainda não qualificam os percentis.

### Nova passagem pela 13.04

A CLI e pose_next_claim retornam review_claim na aplicação da reserva.
O valor pode ser passado a pose delegate review via --queue-claim. É um
identificador local de correlação. A admissão normal continua obrigatória.
A publicação sob trava vincula a tentativa antes de gravar o ledger. Uma
interrupção entre esses passos mantém o membro reservado até a expiração.
O despacho sem a opção permanece independente da fila.

Duas rodadas cobriram a disputa entre tentativas, expiração, escopo,
recusa entre projetos, grupos e prévia MCP. Faltam disputa entre processos,
execução externa supervisionada e coordenação entre checkouts.

### Verificação acumulada

A contagem por AST ficou em 763 métodos de Store diante dos 841 da main.
Há 91 specs em andamento e dez rascunhos. A avaliação de integração
encontrou 69 contratos ativos em 72 e manteve os avisos de /healthz,
/admin/refresh e /mcp. A bateria com -race passou em core, delegation,
federation, index, release, settings, specs e validate.
Passaram o lint estrito das 21 specs referenciadas nos commits, go vet,
o build Linux e a compilação de todos os testes com go test ./... -run
'^$'. Essa última verificação não executou a suíte completa.

## Next checks

1. Repetir a série de Attention em ambiente estável. Conferir custos de
   merge-base, diff e leituras de HEAD sem eliminar auditorias. Confirmar
   o encerramento de processos sob carga e em cadeia de diretórios confiável.
2. Concluir persistência e execução de delegações, qualificação
   de índices nos dois repositórios, preparação de releases e integração das
   validações com os adaptadores. Continuar retirando grupos de Store e testar outras rotas.
3. Retomar rotação dos demais logs, classificação e promoção legada,
   formatos portáteis adicionais, provedores de limpeza, caches, reconstrução
   histórica e a disputa entre processos por membro de uma reserva.
   Não presumir autorização para expurgo.
4. Reproduzir a renderização histórica antes de qualificar o índice e
   revalidar as seis entradas vencidas na prévia da 14.01. Obter revisão
   independente antes de qualquer fechamento.

## Risks

Continuam pendentes cgroup v2 delegado, Windows e macOS nativos,
decisões de armazenamento e arquivamento, migrações externas autorizadas,
operadores e revisões independentes. O teto de três segundos continua aberto.

## Next owner

@pose-maintainers

## References

- knowledge:pose-continuation-11
- knowledge:pose-continuation-10
- knowledge:pose-continuation-09
