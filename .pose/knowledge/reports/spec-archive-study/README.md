# Evidência da exploração de arquivamento — 2026-11-17

Esta pasta contém dados de pesquisa e validação de planejamento. Ela não contém
implementação das features, atestação de entrega ou autorização de migração.

## Conteúdo

- `inventory.tsv`: primeira passagem de 321 chamadas/scanners em Go, preservada.
- `inventory-expanded.tsv`: candidatos de fonte, scripts, templates, testes e
  deployments dos dois projetos, incluindo .mjs; spec-path-claims.tsv preserva as menções a paths de specs nas seções Artifacts; `spec-links.tsv` inclui links relativos que
  resolvem dentro da árvore de specs, mesmo sem `specs/` escrito no alvo.
- `build-inventory.py` e seu metadata: método reproduzível de enumeração e hashes.
  Linhas minificadas têm snippet de até 4.096 caracteres e hash da linha completa;
  `codigo_truncated` informa o corte. Esse corte de apresentação não retira a
  ocorrência do inventário nem pretende substituir a leitura do arquivo fonte.
- `measurements.jsonl`/`.md` e `mcp-summary.json`: uma amostra por comando/cenário,
  com timeouts e diferenças de resultado explícitos.
- `measure.py` e `measure-extra.py`: scripts efetivamente usados no workspace
  local. Eles têm paths de scratch fixados; não execute novamente sobre o clone
  já alterado ou rebatize a saída como novo baseline. Para reproduzir, escolha
  scratch novo, ajuste BASE/SOURCE e o import de measure-extra para esse caminho,
  confira revisões/pins e preserve os tetos por comando. Não execute no projeto real.
- `archive_research_test.go.txt`: testes sintéticos executados em cópia do módulo.
  Transplante somente para clone/cópia descartável da revisão declarada, como
  `internal/pose/archive_research_test.go`, e rode `go test ./internal/pose -run
  '^TestArchiveResearch(Cost|MoveLosesHistory)$' -count=1 -timeout=75s -v`.
- `archive_ledger_baseline_test.go.txt` e `ledger-baseline-instrumentation.patch.txt`:
  contador inserido só na cópia descartável de `readReviewAttestations`, com memo
  atual habilitado; resultado e comando em `ledger-current-memo-baseline.*`.
  Esse contador mede decodes, não operações físicas de disco.
- `historical-doctor*-cum.txt`: leitura de perfis antigos; não são novas execuções
  completas do doctor nem um experimento pareado que prove causalidade.
- `preserved-inputs.sha256`: hashes originais do experimento Go e dos perfis,
  obtidos antes das mudanças de planejamento; não substitua por hashes novos.
- `planning-lint*.json` e `planning-integrity*.json`: checks documentais e sua
  cobertura. `spec.ready=true` é saída do check estrutural, não aceite da ADR ou
  autorização para start de funcionalidade pendente.
- `opus-r1.md` e proveniência: rejeição original de planejamento preservada.
  `opus-findings-disposition.md` é resposta do autor, sujeita à reavaliação.

## Revalidar o inventário e o planejamento

Execute os dois comandos na raiz do pose-dist, preservando o checkout Harne8 pai:

```sh
python3 .pose/reports/spec-archive-study/build-inventory.py
python3 .pose/reports/spec-archive-study/validate-planning.py --json-out .pose/reports/spec-archive-study/planning-integrity-r2.json
```

O gerador aceita `--pose-dist`, `--harne8` e `--out`. A integridade compara as
linhas completas por hash e confere paths declarados, links do planejamento,
estado draft, claims de paths e os inputs preservados. Os dois comandos não validam a migração,
o comportamento futuro dos readers ou os gates de implementação.

O índice persistente opcional de uma feature futura não pode usar este inventário
textual como fonte de autoridade. Bindings e perdas precisam ser provados pelos
readers governados sob o contexto real da operação.
