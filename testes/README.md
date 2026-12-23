# Testes

Registro do que é testado, do que já falhou e do que falta, uma pasta por linguagem. Como rodar tudo:
[TESTING.md](../TESTING.md).

| Pasta | O que há |
|---|---|
| [`go/`](go/README.md) | relato da suíte em Go: servidor e TUI |
| [`ts/`](ts/README.md) | relatos da suíte em TypeScript e as provas de ponta a ponta |

As provas (`ts/prova*.mjs`) e o modelo falso (`ts/modelo.mjs`) são em Node, mas provam o servidor em Go com o pi de
verdade.

O teste de unidade fica ao lado do código que ele prova, e não aqui: em Go, só um arquivo da mesma pasta enxerga o
interior do pacote.
