package main

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tui-teste/chat"
)

var sizes = [][2]int{{40, 12}, {80, 24}, {110, 30}, {160, 50}}

// sample é uma tela pronta para desenhar, sem servidor.
func sample(w, h int) model {
	next, _ := newModel(&chat.Client{Dir: "/home/x/projeto"}).Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(model)
}

func (m model) with(actions ...chat.Action) model {
	a := &chat.Approval{Action: actions[0], Next: actions[1:]}
	m.state.Approval, m.review = a, newReview(a)
	return m
}

func bash(command string) chat.Action {
	return chat.Action{Tool: "Bash", Input: map[string]any{"command": command}}
}

func TestWindowWidth(t *testing.T) {
	for _, x := range []struct{ screen, natural, limit, want int }{
		{200, 10, 100, 48},   // curto: não encolhe demais
		{200, 70, 100, 76},   // o conteúdo manda
		{200, 500, 100, 100}, // comprido: para no limite
		{80, 500, 100, 76},   // nunca encosta na borda da tela
		{50, 10, 100, 50},    // tela estreita: usa tudo
		{32, 500, 64, 32},
	} {
		if got := windowWidth(x.screen, x.natural, x.limit); got != x.want {
			t.Errorf("%+v: %d", x, got)
		}
	}
}

func numbered(n int) (out []string) {
	for i := 1; i <= n; i++ {
		out = append(out, fmt.Sprintf("conteúdo %d", i))
	}
	return out
}

func TestWindowFits(t *testing.T) {
	keys := []key{{ID: "y", Key: "y", Label: "Allow 20 actions"}, {ID: "a", Key: "a", Label: "Always allow…"}, {ID: "n", Key: "n", Label: "Deny all"}, {ID: "esc", Key: "Esc", Label: "Stop"}}
	for _, size := range sizes {
		for _, lines := range []int{0, 1, 5, 300} {
			w := window{Title: strings.Repeat("título ", 40), Meta: "1 of 3", Head: []string{"fixo"}, Body: append(numbered(lines), strings.Repeat("界", 300)), Keys: keys, Offset: lines}
			text, zones := w.render(windowWidth(size[0], 500, 100), size[1])
			if lipgloss.Width(text) > size[0] || lipgloss.Height(text) > size[1] {
				t.Errorf("%v com %d linhas: %dx%d", size, lines, lipgloss.Width(text), lipgloss.Height(text))
			}
			plain := ansi.Strip(text)
			for _, want := range []string{"y Allow 20 actions", "a Always allow…", "n Deny all", "Esc Stop", "1 of 3", "fixo"} {
				if !strings.Contains(plain, want) {
					t.Errorf("%v com %d linhas: sumiu %q\n%s", size, lines, want, plain)
				}
			}
			for i, z := range zones { // a área do clique fica em cima da tecla
				row := strings.Split(plain, "\n")[z.Y]
				if got := ansi.Cut(row, z.X, z.X+z.W); strings.TrimSpace(got) != keys[i].Key+" "+keys[i].Label {
					t.Errorf("%v: área de %q em %q", size, keys[i].ID, got)
				}
			}
		}
	}
}

func TestScrollHint(t *testing.T) {
	for lines, want := range map[int]bool{3: false, 300: true} {
		text, _ := window{Title: "t", Body: numbered(lines)}.render(60, 24)
		if got := strings.Contains(text, "PgUp/PgDn"); got != want {
			t.Errorf("%d linhas: dica %v\n%s", lines, got, ansi.Strip(text))
		}
	}
	text, _ := window{Title: "t", Body: numbered(300), Offset: 1000}.render(60, 24)
	if !strings.Contains(text, "conteúdo 300") || !strings.Contains(text, "of 300") {
		t.Errorf("rolagem além do fim:\n%s", ansi.Strip(text))
	}
}

func TestShortCommandShortWindow(t *testing.T) {
	m := sample(160, 40).with(bash("npm test"))
	if w := lipgloss.Width(m.approval().text); w > 80 {
		t.Errorf("janela de %d colunas para um comando de uma linha", w)
	}
	if text := ansi.Strip(m.approval().text); !strings.Contains(text, "n Deny   Esc Stop") {
		t.Errorf("havia espaço para as teclas em uma linha só:\n%s", text)
	}
}

// Quem pede é o modelo: o texto dele não pode apagar nem imitar a janela.
func TestWindowEscapes(t *testing.T) {
	bad := "a\x1b[2J\r\x1b]0;x\x07b"
	m := sample(100, 30)
	screens := map[string]model{
		"comando":    m.with(bash(bad)),
		"ferramenta": m.with(chat.Action{Tool: bad, Input: map[string]any{bad: bad}}, chat.Action{Tool: "Read", Input: map[string]any{"path": bad}}),
	}
	talk := sample(100, 30)
	for _, role := range []string{"user", "assistant"} {
		talk.chat.Apply(&talk.state, []byte(`{"type":"history","messages":[{"id":"1","role":"`+role+`","content":"a\u001b[2J\r\u001b]0;x\u0007b"}]}`))
		talk.layout()
		screens[role] = talk
		talk.chat, talk.done = &chat.Client{}, map[string]string{}
	}
	for name, m := range screens {
		out := m.View().Content
		for _, seq := range []string{"\x1b[2J", "\r", "\x1b]0", "\x07"} {
			if strings.Contains(out, seq) {
				t.Errorf("%s: %q chegou ao terminal", name, seq)
			}
		}
		if !strings.Contains(ansi.Strip(out), "a␛[2J") {
			t.Errorf("%s: o texto sumiu em vez de aparecer\n%s", name, ansi.Strip(out))
		}
	}
}

func TestAllowSaysHowMany(t *testing.T) {
	m := sample(100, 30)
	one, three := ansi.Strip(m.with(bash("ls")).View().Content), ansi.Strip(m.with(bash("ls"), bash("pwd"), bash("id")).View().Content)
	if !strings.Contains(one, "y Allow ") || strings.Contains(one, "actions") {
		t.Error(one)
	}
	if !strings.Contains(three, "y Allow 3 actions") || !strings.Contains(three, "1 of 3") || !strings.Contains(three, "n Deny all") {
		t.Error(three)
	}
}

func TestPickerClick(t *testing.T) {
	m := sample(100, 30)
	m.state.Picking = true
	o := m.picker()
	if len(o.zones) == 0 || o.hit(0, 0) != "" || o.hit(o.x+1, o.y) != "window" {
		t.Fatalf("%+v", o.zones)
	}
	for _, z := range o.zones {
		if got := o.hit(o.x+z.X, o.y+z.Y); got != z.ID {
			t.Errorf("%q: %q", z.ID, got)
		}
	}
	next, _ := m.click(0, 0)
	if next.(model).state.Picking {
		t.Error("clicar fora deve fechar")
	}
}

func FuzzWindow(f *testing.F) {
	f.Add("título", "um\ndois", "meta", 80, 24, 0)
	f.Add("\x1b[2J", strings.Repeat("界\n", 90), "1 of 3", 32, 12, 500)
	f.Fuzz(func(t *testing.T, title, body, meta string, w, h, offset int) {
		w, h = 32+max(w, -w-1)%170, 12+max(h, -h-1)%50
		win := window{Title: title, Meta: meta, Body: strings.Split(plainLines(body), "\n"), Offset: offset, Hint: "x", Keys: []key{{ID: "y", Key: "y", Label: "Allow"}, {ID: "esc", Key: "Esc", Label: "Stop"}}}
		text, zones := win.render(w, h)
		if lipgloss.Width(text) > w || lipgloss.Height(text) > h || len(zones) != 2 {
			t.Fatalf("%dx%d em %dx%d", lipgloss.Width(text), lipgloss.Height(text), w, h)
		}
		if s := ansi.Strip(text); !strings.Contains(s, "y Allow") || !strings.Contains(s, "Esc Stop") {
			t.Fatal(s)
		}
	})
}

func plainLines(s string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = plain(lines[i])
	}
	return strings.Join(lines, "\n")
}
