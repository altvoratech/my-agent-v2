package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tui-teste/chat"
)

func sampleReview(w, h int) model {
	a := &chat.Approval{Action: chat.Action{Tool: "Bash", Input: map[string]any{"command": strings.Repeat("echo ação\n", 60) + "fim"}}}
	for i := 1; i < 20; i++ {
		a.Next = append(a.Next, chat.Action{Tool: "Read", Input: map[string]any{"path": fmt.Sprintf("src/%d.go", i)}})
	}
	return model{width: w, height: h, state: chat.State{Approval: a}, review: newReview(a), chat: &chat.Client{}, view: viewport.New(), input: textarea.New()}
}

func TestReviewSizes(t *testing.T) {
	for _, size := range [][2]int{{40, 12}, {80, 24}, {110, 30}, {160, 50}} {
		m := sampleReview(size[0], size[1])
		for _, key := range []string{"", "pgdown", "down", "space", "end", "tab", "home"} {
			m = m.answer(key)
			b := m.reviewLayout()
			if lipgloss.Width(b.text) > m.width || lipgloss.Height(b.text) > m.height {
				t.Fatalf("%v %s: %dx%d\n%s", size, key, lipgloss.Width(b.text), lipgloss.Height(b.text), ansi.Strip(b.text))
			}
			if key == "pgdown" && m.review.offset == 0 {
				t.Fatal("não rolou")
			}
			if key == "down" && (m.review.at != 1 || m.review.offset != 0) {
				t.Fatal("não mudou de ação")
			}
			if key == "end" && (!strings.Contains(ansi.Strip(b.text), "19 sim · 1 não") || m.review.at != 19 || m.review.selected[1]) {
				t.Fatal(ansi.Strip(b.text))
			}
			for _, l := range b.buttons {
				x, y := (m.width-lipgloss.Width(b.text))/2+l.GetX(), (m.height-lipgloss.Height(b.text))/2+l.GetY()
				if got := m.approve().Hit(x, y).ID(); got != l.GetID() {
					t.Fatalf("%v %q fora da posição: %q", size, l.GetID(), got)
				}
			}
		}
	}
}

func TestDecisionGuard(t *testing.T) {
	m := sampleReview(80, 24)
	a := m.state.Approval
	a.Shown = time.Now().Add(time.Minute)
	b := m.reviewLayout()
	for _, l := range b.buttons {
		if l.GetID() == "y" {
			x, y := (m.width-lipgloss.Width(b.text))/2+l.GetX(), (m.height-lipgloss.Height(b.text))/2+l.GetY()
			m.click(x, y)
		}
	}
	m = m.answer("y")
	if a.Sent {
		t.Fatal("autorização durante a proteção")
	}
	a.Shown = time.Time{}
	m.Update(tea.KeyPressMsg{Code: 'y', Text: "y", IsRepeat: true})
	m.Update(tea.PasteMsg{Content: "yes"})
	if a.Sent {
		t.Fatal("repetição ou colagem autorizou")
	}
	m = m.answer("a")
	if !m.review.confirm || a.Sent || !strings.Contains(ansi.Strip(m.reviewLayout().text), "Bash, Read") {
		t.Fatal("faltou confirmar o escopo")
	}
	m = m.answer("backspace")
	a.Risk = true
	a.Shown = time.Time{}
	m = m.answer("a")
	if m.review.confirm || strings.Contains(ansi.Strip(m.reviewLayout().text), "a conversa…") {
		t.Fatal("liberação em pedido de risco")
	}
}
