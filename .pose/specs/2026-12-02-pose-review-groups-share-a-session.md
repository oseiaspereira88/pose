---
slug: pose-review-groups-share-a-session
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on:
remediates:
priority: 6
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:review-groups-share-a-session
---

# Spec: Revisões de specs correlatas agrupadas numa sessão do revisor

## 1. Intent

### Goal

As specs pendentes de revisão podem ser agrupadas por correlação e revisadas numa mesma sessão do agente revisor: cada bundle continua sendo selado, revisado e concluído por si, mas a sessão que já leu o código e a matriz comuns continua de um membro para o próximo.

### Business value

Um lote de revisões adiadas (25 specs em 2026-12-02) custava uma sessão fria por spec, cada uma relendo o mesmo código, a mesma matriz e os mesmos resultados. Pedido do mantenedor em 2026-12-02: reaproveitar os artefatos da revisão no lote e agrupar as specs correlatas, para que reaproveitar a sessão faça sentido.

### Constraints

Independência e procedência não mudam: cada run tem o próprio registro, transcript, rascunho e conclusão, atribuídos ao seu bundle; nada concluído para um escopo conta como evidência de outro.

### Non-goals

Uma revisão única que aprove vários escopos; agrupamento automático sem um comando explícito.

## 2. Requirements

- R1: `pose review groups` propõe grupos das specs em andamento por correlação (`depends_on`, artefatos declarados em comum, afinidade de artefatos e de nome para quem ficaria sozinho), com no máximo seis membros e o comando que roda cada membro.
- R2: (retirado: selar os membros a partir de uma única validação e de uma geração do índice, com evidência atribuível a cada checkout, é a R1 e a R2 de `pose-batch-review-checks-out-the-batch-head`.)
- R3: `pose delegate review --group <nome> <escopo>...` roda os membros em ordem num único processo e grava o grupo em cada run; a partir do segundo membro, em qualquer rodada, cada um continua a sessão do membro anterior desse mesmo processo quando o agente e o fornecedor são os mesmos e a sessão pode ser retomada, e senão abre uma sessão nova e grava o motivo. Um membro rodado sozinho com `--group` registra o grupo e abre a própria sessão em qualquer rodada. Revisado sem `--group`, um escopo segue o encadeamento das próprias rodadas, como sempre.
- R4: O brief de um membro que continua a sessão traz, como texto do motor (não como nota do implementador), que é outro escopo, julgado só pelas próprias evidências, e que o checkout pode estar em outro commit; uma sessão nova, a continuação do próprio escopo, uma retomada ou um handoff não recebem essa seção.
- R5: (retirado: a medição de tempo e consumo do lote é a R5 de `pose-batch-review-checks-out-the-batch-head`, onde o lote passa a ser revisável.)

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/cli/delegate_review_batch_head_test.go
- modified: pose-mcp/internal/cli/delegated_review_expired_session_test.go
- created: pose-mcp/internal/cli/delegate_review_group_test.go
- created: pose-mcp/internal/cli/review_groups.go
- created: pose-mcp/internal/pose/review_groups.go
- created: pose-mcp/internal/pose/review_groups_test.go
- modified: pose-mcp/internal/cli/delegate.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/review_closeout.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_run_provenance_test.go
- modified: pose-mcp/internal/pose/review_rounds.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/module_discovery.go
- modified: pose-mcp/internal/pose/delegated_review_adoption.go
- modified: pose-mcp/internal/pose/delegation_release_test.go
- modified: pose-mcp/internal/pose/delegation_active.go
- modified: pose-mcp/internal/pose/delegation_release.go
- modified: pose-mcp/internal/pose/delegated_review_escalation.go
- modified: pose-mcp/internal/pose/action_request.go
- modified: pose-mcp/internal/cli/delegate_rounds_test.go
- created: .pose/specs/2026-12-02-pose-review-groups-share-a-session.md
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- created: pose-mcp/internal/cli/delegate_cancel_display_test.go
- modified: pose-mcp/internal/pose/review_conclusions.go
- created: pose-mcp/internal/pose/escalation_lock_cancel_test.go

### Delivery targets
- capability:review-groups-share-a-session module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/delegate.go

### Accepted limits
- L1: Uma perda global no ledger de runs (testemunha ilegível, reserva de tentativa ausente) bloqueia o planejamento de qualquer revisão, inclusive de um membro de grupo cujo antecessor é de outro escopo. Aceito porque é o comportamento fail-closed que as rodadas já têm: uma perda pode afetar qualquer escopo e não é atribuída com segurança.
- L2: A exclusão do caminho do checkout de uma sessão continuada usa o diretório temporário do processo (`TMPDIR`); dois processos com raízes diferentes não são coordenados. Aceito porque desde a D16 só o processo que roda o grupo continua a sessão dele, e as rodadas de um escopo já tinham essa mesma regra.
- L3: Sem procedência, um run que falhou conta como lançado, porque um sinal e uma falha antes do lançamento deixam o mesmo código -1. Aceito porque é o lado seguro: o próximo membro abre sessão nova em vez de repetir uma continuação que pode ter sido recusada.
- L4: Um motor anterior a esta spec não lê registros de runs de grupo: descarta o campo, recusa os ids gravados com ele (antes de 2026-12-03) e não reproduz a seção de grupo do brief. Aceito porque voltar o motor para trás de um formato de registro não é operação suportada; quem volta precisa manter esta versão ou mover os registros de grupo.
- L5: (retirado pela D16: não há mais reserva de sessão entre processos, e só o processo do grupo continua a sessão.. Aceito porque o caso deixou de existir.)
- L6: (retirado pela D16: não há mais arquivo de reserva de sessão.. Aceito porque o caso deixou de existir.)
- L7: (retirado pela D16: nenhum outro processo entra na sessão de um grupo.. Aceito porque o caso deixou de existir.)
- L8: A checagem de que outro run continuou a sessão do membro anterior lê o histórico no planejamento do membro; uma rodada comum do mesmo escopo despachada em paralelo ao processo do grupo, entre essa leitura e o lançamento, não é vista. Aceito porque a D16 entrega a sessão de um grupo a um único processo, e despachar ao mesmo tempo, por fora, uma rodada que continua essa sessão é uso fora do contrato; o caso sequencial é coberto.

## 5. Decisions
- D1: A continuação de grupo reusa a maquinaria do encadeamento de rodadas (`ReviewThread`, retomada pelo comando de resume do agente, checkout no caminho do run anterior). Como numa rodada continuada, o checkout é recriado no mesmo caminho no commit do bundle novo, que pode diferir do que a sessão leu: cada bundle tem como commit de checkout a cabeça do próprio change set, então exigir o mesmo commit impediria quase toda continuação (medido ao selar o lote de 2026-12-02). A nota de grupo avisa e pede para reler o que for citado.
- D2: O grupo é nomeado por quem roda (`--group`), e o motor acha o último run concluído do grupo. Rodar um grupo é chamar a mesma linha para cada membro, em ordem; nenhum laço novo de execução.
- D3: A proposta de grupos liga specs por `depends_on` e por artefatos em comum (Jaccard ≥ 1/4, ignorando caminhos que mais de um terço das specs declara); quem ficaria sozinho entra no grupo de maior afinidade (artefatos em comum, inclusive os comuns, e palavras do slug) que tenha espaço. A proposta é uma sugestão: os membros podem ser rodados em qualquer agrupamento.

- D4 (rodada 1 de revisão): a seção de grupo é derivada só de campos gravados no run (grupo, thread, rodada), como a seção de handoff, e o verificador de procedência a reproduz; um handoff de um membro que continuou a sessão abre sessão nova; uma sessão já recusada pelo provedor, para este bundle ou para outro membro que continuava o mesmo run, não é tentada de novo; um run do grupo ainda sem fim segura a sessão; o antecessor é escolhido pelo instante de fim, lendo os registros sem verificar todos os transcripts, e só o transcript do escolhido é conferido; os nomes propostos levam a data (`review-AAAAMMDD-N`), para que uma proposta nova não reabra a sessão de um lote antigo; o corte de caminhos comuns é exatamente "mais de um terço das specs abertas".

- D5 (rodada 2 de revisão): o antecessor de um grupo que não pode ser continuado (transcript ausente ou danificado) não bloqueia o membro: ele abre sessão nova e grava o motivo; uma recusa do provedor conta só para o mesmo antecessor; o antecessor do mesmo escopo nunca é continuado como membro de grupo; um run que perde a disputa pelo caminho da sessão depois de planejado falha antes de começar, em vez de retomar a mesma sessão que outro membro usa; o diretório de runtime vem direto do antecessor escolhido; a prévia (`--dry-run`) mostra o modo da sessão e o argv de retomada; a proposta recusa slug inválido, lista só os links entre membros do próprio grupo, e devolve falhas em JSON (o nome dos grupos, aqui proposto por minuto, passou a dia e membros na D7).

- D6 (rodada 3 de revisão): um run continuado que perde o caminho da sessão depois de planejado, membro de grupo ou rodada seguinte, segue no próprio diretório com uma sessão nova (thread, brief e procedência refeitos), sem falhar (R3 de `pose-review-resume-runtime-dir-followups`) e sem dividir a sessão com quem tomou o caminho; uma falha anterior ao lançamento do agente não conta como recusa do provedor; o antecessor só é continuado se o próprio registro concordar com a testemunha e nenhum achado do ledger o citar; specs com artefatos malformados saem da proposta; o nome do grupo leva o digest dos membros; a prévia usa o marcador de sessão só quando há continuação; erros de uso com `--json` saem em JSON. A R2 passou para a spec do lote: sem o checkout no HEAD do lote, nenhum caminho de produção atribui a validação compartilhada a checkouts diferentes.

- D7 (rodada 4 de revisão): o despacho relê o último run concluído do grupo e, se ele mudou depois do plano, abre sessão nova; um run sem procedência só conta como lançado se deixou código de saída; o grupo fica fora da identidade do run (um motor que descarta o campo deriva o mesmo id; a testemunha, sobre os bytes do registro, ainda o amarra), e um run de grupo gravado antes dessa regra, com o id derivado com o grupo, continua aceito; o nome do grupo leva 64 bits do digest dos membros; a dica de uso explica como selar cada membro até a revisão no HEAD do lote.
- D8 (rodada 4): os limites aceitos estão em `### Accepted limits` (L1–L5), que o brief sela para o revisor.
- D9 (rodada 5 de revisão): a releitura do grupo acontece depois de tomar o diretório de runtime do antecessor, e uma continuação do mesmo antecessor que falhou depois do plano também leva a uma sessão nova; um run sem procedência volta a contar como lançado (L3); o diretório substituto é removido quando a preparação da sessão nova falha.

- D10 (rodada 6 de revisão): um membro que continua uma sessão reserva essa sessão com exclusividade (arquivo de reserva na raiz temporária, L2) até publicar o próprio registro, e quem encontra a reserva abre sessão nova; um componente maior que um grupo é dividido na ordem de uma travessia das ligações; a remoção do diretório substituto não usado é a limpeza do run e o seu erro sai no resultado da operação; os mesmos membros no mesmo dia recebem o mesmo nome, de propósito, e membros diferentes outro.

- D11 (rodada 7 de revisão): o membro toma a reserva da sessão antes de reler o histórico do grupo, relê sob a reserva e falha fechado (sessão nova) se o histórico não for lido por completo; libera a reserva só quando o próprio registro é publicado, e uma publicação não confirmada mantém a reserva (L6); qualquer falha ao criar a reserva que não seja "já existe" leva a sessão nova; a guarda vale só para a primeira rodada que continua outro escopo, e uma rodada seguinte do membro segue o próprio encadeamento; cada grupo proposto cresce a partir de um membro pelas próprias ligações, e o nome usa os membros ordenados.

- D12 (rodada 8 de revisão): a retomada de um membro interrompido que continuava a sessão do grupo também toma a reserva da sessão e a mantém até publicar; como uma retomada não troca de sessão, uma sessão reservada por outro run recusa a retomada até ele publicar; a sessão nova guarda o motivo exato (inclusive o antecessor que ficou inutilizável) e diz em que diretório começou.

- D13 (rodada 9 de revisão): a retomada de um membro cuja sessão outro run reserva é recusada no planejamento, antes de reservar a continuação, e pode ser retomada quando a reserva sai; sob a reserva, a retomada para se outra continuação do mesmo antecessor já foi publicada como recusada pelo provedor. Rodadas seguintes do próprio escopo concorrendo com membros de grupo pela mesma sessão ficam no limite L7.

- D14 (rodada 10 de revisão): a retomada de um membro toma a reserva da sessão logo depois de replanejar, antes da reserva única de continuação, e relê as recusas sob ela; a checagem de disputa no planejamento vem depois das respostas de continuação existente ou pendente; um grupo com runs mas nenhum concluído dá o motivo da sessão nova; uma rodada seguinte de um escopo não retoma a sessão do run anterior se outra continuação dele, de qualquer escopo, foi recusada pelo provedor.

- D15 (rodada 11 de revisão): a reserva passa a ter a identidade estável da sessão do provedor (o digest da sessão), não o id do run anterior, e cobre todos os runs que continuam a mesma sessão ao longo de uma cadeia; as recusas são procuradas pela mesma sessão; a retomada que perde a disputa pela reserva replaneja e devolve a continuação pendente ou já gravada; a prévia e o planejamento da retomada consideram a reserva e as recusas publicadas.

- D16 (decisão do mantenedor, 2026-12-03, depois de 12 rodadas sem convergência): um único processo é dono da sessão de um grupo. Só o `pose delegate review --group <nome> <escopo>...` em execução passa a sessão de um membro ao seguinte, a partir do run que acabou de rodar, em memória; um membro avulso, a retomada de um membro interrompido e qualquer outro processo não entram na sessão do grupo. Com isso saem do motor a reserva de sessão entre processos, a releitura do grupo e das recusas no despacho, a busca do antecessor no histórico e a checagem de disputa na retomada (D5 em parte, D7 em parte, D9 a D15); ficam a seção de grupo no brief (D4), o grupo fora da identidade do run (D7), a sessão nova de quem perde o caminho do checkout (D6) e a recusa vista por outra continuação do mesmo run, que vale para as rodadas (D14). A concorrência continua entre grupos e entre specs fora de grupo; dentro de um grupo os membros já eram sequenciais, porque uma sessão revisa um bundle por vez.

- D17 (rodada 13 de revisão): a retomada de um membro que continuou a sessão do grupo é recusada fora do processo do grupo, com o comando que revisa o escopo de novo numa sessão própria; um membro não continua a sessão do anterior se outro run a continuou depois (uma rodada do próprio escopo, uma continuação recusada); um sinal interrompe o grupo inteiro e os membros seguintes saem como não iniciados; com `--json`, um único documento `pose.delegate.group/v1` relata todos os membros; o `--dry-run` de grupo mostra um membro, porque a continuidade depende do resultado real; quando o membro anterior não produziu run, o seguinte grava o motivo.

- D18 (rodada 14 de revisão): o contexto do sinal do grupo chega à preparação e ao despacho de cada membro, e um membro cujo grupo já foi interrompido não começa; uma continuação que falhou antes de o agente começar não conta como sessão movida; os membros não iniciados por interrupção aparecem também no modo texto. Uma rodada comum do escopo despachada ao mesmo tempo que o processo do grupo fica no limite L8.

- D19 (rodada 15 de revisão): o transcript do membro anterior é verificado antes de continuar a sessão dele; a rodada seguinte de um escopo não retoma a sessão do run anterior quando outro escopo a continuou depois (um membro de grupo que avançou a sessão, concluído ou recusado) e diz por quê; um membro interrompido durante a preparação não registra pedido de escalonamento nem planeja o despacho.

- D20 (rodada 16 de revisão): uma continuação de outro escopo interrompida depois de lançada também avançou a sessão, e a rodada seguinte não a retoma; o escalonamento por falta de agente recebe o contexto do despacho e não publica nada quando ele foi cancelado.

- D21 (rodada 17 de revisão): o marcador de um run ativo guarda o run cuja sessão ele continua e o grupo, e a liberação de um run parado grava esse vínculo, para que a rodada seguinte veja que a sessão foi usada; um pedido de escalonamento publicado enquanto o despacho era interrompido é relatado com o seu id, em vez de sumir atrás do código 130.

- D22 (rodada 18 de revisão): o escalonamento confere o cancelamento já na entrada e de novo sob a trava, logo antes de abrir o pedido; quando um run troca para sessão nova depois de escrever o marcador ativo, o marcador deixa de registrar a continuação planejada, para que uma liberação depois de uma parada forçada não grave um vínculo falso.

- D23 (rodada 19 de revisão): o cancelamento chega à borda da gravação protegida do pedido de escalonamento (`OpenActionRequestContext`, conferido sob a guarda de escrita, logo antes de criar o diário); as escritas do marcador ativo (heartbeat e troca de continuação) são serializadas no processo, e a troca é confirmada antes de lançar a sessão nova, ou o run não começa; `depends_on: spec:<slug>` liga as specs como o slug simples.

- D24 (rodada 20 de revisão): o cancelamento é conferido no último ponto antes de o diário do pedido existir (`openPreparedActionContext`, logo antes do `CreateExclusive`); a proposta lê `depends_on` pela gramática compartilhada de referências, ligando `xref:<projeto local>/spec:<slug>` como o slug simples e nunca uma spec de outro projeto.

- D25 (rodada 21 de revisão): `pose review groups` resolve a identidade do projeto pelo resolvedor compartilhado (binding de roots, arquivo do projeto ou nome derivado) e para com o erro, inclusive no documento JSON, quando ela não pode ser resolvida.

- D26 (rodada 22 de revisão): um membro rodado sozinho com `--group` abre a própria sessão também da segunda rodada em diante, porque a sessão de um escopo que passou por um grupo pode ter sido avançada pelo processo do grupo; o encadeamento comum das rodadas continua para revisões sem `--group`. Uma interrupção durante a espera de cota sai com o código e o diagnóstico das demais interrupções antes do despacho.

- D27 (rodada 23 de revisão): dentro de uma invocação de grupo, todo membro, em qualquer rodada, continua só a sessão do membro que o mesmo processo rodou antes dele, e o primeiro membro abre a própria sessão; a seção de grupo do brief acompanha toda continuação de grupo, em qualquer rodada; o transcript do antecessor é verificado uma vez; um membro sem run depois de um sinal sai como interrupção; a sinopse da ajuda separa a forma de grupo das opções que ela recusa.

- D28 (rodada 24 de revisão): uma continuação da sessão de outro escopo é lida dos registros selados (o escopo do run continuado difere do escopo do run) e vale em qualquer rodada: ela nunca é retomada fora do processo do grupo, uma rodada comum seguinte do mesmo escopo abre sessão nova, e só ela recebe a seção de grupo, também na verificação, de modo que registros de motores anteriores, em que um membro agrupado da rodada 2 continuou o próprio escopo sem seção, continuam verificando. O transcript do antecessor é verificado uma vez por decisão de planejamento, sem cache global.

- D29 (rodada 25 de revisão): para saber se um run continuou outro escopo, o motor lê só o escopo gravado do run continuado, sem a linhagem e os transcripts daquele escopo; a perda de um transcript de outro run desse escopo não invalida a prova nem o planejamento do membro.

- D30 (rodada 26 de revisão): se um run ainda vale (`ReviewRunRecordStands`, usado na emissão e na verificação de provas) é lido dos registros de todos os runs, para a substituição, e do transcript do próprio run; a perda do transcript de outro run não o derruba. A linhagem de uma prova continua lida por escopo. Um escopo isolado entra no grupo de maior afinidade só depois da divisão dos grupos grandes, quando um grupo com vaga conta (D3). Os dois testes reprovam no código anterior.

- D31 (rodada 27 de revisão): os specs deixados sozinhos são encaixados pelo par spec→grupo de maior afinidade entre todos, um por vez, até nenhum ter afinidade; a ordem dos grupos não decide onde um spec vai.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Teste de ponta a ponta com o agente falso de rodadas (sessão e resume), teste de unidade das condições de continuação e da proposta de grupos.

### Requirement trace
- R1 [satisfied] test:TestProposeReviewGroupsSmallBatchAndCommands
- R2 [withdrawn: movido para as R1 e R2 de pose-batch-review-checks-out-the-batch-head]
- R3 [satisfied] test:TestReviewGroupThreadContinuesOnlyAContinuableSession
- R4 [satisfied] test:TestReviewGroupHandoffAndSection
- R5 [withdrawn: movido para a R5 de pose-batch-review-checks-out-the-batch-head]

### Execution log
- 2026-12-08 (rodada 14 do lote, primeiro lote pelo motor, sob a regra de convergência da política): 0 achado(s) julgados pelo mérito ficam follow-ups (nenhum é alto do código desta spec nem regressão declarada das correções recentes).
- 2026-12-07 (revisão em lote, rodada 12, de confirmação; os runs que o limite interrompeu foram retomados na própria sessão): nenhum achado é alto ou regressão das correções recentes (o N34 da autocrlf aponta o commit 075f43443, de 2026-12-04, anterior a elas); todos ficam follow-ups.
- 2026-12-07 (revisão em lote, rodada 11, de confirmação; conclusões registradas depois da correção do orçamento do ledger, spec `pose-review-ledger-read-budget-scales`): N3201 e N3202 reabrem a falta de sinal de recusa do vendor, já adiada; ficam follow-ups com os demais.
- 2026-12-06 (revisão em lote, rodada 9; o mantenedor decidiu corrigir os médios concretos e fazer a rodada 10 como rodada de confirmação): batch-preflight-error-loses-group-results — uma falha na checagem prévia do HEAD do lote sai como documento de grupo, com o membro que falhou e todos os não iniciados (teste). nonrefusal-retried e last-attempt-prevents-fresh-session reabrem N30A/N30B, adiados por falta de sinal de recusa do vendor; ficam follow-ups com os demais.
- 2026-12-06 (revisão em lote, rodada 8, sob a regra de convergência com a reclassificação pelo implementador decidida pelo mantenedor: baixos e follow-ups já adiados com motivo e reabertos continuam follow-ups): N30C — a interrupção da checagem prévia nomeia cada membro também no texto. N30A e N30B: nenhum vendor dá um sinal de recusa de sessão, então a nova tentativa segue a forma de recusa (lançado, saída não zero, sem rascunho, sem causa de captura ou contenção) e fica sob o teto de tentativas; ficam follow-ups até haver o sinal. N30D–N30I ficam follow-ups.
- 2026-12-06 (revisão em lote, rodada 7, sob a regra de convergência; os não bloqueantes julgados pelo mérito): N29-A — só uma continuação recusada pelo agente é revisada de novo (lançada, saída maior que zero, sem rascunho, interrupção nem causa de captura ou contenção), e o JSON guarda o resultado recusado ao lado do novo (teste de classificação); N29-B — a sessão nova é uma nova tentativa sob o teto configurado, e sem tentativa sobrando o membro relata a recusa em vez de uma revisão nova; N29-C — um sinal durante a checagem do HEAD do lote marca todos os membros como não iniciados e sai com 130; N29-D — a ajuda de `--group` e o manual descrevem a continuação, a sessão nova e a recusa.
- 2026-12-06 (follow-ups da rodada 6 julgados pelo mérito, spec `pose-follow-ups-judged-on-merit`): corrigidos group-signal-masks-exit (a interrupção vence o código de saída do grupo, e os resultados dos membros ficam) e group-hint-still-assumes-per-member-validation (o hint explica `--batch-head` e a preparação por membro). Fica group-route-ignores-signal (o roteamento lê só a política, sem processo externo; passar o contexto por ele não muda o que um sinal interrompe hoje).
- 2026-12-06 (revisão em lote, rodada 6, run rrn-f62dd5e08379eadb, sob a regra de convergência): provider-expiry-leaves-group-member-failed (R3) — um membro cuja continuação da sessão anterior é recusada no lançamento é revisado de novo, uma vez, em sessão nova que cita o run recusado; a tentativa falha continua registrada (fixture ajustada). Os não bloqueantes ficam como follow-ups.
- 2026-12-05 (revisão em lote, rodada 5, run rrn-573d6198b28c600e, sob a regra de convergência do mantenedor): nenhum bloqueio; o médio e os baixos ficam como follow-ups.
- 2026-12-04 (revisão em lote, run rrn-ebe59f00d79cecea): `FailedContinuation` só conta a continuação do antecessor que a rodada retomaria; uma continuação de grupo recusada, de outro escopo, no mesmo bundle, não força sessão nova (teste com o caso). O manual sobre colisão tardia do caminho do checkout fica como follow-up, junto com o follow-up de documentação já aberto.
- 2026-12-04 (rodada 27, contada pelo motor como 26): 3 achados anteriores corrigidos; 1 bloqueio novo (baixo), tratado em D31.
- 2026-12-04 (rodada 26, contada pelo motor como 25): 2 bloqueios novos, tratados em D30.
- 2026-12-04 (rodada 25, contada pelo motor como 24): 11 achados anteriores corrigidos; 1 bloqueio novo, tratado em D29 (o teste reprova sem a correção).
- 2026-12-04 (rodada 24, contada pelo motor como 23): 11 achados anteriores corrigidos; 4 bloqueios novos, tratados em D28, e a dica e o texto de R3/R4 alinhados.
- 2026-12-03 (rodada 23, contada pelo motor como 22): 1 bloqueio novo e 12 follow-ups (5 deles os limites declarados); o bloqueio e os follow-ups baratos tratados em D27.
- 2026-12-03 (rodada 22, contada pelo motor como 21): 1 bloqueio novo e 1 follow-up, tratados em D26.
- 2026-12-03 (rodada 21, contada pelo motor como 20): 8 achados anteriores corrigidos; 1 bloqueio novo, tratado em D25.
- 2026-12-03 (rodada 20, contada pelo motor como 19): 2 bloqueios novos, tratados em D24.
- 2026-12-03 (rodada 19, contada pelo motor como 18): 3 bloqueios novos, tratados em D23. Antes desta rodada, o `pose index` voltou a fechar com a spec `pose-index-streamed-budget-follows-history`.
- 2026-12-03 (rodada 18, contada pelo motor como 17): 2 bloqueios novos, tratados em D22.
- 2026-12-03 (rodada 17, contada pelo motor como 16): 2 bloqueios novos, tratados em D21.
- 2026-12-03: a rodada 17 parou de novo no `validate` por `TestOneReleaseRunsAtATime`. Causa: `flock` repassava o descritor travado ao `sleep` filho, e o teste só esperava o `flock`; sob carga o `sleep` morto segurava a trava por um instante. Corrigido com `flock -o`; 30 execuções seguidas passam.
- 2026-12-03 (rodada 16, contada pelo motor como 15): 2 bloqueios novos, tratados em D20.
- 2026-12-03 (rodada 15, contada pelo motor como 14): 3 bloqueios novos, concretos, tratados em D19.
- 2026-12-03 (rodada 14, contada pelo motor como 13): 4 bloqueios novos, 3 corrigidos em D18 e 1 declarado em L8. A primeira tentativa desta rodada foi interrompida pelo sistema por falta de memória antes de publicar; foi retomada depois de liberada a memória.
- 2026-12-03 (rodada 13, contada pelo motor como 12, primeira depois da D16): 10 achados anteriores superados, 19 parciais; 6 bloqueios novos, concretos, no laço do CLI e nas bordas do dono único, tratados em D17.
- 2026-12-03 (rodada 12, contada pelo motor como 11): 6 bloqueios novos, todos de coordenação entre processos que continuam a mesma sessão (dono da reserva num diretório compartilhado, namespace do fornecedor, recusa sem digest, retomada antes da reserva, diagnósticos). Em vez de corrigir, o mantenedor adotou a D16, que remove essa coordenação.
- 2026-12-03 (rodada 11, contada pelo motor como 10): 4 bloqueios novos, tratados em D15. Uma tentativa anterior da rodada falhou no `validate` por `TestOneReleaseRunsAtATime`, que passa 20 vezes isolado e falha sob a carga da matriz (follow-up).
- 2026-12-03: `pose-mcp/internal/pose/module_discovery.go` entrou no change set só por `gofmt` (o arquivo estava fora do formato); nenhuma mudança de comportamento.
- 2026-12-03 (rodada 10, contada pelo motor como 9): os demais itens são os limites e o follow-up do manual, reconhecidos; 4 bloqueios novos, tratados em D14, com testes de ponta a ponta para os casos sequenciais.
- 2026-12-03 (rodada 9, contada pelo motor como 8): 3 corrigidos, 2 parciais, 16 não corrigidos (os limites L1–L6 e o follow-up do manual, reconhecidos como tal); 3 bloqueios novos de concorrência, 2 tratados em D13 e 1 declarado em L7.
- 2026-12-03 (rodada 8, contada pelo motor como 7): 10 achados anteriores corrigidos; os restantes são os limites L1–L6 e o follow-up do manual, reconhecidos como tal; 2 bloqueios novos, tratados em D12.
- 2026-12-03 (rodada 7, contada pelo motor como 6): os limites L1–L6 foram aceitos como follow-ups; 6 bloqueios novos (ordem da reserva da sessão, divisão de grupos, nome) tratados em D11; a cobertura do manual ficou como follow-up.
- 2026-12-03 (rodada 6, contada pelo motor como 5): 3 achados anteriores corrigidos, 3 parciais, 7 superados; os limites L1–L5 foram aceitos como follow-ups; 4 bloqueios novos, tratados em D10.
- 2026-12-03 (rodada 5, contada pelo motor como 4): 7 achados anteriores corrigidos, 5 parciais, 2 não corrigidos (limites da D8 sem selagem no brief); 6 novos, tratados em D9 e nos limites L1–L5. Uma regressão da rodada 4 (ids de runs de grupo já gravados) foi corrigida antes desta rodada.
- 2026-12-03 (rodada 4, contada pelo motor como 3): 5 achados anteriores corrigidos, 6 parciais, 2 superados; 8 novos (7 bloqueios, 1 follow-up). Os concretos foram corrigidos (D7); os que pedem defesa contra configurações remotas viraram limites declarados (D8).
- 2026-12-03 (rodada 3, contada pelo motor como 2 porque os registros da rodada 2 ficaram no clone refeito): 9 achados anteriores corrigidos, 4 parciais, 1 superado; 9 novos (7 bloqueios, 2 follow-ups), tratados em D6.
- 2026-12-03 (rodada 2): o Codex contou 10 achados da rodada 1 como corrigidos, 1 superado e 3 parciais, e trouxe 12 novos (8 bloqueios, 4 follow-ups); todos tratados (D5), inclusive os follow-ups. O teste de ponta a ponta agora sela dois membros com commits de checkout diferentes a partir de uma validação. Duas tentativas falharam antes por um defeito do motor (CRLF lido sob o `core.autocrlf` pessoal), corrigido em `pose-worktree-check-ignores-personal-autocrlf`.
- 2026-12-02 (rodada 1): a revisão do Codex (gpt-6.2-sol) pediu mudanças com 13 bloqueios e 1 follow-up; todos foram tratados (D4), inclusive o follow-up dos nomes reaproveitados. O lote de 2026-12-02 mostrou que cada bundle tem o checkout na cabeça do próprio change set: a R2 passou a dizer o que de fato se compartilha (validação e geração do índice), e o lote revisável virou a spec `pose-batch-review-checks-out-the-batch-head`.
- 2026-12-02: no pose-dist, `pose review groups` propõe seis grupos para as 25 specs em andamento: desempenho de check e index (5), CI e matriz (3), entrega e lint (4), layout (6), configuração e paralelismo (3), integridade de revisão (3).
- 2026-12-08 — medium RetryUnconfirmedCleanup da rodada 15 corrigido: uma continuação recusada cuja limpeza não foi confirmada não é relançada ao lado dos recursos que podem ter ficado (TestOnlyARefusedContinuationIsRetried, que reprova sem a correção).
- 2026-12-11 (rodada 26, rejulgamento por mérito): G43PreflightText o texto nomeia cada membro não iniciado quando a verificação da cabeça do lote falha (asserção em TestBatchHeadGroupChecksEveryMemberFirst); G43CancelDisplay um membro cancelado antes de produzir run diz que o grupo foi interrompido; G43NameHint o hint diz que a sessão é da invocação e outro nome só identifica outro grupo; G43Manual o manual (en, pt-BR, dist) ganhou a seção de grupos de revisão. Ficam: G43Routing/G43Planning (roteamento e plano são chamadas locais do store sem contexto; o pai é conferido antes e depois, e levar o contexto exige mudar a API do planner), G43Affinity (custo cúbico só a partir de dezenas de escopos; o lote usa no máximo 3 por grupo), G43Unrelated (o hunk já publicado não é reescrito), G43L1-L8 (limitações aceitas na spec) e os fixtures G43Release/EscalationFixture/LaterRound/ProofFixture, que pedem um harness de contenção de checkout próprio.
- 2026-12-11 (rodada 26, rejulgamento por mérito): G43Cleanup um run concluído cuja limpeza não foi confirmada não tem a sessão continuada pelo membro seguinte; ele abre sessão nova e diz por quê (caso em TestReviewGroupThreadContinuesOnlyAContinuableSession, mutação morta). Ficam: G43Ceiling (o teto de tentativas é o limite de gasto do operador, e a N29-B decidiu que a nova sessão conta nele; a recusa é reportada), G43Refusal (sem proveniência do adaptador não há como separar recusa de outra falha positiva sem rascunho, a L3 da spec).
- 2026-12-11 (rodada 27, G44Refusal, G44Cleanup): um run continuado que falhou sem draft era tomado como recusa pelo que faltava, então um erro de provedor ou do motor podia virar recusa e disparar a nova sessão. A recusa agora precisa de uma resposta: uma mensagem nos eventos estruturados, sem evento de erro ou de limite de uso; num stream simples, a saída não vazia. A limpeza do run anterior só conta como confirmada quando ele registra um resultado de segurança completo e nada não confirmado; um run sem esse registro abre sessão nova. TestOnlyARefusedContinuationIsRetried e TestReviewGroupThreadContinuesOnlyAContinuableSession; as mutações reprovam. G44CancelDisplay, Routing e Planning repetem G43 já tratados na rodada 26.
- 2026-12-11 (rodada 27, G44Ceiling): uma continuação recusada é revisada de novo em sessão nova, mas se a continuação gastasse a última tentativa do bundle o fallback era negado pelo teto. O planejamento do thread agora abre a sessão nova de imediato quando só resta uma tentativa. TestReviewGroupThreadContinuesOnlyAContinuableSession (caso last attempt); a mutação reprova.
- 2026-12-11 (rodada 27, G44CancelDisplay): um sinal que chegava depois das verificações anteriores ao dispatch e antes de o run existir saía como falha genérica com exit 1. Agora o texto diz que foi interrompido antes de o run começar e o exit é 130; num grupo, o grupo mostra a própria mensagem. TestACancelledDispatchShowsTheInterruption, com o sinal disparado logo antes do dispatch; a mutação reprova.
- 2026-12-11 (rodada 27, follow-ups repetidos das rodadas 8, 9, 11 e 12 sobre a espera do lock da escalação): a escalação verificava o contexto antes do lock, mas esperava até 2 minutos por ele sem observar o cancelamento, e depois seguia para preparar o pedido. A espera agora termina com o contexto e o cancelamento é verificado de novo depois de obter o lock. TestAnEscalationLockWaitEndsWithTheContext; a mutação reprova.

## 7. Final Report

### Delivered scope
`pose review groups` propõe grupos de specs correlatas, com um comando por grupo; `pose delegate review --group <nome> <escopo>...` revisa os membros em ordem num único processo, que é o único a passar a sessão de um membro ao seguinte, em qualquer rodada; um membro rodado sozinho com `--group` registra o grupo e abre a própria sessão; o brief de um membro que continua a sessão traz a seção de grupo escrita pelo motor; e as bordas (interrupção, retomada, liberação de run parado, escalonamento cancelado) não continuam nem gravam o que não aconteceu.

### Validation
Teste de ponta a ponta com o agente falso de rodadas, testes de unidade das condições de continuação e da proposta de grupos.

### Follow-ups
- [open] R3 (batch review round 12, N3301). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3 (batch review round 12, N3302). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The root and distributed manuals omit group invocation, process ownership and cold fallback (batch review round 12, N3303). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The checkout contention, marker and stalled-release fixtures are separate (batch review round 12, N3304). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Escalation waits for a non-cancellable lock and can prepare a request after cancellation (batch review round 12, N3305). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The cancellation fixture cancels before entry (batch review round 12, N3306). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] An empty dispatch result after cancellation still renders a generic member error while the outer JSON reports exit 130 (batch review round 12, N3307). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Later-round tests exercise thread selection and display (batch review round 12, N3308). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The record-standing test and the CLI transcript-loss display fixture do not exercise signed issuance and replay of a grouped member after foreign transcript loss together (batch review round 12, N3309). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Routing does not receive group cancellation (batch review round 12, N3310). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Text-mode batch preflight failure reports only the error (batch review round 12, N3311). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The proposal says to change the group name to start a distinct group (batch review round 12, N3312). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Commit abc5b1327 attributes a formatting-only module discovery hunk to review groups (batch review round 12, N3313). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] L1 covers global witness or reservation loss blocking planning (batch review round 12, N3314). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] L2 covers checkout exclusion rooted in the process temporary directory (batch review round 12, N3315). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] L3 covers counting an unprovenanced failed run as launched (batch review round 12, N3316). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] L4 covers older engines that cannot reconstruct grouped brief bytes or read historical grouped IDs (batch review round 12, N3317). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] L8 covers an ordinary continuation started after the group reads history and before the next launch (batch review round 12, N3318). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Affinity placement recomputes every singleton-to-group pair after each merge (batch review round 12, N3319). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3 (batch review round 11, N3201). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3 (batch review round 11, N3202). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Use the pre-dispatch interruption result for text and JSON (batch review round 11, N3203). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Make lock acquisition context-aware and check cancellation before preparation (batch review round 11, N3204). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Pass cancellation through read-side routing where it can stop work (batch review round 11, N3205). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Document both forms and fresh-session reasons in the manuals (batch review round 11, N3206). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Test the fallback and stalled-release path together (batch review round 11, N3207). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Cancel during preparation or lookup and assert no journal was created (batch review round 11, N3208). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Cover both D28 boundary cases (batch review round 11, N3209). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Add a signed grouped proof test across unrelated transcript loss (batch review round 11, N3210). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] L1 covers planning refusal on a missing global witness or reservation because the loss cannot safely be assigned to a scope (batch review round 11, N3211). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] L2 covers separate temporary roots yielding separate checkout exclusion paths (batch review round 11, N3212). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] L3 covers assuming a failed run launched when provenance is absent (batch review round 11, N3213). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] L4 covers downgrade readers that cannot reconstruct grouped brief bytes or validate some historical grouped records (batch review round 11, N3214). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] L8 covers a parallel ordinary continuation between the history observation and the group launch (batch review round 11, N3215). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Report unstarted members in text on preflight failure (batch review round 11, N3216). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Clarify that reusing a label never joins a previous process's session (batch review round 11, N3217). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Attribute the formatting-only hunk separately in a forward correction (batch review round 11, N3218). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3 (batch review round 9, nonrefusal-retried). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3 (batch review round 9, last-attempt-prevents-fresh-session). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Cancellation can yield an empty run that renders a generic failure while the group reports exit 130 (batch review round 9, cancelled-member-rendering). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The group context does not interrupt the lock wait or prevent subsequent preparation (batch review round 9, cancelled-escalation-lock-wait). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Routing renders the brief and checks availability without the group's cancellation context (batch review round 9, cancelled-member-routing). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The root and shipped locale manuals omit group invocation and single-process fallback behavior (batch review round 9, shipped-group-manual-gap). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Marker clearing and release have separate fixtures (batch review round 9, fallback-release-coverage-gap). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The fixture cancels before entry (batch review round 9, escalation-cancellation-coverage-gap). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The fixture validates later-round thread selection and display (batch review round 9, later-round-proof-coverage-gap). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The proof fixture checks a record directly (batch review round 9, signed-group-proof-isolation-coverage-gap). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] L1 expressly accepts a missing global ledger witness or reservation blocking round planning because the loss cannot safely be assigned to one scope (batch review round 9, global-ledger-loss). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] L2 expressly accepts that checkout exclusion is local to the process temporary root and separate TMPDIR roots do not coordinate (batch review round 9, temp-root-exclusion). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] L3 expressly accepts treating an ambiguous failed run without provenance as launched and starting a fresh session conservatively (batch review round 9, ambiguous-launch). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] L4 expressly excludes downgrade readers which cannot reconstruct grouped brief bytes or validate some legacy group records (batch review round 9, old-engine-group-reader). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] L8 expressly accepts an ordinary continuation launched after the group observes history and before its next launch (batch review round 9, parallel-ordinary-round-window). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3: the retry predicate still identifies a failure shape rather than session refusal (batch review round 8, N30A). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R3: a genuine refusal can consume the last attempt (batch review round 8, N30B). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A dispatch that returns no run after cancellation still renders a generic dispatch error in text and nested JSON (batch review round 8, N30D). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The escalation lock waits without the group context and request preparation can continue after cancellation (batch review round 8, N30E). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Initial automatic routing does not receive the group context (batch review round 8, N30F). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The root and shipped English and Portuguese operating manuals omit review groups and the single-process fresh-session behavior (batch review round 8, N30G). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The fixtures exercise marker clearing and stalled release separately (batch review round 8, N30H). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The later-round fixture checks thread selection (batch review round 8, N30I). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Pass the group context through initial routing and rerouting (batch review round 6, group-route-ignores-signal). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Automatic routing runs before the member context is installed and does not receive the group context (batch review round 5, group-r28-routing-cancellation). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A prior member error suppresses the group's exit 130 after a signal (batch review round 5, group-r28-interruption-exit). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The proposal hint still tells operators to validate after each member's last commit until batch-head review exists (batch review round 5, group-r28-batch-preparation-hint). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] If a correlated spec becomes ready after its group was reviewed, let `pose delegate review --group <name> spec:x` continue the group's last session only when that run has ended and no process of the group is running (sequential, single owner in time; D16). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] `TestOneReleaseRunsAtATime` (internal/pose/delegation_release_test.go) fails intermittently under the validation matrix's load ("an ended holder's lock still blocks the release") and passes 20 times in isolation; find the timing assumption (2026-12-03). (owner:@pose-maintainers crit:medium review:2026-12-31)
- [open] Document `pose review groups`, `pose delegate review --group <name> <scope>...`, the single-process session ownership (D16) and the fresh-session cases in POSE.md and the shipped manuals, in both locales (review rounds 7 and 23). (owner:@pose-maintainers crit:low review:2026-12-31)
- [open] Report a continued run whose vendor session rejected every tool approval as a dispatch configuration failure, not a draft without pose-draft (round 20: 8 continued members refused because codex exec resume kept the thread approval policy; the instance policy now passes approval_policy and sandbox_mode to the resume): waits because the cause is fixed in the policy and detecting it needs a vendor-neutral signal of zero tool calls (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Bound the context a group session carries across members (round 20: a continued member started with 6.7 M input tokens): waits because the cached share is 96 percent; measure the cost per member over the next round first (owner:@pose-maintainers crit:medium review:2027-01-31)
