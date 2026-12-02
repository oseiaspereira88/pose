---
slug: pose-closeout-verdict-reused-by-input-digest
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: 
remediates:
priority: 14
components: pose-mcp
task_type: feature
---

# Spec: O veredito de fechamento é reaproveitado enquanto seus insumos não mudam

## 1. Intent

### Goal

O `pose check` reaproveita o veredito de fechamento de uma spec ou roadmap entre execuções enquanto o digest de todos os insumos que esse veredito leu não muda, e reverifica só o que mudou.

### Business value

O `check --strict` do pose-dist leva ~220 s e ~150 s disso é reverificar o fechamento de ~500 specs `done` cujos insumos quase nunca mudam (medido em 2026-12-02 com `pose check --timings`). O mantenedor aprovou o reaproveitamento por digest em 2026-12-02.

### Constraints

Registro local, não versionado (ignorado pelo Git), por projeto e por versão do motor; uma ADR registra a mudança da regra de frescor "cada operação relê tudo". O digest cobre os bytes de cada insumo lido pela verificação (a spec, os bundles, as atestações, os runs, as conclusões, a geração do índice e as políticas), não `mtime` nem tamanho. Qualquer erro de leitura do registro volta à verificação completa. Nenhuma autorização é concedida pelo registro: ele só evita recomputar um veredito que os mesmos bytes já produziram.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Uma verificação de fechamento registra o veredito com o digest do conjunto de insumos que leu (caminhos e bytes) e a versão do motor.
- R2: O `pose check` reaproveita o veredito quando o mesmo conjunto de insumos tem o mesmo digest agora, e reverifica quando qualquer byte, caminho ou a versão do motor mudou.
- R3: Um registro ausente, ilegível, de outro motor ou adulterado leva à verificação completa, nunca a um veredito.
- R4: `pose check --no-reuse` força a verificação completa; o resultado é idêntico ao reaproveitado quando nada mudou, provado por teste.
- R5: A medição no pose-dist mostra o tempo do `check --strict` com e sem reaproveitamento.

## 3. Technical Plan

Os artefatos e os alvos de entrega são fixados antes do start.

## 4. Tasks

- [ ] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

A estratégia e o rastreio dos requisitos são escritos antes do start.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
