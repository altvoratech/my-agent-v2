# Testes — my-agent-v2

> Como rodar tudo, em todas as linguagens: [TESTING.md](../../TESTING.md). Esta pasta é o registro histórico da suíte em TypeScript; o da suíte em Go está em [`../go`](../go/README.md).

Registro do que é testado, do que já falhou de verdade, e do que falta.
Última atualização: **2026-12-22** (números e e2e; o restante é de 2026-07-25).

## Panorama

| | |
|---|---|
| Runner | Vitest 4 (`environment: node`) |
| Comando | `npm test` · `npm run test:watch` |
| Arquivos | 11 |
| Casos | **163**, todos passando |
| Cobertura por chamada de modelo | **zero** — nenhum teste da suíte padrão chama LLM |
| Verificação com modelo real | `npm run e2e:portao` (opt-in, gasta token; [primeira execução em 2026-07-25](o-que-falhou.md)) |
| Código em Go | fora do `npm test`: ver [TESTING.md](../../TESTING.md) |

## Documentos

| Documento | O que responde |
|---|---|
| [inventario.md](inventario.md) | O que existe hoje, arquivo por arquivo, caso por caso |
| [o-que-deu-certo.md](o-que-deu-certo.md) | O que a suíte de fato prova — e por que se pode confiar nela |
| [o-que-falhou.md](o-que-falhou.md) | Falhas reais encontradas: bugs, testes que passavam errado, e o que só apareceu em produção |
| [o-que-melhorar.md](o-que-melhorar.md) | Lacunas, decisões pendentes e próximos passos, priorizados |

## Provas de ponta a ponta

São em Node, mas provam o servidor em Go com o pi de verdade e o modelo falso (`modelo.mjs`). Como rodar:
[TESTING.md](../../TESTING.md#rodar).

| Arquivo | Prova | Verificações |
|---|---|---|
| `prova.mjs` | o motor | 15 |
| `prova-api.mjs` | cada rota responde igual ao Express | 40 |
| `prova-ws.mjs` | o `/ws` usado pela web e pelas TUIs | 50 |

## Princípios em vigor

**Nenhum teste da suíte padrão chama modelo.** Determinismo e velocidade acima de fidelidade: a suíte roda em ~1 s. O que exige modelo real vive num script opt-in, fora do `npm test`.

**Lógica testável é extraída para função pura.** `classifyTurn`, `parseVerdict`, `chunkMarkdown`, `groupConsecutive` — todas puras, todas testadas sem mock. Quando algo é difícil de testar, o sinal é que a fronteira está no lugar errado.

**Dependência entra por injeção, não por import.** O portão recebe `judgeFn` e `onAudit` como parâmetros. Isso é o que permite testar a orquestração inteira sem banco e sem modelo — e é também o que mantém `src/anthropic-sdk/ts/core/` livre de `web/`.

**Teste que passaria com a implementação errada não é teste.** Dois casos assim foram encontrados e corrigidos nesta sessão — ver [o-que-falhou.md](o-que-falhou.md).
