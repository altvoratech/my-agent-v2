# ADR 0005 — pastas por papel e linguagem

**Status:** Aceita
**Data:** 2026-12-22

## Contexto

`src/` era só o agente. O porte pôs ali um servidor em Go, a instalação do pi, os exemplos dele, uma experiência e um
protótipo de TUI. O nome da pasta não dizia o papel nem a linguagem, e `testes/` só tinha relatos.

## Decisão

1. **Primeiro o papel, depois a linguagem:** `server/go`, `server/ts`, `testes/go`, `testes/ts`. Pasta nova segue isso.
2. **A linguagem é a do programa.** O arquivo de apoio fica com quem o usa, como a ponte em TypeScript de
   `labs/go/pi-rpc`. No servidor, a parte em Node é grande o bastante para ter pasta: `server/ts`.
3. **Experiência fica em `labs/`.** O produto não importa de lá.
4. **O agente antigo fica em `src/anthropic-sdk/ts`**, e sai de uma vez quando o Express sair.
5. **`testes/` tem relatos e provas de ponta a ponta.** Teste de unidade fica ao lado do código; o Go exige isso para
   testar o interior de um pacote.

## Consequências

- O comando `my-agent` é um link fora do repositório e precisa ser refeito para `server/ts/real.mjs`.
- Os exemplos do pi em `labs/ts/pi-sdk` usam a instalação de `src/pi-sdk` por um link local, criado à mão uma vez.
- Ficaram de fora: as três TUIs, à espera da escolha de qual fica; o Express, em `web/server`, porque a `tui/` o abre
  por esse caminho; e `src/pi-sdk`, que é só a instalação do pi.

## Verificação

`TestEngineScriptExists` e `consultor.test.ts` falham se o motor ou o catálogo de fontes mudarem de lugar. O segundo
caso não daria erro nenhum: o guardião só perderia o catálogo. `git grep "labs/" -- server src web tui` não acha nada.

## Próximo passo

Decidir o lugar das TUIs ([TODO](../../TODO.md#decisões-da-pessoa)).
