# TODO

O que falta fazer. Marque `[x]` ao terminar e apague o item no commit seguinte; o que foi feito fica no
[CHANGELOG](CHANGELOG.md). As fases do porte, com ordem e critério de pronto, são do
[plano do porte](docs/porte-go.md).

## Agora

- [ ] **`ciel_map`** (fase 1). Pronto quando: `overview` responde com modelo falso, em um clone limpo. Falta escolher de onde vem o mapa.
- [ ] **Enhancer em Go** (fase 2). Pronto quando: `POST /api/enhance` devolve os campos do Express e usa os 5 últimos pares.

- [ ] **CI no GitHub** ([desenho](docs/padronizacao.md#ci)), entre o `ciel_map` e o Enhancer. Pronto quando: os três jobs passam em um PR.

## Depois

### Servidor Go

- [ ] Passar a trava de leitura de `entrada.mjs` para a política em Go (3a). Pronto quando: ela tem teste em Go.
- [ ] Web no servidor Go, com a origem do Vite aceita (3b). Pronto quando: conversa, aprovação e enhancer funcionam no navegador.
- [ ] `/api/providers` e imagens (3c). Pronto quando: as rotas estão na `prova-api.mjs`.
- [ ] `Default` desfaz um nível de Thinking já enviado na mesma conversa (3d). Hoje o motor mantém o anterior.
- [ ] Uma lista só de conversas, em vez de `/chats` e `/api/chats` (3d).
- [ ] O plano de tarefas volta ao painel depois de reiniciar o servidor (3d).
- [ ] Trazer as conversas de `data/chat.db` para o banco novo (3d).
- [ ] MCP e delegação, começando por uma ADR (3e).
- [ ] Avisar as outras telas quando uma pergunta é respondida. Hoje elas só fecham a janela quando o modelo volta a falar.
- [ ] A web nova (`web/`) não responde perguntas do modelo.

### TUI em Go

- [ ] Lista de conversas e retomada.
- [ ] `@` para arquivos.
- [ ] Imagem colada e resumo de colagem grande.
- [ ] Salvar o modelo e o Thinking escolhidos; temas.
- [ ] Enhancer (depende da fase 2).
- [ ] Tokens, contexto usado e gasto da conversa no rodapé.
- [ ] Comandos encadeados (`a; b && c`) separados em partes, com o tempo de cada uma.
- [ ] Ao reabrir a conversa, `write` e `edit` longos ainda vêm cortados em 2 KB.
- [ ] Motivo curto em cada ferramenta, escrito pelo modelo.
- [ ] Tab colado vira 4 espaços; deveria continuar Tab.

### TUI atual

- [ ] Tema Nord: o cinza dos textos de apoio some no fundo dos diálogos (`tui/theme.ts`). Conferir os outros temas.
- [ ] Aprovar a leva inteira, como a TUI em Go.
- [ ] Agrupar leituras seguidas, abrir a mensagem no editor e avisar o terminal quando o agente espera resposta.
- [ ] Ligar o servidor Go, e não o Express, quando a porta 3001 está livre (fase 4).
- [ ] Com o Express, pode mostrar "pronto" depois de reconectar: ele não informa se há turno em andamento.

## Decisões da pessoa

- [ ] Web definitiva: a do Ciel (`web/`) está em teste no lugar da antiga (`anthropic-sdk/web/`).
- [ ] Lugar das três TUIs (`tui/`, `labs/go/tui-teste/`, `tui-teste/`) e da `bancada.mjs`, depois de escolher qual fica ([ADR 0005](docs/adr/0005-pastas-por-papel-e-linguagem.md)).
- [ ] O que portar ou aposentar: guardião e RAG, subagentes, portão de delegação ([lista](docs/porte-go.md#decisão-em-aberto)).
      Portão, prompt, herança e guardião, abaixo, só valem se a peça continuar.
- [ ] Portão: [cinco escolhas](docs/portao-delegacao.md#decisões-em-aberto). A mais importante é o juiz não segurar o turno.
- [ ] Prompt do Ciel: complementar o preset do Claude Code ou ter identidade própria ([contexto](docs/caminho-express.md#prompts)).
- [ ] Herança de `~/.claude`: 61 ferramentas em vez de 23 ([contexto](docs/caminho-express.md#superfície-do-agente)).
- [ ] Radix no web chat: só os tokens ou também os componentes ([contexto](docs/caminho-express.md#radix-themes)).
- [ ] Guardião: medir se o agente o chama, em vez de esperar o uso ([contexto](docs/caminho-express.md#guardião)).

## Dívida

- [ ] `JUDGE_SYSTEM` cita `Explore`; o subagente se chama `explorer`.
- [ ] Causa do travamento de 1 em 3 do juiz ([contexto](docs/caminho-express.md#dívida-conhecida)).
- [ ] Catálogo de modelos repetido em três arquivos das telas atuais.
- [ ] `log.warn` quando a auditoria falha por chave estrangeira.
- [ ] Tipar os 12 `any` do WebSocket (`anthropic-sdk/web/server/session.ts`, `anthropic-sdk/web/client/lib/api.ts`, `useAgentSocket.ts`).
- [ ] Trocar os nomes e limpar, depois do Express ([lista](docs/padronizacao.md#nomes-pelo-propósito)).
- [ ] Tirar os `overrides` de `seroval` e `parse5` quando o OpenTUI atualizar ou sair.
- [ ] Abrir issues no repositório público; o `CONTRIBUTING.md` já aponta para elas.
- [ ] Testes em Go do servidor: hoje quem o prova são as provas em Node ([TESTING.md](TESTING.md#o-que-não-está-coberto)).
