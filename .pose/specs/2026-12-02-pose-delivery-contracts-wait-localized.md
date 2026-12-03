---
slug: pose-delivery-contracts-wait-localized
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: 
remediates:
priority: 44
components: pose-mcp
task_type: bugfix
surface: standard
delivers: capability:trailer-patch-digest-reuse
---

# Spec: A espera de checkDeliveryContracts localizada e reduzida

## 1. Intent

### Goal

Os ~47 s de espera de `checkDeliveryContracts` (65 s de relógio para ~18 s de CPU) são localizados e reduzidos.

### Business value

É a segunda fase mais lenta do `check --strict`. Recomendação de desempenho de 2026-12-02, medida no pose-dist com `pose check --timings`, perfil de CPU e um `git` de fachada.

### Constraints

Saída idêntica.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A medição localiza a espera (processos, E/S ou laço serial).
- R2: A fase cai, medida com `pose check --timings`.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/check.go
- created: pose-mcp/internal/cli/trailer_patch_digest_cache.go
- created: pose-mcp/internal/cli/trailer_patch_digest_cache_test.go
- modified: pose-mcp/internal/cli/governance_operation_performance_test.go
- modified: pose-mcp/internal/pose/engine_reads_raw_history_test.go

### Delivery targets
- capability:trailer-patch-digest-reuse module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/artifact_integrity.go

## 5. Decisions
- D1: O digest de patch de um change set é função da lista ordenada de commits (objetos imutáveis) e do Git que renderiza o patch. O cache local `cache/trailer-patch-digests.json` guarda o digest por lista, com o contexto ligado à versão do Git e aos argumentos do `git show`. Não é autoridade: arquivo ausente, ilegível ou de outro contexto é ignorado, e `pose check --no-reuse` lê todos os patches de novo. É o mesmo contrato do veredito reaproveitado (ADR `closeout-verdicts-reused-by-their-read-closure`).
- D2: Só operações com arquivos nativos usam o cache; uma prévia ou leitura governada calcula tudo.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Teste com repositório temporário e um `git` de fachada que conta as leituras de patch; medição com `pose check --timings` no pose-dist antes e depois, comparando os achados.

### Requirement trace
- R1 [satisfied] test:TestTrailerPatchDigestsAreReusedForTheSameCommitList
- R2 [satisfied] test:TestTrailerPatchDigestsAreReusedForTheSameCommitList

### Execution log
- 2026-12-02: medição com tempos parciais no pose-dist: dos 67 s de `checkDeliveryContracts`, 58 s são a coleta de entradas do grafo, e 47 s dela são `trailerPatchDigests`, que relê os patches de todos os commits com trailer a cada execução; a resolução dos change sets custa 8,8 s e a extensão do grafo 7,8 s. Com o cache, a fase cai de 67,4 s para 19,8 s na segunda execução, com os mesmos 77 avisos e nenhum erro. O `pose artifact-check` também coleta essas entradas (duas vezes por execução) e ganha o mesmo.
- 2026-12-02 (segunda etapa): a resolução de um change set de trailers listava o intervalo com `rev-list` e descartava o resultado (um processo de Git por spec); agora só um intervalo explícito lista. A fase foi de 19,8 s para 17,8 s, com os mesmos achados. Restam ~8 s de resolução (duas resoluções de revisão e o digest material por spec) e ~8 s de extensão do grafo de superfícies; ficam para uma próxima medição.

## 7. Final Report

### Delivered scope
`checkDeliveryContracts` caiu de 67 s para cerca de 18 s no pose-dist, com os mesmos achados. Duas causas foram localizadas e removidas: a releitura dos patches de todos os commits com trailer a cada execução (47 s), agora reaproveitada por lista ordenada de commits num cache local, e um `rev-list` descartado por spec.

### Validation
Teste do cache com um `git` de fachada; orçamento de subprocessos do coletor reduzido em um por spec; `pose check --strict --timings` antes e depois, com os mesmos 77 avisos.

### Residual
Restam ~8 s de resolução dos change sets e ~8 s da extensão do grafo de superfícies.
