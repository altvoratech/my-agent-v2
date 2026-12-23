package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// ran acrescenta uma ferramenta já terminada, como o servidor a manda.
func (m *model) ran(id, name string, input map[string]any, result map[string]any) {
	use, _ := json.Marshal(map[string]any{"type": "tool_use", "toolId": id, "toolName": name, "toolInput": input}) // mapas simples não falham
	m.chat.Apply(&m.state, use)
	result["type"], result["toolId"] = "tool_result", id
	raw, _ := json.Marshal(result) // idem
	m.chat.Apply(&m.state, raw)
}

func rows(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "row %d\n", i)
	}
	return b.String()
}

func has(t *testing.T, text string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("missing %q:\n%s", w, text)
		}
	}
}

func hasNot(t *testing.T, text string, bad ...string) {
	t.Helper()
	for _, w := range bad {
		if strings.Contains(text, w) {
			t.Errorf("unexpected %q:\n%s", w, text)
		}
	}
}

// No comando o que importa vem no fim; na edição, no começo.
func TestPreviewWithoutOpening(t *testing.T) {
	m := sample(100, 40)
	m.state.Messages = nil
	m.ran("a", "Bash", map[string]any{"command": "npm test"}, map[string]any{"ok": true, "output": rows(40), "lines": 40})
	m.ran("b", "Write", map[string]any{"file_path": "a.txt", "content": rows(30)}, map[string]any{"ok": true, "output": "ok"})
	m.ran("c", "Bash", map[string]any{"command": "true"}, map[string]any{"ok": true})
	text := ansi.Strip(m.messages())
	has(t, text, "$ npm test", "… 35 earlier lines", "row 36", "row 40", "row 10", "… 20 more lines")
	hasNot(t, text, "row 35", "row 11", "(no output)")

	m.state.Toggle("a")
	has(t, ansi.Strip(m.messages()), "row 1 ", "row 20", "row 35")
}

func TestPreviewCountsTheWholeOutput(t *testing.T) {
	m := sample(100, 40)
	m.state.Messages = nil
	m.ran("a", "Bash", map[string]any{"command": "x"}, map[string]any{"ok": true, "output": "row 1\n… [90000 bytes no original]\n" + rows(30), "lines": 1200, "cut": true})
	has(t, ansi.Strip(m.messages()), "… 1195 earlier lines", "row 30")
	m.state.Messages[0].Tool.Open = true
	has(t, ansi.Strip(m.messages()), "90000 bytes in total", "loading the whole output")
}

func TestPreviewShowsWhyItFailed(t *testing.T) {
	m := sample(100, 40)
	m.state.Messages = nil
	m.ran("a", "Bash", map[string]any{"command": "cat .env"}, map[string]any{"output": "Blocked: secret file", "error": "Blocked: secret file", "denied": "policy", "lines": 1})
	m.ran("b", "Read", map[string]any{"file_path": "x"}, map[string]any{"error": "no such file"})
	text := ansi.Strip(m.messages())
	has(t, text, "· blocked", "no such file")
	if strings.Count(text, "Blocked: secret file") != 1 {
		t.Errorf("the reason must appear once:\n%s", text)
	}
}

// Leitura não mostra o texto, só quanto do arquivo foi lido.
func TestReadSaysHowMuch(t *testing.T) {
	for _, tc := range []struct {
		input map[string]any
		lines int
		more  int
		want  string
	}{
		{map[string]any{}, 149, 0, "Read a.go · 149 lines"},
		{map[string]any{"limit": 80}, 80, 208, "Read a.go · lines 1–80 of 288"},
		{map[string]any{"offset": 101, "limit": 50}, 50, 0, "Read a.go · lines 101–150 of 150"},
		{map[string]any{}, 1, 0, "Read a.go · 1 line"},
	} {
		m := sample(100, 40)
		m.state.Messages = nil
		tc.input["file_path"] = "a.go"
		m.ran("a", "Read", tc.input, map[string]any{"ok": true, "output": rows(3), "lines": tc.lines, "more": tc.more})
		text := ansi.Strip(m.messages())
		has(t, text, tc.want)
		hasNot(t, text, "row 1")
	}
}

// Aberto, o número é o do arquivo, não o da tela; saída de comando não tem número.
func TestOpenedNumbers(t *testing.T) {
	m := sample(100, 40)
	m.state.Messages = nil
	m.ran("a", "Read", map[string]any{"file_path": "a.txt", "offset": 101}, map[string]any{"ok": true, "output": "alpha\nbeta", "lines": 2})
	m.ran("b", "Bash", map[string]any{"command": "x"}, map[string]any{"ok": true, "output": "one\ntwo", "lines": 2})
	m.state.ToggleTools()
	text := ansi.Strip(m.messages())
	has(t, text, "101 alpha", "102 beta")
	hasNot(t, text, "1 one", "2 two")
}

func TestGroupFolds(t *testing.T) {
	m := sample(100, 40)
	m.state.Messages = nil
	m.ran("a", "Bash", map[string]any{"command": "ls"}, map[string]any{"ok": true, "output": "row 1", "lines": 1})
	m.ran("b", "Read", map[string]any{"file_path": "x"}, map[string]any{"ok": true, "output": "row 2", "lines": 1})
	has(t, ansi.Strip(m.messages()), "− 1 command · 1 read", "$ ls", "Read x")
	m.state.Toggle("g:a")
	text := ansi.Strip(m.messages())
	has(t, text, "+ 1 command · 1 read")
	hasNot(t, text, "$ ls", "Read x")
}

func TestClickPreviewOpens(t *testing.T) {
	m := sample(100, 40)
	m.state.Messages = nil
	m.ran("a", "Bash", map[string]any{"command": "x"}, map[string]any{"ok": true, "output": rows(20), "lines": 20})
	m.layout()
	for y, line := range strings.Split(ansi.Strip(m.page()), "\n") {
		if strings.Contains(line, "earlier lines") {
			next, _ := m.click(8, y)
			if n := next.(model); !n.state.Messages[0].Tool.Open {
				t.Error("clicking the preview did not open it")
			}
			return
		}
	}
	t.Fatal("no preview")
}

func TestPreviewFits(t *testing.T) {
	for _, width := range []int{12, 40, 100} {
		m := sample(width, 40)
		m.state.Messages = nil
		m.ran("a", "Bash", map[string]any{"command": "x"}, map[string]any{"ok": true, "output": strings.Repeat("界🙌\tab ", 90) + "\n\x1b[2Jfim", "lines": 2})
		for _, line := range strings.Split(m.messages(), "\n") {
			if ansi.StringWidth(line) > width {
				t.Errorf("%d columns: %q", width, line)
			}
		}
		if strings.Contains(m.messages(), "\x1b[2J") {
			t.Error("the output reached the terminal")
		}
	}
}

func BenchmarkManyTools(b *testing.B) {
	m := sample(120, 40)
	for i := range 300 {
		m.ran(fmt.Sprint("t", i), "Bash", map[string]any{"command": "npm test"}, map[string]any{"ok": true, "output": strings.Repeat("some output line\n", 120), "lines": 120})
	}
	m.layout()
	b.ReportAllocs()
	for b.Loop() {
		m.layout()
		_ = m.View()
	}
}

// O código de saída vem no fim, depois de linhas em branco que tomariam a prévia.
func TestPreviewKeepsRoomForTheFailure(t *testing.T) {
	m := sample(100, 40)
	m.state.Messages = nil
	m.ran("a", "Bash", map[string]any{"command": "npm test"}, map[string]any{"output": rows(20) + "\n\nCommand exited with code 3", "error": "Command exited with code 3", "lines": 23})
	text := ansi.Strip(m.messages())
	has(t, text, "… 15 earlier lines", "│ row 16", "│ row 20", "│ Command exited with code 3")
	hasNot(t, text, "row 15")
}

// O título já tem o comando; aberto, ele só se repete se não coube inteiro.
func TestOpenedCommandAppearsOnce(t *testing.T) {
	long := "echo " + strings.Repeat("word ", 40) + "END"
	for _, tc := range []struct {
		command, find string
	}{{"npm test", "npm test"}, {long, "END"}, {"cd x\nnpm run END", "END"}} {
		m := sample(100, 40)
		m.state.Messages = nil
		m.ran("a", "Bash", map[string]any{"command": tc.command}, map[string]any{"ok": true, "output": "done", "lines": 1})
		m.state.Toggle("a")
		if n := strings.Count(ansi.Strip(m.messages()), tc.find); n != 1 {
			t.Errorf("%q appears %d times:\n%s", tc.find, n, ansi.Strip(m.messages()))
		}
	}
}
