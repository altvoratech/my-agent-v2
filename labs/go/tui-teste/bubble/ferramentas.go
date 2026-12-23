package main

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tui-teste/chat"
)

// tasksView é o plano, fixo acima do campo e em até size linhas. Fechado, mostra o que está em
// volta da tarefa em andamento; aberto, os textos inteiros, também das já concluídas.
func tasksView(tasks []chat.Task, width, size int, open bool) string {
	if len(tasks) == 0 {
		return ""
	}
	done, at := 0, -1
	for i, task := range tasks {
		if task.Status == "completed" {
			done++
		} else if at < 0 || task.Status == "in_progress" && tasks[at].Status != "in_progress" {
			at = i
		}
	}
	title := fmt.Sprintf("Tasks · %d/%d", done, len(tasks))
	switch {
	case at < 0 && (!open || size < 2):
		return "  " + green.Render("✓ ") + dim.Render(fit(title, width-4))
	case size < 2:
		return "  " + accent.Render("◉ ") + blue.Render(fit(title+" · "+plain(tasks[at].Content), width-4))
	}
	row := func(task chat.Task) []string {
		mark, style := dim.Render("○"), white
		switch {
		case task.Status == "completed":
			mark, style = green.Render("✓"), dim
		case task.Status == "in_progress":
			mark = accent.Render("◉")
		case task.Blocked != "":
			mark = red.Render("⊘")
		}
		text := plain(task.Content)
		if task.Blocked != "" && task.Status != "completed" {
			text += " · " + plain(task.Blocked)
		}
		room := max(2, width-6)
		if !open {
			return []string{"    " + mark + " " + style.Render(fit(text, room))}
		}
		lines := strings.Split(ansi.Wrap(text, room, ""), "\n")
		for i, line := range lines {
			lines[i] = "      " + style.Render(line)
		}
		lines[0] = "    " + mark + " " + style.Render(strings.Split(ansi.Wrap(text, room, ""), "\n")[0])
		return lines
	}
	var rows []string
	from, focus := 0, 0
	for i, task := range tasks {
		if i == at {
			focus = len(rows)
		}
		rows = append(rows, row(task)...)
	}
	if room := size - 1; len(rows) > room {
		room-- // a última linha conta o que ficou de fora
		from = max(0, min(focus-1, len(rows)-room))
		if room < 2 {
			from = min(focus, len(rows)-room)
		}
		rows = append(rows[from:from+room:from+room], dim.Render(fmt.Sprintf("      … %d more", len(rows)-room)))
	}
	return strings.Join(append([]string{"  " + blue.Render(fit(title, width-2))}, rows...), "\n")
}

// tasks escolhe quanto do plano cabe nesta tela.
func (m *model) tasks() string {
	size, open := 6, m.state.Opened(tasksID)
	if open {
		size = max(6, m.height/3)
	}
	if m.height < roomy {
		size = 1
	}
	return tasksView(m.state.Tasks, m.width, size, open)
}

const tasksID = "tasks"

// tester_tool informa o comando, sem resultado individual.
func (m *model) tester(list []chat.Message, put func(string, string)) {
	id := "group:" + list[0].ID
	if len(list) > 1 {
		open := m.state.Opened(id)
		put(blue.Render(fmt.Sprintf("  %s Tester · %d commands", map[bool]string{true: "−", false: "+"}[open], len(list))), id)
		if !open {
			return
		}
	}
	for _, x := range list {
		if m.state.Opened(x.ID) {
			put(accent.Render("    − $ ")+dim.Render("command"), x.ID)
			put(lipgloss.NewStyle().PaddingLeft(4).Render(m.panel(command, x.Text, m.width-6)), "")
		} else {
			text, _, more := strings.Cut(x.Text, "\n")
			room := max(1, m.width-10)
			_, painted := highlight(command, fit(tabs(text), room)) // corta antes: a cor sai na linha certa
			if more && lipgloss.Width(text) <= room {
				painted += dim.Render(" …")
			}
			put(accent.Render("    + $ ")+painted, x.ID)
		}
	}
}

// toolDetail é o cartão da ferramenta aberta: comando ou arquivo, depois resultado ou erro.
// Com titled, o comando já está inteiro no título.
func (m *model) toolDetail(t *chat.Tool, width int, titled bool) string {
	var parts []string
	add := func(lang, code string) {
		first := 1
		switch lang {
		case "output", "matches", "error": // número aqui não quer dizer nada
			first = 0
		case t.Target:
			first = max(1, t.From)
		}
		rows := strings.Split(m.panelFrom(lang, code, width, first), "\n")
		if len(parts) > 0 { // um cartão só: a margem não se repete entre as partes
			rows = rows[1:]
		}
		parts = append(parts, rows...)
	}
	if t.Command != "" && !titled {
		add(command, t.Command)
	}
	if t.Preview != "" {
		add(t.Lang, t.Preview)
	}
	if t.Stopped || t.Output == "" && t.Error == "" {
		return strings.Join(append(parts, dim.Width(width).Render(t.Detail())), "\n")
	}
	if t.Output != "" && t.Output != t.Error {
		lang, output := "output", t.Output
		switch t.Name {
		case "Read":
			lang = t.Target
			if at := strings.LastIndex(output, "\n\n["); at >= 0 && t.More > 0 { // recado do pi ao modelo; o título já diz
				output = output[:at]
			}
		case "Grep":
			lang = "matches"
		}
		add(lang, strings.TrimRight(output, "\n"))
		if why := t.Partial(); why != "" {
			parts = append(parts, accent.Render(fit("… "+why, width)))
		}
	}
	if t.Error != "" {
		add("error", t.Error)
	}
	return strings.Join(parts, "\n")
}

// Como no pi: de um comando importa o fim; do resto, o começo.
const (
	tailLines = 5
	headLines = 10
)

// preview é o que se vê de uma ferramenta sem abri-la; vazio se o título já diz tudo.
func preview(t *chat.Tool, width int) string {
	var shown []string
	style, note, hidden := dim, "", 0
	output, total := t.Output, t.Lines
	if body, ok := strings.CutSuffix(output, t.Error); ok && t.Error != "" && strings.TrimSpace(body) != "" {
		output = strings.TrimRight(body, "\n") // o motivo sai em vermelho, no fim
		total -= strings.Count(t.Output[len(output):], "\n")
	}
	switch {
	case t.Running:
		return ""
	case t.OK && (t.Name == "Read" || t.Name == "Grep" || t.Name == "Glob" || t.Name == "LS"):
		return ""
	case t.OK && t.Preview != "":
		shown, hidden = head(t.Preview, headLines)
		note = "more"
	case t.Name == "Bash":
		shown, hidden = tail(output, tailLines)
		note = "earlier"
	default:
		shown, hidden = head(output, headLines)
		note = "more"
	}
	if t.Cut || t.Lines > 0 && t.Preview == "" { // o trecho não sabe o total
		hidden = max(0, total-len(shown))
	}
	if !t.OK && t.Output == t.Error {
		style = red
	}
	var out []string
	for _, line := range shown {
		text := style.Render(fit(tabs(chat.Visible(line)), width))
		if t.Lang == "diff" && t.OK {
			_, text = highlight("diff", fit(tabs(line), width))
			if !strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "-") {
				text = dim.Render(text)
			}
		}
		out = append(out, text)
	}
	if hidden > 0 {
		word := "lines"
		if hidden == 1 {
			word = "line"
		}
		more := faded.Render(fit(fmt.Sprintf("… %d %s %s (click to expand)", hidden, note, word), width))
		if note == "earlier" {
			out = append([]string{more}, out...)
		} else {
			out = append(out, more)
		}
	}
	if t.Error != "" && !t.Stopped && !strings.Contains(strings.Join(shown, "\n"), t.Error) {
		out = append(out, red.Render(fit(plain(t.Error), width)))
	}
	for i := range out {
		out[i] = faded.Render("│ ") + out[i]
	}
	return strings.Join(out, "\n")
}

// head devolve as primeiras n linhas e quantas ficaram depois.
func head(s string, n int) ([]string, int) {
	if s = strings.TrimRight(s, "\n"); s == "" {
		return nil, 0
	}
	lines := strings.SplitN(s, "\n", n+1)
	if len(lines) <= n {
		return lines, 0
	}
	return lines[:n], strings.Count(lines[n], "\n") + 1
}

// tail devolve as últimas n linhas e quantas ficaram antes, sem separar a saída inteira.
func tail(s string, n int) ([]string, int) {
	if s = strings.TrimRight(s, "\n"); s == "" {
		return nil, 0
	}
	at := len(s)
	for range n {
		if at = strings.LastIndexByte(s[:at], '\n'); at < 0 {
			return strings.Split(s, "\n"), 0
		}
	}
	return strings.Split(s[at+1:], "\n"), strings.Count(s[:at], "\n") + 1
}
