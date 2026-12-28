---
slug: pose-storage-lifecycle-decision
status: in-progress
created_at: 2026-12-17
completed_at:
depends_on:
priority: 1
components: pose-mcp
task_type: feature
surface: standard
---

# Spec: Contrato de retenção e garantias de longo prazo

## 1. Intent

### Goal
Submeter à decisão do mantenedor um contrato de armazenamento que explicite quais perguntas continuam respondíveis depois de cada transição.

### Business value
O [inventário de 17/12/2026](../../knowledge/reports/pose-storage-retention/2026-12-17/levantamento-retencao-pose.md) mede 1.157,28 MB em evidência e 6,48 MB em specs. O handoff knowledge:pose-instance-layout-and-migration explica as famílias e o tratamento dos registros selados.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não ativar prazo, mover uma instância, aceitar uma ADR em nome do mantenedor nem prometer uma versão.

## 2. Requirements

- R1: Reproduzir a soma de arquivos e bytes dos anexos, separar disco, Git e transferência e documentar limites de cobertura e sigilo.
- R2: Atribuir a cada classe um produtor, autoridade, leitores, garantia, marco inicial, proteções e condição de saída. Uma classe desconhecida fica protegida.
- R3: Distinguir verificação da decisão, auditoria dos bytes e reprodução do ambiente. Registrar o tratamento de rejeições, revogação e legados.
- R4: Registrar a decisão explícita e seu escopo sobre o contrato base antes de iniciar sua implementação. Manter a substituição de originais e a expiração como decisões independentes, inicialmente desligadas.
- R5: Ligar os drafts existentes sem duplicar autoridade e testar que a ordem de dependências permite entregar compactação sem aprovar expurgo.

## 3. Technical Plan

### Affected areas
Compare a ADR de layout, a proposta de catálogo e os contratos de history-check. Verifique com consumidores de CLI, MCP, CI e projetos federados qual garantia é necessária por operação. Registre dissensos na ADR.

### Artifacts
- created: .pose/knowledge/2026-12-17-decision-log-adr-storage-lifecycle-review.md
- created: .pose/knowledge/reports/pose-storage-retention/2026-12-17/verify_baseline.py
- created: .pose/execution/starts/pose-storage-lifecycle-decision.json
- created: .pose/execution/actions/act-bb2c742770d8a132.jsonl
- created: .pose/project/adr/2026-12-17-storage-lifecycle-and-historical-verification.md
- created: .pose/project/roadmaps/pose-storage-sustainability.md
- created: .pose/knowledge/reports/pose-storage-retention/2026-12-17/levantamento-retencao-pose.md
- created: .pose/knowledge/reports/pose-storage-retention/2026-12-17/pastas.csv
- created: .pose/knowledge/reports/pose-storage-retention/2026-12-17/specs.csv
- created: .pose/knowledge/reports/pose-storage-retention/2026-12-17/triagem.csv
- created: .pose/project/specs/2026-12-17-pose-storage-artifact-classes.md
- created: .pose/project/specs/2026-12-17-pose-storage-inventory.md
- created: .pose/project/specs/2026-12-17-pose-storage-scale-benchmarks.md
- created: .pose/project/specs/2026-12-17-pose-storage-reference-closure.md
- created: .pose/project/specs/2026-12-17-pose-storage-retention-profiles.md
- created: .pose/project/specs/2026-12-17-pose-storage-operational-residue.md
- created: .pose/project/specs/2026-12-17-pose-storage-producer-lifetimes.md
- created: .pose/project/specs/2026-12-17-pose-storage-index-publication-cost.md
- created: .pose/project/specs/2026-12-17-pose-storage-evidence-portability.md
- created: .pose/project/specs/2026-12-17-pose-storage-pack-adoption.md
- created: .pose/project/specs/2026-12-17-pose-storage-closure-record.md
- created: .pose/project/specs/2026-12-17-pose-storage-historical-verdicts.md
- created: .pose/project/specs/2026-12-17-pose-storage-cleanup-plans.md
- created: .pose/project/specs/2026-12-17-pose-storage-evidence-expiry.md
- created: .pose/project/specs/2026-12-17-pose-storage-housekeeping.md
- created: .pose/project/specs/2026-12-17-pose-storage-operator-experience.md
- created: .pose/project/specs/2026-12-17-pose-storage-rollout.md
- modified: .pose/project/adr/2026-11-17-separate-active-spec-discovery-from-historical-artifact-resolution.md
- modified: .pose/project/specs/2026-11-17-pose-spec-catalogue-indexed-by-identity.md
- modified: .pose/project/specs/2026-11-17-pose-spec-discovery-selects-active-work.md
- modified: .pose/project/specs/2026-11-17-pose-governance-ledgers-indexed-by-scope.md
- modified: .pose/project/specs/2026-11-17-pose-review-evidence-packs-preserve-witnesses.md
- modified: .pose/project/specs/2026-11-17-pose-spec-archive-preserves-reference-history.md
- modified: .pose/project/specs/2026-12-02-pose-review-private-placement.md

## 4. Tasks

- [x] Registrar o levantamento, os anexos e as alternativas.
- [ ] Revisar a matriz de garantias e os custos com o mantenedor.
- [x] Registrar o resultado e reconciliar dependências antes da ativação.

## 5. Decisions

Uma política de retenção não pode reinterpretar uma aprovação anterior. Mudança de garantia exige versão própria e decisão registrada.

## 6. Validation

### Strategy
Compare a remoção de um transcript recusado com a recuperação byte a byte. Verifique se a proposta ainda detecta omissão e se um leitor legado falha antes de perder acesso. Reproduza a soma de arquivos diretos sem contar descendentes duas vezes.

### Deterministic checks
Execute `pose lint-spec pose-storage-lifecycle-decision --strict --ready-check`. Confira os links, as contagens dos anexos e a ausência de ciclos. Inspecione `pose roadmap-check pose-storage-sustainability --tolerant --json` para distinguir entregas pendentes de identidades não resolvidas. Reserve o modo estrito para avaliar o fechamento do programa.

### Execution log

- 2026-12-17 — O mantenedor aprovou a opção `base` na [ação de R4](../../execution/actions/act-bb2c742770d8a132.jsonl). O aceite cobre classificação, métricas e garantias. Antes da decisão foram executadas medições e identificação de produtores, sem aplicar classes de retenção. Permanecem abertas a substituição dos originais, a expiração das provas e a escolha de perfis padrão.

- 2026-12-17 — Início atômico no modo de revisão adiada. Consulte a solicitação `act-bb2c742770d8a132` para a decisão do mantenedor sobre R4. A matriz de consumidores foi acrescentada à ADR. Nenhuma autorização de perda de capacidade é inferida da implementação.
- 2026-12-17 — `python3 .pose/knowledge/reports/pose-storage-retention/2026-12-17/verify_baseline.py` comparou o inventário de Git com e049d2984 (19.181 arquivos, 1.217.000.746 bytes), conferiu as somas locais dos três CSVs e verificou o grafo conjunto dos dois roadmaps. O plano de pacotes não depende da expiração.

- 2026-12-17 — Versionamento do levantamento da revisão e049d2984, proposta de ADR, roadmap e planejamento dos incrementos. Os dois drafts de layout continuam em seu roadmap original. O ensaio de estrutura não aprova os contratos.

### Requirement trace

- R1 [satisfied] commit:7478aed5d
- R2 [satisfied] commit:2191ccaaf
- R3 [satisfied] commit:2191ccaaf
- R4 [satisfied] commit:2191ccaaf
- R5 [satisfied] commit:7478aed5d

## 7. Final Report

### Delivered scope
Censo reproduzível e matriz de custódia disponíveis para revisão. Contrato base aceito. A revisão dos custos e o fechamento continuam pendentes.

2026-12-27 — verify_baseline.py reproduziu 19.181 arquivos e 1.217.000.746 bytes de e049d2984, 79 specs sem ciclo e independência entre empacotamento e expiração. Decisão anterior limitada ao contrato base.
