**Parecer: approved para planejamento.** As correções de `opus-r5.md` foram aplicadas no texto do snapshot r6. Não encontrei contradição atual material. O que resta são três lacunas de readiness e um ajuste editorial opcional na ADR. Todas as specs seguem draft e a ADR segue Proposed.

## Escopo e limites

- **Leitura:** li o `pose-dist/AGENTS.md`, `opus-r5.md`, `opus-r5-disposition.md` e, por inteiro, discovery, archive e a ADR. Do relatório li :224-259 e procurei os pontos de :370 e :445-474. Também conferi `pose-mcp/internal/cli/scaffold.go`. O `AGENTS.md` da raiz não foi lido, porque a chamada Bash que o lia foi negada.
- **Integridade:** o `sha256sum` atual dos oito documentos bate com os oito hashes de `planning-subject-r6.json`.
- **Não verificado:** catalogue, ledgers, packs e regression. A disposição r5 não diz que eles mudaram, mas também não li esses arquivos.
- **Não executado:** lint, ready-check, index, verify, check e testes. Não confirmo os artefatos `planning-*-r6.json` e não declaro gate global verde. O baseline tem 19 erros antigos e a publicação final ainda vai ser registrada.
- Não fiz nova exploração de performance e não cobrei testes de features futuras.

## Status das correções

| Item | Status | Onde está no texto atual |
|---|---|---|
| **N-1** (R3 e inferência CLI/MCP unificada) | **fixed** | R3 (discovery:34) agora cobre "CLI or negotiated spec-discovery/v2 MCP". discovery:51 e :59 declaram a mesma inferência ("inclusive status misto → all"), e a frase oposta saiu. A ordem é status → `--storage archived` → `--recent/--since` → active, igual em discovery:59, :62 e report:228-230 e :237. A Strategy (discovery:122) testa `status=done → historical` e `[done,draft] → all`, com paridade CLI/MCP nos nove quadrantes. Status + `storage=archived` que infere active cai no erro da matriz (:55), então o caso é determinístico. |
| **L-a** (campos do `spec-closed` e posição da tabela) | **fixed** | ADR:154-157 e a linha da tabela em ADR:316 agora trazem os mesmos campos: identidade, contexto, source revision/path/blob, pre e post digest, delta exato e observações. A referência ao prepare está em :158-159. archive:91 lista a união dos campos de close-prepared e spec-closed, sem conflito. A tabela foi para `### Eventos e seleção de lote` (ADR:309-327), dentro de `## Decision`, antes de Consequences (:329). report:257 nomeia "evento spec-closed com schema spec-close-record/v1". |
| **N-2** (saída de `blocked-item`) | **fixed** | ADR:319 traz o evento `plan-amended` na tabela. ADR:327 e archive:101 definem a saída: novo preview/digest, autoridade e contexto validados, exclusão só de item anterior a location-committed, evento causal com ambos os digests, itens A3/A4 preservados e sem rollback implícito, A5 único do lote residual e item excluído de volta como candidato. O teste blocked-item → amend → A5 está nomeado. Como o amend ocorre na mesma operação, ele não fere a barreira (ADR:261-263). |
| **N-3** (ignore por instância) | **fixed** | R16 (archive:49) e archive:89 exigem verificação com `git check-ignore`: journals e snapshots não ignorados, lock e staging ignorados, e adoção recusada se falhar. "O motor atual não gera .gitignore" substituiu a menção à distribuição/scaffold. Continua declarado `cli/scaffold.go` (archive:117), mas esse arquivo implementa `cmdNewSpec` (`scaffold.go:51`), que R10 e R17 obrigam a mudar para detectar identidades nas duas árvores e consultar a barreira. É artefato legítimo, não o template inexistente; a premissa do item 2 de N-3 na r5 estava parcialmente errada. O `.gitignore` em archive:107 é o do próprio pose-dist como instância, e o gate do Harne8 continua separado (archive:180). |
| **N-4** (testes fora da Strategy) | **fixed** | Os critérios de MCP v2 e dos fixtures Conductor estão na Strategy (discovery:122). Follow-ups (discovery:141) ficou só com a frase de nenhum follow-up adicional. |
| **L-i** (editorial) | **fixed** | A pontuação em discovery:51 e report:237 foi corrigida. "Precedência abaixo" virou "precedência definida nesta proposta". report:472-474 registra as rodadas 4 e 5, o snapshot r4-clean, os hashes r5 e a ressalva de que a resposta autoral não presume aprovação. |

## Lacunas de readiness (não são contradições)

1. **Item bloqueado já committed:** se o item divergente já passou de location-committed, ADR:327 só prevê "reparação específica governada", sem formato definido. A barreira do projeto fica retida até isso existir. Fixar no readiness o evento ou comando de reparação, ou declarar que a operação fica pendente até intervenção do owner.
2. **Formato do journal:** ADR:311 diz "envelope spec-relocation/v1, exceto o payload spec-closed". Falta deixar claro se o `spec-closed` também usa o envelope com payload próprio ou se tem formato diferente. Falta ainda dizer que o evento `complete` (ADR:323) referencia o digest do plano vigente depois de um `plan-amended`.
3. **Parâmetros temporais no MCP v2:** "a mesma inferência" (discovery:59) supõe `recent`/`since` no MCP v2, mas o schema desses parâmetros não está fixado. Isso cabe no item de discovery:95 (schemas antes do start).

## Ajuste editorial opcional

ADR:130-133 descreve a inferência só "Sem visibility explícito na CLI". Não contradiz R3, que é a regra normativa, mas para a ADR ficar em paridade com a spec basta trocar por "na CLI e no MCP v2 negociado".

## Inconsistências atuais × gates futuros

- **Inconsistências atuais materiais:** nenhuma.
- **Gates futuros bem especificados, não executados e não cobrados agora:** whitelist de M-a, clone limpo, verificação do check-ignore, blocked-item → amend → A5, matriz de nove quadrantes com paridade CLI/MCP, fixtures Conductor, fronteiras C0/A1–A5b, reconstrução no merge e o gate do Harne8 com três testes nomeados (archive:180).

Não alterei, deleguei, atestei nem fechei nada, e não emiti pose-draft.
