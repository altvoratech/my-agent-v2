package main

import (
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/quick"
	xansi "github.com/charmbracelet/x/ansi"
)

const codeBG = "\x1b[48;2;28;29;36m"

var fence = regexp.MustCompile("^(\\s*)(`{3,}|~{3,})\\s*([\\w+#.-]*)[^`]*$")

// panel mostra código em um bloco próprio: fundo, linguagem no alto, cores, e linha comprida
// quebrada em vez de cortada. lang também pode ser um nome de arquivo.
func panel(lang, code string, width int) string {
	code = strings.ReplaceAll(strings.Trim(code, "\n"), "\t", "    ")
	name := lang
	if l := lexers.Get(lang); l != nil {
		name = l.Config().Name
	} else if l := lexers.Match(lang); l != nil {
		name = l.Config().Name
	}
	var b strings.Builder
	if quick.Highlight(&b, code, name, "terminal16m", "tokyonight-night") != nil {
		b.Reset()
		b.WriteString(code) // sem cores, mas inteiro
	}
	lines := strings.Split(strings.TrimRight(lipgloss.Wrap(b.String(), max(1, width-2), ""), "\n"), "\n")
	if name != "" {
		lines = append([]string{dim.Render(strings.ToLower(name))}, lines...)
	}
	for i, line := range lines {
		// Cada cor termina apagando tudo; o fundo volta logo depois.
		line = strings.NewReplacer("\x1b[0m", "\x1b[0m"+codeBG, "\x1b[m", "\x1b[m"+codeBG).Replace(line)
		lines[i] = codeBG + " " + line + strings.Repeat(" ", max(0, width-1-lipgloss.Width(line))) + "\x1b[0m"
	}
	return strings.Join(lines, "\n")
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
	const first = rune(0x100000) // área de uso privado: não aparece em texto comum
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		f := fence.FindStringSubmatch(lines[i])
		if f == nil {
			out = append(out, lines[i])
			continue
		}
		code := []string{}
		for i++; i < len(lines); i++ { // sem fechar, ainda está chegando: vai até o fim
			if end := strings.TrimSpace(lines[i]); len(end) >= len(f[2]) && strings.Trim(end, f[2][:1]) == "" {
				break
			}
			line := lines[i]
			for n := len(f[1]); n > 0 && strings.HasPrefix(line, " "); n-- {
				line = line[1:]
			}
			code = append(code, line)
		}
		out = append(out, f[1]+"```text", f[1]+string(first+rune(len(blocks))), f[1]+"```")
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
		lines[i] = lipgloss.NewStyle().PaddingLeft(left).Render(panel(b.lang, b.code, max(10, width-left)))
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
