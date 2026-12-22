package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"tui-teste/chat"
)

// gutterRoom é o que o painel de código usa além do texto: margens e números.
const gutterRoom = 8

type review struct {
	items                     []chat.Show
	tools                     []string
	selected                  []bool
	at, offset                int
	details, changed, confirm bool
	natural                   int // largura que o conteúdo pede; não muda ao andar na lista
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
	for _, v := range r.items {
		r.natural = max(r.natural, lipgloss.Width(v.Head), lipgloss.Width(tabs(v.Code))+gutterRoom, 0)
		for _, x := range v.Params {
			r.natural = max(r.natural, lipgloss.Width(x.Name)+2+lipgloss.Width(tabs(x.Value)))
		}
	}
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
		layout := m.approval()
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

// request é o corpo da janela: o pedido inteiro, sem cortes.
func (m *model) request(width int) []string {
	r := m.review
	if r.confirm {
		text := "Allow for this conversation: " + chat.Visible(strings.Join(r.tools, ", ")) + ".\nThis also covers other arguments. The policy may still ask again. Use /revoke to undo."
		return strings.Split(white.Width(width).Render(text), "\n")
	}
	v := r.items[r.at]
	var parts []string
	if v.Head != "" {
		parts = append(parts, white.Width(width).Render(tabs(v.Head)))
	}
	if v.Code != "" {
		lang := v.Lang
		if v.Kind == chat.Run {
			lang = command
		}
		code := m.panel(lang, v.Code, width)
		if rows := strings.Split(code, "\n"); m.height < roomy && len(rows) > 2 { // tela baixa: sem margem
			code = strings.Join(rows[1:len(rows)-1], "\n")
		}
		parts = append(parts, code)
	}
	if len(v.Params) > 0 && len(parts) > 0 && m.height >= roomy {
		parts = append(parts, "")
	}
	for _, x := range v.Params {
		name := fit(x.Name, width/2) + "  "
		value := white.Width(max(1, width-lipgloss.Width(name))).Render(tabs(x.Value))
		parts = append(parts, lipgloss.JoinHorizontal(lipgloss.Top, dim.Render(name), value))
	}
	return strings.Split(strings.Join(parts, "\n"), "\n")
}

func (r review) row(i, width int) string {
	v := r.items[i]
	name, style := v.Title, white
	switch v.Kind {
	case chat.Run:
		name, style = "$ Run", accent
	case chat.Read:
		name, style = "R Read", blue
	case chat.Edit:
		name, style = "± Edit", violet
	case chat.Write:
		name, style = "W Write", orange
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
	return fit(mark+check+style.Render(plain(name))+" "+plain(target), width)
}

// approval monta a janela. A mesma geometria serve para o desenho, o clique e a paginação.
func (m *model) approval() overlay {
	a, r := m.state.Approval, m.review
	if m.width < 32 || m.height < 11 || len(r.items) == 0 {
		return overlay{text: fit("Enlarge the terminal · Esc to stop", max(1, m.width))}
	}
	n := len(r.items)
	w := window{Title: r.items[r.at].Title, Offset: r.offset, Keys: r.keys(a, m.locked())}
	if r.confirm {
		w.Title = "Allow tools for this conversation?"
	} else if n > 1 {
		w.Meta = fmt.Sprintf("%d of %d", r.at+1, n)
	}
	if a.Risk {
		w.Tone = red.GetForeground()
		w.Head = append(w.Head, red.Render("! The policy requires your confirmation"))
		if n > 1 {
			w.Head[0] = red.Render("! The policy requires your confirmation for action 1")
		}
	}
	if n == 1 || r.confirm {
		natural := w.natural(r.natural)
		w.Body = m.request(windowWidth(m.width, natural, windowLimit) - frame)
		return m.place(w, natural, windowLimit)
	}
	w.Hint = "Space select · Tab details"
	if r.details {
		w.Hint = "Tab list"
	}
	if m.width < 140 {
		natural := w.natural(max(r.natural, 60))
		inner := windowWidth(m.width, natural, windowLimit) - frame
		w.Body = m.request(inner)
		page, _ := window{Body: make([]string, m.height), Head: w.Head, Keys: w.Keys, Hint: w.Hint}.page(inner+frame, m.height)
		if page > 1 {
			rows, zones := r.list(min(n, max(1, page/3)), inner, len(w.Head))
			w.Head, w.HeadZones = append(w.Head, rows...), zones
		}
		return m.place(w, natural, windowLimit)
	}
	// Tela larga: a lista fica ao lado. O corpo já vai cortado, porque só a prévia rola.
	inner := m.width - 4 - frame
	left := inner / 3
	body := m.request(inner - left - 3)
	page, _ := window{Body: make([]string, m.height), Head: w.Head, Keys: w.Keys, Hint: w.Hint}.page(inner+frame, m.height)
	rows, zones := r.list(min(n, page), left, 0)
	show := min(len(body), page)
	from := max(0, min(r.offset, len(body)-show))
	if show < len(body) {
		w.Hint = fmt.Sprintf("Lines %d–%d of %d · PgUp/PgDn · %s", from+1, from+show, len(body), w.Hint)
	}
	for i := 0; i < max(len(rows), show); i++ {
		line := strings.Repeat(" ", left)
		if i < len(rows) {
			line = rows[i] + strings.Repeat(" ", max(0, left-lipgloss.Width(rows[i])))
		}
		line += faded.Render(" │ ")
		if i < show {
			line += body[from+i]
		}
		w.Body = append(w.Body, line)
	}
	w.Offset, w.BodyZones = 0, zones
	o := m.place(w, inner, m.width)
	o.page, o.limit = show, len(body)-show
	return o
}

// list são as linhas da leva em volta da escolhida, com a caixa e o nome clicáveis.
func (r review) list(size, width, top int) (rows []string, zones []zone) {
	from := max(0, min(r.at-size/2, len(r.items)-size))
	for i := from; i < from+size; i++ {
		zones = append(zones, zone{fmt.Sprintf("check:%d", i), 0, top + i - from, 6}, zone{fmt.Sprintf("row:%d", i), 6, top + i - from, width - 6})
		rows = append(rows, r.row(i, width))
	}
	return rows, zones
}

func (r review) keys(a *chat.Approval, locked bool) []key {
	n, k := len(r.items), r.count()
	all := ""
	if n > 1 {
		all = " all"
	}
	var out []key
	switch {
	case a.Sent:
		return []key{{Label: "Sending…", Off: true}, {ID: "esc", Key: "Esc", Label: "Stop"}}
	case r.confirm:
		out = []key{{ID: "enter", Key: "Enter", Label: "Allow"}, {ID: "back", Key: "⌫", Label: "Back"}}
	case r.changed:
		out = []key{{ID: "enter", Key: "Enter", Label: fmt.Sprintf("Allow %d, deny %d", k, n-k)}}
	default:
		out = []key{{ID: "y", Key: "y", Label: "Allow"}}
		if n > 1 {
			out[0].Label = fmt.Sprintf("Allow %d actions", n)
		}
		if !a.Risk {
			out = append(out, key{ID: "a", Key: "a", Label: "Always allow…"})
		}
		if n > 1 {
			out = append(out, key{ID: "u", Key: "u", Label: "One by one"})
		}
	}
	out = append(out, key{ID: "n", Key: "n", Label: "Deny" + all})
	for i := range out { // apagadas durante a proteção contra tecla acidental
		out[i].Off = locked
	}
	return append(out, key{ID: "esc", Key: "Esc", Label: "Stop"})
}
