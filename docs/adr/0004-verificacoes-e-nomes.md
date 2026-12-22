# ADR 0004 — uma verificação para commit, push e CI, e nomes em inglês

**Status:** Aceita
**Data:** 2026-12-22

## Contexto

Os testes eram bons, mas nada obrigava a rodá-los. `npm ci` falhava em um clone novo, ninguém conferia os tipos da
`tui/` e o `npm audit` apontava 34 pacotes, 5 deles críticos. Os nomes de arquivo misturavam português e inglês, e
alguns não diziam o que o arquivo faz, como `bancada.mjs`.

## Decisão

1. **`scripts/check.sh` é a única definição de "está verde".** Os hooks e a CI só o chamam.
2. **Commit rápido, push completo.** O commit confere só o que mudou; o push confere tudo, com `-race`,
   staticcheck, govulncheck, `npm audit` e busca de segredos.
3. **O hook nunca altera arquivo.** Ele julga a formatação pelo que vai no commit e diz o que corrigir.
4. **Vulnerabilidade alta ou crítica se conserta.** Sem conserto, entra em `scripts/npm-audit.mjs` com motivo e
   prazo de até três meses. Hoje a lista está vazia.
5. **Nome de arquivo novo em inglês, dizendo o que ele faz** ([regra](../../CONTRIBUTING.md#nomes)). Os atuais só
   mudam depois do Express, para não misturar com o porte.
6. **A TUI vai ligar o servidor**, ou usar o que já estiver aberto ([desenho](../padronizacao.md#a-tui-liga-o-servidor)).

## Consequências

- Todo clone precisa ligar os hooks uma vez, com `git config core.hooksPath .githooks`.
- O push precisa de internet e leva de 10 a 25 segundos.
- vet, testes e tipos olham a pasta de trabalho. Mudança fora do commit pode influenciar; a CI vai fechar essa brecha.
- `seroval` e `parse5` ficam em versão forçada por `overrides`, porque o OpenTUI ainda pede as antigas.

Recusado: golangci-lint (reempacota o `vet` e o staticcheck), ESLint (o TypeScript fora da web vai sair), Husky e
Makefile (o Git já faz hooks) e `ciel-docguard` (bloqueia 11 itens da raiz deste repositório).

## Verificação

`node --test scripts/check.test.mjs` faz commits de verdade em repositórios temporários: arquivo com parte fora do
commit, nome com acento, máquina sem Go, segredo e teste que chama o Git.

## Próximo passo

`ciel_map`, a fase 1 do [porte](../porte-go.md). Depois dele, a [CI](../padronizacao.md#ci).
