package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/quick"
	xansi "github.com/charmbracelet/x/ansi"
	"tui-teste/chat"
)

const codeBG = "\x1b[48;2;28;29;36m"

// command é a linguagem de um comando: cores de bash, com "$" no lugar do nome.
const command = "$"

var fence = regexp.MustCompile("^(\\s*)(`{3,}|~{3,})\\s*([\\w+#.-]*)[^`]*$")

// panel mostra código em um bloco próprio: fundo, linguagem no alto, cores, e linha comprida
// quebrada em vez de cortada. lang também pode ser um nome de arquivo.
func (m *model) panel(lang, code string, width int) string { return m.panelFrom(lang, code, width, 1) }

// panelFrom numera a partir de first; 0 é sem números.
func (m *model) panelFrom(lang, code string, width, first int) string {
	if m.hideNumbers {
		first = 0
	}
	key := panelKey{lang, code, width, first}
	if hit, ok := m.panels[key]; ok {
		return hit
	}
	out := renderPanel(lang, code, width, first)
	// Limita também o que fica retido de respostas ainda chegando.
	cost := len(code) + len(lang) + len(out)
	if cost <= 512<<10 {
		if m.panels == nil || m.panelBytes+cost > 2<<20 || len(m.panels) >= 128 {
			m.panels = make(map[panelKey]string)
			m.panelBytes = 0
		}
		m.panels[key] = out
		m.panelBytes += cost
	}
	return out
}

type panelKey struct {
	lang, code   string
	width, first int
}

func tabs(s string) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		var b strings.Builder
		parts := strings.Split(line, "\t")
		for j, part := range parts {
			if j > 0 {
				b.WriteString(strings.Repeat(" ", 4-lipgloss.Width(parts[j-1])%4))
			}
			b.WriteString(part)
		}
		lines[i] = b.String()
	}
	return strings.Join(lines, "\n")
}

func highlight(lang, code string) (string, string) {
	name := filepath.Base(lang)
	if lang == command {
		_, painted := highlight("bash", code)
		return "", painted
	}
	switch strings.ToLower(name) {
	case "", ".", "text", "plaintext", "console", "output", "matches", "error":
		if name == "." {
			name = ""
		}
		return name, code
	case "sh", "shell":
		name = "bash"
	case "patch", "diff":
		lines := strings.Split(code, "\n")
		for i, line := range lines {
			switch {
			case strings.HasPrefix(line, "+"):
				lines[i] = green.Render(line)
			case strings.HasPrefix(line, "-"):
				lines[i] = red.Render(line)
			case strings.HasPrefix(line, "@@"):
				lines[i] = blue.Render(line)
			}
		}
		return "diff", strings.Join(lines, "\n")
	}
	l := lexers.Get(name)
	if l == nil {
		l = lexers.Match(name)
	}
	if l == nil {
		return name, code
	}
	name = l.Config().Name
	var b strings.Builder
	if err := quick.Highlight(&b, code, name, "terminal16m", "tokyonight-night"); err != nil || xansi.Strip(b.String()) != code {
		return name, code
	}
	return strings.ToLower(name), b.String()
}

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")
var restoreBG = strings.NewReplacer("\x1b[0m", "\x1b[0m"+codeBG, "\x1b[m", "\x1b[m"+codeBG)

func renderPanel(lang, code string, width, first int) string {
	width = max(1, width)
	name, painted := highlight(chat.Visible(lang), tabs(chat.Visible(code)))
	raw := strings.Split(painted, "\n")
	digits := len(strconv.Itoa(first + len(raw) - 1))
	numbered := first > 0 && lang != command && len(raw) > 1 && width >= digits+14
	pad := 2 // margem dos dois lados
	if width < 12 {
		pad = 0
	}
	gutter := pad
	switch {
	case numbered:
		gutter = digits + 2
	case lang == command:
		gutter = pad + 2
	}
	room := max(2, width-gutter-pad)
	var rows []string
	add := func(s string) {
		if lipgloss.Width(s) > width {
			s = xansi.Truncate(s, width, "")
		}
		rows = append(rows, codeBG+restoreBG.Replace(s)+strings.Repeat(" ", max(0, width-lipgloss.Width(s)))+"\x1b[0m")
	}
	add("")
	if name != "" {
		style := blue
		if name == "error" {
			style = red
		}
		add(strings.Repeat(" ", pad) + style.Render(fit(name, width-2*pad)))
	}
	// Cada linha deve poder ser exibida isoladamente, inclusive após rolagem.
	active := ""
	for i, line := range raw {
		for j, part := range strings.Split(xansi.Hardwrap(line, room, true), "\n") {
			label := ""
			switch {
			case j > 0:
				label = "↳"
			case numbered:
				label = strconv.Itoa(first + i)
			case lang == command && i == 0:
				label = command
			}
			prefix := ""
			if gutter > 0 {
				prefix = fmt.Sprintf("%*s ", gutter-1, label)
			}
			add(dim.Render(prefix) + active + part)
			for _, seq := range sgr.FindAllString(part, -1) {
				if seq == "\x1b[0m" || seq == "\x1b[m" {
					active = ""
				} else {
					active += seq
				}
			}
		}
	}
	add("")
	return strings.Join(rows, "\n")
}

var item = regexp.MustCompile(`^\s*([-*+]|\d+[.)])\s+`)

// joinItems tira a linha vazia entre parágrafos do mesmo item de lista: com ela, o Glamour cola
// um parágrafo no outro ("rode:depois"); sem ela, cada um fica na sua linha.
func joinItems(lines []string) []string {
	out, inside := []string{}, -1 // coluna do texto do item atual; -1 fora de lista
	for i, line := range lines {
		text := strings.TrimLeft(line, " ")
		if mark := item.FindString(line); mark != "" {
			inside = len(mark)
		} else if text != "" && text == line {
			inside = -1
		}
		if text == "" && inside >= 0 && i+1 < len(lines) && len(out) > 0 {
			next := strings.TrimLeft(lines[i+1], " ")
			left := len(lines[i+1]) - len(next)
			table := strings.HasPrefix(next, "|") || strings.HasPrefix(strings.TrimSpace(out[len(out)-1]), "|")
			if next != "" && left >= 2 && left < inside+4 && !table && !strings.HasPrefix(next, ">") && item.FindString(lines[i+1]) == "" {
				continue
			}
		}
		out = append(out, line)
	}
	return out
}

// markdown troca cada bloco de código por uma marca, deixa o Glamour fazer o texto e põe os
// painéis no lugar das marcas, no recuo em que elas ficaram.
func (m *model) markdown(text string, width int) string {
	if m.md == nil {
		return text // se o Markdown falhar, sai o texto puro
	}
	type block struct{ lang, code string }
	blocks, out := []block{}, []string{}
	first := rune(0x100000)
	// O próprio documento pode conter caracteres da área de uso privado.
	for _, r := range text {
		if r >= first {
			first = r + 1
		}
	}
	lines := strings.Split(text, "\n")
	if first+rune(len(lines)) > 0x10ffff {
		if pretty, err := m.md.Render(text); err == nil {
			return strings.Trim(pretty, "\n")
		}
		return text
	}
	for i := 0; i < len(lines); i++ {
		source := lines[i]
		for strings.HasPrefix(source, ">") {
			source = strings.TrimPrefix(source[1:], " ")
		}
		quote := lines[i][:len(lines[i])-len(source)]
		f := fence.FindStringSubmatch(source)
		if f == nil {
			out = append(out, lines[i])
			continue
		}
		code := []string{}
		for i++; i < len(lines); i++ { // sem fechar, ainda está chegando: vai até o fim
			line, ok := strings.CutPrefix(lines[i], quote)
			if !ok && strings.TrimSpace(lines[i]) == strings.TrimSpace(quote) {
				code = append(code, "")
				continue
			}
			if !ok {
				i--
				break
			}
			if end := strings.TrimSpace(line); len(end) >= len(f[2]) && strings.Trim(end, f[2][:1]) == "" {
				break
			}
			for n := len(f[1]); n > 0 && strings.HasPrefix(line, " "); n-- {
				line = line[1:]
			}
			code = append(code, line)
		}
		prefix := quote + f[1]
		out = append(out, prefix+"```text", prefix+string(first+rune(len(blocks))), prefix+"```")
		blocks = append(blocks, block{f[3], strings.Join(code, "\n")})
	}
	pretty, err := m.md.Render(strings.Join(joinItems(out), "\n"))
	if err != nil {
		return text
	}
	lines, found := strings.Split(strings.Trim(pretty, "\n"), "\n"), 0
	for i, line := range lines {
		plain := xansi.Strip(line)
		at := strings.IndexFunc(plain, func(r rune) bool { return r >= first && r < first+rune(len(blocks)) })
		if at < 0 {
			continue
		}
		b := blocks[[]rune(plain[at:])[0]-first]
		left := lipgloss.Width(plain[:at])
		left = min(left, max(0, width-6))
		lines[i] = lipgloss.NewStyle().PaddingLeft(left).Render(m.panel(b.lang, b.code, max(1, width-left)))
		found++
	}
	if found < len(blocks) { // alguma marca se perdeu: melhor o desenho padrão que sumir com código
		if pretty, err = m.md.Render(text); err != nil {
			return text
		}
		return strings.Trim(pretty, "\n")
	}
	return strings.Join(lines, "\n")
}
