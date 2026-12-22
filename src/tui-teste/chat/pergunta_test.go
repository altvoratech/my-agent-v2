package chat

import (
	"reflect"
	"testing"
	"time"
)

const asked = `{"type":"question_request","id":"q1","questions":[
	{"question":"Qual cor?","header":"Cor","options":[{"label":"Azul","description":"a do céu"},{"label":"Verde"}]},
	{"question":"Qual o nome?"}]}`

func TestQuestionArrives(t *testing.T) {
	c, s := &Client{}, &State{Busy: true}
	c.Apply(s, []byte(asked))
	want := []Question{{"Qual cor?", "Cor", []Option{{"Azul", "a do céu"}, {"Verde", ""}}}, {"Qual o nome?", "", nil}}
	if s.Asking == nil || s.Asking.ID != "q1" || !reflect.DeepEqual(s.Asking.List, want) || s.Asking.Shown.IsZero() {
		t.Fatalf("%+v", s.Asking)
	}
	if got := s.Doing(); got != "waiting for you" {
		t.Error(got)
	}
	c.Apply(s, []byte(`{"type":"question_request","id":"q2","questions":[]}`))
	if s.Asking.ID != "q1" {
		t.Error("pedido sem perguntas não abre janela")
	}
}

// O servidor não avisa que outra tela respondeu; o sinal é o modelo seguir em frente.
func TestQuestionElsewhere(t *testing.T) {
	for _, raw := range []string{
		`{"type":"assistant_start","id":"a"}`, `{"type":"thinking_start","id":"a"}`,
		`{"type":"tool_use","toolId":"t","toolName":"Read","toolInput":{}}`,
		`{"type":"tester_delta","id":"r","text":"x"}`, `{"type":"tester_tool","id":"r","command":"ls"}`,
		`{"type":"approval_request","id":"p","tool":"Bash","input":{}}`,
		`{"type":"result","success":true}`, `{"type":"history","messages":[]}`,
	} {
		c, s := &Client{}, &State{}
		c.Apply(s, []byte(asked))
		if c.Apply(s, []byte(raw)); s.Asking != nil {
			t.Errorf("continua aberta depois de %s", raw)
		}
	}
	c, s := &Client{}, &State{}
	c.Apply(s, []byte(asked))
	if c.Apply(s, []byte(`{"type":"notice","text":"x"}`)); s.Asking == nil {
		t.Error("um aviso não responde a pergunta")
	}
}

func TestQuestionReply(t *testing.T) {
	f, c, s, wait := open(t)
	c.Apply(s, []byte(asked))
	c.Reply(s, map[string]string{"Qual cor?": "Azul"})
	c.Reply(s, map[string]string{"Qual cor?": "Verde"}) // repetido: vale o primeiro
	if s.Asking == nil || !s.Asking.Sent {
		t.Error("a janela fica até o envio terminar")
	}
	wait("fechar", func() bool { return s.Asking == nil })
	if v := f.next(t, "question_answer"); v["id"] != "q1" || !reflect.DeepEqual(v["answers"], map[string]any{"Qual cor?": "Azul"}) {
		t.Errorf("%v", v)
	}
	select {
	case v := <-f.got:
		t.Errorf("resposta repetida: %v", v)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestQuestionSendFailure(t *testing.T) {
	_, c, s, wait := open(t)
	c.Apply(s, []byte(asked))
	c.ws.Load().CloseNow()
	c.Reply(s, map[string]string{})
	wait("mostrar o erro", func() bool { n := len(s.Messages); return n > 0 && s.Messages[n-1].Role == "system" })
	if s.Asking == nil || s.Asking.Sent {
		t.Error("se o envio falhou, a pergunta continua valendo")
	}
}

func TestQuestionStopping(t *testing.T) {
	c, s := &Client{}, &State{Busy: true, stopping: true}
	c.Apply(s, []byte(asked))
	if c.Reply(s, nil); s.Asking.Sent {
		t.Error("respondeu enquanto parava")
	}
}
