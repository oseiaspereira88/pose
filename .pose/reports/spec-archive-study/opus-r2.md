**Conclusão: changes-requested.**

O retrabalho é substancial e na maior parte procedente. Os eixos visibility/storage, as perdas explícitas em catalogue/v1, o specs-input/v2, as fases C0/A1–A5, a persistência opcional com replay e o desacoplamento do harness resolvem o núcleo de F2, F3, F5, F6, F7 e F8. Ainda assim, há três contradições atuais no desenho. Não são requisitos futuros mal redigidos.

1. **O Conductor perde specs done em silêncio.** A troca do default MCP o afeta, e a spec de descoberta não tem gate de compatibilidade de clientes.
2. **O espelho do Harness tem um fail-open.** Ele lê workspaces arbitrários, e a matriz de consumidores não modela esse tipo de leitor.
3. **O commit de relocação se contradiz.** A ADR o deixa conter as escritas de C0 e, ao mesmo tempo, exige que os bytes do commit sustentem cada rename.

**Escopo:** só leitura. Li os AGENTS.md (raiz e pose-dist), o relatório, a ADR, os seis drafts, a pasta do estudo e o código citado. Usei Bash duas vezes para leitura (`cat` dos AGENTS.md e `sed` de linhas do POSE.md); uma terceira chamada Bash foi negada. O resto foi Read/Grep/Glob. Não executei lint, testes, scripts do estudo nem comandos POSE. Não confirmo `planning-integrity-r2.json` nem o ready-check: só li o validador. Não trato o check `--strict` geral como verde, e nenhuma linha abaixo é attestation de implementação.

---

## F1–F15

| Achado | Status | Fundamento |
|---|---|---|
| F1 high, inventário | **partial** | Conferi linha a linha que os pontos omitidos da rodada 1 estão no TSV: `index_generation.go:921-922`, `delivery_integrity.go:597-617`, `insights.go:504`, `semantic_suggest.go:100`, `remediation_lineage.go:159` e `recurrence_effect.go` (linha longa). Também estão os wrappers e o CI do Harne8, 672 linhas do espelho `harness/internal/governance/pose/` e os consumidores do Conductor. Restam lacunas: as claims de `### Artifacts` sobre `.pose/specs/**` não foram inventariadas (N4), a checagem de cobertura tem granularidade de arquivo (N8) e o leitor é o working tree (N9). |
| F2 high, binding/cursor | **fixed** (plano) | archive R11, discovery R5/contrato, ADR:112-120. Teste negativo same-size/mtime especificado. Resta a transição v1→v2 (N5). |
| F3 high, perdas | **fixed** | catalogue R5/R8, contrato catalogue/v1 (`catalogue:52`), ADR:96-102. A mudança de veredito está declarada. Resta a classificação de entradas não-spec (N10). |
| F4 high, close/atribuição | **partial** | A ordem C0/A1–A5, a durabilidade filesystem, a ausência de auto-commit, o POSE-Relocation e a classe semantic-scope estão decididos. Mas a regra de conteúdo do commit se contradiz (N3), e o path/classe do journal e a interação com o dirty-check do close faltam (N6). |
| F5 medium, flags | **fixed** | Matriz normativa em `discovery:51-57`. Restam estados pending/alias e "archived não-done" (N10). |
| F6 medium, frescor/reuso | **fixed** | catalogue R7, ledgers R7/R8, report:337-356. O baseline é honesto quanto ao que mede, mas fraco (N11). |
| F7 medium, readiness | **fixed** | catalogue R1/R9 reescritos; ADR:87 e specs alinhados em "antes do start"; NFR por spec. |
| F8 medium, regressão | **fixed** | `regression:7` mantém o depends_on original; catalogue depende do harness; R6 retirado. Resta redação (N12). |
| F9 medium, versões mistas | **partial** | archive R12 e ADR:172-182 tratam o par fonte→consumidor. Não cobrem o executor que lê outros workspaces (N2) nem o cliente MCP do default novo (N1). |
| F10 low, amendments | **fixed** | report:44, :259-262; archive R10. |
| F11 low, contagens vivas | **fixed** | report:28-30. Aceito o argumento de horário da disposição como explicação, não como prova que eu tenha verificado. |
| F12 low | **fixed** | report:46 e :118. |
| F13 low | **fixed** | `packs:7` agora depende só dos ledgers. |
| F14 low | **fixed** | report:176, archive R10 (como lacuna preexistente). |
| F15 low | **fixed** | Decisions e `task_type: feature` presentes. Há resíduo editorial (N13). |

---

## Achados novos

### N1 (high): o default MCP novo derruba specs done em consumidores do Conductor sem qualquer erro

Hoje, `conductor/internal/workflows/retrospective.go:227-247` chama `pose_list_specs` sem argumentos de seleção e lê `completed_at` de cada spec. Outros chamadores dependem do universo completo:
- `conductor/internal/api/gantt.go:102`: `ListSpecs(ctx, projectID, "")`;
- `conductor/internal/api/metrics.go:170`;
- o adaptador `conductor/cmd/conductor/main.go:1130-1153`.

Com `visibility=active` como novo default (`discovery:49`, ADR:125), um cliente antigo recebe só as ativas. O efeito:
- O cliente decodifica apenas `specs`, então `selection`, `coverage` e `count_basis` são ignorados.
- A retrospectiva e as métricas perdem as done em silêncio.
- Um `status` terminal passado pelo adaptador vira `selection-conflict`.

A spec só diz "a qualificar com os clientes" (`discovery:49`, `:77`). Não há requisito nem gate equivalente a archive R12, e R6 cobre apenas "internal consumers" do motor. O inventário lista essas linhas, mas o plano não as usa.

**Correção:** acrescentar um requisito na descoberta (R8):
- O default público MCP só muda depois de uma matriz declarada de clientes. A alternativa é negociar: sem `visibility` explícito ou sem `spec-discovery/v2` declarado pelo cliente, o servidor mantém `all`, e só a CLI muda primeiro.
- Teste com fixtures de retrospectiva, gantt e métricas: o cliente antigo não pode perder done.

### N2 (high): o espelho do Harness falha aberto diante de spec arquivada, e a matriz não modela esse leitor

`harness/internal/governance/readiness.go:31-41` usa o espelho (`SYNC.json:5`, `upstream_revision 1d235bad`) para ler `.pose/specs` do **workspace executado**. É a "last line of defense" (`:10-18`). Se a spec não é legível e o atomic start não foi adotado, o código só emite warning e pula o check (`:40-41`). Com um espelho antigo:
- Um alvo done e arquivado deixa de ser recusado por status terminal (`:46-47`): é fail-open.
- Dependências arquivadas viram "not found" (`:66-67`): é bloqueio falso.

archive R12 e ADR:174-182 modelam pins fonte→consumidor. Esse executor, porém, é versionado pelo Harne8 e lê qualquer instância. A instância que adota o archive não tem como declará-lo.

**Correção:**
- Incluir em R8/R12 a classe "executor que lê workspaces de terceiros", com revisão própria (`SYNC.json`).
- Exigir espelho archive-aware sincronizado e com paridade antes de qualquer workspace executado adotar o archive.
- Tornar o not-found sem cobertura completa fail-closed no espelho novo.
- Teste: alvo done arquivado deve continuar recusado.

### N3 (high): a ADR permite C0 dentro do commit de relocação, mas exige que os bytes do commit sustentem cada rename

A ADR:158-159 diz que o commit de relocação "pode conter as escritas operacionais de C0". A ADR:162-163 diz que o verificador só aceita a exceção "quando journal e bytes do commit sustentam cada rename". Os dois não fecham:
- C0 altera o próprio arquivo da spec (status/completed_at), e A1 registra o digest pós-C0 (`archive:56`).
- Com C0 e o move no mesmo commit, o blob removido no pai é o pré-C0. Ele não bate com o digest de origem do journal.
- Resta ao verificador rejeitar, ou aceitar uma alteração semantic-scope sem `POSE-Spec`, que é justamente o que a ADR:166-169 proíbe.

**Correção:** escolher uma das duas regras.
- (a) C0 é comitado antes, com a atribuição atual, e o commit POSE-Relocation contém só renames byte-idênticos.
- (b) O journal registra o blob de HEAD e o digest pós-C0, e o verificador aceita só o delta exato que o recibo de close autoriza.

Em qualquer caso, testar o par de commits nos dois sentidos.

### N4 (medium): as claims de Artifacts sobre specs são a maior população de paths e não foram inventariadas

`build-inventory.py:42,50` trata `.pose/specs/**` como `link_only` e só coleta `](…)`. Ficam de fora as claims de `### Artifacts` sobre `.pose/specs/`:
- 530 linhas em 399 specs do pose-dist;
- 136 linhas em 78 specs do Harne8.

Algumas claims apontam para outras specs, por exemplo `2026-10-04-pose-open-backlog-reconciliation.md:83-85`. A existência é checada em `delivery_integrity.go:404-431` via `normalizeSpecPath`. Pela regra atual, "rename não é deleção" (POSE.md, `artifact-check`), então arquivar X quebra as claims de X e de qualquer spec, inclusive ativa, que declare X. A ADR:165-166 fala em estender o `normalizeSpecPath`, mas nenhum requisito ou teste cobre claims.

**Correção:**
- Inventariar as linhas de claims.
- Acrescentar ao archive um requisito: a existência de uma claim sobre um path relocado se satisfaz pela relocação verificada no journal, sem reescrever claims.
- Testes: spec que declara o próprio arquivo, e spec ativa que declara uma spec arquivada.

### N5 (medium): a transição de geração v1→v2 e o momento em que a geração fica stale estão errados

A ADR:144 põe "a geração anterior fica stale até A5" na fase A3. Sob v2, porém, A1 (journal) e A2 (árvore archive) já alteram o binding, então a geração fica stale desde A1. No primeiro archive após a adoção, a geração corrente é v1 e só digere `.pose/specs` (`index_generation.go:921-922`). Nesse caso:
- A1–A3 ficam invisíveis para ela;
- ela continua "current" até A4.

**Correção:**
- A adoção publica uma geração v2, com archive e journal ausentes digeridos como ausência, antes do primeiro A1.
- A1 recusa enquanto a geração corrente for v1.
- Corrigir o texto para "stale a partir de A1".

### N6 (medium): o journal e o manifesto não têm path nem classe, e o dirty-check do close não foi considerado

A ADR:165 classifica só `.pose/archive/specs/**`. O journal e o manifesto (ADR:142-146, `archive:56`) não têm path, classe de revisão nem nome no binding. Como não há auto-commit, os outputs A1–A4 ficam sujos. `closeout_plan.go:323-350` só isenta outputs nomeados de produtores, então o próximo close ou start fica bloqueado sem que isso esteja dito.

**Correção:**
- Fixar o path (por exemplo um diretório de relocações separado de `archive/specs`), a classe operacional e o binding.
- Declarar a regra: commit da relocação antes do próximo close, ou uma exceção de produtor validada pelo journal.

### N7 (medium): falha entre C0 e A1 e operações concorrentes deixam estados sem marcador

Segundo report:241 e ADR:141, falha depois de C0 expõe archive-pending. Mas sem A1 não existe intent durável, e a spec fica indistinguível de uma done legacy. Além disso, o A5 é global: se uma operação 2 iniciar A1 enquanto a operação 1 estiver em `generation-refresh-pending`, o A5 da operação 1 publica sobre o intent pendente da 2. Também não está dito se A1–A4 tomam o lifecycle lock que close, start e transfer usam.

**Correção:**
- O recibo C0 registra `archive_required`, ou a ADR declara que esse caso vira candidato de migração.
- Serializar as operações de archive por projeto sob o lock.
- Definir o A5 como "publicar sem intents pendentes".

### Low

- **N8:** a checagem de cobertura usa `startswith(path+':')` (`build-inventory.py:73`), ou seja, granularidade de arquivo. A frase "`missing_review_r1_consumers=[]` prova essa cobertura" (report:156) superestima o que ela prova. As linhas existem, e conferi uma a uma. **Correção:** checar `path:linha`.
- **N9:** o gerador lê o working tree (`:36`) e registra HEAD como revisão (`:74`), e o pose-dist tem diff local. **Correção:** registrar o estado sujo ou ler blobs via `git show`.
- **N9b:** o filtro de extensões exclui `.mjs`. Exemplo: `workers/app/test/onboarding.test.mjs`, que cita `.pose/specs`.
- **N10:** catalogue R8 precisa enumerar as classes não-spec conhecidas: README, `*.amendments.jsonl`, assets, symlink que escapa (`spec.go:342-343`, `:369`, `:375-376`). Sem isso, todo journal vira perda e nenhum gate certifica. A matriz de descoberta (`discovery:51-57`) também omite três estados:
  - alias durante A3–A4 (deduplicar por identidade e usar a localização committed);
  - intent pendente;
  - uma spec arquivada cujo status foi editado manualmente de volta ("reopen").

  **Correção:** definir loss ou conflict para cada um.
- **N11:** o baseline de ledger usa N=1 (`archive_ledger_baseline_test.go.txt:15-17`), o que não distingue N·K de K. ledgers R7 já exige baseline ampliado; fixar N≥8.
- **N12:** `regression:40` ainda diz "authoritative complete reader" e "active discovery". Isso conflita com a renomeação de catalogue R5 e com "não depende de features futuras" (`regression:57`). **Correção:** trocar por "listagem filtrada por status do motor atual" e "valid-input reference reader".
- **N13:** a seção Non-goals da spec de regressão é placeholder (`:32`), e o Non-functional acceptance está dentro de Decisions (`:80`).

---

## Requisito futuro vs. contradição atual

**Bem especificados como trabalho futuro**, sem bloquear este planejamento:
- archive R2–R7, R9–R11;
- ledgers R1–R8;
- packs R1–R6, condicionados à decisão de armazenamento;
- os limites de catalogue/v1;
- os testes de crash por fronteira e o "não alegar O(1)".

**Contradições atuais a corrigir no texto:**
- N1: o default MCP muda sem gate de clientes;
- N2: a matriz não modela o executor;
- N3: a regra do commit de relocação;
- N5: o momento em que a geração fica stale.

**Lacunas de especificação:** N4, N6 e N7.

## Correção mínima para reavaliar

1. Gate de compatibilidade ou negociação para o default MCP, com os casos do Conductor (N1).
2. Executor espelho na matriz e not-found fail-closed (N2).
3. Decidir a separação de C0 e relocação no commit (N3).
4. Inventariar as claims e acrescentar o requisito de existência via relocação (N4).
5. Adoção v2 antes do primeiro A1, e path/classe do journal (N5, N6).
6. Marcador C0→A1 e serialização (N7).

Os itens low podem entrar na mesma revisão editorial.
