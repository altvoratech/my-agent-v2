# ADR 0006 — docguard portátil, com regras em arquivo

**Status:** Aceita
**Data:** 2026-12-23

## Contexto

O Ciel tem o `ciel-docguard`, que barra segredo, link quebrado, arquivo fora do lugar e código sem documento. As regras
dele estão no código, e ele depende do Project Map do Ciel. Aqui, bloquearia quase todas as pastas da raiz.

Na reorganização de pastas do Ciel ele bloqueou certo, mas com mensagem confusa: a regra vinha do disco, já nova, e os
arquivos vinham do índice do Git, ainda antigo.

## Decisão

1. **Um programa, um arquivo de regras por projeto:** [`scripts/docguard`](../../scripts/docguard/README.md) e
   `.docguard.json`. Módulo Go próprio, sem dependências, para servir a qualquer repositório.
2. **Regra e arquivos vêm do mesmo lugar:** do índice no commit, de cada commit no push, do disco no `check`.
3. **Commit sem `.docguard.json` só passa pela regra de segredos.** O histórico anterior não é cobrado.
4. **Arquivo movido sem alteração não pede documento.** O link que ficou para trás já bloqueia.
5. **Aqui, exigem documento** `server/`, `pi-sdk/core`, `real.mjs`, `web/client`, `scripts/` e os hooks. Ficam de fora o
   que vai sair (`anthropic-sdk/`, `tui/`) e as experiências (`labs/`).

## Consequências

- São duas versões: correção feita no Ciel não chega aqui sozinha, nem o contrário. O arquivo de regras do Ciel já foi
  testado com este programa, então ele pode trocar o dele por este.
- A conferência do disco usa `git ls-files`, e não o Project Map. O `ciel_map` pode avisar o agente antes do commit, mas
  isso é da fase dele.
- O gitleaks continua nos hooks: ele conhece mais tipos de segredo.

## Verificação

Testes com repositórios temporários em `scripts/docguard`, e o commit bloqueado de verdade em `scripts/check.test.mjs`.
Em 2026-12-23 o mesmo binário passou neste repositório e em um clone do Ciel, cada um com as suas regras.
