# my-agent-server

Servidor em Go que vai substituir o Express. Fica entre as telas e o motor (pi).

    tela ↔ my-agent-server (Go) ↔ motor/entrada.mjs ↔ pi (npm, nunca editado)
                                        ↕                └ motor/ponte.ts
                                   ciel-policy (Go)

- `internal/server/conversas.go`: `/api/chats`, nas mesmas tabelas do Express.
- `internal/server/projeto.go`: projetos recentes, pastas, arquivos e git.
- `internal/server/ws.go`: `/ws`, a língua da TUI e da web do my-agent. Traduz os eventos e grava cada ferramenta.
- `internal/server/web.go`, `chats.go`, `events.go`, `stream.go`: conversa com o motor, vinda do `ciel-server`.
- `motor/entrada.mjs`: traduz o que o pi não tem e consulta a política. Se a ponte não responder, recusa o prompt.
- `motor/ponte.ts`: extensão do pi. Guarda o modo e pergunta antes de cada ferramenta.

## Rodar

    go build -o bin/my-agent-server . && go test ./...
    node prova.mjs             # motor: 15 verificações
    node prova-api.mjs         # compara cada rota com o Express: 40 verificações
    node prova-ws.mjs          # /ws: 31 verificações
    node prova-ws.mjs tui      # abre a TUI do my-agent em cima do pi, com modelo falso
    node prova.mjs tela 4819   # abre a tela do Ciel, com modelo falso

Com modelo de verdade, só `read`, login guardado em `~/.my-agent`:

    node real.mjs login openai-codex
    node real.mjs modelos
    node real.mjs abrir [pasta]

Com a conta do Claude (`login anthropic`), o pi avisa na tela dele que o uso sai do "extra
usage", cobrado por token. A TUI do my-agent não mostra esse aviso; o `real.mjs` mostra.

O `read` recusa arquivos com cara de segredo (`.env`, chaves, `auth.json`, `.ssh`...) e
pergunta antes de ler fora do projeto. A regra está em `motor/entrada.mjs`, porque o
`ciel-policy` libera toda leitura; ela olha o nome do arquivo, não o conteúdo.

O log segue o do Express, em arquivos separados: `my-agent-server.log` (legível) e
`my-agent-server.jsonl` (para `jq`). Fica em `LOG_DIR` ou, sem ele, em `~/.my-agent/logs`; o
`real.mjs` usa a pasta `logs/` do my-agent-v2. Os arquivos crescem sem limite, como no Express.

As provas usam perfil e bancos temporários. Sem `-db`, as conversas ficam em
`~/.my-agent/chat.db`; o banco do Express (`data/chat.db`) não é usado.

As chamadas de ferramenta ficam na tabela `tool_calls`: argumentos e resultado, com
segredos por nome de campo ocultos e textos cortados em 2 KB. O texto completo fica na
sessão do pi. A política libera a pasta temporária do sistema sem perguntar.

Ainda vem de `~/projetos/ciel` (ou `CIEL_DIR`): o programa `ciel-policy` e a tela
usada na prova. Sem ele o servidor não funciona. O pi vem de `../pi-sdk`
(`npm ci --ignore-scripts` naquela pasta). A decisão está na [ADR 0002](../../docs/adr/0002-pi-como-motor.md).

## Digest

Veio do Ciel (`internal/digest`, `history`, `metrics`, `tasklist` e a tela em `exporthtml`). Na TUI,
`/digest` salva o HTML da conversa em `digests/`, no perfil. No terminal, na pasta do projeto:

    bin/my-agent-server digest                 # resumo da última sessão
    bin/my-agent-server digest --html --dir .  # a tela completa
    bin/my-agent-server digest export.md       # export do OpenCode

O HTML contém a conversa inteira, inclusive o que as ferramentas leram: não compartilhe sem olhar.
A tela do digest vem do pi, sob licença MIT (`internal/exporthtml/LICENSE`).

## Falta

- [ ] web do my-agent: só a TUI foi testada; a porta e a origem do Vite ainda precisam de ajuste
- [ ] juntar as duas listas de conversa: `/chats` (Ciel) e `/api/chats` (my-agent)
- [ ] `/api/providers`, `/api/enhance` e uploads (imagem é recusada com aviso)
- [ ] `/test`, perguntas ao dono e plano de tarefas na TUI
- [ ] esforço "Padrão" não desfaz um esforço escolhido antes na mesma conversa
- [ ] a TUI ainda liga o Express sozinha se nada estiver na porta 3001
- [ ] `bash` (a política precisa entender o comando)
- [ ] trazer o `ciel-policy` para cá e passar a trava de leitura para ele
- [ ] `ciel_map`, MCP, delegação, tarefas e perguntas
