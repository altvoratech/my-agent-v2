package main

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tui-teste/chat"
)

const threeQuestions = `{"type":"question_request","id":"q1","questions":[
	{"question":"Qual cor?","header":"Cor","options":[{"label":"Azul","description":"a do céu"},{"label":"Verde"}]},
	{"question":"Qual o nome?"},
	{"question":"Pode seguir?","options":[{"label":"Sim"},{"label":"Não"}]}]}`

func (s *screen) shows(wants ...string) {
	s.t.Helper()
	text := ansi.Strip(s.View().Content)
	for _, want := range wants {
		if !strings.Contains(text, want) {
			s.t.Fatalf("faltou %q:\n%s", want, text)
		}
	}
}

func TestQuestionFlow(t *testing.T) {
	s := newScreen(t, 80, 24)
	s.says(threeQuestions)
	s.shows("Cor", "Question 1 of 3", "Qual cor?", "› Azul", "a do céu", "Verde", "Write another answer", "Enter Select", "Esc Skip", "Ctrl+C Stop")
	s.press("down", "down", "enter")
	s.shows("Qual cor?", "Enter Send", "Esc Back")
	s.press("esc") // volta às opções, sem pular
	s.shows("› Write another answer")
	s.press("enter", "enter") // vazio não responde
	s.shows("Question 1 of 3")
	s.press("  roxo  ", "enter")
	s.shows("Question 2 of 3", "Qual o nome?", "Enter Send", "Esc Skip")
	s.press("esc") // pula
	s.shows("Question 3 of 3", "› Sim")
	s.press("down", "enter")
	got := s.next("question_answer")
	if want := map[string]any{"Qual cor?": "roxo", "Pode seguir?": "Não"}; got["id"] != "q1" || !reflect.DeepEqual(got["answers"], want) {
		t.Errorf("%v", got)
	}
	s.pump()
	if s.state.Asking != nil || strings.Contains(ansi.Strip(s.View().Content), "Question") {
		t.Error("a janela não fechou")
	}
}

func TestQuestionClick(t *testing.T) {
	s := newScreen(t, 80, 24)
	s.says(threeQuestions)
	s.settle()
	o := s.question()
	if next, _ := s.click(0, 0); next.(model).quiz.step != 0 {
		t.Error("clicar fora não responde")
	}
	for _, z := range o.zones {
		if z.ID == "opt:1" {
			s.do(tea.MouseClickMsg{X: o.x + z.X, Y: o.y + z.Y, Button: tea.MouseLeft})
		}
	}
	if s.quiz.answers["Qual cor?"] != "Verde" || s.quiz.step != 1 {
		t.Errorf("%+v", s.quiz)
	}
}

// A conexão cai no meio: o servidor reenvia a pergunta e o que já foi respondido continua valendo.
func TestQuestionReconnect(t *testing.T) {
	s := newScreen(t, 80, 24)
	s.says(threeQuestions)
	s.press("enter")
	s.says(`{"type":"history","messages":[],"busy":true}`)
	s.says(threeQuestions)
	s.shows("Question 2 of 3")
	if s.quiz.answers["Qual cor?"] != "Azul" {
		t.Errorf("%+v", s.quiz.answers)
	}
	s.says(strings.Replace(threeQuestions, `"q1"`, `"q2"`, 1))
	s.says(`{"type":"assistant_start","id":"a"}`)
	s.says(strings.Replace(threeQuestions, `"q1"`, `"q3"`, 1))
	s.shows("Question 1 of 3")
	if len(s.quiz.answers) != 0 {
		t.Error("outra pergunta começa do zero")
	}
}

func TestQuestionRetry(t *testing.T) {
	s := newScreen(t, 80, 24)
	s.says(threeQuestions)
	s.press("enter", "Ana", "enter")
	s.drop <- true
	s.pump() // caiu
	s.press("enter")
	s.shows("Sending…")
	for s.state.Asking != nil && s.state.Asking.Sent {
		s.pump()
	}
	if s.state.Asking == nil { // reconectou antes do envio: a resposta foi aceita
		return
	}
	s.shows("Question 3 of 3", "› Sim")
	if s.quiz.answers["Qual o nome?"] != "Ana" {
		t.Errorf("perdeu as respostas: %+v", s.quiz.answers)
	}
}

func TestQuestionSizes(t *testing.T) {
	big := chat.Question{Question: "INICIO " + strings.Repeat("pergunta ", 65) + "FIM", Header: strings.Repeat("título", 6)}
	for i := 1; i <= 6; i++ {
		big.Options = append(big.Options, chat.Option{Label: fmt.Sprintf("opção%d ", i) + strings.Repeat("界", 50), Description: strings.Repeat("descrição ", 19)})
	}
	for _, size := range sizes {
		m := sample(size[0], size[1])
		m.state.Asking = &chat.Asking{ID: "q", List: []chat.Question{big, big}}
		m.quiz = newQuiz(m.state.Asking, quiz{})
		check := func(what string, wants ...string) {
			t.Helper()
			o := m.question()
			text := ansi.Strip(o.text)
			if lipgloss.Width(o.text) > size[0] || lipgloss.Height(o.text) > size[1] {
				t.Fatalf("%v %s: %dx%d", size, what, lipgloss.Width(o.text), lipgloss.Height(o.text))
			}
			for _, want := range append(wants, "Esc ", "Enter ") {
				if !strings.Contains(text, want) {
					t.Fatalf("%v %s: faltou %q\n%s", size, what, want, text)
				}
			}
			for _, z := range o.zones {
				if got := o.hit(o.x+z.X, o.y+z.Y); got != z.ID {
					t.Fatalf("%v %s: %q fora da posição: %q", size, what, z.ID, got)
				}
			}
		}
		check("abertura", "INICIO", "› opção1")
		for i := 2; i <= 6; i++ {
			m = m.reply("down")
			check("descendo", fmt.Sprintf("› opção%d", i))
		}
		m = m.reply("down")
		check("última", "› Write another answer")
		for i := 0; i < 40; i++ {
			m = m.reply("pgdown")
		}
		check("fim da pergunta", "FIM", "› Write another answer")
		m = m.reply("enter")
		check("texto livre", "Send")
		m.quiz.field.SetValue(strings.Repeat("resposta comprida ", 50))
		check("texto comprido", "comprida")
	}
	m := sample(30, 10)
	m.state.Asking = &chat.Asking{ID: "q", List: []chat.Question{big}}
	m.quiz = newQuiz(m.state.Asking, quiz{})
	if m = m.reply("enter"); m.state.Asking.Sent || !strings.Contains(ansi.Strip(m.question().text), "Enlarge") {
		t.Error("tela pequena demais não responde às cegas")
	}
}

func TestQuestionEscapes(t *testing.T) {
	bad := "a\x1b[2J\r\x1b]0;x\x07b"
	m := sample(80, 24)
	m.state.Asking = &chat.Asking{ID: "q", List: []chat.Question{{Question: bad, Header: bad, Options: []chat.Option{{Label: bad, Description: bad}, {Label: "x"}}}}}
	m.quiz = newQuiz(m.state.Asking, quiz{})
	out := m.View().Content
	for _, seq := range []string{"\x1b[2J", "\r", "\x1b]0", "\x07"} {
		if strings.Contains(out, seq) {
			t.Errorf("%q chegou ao terminal", seq)
		}
	}
	if strings.Count(ansi.Strip(out), "a␛[2J") != 4 {
		t.Errorf("o texto deve aparecer nos quatro lugares:\n%s", ansi.Strip(out))
	}
}

// A janela abre no meio da digitação: nada do que já vinha sendo teclado responde por ela.
func TestQuestionGuard(t *testing.T) {
	s := newScreen(t, 80, 24)
	letter := func(r rune) { s.do(tea.KeyPressMsg{Code: r, Text: string(r)}) }
	letter('o')
	s.says(threeQuestions)
	letter('i')
	s.do(tea.PasteMsg{Content: " tudo"})
	for _, k := range []string{"enter", "esc", "down"} {
		s.do(codes[k])
	}
	if s.quiz.step != 0 || len(s.quiz.answers) != 0 || s.input.Value() != "oi tudo" {
		t.Fatalf("%+v; campo %q", s.quiz, s.input.Value())
	}
	s.settle()
	s.do(tea.KeyPressMsg{Code: tea.KeyEnter, IsRepeat: true}) // tecla presa
	s.do(tea.PasteMsg{Content: "colado"})
	if s.quiz.step != 0 || s.input.Value() != "oi tudocolado" { // não há resposta a escrever: vai para o rascunho
		t.Fatalf("%+v; campo %q", s.quiz, s.input.Value())
	}
	s.settle()
	s.do(codes["enter"])
	s.do(codes["enter"]) // o segundo Enter do toque duplo não pula a pergunta seguinte
	letter('A')          // mas a letra já entra na resposta
	s.do(tea.PasteMsg{Content: "na"})
	if s.quiz.step != 1 || s.quiz.field.Value() != "Ana" || s.input.Value() != "oi tudocolado" {
		t.Fatalf("passo %d, resposta %q, campo %q", s.quiz.step, s.quiz.field.Value(), s.input.Value())
	}
	if time.Since(s.quiz.moved) > time.Second {
		t.Error("a pergunta seguinte também tem proteção")
	}
}

func TestQuestionStop(t *testing.T) {
	s := newScreen(t, 80, 24)
	s.says(`{"type":"user_message","content":"oi"}`)
	s.says(threeQuestions)
	s.press("ctrl+c")
	s.next("stop")
	s.says(`{"type":"result","success":false,"duration":5}`)
	if s.state.Asking != nil {
		t.Error("parar fecha a pergunta")
	}
}
