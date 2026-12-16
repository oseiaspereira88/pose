**Parecer: changes-requested.**

Os três highs da rodada 2 (N1–N3) estão corrigidos no texto, e o restante da rodada fecha quase todo. Esta rodada é mais estreita que a anterior. Ainda encontrei uma contradição atual entre o plano e o código: hoje uma spec não tem recibo de close, mas o plano o usa como âncora de durabilidade e de migração. Há também quatro lacunas medium que impedem um plano verificável. Todas se corrigem editorialmente, sem rever a arquitetura.

**Escopo e limites.** Li os AGENTS.md (raiz e pose-dist), o relatório, a ADR, os cinco drafts, a spec de regressão, `opus-r2.md` e `opus-r2-disposition.md`. Também li artefatos do estudo e o código citado (`readiness.go`, `closeout_plan.go`, `closeout_receipt.go`, `spec.go`, `review_closeout.go` e os consumidores do Conductor). Usei Bash uma vez, para leitura (`ls`/`find`/`wc`/`cat`). Uma segunda chamada, com `python3`, foi negada; segui com Read/Grep. Não executei lint, ready-check, testes, scripts do estudo nem comandos POSE.

Por isso não confirmo:
- que os seis lints passaram;
- `planning-integrity-r3`.

Conferi só por leitura de arquivo:
- `spec-path-claims.tsv` tem 678 linhas: 677 candidatos mais o cabeçalho, pela contagem do Grep;
- `inventory-expanded-metadata.json` registra `candidate_lines: 4713`, `missing_review_r1_locations: []` e `dirty: true` com hash do diff;
- `ledger-current-memo-scaled.txt` registra 1.024 decodes em N32/K32;
- `preexisting-attribution-comparison.json` lista 19 erros `undeclared` com `"same": true` e escopo explícito "not a green global check".

Nada disso é gate global verde nem implementação entregue.

---

## N1–N13 e os parciais F1/F4/F9

| Achado | Status | Fundamento |
|---|---|---|
| N1 high | **fixed** | `discovery:40` (R8), `:51`, `:62-64`. ADR:124-133. O MCP legado mantém all, status e shape; o v2 exige contrato e acknowledgement; o Conductor está nomeado. R1–R3 se limitam ao contrato novo e não contradizem mais R8. Resíduo de baixo impacto em L3. |
| N2 high | **fixed** (plano) | archive R15 (`:48`), `:76`; ADR:249-257. Conferi que `readiness.go:36-41` ainda pula com warning. O gate de adoção exige espelho archive-aware e fail-closed, e o change set fica corretamente atribuído ao Harne8. Resíduo de rastreabilidade em L4. |
| N3 high | **fixed** (regra) | Regra (b) escolhida: R18 (`:51`), `:72`, ADR:157-186. Parent pre-C0 aceita só o delta exato; parent post-C0 aceita só rename puro; não há ciclo de hash, porque o recibo cita `operation_id` (ADR:172-174). Ficam lacunas de fronteira em H1 e L1. |
| N4 medium | **fixed** | O TSV tem 677 candidatos. Há R14 (`archive:47`), `:78-79` e ADR:259-265, com os dois testes nomeados e sem reescrita de claims. |
| N5 medium | **fixed** | R16 (`:49`) e ADR:197-204. A geração fica stale a partir da primeira escrita de C0/prepare, ou de A1 na migração legacy, e uma geração v1 recusa o início. |
| N6 medium | **fixed** | Paths, classe governance e lock excluído do binding: `archive:70`, ADR:206-214. A exceção do dirty-check vale só para os outputs exatos da operação (ADR:229-232). O recibo v2 continua sem path (H1). |
| N7 medium | **fixed** | O close-prepared vem antes do done (ADR:143, :226-228). A barreira e a ordem de locks estão em ADR:216-224, e A5 revalida que não há intents alheios. Resta uma ambiguidade no estado de A5 (M2). |
| N8 low | **fixed** | `build-inventory.py:85-89` checa `path:linha` exatos. O relatório (`:161-163`) já não exagera o que isso prova. |
| N9 low | **fixed** | O metadata registra `dirty` e `tracked_diff_sha256` por projeto (`:21-30`); relatório `:144-146`. |
| N9b low | **fixed** | O `.mjs` entrou no inventário, com assert próprio (`:89`). |
| N10 low | **fixed** | catalogue R10 e "Classes de inventário"; discovery `:66`; ADR:267-273. |
| N11 low | **fixed** (dado exploratório) | N e K em 1/8/32. O log confirma N·K decodes. Não há claim de disco físico. |
| N12 low | **fixed** | `regression:40`. |
| N13 low | **fixed** | O Non-goals está preenchido (`:32`) e a aceitação não funcional está no Technical Plan. |
| F1 | **fixed** | Inventário por linha, `.mjs`, working tree sujo e claims. Os limites (deployments desconhecidos) estão declarados no relatório (`:148-154`). |
| F4 | **partial** | A regra de commit está decidida, mas a premissa do "recibo de close existente" é falsa para specs (H1). |
| F9 | **fixed** | O cliente MCP e o executor de terceiros estão modelados. Fica o resíduo L3. |

---

## Achados novos

### H1 (high): spec não tem recibo de close hoje, mas R13 e a migração legacy dependem dele

`pose-mcp/internal/pose/closeout_receipt.go:3-5` e `:61` mostram que só milestones e roadmaps têm recibo: `"%s has no closeout receipt; only milestones and roadmaps do"`. O close de spec (`review_closeout.go:1839-1870`) só reescreve o frontmatter sob o write guard. O único arquivo por spec, o checkpoint `.pose/closeout-plans/spec-<slug>.json`, é apagado no fim (`closeout_plan.go:73`, `:555`).

O plano, porém, depende de um recibo:
- `archive:45` (R13) pede para "keep the existing close receipt durable before the archive operation". Como escrito, não dá para cumprir.
- `archive:63` e ADR:144 põem "recibo de close" no journal A1.
- ADR:175 diz que a migração de done legacy "referencia seu recibo v1". Esse recibo não existe para nenhuma das 507 done do pose-dist, e a migração legacy é o caminho principal do programa.
- O "intent/recibo de close v2" (ADR:143, :172) não tem path, classe, papel no binding specs-input/v2, regra de dirty-check nem regra de entrada no commit POSE-Relocation. Paths existem só para journal e `locations.json` (`archive:70`). ADR:178-179 fala em "outputs operacionais previstos" sem enumerá-los.

**Correção:**
1. Reescrever R13 como "publicar o novo close record v2 de spec", deixando explícito que ele não existe hoje.
2. Fixar o path, por exemplo `.pose/relocations/close/<operation-id>.json` ou um campo dentro do próprio journal. Fixar também a classe governance, a inclusão no binding e a exceção de produtor.
3. Enumerar o conjunto fechado de paths que um commit POSE-Relocation pode conter: spec, journal, manifesto, close record v2 e, se for o caso, os arquivos da geração de índice.
4. Na migração legacy, ancorar a identidade no commit/blob em que o arquivo já contém `status: done`. Para isso, usar o `committed_source_revision/blob` que o prepare já registra, além de bundle/atestação quando existirem. Não citar "recibo v1".
5. Teste: migrar uma done legacy sem nenhum artefato de close e verificar que preview e apply não exigem recibo.

### M1 (medium): a cardinalidade da operação de migração é indefinida e o caminho lote fica quadrático ou bloqueado

Hoje o texto diz três coisas:
- uma operação por vez, inclusive enquanto houver generation-refresh-pending (R17 em `archive:50`, ADR:221-222);
- commit obrigatório dos outputs de relocação antes do "próximo lifecycle" (R19 em `:52`, ADR:231);
- "commits de migração em lote mantêm a qualificação por operação" (ADR:183, :192).

Já R4 (`:35`) fala em um preview/digest para as identidades. Se uma operação cobre uma identidade, migrar 507 specs custa 507 operações sequenciais, cada uma com A5 publicando uma geração O(N). Isso dá O(N²) de digest e, se migração contar como lifecycle, 507 commits. Se cobre várias identidades, o journal, o manifesto e o verificador de commit precisam de um plano multi-identidade, e o texto descreve um registro "por identidade".

**Correção:** declarar a regra.
- A migração é uma operação multi-identidade, com um journal, um plano/digest, A2–A4 por item e um único A5.
- O close automático é uma operação de uma identidade.
- Definir se migração conta como "lifecycle" para o requisito de commit.
- Teste: migrar M itens com crash no meio e retomar; verificar que A5 roda uma única vez.

### M2 (medium): "complete" e generation-refresh-pending não se distinguem depois que o A5 rodou

O A5 não grava nada no journal (ADR:148, :212-214; `archive:63`), e o resultado completo é definido como "journal complete + geração current". Qualquer edição posterior em `.pose/specs` deixa a geração stale. A operação já concluída então volta a parecer generation-refresh-pending, e ADR:221-222 bloqueia o próximo prepare por isso. Não há registro durável de que o A5 aconteceu.

**Correção:** considerar a operação resolvida quando existir alguma geração v2 publicada e verificada cujo binding digeriu o journal no estado `complete`. Essa geração não precisa ser a atual. O registro fica no descriptor, que não é input de si mesmo, e não cria ciclo. Teste: A5 conclui, uma spec ativa é editada e um novo close/archive não fica bloqueado pela operação antiga.

### M3 (medium): `locations.json` é um manifesto único e CAS local, sem regra para merge entre branches ou worktrees

`archive:70` e ADR:206-208 definem um manifesto CAS por projeto, com barreira em `.pose/relocations/.project.lock`. A barreira e o CAS valem só dentro de um checkout. O POSE tem runtime de worktree, então dois branches que fazem close de specs diferentes alteram o mesmo `locations.json`. O merge gera conflito textual, ou um merge "limpo" mas semanticamente errado, e o texto não diz o que o verificador ou o leitor fazem nesse estado.

**Correção:** tornar o manifesto derivado, reconstruível e verificável a partir dos journals por `operation_id`, que sobrevivem ao merge por serem arquivos separados, ou guardar um registro de localização por identidade. Declarar que um manifesto divergente dos journals vira conflito ou coverage loss. Teste: dois branches arquivam specs diferentes, fazem merge, e a geração reconstrói sem perda e sem aceitar alias não registrado.

### M4 (medium): a CLI nova quebra usos documentados de `pose specs` sem regra de transição

`discovery:51` e `:59` fazem `--status <terminal>` sem `--visibility` virar selection-conflict na CLI nova. O contrato documentado hoje usa:
- `pose specs [--recent [N]] [--status S] [--since …]` (`pose-dist/POSE.md:192`, `help_catalog.go:190`, `:201`, `docs-site/docs/cli.md:32`);
- `pose specs --recent 10`, que hoje inclui concluídas recentes.

A spec não define a interação dos eixos com `--recent`, `--since` e `--components`. `discovery:62` ("não mude a CLI usada por um script legado sem atualizar o script") não tem mecanismo, porque a troca acontece no upgrade do binário.

**Correção:** escolher e testar uma regra.
- Opção (a): na CLI, `--status` terminal explícito implica `visibility=historical`, sem erro, e o conflito fica reservado à combinação explícita contraditória.
- Opção (b): manter o erro com mensagem de migração, declarar a quebra no changelog e incluir `docs-site/docs/cli.md` nos artefatos.
- Em ambos os casos, definir `--recent`/`--since` sobre a projeção selecionada.

### M5 (medium): catalogue R5 depende do archive, que depende do catalogue

`catalogue:36` (R5) exige equivalência "including historical locations introduced by the archive contract". Já `catalogue:51` diz que "a extensão para archive é requisito explícito da spec de archive", e o archive tem `depends_on` no catalogue (`archive:7`). O catalogue não fecha R5 antes de existir o archive, o que cria um ciclo de qualificação.

**Correção:** em R5, exigir uma interface de resolução de localização com o caso tree completo. Os casos archived passam a archive R2/R11/R14.

### Low

- **L1:** o delta lifecycle não tem formato para split. Em split, o status vive em `STATUS.md` e é lido por substring (`spec.go:519-536`), não pelas chaves `status`/`completed_at`. ADR:164-165 e `archive:72` falam em "transformação exata de status/completed_at". **Correção:** para split, o delta é o par de blobs pre/post de `STATUS.md` autorizado pelo close record. Para flat/folder, só as linhas `status:` e `completed_at:` do frontmatter. Testar ambos.
- **L2:** em `discovery:71-80`, faltam nos Artifacts `pose-mcp/internal/scaffold/dist/POSE.md`, a variante `locales/pt-BR`, `docs-site/docs/cli.md` e um teste MCP do contrato legado/v2, que hoje só tem o teste de projeção em `internal/pose`. `discovery:48` exige essa atualização, e o `artifact-check` vai acusar `undeclared`.
- **L3:** o shape legado inclui `path` (`conductor/internal/api/server.go:294`). Depois do archive, o modo legado devolve o path arquivado. **Correção:** em `discovery:62`, declarar que `path` é localização atual, não identidade, e incluir no teste do Conductor um done arquivado com `path` novo.
- **L4:** o gate do Harness é só prosa. O archive não tem como verificar `SYNC.json` ou a paridade no ready-check. **Correção:** no Known gaps/Tasks do archive, um item bloqueante nomeado: "change set Harne8 do espelho archive-aware com os testes X/Y". Pode ser apontado a um draft Harne8 quando o gate xref permitir. Também convém deixar explícito o gatilho do fail-closed em `archive:76`: coverage incompleta, ou workspace com archive/relocations presentes. O not-found com cobertura completa num workspace sem archive continua como hoje.
- **L5:** `regression:43` (R8) fala em "disabling existing catalogue reuse". O mecanismo existente é `specSnapshot`/`WithSpecSnapshots`, não o catálogo futuro; nomeá-lo para não sugerir dependência da spec nova.

---

## Gates futuros e contradições atuais

**Bem especificados como trabalho futuro, sem exigir execução agora:**
- discovery R1–R8 e sua matriz;
- archive R2–R12 e R14–R19 (R16–R19 depois de M1/M2);
- os testes de crash por fronteira C0/A1–A5, os dois formatos de commit e as falsificações de blob/campo;
- ledgers R1–R8, com o baseline exploratório em N/K 1/8/32;
- packs R1–R6, condicionados à ADR de armazenamento;
- regression R1–R5, R7 e R8.

O objetivo de arquivo físico continua preservado: ADR:46-51 e :76-77 rejeitam o "só filtrar" como solução final.

**Contradições atuais a corrigir no texto:**
- H1: o recibo inexistente;
- M5: o ciclo catalogue↔archive;
- M4: a quebra do contrato CLI documentado.

**Lacunas de especificação:** M1, M2 e M3.

## Correção mínima para reavaliar

1. Close record v2 com path, classe e binding; a lista fechada de paths do commit POSE-Relocation; e a âncora legacy sem "recibo v1" (H1).
2. A cardinalidade da operação e o lote com um único A5 (M1).
3. A resolução de A5 registrada no descriptor (M2).
4. O manifesto derivado dos journals e a regra de merge (M3).
5. A regra da CLI para `--status` terminal, `--recent` e `--since` (M4).
6. Catalogue R5 sem dependência do archive (M5).

Os lows podem entrar na mesma revisão editorial.
