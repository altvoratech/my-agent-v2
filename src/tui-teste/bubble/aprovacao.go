package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tui-teste/chat"
)

type review struct {
	items                     []chat.Show
	tools                     []string
	selected                  []bool
	at, offset                int
	details, changed, confirm bool
}

func newReview(a *chat.Approval) review {
	var r review
	if !a.Open() {
		return r
	}
	for _, x := range a.Actions() {
		r.items = append(r.items, x.Show())
		r.selected = append(r.selected, true)
		if !slices.Contains(r.tools, x.Tool) {
			r.tools = append(r.tools, x.Tool)
		}
	}
	r.details = len(r.items) == 1
	return r
}

func (r review) count() int {
	n := 0
	for _, v := range r.selected {
		if v {
			n++
		}
	}
	return n
}

func (m *model) locked() bool {
	return time.Since(m.state.Approval.Shown) < grace || time.Since(m.typed) < grace
}

// Teclado e mouse passam pela mesma validação. Enter só decide após uma
// seleção explícita ou na segunda etapa da permissão por conversa.
func (m model) answer(key string) model {
	a, r := m.state.Approval, &m.review
	if !a.Open() {
		return m
	}
	if key == "esc" {
		m.chat.Stop(&m.state)
		return m
	}
	if a.Sent || len(r.items) == 0 || m.width < 32 || m.height < 11 {
		return m
	}
	if m.locked() {
		switch key {
		case "y", "n", "a", "u", "enter":
			return m
		}
	}
	n := len(r.items)
	if r.confirm {
		switch key {
		case "enter":
			m.chat.Always(&m.state)
			return m
		case "backspace", "back":
			r.confirm = false
			r.offset = 0
			return m
		case "n":
			m.chat.Answer(&m.state, false)
			return m
		case "up", "down", "pgup", "pgdown", "wheelup", "wheeldown", "home", "end":
		default:
			return m
		}
	}
	before := r.at
	switch key {
	case "y":
		if !r.changed {
			m.chat.Answer(&m.state, true)
		}
	case "enter":
		if r.changed {
			m.chat.Select(&m.state, r.selected)
		}
	case "a":
		if !a.Risk && !r.changed {
			r.confirm = true
			r.offset = 0
			a.Shown = time.Now()
		}
	case "n":
		m.chat.Answer(&m.state, false)
	case "u":
		if n > 1 && !r.changed {
			m.state.Single()
			m.review = newReview(a)
			a.Shown = time.Now()
		}
	case "tab":
		if n > 1 {
			r.details = !r.details
		}
	case "space", " ":
		if n > 1 {
			r.selected[r.at] = !r.selected[r.at]
			r.changed = true
		}
	case "up", "down", "home", "end", "pgup", "pgdown", "wheelup", "wheeldown":
		layout := m.reviewLayout()
		page := layout.page
		by := map[string]int{"up": -1, "down": 1, "wheelup": -1, "wheeldown": 1, "pgup": -page, "pgdown": page, "home": -1 << 30, "end": 1 << 30}[key]
		if !r.details && !r.confirm && (key == "up" || key == "down" || key == "home" || key == "end") {
			r.at = max(0, min(n-1, r.at+by))
		} else {
			r.offset = max(0, min(layout.limit, r.offset+by))
		}
	default:
		if s, ok := strings.CutPrefix(key, "check:"); ok {
			if i, err := strconv.Atoi(s); err == nil && i >= 0 && i < n {
				r.at = i
				r.selected[i] = !r.selected[i]
				r.changed = true
			}
		}
		if s, ok := strings.CutPrefix(key, "row:"); ok {
			if i, err := strconv.Atoi(s); err == nil && i >= 0 && i < n {
				r.at = i
				r.details = false
			}
		}
	}
	if before != r.at {
		r.offset = 0
	}
	return m
}

type reviewBox struct {
	text        string
	buttons     []*lipgloss.Layer
	page, limit int
}

func (b *reviewBox) hit(id, face string, x, y int) {
	b.buttons = append(b.buttons, lipgloss.NewLayer(face).ID(id).X(x+2).Y(y+1).Z(2))
}

func (m *model) request(width int) []string {
	r := m.review
	if r.confirm {
		text := "Liberar nesta conversa: " + chat.Visible(strings.Join(r.tools, ", ")) + ".\nVale também para outros argumentos. A política pode pedir nova confirmação. Use /revogar para cancelar."
		return strings.Split(white.Width(width).Render(text), "\n")
	}
	v := r.items[r.at]
	var parts []string
	if v.Head != "" {
		parts = append(parts, white.Width(width).Render(tabs(v.Head)))
	}
	if v.Code != "" {
		parts = append(parts, m.panel(v.Lang, v.Code, width))
	}
	if v.Rest != "" {
		parts = append(parts, white.Width(width).Render(tabs(v.Rest)))
	}
	return strings.Split(strings.Join(parts, "\n"), "\n")
}

func (r review) row(i, width int) string {
	v := r.items[i]
	name, style := v.Title, white
	switch name {
	case "Executar comando":
		name, style = "$ Executar", accent
	case "Ler arquivo":
		name, style = "R Ler", blue
	case "Editar arquivo":
		name, style = "± Editar", lipgloss.NewStyle().Foreground(lipgloss.Color("#c4b5fd"))
	case "Escrever arquivo":
		name, style = "W Escrever", lipgloss.NewStyle().Foreground(lipgloss.Color("#fdba74"))
	}
	target := v.Head
	if target == "" {
		target = v.Code
	}
	target, _, _ = strings.Cut(target, "\n")
	mark := "  "
	if i == r.at {
		mark = "› "
		style = style.Bold(true)
	}
	check := "[ ] "
	if r.selected[i] {
		check = "[✓] "
	}
	return ansi.Truncate(mark+check+style.Render(chat.Visible(name))+" "+tabs(target), width, "…")
}

// Mede os botões antes de dividir a altura restante entre lista e prévia.
// A mesma geometria serve para o desenho, o clique e a paginação.
func (m *model) reviewLayout() reviewBox {
	a, r := m.state.Approval, m.review
	var b reviewBox
	if m.width < 32 || m.height < 11 || len(r.items) == 0 {
		b.text = ansi.Truncate("Amplie a tela · Esc para parar", max(1, m.width), "…")
		return b
	}
	w := m.width - 4
	if m.width >= 60 {
		w -= 4
	}
	n := len(r.items)
	title := r.items[r.at].Title
	if n > 1 {
		title = fmt.Sprintf("Aprovação · %d/%d · %s", r.at+1, n, title)
	}
	if r.confirm {
		title = "Liberar ferramentas na conversa?"
	}
	if m.locked() {
		title = "Aguarde · " + title
	}
	lines := []string{accent.Bold(true).Render(ansi.Truncate(chat.Visible(title), w, "…"))}
	if a.Risk {
		lines = append(lines, red.Render(ansi.Truncate("! Ação 1 · confirmação obrigatória", w, "…")))
	}
	type choice struct {
		key, label string
		style      lipgloss.Style
	}
	opts := []choice{}
	switch {
	case a.Sent:
		opts = append(opts, choice{"", "enviando…", dim})
	case r.confirm:
		opts = append(opts, choice{"enter", "Enter liberar", accent}, choice{"back", "⌫ voltar", white})
	case r.changed:
		k := r.count()
		opts = append(opts, choice{"enter", fmt.Sprintf("Enter: %d sim · %d não", k, n-k), green})
	default:
		label := "y permitir"
		if n > 1 {
			label = fmt.Sprintf("y permitir %d", n)
		}
		opts = append(opts, choice{"y", label, green})
		if !a.Risk {
			opts = append(opts, choice{"a", "a conversa…", accent})
		}
		if n > 1 {
			opts = append(opts, choice{"u", "u uma a uma", blue})
		}
	}
	if !a.Sent {
		no := "n negar"
		if n > 1 {
			no += " todas"
		}
		opts = append(opts, choice{"n", no, red})
	}
	opts = append(opts, choice{"esc", "Esc parar", white})
	buttons := []string{""}
	for _, o := range opts {
		face := o.style.Background(lipgloss.Color("#2f3340")).Render(" " + o.label + " ")
		i := len(buttons) - 1
		if lipgloss.Width(buttons[i])+lipgloss.Width(face) > w {
			buttons = append(buttons, "")
			i++
		}
		if o.key != "" {
			b.hit(o.key, face, lipgloss.Width(buttons[i]), i)
		}
		buttons[i] += face + " "
	}
	budget := m.height - 2 - len(lines) - len(buttons) - 1
	side := m.width >= 140 && n > 1 && !r.confirm
	lw, dw := w, w
	list := 0
	if n > 1 && !r.confirm {
		list = min(n, max(1, budget/3))
		if side {
			lw = w / 3
			dw = w - lw - 2
			list = min(n, budget)
		} else if budget < 2 {
			list = 0
		}
	}
	body := m.request(dw)
	b.page = max(1, budget)
	if !side {
		b.page = max(1, budget-list)
	}
	b.page = min(len(body), b.page)
	b.limit = len(body) - b.page
	start := min(r.offset, b.limit)
	detail := body[start : start+b.page]
	height := list + b.page
	if side {
		height = max(list, b.page)
	}
	from := max(0, min(r.at-list/2, n-list))
	for i := 0; i < height; i++ {
		line := ""
		if i < list {
			line = r.row(from+i, lw)
			b.hit(fmt.Sprintf("check:%d", from+i), ansi.Cut(line, 0, 6), 0, len(lines))
			b.hit(fmt.Sprintf("row:%d", from+i), ansi.Cut(line, 6, lw), 6, len(lines))
		}
		if side {
			line += strings.Repeat(" ", max(0, lw-lipgloss.Width(line))) + "│ "
			if i < len(detail) {
				line += detail[i]
			}
		} else if i >= list {
			line = detail[i-list]
		}
		lines = append(lines, line)
	}
	hint := "↑↓ detalhes · PgUp/PgDn"
	if !r.details && !r.confirm {
		hint = "↑↓ lista · Espaço marcar · Tab detalhes"
	} else if n > 1 && !r.confirm {
		hint = "↑↓ detalhes · Tab lista"
	}
	if b.limit > 0 {
		hint = fmt.Sprintf("%d–%d/%d · ", start+1, start+b.page, len(body)) + hint
	}
	lines = append(lines, dim.Render(ansi.Truncate(hint, w, "…")))
	for _, button := range b.buttons {
		if !strings.Contains(button.GetID(), ":") {
			button.Y(button.GetY() + len(lines))
		}
	}
	for _, row := range buttons {
		lines = append(lines, strings.TrimSuffix(row, " "))
	}
	b.text = card.Width(w + 4).Render(strings.Join(lines, "\n"))
	return b
}

func (m *model) approve() *lipgloss.Compositor {
	b := m.reviewLayout()
	window := lipgloss.NewLayer(b.text).ID("janela").Z(1).X(max(0, (m.width-lipgloss.Width(b.text))/2)).Y(max(0, (m.height-lipgloss.Height(b.text))/2)).AddLayers(b.buttons...)
	return lipgloss.NewCompositor(lipgloss.NewLayer(faded.Render(ansi.Strip(m.page()))), window)
}
