# ADR 0002 — pi como motor instalado, servidor em Go

**Status:** **Aceito — em andamento**
**Data:** 2026-12-22
**Revê:** [ADR 0001](0001-motor-multi-provider.md)

## Contexto

A ADR 0001 adiou o multi-provider e recomendou uma interface `Engine` em TypeScript sobre o
`claude-agent-sdk`. Uma opção ficou de fora: **orquestrar processos**. O
[pi](https://www.npmjs.com/package/@earendil-works/pi-coding-agent) já fala com vários
provedores, guarda sessões e expõe tudo por RPC, uma linha JSON por mensagem.

A outra tentativa do autor, um fork do pi, mostrou o custo do caminho oposto: cada atualização
do original vira trabalho de manutenção.

## Decisão

1. **O pi é dependência instalada, em versão exata, e nunca é editado.** Sem fork.
2. **O servidor passa a ser um binário Go**, `src/my-agent-server`, com a mesma língua do
   Express (`/api` e `/ws`). A TUI e o web chat continuam sendo as telas.
3. **A segurança fica fora do motor.** Uma extensão pequena pergunta antes de cada ferramenta, e
   quem responde é a política, em outro processo. Se a ponte não responder, o pedido é recusado.
4. **O porte é por partes.** O Express e o `claude-agent-sdk` ficam até o servidor Go cobrir tudo,
   e saem juntos no fim. A ordem está no [plano do porte](../porte-go.md).
5. **A TUI definitiva também será em Go**, com Bubble Tea, e é a última fase. Até lá a `tui/` continua
   (acrescentado em 2026-12-22, depois do teste em [`src/tui-teste`](../../labs/go/tui-teste/README.md)).

```
tela ↔ my-agent-server (Go) ↔ motor/entrada.mjs ↔ pi (npm)
                                    ↕                └ motor/ponte.ts
                               ciel-policy (Go)
```

## Consequências

**Ganhos:** modelos de vários provedores na mesma conversa; atualizar o motor é trocar um número
de versão e repetir as provas; bem menos TypeScript para manter.

**Custos:**

- O `guard.ts`, o portão de delegação, os subagentes, o guardião e o enhancer **não** valem no
  servidor Go. Cada um precisa ser portado ou aposentado.
- Enquanto o porte não termina, há dois servidores e dois bancos de conversa.
- O binário `ciel-policy` ainda vem de outro projeto do autor. **Quem clonar este repositório não
  consegue rodar o servidor Go** até ele ser trazido para cá. O caminho do Express não muda.
- Com a conta do Claude, o pi avisa que o uso é cobrado por token, fora do limite do plano.

## Como saber se continua valendo

As provas em `src/my-agent-server` rodam sem modelo real: o motor, cada rota comparada com o
Express, e o `/ws`. Atualizou o pi, repete as três.
