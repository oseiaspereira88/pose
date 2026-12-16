**Parecer: changes-requested.** M-a e M-b estão corrigidos no texto atual. Dos oito lows, cinco estão corrigidos e três ficaram parciais. A correção de L-f criou uma contradição normativa nova no contrato MCP v2 (N-1, medium), da mesma classe que M-b. Ela se corrige editorialmente, sem rever a arquitetura. O resto são lows.

## Escopo e limites

- **O que li:** os dois `AGENTS.md` (raiz e pose-dist), `opus-r4.md`, `opus-r4-disposition.md` e os oito documentos de `planning-subject-r5.json`. Também conferi o código e as regras citadas: `followups_parse.go:275-303`, `index_generation.go:35`, `pose-dist/.gitignore:26-44`, `/.gitignore:67-71` e a ausência de geração de `.gitignore` no scaffold.
- **Integridade:** o `sha256sum` atual dos oito documentos bate com os oito hashes de `planning-subject-r5.json`. Comparando com `planning-subject-r4-clean.json`, regression, ledgers e packs não mudaram desde a rodada anterior. Mudaram o relatório, a ADR, discovery, catalogue e archive.
- **O que não executei:** lint, ready-check, index, check e testes. Não confirmo os resultados de `planning-lint-bound-r5.json` nem de `planning-integrity-r5.json`. Também não alego gate global verde: o baseline tem 19 erros e a publicação do índice r4 falhou. Duas chamadas Bash foram negadas pelo modo de permissão, uma de verificação e outra de diff; fiz as mesmas verificações por leitura direta.

---

## Status dos achados da rodada 4

| Achado | Status | Fundamento no texto atual |
|---|---|---|
| **M-a** medium | **fixed** | archive:83 e ADR:217 separam os artefatos obrigatórios verificados por conteúdo (fontes e destinos do plano, journal e snapshot) dos índices opcionais. Os opcionais só entram se formarem uma geração v2 cujo binding corresponda à árvore do próprio commit; senão vão para um commit normal de índices. R19 (archive:52) remete só aos obrigatórios. A regeneração entre A5b e o commit não invalida a publicação retida, e os índices derivados se resolvem no merge por reconstrução. Os três testes estão nomeados, e ADR:266 e archive:93 seguem a mesma regra. Fica um resíduo aceitável: a snapshot pode registrar um binding com inputs locais não commitados. Isso é coerente com "resolved ≠ current" (ADR:191-198) e com o trust filesystem/Git declarado. |
| **M-b** medium | **fixed** | A frase "histórico exige flag explícita" saiu de discovery e do relatório. discovery:51 e report:237 descrevem agora a inferência a partir de `--status`, `--storage archived` e `--recent`/`--since`, coerente com R3 (:34), :59, :62 e ADR:130-133. Resta só o resíduo editorial em L-i. |
| **L-a** low | **partial** | A tabela única de eventos existe (ADR:332-345), R13 (archive:45) usa o nome `spec-closed` com schema spec-close-record/v1, e archive:91 cita a tabela. Resíduos: **(1)** ADR:154-156 diz que o `spec-closed` carrega "source revision/path/blob, pre/post digests", mas a linha da tabela (ADR:339) dá a ele só "identidade, post_close_digest, delta exato e referência ao prepare". Um dos dois tem de prevalecer, porque isso define o schema v1. **(2)** A tabela está como `###` dentro de `## Falsifiers` (ADR:323-332), seção que não é normativa. Ela deveria ficar sob Decision, perto de ADR:143-168. **(3)** report:257 ainda diz "grava o novo evento spec-close-record/v1", nomeando o evento pelo schema. |
| **L-b** low | **fixed** | catalogue R10 (:43), catalogue:64 e ADR:304 condicionam a deduplicação ao evento `location-committed` do journal, com digests verificados e projetado no mapa derivado. "Manifesto" sobrevive só como derivado, com override negado (ADR:248-249, archive:86 e :89, report:281-284). |
| **L-c** low | **partial** | O preview lista exclusões tipadas cobertas pelo digest, e o evento `plan` contém "exclusões/motivos" (ADR:341). Um item selecionado que diverge leva a `blocked-item`, sem truncar o lote nem fazer A5 parcial (archive:101, ADR:347). Falta uma saída definida, ver N-2. |
| **L-d** low | **partial** | archive:89 e ADR:347 declaram journals e snapshots tracked e lock/staging ignorados, `.gitignore` entrou nos Artifacts (archive:107) e há teste de clone limpo. Mas o mecanismo apontado não existe, ver N-3. |
| **L-e** low | **fixed** | `specs_cmd_test.go` e `operation_results_test.go` estão declarados (discovery:77-78). |
| **L-f** low | **partial → N-1** | O texto agora diz que o MCP v2 herda a inferência (discovery:51 e :142), mas discovery:59 continua com a regra oposta. |
| **L-g** low | **fixed** | `spec-locations.json` saiu dos Artifacts (archive:106-143). |
| **L-h** low | **fixed** | R8 (discovery:40) declara a exceção do tool error por cobertura incompleta e os fixtures Conductor de erro. A posição do teste está errada, ver N-4. |

---

## Novos achados

### N-1 (medium, contradição atual): o contrato MCP v2 tem duas regras para status misto sem visibility

- **discovery:51:** "no MCP v2 aplica-se a mesma inferência quando visibility é omitida". Pela regra da CLI em :59, status misto → `all`.
- **discovery:59:** "O MCP v2 exige visibilidade explícita quando mistura status de eixos". Ou seja, erro.
- **discovery:142:** "teste status=done e status misto sem produzir vazio active silencioso". Fica compatível com as duas leituras.
- **R3 (:34):** só define a inferência "when CLI visibility is omitted". O MCP v2 não tem requisito EARS para esse caso, e report:237 repete a versão de :51.

Um implementador do contrato público v2 recebe, para `status=[done,draft]`, uma regra que manda devolver o universo completo e outra que manda recusar. É a mesma classe de M-b. Não é falta de implementação: é uma escolha de contrato que precisa estar fixada antes do readiness.

**Correção:**
1. Escolher uma regra. Recomendo herdar integralmente a inferência da CLI, porque é o que :51, :142 e o relatório já dizem.
2. Remover ou inverter a frase de :59.
3. Estender R3 para "When CLI or negotiated spec-discovery/v2 MCP visibility is omitted…".
4. Na Strategy (:122), testar `status=done` → historical e `status=[done,draft]` → all, com paridade CLI/MCP nos nove quadrantes.

### N-2 (low): `blocked-item` sem saída governada, e a barreira trava o projeto

archive:101 e ADR:347 dizem: "Resume exige nova resolução governada do item". Pelas regras de ADR:261-263 e archive:93, nenhuma operação independente começa enquanto outra está pendente, inclusive close, start e new-spec. Um único item legacy que não converge deixaria todo o lifecycle do projeto bloqueado sem caminho definido.

**Correção:** definir a resolução de forma tipada. Por exemplo, um evento `plan-amended` com novo preview/digest que exclui o item e um motivo, aprovado pelo mesmo contexto de autoridade. Ele preserva os itens já em A3/A4 e então permite o A5 único do lote residual. O item excluído volta como candidato a uma operação futura. Testar um lote com um item bloqueado → amend → A5, verificando que os itens já committed não são revertidos.

### N-3 (low): as regras de ignore ficam por instância e o scaffold não as gera

O motor não escreve `.gitignore`: não há ocorrência em `internal/scaffold`, e o grep só encontra leitores. O Harne8 mantém as próprias regras em `/.gitignore:67-71`. Ainda assim, archive:89 manda "qualifique as regras da distribuição/scaffold" e declara `scaffold.go` em :108, como se ali houvesse um template. Um `.gitignore` amplo numa instância, como `.pose/indexes/*`, ignoraria `relocation-publications/` em silêncio. Isso vira o cenário pending-no-clone que motivou L-d.

**Correção:**
1. A adoção (R16) verifica com `git check-ignore` que os journals e `relocation-publications/` *não* estão ignorados e que o lock e o staging *estão*. Se a verificação falhar, a adoção falha fechada.
2. Tirar `scaffold.go` dos Artifacts ou declarar o template novo de verdade.
3. A regra do Harne8 vai no change set e no gate do próprio Harne8 (archive:180-181), não no pose-dist.

### N-4 (low): critérios normativos estão sob Final Report → Follow-ups

- **discovery:139-142:** a seção abre com "Nenhum follow-up adicional" e logo depois traz um parágrafo com o teste MCP v2 e os fixtures de tool error do Conductor.
- **Parser:** `followups_parse.go:288-302` só reconhece bullets. O parágrafo é invisível para o tooling de follow-up e contradiz a frase anterior.

**Correção:** mover o parágrafo para `### Strategy` (:122) e deixar o Follow-ups só com a frase de nenhum follow-up.

### L-i (editorial)

- **discovery:51 e report:237:** o texto "omitida.; não exige flags…" tem pontuação quebrada pela substituição.
- **report:237:** remete à "precedência abaixo", mas ela está *acima*, em report:228-230.
- **Rodada 4 no relatório:** report:445-470 registra as rodadas 1 a 3, mas não a rodada 4 nem esta. Quando a publicação for refeita, registrar `opus-r4.md` e a disposição, citando o snapshot r5 e não o r4 original.

---

## Inconsistências atuais × gates futuros

**Inconsistências atuais a corrigir no texto:**
- N-1: regra MCP v2 contraditória e R3 restrito à CLI;
- L-a residual: campos do `spec-closed` divergem entre ADR:154-156 e :339, e a tabela está fora do lugar;
- N-3: mecanismo de ignore inexistente citado como artefato;
- N-4: critério de teste em seção não normativa;
- L-i: editorial.

**Lacuna de especificação, não contradição:** N-2, a saída de `blocked-item`, que pode ser fixada no readiness.

**Gates futuros bem especificados, que não exigem execução agora:**
- os três testes de whitelist de M-a;
- o clone limpo;
- o lote com blocker histórico;
- as fronteiras C0/A1–A5b;
- a reconstrução de merge;
- a matriz de nove quadrantes;
- o gate Harne8 com três testes nomeados (archive:180-181);
- os fixtures Conductor;
- regression, ledgers e packs, sem alteração desde r4-clean.

Nenhum desses foi executado, e os próprios documentos dizem isso (archive:181 e :185, discovery:129). Exigir esses testes agora seria cobrar implementação, e não peço isso.

## Correção mínima para reavaliar

1. Unificar a regra MCP v2 para status misto e estender R3 (N-1).
2. Alinhar os campos do `spec-closed` entre ADR:154-156 e a tabela e mover a tabela para Decision (L-a).
3. Os lows N-2 a N-4 e L-i podem entrar na mesma revisão editorial. Depois, gerar um novo snapshot de hashes.

Todas as specs continuam draft e a ADR continua Proposed. Não alterei, deleguei, atestei nem fechei nada, e não emiti pose-draft.
