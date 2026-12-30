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

## Next checks

1. Executar a matriz de validação no ambiente de integração, com diretórios
   privados e todos os ancestrais pertencentes ao usuário ou a root.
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
