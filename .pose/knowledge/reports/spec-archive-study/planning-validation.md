# Validação final do planejamento — 2026-11-17

A exploração, proposta arquitetural e criação/reuso dos drafts estão concluídas. O sujeito exato é planning-subject-r6.json; seus oito hashes permanecem iguais aos revisados.

- Seis specs: lint-spec --strict --ready-check, 6/6 pass (planning-lint-bound-r6.json).
- Integridade de fontes, 4713 candidatos, 196 links e 677 candidatos de claims, estados draft e inputs preservados: pass (planning-integrity-r6.json).
- pose index: exit 0, 270.901 s; index --verify: exit 0, 9.079 s. Motor limpo 0482cbc265c018799f6ba5b350337404ac5bab9e; ambiente POSE_/HARNE8_ removido, LC_ALL/LANGUAGE=C.
- check --strict: exit 1, 187.347 s, exatamente os mesmos 19 erros antigos de atribuição de HEAD. final-baseline-comparison.json compara spec/path e preserva cada linha. O gate global não está verde.
- Opus 5.5 via pose delegate task, attempt tat-08ef71624ea7e7aa869adffe8458bab6, run trn-069ee7b0252c76dd: approved para as correções finais de planejamento. Escopo limitado ao delta; catalogue/ledgers/packs/regression foram cobertos pela cadeia anterior, não relidos integralmente nessa última task. Pareceres originais r1–r6 e respostas estão preservados. Isso não é atestação nem revisão governada de implementação.
- git diff --check passou; experimento Go anterior e CPU profiles preservados por hash. Não houve implementação do archive ou mudança do pin Harne8.

As cinco specs novas e a regressão reaproveitada continuam draft; ADR Proposed. Nenhum teste futuro de feature foi declarado executado. A publicação r4 recusada por mudanças concorrentes permanece registrada, e foi substituída pela publicação final estável, sem apagar a falha.

Consulte readiness-next-actions.md para as três lacunas de readiness, decisões do maintainer e sequência de implementação. completion-audit.json mapeia os sete entregáveis da exploração e seus limites. Os arquivos permanecem sem commit/push nesta etapa.
