# Resposta aos achados Opus da rodada 2 — 2026-11-17

Parecer original: [opus-r2.md](opus-r2.md), run trn-20466a2bd2d97216, attempt
tat-414bf8184e0bc5ccef407fcf2c2f9b6d. Changes-requested preservado. Esta resposta
do autor não é conclusão de revisão nem atestação de implementação.

| Achado | Mudança proposta e evidência para reavaliação |
|---|---|
| N1 high / F9 | Discovery R1/R8 e contrato MCP negociam spec-discovery/v2 explicitamente. Cliente antigo sem contrato mantém all/status/shape atuais; o v2 exige acknowledgement antes de interpretar active. Testes nomeiam retrospectiva, gantt, métricas e adaptador do Conductor. Não se aplica o default novo silenciosamente a eles. |
| N2 high / F9 | Archive R15, paths/coordenação e ADR incluem executor que lê workspace alheio, com revisão própria do espelho SYNC.json/build. A adoção de um workspace exige mirror archive-aware sincronizado/paridade e fail-closed para unknown/not-found, mesmo sem atomic-start. Alvo done arquivado continua recusado. O change set consumidor pertence ao Harne8 e é gate externo, não entrega fabricada no pose-dist. |
| N3 high / F4 | Escolhida a regra de delta qualificado. Antes de C0, pre-close deve corresponder ao blob commitado. Recibo/prepare v2 registram esse blob, post-close e transformação exata de status/completed_at. Commit pode partir do parent pre-close somente com esse delta exato, ou do parent post-close com rename puro. Nenhum outro delta/semântica é admitido por POSE-Relocation. Folder/split usa blobs por arquivo, só o arquivo lifecycle pode variar. |
| N4 medium / F1 | Novo spec-path-claims.tsv inventaria menções a .pose/specs em seções Artifacts (677 candidatos de path nesta captura), incluindo claims próprias e de outras specs. Archive R14 e ADR exigem resolução de existência/ação por witness verificado, sem reescrever claims. Dois testes de composição de claims estão nomeados. |
| N5 medium | Archive R16 e ADR exigem bootstrap v2 verificado antes do primeiro prepare. Binding fica stale desde a primeira escrita de C0/prepare, ou A1 para migração de done legacy, não apenas A3. Geração v1 não habilita começar archive. A5 só publica após inputs finais estáveis. |
| N6 medium / F4 | Paths fixados: .pose/relocations/operations/<id>.jsonl e .pose/relocations/locations.json, classe governance e binding v2. Lock .pose/relocations/.project.lock é runtime derived-evidence e excluído do binding. Exceção dirty-check apenas para output exato do produtor corrente validado pelo journal; próximo lifecycle exige commit desses outputs. |
| N7 medium | C0 grava close-prepared durável antes de done, e intent/receipt v2 registra archive_required+operation_id. Barreira por projeto compartilhada com close/start/new-spec/restore/transfer/index, lock ordering explícito e recovery sem roubo por idade. Outro intent não começa enquanto houver pending; A5 recusa intents alheios. Não há janela de done novo sem obrigação identificável. |
| N8 low | Metadata agora diferencia cobertura por arquivo e asserts de path:linha exatos dos seis pontos Go. Relatório não trata o teste por arquivo como prova mais forte. |
| N9 low | Gerador registra captured_at, working_trees.dirty, tracked_status e hash do diff. Fonte é working tree; HEAD é só âncora, sem alegar snapshot limpo. |
| N9b low | Incluído .mjs; o onboarding.test.mjs do Harne8 é assert de cobertura. Nova captura tem 4.713 linhas candidatas. |
| N10 low | Catalogue R10 e contrato enumeram README, journals válidos, assets, diretórios não reconhecidos e escapes de symlink. Discovery define pending, alias committed (uma identidade, storage canônico) e status não-done no archive como conflito, nunca reabertura executável. |
| N11 low | Novo baseline escalado usa N=1/8/32 atestações válidas geradas pelo writer nativo e K=1/8/32 filtros distintos, cada um consultado duas vezes. N=32/K=32 produz 1.024 decodes: distingue N×K de K. Log, fonte do teste e instrumentação são dados exploratórios; não há claim de disco físico ou ganho real. |
| N12 low | Regression R5 agora fala em listagem filtrada por status do motor atual e valid-input reference reader com correções de coverage explicitadas; não depende da descoberta v2 futura. |
| N13 low | Non-goals preenchido e aceitação não funcional movida para Technical Plan. |

Os achados F2/F3/F5–F8/F10–F15 declarados fixed no segundo parecer são preservados
como conclusão daquele parecer, não promovidos a implementação. F1/F4/F9 foram
partial; os itens acima são as correções submetidas à rodada seguinte. A ADR
continua Proposed e as specs continuam draft, com os gates de implementação
pendentes e explicitamente separados da validação documental.
