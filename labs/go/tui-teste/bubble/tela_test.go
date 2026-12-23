package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tui-teste/chat"
)

var update = flag.Bool("update", false, "regrava as telas de referência em testdata")

const talk = `{"type":"history","messages":[
	{"id":"1","role":"user","content":"Rode os testes"},
	{"id":"2","role":"thinking","content":"Vou procurar o comando."},
	{"id":"3","role":"tool"},{"id":"4","role":"tool"},{"id":"5","role":"tool"},
	{"id":"6","role":"assistant","content":"Falhou **um** teste:\n\n` + "```go\\nif x != 1 {\\n\\tt.Fatal(x)\\n}\\n```" + `\n\n- corrigir o valor\n- rodar de novo"}],
	"tools":{
	"3":{"name":"Read","input":{"file_path":"/p/go.mod"},"ok":true,"output":"module x","ms":12},
	"4":{"name":"Bash","input":{"command":"go test ./..."},"ok":false,"error":"exit status 1","output":"FAIL x","ms":3200},
	"5":{"name":"Bash","input":{"command":"rm -rf /"},"ok":false,"error":"Bloqueado","denied":"policy","ms":1}}}`

const plan = `{"type":"tool_use","toolName":"TodoWrite","toolInput":{"todos":[
	{"id":1,"task":"Achar os testes","status":"completed"},
	{"id":2,"task":"Corrigir o valor","status":"in_progress"},
	{"id":3,"task":"Publicar","status":"pending","blocked":true,"blockedBy":[2]}]}}`

// scenes são as telas que a pessoa mais vê; cada uma sai nos quatro tamanhos.
var scenes = map[string]func(*screen){
	"conversation": func(s *screen) { s.says(talk) },
	"expanded":     func(s *screen) { s.says(talk); s.press("ctrl+o") },
	"commands":     func(s *screen) { s.press("/") },
	"models":       func(s *screen) { s.press("/model", "enter") },
	"thinking":     func(s *screen) { s.press("/thinking", "enter") },
	"approval": func(s *screen) {
		s.says(`{"type":"approval_request","id":"p","toolId":"t","tool":"Bash","input":{"command":"npm test","timeout":5}}`)
	},
	"approval-batch": func(s *screen) {
		s.says(`{"type":"approval_request","id":"p","toolId":"t","tool":"Bash","risk":true,"input":{"command":"git push"},"next":[
			{"id":"u","tool":"Write","input":{"file_path":"a.go","content":"package a\n\nfunc main() {}\n"}},{"id":"v","tool":"Read","input":{"file_path":"b.go"}}]}`)
	},
	"question": func(s *screen) { s.says(threeQuestions) },
	"working": func(s *screen) {
		s.says(`{"type":"user_message","content":"Siga o plano"}`)
		s.says(plan)
		s.says(`{"type":"tool_use","toolId":"t","toolName":"Bash","toolInput":{"command":"go test ./..."}}`)
	},
	"tester": func(s *screen) {
		s.says(`{"type":"tester_start","id":"r"}`)
		s.says(`{"type":"tester_tool","id":"r","command":"npm test"}`)
		s.says(`{"type":"tester_tool","id":"r","command":"git status --short\ngit diff"}`)
		s.says(`{"type":"tester_delta","id":"r","text":"Tudo **passou**."}`)
		s.says(`{"type":"tester_end","id":"r"}`)
		s.says(`{"type":"result","success":true,"duration":65000,"cost":0.0123,"billing":"plan"}`)
	},
}

func (s *screen) text() string {
	s.settle()
	s.state.Started = time.Now()
	lines := strings.Split(ansi.Strip(s.View().Content), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n")
}

func TestScreens(t *testing.T) {
	for name, play := range scenes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var got strings.Builder
			for _, size := range sizes {
				s := newScreen(t, size[0], size[1])
				play(s)
				if out := s.View().Content; lipgloss.Width(out) > size[0] || lipgloss.Height(out) > size[1] {
					t.Errorf("%v: tela de %dx%d", size, lipgloss.Width(out), lipgloss.Height(out))
				}
				fmt.Fprintf(&got, "=== %dx%d\n%s\n", size[0], size[1], s.text())
			}
			file := filepath.Join("testdata", name+".golden")
			if *update {
				if err := os.WriteFile(file, []byte(got.String()), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("%v (rode com -update e confira o resultado)", err)
			}
			if got.String() != string(want) {
				t.Errorf("a tela mudou; se era a intenção, rode com -update e confira o diff\n%s", firstDiff(string(want), got.String()))
			}
		})
	}
}

func firstDiff(want, got string) string {
	a, b := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := range a {
		if i >= len(b) || a[i] != b[i] {
			return fmt.Sprintf("linha %d\n- %s\n+ %s", i+1, a[i], strings.Join(b[min(i, len(b)):min(i+1, len(b))], ""))
		}
	}
	return "sobraram linhas no fim"
}

func TestPickModel(t *testing.T) {
	s := newScreen(t, 80, 24)
	s.shows("Um a · Thinking: High")
	s.press("/model", "enter")
	s.shows("Models", "›● Um", "Dois", "b · billed per token")
	s.press("dois", "enter")
	s.shows("Dois does not support High thinking; using Default")
	if strings.Contains(ansi.Strip(s.View().Content), "Thinking:") {
		t.Error("modelo sem níveis não mostra Thinking")
	}
	s.press("oi", "enter")
	if v := s.next("chat"); v["model"] != "b/dois" || v["effort"] != "" || v["content"] != "oi" || v["cwd"] != "/home/x/projeto" {
		t.Errorf("%v", v)
	}
}

func TestMenuShowsEverything(t *testing.T) {
	s := newScreen(t, 80, 24)
	s.press("/")
	s.shows("/new", "/thinking", "/exit")
}

func TestPickThinking(t *testing.T) {
	s := newScreen(t, 80, 24)
	s.press("/thinking", "enter")
	s.shows("Thinking", "Default", "Low", "›● High", "Filter: level")
	s.press("up", "enter")
	s.shows("Thinking: Low")
	s.press("/thinking", "enter", "esc")
	if s.state.Picking {
		t.Error("Esc fecha o seletor")
	}
	s.press("/thinking", "enter")
	for _, z := range s.picker().zones {
		if z.ID == "pick:" {
			o := s.picker()
			s.do(tea.MouseClickMsg{X: o.x + z.X, Y: o.y + z.Y, Button: tea.MouseLeft})
		}
	}
	s.shows("Thinking: Default")
}

func TestStopTwice(t *testing.T) {
	s := newScreen(t, 80, 24)
	s.says(`{"type":"user_message","content":"oi"}`)
	s.shows("Esc to stop")
	s.press("esc")
	s.shows("Esc again to stop")
	s.press("mais", "enter") // fica no campo
	s.shows("mais")
	s.esc = time.Time{}
	s.shows("wait for it to finish")
	s.press("esc", "esc")
	s.next("stop")
	s.shows("stopping")
	s.says(`{"type":"result","success":false,"duration":1500}`)
	s.shows("Um · 1.5s · stopped", "mais")
}

// Rascunho comprido, plano aberto e permissões ao mesmo tempo: o rodapé ainda cabe.
func TestFooterFits(t *testing.T) {
	for h := 12; h <= 40; h++ {
		s := newScreen(t, 60, h)
		s.says(plan)
		s.state.Tasks = append(s.state.Tasks, tasks(30)...)
		s.says(`{"type":"approval_request","id":"p","tool":"Bash","input":{}}`)
		s.settle()
		s.do(tea.KeyPressMsg{Code: 'a', Text: "a"})
		s.press("enter")
		s.pump()
		s.press("/")
		for _, open := range []bool{false, true} {
			if got := lipgloss.Height(s.page()); got > h {
				t.Fatalf("menu, plano aberto %v: %d linhas em %d", open, got, h)
			}
			s.state.Toggle(tasksID)
			s.layout()
		}
		s.press("esc", strings.Repeat("linha\n", 20))
		for _, open := range []bool{false, true} {
			if got := lipgloss.Height(s.page()); got > h {
				t.Fatalf("rascunho, plano aberto %v: %d linhas em %d\n%s", open, got, h, ansi.Strip(s.page()))
			}
			s.state.Toggle(tasksID)
			s.layout()
		}
	}
}

func TestQuit(t *testing.T) {
	s := newScreen(t, 80, 24)
	for name, msg := range map[string]tea.KeyPressMsg{"ctrl+c": codes["ctrl+c"]} {
		if _, cmd := s.Update(msg); cmd == nil {
			t.Error(name + " não sai")
		} else if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Error(name + " não sai")
		}
	}
	s.press("/exit")
	if _, cmd := s.Update(codes["enter"]); cmd == nil {
		t.Error("/exit não sai")
	} else if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("/exit não sai")
	}
}

func TestScrollAndToggle(t *testing.T) {
	s := newScreen(t, 80, 24)
	s.says(talk)
	s.says(`{"type":"assistant_start","id":"z"}`)
	s.says(`{"type":"assistant_delta","id":"z","text":"` + strings.Repeat(`linha\n\n`, 100) + `"}`)
	end := s.view.YOffset()
	if end == 0 || !s.view.AtBottom() {
		t.Fatal("a conversa acompanha o fim")
	}
	s.do(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	s.do(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	s.do(scrolled{})
	if got := s.view.YOffset(); got != end-6 {
		t.Errorf("dois giros: de %d para %d", end, got)
	}
	s.says(`{"type":"assistant_delta","id":"z","text":"mais\n\nmais"}`)
	if s.view.AtBottom() {
		t.Error("texto novo não puxa quem rolou para cima")
	}
	for i := 0; i < 40; i++ {
		s.press("pgup")
	}
	s.shows("Rode os testes", "− 1 thought · 1 read · 2 commands · 1 failed · 1 blocked")
	clickOn := func(text string) {
		t.Helper()
		for y, line := range strings.Split(ansi.Strip(s.View().Content), "\n") {
			if strings.Contains(line, text) {
				s.do(tea.MouseClickMsg{X: 6, Y: y, Button: tea.MouseLeft})
				return
			}
		}
		t.Fatalf("%q não está na tela", text)
	}
	clickOn("− 1 thought") // recolhe e abre
	s.shows("+ 1 thought")
	clickOn("+ 1 thought")
	s.shows("− 1 thought", "+ thought", "go test ./... · 3.2s · failed", "rm -rf /", "blocked")
	clickOn("+ thought")
	s.shows("− thought", "Vou procurar o comando.")
	clickOn("go test ./...")
	s.shows("$ go test ./...", "FAIL x", "exit status 1")
	s.press("pgdown")
	if s.view.YOffset() == 0 {
		t.Error("PgDn não rolou")
	}
}

func TestApprovalKeys(t *testing.T) {
	const batch = `{"type":"approval_request","id":"p%d","toolId":"t%d","tool":"Bash","input":{"command":"ls"},"next":[{"id":"u%d","tool":"Read","input":{"file_path":"b.go"}}]}`
	ask := func(s *screen, i int) { s.says(fmt.Sprintf(batch, i, i, i)) }
	s := newScreen(t, 80, 24)
	ask(s, 1)
	s.press("tab", "down", "tab", "ctrl+l")
	s.do(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	s.do(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if v := s.next("approval"); v["approved"] != false || v["id"] != "p1" {
		t.Errorf("%v", v)
	}
	s.pump()
	ask(s, 2)
	s.settle()
	s.do(tea.KeyPressMsg{Code: 'u', Text: "u"})
	if len(s.state.Approval.Next) != 0 {
		t.Error("u passa a perguntar uma por uma")
	}
	s.settle()
	s.do(tea.KeyPressMsg{Code: 'a', Text: "a"})
	s.shows("Allow tools for this conversation?", "Bash")
	s.press("enter")
	if v := s.next("approval"); v["approved"] != true {
		t.Errorf("%v", v)
	}
	s.pump()
	s.shows("/revoke · allowed: Bash")
	s.press("/revoke", "enter")
	s.shows("Permissions of this conversation revoked")
	ask(s, 3)
	for _, z := range s.approval().zones {
		if o := s.approval(); z.ID == "check:1" {
			s.settle()
			s.do(tea.MouseClickMsg{X: o.x + z.X, Y: o.y + z.Y, Button: tea.MouseLeft})
		}
	}
	s.shows("Allow 1, deny 1")
	s.press("esc")
	if s.state.Approval == nil {
		t.Error("parar espera o servidor confirmar")
	}
}

func TestReconnectScreen(t *testing.T) {
	s := newScreen(t, 80, 24)
	s.drop <- true
	s.pump()
	s.shows("● " + chat.Lost)
	s.pump() // conectou de novo e pediu o histórico
	s.says(`{"type":"history","messages":[{"id":"1","role":"user","content":"oi"}]}`)
	if s.state.Offline {
		t.Error("o histórico encerra o aviso")
	}
}

var terminal = regexp.MustCompile("\x1b\\[[0-9;:]*m|\x1b\\]8;[^\x07\x1b]*(\x07|\x1b\\\\)")

// Qualquer coisa que venha do servidor: a tela não quebra, não passa da largura e não deixa
// passar código de terminal que não seja cor ou link.
func FuzzScreen(f *testing.F) {
	for _, raw := range []string{talk, plan, threeQuestions, `{"type":"assistant_start","id":"a"}` + "\n" + `{"type":"assistant_delta","id":"a","text":"| a |\n|---|\n| [x](http://y) |"}`,
		`{"type":"approval_request","id":"p","tool":"Edit","input":{"file_path":"a","edits":[{"old_string":"a","new_string":"b"}]}}`,
		`{"type":"question_request","id":"q","questions":[{"question":"\u001b[2J","options":[{"label":"\r"}]}]}`,
		`{"type":"tester_tool","command":"\u202e\u0301"}`, `{"type":"error","code":"chat_busy"}`} {
		f.Add(raw, 80, 24)
	}
	f.Fuzz(func(t *testing.T, raw string, w, h int) {
		if len(raw) > 3000 {
			return
		}
		w, h = 32+max(w, -w-1)%170, 12+max(h, -h-1)%50
		m := sample(w, h)
		m.state.Tools = len(raw)%2 == 0
		for _, line := range strings.Split(raw, "\n") {
			next, _ := m.Update(received(func(s *chat.State) { m.chat.Apply(s, []byte(line)) }))
			m = next.(model)
		}
		m.layout()
		out := m.View().Content
		if lipgloss.Width(out) > w || lipgloss.Height(out) > h {
			t.Fatalf("tela de %dx%d em %dx%d\n%s", lipgloss.Width(out), lipgloss.Height(out), w, h, ansi.Strip(out))
		}
		if rest := terminal.ReplaceAllString(out, ""); strings.ContainsAny(rest, "\x1b\r\x07\x08") {
			t.Fatalf("código de terminal na tela: %q", rest)
		}
	})
}

func BenchmarkLongChat(b *testing.B) {
	m := sample(120, 40)
	for i := 0; i < 1000; i++ {
		m.state.Messages = append(m.state.Messages, chat.Message{ID: fmt.Sprint(i), Role: []string{"user", "assistant"}[i%2], Text: "Uma resposta **curta** com `código` e texto que quebra em mais de uma linha nesta largura de tela."})
	}
	m.layout()
	b.ReportAllocs()
	for b.Loop() {
		m.layout()
		_ = m.View()
	}
}

// Todo texto que o servidor manda, em qualquer campo, aparece como texto.
func TestEventsEscape(t *testing.T) {
	bad := `x\u001b[2J\r\u001b]0;t\u0007`
	for name, raw := range map[string]string{
		"erro":            `{"type":"error","error":"` + bad + `"}`,
		"erro com código": `{"type":"error","code":"folder_not_found","error":"x","args":["` + bad + `"]}`,
		"aviso":           `{"type":"notice","text":"` + bad + `"}`,
		"ferramenta":      `{"type":"tool_use","toolId":"t","toolName":"` + bad + `","toolInput":{"path":"` + bad + `"}}`,
		"comando":         `{"type":"tool_use","toolId":"t","toolName":"Bash","toolInput":{"command":"` + bad + `"}}`,
		"saída":           `{"type":"tool_use","toolId":"t","toolName":"Bash","toolInput":{"command":"x"}}` + "\n" + `{"type":"tool_result","toolId":"t","output":"` + bad + `","error":"` + bad + `y"}`,
		"tarefa":          `{"type":"tool_use","toolName":"TodoWrite","toolInput":{"todos":[{"content":"` + bad + `","blockReason":"` + bad + `","status":"pending"}]}}`,
		"tester":          `{"type":"tester_tool","id":"r","command":"` + bad + `"}`,
		"aprovação":       `{"type":"approval_request","id":"p","tool":"` + bad + `","input":{"` + bad + `":"` + bad + `"}}`,
	} {
		m := sample(100, 40)
		m.state.Tools = true
		for _, line := range strings.Split(raw, "\n") {
			next, _ := m.Update(received(func(s *chat.State) { m.chat.Apply(s, []byte(line)) }))
			m = next.(model)
		}
		m.layout()
		out := m.View().Content
		if rest := terminal.ReplaceAllString(out, ""); strings.ContainsAny(rest, "\x1b\r\x07") {
			t.Errorf("%s: código de terminal na tela", name)
		}
		if !strings.Contains(ansi.Strip(out), "␛[2J") {
			t.Errorf("%s: o texto sumiu em vez de aparecer", name)
		}
	}
}

func TestModelNamesEscape(t *testing.T) {
	bad := "x\x1b[2J"
	c := &chat.Client{Model: bad + "/" + bad, Dir: "/p/" + bad}
	next, _ := newModel(c).Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if out := next.(model).View().Content; strings.Contains(out, "\x1b[2J") {
		t.Error("código de terminal no nome do modelo, do provedor ou da pasta")
	}
}
