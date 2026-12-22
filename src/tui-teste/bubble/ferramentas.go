package main

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tui-teste/chat"
)

func planView(tasks []chat.Task, width int) string {
	done := 0
	lines := []string{""}
	for _, task := range tasks {
		mark := dim.Render("○")
		switch task.Status {
		case "completed":
			done++
			mark = green.Render("✓")
		case "in_progress":
			mark = accent.Render("◉")
		}
		lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Top, "    "+mark+" ", white.Width(max(1, width-6)).Render(task.Content)))
	}
	lines[0] = blue.Render(fmt.Sprintf("  Plano · %d/%d", done, len(tasks)))
	return strings.Join(lines, "\n")
}

// tester_tool informa o comando, sem resultado individual.
func (m *model) tester(list []chat.Message, put func(string, string)) {
	id := "group:" + list[0].ID
	if len(list) > 1 {
		open := m.state.Opened(id)
		put(blue.Render(fmt.Sprintf("  %s Tester · %d comandos", map[bool]string{true: "−", false: "+"}[open], len(list))), id)
		if !open {
			return
		}
	}
	for _, x := range list {
		if m.state.Opened(x.ID) {
			put(accent.Render("    − $ comando"), x.ID)
			put(lipgloss.NewStyle().PaddingLeft(4).Render(m.panel("bash", x.Text, m.width-4)), "")
		} else {
			text, _, more := strings.Cut(x.Text, "\n")
			if more {
				text += " …"
			}
			put(accent.Render("    + $ ")+white.Render(ansi.Truncate(tabs(text), max(1, m.width-8), "…")), x.ID)
		}
	}
}

func (m *model) toolDetail(t *chat.Tool, width int) string {
	var lines []string
	if t.Command != "" {
		lines = append(lines, m.panel("bash", t.Command, width))
	}
	if t.Preview != "" {
		lines = append(lines, m.panel(t.Lang, t.Preview, width))
	}
	switch {
	case t.Stopped || t.Output == "" && t.Error == "":
		lines = append(lines, dim.Width(width).Render(t.Detail()))
	default:
		if t.Output != "" && t.Output != t.Error {
			lang := "saída"
			switch t.Name {
			case "Read":
				lang = t.Target
			case "Grep":
				lang = "correspondências"
			}
			lines = append(lines, m.panel(lang, t.Output, width))
		}
		if t.Error != "" {
			lines = append(lines, red.Render("Erro"), m.panel("", t.Error, width))
		}
	}
	return strings.Join(lines, "\n")
}
