**Parecer: changes-requested.** O escopo ficou bem mais estreito que na rodada 3. H1 e M1–M5 estão resolvidos na substância e restam duas inconsistências medium no texto atual. As duas se corrigem editorialmente, sem rever a arquitetura. O arquivo físico automático após o close continua sendo o objetivo, com adoção qualificada (ADR:46-51, :74-77, report:211-213). Nada no texto o reduz a um filtro.

## Escopo e limites

- **O que li:** os dois AGENTS.md (raiz e pose-dist), `opus-r3.md`, `opus-r3-disposition.md`, os oito documentos e o código citado (`index_generation.go:24-80`, `specs_cmd.go`, `closeout_receipt.go:61`, `spec.go:91`, `harness/internal/governance/readiness.go:41` e o `.gitignore`).
- **Comandos:** usei Bash só para leitura: `ls`, `wc`, `grep`, `sed` e `sha256sum`. Uma chamada de grep foi negada pelo modo de permissão e continuei com Read/Grep.
- **O que não executei:** lint, ready-check, index, check, testes e scripts do estudo. Não confirmo o resultado de `planning-lint-bound-r4.json` nem de `planning-integrity-r4.json`, e não declaro gate global verde.
- **O sujeito mudou durante a revisão.** Pelo `sha256sum`, o relatório (`d76bdf13…`) e a spec de archive (`2eea0e06…`) não batem com `planning-subject-r4.json` (`14612359…` e `a60bbe5e…`). Na primeira leitura, a spec de archive tinha marcadores `+` de diff colados nas linhas 80–82, inclusive no título `### Conjunto fechado…`. Na releitura eles já não estavam lá, e surgiram `planning-subject-r4-clean.json` e `planning-integrity-r4-clean.json`, que batem com os hashes atuais. Revisei o conteúdo atual (r4-clean). O registro de validação deve citar o snapshot *clean*, não o r4 original.

---

## Status dos achados da rodada 3

| Achado | Status | Fundamento (verificado no texto, não na disposição) |
|---|---|---|
| **H1** high | **fixed** | Reconhece que spec não tem recibo hoje: archive:67 e ADR:145-146, conferido em `closeout_receipt.go:61`. O spec-close-record/v1 é evento do journal `.pose/relocations/operations/<id>.jsonl`, governance, no binding e na exceção de produtor (archive:67, ADR:147-150). A ordem close-prepared → done → spec-closed está em ADR:153-160 e :183. A âncora legacy é o commit/blob já done, com o evento `migration-source-observed`, sem recibo v1 nem data inventada, e há teste sem nenhum artefato de close (archive:71, ADR:162-168). Resíduo de nomenclatura no novo achado L-a. |
| **M1** medium | **fixed** | Um op, um plano/digest, M itens, A2–A4 por item e um único A5; auto-close tem um item; o commit obrigatório separa operações, não itens (archive:69, R20 :54, ADR:172-175, :265-266). O teste de crash no meio do lote é exigido por R20 e pela estratégia. Lacuna nova sobre item recusado dentro do lote em L-c. |
| **M2** medium | **fixed** | A5a grava `archive_completions` e A5b retém o descriptor em `relocation-publications/<generation-id>.json`, fora dos inputs, de federated-material e da poda (ADR:188-198, archive:75-77, R21 :55). Falha de retenção fica pending e o resume revalida ou republica, sem fabricar prova (ADR:189). Os testes de edição posterior, perda da snapshot e poda estão em ADR:200-203. A ressalva de trust nativo filesystem/Git está explícita (ADR:196-197). Resíduo de rastreamento Git em L-d. |
| **M3** medium | **fixed** | Os journals causais são autoridade e `spec-locations.json` é o oitavo output derivado, fora dos próprios inputs (ADR:243-257, archive:73, :85-86, R22). Identidades diferentes comutam; pontas divergentes da mesma identidade geram `relocation-identity-conflict`. O builder de A5 parte dos journals, sem snapshot e sem perguntar closeout (ADR:237-241, archive:79-80). Ainda há "manifesto" com papel de autoridade em dois lugares (L-b). |
| **M4** medium | **partial** | A regra está correta em ADR:130-141, discovery:59, :62-64 e report:228-232, e confere com `specs_cmd.go:85-126`: `--since` usa CreatedAt com fallback CompletedAt, depois sort desc/slug, depois `--recent` com default 10. Mas o texto ainda contradiz a regra: ver M-b. |
| **M5** medium | **fixed** | catalogue R5 (:36) qualifica o provider tree e a interface `SpecLocationResolver`, com fake provider (:58-59). Os casos arquivados ficaram em archive R2/R11/R14, e o `depends_on` do catalogue não cita archive (:7). Não há mais ciclo. |
| **L1** low | **fixed** | Flat/folder alteram só `status`/`completed_at`; split usa o par pre/post de STATUS.md (ADR:212-214, archive:83, report:293). |
| **L2** low | **fixed** | Scaffolds EN/pt-BR, `docs-site/docs/cli.md` (o arquivo existe) e o teste MCP de contrato estão em discovery:87-90. Lacuna nova sobre o teste da CLI em L-e. |
| **L3** low | **fixed** | discovery:64 declara path como localização, não identidade, e inclui fixture do Conductor com path arquivado. |
| **L4** low | **fixed** | Há uma seção nomeada e bloqueante (archive:174-175) com change set Harne8, SYNC/paridade e três testes nomeados. O fail-closed vale para coverage incompleta ou workspace com archive/relocations, e o not-found completo sem archive fica inalterado. Conferi que `readiness.go:41` ainda faz o skip. Resíduo menor: a lista de Tasks (archive:149-155) não tem um checkbox correspondente. |
| **L5** low | **fixed** | regression:43 nomeia `specSnapshot`/`WithSpecSnapshots`, que existem (`spec.go:91`, `artifact_ref.go`, `index_federated_material.go`). |

---

## Novos achados

### M-a (medium, contradição atual): o whitelist exige índices "corretos", mas eles se desfazem com a manutenção normal e com inputs não commitados

**Onde:** archive:83, ADR:217-220, R19 (archive:52), ADR:268-269.

O commit POSE-Relocation pode conter os sete arquivos de `IndexGenerationFiles` mais `generation.json`. Esses outputs têm de corresponder "ao descriptor verificado e aos inputs pinados".

Ao mesmo tempo:
1. **O binding do A5 cobre a árvore inteira.** Cobre a árvore ativa inteira, o archive e os journals (ADR:228-229). A precondição de limpeza de C0 vale só para os arquivos do item (archive:91). Uma edição não commitada em *outra* spec entra nos inputs pinados do A5, mas não no commit. Um verificador pós-commit não consegue reconstruir esses inputs a partir da árvore commitada e, conforme a implementação, aceita sem prova ou recusa espuriamente.
2. **O A5 deixa a operação resolved antes do commit.** Isso é intencional (M2), e a operação não bloqueia `pose index`. Uma regeneração normal entre A5b e o commit sobrescreve os sete arquivos e o `generation.json` na árvore. A partir daí o commit não consegue conter "os outputs do descriptor do A5", e R19 ("require those relocation outputs committed") fica impossível de cumprir para os arquivos de índice.
3. **Os índices conflitam em todo merge.** Dois branches que fecham specs diferentes alteram `generation.json` e os índices, que viram conflito textual em todo merge. O texto trata o conflito de `spec-locations.json` (archive:86), mas não o dos outros arquivos de índice.

**Correção concreta:** separar duas classes no whitelist.
- **Obrigatórios e verificados por conteúdo:** os paths old/new do plano, o journal único e a snapshot `relocation-publications/<id>.json`. O que R19 exige commitado é só isso.
- **Opcionais e derivados:** os sete arquivos, `spec-locations.json` e `generation.json`. Se presentes, só são aceitos se formarem uma geração v2 cujo binding corresponda à *árvore do próprio commit*. Caso contrário, saem do commit POSE-Relocation e seguem pelo commit normal de regeneração de índices (o padrão já usado: `chore: regenerate … indexes`).

Testes nomeados: `relocation-commit-with-unrelated-dirty-spec`, `index-regenerated-between-a5-and-commit` e `merge-two-relocation-branches-regenerates-indexes`.

### M-b (medium, contradição atual): resíduo de M4, com frases normativas que contradizem a inferência

**Onde:** discovery:51 ("O histórico exige a flag explícita `--visibility all` ou `--visibility historical`") e report:237 ("Histórico exige --visibility all ou historical").

As duas frases contradizem discovery R3 (:34), a regra de inferência de :59/:62 e ADR:130-133, segundo as quais `--status done` e `--recent`/`--since` sem visibility inferem historical/all. discovery:51 está no parágrafo "Proposed contract", ou seja, um implementador tem duas regras normativas opostas.

**Correção:** reescrever as duas frases como "Na CLI, histórico é selecionado por `--visibility` explícito *ou* inferido de `--status` terminal/misto, `--storage archived` ou `--recent`/`--since` (precedência abaixo); no MCP v2, pela regra do contrato v2". Teste: `pose specs --status done --json` e `pose specs --recent 10 --json` produzem as mesmas identidades que o binário atual num corpus sem archive.

### Low

- **L-a (nomenclatura de eventos).** archive:91 diz "close-prepared/spec-close-record registra archive_required, …, pre_close_digest, post_close_digest e delta". Isso funde dois eventos: na ADR (:153-156), o close-prepared é anterior ao done e o `spec-closed` (schema spec-close-record/v1) é posterior. R13 (:45) chama de "spec-close-record/v1 event" o que a ADR chama de evento `spec-closed` com schema spec-close-record/v1. **Correção:** uma tabela única de eventos do journal, com tipo, schema, fase, campos obrigatórios e quem pode escrever: `close-prepared`, `spec-closed` (spec-close-record/v1), `migration-source-observed`, `plan`/intent, `destination-published`, `location-committed`, `source-removed` e `complete`. archive:91 e R13 passam a citar a tabela.
- **L-b ("manifesto" ainda com papel de autoridade).** catalogue R10 (:43): "only a verified relocation manifest may deduplicate physical aliases". ADR:307: "Alias A3/A4 só é deduplicado com manifesto e digests verificados". Isso contradiz M3 e R22. **Correção:** "somente um evento `location-committed` do journal, com digests verificados (projetado no mapa derivado), pode deduplicar".
- **L-c (item recusado dentro do lote).** archive:71 e ADR:166-168 dizem que o apply recusa quando não consegue provar a identidade ou o contrato aplicável. No lote de M itens não está definido se o preview exclui o item com motivo, recusando o plano só depois, ou se o lote inteiro é recusado. O texto também não diz o que acontece quando um item muda depois do A1 durante o resume. Isso conta para os itens com os 19 erros `undeclared` conhecidos (report:294). **Correção:** o preview lista os itens excluídos com motivo tipado e o digest os cobre. No apply, um item que diverge leva a operação a `blocked-item` com estado por item, sem truncar silenciosamente e sem A5 parcial. Teste com um item legacy que tenha blocker histórico.
- **L-d (rastreamento Git dos novos paths).** `.gitignore:27` ignora `.pose/indexes/generations/` (cf. `index_generation.go:35-41`). Os irmãos `relocation-publications/` precisam ser *tracked*: se ficarem fora do Git, um clone ou worktree vê o journal complete sem snapshot, fica pending e bloqueia lifecycle. Já `.pose/relocations/.project.lock` e o staging precisam ser ignorados. **Correção:** declarar as duas regras em archive:89, incluir `.gitignore` e o template do scaffold nos Artifacts e testar o clone limpo a partir do commit POSE-Relocation.
- **L-e (artefato de teste da CLI ausente).** Os testes de inferência, `--envelope` e erro de coverage incompleta no array `--json` alteram `pose-mcp/internal/cli/specs_cmd_test.go`, que existe e não está em discovery:76-90. `operation_results_test.go:206-221` também cobre `specs --recent … --json`. Declarar o primeiro e avaliar o segundo para evitar `undeclared`.
- **L-f (MCP v2 com status terminal e sem visibility).** discovery:59 só define o v2 para status misto. Com `status=done` e sem visibility, o default active combinado com done daria zero resultados com `complete=true`, ou seja, um vazio silencioso. **Correção:** inferir como na CLI ou retornar `selection-conflict`/`visibility-required`, e testar.
- **L-g (artifact de runtime declarado como entrega).** archive:139 tem `created: .pose/indexes/spec-locations.json` no pose-dist. Esse arquivo só nasce da adoção numa instância, por um commit POSE-Relocation. Declará-lo como entrega POSE-Spec contradiz o whitelist e "não migrar os projetos reais nesta fase" (D1). **Correção:** remover. Se a intenção for um fixture, apontar para um caminho de testdata.
- **L-h (desvio legado declarado só na ADR).** ADR:136 e discovery:64 transformam coverage incompleta em erro no MCP legado. R8 (:40) promete preservar "listing … and response shape". Isso é um desvio intencional, mas não aparece em R8. **Correção:** declarar a exceção em R8 e incluir nos fixtures do Conductor o caminho de tool error (retrospectiva/gantt/métricas).

---

## Inconsistências atuais × gates futuros

**Inconsistências atuais a corrigir no texto:** M-a (whitelist × manutenção de índices × R19), M-b (frases normativas contra a inferência) e L-a, L-b, L-d, L-g e L-h.

**Gates futuros bem especificados, que não exigem execução agora:**
- C0/A1–A5b com crash por fronteira;
- lote com um único A5;
- resolved via snapshot retida;
- rebuild e merge por journals;
- falsificações de parent, blob e delta flat/split;
- teste legacy sem artefato de close;
- matriz de nove quadrantes e inferência da CLI;
- gate Harne8 com os três testes nomeados;
- ledgers R7 com N/K;
- packs condicionados à ADR de armazenamento;
- regression R1–R5, R7 e R8.

Nenhum desses testes foi executado, e o próprio texto diz isso (archive:175, :179).

Todas as specs continuam draft e a ADR continua Proposed. Não emiti pose-draft de implementação, não alterei arquivos e não atestei nem fechei nada.

## Correção mínima para reavaliar

1. Dividir o whitelist em obrigatórios e derivados opcionais, verificados contra a árvore do commit, e limitar R19 aos obrigatórios (M-a).
2. Remover as duas frases "histórico exige flag explícita" (M-b).
3. Os lows podem entrar na mesma revisão editorial. Depois, gerar um novo snapshot de hashes antes de pedir a rodada 5.
