# Porte para Go: estado e ordem de execução

Conferido no código em **2026-12-22**. A decisão está na [ADR 0002](adr/0002-pi-como-motor.md): o pi é o
motor instalado, o servidor passa a ser Go, e o Express só sai quando o servidor Go cobrir tudo.

## Estado

| Componente | Onde | Estado |
|---|---|---|
| Conversas, projeto, git, modelos, `/ws`, `/digest`, `/test` | `src/my-agent-server` | ✅ pronto, com provas |
| `read`, `write`, `bash`, perguntas e plano de tarefas | `src/my-agent-server/motor` | ✅ pronto |
| Aprovação em lote | servidor Go e protótipo em Go | ✅ Bubble Tea permite seleção parcial e revogação das permissões da conversa; a TUI atual e a web ainda perguntam uma por uma |
| Plano e comandos do Tester | `src/tui-teste/bubble` | ✅ painel atualizado por `TodoWrite` e comandos expansíveis; persistência do plano após reinício pendente na fase 3d |
| TUI atual (OpenTUI) no servidor Go | `tui/` | ✅ funciona; sozinha, ainda liga o Express |
| TUI em Go (Bubble Tea) | `src/tui-teste` | 🟡 protótipo escolhido; [o que falta](../src/tui-teste/README.md#falta) |
| Web no servidor Go | `web/client` | ⬜ não testada; o servidor recusa a origem do Vite |
| `ciel_map`, enhancer, providers, uploads, MCP e delegação | — | ⬜ pendente |
| `ciel-policy` neste repositório | — | ⬜ pendente; **sem ele, quem clona não roda o servidor Go** |
| Express e SDK da Anthropic | `web/server`, `src/agents`, `src/core` | 🔵 caminho padrão até a fase 4 |

## Ordem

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

- Portar `src/agents/enhance.ts`: as mesmas instruções e os 5 últimos pares de `prompt_examples`. O `/ws` do
  servidor Go já grava os pares; falta a rota.
- Rodar em um motor à parte, sem ferramentas, como o `/test`.
- **Pronto quando:** com modelo falso, a resposta tem os mesmos campos do Express, os pares chegam ao modelo e
  texto vazio devolve 400.

### 3a. Política neste repositório

- Trazer o código do `ciel-policy` e passar para ele a trava de leitura que hoje está em `motor/entrada.mjs`.
- **Pronto quando:** um clone limpo compila e passa nas provas sem `CIEL_DIR`.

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

### 5. TUI definitiva

- **Pronta quando:** faz tudo o que a `tui/` faz hoje, e só então a `tui/` sai.

## Decisão em aberto

Estas peças só existem no caminho do Express. Antes da fase 4, cada uma precisa ser portada ou aposentada:

- guardião e RAG (`src/agents/guardian.ts`, `consultor.ts`, `src/rag`);
- subagentes (`src/agents/subagents.ts`);
- portão de delegação (`src/core/delegation-gate.ts`);
- `guard.ts`, cujo papel no servidor Go é da política.

## Como conferir

```sh
npm test && npm run typecheck                         # raiz
cd src/my-agent-server
go vet ./... && go test ./...
node prova.mjs && node prova-api.mjs && node prova-ws.mjs
cd ../tui-teste && go vet ./... && go test -race ./...
```

Nada disso chama modelo de verdade.
