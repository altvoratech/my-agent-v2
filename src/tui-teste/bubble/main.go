// Tela de teste com Bubble Tea, Bubbles, Lip Gloss e Glamour.
package main

import (
	"context"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"tui-teste/chat"
)

var (
	dim    = lipgloss.NewStyle().Foreground(lipgloss.Color("#7a7f94"))
	faded  = lipgloss.NewStyle().Foreground(lipgloss.Color("#4a4e5e"))
	accent = lipgloss.NewStyle().Foreground(lipgloss.Color("#fbbf24"))
	green  = lipgloss.NewStyle().Foreground(lipgloss.Color("#86efac"))
	red    = lipgloss.NewStyle().Foreground(lipgloss.Color("#f87171"))
	blue   = lipgloss.NewStyle().Foreground(lipgloss.Color("#7dd3fc"))
	white  = lipgloss.NewStyle().Foreground(lipgloss.Color("#d5d9e6"))
	field  = lipgloss.Color("#212228") // fundo do campo de texto
	user   = lipgloss.NewStyle().Border(lipgloss.ThickBorder(), false, false, false, true).BorderForeground(blue.GetForeground()).Background(lipgloss.Color("#18191e")).Padding(1)
	card   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#fbbf24")).Padding(0, 1)
)

type (
	received chat.Event
	redraw   struct{}
	scrolled struct{}
)

type hit struct {
	from, to int
	id       string
}

type model struct {
	chat   *chat.Client
	state  chat.State
	view   viewport.Model
	input  textarea.Model
	filter textinput.Model // busca do seletor de modelo
	hits   []hit           // linhas da conversa que abrem uma ferramenta
	spin   spinner.Model
	md     *glamour.TermRenderer
	done   map[string]string // Markdown já pronto: só a resposta em curso é refeita
	width  int
	height int
	drawn  bool      // já há um redesenho marcado
	wheel  int       // giros da roda que ainda não foram para a tela
	turned bool      // já há uma rolagem marcada
	shown  *string   // última tela desenhada
	typed  time.Time // última letra no campo
	esc    time.Time // primeiro Esc; o segundo, logo depois, para a resposta
	peek   int       // rolagem dentro da janela de aprovação
}

func (m model) Init() tea.Cmd { return tea.Batch(m.next(), m.spin.Tick) }

func (m model) next() tea.Cmd {
	return func() tea.Msg { return received(<-m.chat.Events) }
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height, m.done = msg.Width, msg.Height, map[string]string{}
		style := styles.TokyoNightStyleConfig
		none := uint(0)
		style.Document.Margin, style.Document.BlockPrefix, style.Document.BlockSuffix = &none, "", ""
		style.H2.Prefix, style.H3.Prefix, style.H4.Prefix = "", "", ""
		style.CodeBlock.Margin = &none
		m.md, _ = glamour.NewTermRenderer(glamour.WithStyles(style), glamour.WithWordWrap(m.width-6), glamour.WithHyperlinkMode(ansi.HyperlinkModeInline)) // com erro fica nil, e a resposta sai sem cores
		m.input.SetWidth(m.width - 3)
		m.layout()
	case received:
		before := m.state.Approval
		msg(&m.state)
		if m.state.Approval != before {
			m.peek = 0
		}
		if text, ok := m.state.TakeDraft(m.input.Value()); ok {
			m.input.SetValue(text)
		}
		if !m.drawn { // junta os pedaços que chegam colados
			m.drawn = true
			cmd = tea.Tick(40*time.Millisecond, func(time.Time) tea.Msg { return redraw{} })
		}
		return m, tea.Batch(cmd, m.next())
	case redraw:
		m.drawn = false
		m.layout()
	case scrolled:
		m.turned = m.wheel != 0
		if m.turned { // vieram mais giros: rola tudo de uma vez
			cmd = m.scroll()
		}
		return m, cmd
	case spinner.TickMsg:
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case tea.MouseClickMsg:
		if msg.Button == tea.MouseLeft {
			return m.click(msg.X, msg.Y)
		}
		return m, nil
	case tea.MouseWheelMsg:
		if m.state.Picking {
			m.chat.Move(&m.state, m.query(), map[bool]int{true: -1, false: 1}[msg.Button == tea.MouseWheelUp])
			return m, nil
		}
		if m.state.Approval.Open() {
			m.peek += map[bool]int{true: -1, false: 1}[msg.Button == tea.MouseWheelUp]
			m.approve() // segura a rolagem nos limites
			return m, nil
		}
		m.wheel += map[bool]int{true: -3, false: 3}[msg.Button == tea.MouseWheelUp]
		if !m.turned {
			m.turned = true
			cmd = m.scroll()
		}
		return m, cmd
	case tea.KeyPressMsg:
		if a := m.state.Approval; a.Open() && !m.state.Picking && msg.String() != "ctrl+c" {
			switch {
			case time.Since(m.typed) < grace: // a janela abriu no meio de uma frase: segue no campo
			case time.Since(a.Shown) < grace:
				return m, nil
			default:
				return m.answer(msg.String()), nil
			}
		}
		open := len(m.menu()) > 0
		switch key := msg.String(); key {
		case "up", "down":
			if open {
				m.chat.Move(&m.state, m.query(), map[string]int{"up": -1, "down": 1}[key])
				return m, nil
			}
		case "tab":
			if m.state.Picking {
				return m, nil
			}
			m.input.SetValue(m.chat.Complete(&m.state, m.input.Value()))
			m.layout()
			return m, nil
		case "esc":
			if open || m.state.Picking {
				m.state.Picking = false
				m.input.Reset()
				m.layout()
			} else if m.state.Busy {
				if time.Since(m.esc) < again {
					m.esc = time.Time{}
					m.chat.Stop(&m.state)
				} else {
					m.esc = time.Now()
				}
			}
			return m, nil
		case "ctrl+c":
			if !m.state.Busy {
				return m, tea.Quit
			}
			m.chat.Stop(&m.state)
			return m, nil
		case "ctrl+o":
			m.state.ToggleTools()
			m.layout()
			return m, nil
		case "pgup":
			m.view.HalfPageUp()
			return m, nil
		case "pgdown":
			m.view.HalfPageDown()
			return m, nil
		case "enter":
			return m.after(m.chat.Enter(&m.state, m.query()))
		}
	}
	if m.state.Picking {
		m.filter, cmd = m.filter.Update(msg)
		return m, cmd
	}
	before := m.input.Value()
	m.input, cmd = m.input.Update(msg)
	if m.input.Value() != before {
		m.typed = time.Now()
		m.layout()
	}
	return m, cmd
}

// again é o prazo para o segundo Esc.
const again = 3 * time.Second

// grace evita que uma letra digitada no campo responda a uma janela que acabou de abrir.
const grace = 400 * time.Millisecond

// answer trata as teclas e os botões da janela de aprovação.
func (m model) answer(key string) model {
	switch key {
	case "y":
		m.chat.Answer(&m.state, true)
	case "a":
		m.chat.Always(&m.state)
	case "n":
		m.chat.Answer(&m.state, false)
	case "u":
		m.state.Single()
		m.peek = 0
	case "esc":
		m.chat.Stop(&m.state)
	case "up":
		m.peek--
	case "down":
		m.peek++
	case "pgup":
		m.peek -= 10
	case "pgdown":
		m.peek += 10
	}
	if m.state.Approval != nil {
		m.approve() // segura a rolagem nos limites
	}
	return m
}

// scroll aplica os giros juntados e marca a próxima rolagem, no máximo uma por quadro.
func (m *model) scroll() tea.Cmd {
	m.view.SetYOffset(m.view.YOffset() + m.wheel)
	m.wheel = 0
	return tea.Tick(16*time.Millisecond, func(time.Time) tea.Msg { return scrolled{} })
}

// after termina uma escolha feita por Enter ou clique.
func (m model) after(clear, quit bool) (tea.Model, tea.Cmd) {
	if quit {
		return m, tea.Quit
	}
	if clear {
		m.input.Reset()
		m.view.GotoBottom()
	}
	m.filter.Reset()
	m.layout()
	return m, m.filter.Focus()
}

func (m model) click(x, y int) (tea.Model, tea.Cmd) {
	if m.state.Picking {
		switch id := m.compose().Hit(x, y).ID(); id {
		case "janela":
		case "": // fora da janela
			m.state.Picking = false
		default:
			return m.after(m.chat.Choose(&m.state, id))
		}
		return m, nil
	}
	if m.state.Approval.Open() { // clicar fora não responde
		return m.answer(m.approve().Hit(x, y).ID()), nil
	}
	first := m.height - lipgloss.Height(m.footer()) + 1
	if rows := m.menu(); y >= first && y < first+len(rows) {
		return m.after(m.chat.Choose(&m.state, rows[y-first].Value))
	}
	top := lipgloss.Height(m.header())
	if y < top || y >= top+m.view.Height() {
		return m, nil
	}
	line := y - top + m.view.YOffset()
	for _, h := range m.hits {
		if line >= h.from && line < h.to {
			at := m.view.YOffset() // abrir não pode pular para o fim
			m.state.Toggle(h.id)
			m.layout()
			m.view.SetYOffset(at)
		}
	}
	return m, nil
}

func (m *model) query() string {
	if m.state.Picking {
		return m.filter.Value()
	}
	return m.input.Value()
}

func (m *model) menu() []chat.Item {
	if m.state.Picking {
		return m.chat.Menu(&m.state, m.query(), max(3, min(14, m.height-12)))
	}
	return m.chat.Menu(&m.state, m.query(), 8)
}

func (m *model) layout() {
	if m.width == 0 {
		return
	}
	bottom := m.view.AtBottom()
	m.view.SetWidth(m.width)
	m.view.SetHeight(max(1, m.height-lipgloss.Height(m.header())-lipgloss.Height(m.footer())))
	m.view.SetContent(m.messages())
	if bottom {
		m.view.GotoBottom()
	}
}

// messages separa quem fala: a pessoa em uma faixa com barra azul; o modelo em texto solto, com
// o que ele fez resumido em uma linha que abre no clique.
func (m *model) messages() string {
	out, at := []string{}, 0
	m.hits = nil
	put := func(block string, id string) {
		if id != "" {
			m.hits = append(m.hits, hit{at, at + lipgloss.Height(block), id})
		}
		out = append(out, block)
		at += lipgloss.Height(block)
	}
	in := lipgloss.NewStyle().PaddingLeft(2)
	all := m.state.Messages
	for i := 0; i < len(all); i++ {
		switch x := all[i]; x.Role {
		case "user":
			put(user.Width(m.width).Render(x.Text), "")
		case "notice":
			put(dim.Width(m.width).PaddingLeft(2).Render("· "+x.Text), "")
		case "system":
			put(red.Width(m.width).PaddingLeft(2).Render(x.Text), "")
		case "end":
			put(dim.PaddingLeft(2).Render(xansi.Truncate(x.Text, m.width-2, "…")), "")
		case "assistant":
			text, ok := m.done[x.ID]
			if !ok {
				if text = in.Render(m.markdown(x.Text, m.width-4)); !x.Live {
					m.done[x.ID] = text
				}
			}
			put(text, "")
		case "thinking", "tool":
			from, group := i, []chat.Message{}
			for ; i < len(all) && (all[i].Role == "thinking" || all[i].Role == "tool"); i++ {
				if all[i].Tool != nil || all[i].Live || strings.TrimSpace(all[i].Text) != "" {
					group = append(group, all[i])
				}
			}
			live := i == len(all) && m.state.Busy
			i--
			if len(group) == 0 { // o modelo não contou o que pensou
				continue
			}
			m.group("g:"+all[from].ID, group, live, put)
		}
		put("", "")
	}
	return strings.Join(out, "\n")
}

// group mostra uma sequência de ferramentas e raciocínios. Uma só aparece direto; várias viram
// um resumo, e o que está rodando fica sempre à vista.
func (m *model) group(id string, list []chat.Message, live bool, put func(string, string)) {
	if len(list) == 1 {
		m.step(list[0], 2, put)
		return
	}
	open := m.state.Opened(id)
	mark := map[bool]string{true: "− ", false: "+ "}[open]
	put(dim.PaddingLeft(2).Render(xansi.Truncate(mark+chat.Summary(list), m.width-2, "…")), id)
	for _, x := range list {
		if open || live && (x.Live || x.Tool != nil && x.Tool.Running) {
			m.step(x, 4, put)
		}
	}
}

func (m *model) step(x chat.Message, left int, put func(string, string)) {
	room := m.width - left
	pad := lipgloss.NewStyle().PaddingLeft(left)
	inside := pad.PaddingLeft(left + 2)
	if x.Tool == nil {
		text := strings.Split(dim.Italic(true).Width(room-2).Render(strings.TrimSpace(x.Text)), "\n")
		switch {
		case x.Live: // enquanto pensa, só o fim
			put(pad.Render(accent.Render("~")+dim.Render(" pensando")), "")
			if strings.TrimSpace(x.Text) != "" {
				put(inside.Render(strings.Join(text[max(0, len(text)-3):], "\n")), "")
			}
		case m.state.Opened(x.ID):
			put(pad.Render(dim.Render("− raciocínio")), x.ID)
			put(inside.Render(strings.Join(text, "\n")), "")
		default:
			put(pad.Render(dim.Render("+ raciocínio")), x.ID)
		}
		return
	}
	t := x.Tool
	mark, _, _ := strings.Cut(t.Line(), " ")
	color, note := dim, dim
	if t.Running {
		color = accent
	} else if !t.OK && !t.Stopped {
		color, note = red, red
	}
	info := t.Info()
	if info != "" {
		info = " · " + info
	}
	name := xansi.Truncate(t.Target, max(8, room-lipgloss.Width(mark+t.Verb+info)-2), "…") // o detalhe nunca é cortado
	put(pad.Render(color.Render(mark)+" "+dim.Render(t.Verb)+" "+white.Render(name)+note.Render(info)), x.ID)
	if !t.Open {
		return
	}
	if t.Command != "" {
		put(inside.Render(panel("bash", t.Command, room-2)), "")
	}
	put(inside.Render(dim.Width(room-2).Render(strings.ReplaceAll(t.Detail(), "\t", "    "))), "")
}

func (m *model) header() string {
	return accent.Bold(true).Render("my-agent") + dim.Render("  "+filepath.Base(m.chat.Dir)) + "\n" + dim.Render(strings.Repeat("─", m.width))
}

func (m *model) footer() string {
	parts := []string{}
	rows := []string{}
	menu := m.menu()
	if m.state.Picking {
		menu = nil // aparece na janela
	}
	names := lipgloss.NewStyle().Width(chat.NameWidth(menu) + 4)
	for _, it := range menu {
		mark, style := "  ", lipgloss.NewStyle()
		if it.On {
			mark, style = "› ", accent
		}
		rows = append(rows, lipgloss.NewStyle().MaxWidth(m.width-4).Render(names.Render(style.Render(mark+it.Value))+dim.Render(it.Hint)))
	}
	if len(rows) > 0 {
		parts = append(parts, card.BorderForeground(lipgloss.Color("#555555")).Width(m.width).Render(strings.Join(rows, "\n")))
	}
	info := white.Background(field).Bold(true).Render(m.chat.Label()) + dim.Background(field).Render(" "+m.chat.Provider()+" · ") + accent.Background(field).Render(m.chat.Reasoning())
	box := user.Background(field).BorderBackground(field).Padding(0, 1).Width(m.width)
	inside := m.input.View() + "\n\n" + xansi.Truncate(info, m.width-3, "…")
	if m.height >= 20 {
		inside = "\n" + inside
	}
	status := dim.Render("/ comandos · Ctrl+O abre tudo")
	if m.state.Busy {
		stop := dim.Render(" · Esc para parar")
		if time.Since(m.esc) < again {
			stop = accent.Render(" · Esc de novo para parar")
		} else if time.Since(m.state.Held) < again {
			stop = accent.Render(" · espere terminar ou Esc para parar")
		}
		status = accent.Render(m.spin.View()+" "+m.state.Doing()) + dim.Render(fmt.Sprintf(" %.0fs", time.Since(m.state.Started).Seconds())) + stop
	}
	if m.state.Offline {
		status = red.Render("● " + chat.Lost)
	}
	right := dim.Render(m.state.Cost)
	if lipgloss.Width(status)+lipgloss.Width(right)+3 > m.width { // o aviso importa mais que o custo
		right = ""
	}
	gap := max(1, m.width-2-lipgloss.Width(status)-lipgloss.Width(right))
	return strings.Join(append(parts, box.Render(inside), "  "+xansi.Truncate(status, m.width-2, "…")+strings.Repeat(" ", gap)+right), "\n")
}

func (m *model) page() string { return m.header() + "\n" + m.view.View() + "\n" + m.footer() }

// compose põe a janela do seletor por cima da conversa, que fica apagada.
func (m *model) compose() *lipgloss.Compositor {
	inner := min(64, m.width-4) - 4
	lines := []string{accent.Bold(true).Render(map[string]string{"": "Modelo", "effort": "Raciocínio"}[m.state.Picker]), "", dim.Render("filtrar: ") + m.filter.View(), ""}
	rows := []*lipgloss.Layer{}
	for _, it := range m.menu() {
		if it.Header != "" {
			lines = append(lines, dim.Render(xansi.Truncate(it.Header, inner, "…")))
		}
		mark, style := "   ", lipgloss.NewStyle()
		if it.Current {
			mark = " ● "
		}
		if it.On {
			mark, style = "›"+mark[1:], accent
		}
		row := style.Width(inner).Render(xansi.Truncate(mark+it.Label, inner, "…"))
		rows = append(rows, lipgloss.NewLayer(row).ID(it.Value).X(2).Y(len(lines)+1).Z(2))
		lines = append(lines, row)
	}
	if len(rows) == 0 {
		lines = append(lines, dim.Render("nada com esse nome"))
	}
	lines = append(lines, "", dim.Render(xansi.Truncate(m.chat.Position(&m.state, m.query())+" · ↑↓ ou clique · Enter escolhe · Esc fecha", inner, "…")))
	box := card.Width(inner + 4).Render(strings.Join(lines, "\n"))
	window := lipgloss.NewLayer(box).ID("janela").Z(1).X((m.width - lipgloss.Width(box)) / 2).Y(max(0, (m.height-lipgloss.Height(box))/2)).AddLayers(rows...)
	return lipgloss.NewCompositor(lipgloss.NewLayer(faded.Render(xansi.Strip(m.page()))), window)
}

// request escreve por extenso tudo que a resposta vale.
func (m *model) request(a *chat.Approval, width int) []string {
	key := fmt.Sprintf("aprovar:%s:%d", a.Request, len(a.Next)) // a janela é redesenhada o tempo todo
	if text, ok := m.done[key]; ok {
		return strings.Split(text, "\n")
	}
	parts, all := []string{}, a.Actions()
	for i, x := range all {
		v := x.Show()
		if len(all) > 1 {
			if i > 0 {
				parts = append(parts, "")
			}
			parts = append(parts, accent.Render(fmt.Sprintf("%d. %s", i+1, v.Title)))
		}
		if v.Head != "" {
			parts = append(parts, white.Width(width).Render(v.Head))
		}
		if v.Code != "" {
			parts = append(parts, panel(v.Lang, v.Code, width))
		}
		if v.Rest != "" {
			parts = append(parts, dim.Width(width).Render(v.Rest))
		}
	}
	m.done[key] = strings.Join(parts, "\n")
	return strings.Split(m.done[key], "\n")
}

// approve mostra o pedido inteiro no centro; se não couber, ele rola.
func (m *model) approve() *lipgloss.Compositor {
	a := m.state.Approval
	inner := min(96, m.width-4) - 4
	n := len(a.Actions())
	title, yes, no := a.Show().Title+"?", "y permitir", "n negar"
	if n > 1 {
		title, yes, no = fmt.Sprintf("Permitir %d ações?", n), fmt.Sprintf("y permitir as %d", n), "n negar todas"
	}
	options := [][2]string{{"y", yes}, {"a", "a sempre"}, {"u", "u uma por uma"}, {"n", no}, {"esc", "Esc parar"}}
	colors := map[string]color.Color{"y": green.GetForeground(), "a": accent.GetForeground(), "u": blue.GetForeground(), "n": red.GetForeground(), "esc": dim.GetForeground()}
	button := lipgloss.NewStyle().Padding(0, 1).Background(lipgloss.Color("#2f3340"))
	type place struct {
		id, face string
		x, y     int
	}
	places, rows := []place{}, []string{""}
	for _, b := range options {
		if b[0] == "a" && a.Risk || b[0] == "u" && n == 1 {
			continue
		}
		face := button.Foreground(colors[b[0]]).Render(b[1])
		if used := lipgloss.Width(rows[len(rows)-1]); used > 0 && used+lipgloss.Width(face) > inner {
			rows = append(rows, "")
		}
		last := len(rows) - 1
		places = append(places, place{b[0], face, lipgloss.Width(rows[last]), last})
		rows[last] += face + " "
	}
	if a.Sent {
		places, rows = nil, []string{dim.Render("enviando…")}
	}
	body := m.request(a, inner)
	size := max(1, min(len(body), m.height-9-len(rows)))
	m.peek = max(0, min(m.peek, len(body)-size))
	lines := append([]string{accent.Bold(true).Render("⚠ " + title), ""}, body[m.peek:m.peek+size]...)
	if len(body) > size {
		lines = append(lines, accent.Render(xansi.Truncate(fmt.Sprintf("linhas %d a %d de %d · ↑↓ ou roda para ver o resto", m.peek+1, m.peek+size, len(body)), inner, "…")))
	}
	if a.Risk {
		lines = append(lines, red.Render(xansi.Truncate("A política pede confirmação para esta ação", inner, "…")))
	}
	lines = append(lines, "")
	buttons := []*lipgloss.Layer{}
	for _, p := range places {
		buttons = append(buttons, lipgloss.NewLayer(p.face).ID(p.id).X(p.x+2).Y(len(lines)+1+p.y).Z(2))
	}
	box := card.Width(inner + 4).Render(strings.Join(append(lines, rows...), "\n"))
	window := lipgloss.NewLayer(box).ID("janela").Z(1).X((m.width - lipgloss.Width(box)) / 2).Y(max(0, (m.height-lipgloss.Height(box))/2)).AddLayers(buttons...)
	return lipgloss.NewCompositor(lipgloss.NewLayer(faded.Render(xansi.Strip(m.page()))), window)
}

func (m model) View() tea.View {
	if m.width > 0 && m.wheel == 0 { // com giros na fila, a tela não mudou ainda
		*m.shown = m.page()
		if m.state.Picking { // camadas custam caro; só com a janela aberta
			*m.shown = m.compose().Render()
		} else if m.state.Approval.Open() {
			*m.shown = m.approve().Render()
		}
	}
	v := tea.NewView(*m.shown)
	v.AltScreen, v.MouseMode = true, tea.MouseModeCellMotion
	return v
}

func main() {
	c, err := chat.Open(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer c.Close()
	in := textarea.New()
	in.Prompt, in.ShowLineNumbers, in.Placeholder = "", false, "mensagem · Ctrl+J pula linha"
	look := in.Styles()
	plain := lipgloss.NewStyle().Background(field)
	look.Focused.Base, look.Focused.Text, look.Focused.CursorLine, look.Focused.EndOfBuffer, look.Focused.Prompt = plain, plain, plain, plain, plain
	look.Focused.Placeholder = dim.Background(field)
	in.SetStyles(look)
	in.DynamicHeight, in.MinHeight, in.MaxHeight, in.CharLimit = true, 1, 8, 0
	in.KeyMap.InsertNewline.SetKeys("ctrl+j", "alt+enter", "shift+enter")
	in.Focus()
	filter := textinput.New()
	filter.Prompt, filter.Placeholder = "", "nome ou provedor"
	// Mouse andando não muda nada nesta tela; sem isto, cada passo a redesenharia.
	still := tea.WithFilter(func(_ tea.Model, msg tea.Msg) tea.Msg {
		if _, ok := msg.(tea.MouseMotionMsg); ok {
			return nil
		}
		return msg
	})
	s := spinner.New(spinner.WithSpinner(spinner.Dot))
	if _, err := tea.NewProgram(model{chat: c, input: in, filter: filter, spin: s, view: viewport.New(), shown: new(string), done: map[string]string{}}, still).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
