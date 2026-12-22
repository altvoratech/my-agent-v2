# Protótipo da TUI em Go

Tela de conversa com Bubble Tea, sobre o [my-agent-server](../my-agent-server/README.md). É a base da TUI
definitiva, a última fase do [porte](../../docs/porte-go.md). Ainda não substitui a `tui/`.

Precisa do servidor compilado e do que ele pede (o pi e o `ciel-policy`).

    go build -o bin/ ./bubble
    node bancada.mjs bubble          # modelo falso; tente markdown, longo, leia, comando, escreva fora e /
    node bancada.mjs bubble real [pasta]   # modelo de verdade, com o seu login; só lê arquivos

Com `MY_AGENT_TOOLS=read,write,bash` na frente, o modo `real` também escreve e roda comandos: dentro da
pasta ele escreve sem perguntar, então use uma pasta de teste. As conversas são descartadas ao sair, mas
a sessão do pi fica em `~/.my-agent/sessions`.

- `chat/`: conversa com o servidor, estado e comandos `/`. Não conhece a tela.
- `bubble/`: a tela. Bubble Tea v2, com Bubbles, Lip Gloss, Glamour e Chroma.

Testes: `go test -race ./...`.

## O que tem

- **Aprovação em lote:** `↑↓` escolhem a ação, `Espaço` ou clique na caixa marca/desmarca. `Enter` confirma
  a seleção após uma mudança: as desmarcadas são negadas. Sem editar, `y` permite todas e `u` separa a leva.
  `n` nega todas, Esc interrompe. `Tab` alterna lista e detalhes; `PgUp`/`PgDn` e roda rolam a prévia.
  Em 140 colunas ou mais a lista fica ao lado da prévia. Abaixo de 32×11 é preciso ampliar para decidir.
- **Permissões da conversa:** `a` mostra quais ferramentas serão liberadas, inclusive com outros argumentos;
  `Enter` confirma e Backspace volta. `/revogar` cancela essas permissões. A política continua valendo.
  Um pedido aprovado em lote com argumentos alterados exige nova revisão.
- **Resumo do que ele fez:** `+ 2 comandos · 1 leitura`; o clique abre, Ctrl+O abre tudo.
- **Código em painel próprio**, também na aprovação e nos comandos do `/test`. `↳` indica continuação visual;
  `Ctrl+L` alterna a numeração de blocos com várias linhas. `Ctrl+O` expande também os comandos do Tester.
- **Plano de tarefas:** as atualizações de `TodoWrite` substituem o painel anterior, com progresso e estado por tarefa.
- **Raciocínio:** `/effort` escolhe o nível; o texto aparece enquanto chega e depois fica recolhido.
- **Parar:** Esc duas vezes, Ctrl+C, ou escrever `stop`.

- **Reconexão:** se o servidor cair, avisa e volta sozinha; mensagem que não chegou volta para o campo.

## Falta

- [ ] perguntas do modelo (`ask_question`): por isso o modo `real` deixa essa ferramenta de fora
- [ ] `@` para arquivos, imagem colada e o resumo de colagens grandes
- [ ] lista de conversas e retomada
- [ ] temas, e salvar o modelo e o raciocínio escolhidos
- [ ] enhancer
- [ ] tokens e contexto usado
- [ ] Tab colado vira 4 espaços

## Conferir com modelo falso

Na bancada, envie `juntos:[["bash",{"command":"echo um"}],["bash",{"command":"echo dois"}],["bash",{"command":"echo três"}]]`.
Pressione `↓`, `Espaço` e `Enter`. Confira `3 comandos · 1 negada` e expanda com `Ctrl+O`.
`/test validação completa` mostra duas chamadas e um plano atualizado; `markdown` exercita o painel de Go.
Para medir o reaproveitamento dos painéis durante o streaming: `go test ./bubble -bench Streaming -benchmem`.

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
