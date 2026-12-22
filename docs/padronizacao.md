# Padronização: CI, início único e nomes

O que falta depois da [ADR 0004](adr/0004-verificacoes-e-nomes.md). Cada parte tem hora certa no
[porte](porte-go.md); antes disso, só atrapalha.

| Parte | Quando | Estado |
|---|---|---|
| Hooks, `scripts/check.sh` e regra de nomes | antes do `ciel_map` | ✅ |
| [CI](#ci) | logo depois do `ciel_map` | ⬜ |
| [A TUI liga o servidor](#a-tui-liga-o-servidor) | depois do Enhancer | ⬜ |
| [Nomes pelo propósito](#nomes-pelo-propósito) | fases 4 e 5 | ⬜ |
| [Limpeza](#limpeza) | fases 4 e 5 | ⬜ |

## CI

Cada job só chama o `scripts/check.sh`. Arquivo `.github/workflows/ci.yml`:

```yaml
name: CI
on:
  push: { branches: [main] }
  pull_request: { branches: [main] }
  schedule: [{ cron: '17 8 * * 2' }] # vulnerabilidade nova aparece sem commit
  workflow_dispatch:
permissions: { contents: read }
concurrency:
  group: ci-${{ github.ref }}
  cancel-in-progress: ${{ github.event_name == 'pull_request' }}
jobs:
  go:
    runs-on: ubuntu-latest
    timeout-minutes: 15
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with: { persist-credentials: false }
      - uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0
        with: { go-version-file: src/my-agent-server/go.mod, cache-dependency-path: 'src/*/go.sum' }
      - run: bash scripts/check.sh go
  ts:
    runs-on: ubuntu-latest
    timeout-minutes: 15
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with: { persist-credentials: false }
      - uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0
        with: { go-version-file: src/my-agent-server/go.mod, cache: false } # os testes dos hooks usam Go
      - uses: actions/setup-node@820762786026740c76f36085b0efc47a31fe5020 # v7.0.0
        with: { node-version: 24.22.0, cache: npm, cache-dependency-path: '**/package-lock.json' }
      - run: npm ci --ignore-scripts --no-audit --no-fund
      - run: npm rebuild better-sqlite3 esbuild
      - run: npm ci --ignore-scripts --no-audit --no-fund --prefix src/pi-sdk # o tsc lê os tipos do pi
      - run: bash scripts/check.sh ts
  security:
    runs-on: ubuntu-latest
    timeout-minutes: 15
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with: { persist-credentials: false, fetch-depth: 0 }
      - uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0
        with: { go-version-file: src/my-agent-server/go.mod, cache-dependency-path: 'src/*/go.sum' }
      - uses: actions/setup-node@820762786026740c76f36085b0efc47a31fe5020 # v7.0.0
        with: { node-version: 24.22.0 }
      - run: bash scripts/check.sh security
        env: { CHECK_BASE: '${{ github.event.pull_request.base.sha || github.event.before }}' }
```

- [ ] Simular cada job em um clone limpo, sem `CIEL_DIR` e com `HOME` temporário. É aí que aparece dependência
      escondida da máquina.
- [ ] Conferir o arquivo com o actionlint v1.7.12. Commit `ci: verificações no GitHub Actions`.
- [ ] Pedir autorização antes do push e do PR. A CI só é provada de verdade no primeiro envio.
- [ ] Depois da fase 3a, um quarto job, `e2e`: compila servidor e política e roda as três provas. Antes disso não
      dá, porque o `ciel-policy` não está neste repositório.

## A TUI liga o servidor

```
TUI sem -url → GET /healthz em 127.0.0.1:3001
  ├ 200         → conecta; não encerra no fim
  ├ ninguém     → liga my-agent-server -port 3001 -owned; encerra no fim
  └ outro (Express) → liga em porta livre (-port 0); não mexe no outro
TUI com -url  → só conecta, como hoje
```

Dois commits, primeiro o servidor e depois a tela.

**Servidor.** Opção `-owned`: ele encerra quando a entrada padrão fecha **e** não há tela no `/ws`. Assim não sobra
processo nem se a TUI for morta, e fechar a TUI que o ligou não derruba outra.

- [ ] Testes: `TestOwnedStopsWithParent`, `TestOwnedWaitsForLastScreen`, `TestNotOwnedIgnoresStdin`.

**Tela.** Pacote `src/tui-teste/launch`, que `chat/` não importa:

- `Start(ctx, bin, addr, dir) (*Server, error)`, com `Server{URL, Shared}`. `Stop()` não faz nada se `Shared`.
- `Env(environ) []string`: só as variáveis permitidas em `real.mjs`. Chave de API não chega ao servidor, porque
  geraria cobrança.
- Opção `-server`. O padrão parte do binário da TUI, nunca da pasta do projeto aberto.
- `main()` chama `run() error`: `os.Exit` pularia o `Stop`.
- [ ] Testes: `TestStartsWhenNothingAnswers`, `TestUsesRunningServer`, `TestPortTakenByAnotherServer`, `TestTwoAtOnce`,
      `TestEnvHidesKeys`, `TestServerNeverReady`, `TestExplicitURLNeverStarts`.
- [ ] À mão, com modelo falso: abrir duas, fechar a primeira, conversar na segunda e fechar. Nenhum processo sobra.

## Nomes pelo propósito

Um commit por linha, só com `git mv` e referências, sem mudar comportamento.

| Hoje | Vira | Porque ele… |
|---|---|---|
| `src/tui-teste/` | `src/my-agent-tui/` | deixa de ser teste na fase 5; faz par com `my-agent-server` |
| `bubble/` | `screen/` | desenha a tela; Bubble Tea é detalhe |
| `bancada.mjs` | `playground.mjs` | abre a TUI com modelo falso para conferir à mão; perde o modo `real`, coberto pela tarefa 6 |
| `modelo.mjs` | `fake-model.mjs` | é o modelo falso |
| `prova.mjs`, `prova-api.mjs`, `prova-ws.mjs` | `e2e-engine.mjs`, `e2e-api.mjs`, `e2e-ws.mjs` | provam motor, rotas e `/ws` de ponta a ponta |
| `real.mjs` | `my-agent.mjs` | é o comando `my-agent` da pessoa |
| `motor/entrada.mjs`, `motor/ponte.ts` | `engine/entry.mjs`, `engine/bridge.ts` | entrada do motor e extensão do pi |
| opções `-motor`, `-modelo` do servidor | `-engine`, `-model` | iguais às da TUI |
| servidor: `conversas`, `modelos`, `problemas`, `projeto`, `registro` | `api_chats`, `models`, `problems`, `project`, `journal` | `chats.go` já existe; se a 3d juntar as duas listas, `api_chats` some |
| tela: `aprovacao`, `codigo`, `ferramentas`, `janela`, `pergunta`, `tema`; testes `servidor`, `tela` | `approval`, `code`, `tools`, `window`, `question`, `theme`; `server`, `screen` | — |
| `chat/`: `aprovar`, `nomes`, `pergunta`, `texto`; teste `rede` | `approve`, `tools`, `question`, `text`; `network` | `nomes.go` descreve ferramentas |

- [ ] Por commit: `npm run check`, as três provas e nenhuma diferença nas telas de referência.
- [ ] No fim, os nomes antigos só aparecem em `CHANGELOG.md`, `docs/adr/` e `testes/`.
- [ ] O comando `my-agent` da pessoa é um link para `real.mjs`, fora do repositório. Pedir antes de refazer.

## Limpeza

Mostrar a lista à pessoa e apagar só o que ela confirmar, um commit por item.

- [ ] `src/pi-rpc-go/` e os exemplos `src/pi-sdk/01-*.ts` a `15-*.ts`, que são só referência.
- [ ] `tui/`, `bin/my-agent-tui`, `bunfig.toml` e as dependências do OpenTUI, com os `overrides` de `parse5` e
      `seroval`, que só existem por causa dele.
- [ ] `scripts/e2e-portao.ts`, `docs/portao-delegacao.md` e `docs/caminho-express.md`, conforme a
      [decisão em aberto](porte-go.md#decisão-em-aberto).
- [ ] Dependências sem uso no `package.json`, e o que o `README.md` ainda disser do Express.
- [ ] Vite e Vitest de versão maior, em um commit próprio.
