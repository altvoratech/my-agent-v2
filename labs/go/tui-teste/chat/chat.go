// Package chat é a parte comum das duas telas de teste: fala com o my-agent-server
// por /api e /ws e guarda o estado da conversa. Não sabe nada de terminal.
package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

type Tool struct {
	Preview, Lang              string
	Name, Error, Output        string
	Verb, Target, Meta         string // nome curto: Read · README.md · lines 1–80
	Running, OK, Open, Stopped bool   // Stopped: parada pela pessoa, não é falha
	Command, Denied            string // Denied: quem recusou, "user" ou "policy"
	Ms                         int64
	Lines, More                int  // linhas da saída inteira e, no Read, quantas do arquivo ficaram de fora
	Cut                        bool // Output é só um trecho; Load busca o resto
	From                       int  // Read: a primeira linha lida
	load                       loading
}

type Message struct {
	ID, Role, Text string
	Live           bool
	Tool           *Tool
}

// Task é um passo do plano; Blocked diz o que o impede, já em texto.
type Task struct{ Content, Status, Blocked string }

// Lost aparece no rodapé enquanto não há conexão.
const Lost = "disconnected, retrying"

// Event muda o estado. Tudo que vem de fora (servidor, conexão, resposta de uma ação)
// chega assim pela mesma fila, e só a tela o executa.
type Event func(*State)

// deadline vale para cada ida ao servidor.
const deadline = 5 * time.Second

type State struct {
	Messages        []Message
	Tasks           []Task // plano em andamento
	Busy            bool
	Approval        *Approval
	Asking          *Asking // perguntas do modelo
	Tools           bool    // mostrar o resultado das ferramentas
	Picking         bool    // com o seletor aberto
	Picker          string  // o que ele escolhe: "" é o modelo; "thinking", o nível de raciocínio
	Started         time.Time
	Held            time.Time // quando uma mensagem ficou no campo por causa da resposta em curso
	Offline         bool      // a conexão caiu e está sendo refeita
	Draft           string    // texto que volta ao campo porque não foi enviado
	at              int
	atText          string
	Cost            string
	saying          string // mensagem enviada que o servidor ainda não confirmou
	had             int    // quantas iguais a ela já havia
	stopping        bool
	open            map[string]bool    // grupos e raciocínios que a pessoa abriu ou fechou
	given           map[string]verdict // respostas dadas para o resto da leva
	single          map[string]bool    // o que a pessoa quer responder uma por uma
	always          map[string]bool    // ferramentas liberadas nesta conversa
	permissionEpoch uint64
	waiting         bool // /new ou /digest em andamento
}

type Client struct {
	base           string
	models         []Model
	Events         chan Event
	ID, Model, Dir string // só a tela lê e muda
	Effort         string // raciocínio pedido; vazio é o padrão do motor
	warn           string // aviso que espera o primeiro histórico
	ws             atomic.Pointer[websocket.Conn]
	ctx            context.Context
	Close          context.CancelFunc
}

// Starter liga o servidor para a pasta do projeto e devolve o endereço dele.
type Starter func(ctx context.Context, dir string) (string, error)

// Open lê as opções da linha de comando, cria uma conversa e conecta. Só chama start sem -url.
func Open(ctx context.Context, start Starter) (*Client, error) {
	base := flag.String("url", "", "use the my-agent-server at this address instead of starting one")
	dir := flag.String("dir", ".", "project folder")
	model := flag.String("model", "", "provider/model (default: the last one used in the TUI)")
	flag.Parse()
	cwd, err := filepath.Abs(*dir)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(cwd); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("folder not found: %s", cwd)
	}
	if *base == "" {
		if *base, err = start(ctx, cwd); err != nil {
			return nil, err
		}
	}
	saved := savedChoice()
	if *model != "" {
		return connect(ctx, *base, *model, saved.Effort, cwd, false)
	}
	return connect(ctx, *base, saved.Model, saved.Effort, cwd, true)
}

// Connect cria uma conversa no servidor, com este modelo, e passa a ouvi-la.
func Connect(ctx context.Context, base, model, effort, dir string) (*Client, error) {
	return connect(ctx, base, model, effort, dir, false)
}

// connect troca o modelo que falta por outro só quando a pessoa não o pediu agora.
func connect(ctx context.Context, base, model, effort, dir string, replace bool) (*Client, error) {
	var list struct {
		Models []Model
	}
	if err := call(ctx, "GET", base+"/api/models", &list); err != nil {
		return nil, fmt.Errorf("my-agent-server did not respond at %s: %w", base, err)
	}
	if len(list.Models) == 0 {
		return nil, errors.New("no models available; sign in first, for example: my-agent login openai-codex")
	}
	known := []string{}
	for _, m := range list.Models {
		known = append(known, m.Value)
	}
	c := &Client{base: base, models: list.Models, Model: model, Dir: dir}
	if !contains(known, model) {
		if !replace {
			return nil, fmt.Errorf("choose a model with -model:\n  %s", strings.Join(known, "\n  "))
		}
		c.Model = c.fallback()
		c.warn = "Using " + c.current().name() + ". Change it with /model"
		if model != "" {
			c.warn = model + " is not available. " + c.warn
		}
	}
	if warn := c.setEffort(effort); c.warn == "" {
		c.warn = warn
	}
	return c, c.start(ctx)
}

// fallback é o primeiro modelo que não cobra por token; se todos cobram, o primeiro.
func (c *Client) fallback() string {
	for _, m := range c.models {
		if m.Billing == "" {
			return m.Value
		}
	}
	return c.models[0].Value
}

func (c *Client) start(ctx context.Context) error {
	c.Events = make(chan Event, 256)
	c.ctx, c.Close = context.WithCancel(ctx)
	if err := c.dial(); err != nil {
		return err
	}
	id, err := c.create()
	if err != nil {
		return err
	}
	c.ID = id
	c.join()
	go c.listen()
	return nil
}

func (c *Client) dial() error {
	ctx, cancel := context.WithTimeout(c.ctx, deadline)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(c.base, "http")+"/ws", nil)
	if err != nil {
		return err
	}
	ws.SetReadLimit(32 << 20)
	c.ws.Store(ws)
	return nil
}

// listen lê o servidor e refaz a conexão quando ela cai.
func (c *Client) listen() {
	for {
		ws := c.ws.Load()
		for {
			_, raw, err := ws.Read(c.ctx) // sem prazo: o servidor pode ficar quieto por horas
			if err != nil {
				break
			}
			c.emit(func(s *State) { c.Apply(s, raw) })
		}
		_ = ws.CloseNow() // já caiu; não há o que fazer com o erro
		c.emit(func(s *State) { s.Offline = true })
		for wait := 250 * time.Millisecond; ; wait = min(2*wait, deadline) {
			select {
			case <-c.ctx.Done():
				return
			case <-time.After(wait):
			}
			if c.dial() == nil { // a tela já mostra que está tentando
				break
			}
		}
		c.emit(func(s *State) { c.join() }) // o histórico que volta encerra o Offline
	}
}

func (c *Client) emit(e Event) {
	select {
	case c.Events <- e:
	case <-c.ctx.Done():
	}
}

// create abre uma conversa vazia no servidor.
func (c *Client) create() (string, error) {
	var made struct{ ID string }
	err := call(c.ctx, "POST", c.base+"/api/chats", &made)
	return made.ID, err
}

// join pede o histórico e passa a ouvir a conversa atual.
func (c *Client) join() { c.send(map[string]any{"type": "subscribe"}, nil) }

func (c *Client) say(s *State, text string) {
	s.saying, s.had = text, 0
	for _, m := range s.Messages {
		if m.Role == "user" && m.Text == Visible(text) {
			s.had++
		}
	}
	c.send(map[string]any{"type": "chat", "content": text, "model": c.Model, "effort": c.Effort, "cwd": c.Dir}, func(s *State) { s.giveBack() })
}

func (c *Client) Stop(s *State) {
	if !s.Busy || s.stopping {
		return
	}
	s.stopping = true
	c.send(map[string]any{"type": "stop"}, func(s *State) { s.stopping = false })
}

// send não prende a tela; se falhar, o erro aparece na conversa.
func (c *Client) send(v map[string]any, failed Event) {
	raw := c.payload(v)
	go func() {
		if err := c.write(raw); err != nil {
			c.emit(func(s *State) {
				s.check(err)
				if failed != nil {
					failed(s)
				}
			})
		}
	}()
}

func (c *Client) payload(v map[string]any) []byte {
	v["chatId"] = c.ID
	raw, _ := json.Marshal(v) // só textos e booleanos: não falha
	return raw
}

func (c *Client) write(raw []byte) error {
	ctx, cancel := context.WithTimeout(c.ctx, deadline)
	defer cancel()
	if err := c.ws.Load().Write(ctx, websocket.MessageText, raw); err != nil {
		return fmt.Errorf("not sent: %w", err)
	}
	return nil
}

// Apply atualiza o estado com um evento do servidor.
func (c *Client) Apply(s *State, raw []byte) {
	var e struct {
		Type, ChatID, ID, Text, Content, ToolName, ToolID, Tool, Error, Output, Billing, Command string
		Lines, More                                                                              int
		Cut                                                                                      bool
		Code, Denied                                                                             string
		Args                                                                                     []string
		Attempt, Max                                                                             int
		ToolInput, Input                                                                         map[string]any
		OK, Success                                                                              bool
		Ms                                                                                       int64
		Cost, Duration                                                                           float64
		Next                                                                                     []Action
		Questions                                                                                []Question
		Busy, Risk                                                                               bool
		Messages                                                                                 []struct{ ID, Role, Content string }
		Tools                                                                                    map[string]struct {
			Name, Output, Error, Denied string
			Input                       map[string]any
			OK, Running                 bool
			Ms                          int64
			Lines, More                 int
			Cut                         bool
		}
	}
	if json.Unmarshal(raw, &e) != nil || e.ChatID != "" && e.ChatID != c.ID {
		return
	}
	role, step, _ := strings.Cut(e.Type, "_")
	switch e.Type { // se o modelo seguiu em frente, a pergunta já foi respondida, aqui ou em outra tela
	case "history", "assistant_start", "thinking_start", "tool_use", "tester_delta", "tester_tool", "tester_end", "approval_request", "result":
		s.Asking = nil
	}
	switch e.Type {
	case "history": // chega ao abrir e a cada reconexão: vale o que o servidor tem
		s.Messages, s.Tasks, s.Busy, s.Offline, s.Approval = nil, nil, e.Busy, false, nil
		for _, m := range e.Messages {
			if t, ok := e.Tools[m.ID]; ok && t.Name == "TodoWrite" {
				s.plan(t.Input)
				continue
			}
			x := Message{ID: m.ID, Role: m.Role, Text: Visible(m.Content)}
			if m.Role == "tester" {
				s.note("Tester")
				x.Role = "assistant"
			}
			if t, ok := e.Tools[m.ID]; ok {
				x.Tool = c.tool(t.Name, t.Input)
				x.Tool.Output, x.Tool.Error, x.Tool.OK, x.Tool.Running, x.Tool.Ms, x.Tool.Open, x.Tool.Denied = english(t.Output), t.Error, t.OK, t.Running, t.Ms, s.Tools, t.Denied
				x.Tool.Lines, x.Tool.More, x.Tool.Cut = t.Lines, t.More, t.Cut
			}
			if m.Role == "user" && m.Content == s.saying {
				if s.had--; s.had < 0 { // esta é a nova: chegou
					s.saying = ""
				}
			}
			if x.Role != "tool" || x.Tool != nil {
				s.Messages = append(s.Messages, x)
			}
		}
		if c.warn != "" {
			s.note(c.warn)
			c.warn = ""
		}
		if s.giveBack(); s.Busy && s.Started.IsZero() {
			s.Started = time.Now()
		}
	case "user_message":
		s.Busy, s.saying, s.Started = true, "", time.Now()
		s.Messages = append(s.Messages, Message{Role: "user", Text: Visible(e.Content)})
	case "assistant_start", "thinking_start":
		s.Approval = nil // se o modelo voltou a falar, o pedido expirou ou foi respondido em outra tela
		s.Messages = append(s.Messages, Message{ID: e.ID, Role: role, Live: true})
	case "tester_start":
		if !s.Busy {
			s.Busy, s.Started = true, time.Now()
		}
		s.note("Tester")
		s.Messages = append(s.Messages, Message{ID: e.ID, Role: "assistant", Live: true})
	case "tester_tool": // o relatório é a última mensagem; o comando entra antes dele
		at := len(s.Messages)
		for i := at - 1; i >= 0; i-- {
			if s.Messages[i].ID == e.ID && s.Messages[i].Role == "assistant" {
				at = i
				break
			}
		}
		msg := Message{Role: "tester_command", ID: fmt.Sprintf("tester:%s:%d", e.ID, at), Text: Visible(e.Command)}
		s.Messages = append(s.Messages, Message{})
		copy(s.Messages[at+1:], s.Messages[at:])
		s.Messages[at] = msg
	case "assistant_delta", "thinking_delta", "tester_delta", "assistant_end", "thinking_end", "tester_end":
		if m := s.find(e.ID); m != nil {
			m.Text += Visible(e.Text)
			m.Live = step == "delta"
		}
	case "tool_use":
		if e.ToolName == "TodoWrite" {
			s.plan(e.ToolInput)
			return
		}
		t := c.tool(e.ToolName, e.ToolInput)
		t.Open = s.Tools
		s.Messages = append(s.Messages, Message{ID: e.ToolID, Role: "tool", Tool: t})
	case "tool_result":
		if m := s.find(e.ToolID); m != nil && m.Tool != nil {
			m.Tool.Running, m.Tool.OK, m.Tool.Ms, m.Tool.Error, m.Tool.Output, m.Tool.Denied = false, e.OK, e.Ms, e.Error, english(e.Output), e.Denied
			m.Tool.Lines, m.Tool.More, m.Tool.Cut = e.Lines, e.More, e.Cut
			m.Tool.Stopped = !e.OK && s.stopping
		}
	case "approval_request":
		c.ask(s, &Approval{Action: Action{e.ToolID, e.Tool, e.Input}, Request: e.ID, Next: e.Next, Risk: e.Risk, Shown: time.Now()})
	case "question_request":
		if e.ID != "" && len(e.Questions) > 0 {
			s.Asking = &Asking{ID: e.ID, List: e.Questions, Shown: time.Now()}
		}
	case "notice":
		if e.Max > 0 {
			e.Args = []string{strconv.Itoa(e.Attempt), strconv.Itoa(e.Max)}
		}
		s.note(Text(e.Code, e.Text, e.Args...))
	case "error":
		s.Messages = append(s.Messages, Message{Role: "system", Text: Visible(Text(e.Code, e.Error, e.Args...))})
		s.giveBack()
	case "result":
		s.Busy, s.Approval, s.given, s.single = false, nil, nil, nil
		if e.Duration > 0 { // compactar não tem tempo nem linha de fim
			text := c.Label() + " · " + Duration(time.Duration(e.Duration)*time.Millisecond)
			if s.stopping {
				text += " · stopped"
			} else if !e.Success {
				text += " · did not finish"
			}
			s.Messages = append(s.Messages, Message{Role: "end", Text: Visible(text)})
		}
		s.stopping = false
		if e.Cost > 0 {
			s.Cost = fmt.Sprintf("$%.4f%s", e.Cost, map[string]string{"plan": " · subscription", "extra": " · extra usage"}[e.Billing])
		}
	}
}

// plan troca o painel pelo retrato que o servidor mandou; não é uma ferramenta à espera de resultado.
func (s *State) plan(input map[string]any) {
	rows, _ := input["todos"].([]any)
	names := map[float64]string{}
	field := func(row any, key string) string {
		item, _ := row.(map[string]any)
		text, _ := item[key].(string)
		return Visible(text)
	}
	for _, row := range rows {
		if item, _ := row.(map[string]any); item != nil {
			if id, ok := item["id"].(float64); ok {
				names[id] = field(row, "task")
			}
		}
	}
	s.Tasks = nil
	for _, row := range rows {
		task := Task{Content: field(row, "task"), Status: field(row, "status")}
		if task.Content == "" {
			task.Content = field(row, "content")
		}
		if task.Content == "" {
			continue
		}
		if why := field(row, "blockReason"); why != "" {
			task.Blocked = "blocked: " + why
		} else if item := row.(map[string]any); item["blocked"] == true {
			var by []string
			ids, _ := item["blockedBy"].([]any)
			for _, id := range ids {
				if n, ok := id.(float64); ok && names[n] != "" {
					by = append(by, names[n])
				}
			}
			task.Blocked = strings.TrimSuffix("blocked by "+strings.Join(by, ", "), " by ")
		}
		s.Tasks = append(s.Tasks, task)
	}
}

// giveBack devolve ao campo a mensagem que o servidor não recebeu.
func (s *State) giveBack() {
	if s.saying != "" {
		s.Draft, s.saying = s.saying, ""
	}
}

// TakeDraft junta o texto devolvido ao que já está no campo.
func (s *State) TakeDraft(field string) (string, bool) {
	if s.Draft == "" {
		return field, false
	}
	text := strings.TrimSpace(s.Draft + "\n" + field)
	s.Draft = ""
	return text, true
}

func (s *State) find(id string) *Message {
	for i := len(s.Messages) - 1; i >= 0; i-- {
		if s.Messages[i].ID == id {
			return &s.Messages[i]
		}
	}
	return nil
}

// Detail é a saída ou o erro, mostrados ao abrir a ferramenta.
func (t *Tool) Detail() string {
	out := t.Output
	if out == "" {
		out = t.Error
	}
	if t.Stopped {
		out = "stopped by you"
	}
	if out == "" && t.Running {
		out = "still running…"
	} else if out == "" {
		out = "(no output)"
	}
	return Visible(out)
}

// Toggle abre ou fecha uma ferramenta, um raciocínio ou um grupo; ToggleTools, tudo de uma vez.
func (s *State) Toggle(id string) {
	if m := s.find(id); m != nil && m.Tool != nil {
		m.Tool.Open = !m.Tool.Open
		if m.Tool.load == failed { // abrir de novo tenta de novo
			m.Tool.load = idle
		}
		return
	}
	if s.open == nil {
		s.open = map[string]bool{}
	}
	s.open[id] = !s.open[id]
}

// Opened diz se um grupo ou raciocínio está aberto.
func (s *State) Opened(id string) bool { return s.open[id] != s.Tools }

// Folded diz se a pessoa recolheu um grupo de ferramentas; eles nascem abertos.
func (s *State) Folded(id string) bool { return s.open[id] }

// Doing diz o que está acontecendo agora.
func (s *State) Doing() string {
	last := Message{}
	for _, m := range s.Messages {
		if m.Live || m.Tool != nil && m.Tool.Running {
			last = m
		}
	}
	switch {
	case s.stopping:
		return "stopping"
	case s.Approval.Open(), s.Asking != nil:
		return "waiting for you"
	case last.Tool != nil:
		return "working"
	case last.Role == "assistant":
		return "writing"
	}
	return "thinking"
}

func (s *State) ToggleTools() {
	s.Tools, s.open = !s.Tools, nil
	for _, m := range s.Messages {
		if m.Tool != nil {
			m.Tool.Open = s.Tools
		}
	}
}

func command(in map[string]any) string {
	v, _ := in["command"].(string)
	return v
}

func target(in map[string]any) string {
	for _, k := range []string{"command", "file_path", "pattern", "path"} {
		if v, ok := in[k].(string); ok {
			first, _, _ := strings.Cut(v, "\n")
			return first
		}
	}
	return ""
}

// savedChoice reaproveita o modelo e o raciocínio escolhidos na TUI atual.
func savedChoice() (c struct{ Model, Effort string }) {
	// Sem arquivo ou com ele estragado, fica vazio e Open pede o modelo.
	dir, _ := os.UserConfigDir()
	raw, _ := os.ReadFile(filepath.Join(dir, "my-agent", "config.json"))
	_ = json.Unmarshal(raw, &c)
	return c
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func call(ctx context.Context, method, url string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader([]byte("{}")))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(out)
}
