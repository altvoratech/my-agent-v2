# my-agent-server

Servidor em Go que vai substituir o Express. Fica entre as telas e o motor (pi).

    tela ↔ my-agent-server (Go) ↔ motor/entrada.mjs ↔ pi (npm, nunca editado)
                                        ↕                └ motor/ponte.ts
                                   ciel-policy (Go)

- `internal/server/conversas.go`: `/api/chats`, nas mesmas tabelas do Express.
- `internal/server/projeto.go`: projetos recentes, pastas, arquivos e git.
- `internal/server/ws.go`: `/ws`, a língua da TUI e da web do my-agent. Traduz os eventos e grava cada ferramenta.
- `internal/server/web.go`, `chats.go`, `events.go`, `stream.go`: conversa com o motor, vinda do `ciel-server`.
- `internal/server/tester.go`: o `/test`, num motor à parte. Só a pessoa roda; o modelo não chama.
- `motor/entrada.mjs`: traduz o que o pi não tem e consulta a política. Se a ponte não responder, recusa o prompt.
- `motor/ponte.ts`: extensão do pi. Guarda o modo, pergunta antes de cada ferramenta e traz
  `ask_question` (perguntas à pessoa) e `tasklist` (plano; as regras ficam em `internal/tasklist`).

## Rodar

    go build -o bin/my-agent-server . && go test ./...
    node prova.mjs             # motor: 15 verificações
    node prova-api.mjs         # compara cada rota com o Express: 40 verificações
    node prova-ws.mjs          # /ws: 50 verificações
    node prova-ws.mjs tui      # abre a TUI do my-agent em cima do pi, com modelo falso
    node prova.mjs tela 4819   # abre a tela do Ciel, com modelo falso

Com modelo de verdade, `read`, perguntas e tarefas (outras com `MY_AGENT_TOOLS`), login guardado em
`~/.my-agent`. O `/test` roda comandos de verdade, mesmo assim:

    ln -s "$PWD/real.mjs" ~/.local/bin/my-agent   # uma vez só, nesta pasta
    my-agent login openai-codex
    my-agent modelos
    my-agent .                 # abre na pasta do terminal; ou my-agent ~/projeto

Com a conta do Claude (`login anthropic`), o pi avisa na tela dele que o uso sai do "extra
usage", cobrado por token. A TUI do my-agent não mostra esse aviso; o `real.mjs` mostra.

O `read` recusa arquivos com cara de segredo (`.env`, chaves, `auth.json`, `.ssh`...) e
pergunta antes de ler fora do projeto. A regra está em `motor/entrada.mjs`, porque o
`ciel-policy` libera toda leitura; ela olha o nome do arquivo, não o conteúdo.

O `bash` pergunta a cada comando. Com "sempre" na TUI ele para de perguntar, menos no que a
política marca (`git push`, `git reset --hard`...). Comando que cita arquivo de segredo é negado,
e o comando não recebe as variáveis de ambiente com nome de chave ou senha. É trava contra
descuido, não isolamento: um script do projeto ainda lê o que a sua conta lê.

Quando o modelo pede várias ferramentas na mesma mensagem, o motor pergunta uma por vez. O pedido
(`approval_request`) leva em `next` as que vêm depois, e em `toolId` a chamada em questão, para a tela mostrar
todas juntas. Quem responde a cada uma continua sendo a tela: a que muda depois de aprovada, ou que a política
marca, tem que ser perguntada de novo. Por ora só o [protótipo em Go](../tui-teste/README.md) usa isso. A espera
pela resposta não entra no tempo da ferramenta.

No `/test` os comandos rodam sem perguntar, porque rodar `/test` já é a autorização; o que a
política marca ainda pergunta. Ele não tem ferramenta de escrita, mas um comando pode escrever.
Usa o modelo da conversa, ocupa a vez dela (Ctrl+C para) e guarda as sessões em `tester/`, no perfil.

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

A ordem e as dependências estão no [plano do porte](../../docs/porte-go.md).

- [ ] web do my-agent: só a TUI foi testada; a porta e a origem do Vite ainda precisam de ajuste
- [ ] juntar as duas listas de conversa: `/chats` (Ciel) e `/api/chats` (my-agent)
- [ ] `/api/providers`, `/api/enhance` e uploads (imagem é recusada com aviso)
- [ ] esforço "Padrão" não desfaz um esforço escolhido antes na mesma conversa
- [ ] a TUI ainda liga o Express sozinha se nada estiver na porta 3001
- [ ] o plano de tarefas some do painel se o servidor reiniciar (o modelo ainda o tem); a tela do Ciel não responde perguntas
- [ ] trazer o `ciel-policy` para cá e passar a trava de leitura para ele
- [ ] `ciel_map`, MCP e delegação
