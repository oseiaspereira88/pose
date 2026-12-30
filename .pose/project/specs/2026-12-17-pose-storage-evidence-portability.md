---
slug: pose-storage-evidence-portability
status: in-progress
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-reference-closure, pose-governance-ledgers-indexed-by-scope
priority: 10
components: pose-mcp
task_type: feature
delivers: capability:storage-evidence-portability
surface: standard
---

# Spec: Acesso portátil a evidências e operação offline

## 1. Intent

### Goal
Resolver bytes por identidade e digest com um provedor local completo e uma interface opcional de armazenamento compartilhado.

### Business value
Uma prova precisa sobreviver a máquinas diferentes, CI e perda de cache sem impor serviço externo à adoção open source.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não introduzir dependência obrigatória de nuvem, credenciais versionadas ou ativação remota automática.

## 2. Requirements

- R1: Especificar leitura limitada, publicação imutável, verificação, exportação e restauração por identidade, tamanho e digest. O provedor local deve funcionar sem rede em clone autossuficiente.
- R2: Oferecer transporte compartilhado opcional com autorização por projeto, verificação de integridade no destino, limites e revalidação de disponibilidade. Não seguir URLs não autorizadas contidas nos objetos.
- R3: Distinguir ausência, indisponibilidade, acesso negado, esquema incompatível e corrupção. Nunca converter falha em aprovação, inventário vazio ou perda de obrigação.
- R4: Exportar um conjunto fechado portável com inventário e digests. Impedir inclusão de sessões, chaves, caminhos externos e conteúdo privado sem autorização. Exigir restauração independente antes de trocar a fonte.

## 3. Technical Plan

### Affected areas
Colocar a interface sob os leitores do domínio, antes da decodificação. Resolver registros soltos pela ordem atual de realocação. Qualificar um segundo provedor de diretório compartilhado, sem credenciais no repositório.

### Artifacts

- created: .pose/execution/starts/pose-storage-evidence-portability.json
- created: pose-mcp/internal/pose/storage_provider.go
- created: pose-mcp/internal/pose/storage_provider_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/relocation_journal.go

### Delivery targets
- capability:storage-evidence-portability module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Definir o contrato e erros públicos.
- [x] Conectar leitor local e transporte opcional.
- [ ] Restaurar um escopo em um segundo checkout.

## 5. Decisions

Um cache perdido deve ser recuperável. A única cópia de uma prova nunca é classificada como cache.

## 6. Validation

### Strategy
Rodar a mesma suíte em armazenamento local e diretório compartilhado. Testar offline, exportação para máquina limpa, acesso cruzado, resposta truncada, objeto hostil e sumiço do fornecedor durante leitura.

### Deterministic checks
Execute `pose lint-spec pose-storage-evidence-portability --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

### Requirement trace

- R1 [satisfied] test:TestEvidenceDirectoryOfflineClone
- R2 [satisfied] test:TestEvidenceDirectoryLostDuringCopy test:TestEvidenceDirectoryOfflineClone
- R3 [satisfied] test:TestEvidenceDirectory
- R4 [deferred-integration: transporte confere o fechamento declarado, derivação do escopo integral depende do contrato de packs] test:TestEvidenceDirectory test:TestEvidenceDirectoryWitnessInventory test:TestEvidenceDirectorySharedRestore test:TestEvidenceDirectoryRejectsSessionInventory test:TestEvidenceDirectoryRestoreWithOnlyInventoryID test:TestEvidenceDirectoryReadInventoryRefusals

### Execution log

2026-12-28 · Continuidade 13. SealedRunInventory compõe testemunho sem sessão, registro, transcrição e árvore local de selos em uma autorização própria. TestEvidenceDirectory passou com cópia e restauração de cinco objetos e rejeitou permissão parcial e digest divergente. Sem exportação de dependências externas ou migração. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. EvidenceDirectory.ReadInventory recupera o manifesto pelo digest autorizado sem o checkout original. A restauração por identidade testa perda do objeto, independência do destino e recusas de acesso, formato, tamanho e projeto. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12, a partir de knowledge:pose-continuation-11. TestEvidenceDirectoryInterruptedClosure interrompe a cópia do segundo objeto. O inventário só pode ser verificado depois da repetição completa. Verificações e limites em knowledge:pose-continuation-12.

2026-12-28 — knowledge:pose-continuation-09. R4. SealedBundleInventory confere o fechamento dos selos locais pelos filhos, incluindo identidade, digest e escopo. TestEvidenceDirectorySealedChildren exercita cópia autorizada, restauração independente, ausência, alteração e objeto não alcançável. Sem exportação implícita de referências externas ou artefatos citados no payload.

2026-12-28 — R4. TestEvidenceDirectorySharedRestore reproduziu restauração aceita com objeto ou manifesto vinculado fisicamente à origem. A transferência fixa o inventário antes dos callbacks e confere independência antes e depois da cópia. A primeira correção confundiu objeto ausente com indisponível. A suíte passou após restaurar essa distinção. RunWitnessInventory deriva apenas a testemunha v1, o registro validado e o transcript, com tamanhos e digests. A fixture de rejeição passou por duas restaurações com autorização pelo inventário. Sessão, eventos e tarefa não são admitidos por esse construtor. Permanecem pendentes o escopo completo, os packs e a decisão de adoção.

2026-12-27 — Dezesseis testes passaram com e sem race, além de vet e build. O host fornece o diretório e a permissão para o projeto e o digest do inventário. Objetos limitados a 256 MiB, conjunto a 512 MiB, manifesto a 4 MiB, 4096 entradas e 16384 arestas. Leitores de domínio continuam aplicando os seus limites, inclusive 4 MiB para bundles. Nenhum vínculo de autoridade ou substituição de original foi habilitado.

## 7. Final Report

### Delivered scope
Transporte local e diretório compartilhado opcionais na engine. A cópia e a restauração verificam a identidade do inventário autorizado. A adoção depende de contratos posteriores.
