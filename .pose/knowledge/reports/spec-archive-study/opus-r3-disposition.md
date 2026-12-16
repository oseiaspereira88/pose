# Resposta ao parecer Opus da rodada 3 — 2026-11-17

Original preservado: opus-r3.md, run trn-e8d1089ec4351214, attempt
tat-f16a5c6c0bc1d164b037d2cfc11640c8. Changes-requested permanece como decisão
daquela execução. Esta é resposta do autor para nova verificação, não attestation.

| Achado | Correção no planejamento |
|---|---|
| H1 high | Reconhecido que spec não tem close receipt atual; só aggregate scopes têm. R13 agora exige novo evento spec-close-record/v1 no journal, com path/classe/binding definidos. O whitelist fechado do commit enumera fontes/destinos exatos, journal (inclui o novo record), os sete índices tradicionais, spec-locations.json, generation.json e a snapshot exata. Legacy migration ancora commit/blob já done e evidências aplicáveis, sem exigir recibo v1 ou fabricar close antigo. Há teste explícito sem qualquer artefato de close legacy. |
| M1 medium | Uma migração é operação multi-identidade com items ordenados, plano/digest único e estado por item. A2–A4 são por item, A5 é um por lote. Close automático é size1. O requisito de commit separa operações independentes, não itens internos; teste crash no meio e contagem de A5 único. |
| M2 medium | Descriptor v2 inclui archive_completions com op/digest complete; A5 retém cópia imutável verificada em indexes/relocation-publications fora de inputs e poda normal. Resolved depende dessa publicação histórica, não de fresh da geração atual para sempre. Falha entre publicação e retenção mantém pending e resume revalida/republica, sem inventar prova passada. Testes de edição posterior, perda da snapshot e poda. |
| M3 medium | Manifesto saiu do papel de autoridade CAS: spec-locations.json é output derivado, oitavo arquivo da geração v2. Journals por operation_id e predecessores causais são autoridade; rebuild comuta identidades independentes e recusa pontas conflitantes da mesma identidade ou manifesto divergente. Testes de merge de branches/worktrees e alias sem journal. Builder não depende do output/snapshot que ainda construirá. |
| M4 medium | CLI preserva --status terminal por inferência historical, status misto por all e --recent/--since explícitos por all quando não há status/visibility. Components só filtra. Mantidos CreatedAt/fallback CompletedAt para since, sort e limite atuais sobre projeção selecionada. Conflito só com visibility explicitamente contraditório. --json conserva array; envelope é opt-in. Default sem flags active é mudança pública documentada; docs-site/scaffolds/MCP test declarados. |
| M5 medium | Catalogue R5 agora qualifica provider tree completo e interface de localização. Provider de archive e provas históricas são gate de archive R2/R11/R14, não da spec prévia de catalogue. A taxonomia de transição usa fake provider/interface sem exigir writer físico futuro; remove ciclo de qualificação. |
| L1 low | Flat/folder usa delta das linhas de status/completed_at; split usa par exato pre/post de STATUS.md autorizado pelo novo close record. Outros arquivos permanecem idênticos. Testes dos dois formatos e dos dois tipos de parent commit. |
| L2 low | Artifacts de discovery agora incluem scaffolds EN/pt-BR, docs-site/docs/cli.md e teste MCP de contrato legacy/v2. |
| L3 low | Path declarado como localização atual, não identidade; fixture Conductor inclui done com path novo arquivado. |
| L4 low | Archive tem Gate externo bloqueante nomeado com change set canônico Harne8, SYNC/paridade e três testes de alvo/dependência/unknown. Condição fail-closed é coverage incompleta ou workspace archive-aware; not-found completo em workspace sem archive não muda incidentalmente. Não se alega que ready-check documental verificou o executor. |
| L5 low | Regression R8 nomeia specSnapshot/WithSpecSnapshots existentes, sem sugerir dependência do catalogue futuro. |

Os requisitos são critérios futuros de implementação. Nenhum archive, close record,
manifesto, publicação v2 ou correção Harne8 foi implementado nesta fase. A proposta
continua física (não apenas filtro), as specs continuam draft e a ADR Proposed.
