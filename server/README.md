# my-agent-server

Servidor em Go que vai substituir o Express. Fica entre as telas e o motor (pi).

    tela ↔ my-agent-server (Go) ↔ core/entrada.mjs ↔ pi (npm, nunca editado)
                                        ↕                └ core/ponte.ts
                                   my-agent-server policy

- `internal/server/conversas.go`: `/api/chats`, nas mesmas tabelas do Express.
- `internal/server/projeto.go`: projetos recentes, pastas, arquivos e git.
- `internal/server/ws.go`: `/ws`, a língua da TUI e da web do my-agent. Traduz os eventos e grava cada ferramenta.
- `internal/server/web.go`, `chats.go`, `events.go`, `stream.go`: conversa com o motor, vinda do `ciel-server`.
- `policy.go` e `internal/policy`: decidem se cada ferramenta roda, pergunta ou é recusada. O servidor é também a
  política: `my-agent-server policy` lê um pedido por linha e responde um por linha.
- `internal/server/tester.go`: o `/test`, num motor à parte. Só a pessoa roda; o modelo não chama.
- `../pi-sdk/core/entrada.mjs`: traduz o que o pi não tem e consulta a política. Se a ponte não responder, recusa o prompt.
- `../pi-sdk/core/ponte.ts`: extensão do pi. Guarda o modo, pergunta antes de cada ferramenta e traz
  `ask_question` (perguntas à pessoa) e `tasklist` (plano; as regras ficam em `internal/tasklist`).

## Rodar

    go build -o bin/my-agent-server . && go test ./...
    cd ../testes/ts
    node prova.mjs             # motor: 15 verificações
    node prova-api.mjs         # compara cada rota com o Express: 40 verificações
    node prova-ws.mjs          # /ws: 50 verificações
    node prova-ws.mjs tui      # abre a TUI do my-agent em cima do pi, com modelo falso
    node prova.mjs tela 4819   # abre a web (../web), com modelo falso

Com modelo de verdade e login guardado em `~/.my-agent`. O comando abre a [TUI em Go](../labs/go/tui-teste/README.md),
que liga este servidor ou usa o que já está aberto. Compile os dois antes:

    ln -s "$PWD/pi-sdk/real.mjs" ~/.local/bin/my-agent   # uma vez só, na raiz do repositório
    my-agent login openai-codex
    my-agent modelos
    my-agent                   # abre na pasta do terminal; ou my-agent ~/projeto
    my-agent ajuda

O modelo pode ler, escrever e rodar comandos. **Escrever dentro do projeto não pergunta**; cada comando pergunta.
Para só ler: `MY_AGENT_TOOLS=read,ask_question,tasklist my-agent`. O `/test` roda comandos mesmo assim.

Com `-owned`, o servidor encerra quando quem o ligou sai e não há outra tela aberta.

Com a conta do Claude (`login anthropic`), o pi avisa na tela dele que o uso sai do "extra
usage", cobrado por token. A TUI atual não mostra esse aviso; a TUI em Go mostra junto do custo.

O `read` recusa arquivos com cara de segredo (`.env`, chaves, `auth.json`, `.ssh`...) e
pergunta antes de ler fora do projeto. A regra está em `../pi-sdk/core/entrada.mjs`, porque a
política libera toda leitura; ela olha o nome do arquivo, não o conteúdo.

O `bash` pergunta a cada comando. Com "sempre" na TUI ele para de perguntar, menos no que a
política marca (`git push`, `git reset --hard`...). Comando que cita arquivo de segredo é negado,
e o comando não recebe as variáveis de ambiente com nome de chave ou senha. É trava contra
descuido, não isolamento: um script do projeto ainda lê o que a sua conta lê.

Quando o modelo pede várias ferramentas na mesma mensagem, o motor pergunta uma por vez. O pedido
(`approval_request`) leva em `next` as que vêm depois, e em `toolId` a chamada em questão, para a tela mostrar
todas juntas. Quem responde a cada uma continua sendo a tela: a que muda depois de aprovada, ou que a política
marca, tem que ser perguntada de novo. Por ora só o [protótipo em Go](../labs/go/tui-teste/README.md) usa isso. A espera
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
segredos por nome de campo ocultos e textos cortados em 2 KB. A saída inteira, que o pi limita a 50 KB,
fica em `tool_outputs` e sai em `GET /api/tools/{id}`, para a tela que expande a ferramenta. A política libera a pasta temporária do sistema sem perguntar.

De fora só vem o pi, de `../pi-sdk` (`npm ci --ignore-scripts` naquela pasta). As decisões estão na
[ADR 0002](../docs/adr/0002-pi-como-motor.md) e na [ADR 0007](../docs/adr/0007-sem-ligacao-com-o-ciel.md).

## Digest

Veio do Ciel (`internal/digest`, `history`, `metrics`, `tasklist` e a tela em `exporthtml`). Na TUI,
`/digest` salva o HTML da conversa em `digests/`, no perfil. No terminal, na pasta do projeto:

    bin/my-agent-server digest                 # resumo da última sessão
    bin/my-agent-server digest --html --dir .  # a tela completa
    bin/my-agent-server digest export.md       # export do OpenCode

O HTML contém a conversa inteira, inclusive o que as ferramentas leram: não compartilhe sem olhar.
A tela do digest vem do pi, sob licença MIT (`internal/exporthtml/LICENSE`).

## Falta

Está no [TODO](../TODO.md#servidor-go); a ordem e as dependências, no [plano do porte](../docs/porte-go.md).
