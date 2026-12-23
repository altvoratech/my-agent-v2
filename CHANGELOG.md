# Changelog

O que mudou em cada versão, uma linha por item. O porquê fica nas [ADRs](docs/adr/README.md) e no git.

## [Unreleased]

### Adicionado

- `tui-teste/`: cópia da TUI do pi (MIT), em teste, com uma tela própria sobre o servidor Go.
- Servidor Go: a política de permissões faz parte dele (`my-agent-server policy`); não precisa mais do Ciel ([ADR 0007](docs/adr/0007-sem-ligacao-com-o-ciel.md)).
- `docguard`: barra segredo, link quebrado, arquivo fora do lugar e código sem documento, com as regras de cada projeto em `.docguard.json` ([ADR 0006](docs/adr/0006-docguard-portatil.md)).
- Servidor em Go com o pi como motor: conversas, projeto, git e `/ws` ([ADR 0002](docs/adr/0002-pi-como-motor.md)).
- Servidor Go: `read`, `write`, `bash`, perguntas, plano de tarefas, `/test` e `/digest`.
- Servidor Go: `read` recusa arquivo de segredo e pergunta antes de ler fora do projeto.
- Servidor Go: `/api/models` informa ID, provedor, contexto e níveis de Thinking de cada modelo.
- Servidor Go: códigos em erros, avisos e recusas, para cada tela escrever no seu idioma.
- Servidor Go: o pedido de aprovação lista as próximas ações da mesma leva.
- Servidor Go: log legível e em JSON, com tokens, custo, duração e quem aprovou.
- TUI em Go (protótipo): conversa, aprovação da leva inteira com seleção parcial e painel de código.
- TUI em Go: responde as perguntas do modelo, com opções ou texto livre.
- TUI em Go: plano de tarefas fixo acima do campo, com o motivo do bloqueio.
- TUI em Go: liga o servidor ao abrir; várias telas, em pastas diferentes, usam o mesmo.
- TUI em Go: abre mesmo sem modelo salvo, de preferência com um que não cobre por token.
- TUI em Go: cada ferramenta mostra uma prévia do resultado; clique ou `Ctrl+O` abre a saída inteira.
- TUI em Go: `read` diz quantas linhas leu e de quantas (`lines 1–80 of 288`).
- Servidor Go: `GET /api/tools/{id}` devolve a saída inteira; no `/ws` continua indo um trecho.
- Servidor Go: `-owned` encerra o servidor quando a última tela sai.
- TUI: ferramentas em uma linha, com resultado no clique ou em Ctrl+O.
- TUI: mensagem com várias linhas, `@` para arquivos, busca aproximada e resumo de colagem grande.
- TUI: responde todas as perguntas do modelo, com texto livre.
- TUI: lista de modelos vinda do servidor, custo com quem paga e reconexão automática.
- TUI: markdown formatado, mais 9 linguagens com cores, painel de tarefas e rodapé de métricas.
- TUI: raciocínio recolhível, papéis em badge e borda colorida por papel.
- Portão de delegação em modo observação, com registro em SQLite ([documento](docs/portao-delegacao.md)).
- `JUDGE_TIMEOUT_MS`, `STOP_HOOK_TIMEOUT_S` e o teste opcional `npm run e2e:portao`.
- Opus 5 e Sonnet 5 no seletor.
- RAG: documentação do SolidJS e `sources/manifest.json` com todas as fontes.
- `TESTING.md`, `TODO.md`, `AGENTS.md`, `CONTRIBUTING.md`, `testes/` e o plano do porte.
- Hooks de commit e de push, e `npm run check` com as mesmas verificações ([ADR 0004](docs/adr/0004-verificacoes-e-nomes.md)).
- Repositório público, com licença e metadados no `package.json`.

### Alterado

- `web/` agora é a web do Ciel, em teste; a antiga foi para `anthropic-sdk/web`.
- Pastas por papel e linguagem: `server/`, `pi-sdk/`, `web/`, `anthropic-sdk/`, `labs/` e `testes/{go,ts}` ([ADR 0005](docs/adr/0005-pastas-por-papel-e-linguagem.md)).
- `my-agent` abre a TUI em Go na pasta atual, sem argumentos, e o modelo já pode escrever e rodar comandos.
- TUI em Go: toda em inglês, com os níveis de Thinking que cada modelo aceita.
- TUI em Go: seletores, aprovação e perguntas usam a mesma janela ([ADR 0003](docs/adr/0003-componentes-da-tui.md)).
- TUI em Go: `/effort` virou `/thinking`, `/revogar` virou `/revoke` e a opção `-modelo` virou `-model`.
- Guardião: prompts sem lista fixa de bibliotecas.
- ADR 0001 adiada, e depois revista pela ADR 0002.

### Corrigido

- `npm ci` funciona em um clone novo, sem `--legacy-peer-deps`.
- Dependências: nenhuma vulnerabilidade alta ou crítica em produção.
- TUI: tipos conferidos no `npm run typecheck`, com três erros corrigidos.
- TUI em Go: blocos de código com margem, e comandos do Tester cortados na largura certa.
- TUI em Go: janela do tamanho do conteúdo; em tela baixa, menu e rascunho não passam do rodapé.
- TUI em Go: texto do modelo não consegue mais mandar códigos ao terminal.
- Servidor Go: o tempo da ferramenta não conta a espera pela aprovação.
- TUI: mensagem perdida com a conexão caída, e "pronto" antes do fim do turno.
- TUI: painel, menu, cabeçalho e aprovação sobrepostos em janela baixa.
- TUI: mouse ativo e servidor aberto depois de sair; Ctrl+C no meio da resposta não fecha mais.
- Janela de contexto de Opus e Sonnet: 1M, não 200k.
- Portão: prazo do juiz, que abortava sempre, e contagem de ferramentas fora de ordem.
- `npm run e2e:portao` não exige mais chave de API.

### Removido

- `docs/superpowers/`, `docs/multi-provider.md` e `docs/escolha-de-sdk-ia.html`.
- `docs/pendencias.md`, dividido entre o `TODO.md` e os documentos de cada assunto.

## [0.5.0]

### Adicionado

- TUI: modelo, effort e tema salvos em `~/.config/my-agent/config.json`.
- TUI: quatro temas, com prévia ao vivo em Ctrl+T.
- TUI: seletores de modelo (Ctrl+M) e de effort (Ctrl+E), palette (Ctrl+P) e menu `/`.
- TUI: aprovação com diff e prévia do conteúdo; perguntas do modelo na conversa.
- TUI: pasta de trabalho por argumento, e comando global `my-agent-tui`.
- TUI: liga e desliga o servidor sozinha, em Windows e Unix.
- TUI: modelo, estado, tokens e custo da sessão à vista.

## [0.4.0]

### Adicionado

- `AskUserQuestion`: o agente pergunta, com várias perguntas e opções.
- Scripts para indexar e consultar o guardião pela linha de comando.

## [0.3.0]

### Adicionado

- Web chat em React, com servidor Express e WebSocket.
- Raciocínio visível, código colorido, diff do Git por arquivo e imagens coladas.
- Enhancer de prompt, que aprende com os rascunhos aprovados.
- Subagentes na conversa e guardião com RAG sobre a documentação.
- Bloqueio de ações destrutivas e aprovação de escrita e comandos.
- Comandos `/`, Ctrl+K e conversas salvas em SQLite.
- Configuração da chave e dos provedores pela interface.
