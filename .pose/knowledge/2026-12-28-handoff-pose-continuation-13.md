---
type: handoff
slug: pose-continuation-13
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
| 14.12 | 763 → 636 métodos de Store. As 127 extrações usam dependências explícitas. TestStoreMethodBudget cobre todas as plataformas pelo AST. | Migrar os casos de uso públicos e os fluxos que ainda dependem de Store. O teto de 636 impede crescimento silencioso. |
| 14.06 | Orçamento de continuação entre tarefas e revisões. TestContinuationBudgetAcrossAgents cobre a origem e a substituição. | Execução, persistência, recuperação e adaptadores ainda divididos com pose. |
| 14.07 | RewriteTransferReferences unifica prévia e recuperação. TestTransferReferenceFields cobre as referências. | Transferir as demais escritas, catálogo e efeitos da transação. |
| 14.10 | CLI usa ResolveJobs e BindMaterial. TestRunMaterialWitness e recortes de reutilização passaram. | Completar execução e persistência no pacote e conferir consumidores MCP. |
| 14.11 | TestActionOpenHTTPCLI confere mutação, efeitos e recusa sem gravação. Testes das rotas passaram duas vezes. | Ampliar a matriz de comandos e erros. O inventário de integração continua em 69/72, sem consumidor observado para /healthz, /mcp e /admin/refresh. |
| 14.04 | TestCollectorOnePass preserva a ordem de origem e recusa resultados parciais. | Qualificar gerações em snapshots federados e resolver achados de entrega. |
| 14.08 | TestReadJournalInterruptedPublication cobre lacunas, corrupção e cauda incompleta do diário. | Preparação, publicação e recuperação integral com fixtures. |
| 14.09 | TestRevisionScope exercita resolução de raízes e dependências aninhadas. | Isolar os demais efeitos e a coordenação entre projetos. |
| 14.13 | Cinco testes de settings em paralelo, quatro rodadas focadas. | Migrar os testes ainda dependentes do processo global. |
| 14.02 | TestCoreDirection e auditoria dos executores em delegation e validate, com isolamento Git. | Conciliar o teste antigo de espelhamento com os imports entre pacotes. A regra antiga permaneceu ativa. |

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
`go test -count=30 ./internal/mcpserver -run '^Test(ToolsCall_ActionFulfil|RunProvenanceMCPReadsCurrentMachineProof)

## Next checks

1. Executar a matriz registrada em checkout confiável, resolver a evidência
   de integração da 14.01 e conferir a geração do SHA efetivamente revisado.
2. Concentrar a próxima extração em execução, persistência e recuperação
   de delegações. Comparar bytes de briefs, índices, CLI e MCP antes de
   retirar métodos públicos. A meta de 600 não justifica wrappers artificiais.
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
`.
A intermitência sob carga permanece aberta.

## Next checks

1. Executar a matriz registrada em checkout confiável, resolver a evidência
   de integração da 14.01 e conferir a geração do SHA efetivamente revisado.
2. Concentrar a próxima extração em execução, persistência e recuperação
   de delegações. Comparar bytes de briefs, índices, CLI e MCP antes de
   retirar métodos públicos. A meta de 600 não justifica wrappers artificiais.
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
