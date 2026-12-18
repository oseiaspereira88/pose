# ADR: Sessões de revisão locais por árvore de trabalho

## Status

Accepted em 18/12/2026 pelo mantenedor. Resolve a questão de privacidade da [decisão de layout](2026-12-02-instance-layout-by-purpose.md) para a [spec de posicionamento](../specs/2026-12-02-pose-review-private-placement.md).

## Context

Uma sessão permite retomar uma interação. Um log privado pode conter dados anteriores à redação. Em `evidence/`, seria necessário distinguir esses objetos das provas compartilháveis em cada clone, cópia, leitor e exportador. Retirar o material já publicado exigiria tratar também os históricos e as réplicas. Uma família local preserva o isolamento entre worktrees e evita converter credenciais em evidência.

## Decision

Manter `.pose/review-private/` e `.pose/private-evidence/` fora do Git nos caminhos atuais em ambos os layouts. Instalar, atualizar, migrar ou clonar não transfere estado privado. A segunda raiz é reservada a material privado local. Aplicar as mesmas exclusões a locks, chaves e logs privados. O inventário só expõe agregados. Nenhum pacote de revisão pode incluir ou enumerar esses objetos, mesmo como entrada excluída.

A raiz de sessões pertence ao usuário e restringe o acesso a ele (0700 em Unix, referências 0600). Verificar antes de gravar ou retomar. Recusar links, propriedade ou permissões inseguras e regra de exclusão divergente. Não reparar automaticamente dados de dono desconhecido. No Windows o operador deve restringir a ACL local. O Git não é controle de acesso. Uma inclusão forçada exige intervenção do responsável e eventual revogação de credenciais.

## Consequences

Só a árvore original pode retomar com a referência local. Preservar material ativo, retomável ou de proprietário desconhecido independentemente da idade. A [política de ciclo de vida](2026-12-17-storage-lifecycle-and-historical-verification.md) não autoriza remoção. Backups e pacotes externos devem usar seleção explícita dos artefatos públicos.
