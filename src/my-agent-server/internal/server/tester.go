package server

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// O Tester só roda quando a pessoa pede (/test); o modelo não tem como chamá-lo.
// Usa um motor à parte, sem ferramenta de escrita, e os comandos não perguntam:
// rodar /test já é a autorização. O que a política marca ainda pergunta ou é barrado.
const testerPrompt = `Você é o Tester: valida o projeto e REPORTA, sem consertar.
1. Descubra COMO o projeto valida: scripts do package.json, Makefile, go.mod, configuração de testes.
2. Rode, na ordem, o que existir: checagem de tipos e a suíte de testes. Lint só se for rápido e tiver script dedicado.
3. NÃO edite código, NÃO instale dependências, NÃO altere configurações: apenas execute e observe.
4. Com mais de um passo, acompanhe-os com tasklist. Se não der para saber o que validar, use ask_question.
5. Reporte de forma objetiva: cada comando que rodou e o código de saída; depois as FALHAS com arquivo:linha e a causa provável, sem corrigir. Se tudo passou, diga.
Responda em português do Brasil, conciso e factual.`

const testerTask = "Rode a validação completa do projeto (checagem de tipos + testes) e reporte o resultado."

func (r *room) test(ctx context.Context, a ask) error {
	h := r.h
	setup, done := context.WithTimeout(ctx, 30*time.Second)
	defer done()
	c := &chat{id: r.id + "/tester", cwd: a.cwd, sid: uuid(), tester: true, observers: map[chan event]bool{}}
	c.op.Lock()
	defer func() {
		c.stop()
		c.op.Unlock()
	}()
	state, err := h.connect(setup, c)
	if err != nil {
		return fmt.Errorf("o motor do Tester não abriu: %w", err)
	}
	r.mu.Lock()
	if a.model == "" {
		a.model = r.model
	}
	r.mu.Unlock()
	if h.model != "" {
		a.model = h.model
	}
	model, err := choose(setup, c.client, state, a.model)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.asker = c
	r.mu.Unlock()
	task := strings.TrimSpace(a.content)
	if task == "" {
		task = testerTask
	}
	// O cartão aparece já, antes do primeiro texto.
	r.write("tester", "")
	h.run(ctx, c, r.translate, true, "/test "+a.content, task, model)
	return nil
}
