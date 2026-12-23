# ADR 0005 — pastas por papel e linguagem

**Status:** Aceita
**Data:** 2026-12-22

## Contexto

`src/` era só o agente. O porte pôs ali um servidor em Go, a instalação do pi, os exemplos dele, uma experiência e um
protótipo de TUI. O nome da pasta não dizia o papel nem a linguagem, e `testes/` só tinha relatos.

## Decisão

1. **Primeiro o papel, depois a linguagem:** `labs/go`, `labs/ts`, `testes/go`, `testes/ts`. Pasta nova segue isso.
   Pasta de uma linguagem só não ganha subpasta, como `server/`, `pi-sdk/` e `anthropic-sdk/`.
2. **A linguagem é a do programa.** O arquivo de apoio fica com quem o usa, como a ponte em TypeScript de
   `labs/go/pi-rpc`.
3. **O que liga o pi ao servidor fica com o pi**, em `pi-sdk/core/`. O pi mesmo só existe em `node_modules/` e nunca é
   editado.
4. **Experiência fica em `labs/`.** O produto não importa de lá. Exceção: o `my-agent` abre a TUI em Go, de
   `labs/go/tui-teste`, até a definitiva ser escolhida.
5. **O agente antigo fica em `anthropic-sdk/`**, na raiz, e sai de uma vez quando o Express sair. O Express
   e a web dele ficam juntos, em `anthropic-sdk/web`.
6. **`testes/` tem relatos e provas de ponta a ponta.** Teste de unidade fica ao lado do código; o Go exige isso para
   testar o interior de um pacote.

## Consequências

- O comando `my-agent` é um link fora do repositório e precisa ser refeito para `pi-sdk/real.mjs`.
- Os exemplos do pi em `labs/ts/pi-sdk` usam a instalação de `pi-sdk/`, na raiz, por um link local, criado à mão uma vez.
- `src/` deixa de existir.
- `web/` recebe uma cópia da web do Ciel (commit `f4dbe2a25a`), **em teste**. Antes, a web do my-agent é que ficaria; a
  decisão final está no [TODO](../../TODO.md#decisões-da-pessoa). Mudança feita no Ciel não chega aqui sozinha.
- Ficaram de fora: a `tui/` e a cópia da TUI do pi, à espera da escolha de qual fica.

## Verificação

`TestEngineScriptExists` e `consultor.test.ts` falham se o motor ou o catálogo de fontes mudarem de lugar. O segundo
caso não daria erro nenhum: o guardião só perderia o catálogo. `git grep "labs/" -- server pi-sdk anthropic-sdk web`
só acha a TUI em Go, em `pi-sdk/real.mjs`.

## Próximo passo

Decidir o lugar das TUIs ([TODO](../../TODO.md#decisões-da-pessoa)).
