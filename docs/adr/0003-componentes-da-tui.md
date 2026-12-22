# ADR 0003 — uma janela, uma língua e dados da API na TUI em Go

**Status:** Aceita
**Data:** 2026-12-22

## Contexto

O protótipo em Go cresceu por partes. Cada janela tinha o seu desenho, e a de aprovação ocupava o terminal
inteiro para um comando de uma linha. O código aparecia sem margem. A tela misturava português e inglês, com
frases que vinham prontas do servidor. Os níveis de raciocínio eram uma lista fixa, igual para todo modelo, e
as perguntas do modelo não apareciam.

## Decisão

1. **Uma janela só.** Seletores, aprovação e perguntas dizem o que vai dentro; `bubble/janela.go` cuida de
   largura, rolagem, teclas no rodapé e clique. Cores e medidas ficam em `bubble/tema.go`.
2. **Tela em inglês, servidor em códigos.** Erros, avisos e recusas levam um código, e a tela escreve a frase
   (`chat/texto.go`). O texto em português continua indo junto, para a TUI atual e a web não mudarem.
3. **Modelos e níveis vêm da API.** O pi diz quais níveis cada modelo aceita. Nível que o modelo novo não aceita
   volta para `Default`, com aviso.
4. **O plano é estado, não mensagem.** Fica acima do campo, com até seis linhas, e a tarefa em andamento à vista.
5. **Nada responde por acidente.** Aprovação e pergunta ignoram teclas por 400 ms ao abrir. O que vinha sendo
   digitado continua no rascunho.
6. **`bubble/` importa `chat/`, nunca o contrário.**

## Consequências

- Componente novo é conteúdo para a mesma janela; o resto já vem pronto e testado.
- Erro novo no servidor precisa de código e de tradução. Sem tradução, aparece em português.
- Erros gravados no histórico antes desta mudança continuam em português.
- O servidor não avisa que uma pergunta foi respondida em outra tela. A janela fecha quando o modelo volta a
  falar. Ficou assim para não mudar servidor e tela juntos.
- Este trabalho passou à frente do `ciel_map` por escolha da pessoa.

Recusado: traduzir no servidor (mudaria as outras telas) e biblioteca de teste nova (a padrão do Go basta).

## Verificação

Testes travam cada item: `TestWindowFits`, `TestInterfaceIsEnglish`, `TestThinkingPerModel`, `TestTasksView`,
`TestDecisionGuard`, `TestQuestionGuard` e `TestLayers`. As telas de referência mostram qualquer mudança de
desenho. Como rodar: [TESTING.md](../../TESTING.md).

## Próximo passo

`ciel_map`, a fase 1 do [porte](../porte-go.md). O que falta nesta tela está no [TODO](../../TODO.md#tui-em-go).
