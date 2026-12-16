# Disposição do parecer Opus de planejamento — 2026-11-17

Referência original preservada: [opus-r1.md](opus-r1.md), run
`trn-ccab58d4555f852c`, attempt `tat-b7d54bc94f3b236130ea9d8c3e453317`.
Decisão original: changes-requested. Esta tabela é resposta do autor, não nova
conclusão do revisor nem attestation de implementação. A segunda leitura deve
confirmar cada correção e qualquer limitação residual.

| Achado | Resposta no planejamento |
|---|---|
| F1 high, inventário | Acrescentados inventory-expanded.tsv e spec-links.tsv com gerador reproduzível. 4.711 linhas candidatas em motor/Harne8, incluindo literais, writers, normalizeSpecPath/binding, scaffold, scripts, testes, CI, wrappers e espelho. Todos os pontos omitidos citados na revisão constam do teste de cobertura específico. O relatório explicita o limite de análise textual e exige matriz de deployments externos declarada, sem fingir discoverability universal. A spec de archive declara os arquivos de transição/leitura antes ausentes. |
| F2 high, binding/cursor | Archive R11, discovery R5, contratos e ADR exigem specs-input/v2 cobrindo árvore ativa, archive e relocation journal; descriptor de geração v2 e cursor v2. Teste negativo de byte alterado com mesmo tamanho/mtime deve tornar geração stale e recusar cursor histórico. V1 preserva seu contrato original, não ganha coverage retroativa. |
| F3 high, leitor com perdas | Catalogue R5/R8, contrato catalogue/v1 e ADR definem perdas para entradas ilegíveis, não interpretáveis ou não classificáveis. Gates não certificam ausência/unicidade com perdas sem owner; discovery pode ser parcial com aviso. Paridade é exigida para inputs válidos; os casos antes engolidos mudam explicitamente para coverage loss/unknown. |
| F4 high, close/atribuição | ADR fixa C0/A1–A5, durabilidade filesystem, inexistência de auto-commit, journal, CAS, aliases registrados e cleanup. Archive R13 exige essa ordem. Relocação usa POSE-Relocation e change set operacional qualificado, sem coatribuição dos moves à implementação via POSE-Spec. Classe semantic-scope e normalizeSpecPath não podem ignorar archive. Falha operacional não reverte close durável. |
| F5 medium, flags | Substituídos os aliases ambíguos por --visibility active/all/historical e --storage any/tree/archived, com campos MCP iguais, matriz de nove combinações, interseção de status, erros e cursor normalizado na spec de discovery. |
| F6 medium, reuso/frescor | Catálogo/ledger entregam captura por operação primeiro; persistência é opcional e depende de replay completo existente. As três specs done citadas são tratadas como fundações. Um novo baseline sintético instrumenta o memo atual: K filtros distintos ainda fazem K decodificações do único cabeçalho, mas repetições idênticas não fazem novo parse. São decodes, não disco físico nem ganho de produção. Ledger R7 exige completar baseline de bytes/cópias/caso real antes do start. |
| F7 medium, readiness/custo | Catalogue R1/R9 agora limitam abertura/interpretação por captura e contadores por fase. Cada draft tem áreas afetadas e critério não funcional próprios. Contratos propostos constam antes do start; gaps restantes são gates explícitos. O ready-check é descrito como estrutural, sem autorizar start nem aprovar ADR. Riscos não são duplicados como residual risks. |
| F8 medium, regressão bloqueada | Mantida a dependência original do harness; catálogo depende dele. R6 foi retirado explicitamente para testes de archive/ledger. R1–R3 preservados; R4/R5/R7/R8 usam fundações existentes. Não há dependência circular nem skip de feature ausente anunciado como suite completa. |
| F9 medium, consumidores mistos | Archive R12 e ADR descrevem consumer/deployment matrix. Leitores da revisão nova precisam ser qualificados antes do novo pin; consumidor deixado no pin antigo conserva clone/layout naquele pin. Unknown ou leitor incompatível da revisão nova bloqueia migração; fonte não escreve nem avança pin no consumidor. Segundo Opus executará com cwd no Harne8 para permitir inspeção dos consumidores que a primeira task não conseguiu ler. |
| F10 low, amendments | Archive R10 cobre journals/assets; relatório explicita bypass de Files via os.Stat/os.Open e que o experimento move-only deixou journals para trás. A migração funcional deve integrar esses readers à auditoria, não apenas renomear .md. |
| F11 low, contagens vivas | Relatório distingue contagem do checkout vivo de comandos em clone. A captura inventory.json é de 13:31:56 -03; o primeiro draft novo nasceu às 13:34:26 -03. Portanto os 22 drafts medidos antecedem os cinco desta proposta; a ressalva sobre fonte viva é aceita, mas não a sugestão de que os 22 já os incluíam. Nenhuma contagem textual é tratada como inventário canônico de migração. |
| F12 low, saídas perdidas | Relatório agora explicita hidden-done-check exit 1 em 7,579 s e a diferença de blockers no MCP Harne8 (governance-read-view-unknown). Não usa esses tempos como speedup. |
| F13 low, packs depende archive | Retirada essa dependência. Packs depende de leitores de ledger; não de mover specs. |
| F14 low, slug no frontmatter | Relatório e archive R10 registram a lacuna anterior em transferSpecIdentityCandidates e exigem identidade de frontmatter em todas as localizações antes da migração. A feature não é apresentada como bug já corrigido. |
| F15 low, decisões/task_type | Spec de regressão agora tem seção Decisions e task_type feature, preservando seus requisitos originais e sem marcar implementação. |

Os requisitos de implementação, testes de crash, migração real, políticas de
armazenamento e adoção continuam pendentes nos drafts. Esta resposta não afirma
que esses testes foram executados nem que os gates de entrega passaram.
