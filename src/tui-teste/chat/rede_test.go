package chat

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// servidor falso: guarda o que recebeu e derruba a conexão quando o teste pede.
type fake struct {
	got     chan map[string]any
	drop    chan bool
	history atomic.Value // resposta ao subscribe
	slow    atomic.Bool  // /api/chats não responde
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/ws" {
		if f.slow.Load() {
			io.Copy(io.Discard, r.Body) // sem isto o servidor não percebe que o cliente desistiu
			<-r.Context().Done()
			return
		}
		w.Write([]byte(`{"id":"c1"}`))
		return
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() {
		select {
		case <-f.drop:
			ws.CloseNow()
		case <-ctx.Done():
		}
	}()
	for {
		_, raw, err := ws.Read(ctx)
		if err != nil {
			return
		}
		var v map[string]any
		if json.Unmarshal(raw, &v) == nil {
			if v["type"] == "subscribe" {
				_ = ws.Write(ctx, websocket.MessageText, []byte(f.history.Load().(string))) // se caiu, o teste estoura no prazo
			}
			f.got <- v
		}
	}
}

func open(t *testing.T) (*fake, *Client, *State, func(string, func() bool)) {
	f := &fake{got: make(chan map[string]any, 20), drop: make(chan bool)}
	f.history.Store(`{"type":"history","messages":[],"chatId":"c1"}`)
	srv := httptest.NewServer(f)
	c, s := &Client{base: srv.URL}, &State{}
	if err := c.start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close(); srv.CloseClientConnections(); srv.Close() })
	(<-c.Events)(s) // o histórico vazio da conversa nova
	wait := func(what string, ok func() bool) {
		t.Helper()
		limit := time.After(8 * time.Second)
		for !ok() {
			select {
			case ev := <-c.Events:
				ev(s)
			case <-limit:
				t.Fatalf("não aconteceu: %s; estado %+v", what, *s)
			}
		}
	}
	return f, c, s, wait
}

func (f *fake) next(t *testing.T, kind string) map[string]any {
	t.Helper()
	for {
		select {
		case v := <-f.got:
			if v["type"] == kind {
				return v
			}
		case <-time.After(3 * time.Second):
			t.Fatal("o servidor não recebeu " + kind)
		}
	}
}

func TestReconnect(t *testing.T) {
	f, c, s, wait := open(t)
	c.Enter(s, "oi")
	f.next(t, "chat")
	f.history.Store(`{"type":"history","chatId":"c1","busy":true,"messages":[{"id":"t","role":"tool"},{"id":"a","role":"assistant","content":"olá"}],"tools":{"t":{"name":"Read","input":{"path":"a.txt"},"ok":true,"output":"x"}}}`)
	f.drop <- true
	wait("avisar que caiu", func() bool { return s.Offline })
	if clear, _ := c.Enter(s, "outra"); clear {
		t.Error("sem conexão, o texto deve ficar no campo")
	}
	wait("voltar com o histórico", func() bool { return !s.Offline && len(s.Messages) == 2 })
	if !s.Busy || s.Messages[0].Tool == nil || s.Messages[0].Tool.Target != "a.txt" || s.Messages[1].Text != "olá" {
		t.Errorf("histórico: %+v", s.Messages)
	}
	if text, ok := s.TakeDraft("mais"); !ok || text != "oi\nmais" {
		t.Errorf("a mensagem que não chegou deve voltar ao campo: %q", text)
	}
}

func TestSameMessageTwice(t *testing.T) {
	f, c, s, wait := open(t)
	s.Messages = []Message{{Role: "user", Text: "oi"}}
	c.Enter(s, "oi")
	f.next(t, "chat")
	f.history.Store(`{"type":"history","chatId":"c1","messages":[{"id":"1","role":"user","content":"oi"}]}`)
	f.drop <- true
	wait("devolver a segunda", func() bool { return s.Draft == "oi" })
}

func TestApproval(t *testing.T) {
	f, c, s, wait := open(t)
	f.next(t, "subscribe")
	s.Approval = &Approval{ID: "p1"}
	c.Answer(s, true)
	c.Answer(s, false) // y e n em seguida: vale o primeiro
	if s.Approval == nil || !s.Approval.Sent {
		t.Error("o cartão fica até o envio terminar")
	}
	wait("tirar o cartão", func() bool { return s.Approval == nil })
	if v := f.next(t, "approval"); v["approved"] != true {
		t.Errorf("resposta: %v", v)
	}
	select {
	case v := <-f.got:
		t.Errorf("resposta repetida: %v", v)
	case <-time.After(100 * time.Millisecond):
	}
	s.Approval = &Approval{ID: "p2"}
	c.ws.Load().CloseNow()
	c.Answer(s, true)
	wait("mostrar o erro", func() bool { n := len(s.Messages); return n > 0 && s.Messages[n-1].Role == "system" })
	if s.Approval == nil || s.Approval.Sent {
		t.Error("se o envio falhou, o cartão continua valendo")
	}
}

func TestSlowServer(t *testing.T) {
	f, c, s, wait := open(t)
	f.slow.Store(true)
	at := time.Now()
	c.Enter(s, "/new")
	c.Enter(s, "/new")
	if d := time.Since(at); d > 50*time.Millisecond {
		t.Errorf("/new prendeu a tela por %s", d)
	}
	wait("vencer o prazo", func() bool { return !s.waiting })
	if n := len(s.Messages); n != 1 || s.Messages[0].Role != "system" {
		t.Errorf("um erro só: %+v", s.Messages)
	}
}

func TestAlways(t *testing.T) {
	f, c, s, wait := open(t)
	ask := func(raw string) { c.Apply(s, []byte(raw)) }
	ask(`{"type":"approval_request","id":"1","tool":"Bash","input":{"command":"ls"}}`)
	c.Always(s)
	f.next(t, "approval")
	wait("fechar a primeira", func() bool { return s.Approval == nil })
	if len(s.Permissions()) != 1 {
		t.Fatal("permissão ausente após envio")
	}
	ask(`{"type":"approval_request","id":"2","tool":"Bash","input":{"command":"pwd"}}`)
	if s.Approval.Open() {
		t.Error("depois de sempre, a janela não deve abrir")
	}
	if v := f.next(t, "approval"); v["id"] != "2" || v["approved"] != true {
		t.Errorf("resposta: %v", v)
	}
	wait("fechar a segunda", func() bool { return s.Approval == nil })
	for _, raw := range []string{
		`{"type":"approval_request","id":"3","tool":"Bash","risk":true,"input":{"command":"git push"}}`,
		`{"type":"approval_request","id":"4","tool":"Read","input":{"file_path":"/x"}}`,
	} {
		if ask(raw); !s.Approval.Open() {
			t.Errorf("deveria perguntar: %s", raw)
		}
	}
	s.Approval.Risk = true
	if c.Always(s); s.Approval.Sent {
		t.Error("sempre não vale para o que a política marca")
	}
	ask(`{"type":"assistant_start","id":"m"}`)
	if s.Approval != nil {
		t.Error("o modelo seguiu: o pedido não vale mais")
	}
	c.Enter(s, "/revoke")
	ask(`{"type":"approval_request","id":"5","tool":"Bash","input":{"command":"pwd"}}`)
	if !s.Approval.Open() {
		t.Fatal("permissão revogada ainda ativa")
	}
}

func TestAlwaysFailure(t *testing.T) {
	_, c, s, wait := open(t)
	s.always = map[string]bool{"Read": true}
	c.Apply(s, []byte(`{"type":"approval_request","id":"1","tool":"Bash"}`))
	c.ws.Load().CloseNow()
	c.Always(s)
	wait("falha de envio", func() bool { return !s.Approval.Sent })
	if s.always["Bash"] || !s.always["Read"] {
		t.Fatalf("permissões após falha: %v", s.Permissions())
	}
}

func TestMixedBatch(t *testing.T) {
	f, c, s, wait := open(t)
	ask := func(raw string) { c.Apply(s, []byte(raw)) }
	check := func(id string, ok bool) {
		t.Helper()
		if v := f.next(t, "approval"); v["id"] != id || v["approved"] != ok {
			t.Fatalf("esperado %s %v, chegou %v", id, ok, v)
		}
		wait("envio", func() bool { return s.Approval == nil })
	}
	ask(`{"type":"approval_request","id":"1","toolId":"a","tool":"Read","next":[{"id":"b","tool":"Bash"},{"id":"c","tool":"Write"},{"id":"d","tool":"Read"}]}`)
	c.Select(s, []bool{true, true, false, true})
	check("1", true)
	ask(`{"type":"approval_request","id":"2","toolId":"b","tool":"Bash","risk":true,"next":[{"id":"c","tool":"Write"},{"id":"d","tool":"Read"}]}`)
	if !s.Approval.Open() || len(s.Approval.Next) != 0 {
		t.Fatal("reconfirmação deve isolar o pedido de risco")
	}
	c.Answer(s, true)
	check("2", true)
	ask(`{"type":"approval_request","id":"3","toolId":"c","tool":"Write"}`)
	check("3", false)
	ask(`{"type":"approval_request","id":"4","toolId":"d","tool":"Read"}`)
	check("4", true)
}

func TestTesterAndPlan(t *testing.T) {
	c, s := &Client{}, &State{}
	for _, raw := range []string{
		`{"type":"tester_start","id":"a"}`,
		`{"type":"tester_tool","id":"a","command":"echo oi"}`,
		`{"type":"tester_tool","id":"a","command":"pwd"}`,
		`{"type":"tool_use","toolName":"TodoWrite","toolInput":{"todos":[{"content":"teste","status":"pending"}]}}`,
		`{"type":"tool_use","toolName":"TodoWrite","toolInput":{"todos":[{"content":"teste","status":"completed"}]}}`,
	} {
		c.Apply(s, []byte(raw))
	}
	if len(s.Messages) != 4 || s.Messages[1].Role != "tester_command" || s.Messages[2].Text != "pwd" || s.Messages[3].ID != "a" || len(s.Tasks) != 1 || s.Tasks[0].Status != "completed" || s.Doing() == "working" {
		t.Fatalf("histórico: %+v", s.Messages)
	}
}

func TestTasks(t *testing.T) {
	c, s := &Client{}, &State{}
	c.Apply(s, []byte(`{"type":"tool_use","toolName":"TodoWrite","toolInput":{"todos":[
		{"id":1,"task":"testar","content":"testar","status":"in_progress"},
		{"id":2,"task":"publicar","content":"publicar (bloqueada: espera 1)","status":"pending","blocked":true,"blockedBy":[1]},
		{"id":3,"task":"avisar","content":"avisar (bloqueada: sem rede)","status":"pending","blocked":true,"blockReason":"sem rede"},
		{"content":"servidor antigo","status":"pending"}]}}`))
	want := []Task{{"testar", "in_progress", ""}, {"publicar", "pending", "blocked by testar"}, {"avisar", "pending", "blocked: sem rede"}, {"servidor antigo", "pending", ""}}
	if !reflect.DeepEqual(s.Tasks, want) {
		t.Errorf("%+v", s.Tasks)
	}
	c.Apply(s, []byte(`{"type":"history","messages":[]}`)) // o servidor reenvia o plano logo depois, se houver
	if s.Tasks != nil {
		t.Error("plano de antes da reconexão")
	}
}

func TestShow(t *testing.T) {
	for _, x := range []struct {
		in   Action
		want Show
	}{
		{Action{"", "Bash", map[string]any{"command": "ls\n\x1b[2Kpwd", "timeout": 5}}, Show{Kind: Run, Title: "Run command", Lang: "bash", Code: "ls\n␛[2Kpwd", Params: []Param{{"Timeout", "5s"}}}},
		{Action{"", "Read", map[string]any{"file_path": "/a.txt"}}, Show{Kind: Read, Title: "Read file", Head: "/a.txt"}},
		{Action{"", "Write", map[string]any{"file_path": "a.go", "content": "um\ndois"}}, Show{Kind: Write, Title: "Write file", Head: "a.go", Lang: "a.go", Code: "um\ndois"}},
		{Action{"", "Edit", map[string]any{"file_path": "a.go", "old_string": "a\nb", "new_string": "c"}}, Show{Kind: Edit, Title: "Edit file", Head: "a.go", Lang: "diff", Code: "- a\n- b\n+ c"}},
		{Action{"", "novo", map[string]any{"path": "x", "n": 1}}, Show{Kind: Other, Title: "Use novo", Params: []Param{{"n", "1"}, {"path", "x"}}}},
	} {
		if got := x.in.Show(); !reflect.DeepEqual(got, x.want) {
			t.Errorf("%+v, esperado %+v", got, x.want)
		}
	}
}

func TestBatch(t *testing.T) {
	f, c, s, wait := open(t)
	leva := `{"type":"approval_request","id":"1","toolId":"a","tool":"Bash","input":{"command":"um"},"next":[
		{"id":"b","tool":"Read","input":{"file_path":"/x","limit":3}},{"id":"c","tool":"Bash","input":{"command":"tres"}},{"id":"d","tool":"Bash","input":{"command":"git push"}}]}`
	answer := func(id string, ok bool) {
		t.Helper()
		if v := f.next(t, "approval"); v["id"] != id || v["approved"] != ok {
			t.Errorf("resposta %v, esperada %s %v", v, id, ok)
		}
		wait("fechar", func() bool { return s.Approval == nil })
	}
	c.Apply(s, []byte(leva))
	if n := len(s.Approval.Actions()); n != 4 {
		t.Fatalf("%d ações na janela", n)
	}
	c.Answer(s, true)
	answer("1", true)
	c.Apply(s, []byte(`{"type":"approval_request","id":"2","toolId":"b","tool":"Read","input":{"file_path":"/x","limit":3}}`))
	answer("2", true)
	c.Apply(s, []byte(`{"type":"approval_request","id":"3","toolId":"c","tool":"Bash","input":{"command":"outra coisa"}}`))
	if !s.Approval.Open() {
		t.Error("o pedido mudou depois de aprovado: tem que perguntar")
	}
	c.Apply(s, []byte(`{"type":"approval_request","id":"4","toolId":"d","tool":"Bash","risk":true,"input":{"command":"git push"}}`))
	if !s.Approval.Open() {
		t.Error("o que a política marca pergunta mesmo dentro da leva")
	}
	c.Apply(s, []byte(leva))
	c.Answer(s, false)
	answer("1", false)
	c.Apply(s, []byte(`{"type":"approval_request","id":"4","toolId":"d","tool":"Bash","risk":true,"input":{"command":"git push"}}`))
	answer("4", false)
	c.Apply(s, []byte(leva))
	s.Single()
	c.Answer(s, true)
	answer("1", true)
	s.given = map[string]verdict{} // o que sobrou da leva negada
	c.Apply(s, []byte(`{"type":"approval_request","id":"2","toolId":"b","tool":"Read","input":{"file_path":"/x","limit":3},"next":[{"id":"c","tool":"Bash","input":{"command":"tres"}}]}`))
	if !s.Approval.Open() || len(s.Approval.Actions()) != 1 {
		t.Error("uma por uma: a segunda tem que perguntar, e sozinha")
	}
}

// O /test não passa por user_message: a hora de início vem do próprio Tester.
func TestTesterStartsClock(t *testing.T) {
	c, s := &Client{}, &State{Started: time.Now().Add(-time.Hour)}
	c.Apply(s, []byte(`{"type":"tester_start","id":"r"}`))
	if d := time.Since(s.Started); !s.Busy || d > time.Minute {
		t.Errorf("o Tester começou há %v", d)
	}
}
