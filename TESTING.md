# Testes

Nada aqui chama modelo de verdade, usa o seu perfil ou gasta token, menos o que está em
[Com modelo de verdade](#com-modelo-de-verdade).

## Rodar

`npm run check`, na raiz, roda tudo desta tabela menos as provas, e mais as verificações de segurança. É o que o hook
de push faz ([hooks](CONTRIBUTING.md#hooks)). Uma parte só: `bash scripts/check.sh go`, `ts` ou `security`.

| Pasta | Comando | Leva |
|---|---|---|
| raiz (TypeScript) | `npm test` e `npm run typecheck` | segundos |
| `scripts/` | `node --test scripts/*.test.mjs` | segundos |
| `scripts/docguard` | `go vet ./... && go test -race ./...` | segundos |
| `web` | `npm run check && npm run verify` | segundos |
| `server` | `go vet ./... && go test -race ./...` | segundos |
| raiz (provas) | `(cd server && go build -o bin/my-agent-server .)` e `npm --prefix web run build`; depois `node testes/ts/prova.mjs`, `node testes/ts/prova-api.mjs` e `node testes/ts/prova-ws.mjs` | uns 40 s, ao mesmo tempo |
| `labs/go/tui-teste` | `gofmt -l . && go vet ./... && go test -race ./...` | uns 10 s |

As três provas são independentes e podem rodar ao mesmo tempo. Elas precisam do `ciel-policy`
([o que o servidor pede](server/README.md#rodar)).

O hook de commit roda o que cobre a pasta que mudou. As provas, não: mudou o servidor, rode as três.

## O que cada camada prova

| Camada | Onde | Prova |
|---|---|---|
| Hooks | `scripts/check.test.mjs` | commits de verdade em repositórios temporários: índice, segredo, máquina sem Go |
| Regra | `*_test.go`, em tabelas | nomes, níveis de Thinking, larguras, recusas, códigos de erro |
| Idioma | `chat/texto_test.go` | nenhum texto da TUI em Go fora do inglês |
| Arquitetura | `chat/texto_test.go` | `chat/` não importa `bubble/` nem biblioteca de tela |
| Protocolo | `chat/rede_test.go`, `chat/pergunta_test.go` | queda, demora, envio repetido, resposta dada em outra tela |
| Fluxo | `bubble/pergunta_test.go`, `bubble/tela_test.go` | teclas, clique e colagem na tela inteira, contra um servidor falso |
| Tela | `bubble/testdata/*.golden` | dez cenas em 40×12, 80×24, 110×30 e 160×50 |
| Entrada hostil | `FuzzApply`, `FuzzScreen`, `FuzzRenderPanel`, `FuzzWindow` | texto e JSON quaisquer não quebram a tela, não passam da largura e não mandam código ao terminal |
| Desempenho | `BenchmarkStreaming`, `BenchmarkLongChat` | resposta chegando e conversa de 1.000 mensagens |
| Ponta a ponta | as três provas e a bancada | servidor, pi e tela juntos, com modelo falso |

Só a biblioteca padrão do Go (`testing`, `httptest`, `go/parser`). Não acrescente biblioteca de teste.

## Telas de referência

Mudou o desenho de propósito? Regrave e **leia o diff** antes do commit:

```sh
cd labs/go/tui-teste
go test ./bubble -run TestScreens -update
git diff bubble/testdata
```

Os arquivos não guardam cor. Uma cena nova entra em `scenes`, em `bubble/tela_test.go`.

## Fuzz

O `go test` comum só repete os casos guardados. Para procurar novos, um alvo por vez:

```sh
cd labs/go/tui-teste
go test ./bubble -run xxx -fuzz 'FuzzScreen$' -fuzztime 30s -fuzzminimizetime 1x
```

Sem `-fuzzminimizetime 1x`, o Go passa a maior parte do tempo encurtando casos e testa bem menos.

Falhou: o caso fica em `testdata/fuzz/<alvo>/`. Repita com o comando que o Go mostra, corrija e
faça commit do arquivo, que vira teste permanente.

## Desempenho

```sh
cd labs/go/tui-teste
go test ./bubble -run xxx -bench . -benchmem -count 4
```

Compare na mesma máquina, antes e depois. Piora acima de 10% precisa de motivo. Em 2026-12-22:
`Streaming/cached` 1,9 ms, `Streaming/cold` 3,0 ms, `LongChat` 16 ms. A tela redesenha a cada 40 ms.

## Conferir a tela à mão

```sh
cd labs/go/tui-teste
go build -o bin/ ./bubble && node bancada.mjs bubble
```

| Digite | Confira |
|---|---|
| `comando` | janela justa ao conteúdo, `y Allow` |
| `juntos:[["bash",{"command":"echo um"}],["bash",{"command":"echo dois"}],["bash",{"command":"echo três"}]]` | `Allow 3 actions`; `↓`, `Espaço` e `Enter` negam só a segunda |
| `/model` e `/thinking` | os níveis mudam com o modelo; `outro` não tem nenhum |
| `pergunte` | três perguntas: opção, texto livre e pulo |
| `/test validação completa` | comandos do Tester e o plano acima do campo |
| `markdown` | painel de código, tabela e lista |

## Com modelo de verdade

Gasta da sua conta. Um agente só roda com autorização da pessoa.

- `node bancada.mjs bubble real [pasta]`, em `labs/go/tui-teste`
- `npm run e2e:portao`, na raiz

## Regras

- Modelo falso e perfil temporário. Nunca `~/.ciel`, `~/.pi` ou `~/.my-agent`.
- A porta 3001 pode estar em uso pela pessoa: use a porta 0, que escolhe uma livre.
- Encerre só o que você iniciou.
- Veja o teste falhar antes de corrigir. Teste que passa com o código quebrado não é teste.
- Espere por um evento, não por um tempo fixo.

## O que não está coberto

- Cores: as telas de referência guardam só o texto.
- Terminais diferentes. O tamanho de alguns emojis varia de um para outro.
- Leitura das opções de linha de comando e da configuração salva (`chat.Open`, `main`).
- O servidor Go tem pouca cobertura nos testes em Go (cerca de 23%); quem o prova são as três
  provas em Node, que não entram nessa conta.
- A web no servidor Go e a interface React.

O registro das suítes, com o que já falhou de verdade, está em [`testes/`](testes/README.md), por linguagem.
