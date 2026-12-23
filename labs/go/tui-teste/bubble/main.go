// Tela de teste com Bubble Tea, Bubbles, Lip Gloss e Glamour.
package main

import (
	"context"
	"flag"
	"fmt"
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
	"tui-teste/launch"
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
	chat        *chat.Client
	state       chat.State
	view        viewport.Model
	input       textarea.Model
	filter      textinput.Model // busca do seletor de modelo
	hits        []hit           // linhas da conversa que abrem uma ferramenta
	spin        spinner.Model
	md          *glamour.TermRenderer
	done        map[string]string // Markdown já pronto: só a resposta em curso é refeita
	width       int
	height      int
	drawn       bool      // já há um redesenho marcado
	wheel       int       // giros da roda que ainda não foram para a tela
	turned      bool      // já há uma rolagem marcada
	shown       *string   // última tela desenhada
	typed       time.Time // última letra no campo
	esc         time.Time // primeiro Esc; o segundo, logo depois, para a resposta
	review      review
	quiz        quiz
	panels      map[panelKey]string
	panelBytes  int
	hideNumbers bool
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
		m.md, _ = glamour.NewTermRenderer(glamour.WithStyles(style), glamour.WithWordWrap(max(1, m.width-6)), glamour.WithHyperlinkMode(ansi.HyperlinkModeInline)) // com erro fica nil, e a resposta sai sem cores
		m.input.SetWidth(max(1, m.width-3))
		m.review.offset = 0
		m.layout()
	case received:
		before := m.state.Approval
		wasOpen := before.Open()
		id := m.chat.ID
		msg(&m.state)
		if id != m.chat.ID {
			m.done = map[string]string{}
			m.panels = nil
			m.panelBytes = 0
		}
		if m.state.Asking != nil && m.quiz.id != m.state.Asking.ID { // reenviada, continua de onde estava
			m.quiz = newQuiz(m.state.Asking)
			m.state.Picking = false
			m.filter.Reset()
		}
		if m.state.Approval != before || wasOpen != m.state.Approval.Open() {
			m.review = newReview(m.state.Approval)
			if m.state.Approval.Open() {
				m.state.Picking = false
				m.filter.Reset()
			}
		}
		if text, ok := m.state.TakeDraft(m.input.Value()); ok {
			m.input.SetValue(text)
		}
		if m.state.Approval.Open() && !wasOpen {
			m.layout()
			m.approval() // aquece o cache antes dos quadros de espera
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
			return m.answer(map[bool]string{true: "wheelup", false: "wheeldown"}[msg.Button == tea.MouseWheelUp]), nil
		}
		if m.state.Asking != nil {
			return m.reply(map[bool]string{true: "wheelup", false: "wheeldown"}[msg.Button == tea.MouseWheelUp]), nil
		}
		m.wheel += map[bool]int{true: -3, false: 3}[msg.Button == tea.MouseWheelUp]
		if !m.turned {
			m.turned = true
			cmd = m.scroll()
		}
		return m, cmd
	case tea.KeyPressMsg:
		if m.state.Asking != nil && !m.state.Picking {
			if msg.Text != "" {
				return m.write(msg)
			}
			if msg.IsRepeat && (msg.String() == "enter" || msg.String() == "esc") {
				return m, nil
			}
			switch key := msg.String(); key {
			case "enter", "esc", "ctrl+c", "up", "down", "pgup", "pgdown":
				return m.reply(key), nil
			}
			return m.write(msg)
		}
		if msg.String() == "ctrl+l" && !m.state.Picking {
			m.hideNumbers = !m.hideNumbers
			m.done = map[string]string{}
			m.review.offset = 0
			m.layout()
			return m, nil
		}
		if a := m.state.Approval; a.Open() && !m.state.Picking && msg.String() != "ctrl+c" {
			// Se a janela interrompeu a digitação, preserve o rascunho até
			// a primeira pausa. Nenhum atalho do compositor é disparado.
			if msg.Text != "" && time.Since(m.typed) < grace && msg.String() != "esc" {
				m.input, cmd = m.input.Update(msg)
				m.typed = time.Now()
				m.layout()
				return m, cmd
			}
			if msg.IsRepeat {
				switch msg.String() {
				case "y", "n", "a", "u", "enter", "space", " ":
					return m, nil
				}
			}
			return m.answer(msg.String()), nil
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
	if _, paste := msg.(tea.PasteMsg); paste && m.state.Asking != nil && m.writes() && !m.interrupted() {
		return m.write(msg)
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
		switch id := m.picker().hit(x, y); id {
		case "window":
		case "", "esc": // fora da janela
			m.state.Picking = false
			m.filter.Reset()
		case "enter":
			return m.after(m.chat.Enter(&m.state, m.query()))
		default:
			return m.after(m.chat.Choose(&m.state, strings.TrimPrefix(id, "pick:")))
		}
		return m, nil
	}
	if m.state.Approval.Open() { // clicar fora não responde
		return m.answer(m.approval().hit(x, y)), nil
	}
	if m.state.Asking != nil {
		return m.reply(m.question().hit(x, y)), nil
	}
	first := m.height - lipgloss.Height(m.footer())
	if plan := m.tasks(); plan != "" {
		if first += lipgloss.Height(plan); y < first && y >= first-lipgloss.Height(plan) {
			m.state.Toggle(tasksID)
			m.layout()
			return m, nil
		}
	}
	first++ // a borda do menu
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
	return m.chat.Menu(&m.state, m.query(), max(1, m.spare()-2)) // 2: a borda do menu
}

// spare são as linhas, no máximo 12, que sobram para o menu ou para um rascunho comprido depois
// do que está sempre à vista: cabeçalho, uma linha de conversa, plano, permissões, campo e rodapé.
func (m *model) spare() int {
	used := 8
	if m.height >= roomy {
		used++
	}
	if plan := m.tasks(); plan != "" {
		used += lipgloss.Height(plan)
	}
	return max(1, min(12, m.height-used))
}

func (m *model) layout() {
	if m.width == 0 {
		return
	}
	if size := max(1, min(8, m.spare())); size != m.input.MaxHeight {
		m.input.MaxHeight = size
		m.input.SetWidth(max(1, m.width-3)) // refaz a altura do campo
	}
	m.chat.Load(&m.state)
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
		case "tester_command":
			from := i
			for i+1 < len(all) && all[i+1].Role == "tester_command" {
				i++
			}
			m.tester(all[from:i+1], put)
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

// group mostra uma sequência de ferramentas e raciocínios. Uma só aparece direto; várias vêm sob
// um resumo, que recolhe todas. O que está rodando fica sempre à vista.
func (m *model) group(id string, list []chat.Message, live bool, put func(string, string)) {
	if len(list) == 1 {
		m.step(list[0], 2, put)
		return
	}
	open := !m.state.Folded(id)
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
			put(pad.Render(accent.Render("~")+dim.Render(" thinking")), "")
			if strings.TrimSpace(x.Text) != "" {
				put(inside.Render(strings.Join(text[max(0, len(text)-3):], "\n")), "")
			}
		case m.state.Opened(x.ID):
			put(pad.Render(dim.Render("− thought")), x.ID)
			put(inside.Render(strings.Join(text, "\n")), "")
		default:
			put(pad.Render(dim.Render("+ thought")), x.ID)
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
		if text := preview(t, max(1, room-4)); text != "" {
			put(inside.Render(text), x.ID)
		}
		return
	}
	put(inside.Render(m.toolDetail(t, max(1, room-2), name == t.Command)), "")
}

func (m *model) header() string {
	return accent.Bold(true).Render("my-agent") + dim.Render("  "+plain(filepath.Base(m.chat.Dir))) + "\n" + dim.Render(strings.Repeat("─", m.width))
}

func (m *model) footer() string {
	parts := []string{}
	if plan := m.tasks(); plan != "" {
		parts = append(parts, plan)
	}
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
		parts = append(parts, card.BorderForeground(faded.GetForeground()).Width(m.width).Render(strings.Join(rows, "\n")))
	}
	info := white.Background(field).Bold(true).Render(plain(m.chat.Label())) + dim.Background(field).Render(" "+plain(m.chat.Provider()))
	if level := m.chat.Thinking(); level != "" {
		info += dim.Background(field).Render(" · ") + accent.Background(field).Render(plain(level))
	}
	box := user.Background(field).BorderBackground(field).Padding(0, 1).Width(m.width)
	inside := m.input.View() + "\n\n" + xansi.Truncate(info, m.width-3, "…")
	if m.height >= roomy {
		inside = "\n" + inside
	}
	status := dim.Render("/ commands · Ctrl+O expand all")
	if m.state.Busy {
		stop := dim.Render(" · Esc to stop")
		if time.Since(m.esc) < again {
			stop = accent.Render(" · Esc again to stop")
		} else if time.Since(m.state.Held) < again {
			stop = accent.Render(" · wait for it to finish or Esc to stop")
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
	gap := max(0, m.width-2-lipgloss.Width(status)-lipgloss.Width(right))
	if allowed := m.state.Permissions(); len(allowed) > 0 {
		parts = append(parts, accent.Render(xansi.Truncate("  /revoke · allowed: "+plain(strings.Join(allowed, ", ")), m.width, "…")))
	}
	return strings.Join(append(parts, box.Render(inside), "  "+xansi.Truncate(status, m.width-2, "…")+strings.Repeat(" ", gap)+right), "\n")
}

func (m *model) page() string { return m.header() + "\n" + m.view.View() + "\n" + m.footer() }

// picker é a janela de modelos e de níveis de raciocínio.
func (m *model) picker() overlay {
	w := window{Title: map[string]string{"": "Models", "thinking": "Thinking"}[m.state.Picker], Meta: m.chat.Position(&m.state, m.query()),
		Head: []string{dim.Render("Filter: ") + m.filter.View()}, Keys: []key{{ID: "enter", Key: "Enter", Label: "Select"}, {ID: "esc", Key: "Esc", Label: "Close"}}, Hint: "↑↓ or click"}
	inner := windowWidth(m.width, pickerLimit, pickerLimit) - frame
	if m.state.Picker == "thinking" {
		filter := m.filter
		filter.Placeholder = "level"
		w.Head[0] = dim.Render("Filter: ") + filter.View()
	}
	at := 0
	for _, it := range m.menu() {
		if it.Header != "" {
			w.Body = append(w.Body, dim.Render(fit(plain(it.Header), inner)))
		}
		mark, style := "   ", white
		if it.Current {
			mark = " ● "
		}
		if it.On {
			mark, style, at = "›"+mark[1:], accent, len(w.Body)
		}
		hint := fit(plain(it.Hint), inner/2)
		name := fit(mark+plain(it.Label), inner-lipgloss.Width(hint)-1)
		w.BodyZones = append(w.BodyZones, zone{"pick:" + it.Value, 0, len(w.Body), inner})
		w.Body = append(w.Body, style.Render(name)+strings.Repeat(" ", max(1, inner-lipgloss.Width(name)-lipgloss.Width(hint)))+dim.Render(hint))
	}
	if len(w.Body) == 0 {
		w.Body = []string{dim.Render("no matches")}
	}
	page, _ := w.page(inner+frame, m.height)
	w.Offset = max(0, at-page+1) // a linha escolhida nunca sai da janela
	return m.place(w, pickerLimit, pickerLimit)
}

func (m model) View() tea.View {
	if m.width > 0 && m.wheel == 0 { // com giros na fila, a tela não mudou ainda
		*m.shown = m.page()
		if m.state.Picking { // camadas custam caro; só com a janela aberta
			*m.shown = m.over(m.picker())
		} else if m.state.Approval.Open() {
			*m.shown = m.over(m.approval())
		} else if m.state.Asking != nil {
			*m.shown = m.over(m.question())
		}
	}
	v := tea.NewView(*m.shown)
	v.AltScreen, v.MouseMode = true, tea.MouseModeCellMotion
	return v
}

// newModel monta a tela; os testes usam a mesma.
func newModel(c *chat.Client) model {
	in := textarea.New()
	in.Prompt, in.ShowLineNumbers, in.Placeholder = "", false, "Message · Ctrl+J for a new line"
	look := in.Styles()
	plain := lipgloss.NewStyle().Background(field)
	look.Focused.Base, look.Focused.Text, look.Focused.CursorLine, look.Focused.EndOfBuffer, look.Focused.Prompt = plain, plain, plain, plain, plain
	look.Focused.Placeholder = dim.Background(field)
	in.SetStyles(look)
	in.DynamicHeight, in.MinHeight, in.MaxHeight, in.CharLimit = true, 1, 8, 0
	in.KeyMap.InsertNewline.SetKeys("ctrl+j", "alt+enter", "shift+enter")
	in.Focus()
	filter := textinput.New()
	filter.Prompt, filter.Placeholder = "", "name or provider"
	return model{chat: c, input: in, filter: filter, spin: spinner.New(spinner.WithSpinner(spinner.Dot)), view: viewport.New(), shown: new(string), done: map[string]string{}}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run existe para o servidor ser solto em todo caminho de saída; os.Exit pularia o defer.
func run() error {
	// O padrão parte deste binário, nunca da pasta do projeto aberto.
	exe, _ := os.Executable()                                // vazio só muda o erro: o servidor não é achado
	if real, err := filepath.EvalSymlinks(exe); err == nil { // o comando pode ser um link
		exe = real
	}
	bin := flag.String("server", filepath.Join(filepath.Dir(exe), "..", "..", "..", "..", "server", "bin", "my-agent-server"), "my-agent-server program to start")
	port := flag.Uint("port", 3001, "port shared by every open my-agent")
	var held *launch.Server
	c, err := chat.Open(context.Background(), func(ctx context.Context, dir string) (string, error) {
		s, err := launch.Start(ctx, *bin, fmt.Sprintf("127.0.0.1:%d", *port), dir)
		if err != nil {
			return "", err
		}
		held = s
		return s.URL, nil
	})
	if held != nil {
		defer held.Stop()
	}
	if err != nil {
		return err
	}
	defer c.Close()
	// Mouse andando não muda nada nesta tela; sem isto, cada passo a redesenharia.
	still := tea.WithFilter(func(_ tea.Model, msg tea.Msg) tea.Msg {
		if _, ok := msg.(tea.MouseMotionMsg); ok {
			return nil
		}
		return msg
	})
	_, err = tea.NewProgram(newModel(c), still).Run()
	return err
}
