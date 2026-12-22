package main

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tui-teste/chat"
)

func TestParamUnits(t *testing.T) {
	m := sample(100, 30).with(chat.Action{Tool: "Bash", Input: map[string]any{"command": "ls", "timeout": 5.0}})
	if text := ansi.Strip(m.approval().text); !strings.Contains(text, "Timeout  5s") || strings.Contains(text, "timeout:") {
		t.Error(text)
	}
	m = sample(100, 30).with(chat.Action{Tool: "novo", Input: map[string]any{"raw_key": "um\ndois", "n": 1.0}})
	if text := ansi.Strip(m.approval().text); !strings.Contains(text, "raw_key  um") || !strings.Contains(text, "dois") || !strings.Contains(text, "n  1") {
		t.Errorf("ferramenta desconhecida mostra o argumento como veio:\n%s", text)
	}
}

func testerSample(w int) (model, string) {
	m := sample(w, 30)
	long := "printf '%s\\n' \"$PWD\"; " + strings.Repeat("echo ação; ", 40) + "exit 7"
	m.chat.Apply(&m.state, []byte(`{"type":"tester_start","id":"r"}`))
	for _, c := range []string{"npm test", long, "um\ndois"} {
		m.state.Messages = append(m.state.Messages, chat.Message{ID: c, Role: "tester_command", Text: c})
	}
	return m, long
}

func TestTesterRows(t *testing.T) {
	for _, width := range []int{40, 80, 160} {
		m, long := testerSample(width)
		for i, x := range m.state.Messages {
			if x.Role == "tester_command" {
				m.state.Toggle("group:" + x.ID)
				_ = i
				break
			}
		}
		out := m.messages()
		plain := ansi.Strip(out)
		if lipgloss.Width(out) > width || !strings.Contains(plain, "Tester · 3 commands") || !strings.Contains(plain, "+ $ npm test") {
			t.Errorf("%d colunas:\n%s", width, plain)
		}
		if n := strings.Count(plain, "…"); n != 2 { // o comprido e o de duas linhas
			t.Errorf("%d colunas, %d reticências:\n%s", width, n, plain)
		}
		m.state.Toggle(long)
		if open := ansi.Strip(m.messages()); !strings.Contains(open, "exit 7") {
			t.Errorf("aberto, o comando aparece inteiro:\n%s", open)
		}
	}
}

func TestTesterHighlight(t *testing.T) {
	m := sample(80, 24)
	m.state.Messages = []chat.Message{{ID: "1", Role: "tester_command", Text: `echo "$HOME"`}}
	if row := m.messages(); strings.Count(row, "\x1b[38;2") < 3 {
		t.Errorf("comando sem cores: %q", row)
	}
}

func tasks(n int, status ...string) (out []chat.Task) {
	for i := 0; i < n; i++ {
		x := chat.Task{Content: fmt.Sprintf("tarefa %d", i+1), Status: "pending"}
		if i < len(status) {
			x.Status = status[i]
		}
		out = append(out, x)
	}
	return out
}

func TestTasksView(t *testing.T) {
	if got := tasksView(nil, 80, 6, false); got != "" {
		t.Errorf("sem tarefas: %q", got)
	}
	view := func(list []chat.Task, lines int, open bool) string {
		t.Helper()
		out := tasksView(list, 60, lines, open)
		if lipgloss.Height(out) > lines || lipgloss.Width(out) > 60 {
			t.Errorf("%dx%d, pedidas %d linhas", lipgloss.Width(out), lipgloss.Height(out), lines)
		}
		return ansi.Strip(out)
	}
	three := view(tasks(3, "completed", "in_progress"), 6, false)
	for _, want := range []string{"Tasks · 1/3", "✓ tarefa 1", "◉ tarefa 2", "○ tarefa 3"} {
		if !strings.Contains(three, want) {
			t.Errorf("faltou %q:\n%s", want, three)
		}
	}
	many := tasks(30)
	many[19].Status = "in_progress"
	if got := view(many, 6, false); !strings.Contains(got, "◉ tarefa 20") || !strings.Contains(got, "26 more") {
		t.Errorf("a tarefa em andamento some:\n%s", got)
	}
	if got := view(many, 1, false); !strings.Contains(got, "Tasks · 0/30 · tarefa 20") {
		t.Errorf("em uma linha: %s", got)
	}
	done := tasks(3, "completed", "completed", "completed")
	if got := view(done, 6, false); lipgloss.Height(got) != 1 || !strings.Contains(got, "✓ Tasks · 3/3") {
		t.Errorf("tudo pronto vira uma linha:\n%s", got)
	}
	if got := view(done, 6, true); !strings.Contains(got, "tarefa 3") {
		t.Errorf("aberto, mostra as prontas:\n%s", got)
	}
	long := []chat.Task{{Content: strings.Repeat("界🙌 ", 60) + "FIM", Status: "in_progress"}}
	if got := view(long, 20, true); !strings.Contains(got, "FIM") {
		t.Errorf("aberto, o texto aparece inteiro:\n%s", got)
	}
	blocked := []chat.Task{{Content: "publicar", Status: "pending", Blocked: "blocked by testar"}}
	if got := view(blocked, 6, false); !strings.Contains(got, "⊘ publicar · blocked by testar") {
		t.Error(got)
	}
}

func TestTasksPinned(t *testing.T) {
	for _, size := range sizes {
		m := sample(size[0], size[1])
		m.chat.Apply(&m.state, []byte(`{"type":"tool_use","toolName":"TodoWrite","toolInput":{"todos":[{"content":"um","status":"in_progress"},{"content":"dois","status":"pending"}]}}`))
		m.state.Messages = append(m.state.Messages, chat.Message{Role: "assistant", ID: "a", Text: strings.Repeat("linha\n\n", 100)})
		m.layout()
		page := m.page()
		if lipgloss.Height(page) > size[1] || !strings.Contains(ansi.Strip(page), "Tasks · 0/2") {
			t.Errorf("%v: %d linhas\n%s", size, lipgloss.Height(page), ansi.Strip(page))
		}
	}
}

// O menu de comandos continua clicável com o painel de tarefas por cima dele.
func TestMenuClickWithTasks(t *testing.T) {
	m := sample(80, 30)
	m.state.Tasks = tasks(3)
	m.input.SetValue("/")
	m.layout()
	for y, line := range strings.Split(ansi.Strip(m.page()), "\n") {
		if strings.Contains(line, "/tools") {
			next, _ := m.click(5, y)
			if !next.(model).state.Tools {
				t.Error("o clique em /tools não caiu nele")
			}
			return
		}
	}
	t.Fatal("menu ausente")
}
