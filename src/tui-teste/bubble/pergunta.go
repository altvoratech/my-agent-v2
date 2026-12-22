package main

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"tui-teste/chat"
)

// quiz é o andamento das perguntas: uma por vez, e as respostas saem juntas no fim.
type quiz struct {
	id       string
	step, at int  // pergunta à vista e opção escolhida
	offset   int  // primeira linha à vista de uma pergunta comprida
	writing  bool // escrevendo outra resposta, em vez de escolher
	answers  map[string]string
	field    textinput.Model
	moved    time.Time // quando esta pergunta apareceu
}

// newQuiz começa do zero, menos quando o servidor só reenviou a mesma pergunta.
func newQuiz(a *chat.Asking, old quiz) quiz {
	if a == nil || a.ID == old.id {
		return old
	}
	q := quiz{id: a.ID, answers: map[string]string{}, field: textinput.New()}
	q.field.Prompt, q.field.Placeholder = "", "Your answer"
	q.field.Focus() // o comando só faz o cursor piscar
	return q
}

func (m *model) asking() chat.Question { return m.state.Asking.List[m.quiz.step] }

// writes diz se a pessoa está escrevendo: por escolha ou porque não há opções.
func (m *model) writes() bool { return m.quiz.writing || len(m.asking().Options) == 0 }

// interrupted diz se a janela acabou de abrir no meio da digitação.
func (m *model) interrupted() bool {
	return time.Since(m.state.Asking.Shown) < grace || time.Since(m.typed) < grace
}

func (m *model) tiny() bool { return m.width < 32 || m.height < 11 }

// reply recebe teclas e cliques. Enter, Esc e clique só valem depois da proteção.
func (m model) reply(key string) model {
	a, q := m.state.Asking, &m.quiz
	if key == "ctrl+c" {
		m.chat.Stop(&m.state)
		return m
	}
	if a.Sent || m.tiny() {
		return m
	}
	list := m.asking().Options
	switch key {
	case "up", "down":
		if !m.writes() {
			q.at = max(0, min(len(list), q.at+map[string]int{"up": -1, "down": 1}[key]))
		}
		return m
	case "pgup", "pgdown", "wheelup", "wheeldown":
		o := m.question()
		by := map[string]int{"pgup": -o.page, "pgdown": o.page, "wheelup": -1, "wheeldown": 1}[key]
		q.offset = max(0, min(o.limit, q.offset+by))
		return m
	}
	if m.interrupted() || time.Since(q.moved) < grace {
		return m
	}
	if id, ok := strings.CutPrefix(key, "opt:"); ok {
		if _, err := fmt.Sscan(id, &q.at); err != nil {
			return m
		}
		key = "enter"
	}
	switch key {
	case "esc":
		if q.writing {
			q.writing, q.moved = false, time.Now()
			return m
		}
		delete(q.answers, m.asking().Question)
	case "enter":
		if !m.writes() && q.at == len(list) {
			q.writing, q.moved = true, time.Now()
			return m
		}
		text := strings.TrimSpace(q.field.Value())
		if !m.writes() {
			text = list[q.at].Label
		}
		if text == "" {
			return m
		}
		q.answers[m.asking().Question] = text
	default:
		return m
	}
	if q.step+1 == len(a.List) { // fica nela até o envio dar certo
		m.chat.Reply(&m.state, q.answers)
		return m
	}
	q.step, q.at, q.offset, q.writing, q.moved = q.step+1, 0, 0, false, time.Now()
	q.field.Reset()
	return m
}

// write leva o que foi digitado ou colado para a resposta. Se a janela interrompeu a digitação,
// o texto continua indo para o campo da conversa.
func (m model) write(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	k, typing := msg.(tea.KeyPressMsg)
	switch {
	case m.interrupted():
		if typing && k.Text == "" {
			return m, nil
		}
		m.input, cmd = m.input.Update(msg)
		m.typed = time.Now()
		m.layout()
	case m.writes() && !m.state.Asking.Sent:
		m.quiz.field, cmd = m.quiz.field.Update(msg)
	}
	return m, cmd
}

// question monta a janela. Quando falta espaço, a pergunta rola com PgUp/PgDn e as opções
// acompanham a escolhida: as duas e as teclas ficam sempre à vista.
func (m *model) question() overlay {
	if m.tiny() {
		return overlay{text: fit("Enlarge the terminal · Ctrl+C to stop", max(1, m.width))}
	}
	a, q, x := m.state.Asking, &m.quiz, m.asking()
	w := window{Title: "Question", Hint: "↑↓ or click"}
	if n := len(a.List); n > 1 {
		w.Title = fmt.Sprintf("Question %d of %d", q.step+1, n)
	}
	if x.Header != "" {
		w.Title, w.Meta = x.Header, w.Title
	}
	off := m.interrupted() || time.Since(q.moved) < grace
	enter, esc := "Select", "Skip"
	if m.writes() {
		enter, w.Hint = "Send", ""
	}
	if q.writing {
		esc = "Back"
	}
	w.Keys = []key{{ID: "enter", Key: "Enter", Label: enter, Off: off}, {ID: "esc", Key: "Esc", Label: esc, Off: off}, {ID: "ctrl+c", Key: "Ctrl+C", Label: "Stop"}}
	if a.Sent {
		w.Keys = []key{{Label: "Sending…", Off: true}, w.Keys[2]}
	}

	natural := ansi.StringWidth(plain(x.Question))
	for _, it := range x.Options {
		natural = max(natural, ansi.StringWidth(plain(it.Label))+3, ansi.StringWidth(plain(it.Description))+3)
	}
	if m.writes() {
		natural = max(natural, 60)
	}
	natural = w.natural(natural)
	inner := windowWidth(m.width, natural, windowLimit) - frame

	// Uma linha de cada vez: o texto da opção quebra, e todas as linhas dela aceitam o clique.
	var rows []string
	var zones []zone
	from, to := 0, 0
	if m.writes() {
		field := q.field
		field.SetWidth(max(1, inner-3))
		rows, to = []string{accent.Render("› ") + field.View()}, 1
	} else {
		for i, it := range append(append([]chat.Option{}, x.Options...), chat.Option{Label: "Write another answer"}) {
			mark, style := "  ", white
			if i == q.at {
				mark, style, from = "› ", accent, len(rows)
			}
			for j, line := range strings.Split(ansi.Wrap(plain(it.Label), max(1, inner-2), ""), "\n") {
				if j > 0 {
					mark = "  "
				}
				zones = append(zones, zone{fmt.Sprintf("opt:%d", i), 0, len(rows), inner})
				rows = append(rows, style.Render(mark+line))
			}
			if it.Description != "" {
				for _, line := range strings.Split(ansi.Wrap(plain(it.Description), max(1, inner-2), ""), "\n") {
					zones = append(zones, zone{fmt.Sprintf("opt:%d", i), 0, len(rows), inner})
					rows = append(rows, dim.Render("  "+line))
				}
			}
			if i == q.at {
				to = len(rows)
			}
		}
	}
	text := strings.Split(ansi.Wrap(plain(x.Question), inner, ""), "\n")

	// A dica conta no espaço desde já, para a janela não mudar de tamanho ao rolar.
	probe := window{Head: []string{""}, Body: make([]string, m.height), Hint: "x", Keys: w.Keys}
	room, _ := probe.page(inner+frame, m.height)
	room++ // a linha de Head da medida
	head := len(text)
	if head+len(rows) > room {
		head = min(head, max(room/2, room-len(rows)))
	}
	show := min(len(rows), room-head)
	start := max(0, min(q.offset, len(text)-head))
	if head < len(text) {
		w.Hint = strings.TrimSuffix(fmt.Sprintf("Lines %d–%d of %d · PgUp/PgDn · %s", start+1, start+head, len(text), w.Hint), " · ")
	}
	for _, line := range text[start : start+head] {
		w.Head = append(w.Head, white.Bold(true).Render(line))
	}
	// Mostra a opção escolhida inteira; se ela não couber, pelo menos o começo.
	first := max(0, min(from, max(to, show)-show))
	if to-from > show {
		first = from
	}
	first = min(first, len(rows)-show)
	w.Body = rows[first : first+show]
	for _, z := range zones {
		if z.Y -= first; z.Y >= 0 && z.Y < show {
			w.BodyZones = append(w.BodyZones, z)
		}
	}
	o := m.place(w, natural, windowLimit)
	o.page, o.limit = head, len(text)-head
	return o
}
