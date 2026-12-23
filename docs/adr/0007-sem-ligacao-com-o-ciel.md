# ADR 0007 — sem ligação com o Ciel

**Status:** Aceita
**Data:** 2026-12-23

## Contexto

O servidor usava o programa `ciel-policy`, compilado em `~/projetos/ciel`. O Ciel mudou os binários de pasta e o
`my-agent` parou: a prova do motor passou de 15 para 0 de 15. Quem clonava este repositório também não conseguia rodar.

## Decisão

Nada aqui lê, chama ou compila algo de `~/projetos/ciel`.

- A política veio para `server/internal/policy`, com os testes (commit `f4dbe2a25a` do Ciel).
- Ela roda como `my-agent-server policy`, em outro processo, como o `tasklist` já fazia. Não há um segundo programa
  para compilar nem caminho para configurar: `CIEL_DIR` e `CIEL_POLICY` deixam de existir.
- Se a política não abrir ou cair, tudo continua sendo recusado.
- Do Ciel ficou de fora o que ninguém chama aqui: o registro de permissões por pasta e o de recusas anteriores.
- Protege o perfil do my-agent, e não mais o do Ciel.

## Consequências

- Conserto na política do Ciel não chega sozinho. Quem quiser, copia.
- O `ciel_map` não pode depender do programa `ciel-map`. De onde vem o mapa se decide no começo da fase 1.
- A trava de leitura continua em `pi-sdk/core/entrada.mjs`; passá-la para o Go é o que resta da fase 3a.
- Nomes como `ciel_status` ficam: são do protocolo entre as partes daqui.
- `ciel-export` e `project-map` são ferramentas globais da pessoa. O projeto não precisa delas para funcionar.

## Verificação

As três provas rodam com `HOME` temporário e só com as variáveis que elas mesmas passam. Se algo voltar a procurar o
Ciel, elas quebram.

## Próximo passo

A trava de leitura e o mapa, no [TODO](../../TODO.md).
