package chat

import "testing"

func TestMenu(t *testing.T) {
	c := &Client{models: []Model{{Value: "openai/gpt", Provider: "openai"}, {Value: "anthropic/opus", Provider: "anthropic"}, {Value: "anthropic/sonnet", Provider: "anthropic"}}}
	s := &State{}
	on := func(text string) string {
		for _, it := range c.Menu(s, text, 8) {
			if it.On {
				return it.Value
			}
		}
		return ""
	}
	for text, want := range map[string]string{"/": "/new", "/mo": "/model", "/tst": "/test", "oi": "", "/home/g": "", "/test a": ""} {
		if got := on(text); got != want {
			t.Errorf("%q: %q, esperado %q", text, got, want)
		}
	}
	c.Move(s, "/", -1)
	if on("/") != "/exit" || on("/m") != "/model" {
		t.Error("o cursor deve dar a volta e recomeçar quando o texto muda")
	}
	if clear, quit := c.Enter(s, "/mod"); !clear || quit || !s.Picking {
		t.Error("/model deve abrir a lista")
	}
	c.Move(s, "anth", 1)
	if c.Enter(s, "anth"); c.Model != "anthropic/sonnet" || s.Picking {
		t.Errorf("modelo %q", c.Model)
	}
	s.Picking, c.models = true, []Model{{Value: "a/1", Provider: "a"}, {Value: "b/1", Provider: "b"}, {Value: "a/2", Provider: "a"}}
	c.Model = "a/2"
	if rows := c.Menu(s, "", 8); rows[0].Header != "a" || rows[1].Header != "" || !rows[1].Current || rows[2].Header != "b" {
		t.Errorf("grupos juntos, com título na primeira linha: %+v", rows)
	}
	c.Choose(s, "b/1")
	if c.Model != "b/1" || s.Picking {
		t.Error("o clique deve escolher e fechar")
	}
	s.Messages = []Message{{ID: "1", Tool: &Tool{}}, {ID: "2", Tool: &Tool{}}}
	s.Toggle("2")
	if s.Messages[0].Tool.Open || !s.Messages[1].Tool.Open {
		t.Error("o clique abre só uma ferramenta")
	}
	s.ToggleTools()
	if !s.Messages[0].Tool.Open || !s.Messages[1].Tool.Open {
		t.Error("Ctrl+O abre todas")
	}
	s.Busy = true
	if clear, _ := c.Enter(s, "/compact"); clear {
		t.Error("/compact deve esperar a resposta terminar")
	}
	if _, quit := c.Enter(s, "/exit"); !quit {
		t.Error("/exit deve fechar")
	}
}
