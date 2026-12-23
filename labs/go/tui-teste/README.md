# Protótipo da TUI em Go

Tela de conversa com Bubble Tea, sobre o [my-agent-server](../../../server/README.md). O comando
`my-agent` a abre enquanto a TUI definitiva não é escolhida ([porte](../../../docs/porte-go.md#5-tui-definitiva)); a
`tui/` continua em `npm run tui`.

Precisa do servidor compilado e do que ele pede (o pi e o `ciel-policy`).

    go build -o bin/ ./bubble
    node bancada.mjs bubble          # modelo falso; tente markdown, comando, pergunte e /
    node bancada.mjs bubble real [pasta]   # modelo de verdade, com o seu login; só lê e pergunta

Sem `-url`, ela procura o servidor na porta 3001 e, se não houver, liga um. Se a porta for de outro programa, usa uma
livre. O servidor fica enquanto houver uma tela aberta. Opções: `-dir`, `-model`, `-port`, `-server` e `-url`.

Com `MY_AGENT_TOOLS=read,write,bash,ask_question` na frente, o modo `real` também escreve e roda comandos: dentro da
pasta ele escreve sem perguntar, então use uma pasta de teste. As conversas são descartadas ao sair, mas
a sessão do pi fica em `~/.my-agent/sessions`.

- `chat/`: conversa com o servidor, estado e comandos `/`. Não conhece a tela.
- `launch/`: liga o servidor ou acha o que já está aberto. Só `bubble/` o usa.
- `bubble/`: a tela. Bubble Tea v2, com Bubbles, Lip Gloss, Glamour e Chroma. Toda janela sai de `janela.go`, e as
  cores, de `tema.go` ([ADR 0003](../../../docs/adr/0003-componentes-da-tui.md)).

Testes, telas de referência e o roteiro da bancada: [TESTING.md](../../../TESTING.md).

## O que tem

A interface é em inglês; o que o modelo e a pessoa escrevem fica como está.

- **Aprovação:** `y` permite, `n` nega, `Esc` interrompe. Em uma leva, `↑↓` andam, `Espaço` ou clique marca e
  desmarca, `Enter` confirma a seleção, `u` pergunta uma por uma e `Tab` alterna lista e detalhes. Em 140 colunas ou
  mais a lista fica ao lado. Abaixo de 32×11 é preciso ampliar para decidir.
- **Permissões da conversa:** `a` mostra quais ferramentas serão liberadas, inclusive com outros argumentos; `Enter`
  confirma. `/revoke` cancela. A política continua valendo, e pedido aprovado em lote que muda exige nova revisão.
- **Perguntas do modelo:** uma por vez, com opções ou texto livre; `Esc` pula. As respostas saem juntas no fim.
- **Modelos e Thinking:** `/model` e `/thinking` mostram o que a API informa. Modelo sem níveis não mostra Thinking.
- **Plano de tarefas:** fixo acima do campo; o clique mostra tudo.
- **Ferramentas:** cada uma com uma prévia, as 5 últimas linhas de um comando ou as 10 primeiras de um arquivo
  escrito. O clique abre a saída inteira; `Ctrl+O` abre todas. Clicar em `− 2 commands · 1 read` recolhe o grupo.
- **Código em painel próprio:** `↳` indica continuação visual; `Ctrl+L` liga e desliga os números.
- **Parar:** `Esc` duas vezes, `Ctrl+C`, ou escrever `stop`.
- **Reconexão:** se o servidor cair, avisa e volta sozinha; mensagem que não chegou volta para o campo.

O que falta está no [TODO](../../../TODO.md#tui-em-go).

## Por que Bubble Tea

Registro do teste de 2026-12-22 contra a go-tui, descartada depois da escolha. Mesmo servidor,
modelo falso, mesmas correções e limite de 60 quadros nas duas. As duas passaram em: aprovar,
negar, parar, `/new`, `/digest`, seletor, clique, queda de conexão e quebra do programa.

| | Bubble Tea | go-tui 0.24 |
|---|---|---|
| Colar com o cartão de aprovação aberto | vai para o campo | texto com "y" **aprova a ação** |
| Colar 1.000 linhas | 0,1 s | uns 4 s; Enter antes do fim vira quebra de linha |
| Tecla, conversa longa | 15 ms | 36 ms |
| 60 giros de roda | 31 ms | 31 ms |
| Memória, resposta longa | 37 MB | 18 MB |
| Processador, resposta longa | 5,7 s | 8,6 s |
| Tabela com texto comprido | quebra a linha | **corta o texto** |
| Emoji com tom de pele no campo | certo | esconde o fim da linha |

Repetido com modelo de verdade (`gpt-6.2-sol`, só leitura): a colagem com "y" na go-tui aprovou a leitura
fora do projeto e o conteúdo foi para o provedor. Parar no meio leva 0,12 s nas duas.
