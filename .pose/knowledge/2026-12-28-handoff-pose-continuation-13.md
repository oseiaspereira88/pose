---
type: handoff
slug: pose-continuation-13
owner: @pose-maintainers
sensitivity: public-internal
created_at: 2026-12-28
last_reviewed_at: 2026-12-29
expires_at: 2027-01-27
source_refs:
  spec: "spec:pose-store-facade-retired"
  workflow: .pose/governance/workflows/feature.md
  commands:
    - "pose specs --json"
    - "pose state --attention --json"
    - "pose estimate project --json"
    - "pose assess integrate --no-persist"
    - "pose index --verify --json"
  external_sources: []
---

# Continuidade 13 da modularização

## Context

Base do PR 240 em `3a97c048fc747f55d4a4cb5aaa5bf3d77cc053be`.
Branch `dev/pose-continuation-13`. O inventário da candidata tem 101 specs
abertas, 91 em andamento e 10 em rascunho. Não houve aprovação, fechamento,
migração externa ou alteração de provas seladas.

## Current state

### Integridade histórica e 14.01

O primeiro byte diferente de show/3 está na posição 37.258, linha 626,
no primeiro bloco codificado de `literal 106857` de
`docs-site/docs/assets/demo.gif`, introduzido no histórico analisado por
`83279b6cd`. Os onze patches em ordem histórica foram renderizados com
Git 2.56.1, no mesmo checkout limpo da base. Para reproduzir em Bash,
execute uma vez com zlib e outra com zlib-ng 2.2.5 compilada com
`./configure --zlib-compat` e selecionada para o Git via LD_LIBRARY_PATH.

```bash
set -eo pipefail
git log --reverse --format=%H --grep='^POSE-Spec: pose-clean-activation-evidence$' |
while read -r sha; do
  git show --full-index --binary --format= "$sha" --
done > "$destino"
sha256sum "$destino"
```

Defina destino para um arquivo fora do checkout em cada rodada. A saída com
zlib 1.2.13, 1.3.1 e 1.3.2 foi
`71b14312740f9ef4d3817469a0275e55f0349c2f3a768e1bb92cbbadbcdcd34f`.
Com zlib-ng compatível, o resultado foi
`61070054f585d3d530e13ae364738126e775d2ad9b83e8dab6c9fa17647cbba6`,
exatamente o digest publicado em `cs-60bce30354f6`. Fixar a implementação
de compressão na reprodução histórica. Nenhum digest alternativo foi aceito.

A geração gen-cf8c1297058887e2 divergia em federated-material,
module-discovery, release-status, roadmaps, specs e validation-matrix.
Desde o último commit de generation.json (3129161f1), houve 268 commits
até a base, com mudanças em 84 specs, cinco roadmaps e na matriz.
Dois worktrees recusaram publicar por mudança de entradas durante a coleta.
Compartilhavam referências com a branch em desenvolvimento. Em clone
independente fixado na base, com zlib-ng, `pose index --json` publicou
gen-2418b1de08a567b5 e `pose index --verify --json` confirmou current.
A coleta ainda relatou 752 achados de entrega. Os seis arquivos gerados
pertencem à base e não foram transferidos para a candidata.

A prévia `pose close spec:pose-capability-package-pilot-settings --plan --json`
mudou de unknown e ready-to-seal para current e needs-validation.
O índice novo registra unconsumed-capability e stale-evidence. A integração
abm-atomic-start-integration está vinculada a outro digest de proveniência.
Na candidata, `go test ./internal/pose ./internal/cli ./internal/mcpserver -run ABMAtomicStart -count=1`
passou nos três pacotes. Essa execução direta não gera o relatório
estruturado do validador. Ainda é preciso validar o escopo, reindexar,
repetir o plano e submeter a julgamento independente.

### Modularização

| Spec | Verificação local | O que falta |
| --- | --- | --- |
| 14.12 | 763 → 636 → 600 → 550 → 500 → 474 → 450 → 425 → 400 → 375 → 343 → 318 → 300 → 275 → 244 → 225 → 200 → 173 → 150 → 119 → 77 → 47 → 28 → 15 → 1 → 0 métodos de Store. As funções extraídas usam dependências explícitas. TestStoreMethodBudget cobre todas as plataformas pelo AST. | Quatro campos adicionais. Roots e os coordenadores de leitura e revisão não guardam Store em campos diretos. Zero mapas com valores diretos Store em internal/pose. Três ocorrências de []Store restritas ao adaptador público de guardas. Os 12 callbacks de obrigações executam sem parâmetros. A publicação de revisões usa serviços sob guarda. |
| 14.06 | Orçamento de continuação entre tarefas e revisões. TestContinuationBudgetAcrossAgents cobre a origem e a substituição. | Execução, persistência, recuperação e adaptadores ainda divididos com pose. |
| 14.07 | RewriteTransferReferences unifica prévia e recuperação. TestTransferReferenceFields cobre as referências. | Transferir as demais escritas, catálogo e efeitos da transação. |
| 14.10 | CLI usa ResolveJobs e BindMaterial. TestRunMaterialWitness e recortes de reutilização passaram. | Completar execução e persistência no pacote e conferir consumidores MCP. |
| 14.11 | TestActionOpenHTTPCLI confere mutação, efeitos e recusa sem gravação. Testes das rotas passaram duas vezes. | Ampliar a matriz de comandos e erros. O inventário de integração continua em 69/72, sem consumidor observado para /healthz, /mcp e /admin/refresh. |
| 14.04 | TestCollectorOnePass preserva a ordem de origem e recusa resultados parciais. | Qualificar gerações em snapshots federados e resolver achados de entrega. |
| 14.08 | TestReadJournalInterruptedPublication cobre lacunas, corrupção e cauda incompleta do diário. | Preparação, publicação e recuperação integral com fixtures. |
| 14.09 | TestRevisionScope exercita resolução de raízes e dependências aninhadas. | Isolar os demais efeitos e a coordenação entre projetos. |
| 14.13 | Cinco testes de settings em paralelo, quatro rodadas focadas. | Migrar os testes ainda dependentes do processo global. |
| 14.02 | TestCoreDirection e auditoria dos executores em delegation e validate, com isolamento Git. | Conciliar o teste antigo de espelhamento com os imports entre pacotes. A regra antiga permaneceu ativa. |

### Segunda passagem exclusiva pela 14.12 em 2026-12-29

Saíram mais 36 métodos privados. A leitura de registros, a retomada e
as conclusões de revisão agora recebem os leitores necessários. Duas
funções que apenas encaminhavam leituras foram eliminadas. As duas formas
de substituir um índice compartilham a mesma trava e consultam a geração
dentro dela. Só a operação que admite o formato legado pode escrevê-lo.
A API pública de Store foi mantida.

O teste por AST contou 600 métodos em produção e o limite passou a 600.
Os três novos testes exercitam histórico incompleto, isenção de contrato
e permissão de escrita em índice legado. Passaram 154 testes do motor,
dez da CLI e cinco do MCP, além de build, vet e compilação de todos os
pacotes. A suíte completa não foi repetida nesta passagem.
Continuaram as três falhas CLI já observadas na base em
TestReviewRoundsContinueTheThreadAndAccountForFindings,
TestReviewRoundsRefuseAnIncompleteAccount e TestReviewRoundsSurviveLossesAndResumes.
Os dois primeiros recusam a cadeia de diretórios de estado, inclusive
com XDG_STATE_HOME privado sob /workspace, pois a raiz pertence a outro
usuário. O terceiro falha na listagem textual. A verificação de propriedade
permanece intacta. A aposentadoria de Store ainda exige migrar as demais
capacidades e comparar integralmente as saídas e as provas.

### Terceira passagem exclusiva pela 14.12 em 2026-12-29

A partir de 133c42c49, saíram 50 métodos privados. TestStoreMethodBudget
contou 550 em produção e o teto passou a 550. O catálogo recebe o leitor de
localização e o snapshot da operação. A recuperação de ações usa a mesma
função que deriva a vista do diário. A seleção de briefs históricos
preserva a rodada indicada pelo registro. A verificação de admissão
antecede a publicação da reserva. Também foram extraídas consultas de
obrigações, governança e recuperação de releases.

Passaram 224 testes do motor, 12 da CLI e sete do MCP. O total inclui
TestSpecCatalogueFiftyThousand, executado separadamente com
`POSE_CATALOGUE_SCALE=1`. Sete dos testes passaram também com detector
de corridas. Passaram build, vet e compilação dos testes de todos os
pacotes. A suíte inteira e os três casos ReviewRounds que falharam
na passagem anterior ficaram fora dessa bateria.

No mesmo clone limpo de 3a97c048f, os binários de 600 e 550 métodos
produziram saídas idênticas byte a byte em `pose specs --json`.
Em `pose state --attention --json`, as 1.244 obrigações e o restante
do JSON coincidiram após retirar apenas snapshot.generated_at,
producer_seconds, attention.condition_timings e condition_timing de
cada obrigação. Falta a comparação integral das provas e das demais
superfícies para concluir a aposentadoria de Store.

### Quarta passagem exclusiva pela 14.12 em 2026-12-29

Desde b33bb6d97, os métodos privados de Store passaram de 253 para 203.
Os 297 públicos permaneceram, totalizando 500. O titular e o instante da
observação passaram para a projeção de ações. Restam 17 campos além de
Root e FS, antes 19. TestStoreMethodBudget limita as três contagens
separadamente em todos os arquivos de produção, inclusive os de outras
plataformas.

A leitura de catálogo, corpos, cabeçalhos e árvore de trabalho ficou em
reviewReader. O leitor verifica o vínculo com a operação a cada uso.
reviewReuseEvaluator inicia a travessia só quando há fontes de
reutilização. reviewAttemptLedger reúne admissão, linhagem e relatórios
de tentativas. Um histórico incompleto bloqueia a admissão. Consultas de
governança, delegação, encerramento e obrigações recebem funções ou
interfaces específicas. Parte dessas dependências ainda é ligada a Store
na composição. Faltam migrar os consumidores públicos e demonstrar a
equivalência integral de índices, bundles e interfaces no pose-dist.

No clone limpo de 3a97c048f, os binários de 550 e 500 métodos produziram
a mesma saída byte a byte em `pose specs --json`. O JSON do Attention,
com 1.244 obrigações, coincidiu sob as mesmas exclusões temporais da
terceira passagem. As provas seladas permaneceram intactas.

Passaram 421 testes distintos do motor, 19 da CLI e sete do MCP na
passagem. O lote de 350 começou antes do último ajuste na leitura
alternativa do catálogo. As baterias posteriores cobriram a leitura
alternativa, o encerramento da operação e o catálogo de 50 mil specs.
Nove testes passaram com `-race` e em mais dez repetições com
`-race -shuffle=on`. TestReviewCheckHistoryBudget, habilitado com
`POSE_REVIEW_CHECK_BENCH=1`, mediu 132 ms e 33 processos Git na
fixture de review-check. Passaram build, vet e compilação dos testes
de todos os pacotes.

Na CLI, os mesmos três testes ReviewRounds falharam na candidata e em
3a97c048f. Dois relataram histórico indisponível por propriedade de
`/home`. Com XDG_STATE_HOME privado sob `/workspace`, a recusa passou
para o ancestral `/`. O terceiro falhou em `ls`. A verificação de
propriedade foi preservada. A suíte completa não foi repetida.

### Quinta passagem exclusiva pela 14.12 em 2026-12-29

Desde 3be842c93, saíram mais 26 métodos privados de Store. O teste por
AST contou 474 métodos, dos quais 297 públicos e 177 privados. O teto
privado caiu para 177. Permanecem 17 campos além de Root e FS.

O diário de ações reúne abertura, recuperação de substituição e escrita
sob bloqueio. O despacho prepara o evento e a política de resolução
confere o projeto e a autoridade. A projeção consulta materiais e
simula resoluções sem acesso ao escritor do diário. A validação de
atestados e a divulgação da confiança usam a mesma composição de
autoridade, com o relógio da operação. Os dois novos testes simulam
conflito de revisão, perda de validade da execução e recusa antes de
encaminhar uma resolução ao diário.

Passaram 236 testes distintos do motor, 26 da CLI e 13 do MCP.
Dez também passaram com `-race`. TestDelegateStoppedRunActionsAreExecutable
falhou na CLI da candidata e de 3a97c048f com a mesma ação vazia em
delegate_handoff_test.go, linha 147. Passaram build, vet e compilação
dos testes de todos os pacotes. A suíte completa não foi repetida.

No mesmo clone de 3a97c048f, os binários de 500 e 474 métodos produziram
saídas idênticas em `pose specs --json` e o mesmo JSON do Attention com
1.244 obrigações sob as exclusões temporais da terceira passagem.
Restam a coordenação de guardas, a resolução federada que ainda devolve
Store em actionMaterial, a migração de consumidores públicos e a
comparação integral dos artefatos no pose-dist. Nenhuma prova foi alterada.

### Sexta passagem exclusiva pela 14.12 em 2026-12-29

A partir de d99ca167f, saíram 24 métodos privados de Store. O teto
passou a 450 métodos, com 297 públicos e 153 privados. Permanecem
17 campos além de Root e FS.

A coordenação de encerramento, atestados e conclusões repete a descoberta
de projetos com os leitores vinculados ao bloqueio. Os testes verificam
expansão, redução e substituição de projetos, execução ilegível e
aprovação sem bundle atual. A selagem continua entregando o bundle
recalculado sob bloqueio. actionMaterial passou a devolver a identidade
do projeto e os leitores de specs e roadmaps. Também foram separados os
leitores de índice, origem do despacho, vereditos, reservas e obrigações.

Passaram 312 testes distintos do motor, 76 da CLI e 21 do MCP. Sete
também passaram com `-race`. Passaram build, vet e compilação dos
testes de todos os pacotes.
TestGovernanceOperationPerformanceCapturesTrailersOnce falhou na CLI
tanto na candidata quanto em 3a97c048f. Nos casos de uma, três e seis
specs, ambas lançaram 26, 34 e 46 processos Git, para limites esperados
de 23, 31 e 43. A suíte completa não foi repetida.

No clone de 3a97c048f, os binários de 474 e 450 métodos produziram a
mesma saída byte a byte em `pose specs --json`. O JSON do Attention
coincidiu nas 1.244 obrigações e demais campos sob as exclusões
temporais da terceira passagem. Restam os consumidores públicos, os
adaptadores de bloqueio que ainda entregam Store ao chamador e a
qualificação integral dos índices e bundles no pose-dist.

### Sétima passagem exclusiva pela 14.12 em 2026-12-29

A partir de b24ee8d0e, saíram 25 métodos privados. TestStoreMethodBudget
contou 425 métodos em produção e fixou limites de 297 públicos, 128
privados e 17 campos além de Root e FS. As 297 assinaturas públicas de
Store permaneceram idênticas.

O leitor de membros resolve transferências, reúne specs locais por
identidade canônica e fornece os filhos para a selagem. O plano usa
a mesma leitura de escopo nas verificações de governança, limites e
pendências. A avaliação de revisão humana usa uma cópia do planejador
que evita reentrar na decisão de encerramento. Também saíram consultas
de recibos, histórico de revisões, manifestos, dependências locais e
início sob regras adiadas.

Os quatro novos testes cobrem membros transferidos e referências sem
resolução, plano indisponível, interrupção de ciclos antes da consulta
ao recibo e dependência local ilegível. Passaram 254 testes distintos do motor,
60 da CLI e 11 do MCP. Sete também passaram com `-race`. Passaram build,
vet e compilação dos testes de todos os pacotes. A suíte completa não
foi repetida.

No clone de 3a97c048f, os binários de 450 e 425 métodos produziram
a mesma saída byte a byte em `pose specs --json`. Os JSONs do Attention
coincidiram nas 1.244 obrigações e demais campos sob as exclusões
temporais da terceira passagem. Restam os consumidores públicos, a
coordenação que vincula a cadeia de encerramento ao resolvedor federado
e a qualificação integral dos índices e bundles no pose-dist.

### Oitava passagem exclusiva pela 14.12 em 2026-12-29

A partir de ba97c593f, saíram 25 métodos privados. TestStoreMethodBudget
contou 400 métodos de produção. Os limites passaram a 297 públicos,
103 privados e 17 campos além de Root e FS. As 297 assinaturas públicas
permaneceram idênticas. A redução desde 3a97c048f é de 363 métodos.

O ciclo de vida dos escopos usa a identidade canônica na consulta de
status e prontidão. A decisão e o recibo de encerramento usam a mesma
composição de leitores de roadmap, membros e ADRs. Foram separadas as
consultas de aprovações, remediação, evidências e transcrições. Os
consumidores das transcrições usam os arquivos do produtor e o limite
de leitura da operação. Os novos testes cobrem identidade de projeto
indisponível, membro transferido, recusa de leitura do roteiro de smoke
e conflito de realocação mesmo com o arquivo original ainda válido.

Passaram 292 testes distintos do motor, 77 da CLI e 11 do MCP. Nove
também passaram com `-race`. Passaram build, vet e compilação dos testes
de todos os pacotes. A suíte completa não foi repetida.

No clone de 3a97c048f, os binários de 425 e 400 métodos produziram
a mesma saída byte a byte em `pose specs --json`. O JSON do Attention
coincidiu nas 1.244 obrigações e nos demais campos sob as exclusões
temporais da terceira passagem. A comparação integral de índices e
bundles no pose-dist permanece pendente.

A candidata identificada na oitava passagem foi a leitura de workflows,
regras e skills em `internal/pose/artifacts.go`. Os seis métodos Get e
List usam apenas Root. A busca pelas chamadas em Go encontrou os seis
usos de produção em `internal/mcpserver/server.go`. A nona passagem
registra a migração e os resultados de paridade.

### Nona passagem exclusiva pela 14.12 em 2026-12-29

Desde 0b2fc1193, saíram seis métodos públicos e 19 privados. O limite de
Store passou a 375 métodos, dos quais 291 públicos e 84 privados. O teto
de 17 campos além de Root e FS permanece. A redução acumulada desde
3a97c048f é de 388 métodos.

GetWorkflow, ListWorkflows, GetRule, ListRules, GetSkill e ListSkills
passaram para MarkdownCatalogue. O servidor MCP fornece a raiz do
projeto selecionado. As outras 291 assinaturas públicas de Store foram
preservadas. As extrações privadas incluem planejamento, preparação de
atestados, verificação de execuções, consultas de evidências, recuperação
de conclusões e cobertura de dívida técnica.

Os dois binários receberam as mesmas chamadas JSON-RPC por
`serve-mcp --stdio`, com POSE_PROJECT_ROOT apontando para cada fixture.
Para cada ferramenta, foram comparados listagem, alpha, _base, missing,
../escape, UPPER e argumento numérico, com e sem diretórios de artefatos.
As 42 respostas coincidiram byte a byte, inclusive os erros.
TestMarkdownCatalogueMCP cobre no transporte HTTP os corpos, títulos,
caminhos, ordenação, itens ausentes e tentativas de sair do diretório.

No clone de 3a97c048f, os binários de 400 e 375 métodos produziram a
mesma listagem de specs byte a byte. Os JSONs do Attention coincidiram
nas 1.244 obrigações e demais campos sob as exclusões temporais da
terceira passagem. A comparação integral de índices e bundles no
pose-dist permanece pendente.

Passaram 222 testes distintos do motor e 13 da CLI. No MCP, 11
passaram na bateria concorrente e TestRunProvenanceMCPReadsCurrentMachineProof
falhou na preparação por término incompleto do grupo de processos.
O mesmo caso passou em quatro séries isoladas de dez execuções.
Na última série, o processo supervisor configurado como subreaper no
Linux não encontrou filhos remanescentes com waitpid um segundo depois
da saída. A intermitência sob carga continua aberta. Dez testes
passaram com `-race`, incluindo TestMarkdownCatalogueMCP. Passaram
build, vet e compilação dos testes de todos os pacotes. A suíte
completa não foi repetida.

### Décima passagem exclusiva pela 14.12 em 2026-12-29

Store passou de 375 para 343 métodos. A redução acumulada desde
3a97c048f é de 420 métodos. TestStoreMethodBudget limita a superfície
a 259 públicos, 84 privados e 17 campos além de Root e FS. As 259
assinaturas públicas restantes coincidem com as de 529094ffc.

Dos 32 métodos públicos migrados, DelegationTasks recebeu oito de
planejamento, execução, leitura, retomada e transferência. Dez passaram
para DelegationActivity, incluindo marcadores, cancelamento, eventos e
hooks. DelegationSettings recebeu três de política e roteamento.
CommandAdapter recebeu cinco comandos. KnowledgeCatalogue,
ReportCatalogue e StartLocks receberam dois métodos cada. Os consumidores
fornecem a raiz selecionada e, no catálogo de conhecimento, o sistema de
arquivos da operação. TestKnowledgeCatalogueUsesOperationFiles confirma
a leitura de uma nota em memória e a exclusão imediata após sua
reclassificação como restrita, sem gravá-la em disco.

Os dois binários receberam 25 chamadas por `serve-mcp --stdio` em cada
uma de duas raízes, com e sem dados. Para conhecimento e relatórios,
foram exercitados listagem, limite, cursor inválido, leitura, conteúdo
restrito, ausência, travessia de diretório e argumentos inválidos.
Também foram enviadas entradas inválidas aos cinco comandos migrados.
As 50 respostas coincidiram byte a byte.

No clone de 3a97c048f, `specs --json` coincidiu byte a byte com a
versão de 375 métodos. Em `state --attention --json`, as 1.244
obrigações e os demais campos coincidiram após as exclusões temporais
da terceira passagem.

Build, vet e compilação dos testes de todos os pacotes passaram.
A bateria direcionada aprovou 192 testes do motor, 180 da CLI e 14
do MCP. TestIntegration_SuggestDogfood foi pulado por falta do
lançador na raiz. Os mesmos seis testes do motor e 30 da CLI que
falharam também falharam ao repetir a seleção em 529094ffc.
Na cópia extraída por git archive, a CLI usou GOFLAGS=-buildvcs=false
para compilar o binário sem metadados Git. A primeira linha de cada
diagnóstico de falha coincidiu entre as versões.
Entre as causas estão a propriedade de / e /home por nobody no Cloud
e a leitura de Git fora de um repositório no teste do diário.
Com `-race`, 18 testes passaram e TestDelegationActiveReportsUnreadableMarkers
repetiu a recusa de /home. O detector não relatou corrida. A suíte
completa não foi repetida. R1 e R2 continuam pendentes, inclusive a
migração de consumidores de revisões, a leitura do histórico de
delegações e a comparação de índices e bundles no pose-dist.

### Décima primeira passagem exclusiva pela 14.12 em 2026-12-29

Store passou de 343 para 318 métodos, menos 445 desde 3a97c048f.
TestStoreMethodBudget limita a superfície a 234 públicos, 84 privados
e 17 campos além de Root e FS. As 234 assinaturas públicas restantes
coincidem com as de 93b61a3cd.

DelegationHistory recebeu cinco consultas de tentativas, disponibilidade
e interrupções. Cada listagem lê os marcadores antes das execuções e
compartilha o orçamento de leitura com a detecção de reservas órfãs.
TestDelegationHistoryInventoryLifetime verifica a alocação por listagem,
o compartilhamento em uma operação e o descarte após seu término.

ReviewSettings recebeu sete métodos de política, perfis, ativação e
configuração de revisores. ReviewRecords recebeu três de tentativas e
suplementos de atribuição. TestReviewReadersRespectPreviewLosses verifica
que a prévia rejeita uma política inválida e informa cobertura incompleta
sem afetar a leitura em disco. O parser de política e nove funções de
caminhos de estado, documentação, integrações e dívida técnica deixaram
de exigir Store.

Com política válida e inválida em raízes temporárias, as 30 respostas
JSON-RPC de pose_review_plan, pose_review_bundle e pose_closeout_state
coincidiram byte a byte em stdio. Cada ferramenta recebeu spec:alpha,
spec:missing, ../escape, valor numérico e argumento ausente. Os binários
de 343 e 318 métodos também coincidiram em código de saída, stdout e
stderr nas 14 chamadas com --json de delegate ls, delegate ls missing,
review verify com os três escopos textuais, state e state diff.

No clone de 3a97c048f, a saída de specs --json foi idêntica byte a byte.
Em state --attention --json coincidiram as 1.244 obrigações e todos
os demais campos após as exclusões temporais da terceira passagem.
Build, vet e compilação dos pacotes passaram. Os dez testes selecionados
com -race passaram, incluindo os dois novos testes.

Na bateria principal do motor passaram os 117 testes selecionados.
Somados os lotes sem duplicações, passaram 125 testes do motor, 62
da CLI e 15 do MCP. Falharam TestDelegationActiveReportsUnreadableMarkers
e 13 testes de observação, espera e continuidade da CLI. Os mesmos 14
falharam na cópia de 93b61a3cd extraída por git archive com
GOFLAGS=-buildvcs=false. Onze diagnósticos indicaram explicitamente
a propriedade de diretórios por outro usuário. A suíte completa não
foi repetida. R1 e R2 permanecem pendentes, inclusive a extração dos
leitores de execuções de revisão e a comparação integral dos índices
e bundles no pose-dist.

### Décima segunda passagem exclusiva pela 14.12 em 2026-12-29

Store passou de 318 para 300 métodos, menos 463 desde 3a97c048f.
TestStoreMethodBudget limita a superfície a 220 públicos, 80 privados
e 17 campos além de Root e FS. As 220 assinaturas públicas restantes
coincidem com as de 1fc251a02.

ReviewRunReader recebeu seis métodos de leitura por bundle, escopo
e identificador, incluindo a verificação do registro persistido.
RunProvenance recebeu nove métodos de assinatura, validade atual,
verificação histórica e continuidade de aprovações. O mesmo componente
agora verifica as referências de execução em atestados. DraftReviewer
recebeu os três métodos de contexto e verificação de rascunhos.
A decisão sobre a vigência da execução depende da origem do despacho
e ficou separada da consulta ao histórico. A seleção do orçamento
ocorre na leitura e a do relógio na verificação.

Nos mesmos cenários da décima primeira passagem, as 30 respostas MCP
coincidiram byte a byte. Também coincidiram os códigos de saída, stdout
e stderr das 20 chamadas CLI. Além dos 14 casos anteriores, cada raiz
recebeu draft-check e run-proof para execução ausente e run-proof com
identificador inválido.

No clone de 3a97c048f, specs --json coincidiu byte a byte. Em
state --attention --json coincidiram as 1.244 obrigações e os demais
campos após as exclusões temporais da terceira passagem.

Passaram build, vet e compilação dos testes de todos os pacotes.
Sem duplicações, passaram 115 testes do motor, 19 da CLI e três do MCP.
Os sete casos selecionados com -race passaram. Entre eles,
TestRunProvenanceReaderKeepsInventoryAndClockLocal confirma que duas
leituras pelo mesmo leitor usam um orçamento por chamada e que uma
verificação com relógio futuro recusa a prova expirada sem afetar
a verificação com o relógio original.

TestDelegatedReviewCapabilityEscalatesThroughMCP recebeu a mesma recusa
ao aplicar o escalonamento em unavailable e person_required na candidata
e na cópia de 1fc251a02 extraída por git archive com GOFLAGS=-buildvcs=false.
A causa da recusa não foi isolada. A suíte completa não foi repetida.
R1 e R2 permanecem pendentes, incluindo a leitura de testemunhos, os
fluxos de selagem e a comparação integral de índices e bundles no pose-dist.

### Décima terceira passagem exclusiva pela 14.12 em 2026-12-29

Store passou de 300 para 275 métodos, menos 488 desde 3a97c048f.
TestStoreMethodBudget limita a superfície a 202 públicos, 73 privados
e 17 campos além de Root e FS. As 202 assinaturas públicas restantes
coincidem com as de 283fb4f03.

ReviewArchive recebeu nove métodos de leitura de bundles e atestados.
A seleção de atestados legados usa o orçamento de EvidenceLedger.
ReviewRunReader recebeu cinco métodos de testemunhos, recibos de
tentativas, continuações e auditoria do histórico. LegacyLedgerService
recebeu os cinco métodos de inventário, planejamento, selagem e
cobertura dos atestados sem assinatura. CloseoutReceipts recebeu seis
métodos do ciclo de intenções e recibos de fechamento. A publicação
na CLI recebe somente esse componente.

TestReviewArchiveKeepsLossesLocalToTheOperation verifica que um
atestado truncado produz uma perda visível, que a alteração do
resultado pelo chamador não muda a leitura seguinte e que o leitor
recusa dados em cache após o encerramento da operação.

Além das duas raízes da passagem anterior, uma terceira combinou
política válida com um bundle e um atestado truncados. Os binários
de 300 e 275 métodos coincidiram byte a byte nas 45 respostas MCP e
nas saídas padrão e de erro das 30 chamadas CLI, incluindo os mesmos
códigos de saída.

No clone de 3a97c048f, specs --json foi idêntico byte a byte.
Em state --attention --json coincidiram as 1.244 obrigações e os
demais campos após as exclusões temporais da terceira passagem.
Passaram build, vet e compilação dos testes de todos os pacotes.
Sem duplicações, passaram 164 testes do motor, 25 da CLI e sete do
MCP. Os 13 testes selecionados com -race passaram. Nenhuma falha
nesses lotes. A suíte completa não foi repetida. A recusa de
escalonamento observada na passagem anterior não foi reavaliada.

R1 e R2 permanecem pendentes. Ainda dependem de Store a preparação,
assinatura e gravação de atestados e a selagem de bundles. Falta a
comparação integral de índices e bundles no pose-dist.

### Décima quarta passagem exclusiva pela 14.12 em 2026-12-29

Store passou de 275 para 244 métodos, menos 519 desde 3a97c048f.
Saíram 29 métodos públicos e dois privados. O teto por AST acompanha
os 173 públicos, 71 privados e 17 campos além de Root e FS.

BundlePreparation prepara o objeto e busca selos compatíveis.
BundleSealer publica o bundle imutável. AttestationWriter prepara,
assina, verifica, importa e registra decisões. As operações protegidas
reconstroem as dependências com o projeto sob bloqueio.
TestAttestationImportRereadsInsideGuard troca o envelope após a prévia
e verifica a recusa na releitura sem alteração do histórico.
ComponentAssessments concentra descoberta, estado, atualização e
consolidação das avaliações, preservando o vínculo federado.

Na comparação dos binários de 275 e 244 métodos, as 63 respostas MCP
foram idênticas nos três cenários da passagem anterior, agora também
com consultas de avaliações, preparação e recusas de atestados.
Coincidiram saída, erro e código de saída das 30 chamadas CLI.
No clone limpo de 3a97c048f, specs --json coincidiu byte a byte.
Em state --attention --json coincidiram as 1.244 obrigações e os
demais campos após as exclusões temporais da terceira passagem.

Passaram build, vet e compilação dos testes de todos os pacotes.
Sem duplicações, passaram 113 testes do motor, 78 da CLI e nove do MCP.
Os dez testes selecionados com -race passaram.
A suíte completa não foi repetida.

A única falha dos lotes ocorreu em
TestTheWorktreeIsComparedWithTheSealedCommitBeforeTheRun, também
reproduzida em 4768b590e com Git 2.56.1 e 2.47.3. O teste pressupõe
que o filtro smudge de .git/info/attributes altera pose-mcp/lib.go.
checkoutReviewTree usa um diretório Git privado sem esses atributos.
Em ensaio temporário com go test -overlay, o adaptador comparou o
arquivo recebido com os bytes de "package posemcp\n" usando cmp e
concluiu com sucesso. Os três testes de alterações ocultas passaram.
O teste original segue aberto e intacto. Para exercer a recusa, será
necessário introduzir a divergência após a materialização isolada.

R1 e R2 seguem pendentes. Restam, entre outros, análise de dívida
técnica, integrações e gestão de capacidades em Store. Falta comparar
integralmente índices e bundles no pose-dist.

### Décima quinta passagem exclusiva pela 14.12 em 2026-12-29

Store passou de 244 para 225 métodos, menos 538 desde 3a97c048f.
Saíram 18 métodos públicos e um privado. O teste por AST limita a
superfície a 155 públicos, 70 privados e 17 campos além de Root e FS.

ComponentAssessments analisa e salva a matriz de integrações.
DebtAnalysis reúne descoberta de componentes e leitura das fontes
de cobertura da dívida. CapabilityReader e Documentation resolvem
evidências na visão de arquivos da operação. O novo teste
TestDocsAndCapabilityEvidenceUseOperationPreview confirma que um
documento criado só na prévia satisfaz ambas as verificações nessa
visão, segue ausente no checkout e preserva o relógio da prévia.
ChangeAudit lê as superfícies contratuais e audita trailers. A política
de superfícies continua vindo do checkout e o catálogo de specs usa a
visão da operação.

A comparação entre os binários de 244 e 225 métodos cobriu 42 chamadas
CLI com saídas e códigos iguais e 81 respostas MCP nos três cenários da
passagem anterior. Para os seis relatórios MCP de integração e dívida,
a comparação do conteúdo JSON excluiu evaluated_at. No clone limpo de
3a97c048f, specs --json coincidiu byte a byte e coincidiram as 1.244
obrigações do Attention após as exclusões temporais da terceira passagem.

No checkout da candidata, os dois binários produziram saídas idênticas
em assess integrate e assess tech-debt com --no-persist. Permanecem
três lacunas entre 72 contratos e quatro marcadores sem cobertura.
A leitura da dívida foi incompleta nas specs de 2026-08-15
pose-instance-engine-version-tracking e pose-knowledge-durable-reference-type.

Passaram build, vet, compilação dos testes de todos os pacotes,
145 testes distintos do motor, 95 da CLI e cinco do MCP. Passaram
os 22 casos selecionados com -race. A suíte integral não foi repetida.
TestDocsAreDiataxisClassifiedWithVersionApplicability foi a única
falha e se repetiu no clone de 8dfbbf884. Faltam a classificação e a
aplicabilidade de versão em operating-practices.md e na versão pt-BR.

R1 e R2 continuam pendentes. A decisão de necessidade de spec, a
verificação dos bundles e a política de revisão de fechamento ainda
usam Store. A equivalência integral no pose-dist permanece por verificar.

### Décima sexta passagem exclusiva pela 14.12 em 2026-12-29

Store passou de 225 para 200 métodos, menos 563 desde 3a97c048f.
Saíram 12 públicos e 13 privados. O teste por AST limita a superfície
a 143 públicos, 57 privados e 17 campos além de Root e FS.

BundleVerifier coordena o inventário, o relógio e a travessia das
revisões filhas. A verificação distingue a evidência própria, a
aprovação herdada e as condições de validade dos atestados.
ReviewRounds lê o histórico e planeja a continuidade das sessões.
CloseoutPolicyReader trata decisões atuais e históricas, incluindo
os recibos. ReviewObligations preserva a consulta compartilhada do
doctor. ReviewSettings concentra as quatro consultas de adoção e
SpecNeeds mantém um catálogo por medição de autoria das mudanças.

TestBundleVerifierObservesChildRejectionOnNextRequest reutiliza o
mesmo verificador com dois horários explícitos. A segunda chamada
observa a rejeição registrada entre elas e invalida a aprovação do
marco. Cada chamada verifica a filha uma única vez.

Na comparação dos binários de 225 e 200 métodos coincidiram as 81
respostas MCP e as 42 chamadas CLI da passagem anterior com as mesmas
exclusões temporais. Na árvore de trabalho da candidata também houve
igualdade byte a byte em suggest --changes --json. No clone limpo de
3a97c048f, specs --json foi idêntico e coincidiram as 1.244 obrigações
do Attention após as exclusões temporais da terceira passagem.
Os diagnósticos sem persistência ainda apontam três lacunas de
integração e quatro marcadores sem cobertura, com as mesmas duas
fontes de dívida ilegíveis da passagem anterior.

Passaram build, vet e compilação dos testes de todos os pacotes.
Sem duplicações, passaram 215 testes do motor, 75 da CLI e quatro do
MCP. Passaram também os 12 casos com -race. A suíte integral não foi
repetida. O recálculo das avaliações com --update-state foi exercitado
em cópia isolada da candidata.

As três falhas de CLI se repetiram no checkout de fb3004612.
TestReviewRoundsContinueTheThreadAndAccountForFindings e
TestReviewRoundsRefuseAnIncompleteAccount recusaram a leitura do
histórico em wait. Em TestReviewRoundsSurviveLossesAndResumes, ls
mostrou a rodada 1 e retornou 1. Um ensaio com go test -overlay
expôs a saída de erro descartada pelo teste. Nos três casos a cadeia
de diretórios de estado foi recusada porque /home pertence a outro
usuário. A verificação de propriedade permanece intacta.

R1 e R2 seguem pendentes. Ainda há operações de início de spec,
pedidos de ação e coordenação de fechamento em Store. Falta comparar
integralmente os índices e bundles no pose-dist.

### Décima sétima passagem exclusiva pela 14.12 em 2026-12-29

Store passou de 200 para 173 métodos, menos 590 desde 3a97c048f.
Saíram 21 públicos e seis privados. O teto por AST acompanha os
122 públicos, 51 privados e 17 campos além de Root e FS.

A. StartReader calcula a prévia e consulta o registro. StartWriter
associa o diário à operação sob bloqueio para aplicar, retomar ou
cancelar. TestStartReadersRecoverPublishedTransition interrompe o início
depois de publicar a transição, reabre o projeto, recusa outro digest
e conclui o registro com o digest original.

B. ActionHistory reconstrói as solicitações. ActionPreparation faz as
prévias. ActionWriter relê o material e confere o conjunto de projetos
sob bloqueio antes de publicar. A leitura de cumprimento delegado usa
dependências da operação. A inicialização do produtor de obrigações
rompe o ciclo entre o histórico e a governança.
TestActionWriterRechecksAuthorityAfterPreflight revoga o papel após
a prévia e verifica que a recusa mantém a revisão do diário.

C. StateReader consulta o estado persistido e a política pela raiz.
PointerReader resolve as referências na visão de arquivos da operação.
TestStatePointersUsePreviewWithoutPublishingEvidence verifica que uma
referência resolvida na prévia continua ausente no checkout.

Entre os binários de 200 e 173 métodos coincidiram os códigos e as
saídas de 60 chamadas CLI, além de 120 respostas MCP com as exclusões
temporais da passagem anterior. Cada um dos quatro campos obrigatórios
de pose_action_open foi omitido isoladamente. À parte, em 100 chamadas
com objeto vazio por binário, ambos variaram entre as quatro mensagens
de campo ausente. A validação percorre um mapa sem ordem definida.
No clone de 3a97c048f, specs --json foi idêntico byte a byte e as 1.244
obrigações do Attention coincidiram após as exclusões temporais da
terceira passagem.

Passaram build, vet e compilação dos testes de todos os pacotes.
Sem duplicações, passaram 206 testes do motor, 75 da CLI e 18 do MCP.
Passaram os 14 casos com -race. A única falha foi
TestAMissingTimestampStaysUnknown, reproduzida em 3086b7da8.
O teste espera uma idade de 3.600 segundos. conditionTiming descarta
históricos com sequência ou horário inválido e a distribuição ficou
sem amostras. A regra de medição foi preservada.

Os diagnósticos sem persistência continuam apontando três lacunas de
integração e quatro marcadores sem cobertura, com as mesmas duas fontes
ilegíveis. O recálculo das avaliações foi exercitado sem incorporar os
artefatos derivados. A suíte integral não foi repetida.
R1 e R2 continuam pendentes. Restam operações de fechamento, checkpoints
e coordenação de releases, entre outras, além da equivalência integral
no pose-dist.

### Décima oitava passagem exclusiva pela 14.12 em 2026-12-29

A partir de ff1e2363b, Store passou de 173 para 150 métodos. Saíram 18
públicos e cinco privados, totalizando 613 métodos removidos desde
3a97c048f. TestStoreMethodBudget limita a superfície a 104 públicos,
46 privados e 17 campos além de Root e FS.

D. CloseoutPlanner abre a visão de leitura governada e anexa ao plano
os dados de auditoria. CheckpointService vincula o planejamento e as
checagens de propriedade à operação protegida. O teste
TestCheckpointServiceRejectsReleasedGuard retém o serviço depois da
liberação e verifica a recusa de escrita e das duas formas de remoção.
TestStorageResidueCheckpoint cobre substituição por outro proprietário,
limpeza idempotente e preservação do veredito.

E. ResidualTriage consulta a política e o histórico novamente sob a trava
ao aplicar a decisão. A prévia conserva a visão de arquivos recebida.

F. LayoutMigrator mantém a precondição sob a trava da migração e obtém
a segunda trava após a publicação para instalar a barreira. Os testes
de retomada, conteúdo, diário e caminhos selados usaram apenas projetos
temporários. A instância real e as provas seladas ficaram intactas.

G. FollowupReader preserva a cobertura das fontes de specs, testes e
acompanhamentos. H. AmendmentReader consulta a política de adoção e o
registro de início para reconstruir a linha de base. I. PhaseReader abre
o inventário por relatório e PhaseWriter registra o marco de implementação.

Na comparação entre 173 e 150 métodos coincidiram os códigos de saída,
stdout e stderr de 72 chamadas CLI e as respostas de 132 chamadas MCP.
No MCP, excluiu-se evaluated_at dos relatórios de integração e dívida.
A matriz incluiu erros de plano e triagem e fontes truncadas. No clone
de 3a97c048f, specs --json coincidiu byte a byte. As 1.244 obrigações
de Attention coincidiram após excluir producer_seconds, condition_timings,
generated_at do snapshot e condition_timing das obrigações.

Passaram build, vet e a compilação dos testes de todos os pacotes do
pose-mcp. Passaram 185 testes distintos, sendo 102 do motor, 74 da CLI
e nove do MCP. Os 14 selecionados com -race também passaram. A suíte
integral não foi repetida.

A avaliação encontrou novamente três rotas sem consumidor observado
(/healthz, /mcp e /admin/refresh) e quatro marcadores sem cobertura.
A leitura de dívida continuou incompleta nas duas fontes anteriores.
O recálculo foi exercitado sem incorporar os relatórios derivados.
R1 e R2 permanecem abertos pela superfície restante e pela equivalência
integral no pose-dist.

#### Destino proposto para os 17 campos adicionais

1. Passar FederatedProjectID e FederatedResolver juntos às operações
   federadas. Testar resolução local, externa e projeto divergente.
2. Vincular batchHead ao despacho e planWithoutCloseoutGate à avaliação
   do plano. Testar a revisão fixada e a prevenção de recursão.
3. Levar doctorCloseoutMemo, closeoutTrace e closeoutChain à verificação
   de fechamento. Manter a cadeia por ramo e testar ciclos e reuso.
4. Entregar indexMaterial e indexPin às operações de índice. Testar a
   geração estável durante uma troca e a ausência de consulta circular.
5. Isolar specs, keyedScan e MemoHits na leitura por operação. Conferir
   que duas chamadas consecutivas não compartilham resultados antigos.
6. Migrar reviewView, inventory, reviewTime, reviewReuse e onReviewVerify
   por último. Verificar a liberação da visão, orçamento compartilhado,
   relógio fixado, percurso de reuso e observação da verificação.

Reduzir o teto de campos após cada remoção comprovada. Evitar reunir
dependências sem relação em um campo único para reduzir a contagem.

### Décima nona passagem exclusiva pela 14.12 em 2026-12-29

Store passou de 150 para 119 métodos desde 2ed0ad3bf. Saíram 28 públicos
e três privados. O total removido desde 3a97c048f chegou a 644 (84,4%).
TestStoreMethodBudget limita a superfície a 76 públicos, 43 privados e
17 campos adicionais. Permanece o plano da passagem anterior para os campos.

J. ReleaseReader consulta o histórico. ReleasePlanner resolve a identidade
do projeto na análise de atribuição e verifica restrições de governança.
ReleaseGovernedRefusal pertence a esse grupo pelo uso de PhaseRelease.
ReleaseWriter vincula o planejamento e a movimentação de arquivos à trava
de escrita. TestReleaseWriterRejectsRetiredGuard verifica que uma trava
expirada não publica a intenção e que uma nova operação pode prosseguir.

K. DelegationService prepara o material e abre solicitações de escalonamento
com a política, autoridade e histórico da operação. A conclusão automática
recebe a exigência de delegação e a função de conclusão da visão protegida.

L. DispatchPlanner combina o contexto do lote com o da chamada antes de
abrir o inventário. A transferência e a retomada preservam a verificação
de transcrição e dos dados selados. TestDispatchCancellationPrecedesInventory
confere o cancelamento da execução e o de um lote.

M. DispatchRunner compartilha o inventário entre replanejamento, execução e
registro. O checkout selado resolve sua própria geração do índice.
AttemptService mantém o orçamento durante a recuperação, incluindo a busca
de reservas órfãs. TestDispatchInventoryPerOperation verifica a separação
entre chamadas e o compartilhamento dentro de uma operação.
TestQueueDispatchProcess usa a publicação do novo componente na disputa
entre processos e injeta a interrupção entre a vinculação e a publicação
pelo caminho de teste do diário.

A comparação com 2ed0ad3bf cobriu 111 chamadas CLI (código, stdout e stderr)
e 147 respostas MCP, excluindo evaluated_at nos relatórios de integração e
dívida. Coincidiram inclusive as prévias de release com política válida,
versão divergente e fragmento truncado. No clone de 3a97c048f, specs --json
foi idêntico byte a byte e as 1.244 obrigações do Attention coincidiram após
as exclusões temporais da passagem anterior.

Passaram build, vet e compilação dos testes dos pacotes do pose-mcp.
Sem duplicação, passaram 119 testes do motor, 72 da CLI e seis do MCP.
Também passaram 17 casos com -race. Cinco falhas da CLI foram reproduzidas
em 2ed0ad3bf. A suíte integral não foi repetida.

- TestRunContinuityInterruptedResumeAndAccounting e
  TestRunContinuityDoctorStatusAndPending recusam a propriedade de /home.
  Com XDG_STATE_HOME privado sob /workspace, a recusa passou para /.
- TestDelegatedReviewCapabilityEscalatesThroughMCP recebe uma recusa
  genérica. O diagnóstico da saída local da CLI na cópia da base revelou
  que o processo destacado recusa a propriedade de /tmp nos dois cenários.
  A validação dos ancestrais permaneceu intacta.
- TestR2PrepareDoesNotOverwriteAManifestItCannotRead e
  TestR5PrepareDoesNotWriteThroughALostManifestLink esperam a expressão
  "is not overwritten". A CLI recusa por divergência ou link simbólico.
  Em uma execução com overlay temporário, a asserção de mensagem foi
  registrada sem interromper o teste. As verificações seguintes confirmaram
  que o manifesto não mudou e o destino do link não foi criado. Os testes
  originais e as mensagens públicas foram preservados.

A avaliação de integração continua apontando /healthz, /mcp e /admin/refresh
sem consumidor observado. A de dívida encontrou quatro marcadores sem
cobertura e as mesmas duas fontes inválidas. O recálculo dos relatórios
foi exercitado sem incorporar os derivados. R1 e R2 continuam em aberto.
A próxima passagem pode tratar conclusão de revisões e aceitação federada.
Falta também a comparação integral com pose-dist.

### Vigésima passagem exclusiva pela 14.12 em 2026-12-29

Store passou de 119 para 77 métodos desde 3b2ac26cb. A redução desde
3a97c048f chegou a 686 de 763 métodos (89,9%). O teto por AST passou
a 50 públicos, 27 privados e 17 campos adicionais. PinIndexes continua
na composição das visões por operação.

N. ConclusionService relê a execução sob a trava antes da conclusão
automática. AttributionWriter vincula a publicação de suplementos à
visão protegida. S. FulfillmentService confere o registro, a conclusão
e a prova. Abre o histórico de ações sob demanda para evitar dependência
circular entre histórico, verificação e escalonamento.

O. AcceptanceReader coordena a aceitação de specs, marcos e roadmaps.
AggregateReader recompõe as leituras quando muda o resolvedor ou avança
a cadeia de dependências. A cadeia é copiada por ramo. A travessia entre
projetos preserva o rastreamento de fechamento. O cálculo dos insumos de
índice continua sem exigir fechamento das próprias dependências.

P. IndexReader observa o consumo da geração fixada e IndexWriter relê o
descritor sob a trava. TestIndexWriterRejectsRetiredGuard confirma que
uma publicação com trava expirada mantém os arquivos originais.
T. DeliveryReader usa o mesmo leitor nas consultas de integridade e
garantia de superfície. U. ReleaseSelector vincula o projeto antes de
selecionar os membros e fixa os índices ao avaliar as evidências.

Q. ObligationReader recompõe a visão auditada a cada tentativa e cria
visões de catálogo por produtor. TestIndexConsumersKeepProjectionPin
publica uma segunda geração e confere que os leitores de entrega e
obrigações mantêm a primeira, enquanto uma nova leitura vê a segunda.

Na comparação com 3b2ac26cb coincidiram os códigos de saída, stdout e
stderr de 111 chamadas CLI e 186 respostas MCP, excluído evaluated_at
dos relatórios de integração e dívida. A matriz incluiu erros de campos
obrigatórios omitidos individualmente em pose_action_fulfil. Num ensaio
separado com objeto vazio, o primeiro campo ausente variou. Em 150
chamadas por binário, ambos retornaram as mesmas cinco possibilidades.
A validação percorre um mapa sem ordem definida.

No clone de 3a97c048f, specs --json foi idêntico em bytes. As 1.244
obrigações do Attention coincidiram com as exclusões temporais da
décima oitava passagem. Em duas cópias de uma fixture Git, a identidade
padrão do projeto mudou com o nome do diretório. Ao usar o mesmo caminho
para as duas cópias, os sete índices e generation.json coincidiram byte
a byte.
Em duas cópias da mesma fixture de revisão, com raiz e horário de
selagem fixos, o JSON de 7.615 bytes da nova selagem e os arquivos
sob .pose coincidiram. O SHA-256 do JSON foi
d0164002173156164a5eaa60635577426f698386e1282fd3bea88e5009b5d96c.
A comparação usou um teste temporário por overlay. Nenhuma prova da
instância real foi alterada.

Passaram build, vet e compilação dos testes de todos os pacotes de
pose-mcp. Passaram 300 testes distintos, sendo 236 do motor, 32 da CLI,
14 do MCP, nove de federação, sete de índices e dois de entrega.
TestProbeProjectionOnRepo foi executado separadamente com POSE_PROBE_ROOT
apontando para a fixture de índice. A sondagem passou e relatou cobertura
incompleta nessa fixture sem início atômico. Os 17 casos com -race
passaram. A suíte integral não foi executada.

A avaliação continua apontando três rotas sem consumidor observado,
quatro marcadores sem cobertura e duas fontes inválidas na varredura de
dívida. O recálculo não incorporou os relatórios derivados ao commit.
R1 e R2 continuam abertos. Restam, entre outros, vereditos, preparação
de briefs, descoberta de specs, governança, os campos descritos na
décima oitava passagem e a comparação integral no pose-dist.

### Vigésima primeira passagem exclusiva pela 14.12 em 2026-12-29

Store passou de 77 para 47 métodos desde 8379671a8. Desde 3a97c048f,
saíram 716 de 763 métodos (93,8%). TestStoreMethodBudget limita o AST
a 27 métodos públicos, 20 privados e 17 campos adicionais.

V e Z. VerdictReader consulta vereditos, adjudicações e resultados de
smoke. BriefRenderer prepara briefs de despacho e revisão com a visão
fixada para a operação.

X e Y. SpecDiscoveryReader resolve a localização e descobre specs.
TestSpecDiscoveryReopensRetiredCatalogue confirma que o leitor retido
enxerga uma nova spec depois do fim da operação. ReadinessReader avalia
a prontidão e WorkPlanner seleciona trabalho, reserva rascunhos e planeja
a execução paralela.

W, AA e AE. GovernanceReader reúne política efetiva, resultados, replay,
esperas e retrabalho. ActivityWriter e RunWriter registram atividades e
execuções. FlowReader consulta a fila, estima vazão e produz insights.

A compilação, go vet ./... e o teste de teto passaram. Dos 185 testes
selecionados, 180 passaram, incluindo a execução explícita com 50 mil
specs. Os 18 casos com -race passaram. Cinco falhas também ocorreram
em 8379671a8. TestAFailedJournalLookupIsReported falhou fora de um
repositório e TestAMissingTimestampStaysUnknown encontrou zero idades
mensuráveis em vez de uma. Na CLI falharam
TestReviewRoundsContinueTheThreadAndAccountForFindings,
TestReviewRoundsSurviveLossesAndResumes e
TestRunContinuityInterruptedResumeAndAccounting. A suíte integral e
pose-dist continuam pendentes.

Os binários coincidiram em 111 casos CLI e 231 MCP, incluindo erros.
No MCP foram excluídos os horários evaluated_at e observed_at dos
relatórios pertinentes. A listagem de specs, sete índices, generation.json,
a selagem de teste (7.615 bytes) e os briefs de revisão, adjudicação e
smoke coincidiram byte a byte. Attention coincidiu nas 1.244 obrigações
após excluir horários de geração e medições de duração.

Discover atualizou a análise local. Integrate ainda identifica três
rotas sem consumidor observado (/healthz, /mcp e /admin/refresh) e
tech-debt aponta quatro itens sem cobertura. R1 e R2 permanecem abertos.

### Vigésima segunda passagem exclusiva pela 14.12 em 2026-12-29

Store passou de 47 para 28 métodos desde a4df4d23b. Desde 3a97c048f,
saíram 735 de 763 métodos (96,3%). O teto por AST passou a 16 métodos
públicos, 12 privados e 17 campos adicionais.

AB. ReviewPlanner abre a geração de índices por chamada. ScopeDigestReader
resolve os membros e valida a linhagem. ReviewChecker recompõe a avaliação
em cada tentativa auditada e associa a garantia da revisão. AssuranceReader
consulta os suplementos da atestação quando ela existe.

AC. CloseoutReader vincula o resolvedor autorizado a uma cópia da operação.
Os filhos mantêm o projeto, o resolvedor e a travessia de revisão ao
calcular o fechamento sem repetir a aceitação federada.

AD. O plano e a evidência de bundleInputView compartilham a geração fixada.
TestReviewReadersPinPerOperation publica uma segunda geração e verifica
que a primeira segue visível nas leituras em curso, inclusive no plano
interno do bundle. Novas operações enxergam a publicação.

AF. A coordenação das visões de revisão e captura de governança passou
para funções de composição que ainda recebem Store. finishReviewOperation
reúne os erros dos callbacks, do catálogo e da auditoria final. Permanecem
em Store as transições internas da visão de governança, o relógio e o
orçamento de inventário. R1 e R2 seguem em aberto.

A compilação, go vet ./... e o teto de Store em ./... passaram.
Passaram 109 testes selecionados e 37 execuções com -race.
O ensaio opcional TestReviewCheckHistoryBudget passou em Linux com
33 processos Git e 224,33 ms no review-check. A suíte integral e pose-dist
continuam pendentes.

A comparação com a4df4d23b cobriu 111 casos CLI e 231 MCP, incluindo
recusas. No MCP, foram excluídos evaluated_at e observed_at nos relatórios
pertinentes. Os oito arquivos de índice, a selagem de teste (7.615 bytes)
e os briefs de revisão, adjudicação e smoke coincidiram byte a byte.
A listagem de specs coincidiu. Attention produziu as mesmas 1.244
obrigações após excluir horários de geração e medições de duração.

Discover atualizou a análise local. Integrate continua sem observar
consumidores de /healthz, /mcp e /admin/refresh. Tech-debt encontrou
quatro itens sem cobertura e duas fontes ilegíveis.

### Vigésima terceira passagem exclusiva pela 14.12 em 2026-12-29

Store passou de 28 para 15 métodos desde d2724ddc3. Desde 3a97c048f,
saíram 748 de 763 métodos (98,0%). O teto por AST passou a 7 públicos,
8 privados e 17 campos adicionais.

AG. SpecFactReader abre os fatos e a observação de atualidade sobre a
mesma geração. TestSpecFactReaderKeepsGenerationUntilNextCall verifica
que uma publicação posterior torna a primeira observação desatualizada
e que a próxima chamada vê a nova geração. Remediations usa o mesmo
leitor para validar a linhagem e consultar a evidência dos achados.

AH. EffectReader filtra as specs por escopo e lê as obrigações a cada
decisão. TestEffectReaderRechecksRestrictions conserva o leitor enquanto
uma solicitação é aberta e resolvida, conferindo a restrição nas três fases.

AI. LegacyReader consulta arquivos de revisão, cobertura dos registros
legados e estado das transferências por projeto. EvidenceLedger resolve os
caminhos e copia as evidências. A varredura com cache continua limitada
à leitura do histórico.

AJ. ProjectReader resolve a identidade usada na escrita e consulta o
arquivo de extensões. Permanecem as recusas em caso de identidade
ambígua e a lista vazia quando o arquivo de extensões não existe.

AK. A visão de governança vincula o produtor. A abertura e a desvinculação
ainda recebem Store na composição. ClosureReader compartilha o orçamento
do inventário. TestGovernanceProducerBindingSeparatesReviewState verifica
que a troca de produtor descarta o estado local da revisão, preserva o
catálogo e a geração e mantém o chamador intacto. Uma nova operação
descarta também o catálogo e a geração.

Passaram 146 testes selecionados e 32 execuções com -race. A compilação,
go vet ./... e o teste de teto em ./... passaram.
As comparações com d2724ddc3 cobriram 123 casos CLI e 234 MCP, incluindo
erros, fatos, prévias de migração e extensões. No MCP foram excluídos
evaluated_at e observed_at nos relatórios pertinentes.
A listagem de specs, os oito arquivos de índice, a selagem em fixture
(7.615 bytes) e os três briefs coincidiram byte a byte. Attention manteve
as 1.244 obrigações após excluir horários e medições de duração.

Discover atualizou a análise local. Integrate apontou as mesmas três rotas
sem consumidor observado (/healthz, /mcp e /admin/refresh). Tech-debt
encontrou quatro itens sem cobertura e duas fontes ilegíveis. R1 e R2
continuam abertos. A suíte integral e pose-dist seguem pendentes.

### Vigésima quarta passagem exclusiva pela 14.12 em 2026-12-29

Store passou de 15 métodos para um desde a7385080d. Dos 763 métodos em
3a97c048f, resta fsys(), auxiliar privado de acesso ao sistema de arquivos.
O teto por AST admite zero métodos públicos, um privado e 12 campos
além de Root e FS. A composição ainda depende de Store.

Três campos saíram do agregado. DispatchPlanner mantém o commit de lote
inclusive na geração do brief sem agente. O leitor de execuções compartilha
o cache de evidências com as transcrições apenas durante uma varredura.
A consulta interna do planejamento que determina a exigência de revisão
evita a reentrada na decisão de fechamento e dispensa o cache de diagnóstico.

Quatro campos formam dois contextos por valor. reviewContext vincula o
relógio à travessia de aprovação. A troca de instante abre outra travessia
e mantém o orçamento de inventário. diagnosticContext associa o cache
da consulta à trilha do ramo. receiptLookup confere a validade da visão,
o relógio, as fontes e os ancestrais antes de reutilizar um fechamento.
As travas locais e federadas, a cota de inventário e a fixação de índices
e catálogos passaram a funções de composição que ainda recebem Store.

TestReviewContextClockAndInventoryLifetime, TestHistoryScanOwnsKeyedCache
e TestBatchHeadIsLocalToDispatchPlan exercitam o isolamento entre chamadas.
Passaram 192 testes selecionados, incluindo o catálogo com 50 mil specs,
e 47 execuções com -race.
A compilação, o teste de teto em ./... e go vet ./... passaram.

A comparação com a7385080d cobriu 123 casos CLI e 234 MCP, incluindo
recusas. Foram excluídos evaluated_at e observed_at nos relatórios MCP
pertinentes. A selagem de teste (7.615 bytes), os três briefs, a listagem
de specs e os oito arquivos de índice coincidiram byte a byte.
Attention manteve as 1.244 obrigações após excluir horários e durações.

Discover atualizou a análise local. Integrate continua sem observar
consumidores de /healthz, /mcp e /admin/refresh. Tech-debt indicou
quatro itens sem cobertura e duas fontes ilegíveis. A suíte integral e a
verificação no pose-dist seguem pendentes. A spec permanece em andamento.

### Vigésima quinta passagem exclusiva pela 14.12 em 2026-12-29

Desde 7119edab5, Store passou de um método privado para zero métodos
de produção. O acesso ao sistema de arquivos usa FilesOrNative. O teste
de arquitetura exige a declaração de Store, recusa métodos públicos ou
privados em todas as plataformas e limita os campos além de Root e FS
a oito. A retirada dos métodos não encerra a migração das dependências.

Dos 12 campos anteriores, indexMaterial saiu do agregado. A construção
de índices usa indexAcceptanceFor para julgar as dependências locais
pelo estado de origem sem consultar o próprio índice. A aceitação comum
continua exigindo o fechamento quando aplicável.

Seis campos anteriores passaram a formar três pares. ProjectBinding
mantém projeto e resolvedor juntos sem ampliar a autorização ao vincular
um produtor. readSnapshots preserva as referências ao catálogo e à
geração na cópia e descarta ambas ao sair da operação. reviewCapture
associa a visão ao orçamento de inventário. O catálogo, o cálculo do
orçamento de seleção e a verificação da revisão primária do índice
recebem dependências mais específicas.

TestProjectBindingIsolatesProducerSnapshots cobre a autorização, a cópia
das raízes e a distinção entre resolvedor ausente e explicitamente vazio.
TestReviewCaptureRenewsRetiredAllowance cobre o compartilhamento da cota
e a renovação depois do encerramento.
Passaram a compilação, go vet ./..., 29 execuções com -race e 164 de
165 testes comuns, incluindo o catálogo de 50 mil specs. A exceção foi
TestFederationHelperWrites. A execução isolada em uma cópia de 7119edab5
reproduziu os mesmos 18 apontamentos em 12 combinações de função e
operação de arquivo. A regra de detecção permaneceu intacta.

A comparação com 7119edab5 cobriu 123 casos CLI e 234 MCP, incluindo
recusas. No MCP foram excluídos evaluated_at e observed_at dos relatórios
pertinentes. A listagem de specs, os oito arquivos de índice, a selagem
em fixture (7.615 bytes) e os três briefs coincidiram byte a byte.
Attention manteve as 1.244 obrigações após excluir horários e durações.

Discover atualizou a análise local. Integrate ainda aponta três rotas
sem consumidor observado (/healthz, /mcp e /admin/refresh). Tech-debt
registrou quatro itens sem cobertura e duas fontes ilegíveis. A suíte
integral e a comparação no pose-dist continuam pendentes. R2 segue
parcial enquanto consumidores dependerem desnecessariamente de Store.

### Vigésima sexta passagem exclusiva pela 14.12 em 2026-12-29

Desde 1204017f1, 33 funções deixaram de receber Store. São 22 no motor,
dez na CLI e uma no MCP. Os leitores de projeto, roadmaps, configurações
e registros de revisão recebem raiz e arquivos. A verificação de gitlinks,
as reservas de revisão e o estado das transferências recebem as raízes
necessárias. A política é renderizada sem contexto. A publicação recebe
ReviewSettings depois da validação da raiz e da aquisição da guarda.
O construtor MCP de raiz única recebe o caminho diretamente.

Store manteve zero métodos de produção. O limite de campos adicionais
passou de oito para sete. O observador de verificações foi agrupado em
reviewContext. Alterar o relógio reinicia a travessia e preserva o
observador e a cota de inventário.

TestStoreParameterScope examina parâmetros diretos Store e *Store nos
pacotes imediatos de internal, inclusive importações com nome local.
Detecta parâmetros sem uso ou usados exclusivamente como Root e FS.
A regra usa a identidade da variável para distinguir nomes sombreados.
Ainda é necessário revisar repasses indiretos, campos e callbacks.
R2 permanece parcial.

Passaram a compilação, go vet ./..., 33 testes com -race e 270 de 271
testes comuns distintos, descontadas as repetições entre lotes.
TestFederationHelperWrites reproduziu os mesmos 18 apontamentos em 12
combinações de função e operação de arquivo de 1204017f1. A regra de
detecção permaneceu intacta.

A comparação com 1204017f1 cobriu 123 casos CLI e 234 MCP, incluindo
recusas. No MCP foram excluídos evaluated_at e observed_at dos relatórios
pertinentes. A listagem de specs, os oito arquivos de índice, a selagem
em fixture (7.615 bytes) e os três briefs coincidiram byte a byte.
A primeira comparação do Attention cruzou a virada do dia UTC e
mudou os avisos de revisão vencida. Reexecutados na mesma data UTC,
os dois binários produziram as mesmas 1.244 obrigações após excluir
horários e durações.

Discover atualizou a análise local. Integrate ainda aponta três rotas
sem consumidor observado (/healthz, /mcp e /admin/refresh). Tech-debt
registrou quatro itens sem cobertura e duas fontes ilegíveis. A suíte
integral e a comparação no pose-dist continuam pendentes.

### Vigésima sétima passagem exclusiva pela 14.12 em 2026-12-29

Desde d49f7c4f4, Store permanece com zero métodos. O limite de campos
adicionais passou de sete para quatro. O agrupamento preserva os dados
necessários e explicita quais referências podem acompanhar uma cópia.

- Oito callbacks de escrita recebem a raiz e os arquivos da guarda por
  GuardedFiles. Dois produtores de obrigações recebem a visão auditada
  por obligationFiles. TestStoreParameterScope também examina funções
  anônimas dentro das declarações, com exceção desses dois adaptadores.
- readCapture reúne visão, orçamento de inventário, snapshots e contador
  de acertos do comando. Ao trocar de produtor, a visão anterior expira
  e as referências ao catálogo e à geração continuam disponíveis. Uma
  nova operação descarta as duas referências.
- ProjectBinding cria catálogos separados por produtor sem ampliar a
  autorização. O leitor de revisão compara o vínculo completo. O cálculo
  do material de índice e a política de resolução de ações recebem o
  vínculo explicitamente. Atividade e fases usam a identidade do projeto
  sem reter Store no callback que resolve essa identidade.
- closeoutContext preserva os ancestrais ao descartar o diagnóstico.
  O relógio e a travessia de verificação permanecem em reviewContext.

Passaram a compilação, go vet ./... e 23 testes com -race. Dos 231
testes comuns, 229 passaram na primeira execução. A montagem de
/tmp/.git levou TestAFailedJournalLookupIsReported a tratar um diretório
temporário como repositório. O mesmo teste passou com TMPDIR=/var/tmp.
TestFederationHelperWrites reproduziu os mesmos 18 apontamentos em 12
combinações de função e operação da passagem anterior. A regra de
detecção permaneceu intacta.

A comparação local com d49f7c4f4 cobriu 123 casos CLI e 234 MCP,
incluindo recusas. Foram excluídos evaluated_at e observed_at dos
relatórios MCP pertinentes. A listagem de specs, os oito arquivos de
índice, a selagem em fixture (7.615 bytes) e os três briefs coincidiram
byte a byte. Attention manteve as 1.244 obrigações após excluir horários
e durações.

Discover atualizou a análise local. Integrate ainda aponta três rotas
sem consumidor observado (/healthz, /mcp e /admin/refresh). Tech-debt
registrou quatro itens sem cobertura e duas fontes ilegíveis. A suíte
integral e a comparação no pose-dist continuam pendentes. R2 continua
parcial. A verificação sintática não acompanha valores repassados por
campos, aliases ou cadeias de chamadas.

### Vigésima oitava passagem exclusiva pela 14.12 em 2026-12-29

Desde fc5fe1344, Store continua sem métodos de produção e com quatro
campos além de Root e FS. A mudança elimina quatro campos diretos de
tipo Store dos coordenadores. governanceReadViewRoot perdeu store,
governanceReadViewOperation perdeu baseStore e reviewOperationView
perdeu coordinatorStore e scopeBase.

A retomada de uma leitura recebe arquivos, orçamento de inventário,
contador de acertos, relógio, observador e ancestrais de fechamento.
A raiz e a autorização vêm do consumidor original ou do cálculo isolado
do material de índice. Uma visão comum não pode iniciar escopos. Cada
escopo inicia sua própria captura e compartilha a validação das entradas
de índice com o coordenador. O teste de arquitetura cobre também
ponteiros e coleções diretas nos tipos examinados.

A auditoria das raízes deixou de capturar Store. O leitor de revisão
usa specFileSource para as varreduras e a releitura dos corpos não
registra um segundo consumo. IndexReader registra o uso da geração e
avalia a atualidade dos fatos diretamente. O observador intermediário e
a construção recursiva de leitores saíram da composição.

Passaram a compilação, go vet ./..., 29 testes com -race e 214 dos
215 testes comuns, incluindo o catálogo de 50 mil specs e o censo
opcional executado separadamente. TestFederationHelperWrites manteve os
18 apontamentos em 12 combinações da passagem anterior.

O primeiro censo registrou mudanças concorrentes e excedeu o prazo.
Repetido sem edições concorrentes, registrou 913 escopos e 3.841
relações. Ainda há perdas de cobertura em followup-coverage (2),
missing-identity (2), reference-cycle (66), remote-unavailable (11)
e unknown-producer (3). O teste aprovado não garante cobertura integral.

A comparação com fc5fe1344 cobriu 123 casos CLI e 234 MCP. Foram
excluídos evaluated_at e observed_at dos relatórios MCP pertinentes.
A listagem de specs, os oito arquivos de índice, a selagem em fixture
(7.615 bytes) e os três briefs coincidiram byte a byte. Attention manteve
as 1.244 obrigações após excluir horários e durações.

O mapa Roots.governanceStores continua responsável por devolver os
vínculos sob guarda nas escritas entre projetos. Sua revisão exige
preservar a identidade de cada guarda. R2 permanece parcial para os
repasses indiretos fora dos leitores examinados. Faltam a suíte integral
e a qualificação em pose-dist. Discover atualizou a análise. Integrate
aponta /healthz, /mcp e /admin/refresh sem consumidor observado. Tech-debt
aponta quatro itens sem cobertura e duas fontes ilegíveis.

### Vigésima nona passagem exclusiva pela 14.12 em 2026-12-29

Desde 18dba86a6, Store mantém zero métodos de produção e quatro campos
além de Root e FS. Roots.governanceStores foi substituído por um mapa
de vínculos de escrita por projeto. Cada vínculo preserva a raiz, a
identidade e o resolvedor do projeto e os dados de continuidade da
operação, inclusive os arquivos que carregam a guarda original.
StoreFor recompõe uma cópia sem reutilizar o catálogo, a geração de
índices, a travessia de verificação ou o diagnóstico de outro consumidor.

A aquisição e a reutilização de uma guarda compartilham a composição
do resolvedor e o roteamento por raiz. A seleção continua limitada pela
autorização anterior. O caminho de transferência exige arquivos nativos,
autorização explícita de escrita e permissão do resolvedor. Desvincular
uma leitura mantém a identidade da guarda e o estado de liberação.

Os testes cobrem os projetos local e remoto, a recusa de expansão,
a restrição da seleção aninhada sem alterar a externa, a saída por erro,
o uso após liberação, a remoção da visão de leitura e as duas verificações
de autorização de transferências. O teste de arquitetura inclui Roots,
guardedProject e os tipos de roteamento de arquivos.

Passaram a compilação, go vet ./..., 37 testes com -race e 150 dos
151 testes comuns. TestFederationHelperWrites reproduziu os mesmos 18
apontamentos em 12 combinações de função e operação de arquivo da
passagem anterior. A regra de detecção permaneceu intacta.

A comparação com 18dba86a6 cobriu 123 casos CLI e 234 MCP. Foram
excluídos evaluated_at e observed_at dos relatórios MCP pertinentes.
A listagem de specs, os oito arquivos de índice, a selagem em fixture
(7.615 bytes) e os três briefs coincidiram byte a byte. Attention manteve
as 1.244 obrigações após excluir horários e durações.

R2 continua parcial. Ainda há mapas locais de Store na análise de
impactos e na execução das transferências, além da aceitação federada.
A suíte integral e a comparação no pose-dist continuam pendentes.
Discover atualizou a análise. Integrate apontou /healthz, /mcp e
/admin/refresh sem consumidor observado. Tech-debt registrou quatro
itens sem cobertura e duas fontes ilegíveis.

### Trigésima passagem exclusiva pela 14.12 em 2026-12-29

Desde 652e9c748, Store mantém zero métodos e quatro campos adicionais.
As 11 ocorrências de map[string]Store em quatro arquivos de produção
de internal/pose foram eliminadas. TestStoreProjectMaps percorre a AST
e rejeita mapas com valores diretos Store ou `*Store`, inclusive em
funções locais e arquivos específicos de plataforma.

A prévia e a revalidação dos impactos usam o catálogo de cada projeto.
O inventário consultado pode ser maior que o conjunto autorizado para
escrita. A aplicação e a retomada reservam a invalidação de ações à
origem e só travam os projetos afetados. Os testes verificam a recusa
de chaves trocadas, raízes divergentes, cobertura parcial, guardas
independentes e reuso após liberação.

A aceitação federada usa o mesmo catálogo para localizar o artefato
no histórico e conferir seu conteúdo na revisão selecionada. A checagem
de propriedade recebe a raiz e a listagem de roadmaps. Falhas de leitura
continuam bloqueando a aceitação por projeto, inclusive no coordenador.

Passaram a compilação, go vet ./..., os 40 testes com -race e 148
dos 149 testes comuns distintos selecionados. TestFederationHelperWrites
repetiu os 18 apontamentos em 12 combinações de função e operação da
passagem anterior. A regra permaneceu intacta.

A comparação com 652e9c748 cobriu 123 casos CLI e 234 MCP. Foram
excluídos evaluated_at e observed_at dos relatórios MCP pertinentes.
A listagem de specs, os oito arquivos de índice, a selagem em fixture
(7.615 bytes) e os três briefs coincidiram byte a byte. Attention manteve
as 1.244 obrigações após excluir horários e durações.

R2 continua parcial. Restam repasses por aliases e cadeias de chamadas.
A geração de provas federadas ainda combina fechamento, verificação
e entrega a partir de Store. A suíte integral e a comparação no pose-dist
continuam pendentes. Integrate apontou /healthz, /mcp e /admin/refresh
sem consumidor observado. Tech-debt registrou quatro itens sem cobertura
e duas fontes ilegíveis.

### Trigésima primeira passagem exclusiva pela 14.12 em 2026-12-29

Desde 2a51ff618, Store mantém zero métodos e quatro campos adicionais.
No código de produção de internal/pose, as 18 ocorrências de []Store
caíram para três. As três pertencem ao adaptador público
WithGovernanceWriteGuard. TestStoreProjectMaps também verifica fatias e
arrays e limita a exceção às três fatias desse adaptador.

O leitor da prova federada recebe a raiz e as consultas de fechamento,
verificação de bundle, declaração selada e spec. O cache continua por
operação, produtor, raiz, identidade completa e revisão fixada. A
projeção de obrigações prepara os arquivos auditados e o resolvedor de
cada produtor antes do paralelismo. Cada execução abre seu próprio
catálogo local e preserva a geração de índice da projeção.

A aquisição das guardas usa vínculos de projeto. Entradas repetidas
da mesma raiz e identidade preservam a ordem e os arquivos de cada
entrada e compartilham a trava física. A aquisição individual recusa
reentrada. As migrações da CLI, a inicialização de delegação e a
preparação de configuração usam essa operação sem montar coleções.

O lote ampliado anterior à migração das quatro chamadas na CLI
passou nos 228 testes. Na versão final passaram a compilação, go vet
./..., os 47 testes com -race, 58 testes dirigidos e 21 de provas e
obrigações. Nos pacotes federation, specs e index passaram 23 de 24.
TestFederationHelperWrites repetiu os mesmos 18 apontamentos em 12
combinações da passagem anterior. A regra permaneceu intacta. No total
das rodadas, passaram 265 de 266 testes comuns distintos.

A comparação com 2a51ff618 cobriu 123 casos CLI e 234 MCP. Foram
excluídos evaluated_at e observed_at dos relatórios MCP pertinentes.
A listagem de specs, os oito arquivos de índice, a selagem em fixture
(7.615 bytes) e os três briefs coincidiram byte a byte. Attention manteve
as 1.244 obrigações após excluir horários e durações.

R2 continua parcial. Há repasses indiretos por callbacks e funções
que recompõem Store para consultar capacidades. A suíte integral e a
comparação no pose-dist continuam pendentes. Integrate apontou /healthz,
/mcp e /admin/refresh sem consumidor observado. Tech-debt registrou
quatro itens sem cobertura e duas fontes ilegíveis.

### Trigésima segunda passagem exclusiva pela 14.12 em 2026-12-29

Desde 26059dad5, Store mantém zero métodos e quatro campos adicionais.
Os 12 produtores de obrigações usam callbacks sem parâmetros. Premissas
e achados recebem apenas a visão de arquivos correspondente e os dados
da consulta. A projeção de ações e as restrições de escrita usam
actionProjection. A etapa de fechamento ainda abre uma visão de revisão
e junta a verificação dos marcos antes de auditar os arquivos.

A revisão dos campos preservou quatro responsabilidades distintas.
Federation restringe a seleção de projetos. capture separa o orçamento
compartilhado dos catálogos próprios da leitura. review preserva o
relógio e reinicia a travessia. closeout preserva a cadeia de dependências
e descarta os diagnósticos. TestObligationProducerContextLifetimes
verifica as transições sem alterar o contexto do chamador. A verificação
por AST restringe nomes e tipos além da contagem. A retirada de
obligationFiles deixa GuardedFiles como única exceção na verificação
de parâmetros usados apenas para obter raiz e arquivos.

Passaram a compilação, go vet ./..., os 16 testes com -race e 132 dos
133 testes comuns executados. TestFederationHelperWrites repetiu os
mesmos 18 apontamentos em 12 combinações da passagem anterior.
TestAttentionHarne8 foi pulado por falta do corpus específico.

A comparação com 26059dad5 cobriu 123 casos CLI e 234 MCP, excluindo
evaluated_at e observed_at dos relatórios MCP pertinentes. A listagem
de specs, os oito arquivos de índice, a selagem em fixture (7.615 bytes)
e os três briefs coincidiram byte a byte. Attention manteve as 1.244
obrigações locais após excluir horários e durações.

R2 continua parcial. Os callbacks internos das visões de revisão e de
diagnóstico ainda recebem Store. A suíte integral e a comparação no
pose-dist permanecem pendentes. Integrate apontou /healthz, /mcp e
/admin/refresh sem consumidor observado. Tech-debt registrou quatro
itens sem cobertura e duas fontes ilegíveis.

### Trigésima terceira passagem exclusiva pela 14.12 em 2026-12-29

Desde b027eccb6, Store mantém zero métodos e quatro campos adicionais.
Em review_write_scope.go, review_operation_view.go e
governance_read_view_capture.go, as ocorrências de tipos de função
e funções anônimas com Store como primeiro parâmetro caíram de 22
para nove. As assinaturas públicas foram preservadas.

A selagem, a atestação e a conclusão recebem serviços vinculados ao
projeto protegido. A selagem usa a mesma conferência dos projetos antes
e depois da aquisição das travas. O teste de conclusão verifica o vínculo
da guarda aos arquivos e sua liberação após erro.

O catálogo de revisão executa um callback sem argumentos. A vinculação
limpa o catálogo anterior e a travessia de verificação sem alterar o
chamador. Um teste interrompe o callback com panic e verifica se o catálogo
foi encerrado. A captura de governança separa a execução da auditoria.
Uma mudança permite uma única repetição após sucesso. O teste de índice
confere a renovação da geração na segunda tentativa e a preservação dos
dois erros quando o callback falha e os arquivos também mudam.

Passaram a compilação, go vet ./..., 33 testes com -race e 133 dos
134 testes comuns, incluindo TestSpecCatalogueFiftyThousand executado
separadamente com POSE_CATALOGUE_SCALE=1. TestFederationHelperWrites
repetiu os mesmos 18 apontamentos em 12 combinações da passagem anterior.

A comparação com b027eccb6 cobriu 123 casos CLI e 234 MCP, excluindo
evaluated_at e observed_at dos relatórios MCP pertinentes. A listagem
de specs, os oito arquivos de índice, a selagem em fixture (7.615 bytes)
e os três briefs coincidiram byte a byte. Attention manteve as 1.244
obrigações locais após excluir horários e durações.

R2 continua parcial. A adaptação das APIs públicas ainda usa Store
e há repasses internos em material de índice e fechamento. A suíte
integral e a comparação no pose-dist continuam pendentes. Integrate
apontou /healthz, /mcp e /admin/refresh sem consumidor observado.
Tech-debt registrou quatro itens sem cobertura e duas fontes ilegíveis.

### Frentes 11 a 13

- 11.07. O diário de atividades recusa aliases físicos detectáveis antes
  da rotação e reconfere o descritor antes da escrita. Faltam produtores
  adicionais e contagem de vínculos em Windows.
- 11.08. Quatro dos 222 itens (77.148 bytes) foram classificados como
  relatórios legados de revisão. Continuam protegidos. Restam 218 itens
  inconclusivos. Não promover arquivos auxiliares sem vínculo comprovado.
- 12.01. SealedRunInventory liga testemunho, registro, transcrição e selos
  locais. A cópia e a restauração exigiram autorização dos cinco objetos.
  Sessões, tarefas e referências externas continuam fora do contrato.
- 12.06. Saída 74 em processos independentes de ambos os lados da remoção.
  Duas repetições conservaram o recibo e permitiram restaurar o checkpoint.
  Outros provedores ainda precisam de regras próprias de recuperação.
- 12.08. Uma travessia manual mede idade e bytes. Leitura incompleta mantém
  a árvore. A remoção reconfere sob trava. Faltam outros caches e limites
  para E/S bloqueante.
- 13.01. O manifesto selado permite recuperar participação local sem filhos.
  Pré-requisitos, projetos externos e identidades sem prova ficam de fora.
- 13.02. De 6f39abff2 a 3a97c048f observaram-se 19/91 implementações no
  projeto, 0/13 no roadmap de capacidades e 0/13 no marco thin-adapters.
  Nenhuma aceitação observada. Trocar membros sem mudar a quantidade
  preserva a coorte histórica no teste. Faltam observações de aceitação.
- 13.04. TestQueueDispatchProcess disputa a reserva entre dois processos,
  interrompe um deles após o vínculo e antes de publicar a tentativa e
  verifica a ausência de nova publicação antes da expiração. Cinco rodadas
  com NextWorkDispatchClaim, incluindo cobertura de múltiplos projetos.
  Falta qualificar operadores e despachos reais.

### Attention

Reprodução em Linux com Go 1.27.5 e GOMAXPROCS=4. Compilar os dois
binários em pose-mcp com `go build -o "$binario" ./cmd/pose`. No mesmo
clone comum limpo em 3a97c048f, alternar base, candidata 8a1539731,
candidata e base. Usar arquivos novos fora do clone para cada rodada.

```bash
time GIT_TRACE2_EVENT="$trace" "$binario" state --attention --json > "$saida"
jq -s '[.[] | select(.event=="start")] | length' "$trace"
```

| Rodada | Processos Git | Verificações de HEAD | Tempo total |
| --- | ---: | ---: | ---: |
| Base 1 | 6.411 | 527 | 46,878 s |
| Candidata 1 | 5.264 | 525 | 40,451 s |
| Candidata 2 | 5.267 | 527 | 41,376 s |
| Base 2 | 6.411 | 527 | 37,395 s |

As 1.244 obrigações coincidiram ao excluir condition_timing. As demais
diferenças foram snapshot.generated_at, attention.condition_timings e
producer_seconds. As consultas históricas a .pose/project.json caíram
de 868 para 296 por leitura. O cache é local à verificação de release
e guarda apenas sucessos com SHA completo. HEAD continua móvel.
Em worktree vinculado, 7.866 → 6.722 processos, com 1.456 leituras
de profundidade e 527 verificações de HEAD. A medição teve carga
concorrente. O corpus pose-dist não permite inferir o tempo no Harne8
nem concluir que a meta de latência foi cumprida.

### Qualificação e intermitência

A primeira bateria em lotes iniciou após a extração de Store e atravessou
edições posteriores. Por pacote e nome de teste de nível superior, houve
4.982 aprovações, 17 saltos e 98 falhas. Repetir as falhas na base reproduziu
96. Na candidata, as 98 repetições deixaram 94 falhas, todas reproduzidas
na base (75 cli, 12 pose, seis scaffold, uma version). As quatro que
passaram foram TestEngineStartsGitOnlyThroughTheRawReader,
TestEveryPackageThatRunsGitIsIsolated, TestOnlyTheSigningGateIsReadFromLivePolicy
e TestTheChangeTimeBuildsOnA32BitLinux. A suíte completa continua vermelha.
Há recusas por diretórios sem confiança, divergências de documentação,
composição e o conflito de espelhamento em
TestProductionFilesImportNoSiblingInternalPackage. Casos lentos sob carga
incluíram TestLegacyCoordinatedMatchingFollowsLineage (52,03 s),
TestEveryGateOnTheMachineChannelPrintsOneDocument (49,68 s) e
TestCloseoutReviewPolicyRoundTen (48,27 s).

Na candidata passaram build, `go vet ./...`, compilação de todos os
testes com `go test ./... -run '^$'`, 38 testes focados e
`go test -race ./internal/{core,delegation,federation,index,release,settings,specs,validate}`.
Esses recortes não substituem a matriz completa de validação.

MCP em stdio respondeu ao ping e encerrou após SIGTERM com stdin aberto
em 360 processos, seis simultâneos, sem grupo remanescente detectado.
O maior tempo de saída observado foi 71,6 ms. No teste de execução
delegada sob carga, TestToolsCall_ActionFulfil passou 27/30 vezes e
TestRunProvenanceMCPReadsCurrentMachineProof passou 28/30. Uma segunda
bateria com carga parcial teve uma falha de proveniência em 60 casos.
Um diagnóstico temporário em Linux encontrou um processo sleep do mesmo
usuário cujo environ retornou permission denied. Não foi possível comprovar
a origem. O motor mantém a recusa quando não consegue confirmar a saída.

Sem as demais baterias concorrentes, os dois testes passaram 60/60 com
`go test -count=30 ./internal/mcpserver -run '^Test(ToolsCall_ActionFulfil|RunProvenanceMCPReadsCurrentMachineProof)$'`.
A intermitência sob carga permanece aberta.

## Next checks

1. Executar a matriz registrada em checkout confiável, resolver a evidência
   de integração da 14.01 e conferir a geração do SHA efetivamente revisado.
2. Examinar o cálculo isolado de material de índice, a leitura de
   fechamento sob governança e a reutilização de diagnósticos de
   fechamento. Manter zero métodos e conferir a paridade no pose-dist.
3. Reproduzir as falhas em ambiente com diretórios confiáveis e isolar o
   ensaio de processos por usuário. Conferir os consumidores das três rotas.
4. Separar custos de HEAD e profundidade dos demais produtores no Harne8.
   Preservar a invalidação diante de mudanças no repositório.

## Risks

Nenhuma spec foi considerada pronta para fechamento automático. Permanecem
as dependências de cgroup v2 gravável e delegado, Windows e macOS nativos,
decisões de armazenamento e arquivo, autorizações externas, operadores,
revisões independentes e ambientes de produção. Não descartar material
inconclusivo nem transportar uma geração produzida para outro commit.

## Next owner

@pose-maintainers coordena a revisão independente e a nova qualificação.

## References

- knowledge:pose-continuation-12
- knowledge:pose-continuation-11
- spec:pose-store-facade-retired
- spec:pose-capability-package-pilot-settings
- spec:pose-attention-read-under-a-second
