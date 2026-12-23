# Contribuindo com o my-agent-v2

Obrigado pelo interesse. Este documento é curto de propósito: cobre o que você
precisa para rodar, as poucas invariantes que um PR não pode quebrar, e onde a
ajuda vale mais.

---

## Você provavelmente não precisa de credencial nenhuma

Este é o ponto que costuma surpreender. A suíte de testes roda **offline**:

```bash
npm install
npm test        # 163 casos, ~1 s, zero chamada de rede
```

Sem Neon, sem Jina, sem chave da Anthropic. Se a tua contribuição é no guard de
segurança, no chunker do RAG, no portão de delegação, na lógica da UI ou em
qualquer função pura, esse é o ciclo inteiro de desenvolvimento.

O [TESTING.md](TESTING.md) mostra como rodar cada parte, inclusive o código em Go. O
diretório [`testes/`](testes/) documenta o que a suíte prova, o que já falhou
de verdade e o que ainda não tem cobertura — vale ler antes de escrever teste
novo.

Credencial só é necessária para **executar o agente de verdade**:

| O que você quer fazer | O que precisa |
|---|---|
| Rodar a suíte, mexer em lógica pura, UI, tipos | nada |
| Rodar o agente (web ou TUI) | `ANTHROPIC_API_KEY` |
| Mexer no RAG / guardião (indexar e buscar) | `DATABASE_URL` (Neon + `pgvector`) e `JINA_API_KEY` |

O setup completo das credenciais e do banco está no [README](README.md#-setup).

---

## Rodando cada superfície

```bash
npm run web         # web chat antigo: server (3001) + Vite (5173) → http://localhost:5173
npm run tui         # TUI no terminal — requer Bun; sobe o backend sozinho
npm run ask "..."   # CLI: uma pergunta às docs (guardião + RAG)
npm run typecheck   # tsc do servidor, da web e do TUI
npm run check       # tudo o que o push confere
```

Node ≥ 20. O TUI — e **só** o TUI — exige [Bun](https://bun.sh), porque depende
do preload do OpenTUI/SolidJS declarado em `bunfig.toml`.

---

## Hooks

Uma vez por clone:

```bash
git config core.hooksPath .githooks
npm ci --prefix pi-sdk   # o typecheck lê os tipos do pi
npm ci --prefix web --ignore-scripts
```

| Quando | Confere | Leva |
|---|---|---|
| commit | segredos, links, raiz, `gofmt`, e vet, testes e tipos do que mudou | segundos |
| mensagem do commit | código mudou junto com o documento dele | instantâneo |
| push | tudo, com `-race`, staticcheck, govulncheck e `npm audit` | 10 a 25 s; precisa de internet |

O hook não altera arquivo: ele diz o que corrigir. As ferramentas em Go são baixadas na primeira vez para `.tools/`.
Sem Go instalado, o commit só avisa.

Links, raiz e documento são do [docguard](scripts/docguard/README.md), com as regras em `.docguard.json`. Pasta nova na
raiz entra lá. Se a mudança não afeta quem lê, a mensagem do commit leva `Docs-Impact: none - motivo`.
Para conferir antes: `npm run docguard`.

`--no-verify` é aceitável quando o serviço de vulnerabilidades está fora do ar. Um agente só o usa se a pessoa pedir.

Vulnerabilidade alta ou crítica se conserta, com atualização ou com `overrides`. Sem conserto, entra em
`scripts/npm-audit.mjs` com motivo e prazo de até três meses.

---

## Nomes

Para arquivo **novo**. Os atuais mudam depois do Express ([lista](docs/padronizacao.md#nomes-pelo-propósito)).

| Tipo | Regra | Exemplo |
|---|---|---|
| Go | inglês, minúsculas, uma palavra; se precisar de duas, `_` | `window.go`, `tool_calls.go` |
| Pacote Go | uma palavra, sem `_`; diz o que oferece | `internal/codemap` |
| Teste Go | ao lado do arquivo que prova | `window_test.go` |
| Final `_linux`, `_windows` etc. em Go | só para código daquele sistema: o Go ignora o arquivo nos outros | `signals_windows.go` |
| Módulo TS e script | inglês, kebab-case | `fake-model.mjs` |
| Componente React/Solid; hook | PascalCase; `useX` | `ToolPanel.tsx`; `useChats.ts` |
| Documento, commit e comentário | português | `docs/porte-go.md` |

O nome diz o que o arquivo faz, não a tecnologia nem a fase em que nasceu.

Pasta nova diz o papel e depois a linguagem: `labs/go`, `labs/ts`. Com uma linguagem só,
não precisa da subpasta. Experiência vai para `labs/go` ou `labs/ts`
([ADR 0005](docs/adr/0005-pastas-por-papel-e-linguagem.md)).

---

## Invariantes

Estas não são preferências de estilo. São decisões estruturais que sustentam o
projeto; um PR que as quebre vai ser pedido de volta.

**1. Nenhum teste da suíte padrão chama modelo.**
Determinismo e velocidade acima de fidelidade — uma suíte de 20 segundos deixa
de ser rodada, e uma que não é rodada não protege nada. O que exige modelo real
vive num script opt-in (`npm run e2e:portao`), fora do `npm test`.

**2. Lógica decisória mora em função pura.**
Quando algo é difícil de testar, o sinal é que a fronteira está no lugar errado.
Extraia a decisão para uma função sem efeito colateral e teste-a direto, sem
mock.

**3. Dependência cara entra por injeção, não por import.**
Banco, modelo e I/O chegam como parâmetro. É o que permite testar a orquestração
inteira sem infraestrutura.

**4. `anthropic-sdk/core/` não importa de `anthropic-sdk/web/`.**
O núcleo (guard, hooks, logger) é usado pelo servidor web, pelo TUI e pela CLI.
A dependência aponta numa direção só.

**5. Imports relativos levam a extensão `.ts`.**
O `tsconfig` usa `module: NodeNext`; sem a extensão o import quebra em runtime.

```ts
import { log } from './logger.ts';   // ✅
import { log } from './logger';      // ❌ quebra sob NodeNext
```

**6. Teste que passaria com a implementação errada não é teste.**
Antes de abrir o PR, quebre de propósito o código que você acabou de escrever e
confirme que o teste falha. Se ele continuar verde, ele não está testando o que
você acha que está — isso já aconteceu duas vezes neste repositório.

---

## Segurança

O agente lê, escreve e executa comandos na máquina de quem o roda. Duas camadas
seguram isso: o **guard hook** (`anthropic-sdk/core/guard.ts`), que veta o destrutivo
automaticamente, e o **`canUseTool`**, que pede confirmação humana antes de cada
escrita ou comando.

Alterações em `anthropic-sdk/core/guard.ts` são revisadas com rigor extra, e nenhuma
liberação entra sem teste que a cubra. Se um PR precisa afrouxar o guard para
funcionar, o desenho provavelmente está errado — abra uma issue antes de
escrever o código.

Nunca commite credencial. `.env`, `data/` e a configuração local já estão no
`.gitignore`.

---

## Ler uma sessão antiga do agente

O compact não apaga nada do `.jsonl`. O `ciel-export` lê o arquivo; não escreva script para isso:

```sh
ciel-export --format claude --dir data/sessoes < sessao.jsonl   # gera o HTML; o Markdown sai pela tela dele
ciel-export doc toc sessao.md
ciel-export doc search sessao.md "termo"
ciel-export doc read sessao.md 12 13
```

---

## Abrindo um PR

1. **Abra uma issue antes**, se a mudança for maior que uma correção pontual.
   Evita trabalho jogado fora — algumas direções já foram avaliadas e recusadas,
   e o porquê está em [`docs/adr/`](docs/adr/).
2. Um PR resolve **uma** coisa. Refatoração e correção no mesmo diff dobram o
   custo da revisão.
3. `npm run check` verde. Mexeu no servidor Go: também as três provas do
   [TESTING.md](TESTING.md).
4. Commits no padrão do repositório — [Conventional
   Commits](https://www.conventionalcommits.org/) em português:

   ```
   feat(tui): seletor de tema com preview ao vivo
   fix(guard): path traversal escapava com ../ duplo
   docs(readme): documentar a suíte de testes
   test: cobrir o caminho de fail-open do juiz
   ```
5. Na descrição, diga **como verificar** o que você fez. "Roda X, espera Y" vale
   mais que um parágrafo de explicação.

---

## Onde ajudar

O [TODO](TODO.md) tem as tarefas em aberto, e o [Roadmap do README](README.md#-roadmap--funcionalidades-futuras),
as direções. Duas observações honestas sobre elas:

- **Motor multi-provider** já tem direção: o pi como processo separado, atrás de um
  servidor em Go ([ADR 0002](docs/adr/0002-pi-como-motor.md), [plano](docs/porte-go.md)). Ainda depende de um
  binário que não está neste repositório; abra uma issue antes de começar.
- **Cobertura de teste** é a lacuna mais fácil de atacar e a de retorno mais
  imediato: o RAG (`anthropic-sdk/agents/guardian.ts`, `consultor.ts`) e o transporte
  WebSocket (`anthropic-sdk/web/server/session.ts`, `ai-client.ts`) não têm teste nenhum.

Dúvida sobre escopo ou direção? Abra uma issue. Perguntar custa menos que
escrever código que não vai entrar.
