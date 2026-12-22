# my-agent-v2

## Vocabulário

- **Motor**: o pi. Conversa com o modelo e roda as ferramentas.
- **Runtime**: o Ciel. Servidor, política, telas e histórico. É quem decide.

## Arquitetura

```
tela ↔ my-agent-server (Go) ↔ motor/entrada.mjs ↔ pi (npm)
                                    ↕                └ motor/ponte.ts
                               ciel-policy (Go)
```

| Caminho | O que é | Estado |
|---|---|---|
| `src/my-agent-server/` | servidor novo, em Go | atende a TUI; falta a web e o que está em `docs/porte-go.md` |
| `src/pi-sdk/` | instalação do pi, em versão exata | pronto |
| `web/server/`, `src/agents/`, `src/core/` | servidor antigo: Express + SDK da Anthropic | caminho padrão até o fim do porte |
| `tui/`, `web/client/` | telas; falam só `/api` e `/ws` | em uso |
| `src/tui-teste/` | protótipo da TUI em Go, com Bubble Tea | escolhida; não substitui a `tui/` ainda |

- Decisão: `docs/adr/0002-pi-como-motor.md`.
- Estado, dependências e "pronto quando" de cada fase: `docs/porte-go.md`. Mudou o estado de algo, atualizar lá.

## Regras do projeto

- Não editar o pi. Não fazer fork. Estender só por extensão, SDK ou RPC.
- Código novo em Go. TypeScript só na ponte com o pi.
- Não criar projeto novo. Tudo entra neste repositório.
- Não remover o Express antes de o servidor Go cobrir tudo.
- Não trocar servidor e tela ao mesmo tempo.
- Antes de propor ferramenta nova, procurar em `~/projetos/ciel/cmd` e `~/projetos/ciel/.artifacts`.
- Não alterar `~/projetos/ciel`. Só usar os binários dele.

## Já existe, não refazer

| Peça | Onde | Estado |
|---|---|---|
| Mapa do código para o agente | `ciel-map`, no `ciel` | falta ligar no servidor Go |
| Mapa visual para a pessoa | `project-map scan .` | pronto |
| Enhancer, aprende com os últimos rascunhos | `src/agents/enhance.ts` | falta portar para Go |
| Digest | `/digest` | pronto |
| Leitura de sessões e documentos grandes | `ciel-export` | pronto |

## Ordem do porte

Próxima: `ciel_map`. Os detalhes estão em `docs/porte-go.md`.

1. `ciel_map`
2. Enhancer
3. Resto da seção "Falta" de `src/my-agent-server/README.md`
4. Tirar o Express e o SDK da Anthropic
5. TUI definitiva em Go, com Bubble Tea, a partir de `src/tui-teste/bubble`

## Comandos

Na raiz:

```sh
npm test
npm run typecheck
```

Em `src/my-agent-server`:

```sh
go build -o bin/my-agent-server . && go vet ./... && go test ./...
node prova.mjs        # motor
node prova-api.mjs    # rotas, comparadas com o Express
node prova-ws.mjs     # /ws
```

Em `src/tui-teste`:

```sh
go vet ./... && go test -race ./... && go build -o bin/ ./bubble
node bancada.mjs bubble    # modelo falso
```

## Testes

- Usar modelo falso e perfil temporário. Nunca `~/.ciel`, `~/.pi` ou `~/.my-agent`.
- Não rodar modelo real sem autorização.
- A porta 3001 pode estar em uso pela pessoa. Não encerrar; usar outra.
- Encerrar só processos que você iniciou.

## Go

- Não ignorar erro com `_` sem comentário dizendo o motivo.
- Toda chamada de rede tem prazo (`context.WithTimeout`).
- Na TUI, nada de rede ou disco dentro do `Update`. Usar `tea.Cmd`.

## Git

- Repositório público. Conferir o que vai no commit.
- Commit e push só quando a pessoa pedir.
- Adicionar arquivo por arquivo. Nunca `git add .` ou `git add -A`.
- Deixar de fora mudanças que você não fez.
- Conventional Commits em português, um assunto por commit.
- Sessões exportadas ficam em `data/sessoes/`, que é ignorada.
- Nunca ler ou mostrar `.env`, chaves e tokens.

## Como responder

- Português, curto e direto. Resposta primeiro.
- Uma pergunta por mensagem, no fim.
- "Não" curto pode ser sobre outro assunto. Confirmar em uma linha antes de descartar algo.
- Pergunta não é pedido de mudança. Responder antes de editar.

## Recuperar contexto de uma sessão

O compact não apaga nada do `.jsonl`. Não escrever script para ler:

```sh
ciel-export --format claude --dir data/sessoes < sessao.jsonl   # gera o HTML
# exportar o Markdown pela tela do HTML
ciel-export doc toc sessao.md
ciel-export doc search sessao.md "termo"
ciel-export doc read sessao.md 12 13
```
