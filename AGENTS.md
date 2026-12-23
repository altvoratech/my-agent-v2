# my-agent-v2

## Vocabulário

- **Motor**: o pi. Conversa com o modelo e roda as ferramentas.
- **Runtime**: o `my-agent-server`. Servidor, política, telas e histórico. É quem decide.

## Arquitetura

```
tela ↔ my-agent-server (Go) ↔ core/entrada.mjs ↔ pi (npm)
                                    ↕                └ core/ponte.ts
                          my-agent-server policy
```

- Pastas: o papel, depois a linguagem ([ADR 0005](docs/adr/0005-pastas-por-papel-e-linguagem.md)). Experiência em `labs/`.
- `server/`: servidor novo. `pi-sdk/`: pi instalado, versão exata; `core/` o liga ao servidor; `real.mjs` é o `my-agent`.
- `labs/go/tui-teste/`: TUI em Go, que o `my-agent` abre hoje. `bubble/` desenha e importa `chat/`, nunca o contrário.
- `web/`: a tela web do Ciel, copiada, sobre o `server/`. `anthropic-sdk/`: o código antigo, com o Express e a web dele em
  `web/`. Em uso até o fim do porte, como a `tui/` (só `/api` e `/ws`).
- Antes de mexer em arquivo compartilhado, ver quem depende dele com o `project-map`.

## Onde está cada coisa

- O que fazer agora: [TODO.md](TODO.md). A próxima fase do porte é o `ciel_map`.
- Estado e ordem do porte: [docs/porte-go.md](docs/porte-go.md). Mudou o estado de algo, atualizar lá.
- Decisões: [docs/adr/](docs/adr/README.md). Sessão que decide algo termina com uma ADR de até uma página.
- Como testar: [TESTING.md](TESTING.md). O que mudou: [CHANGELOG.md](CHANGELOG.md), uma linha por item.

## Regras do projeto

- Não editar o motor pi. Não fazer fork. Estender só por extensão, SDK ou RPC. A cópia da TUI dele pode ser modificada.
- A linguagem é a melhor para a tarefa, não a preferida da pessoa. Ela não gosta de TypeScript, e isso não é
  motivo para evitá-lo. Hoje: Go no servidor e na política; TypeScript na ponte com o pi e onde ele for melhor.
- Arquivo novo tem nome em inglês, que diz o que ele faz ([regra](CONTRIBUTING.md#nomes)).
- Não criar projeto novo. Tudo entra neste repositório. Módulo separado aqui dentro pode.
- Não remover o Express antes de o servidor Go cobrir tudo.
- Não trocar servidor e tela ao mesmo tempo. Testar um novo ao lado do que está em uso pode.
- O projeto não depende do Ciel ([ADR 0007](docs/adr/0007-sem-ligacao-com-o-ciel.md)): nada aqui chama ou compila algo
  de lá. Antes de propor ferramenta nova, ver se ele já tem (`~/projetos/ciel/go/cmd`) e copiar o que servir.
- `~/projetos/ciel` só muda com o sim da pessoa. Achou um defeito lá: mostre o defeito e o conserto e pergunte, sem
  contornar calado. Ler e copiar para cá pode.
- Já existe, não refazer (se não servir aqui, crie e diga por quê): `project-map` (mapa para a pessoa),
  enhancer (`anthropic-sdk/agents/enhance.ts`), `/digest` e `ciel-export` (sessões e documentos grandes; não escrever
  script para isso).

## Go

- Não ignorar erro com `_` sem comentário dizendo o motivo.
- Toda chamada de rede tem prazo (`context.WithTimeout`).
- Na TUI, nada de rede ou disco dentro do `Update`. Usar `tea.Cmd`.
- Texto da TUI em Go só em inglês. O servidor manda código; a tela escreve a frase.
- Modelos, níveis de Thinking e IDs vêm da API, nunca de lista fixa na tela.

## Testes

- Usar modelo falso e perfil temporário. Nunca `~/.ciel`, `~/.pi` ou `~/.my-agent`.
- Não rodar modelo real sem autorização.
- A porta 3001 pode estar em uso pela pessoa. Não encerrar; usar outra.
- Encerrar só processos que você iniciou.

## Git

- Repositório público. Conferir o que vai no commit. Nunca ler ou mostrar `.env`, chaves e tokens.
- Commit e push só quando a pessoa pedir. Os hooks conferem os dois; não usar `--no-verify` sem ela pedir.
- Mudou código, mude o documento no mesmo commit ([docguard](scripts/docguard/README.md)). Pasta nova na raiz entra em `.docguard.json`.
- Adicionar arquivo por arquivo. Nunca `git add .` ou `git add -A`. Deixar de fora mudanças que você não fez.
- Conventional Commits em português, um assunto por commit.
- Sessões exportadas ficam em `data/sessoes/`, que é ignorada.

## Como responder

- Português, curto e direto. Resposta primeiro. Uma pergunta por mensagem, no fim.
- "Não" curto pode ser sobre outro assunto. Confirmar em uma linha antes de descartar algo.
- Pergunta não é pedido de mudança: responder antes de editar. "Consegue fazer X?" e "pode fazer X?" são pedido.
