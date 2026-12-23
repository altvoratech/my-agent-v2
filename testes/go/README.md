# Testes em Go

O que cada pacote prova, em 2026-12-22. Como rodar, telas de referência e fuzz: [TESTING.md](../../TESTING.md). A
contagem sai de `go test -list . ./...`, na pasta do módulo.

## Servidor (`server`)

| Pacote | Testes | Prova |
|---|---|---|
| raiz | 8 | sobe e encerra; com `-owned`, espera a última tela; `digest`; acha o script do motor; a política responde na ordem |
| `internal/config` | 1 | caminhos do projeto |
| `internal/digest` | 7 | resumo da sessão: turnos, aprovações, linha do tempo e notas privadas |
| `internal/history` | 6 | ramos, arquivo cortado ou corrompido, leitura ao mesmo tempo |
| `internal/metrics` | 8 | contagem de aprovações, tarefas e uso delegado, sem vazar conteúdo |
| `internal/policy` | 13 | comandos, caminhos, scripts e Git: o que passa, o que pergunta e o que é recusado, com variações |
| `internal/rpc` | 13 | conversa com o motor: resposta fora de ordem, cancelamento, processo travado ou perdido |
| `internal/server` | 13 | rotas, origem no navegador, aprovação com prazo, códigos de erro, saída inteira das ferramentas |
| `internal/storage` | 4 | banco inválido ou por atalho é recusado, sem ser trocado |
| `internal/tasklist` | 5 | mudanças de estado, dependências e limites do plano |

Sem teste próprio: `internal/exporthtml` (modelos do HTML) e `internal/session` (tipos).

## TUI (`labs/go/tui-teste`)

| Pacote | Testes | Prova |
|---|---|---|
| `bubble` | 55, com 3 fuzz e 3 benchmarks | tela, teclas, clique, janelas e prévias, contra um servidor falso |
| `chat` | 35, com 1 fuzz | protocolo, queda de rede, textos em inglês e separação entre `chat/` e `bubble/` |
| `launch` | 6 | liga ou divide o servidor, porta ocupada, chaves fora do ambiente |

## O que falta

As rotas e o `/ws` completos são provados de fora, pelas [provas em Node](../ts/README.md#provas-de-ponta-a-ponta), e
não por teste em Go.
