# Revisão independente do planejamento: arquivamento e escala de insumos POSE

**Conclusão: changes-requested.**

A arquitetura proposta é boa e atende à intenção do maintainer. Ela separa visibilidade de armazenamento e põe catálogo e projeção antes do arquivo físico. A pasta física continua sendo objetivo explícito (`ADR:76-77`, `report:169-171`), e não fica reduzida a um filtro. A exceção para gates e federação está explícita e justificada (`report:186-188`, discovery `R4`/`R6`). O relatório também é honesto sobre o que mediu: trata timeouts como observação censurada, separa o exit 0 do processo MCP de `isError=true` e não promete O(1).

O planejamento ainda não está pronto para o start funcional por quatro motivos:

1. **O inventário de consumidores está incompleto**, e o gate de compatibilidade depende justamente dele.
2. **O binding das gerações e cursores não enxerga a pasta de archive.**
3. **O leitor "autoritativo" usado como referência de equivalência não tem cobertura completa.**
4. **A ordem do close com archive, a atribuição e a classificação do caminho novo não estão decididas.**

Escopo desta revisão: foi feita só leitura, nada foi alterado, e não é attestation nem aprovação de entrega. Não executei lint, testes nem comandos POSE. Conferi código, dados e scripts com leitura e busca. O diff de `closeout_review_policy.go` aparece como 19 inserções no `git diff --stat`, o que bate com o relatório, mas não reli o conteúdo (uma segunda chamada de `git diff` foi negada). Também não consegui ler o repositório Harne8, que fica fora do diretório permitido. Por isso não verifiquei os consumidores Harne8 de forma independente.

---

## Bloqueadores de arquitetura e planejamento

### F1 (high): o inventário de 321 referências não cobre todos os leitores de `.pose/specs`

O relatório diz enumerar "chamadas e scanners" em `internal/pose`, `internal/cli` e `internal/mcpserver` (`report:122-127`). A busca por `"specs"` e `.pose/specs` encontra consumidores diretos que não estão no TSV:

- **`pose/index_generation.go:921-922`**: o binding `specs` é `treeDigest(..., ".pose/specs")`. Ver F2.
- **`pose/delivery_integrity.go:597-617`**: `normalizeSpecPath` só reconhece o prefixo `.pose/specs/`. A identidade das claims e do grafo de delivery-integrity não normaliza `.pose/archive/specs/...`.
- **`cli/insights.go:504`**: `WalkDir` em `.pose/specs`.
- **`cli/recurrence_effect.go:143`**: `os.Stat(.pose/specs/<slug>/spec.md)`. É um gate de registro que hoje já falha para specs flat e falharia para qualquer spec arquivada.
- **`cli/semantic_suggest.go:100`**: caminho nested fixo.
- **`pose/remediation_lineage.go:159`**: um **writer** que cria diretório em `.pose/specs`.
- **Fora do Go:**
  - os scripts `tests/release/compat.sh`, `tests/journeys/install-and-upgrade.sh`, `tests/e2e/review-bundle/run.sh`, `tests/install/run.sh` e `tests/quickstart/first-governed-loop.sh`;
  - os templates em `internal/scaffold/dist/**` (POSE.md, workflows e skills que citam `.pose/specs`).
- **Harne8:** nenhuma linha do TSV menciona Harne8, wrapper, hooks, site ou `.github`. Ainda assim, ADR `:63-66` e archive `R8` condicionam a adoção a "consumidores inventariados, ferramentas externas e os dois projetos".

Esse inventário é o insumo do gate de compatibilidade, então lacunas nele viram perdas silenciosas depois do archive. O aviso de "regenerar antes de implementar" (`report:127`) não resolve o problema, porque o próprio método de busca deixa esses casos de fora.

**Correção:**
- Regenerar o inventário procurando também literais `".pose", "specs"` em `filepath.Join`/`os.Stat`/`WalkDir`, scripts de `tests/`, `scaffold/dist` e consumidores do Harne8 (wrapper, hooks, CI, espelho).
- Acrescentar ao relatório uma seção "cobertura do inventário e método de busca".
- Declarar nos artifacts da spec de archive pelo menos `delivery_integrity.go`, `index_generation.go`, `followups_parse.go`, `spec.go`, `cli/check.go`, `cli/lintspec.go`, `cli/review_closeout.go`, `pose/review_closeout.go`, `insights.go` e `recurrence_effect.go`. Hoje faltam. Ver também F4.

### F2 (high): gerações e cursores não veem mudanças em `.pose/archive/specs`

`IndexInputNames`/`IndexInputBindingIn` (`index_generation.go:910-922`) prendem `specs` a `.pose/specs` apenas. Os cursores MCP assinam tool, projeto, filtros e generation id (`mcpserver/pagination.go:71-107`).

Depois do archive, mover, alterar ou adulterar um arquivo dentro de `.pose/archive/specs` não deixa a geração stale e não invalida um cursor histórico. A discovery `R5` (`discovery:36`) se apoia no "existing cursor and freshness contract", que não enxerga essa árvore. Catálogo `R7` fala em "publish derived persistent catalogues through a verified generation", mas nenhuma spec pede para estender o binding de entrada. A ADR (`:39-40`) e o relatório (`:251`) dizem que é preciso integrar o contrato de gerações, mas sem nomear esse ponto.

**Correção:** acrescentar um requisito na spec de archive (ou de catálogo) para que o binding de specs passe a cobrir as duas árvores e o journal de relocação, com `schemaVersion` novo. Teste negativo: um byte alterado no archive deixa a geração stale e o cursor histórico é recusado.

### F3 (high): o leitor "autoritativo" não tem cobertura completa, e isso contradiz o catálogo `R3`/`R5`

`listSpecs` descarta em silêncio as entradas que não consegue interpretar (`spec.go:378-380`, `continue // one unparseable artifact must not break the listing`) e os diretórios sem artefato reconhecido (`spec.go:361`). O resultado:

- Catálogo `R5` exige a mesma identidade e ambiguidade "as the authoritative reader".
- Catálogo `R3` exige "shall not certify an absent identity from partial coverage".
- O oráculo de equivalência já certifica ausência a partir de cobertura parcial, então as duas exigências não podem valer ao mesmo tempo.

O archive agrava o problema: uma migração interrompida ou um arquivo truncado vira "not found" limpo. O teste exploratório já mostra uma versão disso: `coverage_losses_after=0` (`deterministic-move-semantics.txt:2`).

**Correção:** definir no catálogo a "cobertura do inventário". Toda entrada enumerada e não interpretável vira perda explícita (path, motivo), e nenhum lookup de ausência fica limpo enquanto houver perdas no escopo. Registrar na ADR que isso muda veredito em relação ao comportamento atual e decidir como: perda bloqueante nos gates, aviso na discovery. O oráculo de `R5` passa a ser "leitor antigo + lista de perdas".

### F4 (high): ordem do close com archive, atribuição e classificação ficaram em aberto

Sobre a ordem, `report:190-195` diz que "a ordem exata é parte do contrato a qualificar". Mas a ordem define a arquitetura:

- Onde fica o ponto de durabilidade: a escrita na worktree ou o commit?
- O rename entra no mesmo change set da transição, com `POSE-Spec: <slug>`?

Se o rename entra no change set da spec, `.pose/archive/specs/...` passa a aparecer como caminho observado da spec em `artifact-check`. Esse caminho não é classificado por `reviewBundlePathClass` (`review_bundle.go:1181-1185`, que só reconhece `.pose/specs/`) nem normalizado por `normalizeSpecPath` (F1). Há um conflito adicional:

- `report:201-202` exige change set próprio só para a migração.
- O close automático (archive `R1`) não diz nada sobre o seu próprio rename.

Além disso, o comando close está em `cli/review_closeout.go:1727` e `pose/review_closeout.go`, que não constam nos artifacts de archive (`archive:51-65`). A spec lista `pose/closeout_plan.go`, que é o plano de close, não a transição.

**Correção:** decidir na ADR antes do start. Recomendação:

1. O close conclui como hoje.
2. O archive é uma publicação posterior com journal próprio e change set próprio, identificado por um marcador dedicado em vez do trailer da spec.
3. `.pose/archive/specs/**` ganha classe explícita no sujeito de revisão e normalização em delivery-integrity.

Declarar os arquivos de close e escrever o teste de interrupção para cada fronteira nomeada.

---

## Problemas a corrigir antes do start

### F5 (medium): os nomes das flags misturam visibilidade e armazenamento

`report:180-184` diz que `--include-archived` inclui specs legacy terminais não movidas (`storage.archived=false`). Ou seja, a flag significa "histórico", não "arquivado". Já discovery `R2` (`discovery:33`) diz "include archived specs". `--archived-only` devolve vazio numa instância antes da adoção e omite superseded/abandoned, que são históricas mas nunca se movem (`report:177-178`). A combinação com `--status` só aparece como "Documente" (`discovery:46`).

**Correção:** usar dois eixos.
- Visibilidade: `--history` ou `visibility=active|all|historical`.
- Armazenamento: `--storage=archived|tree`.

Colocar uma matriz normativa na spec cobrindo status × visibilidade × storage, incluindo os erros de conflito e a mensagem de `R3`. Fixar o default público e a serialização no cursor antes do start.

### F6 (medium): frescor dos índices persistentes indefinido e sobreposição com specs já entregues

Catálogo `R4`/`R7` e ledgers `R1`/`R4` propõem índices persistentes, mas não definem como provar que estão frescos. Hoje, no entanto:

- O padrão já entregue em `pose-index-material-is-kept-per-repository-state` (done) só reusa depois de **replay de todo o fecho de leituras** (`R2`/`R3` daquela spec). Isso inclui mudanças sujas, sem mtime.
- `pose-review-ledger-is-read-once-per-operation` (done) já memoiza o ledger dentro da operação. A non-goal daquela spec manda o cache entre operações para a spec de material.
- `pose-federated-source-proof-is-computed-once-per-operation` (done, 2026-11-17) sobrepõe parte do catálogo `R6`.

Nenhuma das três aparece no relatório, na ADR ou nas specs, exceto como `depends_on` do ledger. Se o frescor exige reler todos os bytes, um catálogo persistente economiza parse, mas não leituras. A motivação do índice de ledgers (`ledgers:21`) usa bytes e contagem de arquivos, não o custo medido depois do memo por operação.

**Correção:**
- Tornar a captura por operação o entregável principal do catálogo.
- Deixar o índice persistente opcional, condicionado ao contrato de replay existente, citado como precedente.
- No ledger, exigir uma medição de linha de base com o motor atual (já com o memo) e um ganho alvo entre operações antes do start.
- Declarar a relação com as três specs done.

### F7 (medium): contradição sobre readiness e um requisito que não falha hoje

- `ADR:87` manda "Fixe schemas, limites, erros e comandos na fase de readiness".
- Todas as specs dizem "Declare schemas… no primeiro change set" (por exemplo `catalogue:60`, `discovery:60`, `archive:68`).
- Mesmo assim, `planning-lint.json` registra `spec.ready=true`. O lint verde mede forma, não completude do contrato.

O catálogo `R1` (`catalogue:32`) fala em "without reparsing every unrelated spec **body**". Hoje, `GetSpec` lê cabeçalhos (`includeBody=false`, `spec.go:365/374`) via `ListSpecs` (`spec.go:172`), não corpos. O teste "que falha no comportamento anterior" (`catalogue:70`) pode passar com o código atual.

As seções Constraints, Non-goals, Affected areas, API e Decisions são idênticas nas seis specs, e "Technical risks" se repete literalmente em "Residual risks".

**Correção:**
- Reescrever `R1` como "não abrir nem interpretar arquivos de specs não relacionadas mais de uma vez por captura".
- Alinhar ADR e specs: os contratos ficam fixados antes do start, e a spec de cada uma lista os seus.
- Dar a cada spec áreas afetadas e um requisito não-funcional mensurável, por exemplo leituras ≤ N + Q por operação.

### F8 (medium): a spec de regressão ficou presa atrás de todo o programa

O `depends_on` agora inclui archive e ledgers (`regression:7`), e a Approach diz que os casos de archive e ledger "são qualificados após suas specs prévias". Com isso:

- `R1`–`R3`, originais e pequenos, ficam bloqueados até a última feature.
- O mesmo vale para o harness de custo e equivalência `R4`/`R5`, que deveria proteger o catálogo.

Isso contradiz `report:300` ("gates determinísticos de custo e equivalência desde já") e o próprio papel do item 6 (`report:278-280`).

**Correção:**
- Manter o `depends_on` original.
- Fazer do harness (`R1`–`R5`, `R7`, `R8`) um pré-requisito do catálogo.
- Levar os casos loose/arquivado e de ledger indexado (`R6`) para a validação das specs de archive e ledger, ou para uma spec derivada.

### F9 (medium): federação com versões diferentes e consumidores Harne8

`externalCommitmentUnchanged` (`review_bundle.go:4729-4745`) obtém o path atual via `GetSpec` na fonte e lê o mesmo path relativo nas duas revisões. Archive `R9` cobre o leitor novo. Porém `R8` só exige o conjunto de readers e writers da instância que adota. Fica sem resposta o caso misto: o pose-dist arquiva enquanto o Harne8 roda um motor que ainda não conhece relocação, através do gitlink fixado ou do wrapper. `report:228` ("não existe transação simultânea obrigatória") é verdade, mas não explica o que acontece com o consumidor que não migrou.

**Correção:** requisito em archive para que o archive em um projeto fonte fique bloqueado até que todo projeto consumidor declarado tenha um motor qualificado, ou para que a relocação seja publicada como material federado verificável. Incluir os consumidores Harne8 no inventário de F1.

---

## Itens menores ou já bem encaminhados como tarefa futura

- **F10 (low), amendments:** archive `R10` e `report:211-213` cobrem bem o caso. Dois complementos:
  - `AmendmentsPath`/`LoadAmendments` usam `os.Stat`/`os.Open` (`amendments.go:87`, `LoadAmendments`) e escapam da abstração `Files`, logo da instrumentação do catálogo e da read view. Isso deve ser registrado.
  - O experimento moveu só os `.md` flat. `moved-specs.json` não traz nenhum `.amendments.jsonl`, e há 27 journals flat em `.pose/specs`. O relatório deveria dizer que o próprio experimento deixou journals para trás, porque isso é evidência do risco que ele descreve.
- **F11 (low), proveniência dos números:** `measure.py:46-56` conta coleções e status no **checkout de trabalho** (`SOURCE`), que inclui os drafts não commitados e o diff local. A pasta de specs do Harne8 também é contada no checkout vivo (`SOURCE.parent`), não num clone. Já `report:27-31` sugere revisões limpas. Os "22 draft" incluem os próprios drafts deste plano. Recomendo declarar isso. Fora esse ponto, conferi `1.056 = 32×33`, `64 = 32+32`, `504 + 3 pastas = 507` e os tempos da tabela contra `measurements.md`, e tudo é consistente.
- **F12 (low), perdas não relatadas:** o relatório não menciona `hidden-done-check` com exit 1 em 7,579 s, quando o baseline estava censurado (`measurements.md:20`). Também não menciona que `harne8-hidden-done-mcp` ganhou o blocker "governance read view is unknown" (`measurements.md:66`). Ambos reforçam a tese de perda e devem constar em `report:107-118`.
- **F13 (low):** a spec de packs depende da spec de archive (`packs:7`) sem justificativa, já que packs tratam ledgers. Remover ou justificar.
- **F14 (low):** `transferSpecIdentityCandidates` (`spec_transfer.go:582-597`) compara só o slug derivado do nome do arquivo e ignora o `slug:` do frontmatter (`spec.go:547-549`). É um defeito que já existe hoje, independente do archive. `R10` cobre, mas convém registrá-lo como pré-existente e possivelmente corrigi-lo antes.
- **F15 (low):** a spec de regressão não tem seção 5 (Decisions), e o seu `task_type: bugfix` agora carrega requisitos de feature (`R4`–`R8`). Ajuste editorial.

**Já bem especificado como tarefa futura**, sem bloquear o planejamento: archive `R3`–`R7` e `R9`; ledgers `R2`, `R3` e `R6`; packs `R1`–`R6`, explicitamente condicionados à decisão de armazenamento e sem TTL nem deleção; a preservação de pins e selos (`report:205-209`); e a regra "não alegar O(1)".

## Resumo da correção mínima para reavaliação

1. Regenerar o inventário com o método ampliado e o Harne8 (F1).
2. Acrescentar requisitos para o binding da geração e cursores sobre o archive (F2) e para perdas de cobertura no catálogo (F3).
3. Decidir na ADR a ordem do close com archive, o change set, o marcador e a classificação de paths (F4).
4. Redesenhar as flags em dois eixos (F5).
5. Definir o modelo de frescor reutilizando o contrato de replay já entregue (F6).
6. Alinhar readiness com a ADR e reescrever catálogo `R1` (F7).
7. Desacoplar o harness de regressão (F8).
8. Cobrir federação com versões diferentes (F9).

Os itens F10–F15 podem ser absorvidos na mesma revisão editorial.
