---
type: handoff
slug: pose-continuation-14
owner: @pose-maintainers
sensitivity: public-internal
created_at: 2026-12-30
last_reviewed_at: 2026-12-30
expires_at: 2027-01-29
source_refs:
  spec: "spec:pose-store-facade-retired"
  workflow: .pose/governance/workflows/feature.md
  commands:
    - "pose specs --json"
    - "pose state --attention --json"
    - "pose assess integrate --no-persist"
    - "pose assess tech-debt --no-persist"
  external_sources: []
---

# Continuidade 14 da modularização

## Context

Trabalho exclusivo na 14.12. O PR 241 entrou na main em
`8514adb5bae17b42fc173837b0bdcd658320a717`. A branch
`dev/pose-continuation-14` parte desse merge. A autoridade consultada foi
`xref:proj.pose-dist/spec:pose-store-facade-retired`. O corpus histórico é
um checkout limpo de `3a97c048fc747f55d4a4cb5aaa5bf3d77cc053be`.
A spec permanece em andamento e as provas históricas estão intactas.

## Current state

### Mudanças por grupo

| Grupo | Responsabilidade | Resultado |
| --- | --- | --- |
| A | Material federado de índice | A origem informa raiz, arquivos e construção. O cache revalida a autorização e reproduz as leituras antes de reutilizar o digest. |
| B | Revisão e fechamento | Cada tentativa vincula seus leitores à visão capturada. Uma mudança descarta a primeira tentativa e permite uma repetição. |
| C | Diagnóstico de fechamento | O leitor é vinculado depois de escolher o relógio e o cache da consulta. Autorizações dinâmicas continuam sem reutilização. |
| D | Guardas de domínio | A guarda cria o serviço após a aquisição ou validação da autorização. O teste cobre reentrada, outra raiz e guarda liberada. |
| E | Ações e reserva | Diário, seleção, prévia e início usam dependências vinculadas sob guarda. A reserva permanece recuperável se o início falhar. |
| F | Recuperação de checkpoints | A recuperação utiliza o serviço autorizado durante a nova prévia, a quarentena e a remoção verificada. |
| G | Revisão na CLI | Lotes, aprovações, conclusões e planos recebem leitores, verificadores ou escritores específicos. |
| H | Outros adaptadores | Delegação, ações, avaliação e publicação de índices recebem os dados necessários. A rota guarda a raiz. |
| I | Construção indireta | A leitura do arquivo de avaliação dispensa o resolvedor de evidência. A paginação MCP recebe a raiz e o leitor de geração. |
| J | Proteção arquitetural | A AST percorre os subpacotes de internal, incluindo arquivos de outras plataformas. Verifica aliases, cópias locais, campos, coleções, repasses para um serviço e imports dos domínios. |
| K | Qualificação | Comparação funcional e de alocações nas três versões. A selagem usa somente cópias de uma fixture sintética. |

### Inventário de produção

| Indicador por AST | Antes do PR 241 | Merge 241 | Candidata |
| --- | ---: | ---: | ---: |
| Métodos de Store | 763 | 0 | 0 |
| Declarações com parâmetro Store em pose | 69 | 172 | 173 |
| Declarações com parâmetro Store em cli | 85 | 65 | 29 |
| Declarações com parâmetro Store em mcpserver | 4 | 3 | 2 |
| Funções literais com parâmetro Store em pose | 67 | 23 | 10 |
| Funções literais com parâmetro Store em cli | 11 | 11 | 11 |

A contagem separa receptores, parâmetros diretos e funções literais.
Uma declaração conta uma vez mesmo se tiver vários parâmetros desse tipo.
A composição dos serviços explica o acréscimo líquido de uma declaração
em pose desde o merge. A exceção de três usos de `[]Store` fica restrita
ao adaptador público da guarda. Permanecem Federation, capture, review e
closeout além de Root e FS.

### Equivalência e custo

Em cada confronto com a candidata, 123 casos CLI coincidiram em código
de saída, stdout e stderr. Nas 234 chamadas MCP, os relatórios com horários
variáveis foram comparados após retirar evaluated_at ou observed_at e
serializar novamente as respostas afetadas. Os casos incluem recusas e
entradas incompletas. Os oito índices de fixture, os arquivos gerados pela
selagem, o JSON do bundle (7.615 bytes) e três briefs coincidiram em bytes.
A listagem de specs no corpus histórico coincidiu em bytes. Attention
manteve as 1.244 obrigações após excluir producer_seconds,
attention.condition_timings, snapshot.generated_at e condition_timing de
cada obrigação.

No microbenchmark de criação e busca no catálogo de uma spec, três séries
de 200 operações com GOMAXPROCS=4 deram 214, 231 e 231 alocações por operação
na versão histórica, no merge e na candidata. As medianas de bytes por
operação foram 19.902, 19.856 e 19.956. Attention levou respectivamente
67,245 s, 94,064 s e 179,229 s em execuções individuais com cargas
concorrentes diferentes. Esses tempos não isolam o custo da mudança.

Uma segunda medição no mesmo checkout registrou eventos start do Git
com GIT_TRACE2_EVENT. A ordem alternada reduz o efeito de aquecimento.

| Execução | Segundos | Processos Git | rev-parse --verify HEAD |
| --- | ---: | ---: | ---: |
| Main 1 | 60,143 | 5.264 | 525 |
| Candidata 1 | 57,163 | 5.264 | 525 |
| Candidata 2 | 51,402 | 5.261 | 523 |
| Main 2 | 51,640 | 5.272 | 525 |

As quatro respostas normalizadas coincidiram com a referência histórica.
A amostra é pequena e não permite concluir que houve ganho de desempenho.

### Testes

Passaram a compilação da CLI, go vet ./... e 93 testes com -race
(65 em pose, 22 em cli e seis em mcpserver). O lote ampliado teve
115 aprovações e 12 falhas. As 12 ocorreram também na base. Dez são de
delegação. Com XDG_STATE_HOME privado em /workspace, a verificação de
ancestrais ainda recusou /, de UID 65534. O teste de efeitos em federação
repetiu os 18 apontamentos da base. A verificação de espelhamento de pose
repetiu os mesmos 65 imports de pacotes irmãos. As regras foram preservadas.

A suíte completa do módulo, com go test -count=1 -p 3 -timeout 45m
-json ./..., foi iniciada durante as extrações, antes da última rodada
dos adaptadores e dos novos testes arquiteturais. Tanto essa execução
quanto a cópia limpa do merge registraram 5.072 aprovações, 95 falhas
e 17 saltos. Os três conjuntos coincidiram por pacote e teste de nível
superior. As 95 falhas são 75 de cli, 12 de pose, seis de scaffold, uma
de version e uma de federation. A repetição por nome na candidata final
e no merge reproduziu as 95 nas duas versões. A suíte permanece vermelha.

A repetição integral de cli e mcpserver com as últimas mudanças de produção
registrou 2.287 aprovações, 76 falhas e dez saltos. A única falha adicional
foi TestMCPBoundReadParity/pose_usage. A CLI gerou o relatório às 11h59min48s
UTC e o MCP às 11h59min49s. O teste agora exige que cada generated_at
esteja em UTC, com precisão de segundos, dentro da janela da respectiva
chamada. Os demais campos continuam sujeitos à igualdade completa.
Após a correção apenas no teste, passaram 150 repetições do caso,
três execuções completas de TestMCPBoundReadParity com -race e go vet ./...
Não houve nova execução de toda a suíte depois dessa correção.

O integrate encontrou três contratos sem consumidor observado entre
72 avaliados, dos quais 69 ativos. São /healthz, /mcp e /admin/refresh.
O tech-debt apontou quatro itens sem cobertura e duas fontes ilegíveis.
O discover atualizou a leitura local. Os arquivos derivados ficaram fora
do conjunto de alterações.

### Correções posteriores a cc783158f

A repetição controlada usou Linux com os ancestrais do sistema pertencentes
a root e TMPDIR=/var/tmp, sem entrada .git nos ancestrais dos temporários.
A amostra é o mesmo conjunto de 95 pares de pacote e teste da execução
anterior, sem exclusões ou saltos.

| Resultado | Merge 8514adb5b | Candidata |
| --- | ---: | ---: |
| Aprovações | 66 | 94 |
| Falhas | 29 | 1 |

Os 66 casos comuns passam na base com esse ambiente. Os outros 28 passaram
após a correção de código, de documentos e de testes. Nenhuma guarda de
propriedade dos diretórios foi relaxada. Uma execução com uma entrada
.git vazia em /tmp reproduziu a falha do cenário fora de repositório em
TestAFailedJournalLookupIsReported.

- A leitura de configurações não recebe bloqueio, criação ou publicação.
  O teste de federação distingue a abertura confinada de leitura e rejeita
  flags de escrita. Um teste verifica que ler um projeto vazio não cria
  diretórios. Os nomes históricos conservam a grafia dos componentes.
- A matriz voltou a interpretar mutationTest e inclui o pacote validate nos
  testes de seleção. O catálogo de comandos, os manuais, a referência de
  configurações e a composição acompanham a superfície real da CLI.
- A conferência de atributos externos recusa reuso antes de três consultas
  Git dispensáveis. O teste com blob ausente exige recusa da reconstrução
  e preservação do descritor e do digest anteriores. A fixture de revisão
  injeta divergência no checkout privado e confirma a recusa antes do uso.
- A comparação com o merge repetiu os casos de CLI e MCP, oito índices,
  1.244 obrigações de Attention, uma selagem e três briefs. Build, vet e
  65 testes com o detector de corridas passaram. Os tempos sob carga não
  constituem uma medição isolada de desempenho.

A primeira suíte desta rodada registrou 5.169 aprovações, 17 saltos e
três falhas. Foram registradas as duas páginas de práticas operacionais
no catálogo de declarações públicas e regenerada a página de configurações.
O lote de seis testes que incluiu as três falhas confirmou as duas correções.

A segunda suíte completa, com TMPDIR=/var/tmp, registrou 5.171 aprovações,
17 saltos e duas falhas. O tutorial acionou o aviso de espaço livre do
doctor durante as compilações cruzadas, com 3,7 GiB livres e mínimo de
4 GiB. Após liberar cache de compilação, passaram os cinco capítulos
e o lote cli-2-of-4 com 537 itens selecionados.

A matriz de pose-mcp em modo tolerante registrou 246 aprovações e quatro
falhas em 250 verificações. Além do lote de CLI, passaram nas repetições
as jornadas de instalação e atualização com POSE_JOURNEYS=1 e a limpeza
dos temporários. Foi revisado o diretório criado com mktemp e sua remoção
no EXIT de tests/release/independent-verify.sh. Apenas seu hash mudou
no arquivo de controle e os dez hashes conferem. O lote test-pose-0
continua pendente pelo espelhamento. As repetições não alteram o resultado
original da matriz e não constituem evidência selada de fechamento.

O teste TestProductionFilesImportNoSiblingInternalPackage protege a cópia
isolada prevista em spec:pose-engine-package-stays-mirrorable. Há 65 imports
de pacotes irmãos no código de produção de pose. Um módulo temporário
reproduziu a falha da cópia isolada. A inclusão de dez pacotes adicionais
e a reescrita de 82 imports no conjunto permitiram compilar em Linux,
mas alteram a cópia byte a byte exigida pelo Harne8. O protótipo ficou
fora do produto. O teste original e o consumidor foram preservados.

O integrate manteve as três lacunas anteriores. Os dois alertas do
tech-debt decorrem de itens wont-do sem descrição depois do marcador
nas specs encerradas pose-instance-engine-version-tracking e
pose-knowledge-durable-reference-type. Ambas passam no lint estrito.
Os registros originais permanecem intactos.

### Espelhamento modular do Harne8

A spec pose-modular-engine-mirror registra a evolução da regra de pacote
único. No commit 6f52b8b9a o consumidor pode montar um módulo local com
a identidade original de pose-mcp. O pacote pose fica na raiz e as dez
dependências ficam em internal. Os 400 arquivos de produção preservam
os bytes originais depois do cabeçalho já usado pelo sincronizador.
Nenhum import é reescrito. Store permanece sem métodos.

No Harne8, o teste de paridade executou as suítes dos 11 pacotes com
sobreposição dos fontes espelhados. Os 12 controles negativos passaram.
A cópia do Harness com as fixtures de contracts compilou sem pose-dist,
com a rede de módulos desativada. O vet passou. A suíte registrou 107
aprovações e quatro saltos com CODEX_HOME removido do ambiente de teste.
Em instância nova, a verificação real de governança aceitou o digest
obtido por MCP e recusou uma edição posterior ao início da spec.

A verificação histórica do Harne8 continua bloqueada. A reconstrução do
índice federado depende da geração do motor. Em cópia descartável a
geração do motor recusou o digest publicado show/3 da spec
pose-clean-activation-evidence. Não houve publicação de índices ou
alteração de provas. A adoção exige revisão coordenada nos dois repositórios.

## Next checks

1. Qualificar a renderização histórica show/3, verificar os índices e
   repetir o teste de governança no Harne8 histórico. Repetir a matriz
   com temporários fora de Git, ancestrais confiáveis e espaço suficiente
   durante as compilações cruzadas.
2. Comparar o corpus de produção autorizado, incluindo os cenários de sucesso
   que as recusas de delegação não exercitaram. Repetir as medições de
   Attention em condições controladas, alternando a ordem dos binários.
3. Revisar os construtores que coordenam vários domínios e as cinco
   dependências declaradas pela spec antes de propor fechamento.

## Risks

A verificação é sintática e não prova o fluxo de todos os valores por
interfaces, retornos e closures. Um callback que recebe a visão ou a
guarda pública precisa construir o serviço depois do vínculo. Antecipar a
construção pode usar arquivos sem a proteção da operação. A equivalência
em fixtures não qualifica a totalidade dos dados de produção.

## Next owner

Mantenedores de POSE e revisão independente da 14.12.

## References

- spec:pose-store-facade-retired
- knowledge:pose-continuation-13
- pose-mcp/internal/pose/store_surface_test.go
- pose-mcp/internal/pose/governance_write_guard_test.go
