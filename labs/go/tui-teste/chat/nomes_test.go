package chat

import (
	"testing"
	"time"
)

func TestToolLine(t *testing.T) {
	c := &Client{Dir: "/p"}
	for _, x := range []struct {
		name string
		in   map[string]any
		tool Tool
		want string
	}{
		{"Read", map[string]any{"file_path": "/p/a.go", "offset": 1.0, "limit": 80.0}, Tool{OK: true, Ms: 3700}, "+ Read a.go · lines 1–80 · 3.7s"},
		{"Read", map[string]any{"file_path": "/p/a.go", "offset": 5.0}, Tool{Running: true}, "~ Read a.go · from line 5"},
		{"Write", map[string]any{"file_path": "/p/a.go", "content": "a\nb\nc"}, Tool{Denied: "user"}, "✗ Write a.go · 3 lines · denied"},
		{"Bash", map[string]any{"command": "npm test\nls"}, Tool{Denied: "policy"}, "✗ $ npm test · blocked"},
		{"Bash", map[string]any{"command": "ls"}, Tool{Error: "Você negou"}, "✗ $ ls · failed"},
		{"Bash", map[string]any{"command": "ls"}, Tool{Stopped: true}, "■ $ ls · stopped"},
	} {
		got := c.tool(x.name, x.in)
		got.OK, got.Ms, got.Running, got.Denied, got.Stopped, got.Error = x.tool.OK, x.tool.Ms, x.tool.Running, x.tool.Denied, x.tool.Stopped, x.tool.Error
		if line := got.Line(); line != x.want {
			t.Errorf("%q, esperado %q", line, x.want)
		}
	}
}

func TestDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{0: "0.0s", 1500 * time.Millisecond: "1.5s", 65 * time.Second: "1m 5s", 2 * time.Hour: "120m 0s"} {
		if got := Duration(d); got != want {
			t.Errorf("%v: %q, esperado %q", d, got, want)
		}
	}
}

func TestDetail(t *testing.T) {
	for want, x := range map[string]Tool{
		"saída": {Output: "saída", Error: "e"}, "e": {Error: "e"}, "stopped by you": {Output: "x", Stopped: true},
		"still running…": {Running: true}, "(no output)": {}, "a␛[2J": {Output: "a\x1b[2J"},
	} {
		if got := x.Detail(); got != want {
			t.Errorf("%q, esperado %q", got, want)
		}
	}
}

func TestCommands(t *testing.T) {
	f, c, s, wait := open(t)
	last := func() string {
		if n := len(s.Messages); n > 0 {
			return s.Messages[n-1].Text
		}
		return ""
	}
	c.Enter(s, "/test  validação completa ")
	if v := f.next(t, "command"); v["name"] != "test" || v["args"] != "validação completa" {
		t.Errorf("%v", v)
	}
	c.Enter(s, "/compact")
	if v := f.next(t, "command"); v["name"] != "compact" {
		t.Errorf("%v", v)
	}
	if c.Enter(s, "/nada agora"); last() != "Unknown command: /nada" {
		t.Error(last())
	}
	if c.Enter(s, "/home/x é uma pasta"); f.next(t, "chat")["content"] != "/home/x é uma pasta" {
		t.Error("caminho é mensagem, não comando")
	}
	c.Apply(s, []byte(`{"type":"user_message","content":"/home/x é uma pasta"}`))
	if clear, _ := c.Enter(s, "/new"); clear || last() != "Wait for it to finish or press Esc twice before /new" {
		t.Error(last())
	}
	c.Enter(s, "parar")
	f.next(t, "stop")
	c.Apply(s, []byte(`{"type":"result","success":false}`))
	c.Enter(s, "/new")
	wait("abrir outra conversa", func() bool { return !s.waiting && len(s.Messages) == 0 })
	if got := c.Complete(s, "/mod"); got != "/model " {
		t.Error(got)
	}
	if n := NameWidth(c.Menu(s, "/", 20)); n != len("/thinking") {
		t.Error(n)
	}
	if _, quit := c.Enter(s, "/exit"); !quit {
		t.Error("/exit não sai")
	}
}
