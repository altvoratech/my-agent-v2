# Porte para Go: estado e ordem de execução

Conferido no código em **2026-12-22**. A decisão está na [ADR 0002](adr/0002-pi-como-motor.md): o pi é o
motor instalado, o servidor passa a ser Go, e o Express só sai quando o servidor Go cobrir tudo.

## Estado

| Componente | Onde | Estado |
|---|---|---|
| Conversas, projeto, git, modelos, `/ws`, `/digest`, `/test` | `server/go` | ✅ pronto, com provas |
| `read`, `write`, `bash`, perguntas e plano de tarefas | `server/ts/motor` | ✅ pronto |
| Aprovação em lote | servidor Go e TUI em Go | ✅ com seleção parcial; a TUI atual e a web ainda perguntam uma por uma |
| Perguntas, plano e Tester na TUI em Go | `src/tui-teste/bubble` | ✅ pronto; o plano ainda some se o servidor reiniciar (fase 3d) |
| Níveis de Thinking e códigos de erro na API | `server/go` | ✅ pronto; só a TUI em Go usa |
| TUI atual (OpenTUI) no servidor Go | `tui/` | ✅ funciona; sozinha, ainda liga o Express |
| TUI em Go (Bubble Tea) | `src/tui-teste` | 🟡 o comando `my-agent` a abre em qualquer pasta; [o que falta](../TODO.md#tui-em-go) |
| Web no servidor Go | `web/client` | ⬜ não testada; o servidor recusa a origem do Vite |
| `ciel_map`, enhancer, providers, uploads, MCP e delegação | — | ⬜ pendente |
| `ciel-policy` neste repositório | — | ⬜ pendente; **sem ele, quem clona não roda o servidor Go** |
| Express e SDK da Anthropic | `web/server`, `src/anthropic-sdk/ts/agents`, `src/anthropic-sdk/ts/core` | 🔵 caminho padrão até a fase 4 |

## Ordem

Em 2026-12-22 os componentes da TUI em Go ([ADR 0003](adr/0003-componentes-da-tui.md)) passaram à frente da
fase 1, por escolha da pessoa. No mesmo dia, abrir com um comando em qualquer pasta também passou à frente:
ter que rodar `npm run` era o que impedia o uso. A próxima continua sendo o `ciel_map`; a [CI](padronizacao.md#ci) vem logo
depois dele.

| Fase | O que fazer | Depende de |
|---|---|---|
| **1. `ciel_map`** | mapa do código como ferramenta do modelo | programa `ciel-map` |
| **2. Enhancer** | `POST /api/enhance` em Go | — |
| **3a. Política** | trazer o `ciel-policy` para cá | — |
| **3b. Web** | web chat no servidor Go | 2 |
| **3c. Providers e uploads** | `/api/providers` e imagens coladas | 3b |
| **3d. Acertos** | effort, listas de conversa, plano, banco antigo | — |
| **3e. MCP e delegação** | desenhar antes, em uma ADR | 1 e 3a |
| **4. Tirar o Express** | remover `web/server` e o SDK da Anthropic | todas as anteriores e a [decisão em aberto](#decisão-em-aberto) |
| **5. TUI definitiva** | promover o protótipo em Go | 4 |

### 1. `ciel_map`

- Declarar a ferramenta em `motor/ponte.ts`, como já é feito com `tasklist`, e incluí-la na lista de
  `motor/entrada.mjs`.
- Um subcomando do `my-agent-server` conversa com o `ciel-map` por entrada e saída padrão, com prazo por consulta.
- **Pronto quando:** com modelo falso, a consulta `overview` responde; sem o programa, a ferramenta não aparece.

### 2. Enhancer

- Portar `src/anthropic-sdk/ts/agents/enhance.ts`: as mesmas instruções e os 5 últimos pares de `prompt_examples`. O `/ws` do
  servidor Go já grava os pares; falta a rota.
- Rodar em um motor à parte, sem ferramentas, como o `/test`.
- **Pronto quando:** com modelo falso, a resposta tem os mesmos campos do Express, os pares chegam ao modelo e
  texto vazio devolve 400.

### 3a. Política neste repositório

- Trazer o código do `ciel-policy` e passar para ele a trava de leitura que hoje está em `motor/entrada.mjs`.
- **Pronto quando:** um clone limpo compila e passa nas provas sem `CIEL_DIR`, e as três provas rodam na
  [CI](padronizacao.md#ci).

### 3b. Web no servidor Go

- Aceitar a origem do Vite sem abrir para outros sites: a checagem de `Host` e `Origin` continua.
- **Pronto quando:** conversa, aprovação e enhancer funcionam no navegador.

### 3c. Providers e uploads

- `/api/providers`, decidindo antes como ele convive com o login do pi, e imagens coladas.
- **Pronto quando:** as rotas estão na `prova-api.mjs` e a imagem chega ao modelo falso.

### 3d. Acertos

Independentes entre si; cada um entra com a sua verificação.

- Effort "Padrão" desfaz um effort escolhido antes.
- Uma lista só de conversas, em vez de `/chats` e `/api/chats`.
- O plano de tarefas volta ao painel depois de reiniciar o servidor.
- Trazer as conversas de `data/chat.db` (Express) para o banco novo.

### 3e. MCP e delegação

- Mexe com permissão e custo, por isso começa por uma ADR.
- **Pronto quando:** a ADR foi aceita e as provas cobrem aprovação dentro da delegação.

### 4. Tirar o Express e o SDK

- Trocar o servidor que `tui/server-bootstrap.ts` liga, depois remover `web/server` e a dependência.
- **Pronto quando:** `git grep anthropic-ai` só acha registro histórico e as provas não precisam mais do Express
  para comparar.
- Depois, a [troca de nomes e a limpeza](padronizacao.md#nomes-pelo-propósito).

### 5. TUI definitiva

- **Pronta quando:** faz tudo o que a `tui/` faz hoje, e só então a `tui/` sai. O `src/tui-teste` passa a se chamar
  `src/my-agent-tui` ([nomes](padronizacao.md#nomes-pelo-propósito)).

## Decisão em aberto

Estas peças só existem no caminho do Express. Antes da fase 4, cada uma precisa ser portada ou aposentada:

- guardião e RAG (`src/anthropic-sdk/ts/agents/guardian.ts`, `consultor.ts`, `src/anthropic-sdk/ts/rag`);
- subagentes (`src/anthropic-sdk/ts/agents/subagents.ts`);
- portão de delegação (`src/anthropic-sdk/ts/core/delegation-gate.ts`);
- `guard.ts`, cujo papel no servidor Go é da política.

## Como conferir

Os comandos de cada pasta estão no [TESTING.md](../TESTING.md). Nada disso chama modelo de verdade.
