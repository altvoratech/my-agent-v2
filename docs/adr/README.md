# Decisões (ADRs)

| ADR | Decisão | Status |
|---|---|---|
| [0001](0001-motor-multi-provider.md) | Vários provedores atrás de uma interface em TypeScript | Revista pela 0002 |
| [0002](0002-pi-como-motor.md) | pi como motor instalado, servidor em Go | Aceita, em andamento |
| [0003](0003-componentes-da-tui.md) | Uma janela, uma língua e dados da API na TUI em Go | Aceita |
| [0004](0004-verificacoes-e-nomes.md) | Uma verificação para commit, push e CI; nomes em inglês | Aceita |
| [0005](0005-pastas-por-papel-e-linguagem.md) | Pastas por papel e linguagem; experiências em `labs/` | Aceita |
| [0006](0006-docguard-portatil.md) | docguard portátil, com regras em arquivo | Aceita |
| [0007](0007-sem-ligacao-com-o-ciel.md) | A política vem para cá; nada depende do Ciel | Aceita |

## Quando escrever

Uma sessão que decide algo termina com uma ADR de até uma página. Sessão sem decisão não gera arquivo: o que
mudou vai para o [CHANGELOG](../../CHANGELOG.md) e o que falta, para o [TODO](../../TODO.md).

Uma decisão que muda ganha ADR nova. Na antiga, só o status muda.

## Modelo

```markdown
# ADR NNNN — título com a decisão

**Status:** Proposta | Aceita | Revista por [NNNN](…)
**Data:** AAAA-MM-DD

## Contexto
O problema e o que o causava.

## Decisão
O que passa a valer.

## Consequências
O que melhora, o que custa e o que foi recusado.

## Verificação
Como saber se continua valendo.

## Próximo passo
O que vem a seguir, com link para o TODO.
```
