package main

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tui-teste/chat"
)

// window é a única janela da tela: seletores, aprovação e perguntas só dizem o que vai dentro.
type window struct {
	Title, Meta string   // Meta fica à direita do título: "1 of 3"
	Head        []string // sempre à vista, acima do corpo
	Body        []string // rola quando não cabe
	Offset      int      // primeira linha do corpo à vista
	Hint        string   // ajuda que não é uma tecla de decisão
	Keys        []key
	Tone        color.Color
	// Áreas de clique dentro de Head e de Body, contadas a partir da primeira linha de cada um.
	HeadZones, BodyZones []zone
}

type key struct {
	ID, Key, Label string
	Off            bool // ainda não responde
}

// zone é uma área que responde ao clique, na posição que ocupa dentro da janela.
type zone struct {
	ID      string
	X, Y, W int
}

const (
	frame   = 6 // borda e margem interna, dos dois lados
	leftPad = 3 // borda e margem da esquerda
)

// windowWidth ajusta a janela ao conteúdo. Em tela estreita ela usa a largura toda.
func windowWidth(screen, natural, limit int) int {
	if screen < 60 {
		return screen
	}
	return min(max(48, natural+frame), limit, screen-4)
}

// plain deixa um texto de fora em uma linha, sem códigos de terminal.
func plain(s string) string {
	return strings.NewReplacer("\n", " ", "\t", " ").Replace(chat.Visible(s))
}

func fit(s string, width int) string { return ansi.Truncate(s, max(0, width), "…") }

func (k key) face() string {
	name, label := accent.Bold(true), white
	if k.Off {
		name, label = dim, dim
	}
	bg := lipgloss.NewStyle().Background(keyBG)
	if k.Key == "" {
		return bg.Render(" ") + label.Background(keyBG).Render(k.Label+" ")
	}
	return bg.Render(" ") + name.Background(keyBG).Render(k.Key) + label.Background(keyBG).Render(" "+k.Label+" ")
}

// buttons distribui as teclas em quantas linhas forem precisas.
func (w window) buttons(inner int) (rows []string, zones []zone) {
	for _, k := range w.Keys {
		face := fit(k.face(), inner)
		size := lipgloss.Width(face)
		if n := len(rows); n == 0 || lipgloss.Width(rows[n-1])+1+size > inner {
			rows = append(rows, "")
		} else {
			rows[n-1] += " "
		}
		n := len(rows) - 1
		if k.ID != "" {
			zones = append(zones, zone{k.ID, lipgloss.Width(rows[n]), n, size})
		}
		rows[n] += face
	}
	return rows, zones
}

// natural é a largura que deixa o conteúdo e as teclas sem quebrar.
func (w window) natural(content int) int {
	size := -1
	for _, k := range w.Keys {
		size += lipgloss.Width(k.face()) + 1
	}
	return max(content, size)
}

// page diz quantas linhas do corpo cabem e até onde ele rola.
func (w window) page(width, height int) (page, limit int) {
	rows, _ := w.buttons(width - frame)
	page = height - 2 - 1 - len(w.Head) - len(rows) - 1 // borda, título e a linha da dica
	if height >= roomy {
		page--
		if len(w.Head) > 0 {
			page--
		}
	}
	if height >= airy && (w.Hint != "" || len(w.Body) > page) {
		page -= 2
	}
	page = min(max(1, page), len(w.Body))
	return page, len(w.Body) - page
}

func (w window) render(width, height int) (string, []zone) {
	inner := max(1, width-frame)
	page, limit := w.page(width, height)
	from := max(0, min(w.Offset, limit))
	tone := w.Tone
	if tone == nil {
		tone = accent.GetForeground()
	}
	meta := fit(plain(w.Meta), inner/2)
	title := fit(plain(w.Title), inner-lipgloss.Width(meta)-1)
	lines := []string{lipgloss.NewStyle().Foreground(tone).Bold(true).Render(title) + strings.Repeat(" ", max(0, inner-lipgloss.Width(title)-lipgloss.Width(meta))) + dim.Render(meta)}
	blank := func() {
		if height >= roomy {
			lines = append(lines, "")
		}
	}
	blank()
	var zones []zone
	move := func(list []zone, skip, size int) {
		for _, z := range list {
			if z.Y >= skip && z.Y < skip+size {
				zones = append(zones, zone{z.ID, z.X + leftPad, z.Y - skip + len(lines) + 1, min(z.W, inner-z.X)})
			}
		}
	}
	if len(w.Head) > 0 {
		move(w.HeadZones, 0, len(w.Head))
		lines = append(lines, w.Head...)
		blank()
	}
	move(w.BodyZones, from, page)
	lines = append(lines, w.Body[from:from+page]...)
	hint := w.Hint
	if limit > 0 {
		hint = strings.TrimSuffix(fmt.Sprintf("Lines %d–%d of %d · PgUp/PgDn · %s", from+1, from+page, len(w.Body), hint), " · ")
	}
	rows, keys := w.buttons(inner)
	if hint != "" && height >= airy {
		lines = append(lines, "")
	}
	lines = append(lines, dim.Render(fit(hint, inner)))
	if hint != "" && height >= airy {
		lines = append(lines, "")
	}
	move(keys, 0, len(rows))
	lines = append(lines, rows...)
	for i, line := range lines {
		lines[i] = fit(line, inner)
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(tone).Padding(0, 2).Width(width)
	return box.Render(strings.Join(lines, "\n")), zones
}

// overlay é a janela no lugar em que aparece na tela.
type overlay struct {
	text        string
	x, y        int
	zones       []zone
	page, limit int // quanto do corpo cabe e até onde rola
}

func (m *model) place(w window, natural, limit int) overlay {
	width := windowWidth(m.width, natural, limit)
	o := overlay{}
	o.page, o.limit = w.page(width, m.height)
	o.text, o.zones = w.render(width, m.height)
	o.x, o.y = max(0, (m.width-lipgloss.Width(o.text))/2), max(0, (m.height-lipgloss.Height(o.text))/2)
	return o
}

// hit devolve o que foi clicado: a área, "window" no resto da janela, vazio fora dela.
func (o overlay) hit(x, y int) string {
	x, y = x-o.x, y-o.y
	for _, z := range o.zones {
		if y == z.Y && x >= z.X && x < z.X+z.W {
			return z.ID
		}
	}
	if x >= 0 && y >= 0 && x < lipgloss.Width(o.text) && y < lipgloss.Height(o.text) {
		return "window"
	}
	return ""
}

// over põe a janela por cima da conversa, que fica apagada.
func (m *model) over(o overlay) string {
	page := lipgloss.NewLayer(faded.Render(ansi.Strip(m.page())))
	return lipgloss.NewCompositor(page, lipgloss.NewLayer(o.text).Z(1).X(o.x).Y(o.y)).Render()
}
