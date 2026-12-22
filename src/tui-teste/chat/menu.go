package chat

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Item é uma linha do menu ou do seletor. On marca a linha escolhida; Current, o
// modelo em uso; Header vem preenchido na primeira linha de cada grupo.
type Item struct {
	Value, Label, Hint, Group, Header string
	On, Current                       bool
}

var commands = []Item{
	{Value: "/new", Hint: "start another conversation"},
	{Value: "/model", Hint: "switch model"},
	{Value: "/thinking", Label: "/effort", Hint: "set the thinking level"},
	{Value: "/compact", Hint: "compact the context"},
	{Value: "/test", Hint: "run the Tester"},
	{Value: "/digest", Hint: "save an HTML summary"},
	{Value: "/tools", Hint: "show or hide results (Ctrl+O)"},
	{Value: "/revoke", Hint: "revoke permissions of this conversation"},
	{Value: "/exit", Hint: "close"},
}

// Model é um modelo como o servidor descreve. A tela não tem lista própria de modelos nem de níveis.
type Model struct {
	Value, Provider, ID, Label, Billing string
	Thinking                            []string
	Context                             int
}

func (m Model) name() string {
	if m.Label != "" {
		return m.Label
	}
	return m.Value
}

// thinks diz se há nível para escolher; só "off" quer dizer que o modelo não raciocina.
func (m Model) thinks() bool {
	return len(m.Thinking) > 1 || len(m.Thinking) == 1 && m.Thinking[0] != "off"
}

func (m Model) item() Item {
	it := Item{Value: m.Value, Label: m.name(), Group: m.Provider}
	if m.Billing == "per_token" {
		it.Group += " · billed per token"
	}
	var hint []string
	if m.ID != "" && m.ID != it.Label {
		hint = append(hint, m.ID)
	}
	if m.Context > 0 {
		hint = append(hint, fmt.Sprintf("%dk", m.Context/1000))
	}
	it.Hint = strings.Join(hint, " · ")
	return it
}

// current é o modelo em uso.
func (c *Client) current() Model {
	for _, m := range c.models {
		if m.Value == c.Model {
			return m
		}
	}
	return Model{Value: c.Model}
}

// Label é o nome do modelo em uso; Provider, de onde ele vem; Thinking, o nível de raciocínio,
// vazio quando o modelo não raciocina.
func (c *Client) Label() string { return c.current().name() }

func (c *Client) Provider() string {
	name, _, _ := strings.Cut(c.Model, "/")
	return name
}

func (c *Client) Thinking() string {
	if !c.current().thinks() {
		return ""
	}
	return "Thinking: " + ThinkingLabel(c.Effort)
}

// levels são os níveis que o modelo em uso aceita.
func (c *Client) levels() []Item {
	out := []Item{{Label: ThinkingLabel("")}}
	for _, level := range c.current().Thinking {
		if level != "" {
			out = append(out, Item{Value: level, Label: ThinkingLabel(level)})
		}
	}
	return out
}

// setEffort nunca deixa um nível que o modelo não aceita; devolve o aviso quando troca.
func (c *Client) setEffort(level string) string {
	m := c.current()
	if c.Effort = level; level == "" || slices.Contains(m.Thinking, level) {
		return ""
	}
	c.Effort = ""
	return m.name() + " does not support " + ThinkingLabel(level) + " thinking; using Default"
}

// chosen é o valor em uso no seletor aberto.
func (c *Client) chosen(s *State) string {
	if s.Picker == "thinking" {
		return c.Effort
	}
	return c.Model
}

// Menu devolve até size linhas para o texto digitado; vazio quando não há menu.
func (c *Client) Menu(s *State, text string, size int) []Item {
	all := c.matches(s, text)
	at := s.cursor(text, len(all))
	from := max(0, min(at-size/2, len(all)-size))
	rows := append([]Item{}, all[from:min(len(all), from+size)]...)
	group := ""
	for i := range rows {
		rows[i].On, rows[i].Current = from+i == at, rows[i].Value == c.chosen(s)
		if rows[i].Group != group {
			group = rows[i].Group
			rows[i].Header = group
		}
	}
	return rows
}

// Position diz onde está o cursor, como "3/27".
func (c *Client) Position(s *State, text string) string {
	n := len(c.matches(s, text))
	return fmt.Sprintf("%d/%d", min(n, s.cursor(text, n)+1), n)
}

// Move anda no menu e dá a volta nas pontas.
func (c *Client) Move(s *State, text string, by int) {
	if n := len(c.matches(s, text)); n > 0 {
		s.at, s.atText = (s.cursor(text, n)+by+n)%n, text
	}
}

// Complete é o Tab: devolve o comando escolhido, pronto para receber argumentos.
func (c *Client) Complete(s *State, text string) string {
	if all := c.matches(s, text); len(all) > 0 && !s.Picking {
		return all[s.cursor(text, len(all))].Value + " "
	}
	return text
}

// Enter trata a tecla Enter. clear pede para limpar o campo; quit, para fechar.
func (c *Client) Enter(s *State, text string) (clear, quit bool) {
	text = strings.TrimSpace(text)
	if all := c.matches(s, text); len(all) > 0 {
		return c.Choose(s, all[s.cursor(text, len(all))].Value)
	}
	if text == "" || s.Picking {
		return false, false
	}
	return c.run(s, text)
}

// Choose é o Enter ou o clique em uma linha do menu ou do seletor.
func (c *Client) Choose(s *State, value string) (clear, quit bool) {
	if s.Picking {
		if s.Picking = false; s.Picker == "thinking" {
			c.Effort = value
		} else {
			c.Model = value
			if warn := c.setEffort(c.Effort); warn != "" {
				s.note(warn)
			}
		}
		return true, false
	}
	return c.run(s, value)
}

func (c *Client) run(s *State, text string) (clear, quit bool) {
	name, args, _ := strings.Cut(text, " ")
	if !strings.HasPrefix(name, "/") || strings.Contains(name[1:], "/") { // /home/... é mensagem
		if s.Busy && slices.Contains([]string{"stop", "pare", "parar"}, strings.ToLower(text)) {
			c.Stop(s)
			return true, false
		}
		if s.Busy {
			s.Held = time.Now()
		}
		if s.Busy || s.Offline || s.waiting || s.saying != "" {
			return false, false // o texto continua no campo
		}
		c.say(s, text)
		return true, false
	}
	switch name {
	case "/exit":
		return true, true
	case "/tools":
		s.ToggleTools()
		return true, false
	case "/revoke":
		s.permissionEpoch++
		s.always = nil
		s.note("Permissions of this conversation revoked")
		return true, false
	case "/model", "/thinking", "/effort": // "/effort" é o nome antigo
		if name != "/model" && !c.current().thinks() {
			s.note("This model has no thinking levels")
			return true, false
		}
		s.Picking, s.Picker, s.at, s.atText = true, "", 0, ""
		if name != "/model" {
			s.Picker = "thinking"
		}
		for i, it := range c.matches(s, "") { // abre no modelo em uso
			if it.Value == c.chosen(s) {
				s.at = i
			}
		}
		return true, false
	}
	if s.Offline || s.waiting || s.saying != "" {
		return false, false
	}
	if s.Busy {
		s.note("Wait for it to finish or press Esc twice before " + name)
		return false, false
	}
	switch name {
	case "/new":
		c.later(s, func() Event {
			id, err := c.create()
			return func(s *State) {
				if s.check(err) {
					c.ID, *s = id, State{Tools: s.Tools, Picking: s.Picking, Picker: s.Picker}
					c.join()
				}
			}
		})
	case "/compact", "/test":
		c.send(map[string]any{"type": "command", "name": name[1:], "args": strings.TrimSpace(args), "model": c.Model, "cwd": c.Dir}, nil)
	case "/digest":
		url := c.base + "/api/chats/" + c.ID + "/digest"
		c.later(s, func() Event {
			var out struct{ File string }
			err := call(c.ctx, "POST", url, &out)
			return func(s *State) {
				if s.check(err) {
					s.note("Digest saved to " + out.File)
				}
			}
		})
	default:
		s.note("Unknown command: " + name)
	}
	return true, false
}

// later faz o trabalho fora da tela, um por vez, e devolve o resultado pela fila.
func (c *Client) later(s *State, work func() Event) {
	s.waiting = true
	go func() {
		done := work()
		c.emit(func(s *State) {
			s.waiting = false
			done(s)
		})
	}()
}

// NameWidth é a largura da coluna de nomes.
func NameWidth(rows []Item) int {
	w := 0
	for _, it := range rows {
		w = max(w, len([]rune(it.Value)))
	}
	return w
}

func (c *Client) matches(s *State, text string) []Item {
	text = strings.ToLower(text)
	if s.Picking && s.Picker == "thinking" {
		return filter(c.levels(), text)
	}
	if s.Picking {
		items := []Item{}
		for _, m := range c.models {
			items = append(items, m.item())
		}
		return grouped(filter(items, text))
	}
	if !strings.HasPrefix(text, "/") || strings.ContainsAny(text, " \n") {
		return nil
	}
	return filter(commands, text)
}

// filter devolve quem contém o texto; se ninguém contém, quem tem as letras na ordem.
func filter(items []Item, query string) []Item {
	var contains, loose []Item
	for _, it := range items {
		name := strings.ToLower(it.Value + " " + it.Label + " " + it.Group)
		if strings.Contains(name, query) {
			contains = append(contains, it)
		} else if inOrder(name, query) {
			loose = append(loose, it)
		}
	}
	if len(contains) > 0 {
		return contains
	}
	return loose
}

// grouped junta os itens do mesmo grupo, com o grupo do melhor resultado primeiro.
func grouped(items []Item) []Item {
	var order []string
	byGroup := map[string][]Item{}
	for _, it := range items {
		if byGroup[it.Group] == nil {
			order = append(order, it.Group)
		}
		byGroup[it.Group] = append(byGroup[it.Group], it)
	}
	out := []Item{}
	for _, g := range order {
		out = append(out, byGroup[g]...)
	}
	return out
}

func inOrder(name, query string) bool {
	for _, r := range query {
		i := strings.IndexRune(name, r)
		if i < 0 {
			return false
		}
		name = name[i+len(string(r)):]
	}
	return true
}

// cursor volta ao começo quando o texto muda.
func (s *State) cursor(text string, n int) int {
	if s.atText != text {
		return 0
	}
	return max(0, min(s.at, n-1))
}

func (s *State) note(text string) {
	s.Messages = append(s.Messages, Message{Role: "notice", Text: Visible(text)})
}

func (s *State) check(err error) bool {
	if err != nil {
		s.Messages = append(s.Messages, Message{Role: "system", Text: Visible(err.Error())})
	}
	return err == nil
}
