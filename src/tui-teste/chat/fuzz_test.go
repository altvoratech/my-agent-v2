package chat

import (
	"strings"
	"testing"
)

// Uma linha por evento: nada do que o servidor mande pode derrubar a tela.
func FuzzApply(f *testing.F) {
	for _, raw := range []string{
		asked, `{"type":"history","messages":[{"id":"1","role":"tool"}],"tools":{"1":{"name":"TodoWrite","input":{"todos":[null,1,{"blocked":true}]}}}}`,
		`{"type":"tool_use","toolName":"Bash","toolInput":{"command":1}}` + "\n" + `{"type":"tool_result","ok":true}`,
		`{"type":"approval_request","id":"p","tool":"Edit","input":{"edits":[null]},"next":[{"input":null}]}`,
		`{"type":"notice","code":"provider_retry","max":3}`, `{"type":"result","duration":-1,"cost":1e300}`, `[]`, `null`,
	} {
		f.Add(raw)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		c, s := &Client{}, &State{}
		for _, line := range strings.Split(raw, "\n") {
			c.Apply(s, []byte(line))
		}
		for _, m := range s.Messages {
			if strings.ContainsAny(m.Text, "\x1b\r\x07") {
				t.Fatalf("código de terminal em %q", m.Text)
			}
			if m.Tool != nil {
				_, _, _ = m.Tool.Line(), m.Tool.Info(), m.Tool.Detail()
			}
		}
		if a := s.Approval; a != nil {
			for _, x := range a.Actions() {
				x.Show()
			}
		}
		_, _ = Summary(s.Messages), s.Doing()
	})
}
