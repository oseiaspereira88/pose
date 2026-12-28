---
slug: pose-review-check-time-and-output-regression-test
status: in-progress
created_at: 2026-11-10
completed_at:
supersedes:
depends_on: pose-governance-audit-skips-pure-git-reads
remediates:
priority: 3
components: pose-mcp
task_type: bugfix
delivers: governance:review-check-regression
surface: standard
---

# Spec: Teste de regressão para o tempo e a saída da vinculação das entradas

## 1. Intent

### Goal

O tempo e a saída de `review-check` num repositório com histórico real passam a ter um teste de regressão com limiar fixado, em vez de medição manual.

### Business value

As specs `pose-index-input-binding-reads-each-transfer-once` e `pose-governance-audit-skips-pure-git-reads` reduziram o `review-check` de cerca de 56 s para cerca de 25 s com a saída idêntica, mas só provaram o tempo e a saída por medição manual; qualquer regressão volta sem teste que a pegue.

### Constraints

O ensaio é opt-in e local. A política exige revisão da spec e a ausência de aprovação deve produzir recusa explícita. Não alterar o veredito, o formato de saída ou os limites do motor.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Um teste opt-in mede o `review-check` de um repositório sintético de histórico e artefatos fixados e falha acima de um limiar declarado antes da medição.
- R2: O mesmo teste compara a saída com um golden.
- R3: O número de execuções do `git` por operação tem um teto testado.

## 3. Technical Plan

### Affected areas

As medições manuais das duas specs anteriores não têm um controle executável na matriz. Fixar antes de medir o orçamento de **10 segundos** e **450 execuções de Git** para uma operação em Linux com 64 commits de histórico sintético além da base e da preparação do alvo. Compilação, geração do índice e preparação ficam fora da medição. Usar identidade, datas, política, conteúdos e ordem fixos. O teste deve acusar perda de instrumentação.

### Artifacts
- created: .pose/execution/starts/pose-review-check-time-and-output-regression-test.json
- created: pose-mcp/internal/cli/review_check_history_test.go
- created: pose-mcp/internal/cli/testdata/review-check-history.golden

### Delivery targets
- governance:review-check-regression module:pose-mcp profile:backend-go entrypoint:pose-mcp/cmd/pose/main.go

### API/contract changes
Nenhuma. O teste invoca o CLI real e valida o código de saída, stdout e stderr.

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão independente e fechamento

## 5. Decisions

Usar a revisão obrigatória de um alvo sem aprovação. Preservar a recusa e a procedência, conforme o cenário histórico de `knowledge:pr15-component-aware-review-provenance`. Separar o custo do processo medido do custo de criar a massa. O orçamento sintético não estima o tempo de uma instalação real.

## 6. Validation

### Strategy
Executar o ensaio duas vezes em diretórios novos. Comparar a saída com o golden versionado. Isolar somente campos vinculados ao diretório temporário, validando antes a sua forma. Exercitar limites excedidos e rejeitar uma captura vazia. Para reverter, retirar apenas a cobertura de teste.

### Deterministic checks
Execute `POSE_REVIEW_CHECK_BENCH=1 go -C pose-mcp test ./internal/cli -run '^TestReviewCheckHistory' -count=2 -v` e `pose validate --strict --module pose-mcp`. R1 mede o tempo total da operação, R2 compara o golden e R3 valida a contagem de processos.

---

### Requirement trace

- R1 [satisfied] test:TestReviewCheckHistoryBudget
- R2 [satisfied] test:TestReviewCheckHistoryBudget
- R3 [satisfied] test:TestReviewCheckHistoryLimits

## 7. Final Report

### Delivered scope
Teste opt-in implementado em revisão adiada. Em dois checkouts novos, o alvo com mudança atribuída e sem aprovação foi recusado com código 1, 96 processos Git por operação e 113 a 116 ms. O golden confere digest do escopo, perfil, garantia, frescor, 459 entradas e 335.208 bytes. Só a identidade SHA-256 da captura, vinculada à raiz temporária, é normalizada. O teste dos limites roda sem opt-in e rejeita ausência de contagem, tempo ou número de chamadas em excesso.

O corpus não reproduz o tempo de produção. Mudanças intencionais de cobertura exigem inspecionar o golden antes de atualizá-lo. A revisão independente e o encerramento continuam pendentes.

### Execution log

2026-12-27 — 344d1c097. Duas execuções opt-in com golden preservado, 165,10 e 248,60 ms, 97 processos Git cada. Controle de recusa aprovado.
