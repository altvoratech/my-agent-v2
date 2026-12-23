package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
	"my-agent-server/internal/rpc"
	"my-agent-server/internal/session"
	"my-agent-server/internal/tasklist"
)

// A TUI e a web do my-agent falam por /ws, no formato que o Express definiu
// (anthropic-sdk/web/server/types.ts). Aqui os eventos do pi viram as mensagens delas.

// peer é uma tela conectada.
type peer struct {
	out  chan []byte
	drop context.CancelFunc
}

// send nunca espera: tela travada é desconectada e, ao voltar, lê o histórico.
func (p *peer) send(raw []byte) {
	select {
	case p.out <- raw:
	default:
		p.drop()
	}
}

func packet(v object) []byte {
	raw, _ := json.Marshal(v)
	return raw
}

type block struct{ id, role, text string }

type ask struct {
	id, content, model, cwd, effort string
	compact, test                   bool
}

// room junta as telas abertas na mesma conversa e a fila de pedidos dela.
type room struct {
	h    *hub
	id   string
	work sync.Mutex // preso enquanto um pedido roda

	mu            sync.Mutex
	peers         map[*peer]bool
	queue         []ask
	running, gone bool
	busy          bool // há pedido sem "result"; a tela que chega precisa saber
	cancel        context.CancelCauseFunc
	open          *block // texto ou raciocínio em andamento
	waiting       []byte // aprovação ou pergunta sem resposta
	plan          []byte // último plano de tarefas
	asker         *chat  // quem espera a pessoa: a conversa ou o Tester

	// Só o turno em andamento usa os campos abaixo.
	model         string // provedor/id que está respondendo
	spoke         bool
	failed        bool
	tester, gap   bool              // relatório do Tester; gap separa os blocos de texto
	calls         map[string]string // id da chamada → id gravado
	input, output int
	cost          float64
	billing       string // quem paga: plan, extra ou vazio (chave)
}

func (h *hub) room(id string) *room {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[id]
	if r == nil {
		r = &room{h: h, id: id, peers: map[*peer]bool{}}
		h.rooms[id] = r
	}
	return r
}

// forget encerra o turno e o motor de uma conversa apagada.
func (h *hub) forget(id string) {
	r := h.room(id)
	r.mu.Lock()
	r.gone, r.queue = true, nil
	if r.cancel != nil {
		r.cancel(errAbort)
	}
	r.mu.Unlock()
	r.work.Lock()
	defer r.work.Unlock()
	h.mu.Lock()
	c := h.chats[id]
	delete(h.chats, id)
	delete(h.rooms, id)
	h.mu.Unlock()
	if c != nil {
		c.op.Lock()
		c.stop()
		c.op.Unlock()
	}
	if _, err := h.db.Exec(`DELETE FROM chats WHERE id=?`, id); err != nil {
		log.Print("apagar conversa: ", err)
	}
}

func (h *hub) socket(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(32 << 20)
	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()
	p := &peer{out: make(chan []byte, 4096), drop: cancel}
	go func() {
		defer cancel()
		beat := time.NewTicker(30 * time.Second)
		defer beat.Stop()
		for {
			var err error
			limit, done := context.WithTimeout(ctx, 40*time.Second)
			select {
			case <-ctx.Done():
				done()
				return
			case raw := <-p.out:
				err = conn.Write(limit, websocket.MessageText, raw)
			case <-beat.C:
				err = conn.Ping(limit)
			}
			done()
			if err != nil {
				return
			}
		}
	}()
	p.send(packet(object{"type": "connected", "message": "Connected to chat server"}))
	for {
		_, raw, err := conn.Read(ctx)
		if err != nil {
			break
		}
		if err = h.receive(p, raw); err != nil {
			p.send(packet(problemEvent(err)))
		}
	}
	h.mu.Lock()
	rooms := make([]*room, 0, len(h.rooms))
	for _, r := range h.rooms {
		rooms = append(rooms, r)
	}
	h.mu.Unlock()
	for _, r := range rooms {
		r.mu.Lock()
		delete(r.peers, p)
		r.mu.Unlock()
	}
}

func (h *hub) receive(p *peer, raw []byte) error {
	var in struct {
		Type, ChatID, Content, Model, CWD, Effort, EnhancedFrom, ID, Name, Args string
		Approved                                                                bool
		Answers                                                                 map[string]string
		Images                                                                  []json.RawMessage
	}
	if json.Unmarshal(raw, &in) != nil || !validID.MatchString(in.ChatID) {
		return failure("bad_message")
	}
	r := h.room(in.ChatID)
	switch in.Type {
	case "subscribe":
		return r.join(p)
	case "stop":
		r.mu.Lock()
		if r.cancel != nil {
			r.cancel(errAbort)
		}
		r.mu.Unlock()
	case "approval":
		if c := r.asked(); c == nil || !c.decide(in.ID, in.Approved) {
			return failure("approval_closed")
		}
	case "question_answer":
		if c := r.asked(); c == nil || !c.respond(in.ID, in.Answers) {
			return failure("question_closed")
		}
	case "command":
		if in.Name == "test" {
			cwd, err := h.workdir(in.ChatID, in.CWD)
			if err != nil {
				return err
			}
			return r.push(p, ask{test: true, content: in.Args, model: in.Model, cwd: cwd})
		}
		if in.Name != "compact" {
			return failure("unknown_command", in.Name)
		}
		return r.push(p, ask{compact: true})
	case "chat":
		if len(in.Images) > 0 {
			return failure("images_unsupported")
		}
		if strings.TrimSpace(in.Content) == "" {
			return failure("empty_message")
		}
		var found int
		if h.talks.QueryRow(`SELECT 1 FROM chats WHERE id=?`, in.ChatID).Scan(&found) != nil {
			return failure("chat_not_found")
		}
		cwd, err := h.workdir(in.ChatID, in.CWD)
		if err != nil {
			return err
		}
		a := ask{id: uuid(), content: in.Content, model: in.Model, cwd: cwd, effort: in.Effort}
		if err = r.push(p, a); err != nil {
			return err
		}
		_, err = h.talks.Exec(`UPDATE chats SET cwd=? WHERE id=?`, cwd, in.ChatID)
		if err == nil {
			_, err = h.talks.Exec(`INSERT INTO recent_projects(path,lastOpenedAt) VALUES(?,?) ON CONFLICT(path) DO UPDATE SET lastOpenedAt=excluded.lastOpenedAt`, cwd, isoNow())
		}
		if from, to := strings.TrimSpace(in.EnhancedFrom), strings.TrimSpace(in.Content); err == nil && from != "" && from != to {
			_, err = h.talks.Exec(`INSERT INTO prompt_examples(id,original,final,createdAt) VALUES(?,?,?,?)`, uuid(), from, to, isoNow())
		}
		return err
	}
	return nil
}

func (h *hub) workdir(chat, cwd string) (string, error) {
	if cwd == "" {
		_ = h.talks.QueryRow(`SELECT COALESCE(cwd,'') FROM chats WHERE id=?`, chat).Scan(&cwd)
	}
	if cwd == "" {
		return h.project.CWD, nil
	}
	path, err := filepath.EvalSymlinks(cwd)
	if err != nil || !filepath.IsAbs(path) {
		return "", failure("folder_not_found", cwd)
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		path = filepath.Dir(path)
	}
	return path, nil
}

func (r *room) asked() *chat {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.asker
}

func (c *chat) respond(id string, answers map[string]string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.asking == nil || c.asking.id != id {
		return false
	}
	c.asking.answer <- answers
	c.asking = nil
	return true
}

// decide responde à aprovação aberta. Uma resposta atrasada não vale para outra.
func (c *chat) decide(id string, allow bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	p := c.pending
	if p == nil || p.request["id"] != id || !time.Now().Before(p.expires) {
		return false
	}
	c.pending = nil
	if allow {
		p.answer <- "allow"
	} else {
		p.answer <- "deny"
	}
	return true
}

// join manda o histórico e, se houver turno em andamento, o que já apareceu dele.
func (r *room) join(p *peer) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.h.said(r.h.ctx, r.id)
	if err != nil {
		return err
	}
	p.send(packet(object{"type": "history", "messages": list, "tools": r.used(), "busy": r.busy, "chatId": r.id}))
	if r.open != nil {
		p.send(r.start(r.open))
		p.send(r.delta(r.open, r.open.text))
	}
	if r.plan != nil {
		p.send(r.plan)
	}
	if r.waiting != nil {
		p.send(r.waiting)
	}
	r.peers[p] = true
	return nil
}

func (r *room) push(p *peer, a ask) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gone {
		return failure("chat_deleted")
	}
	said := !a.compact && !a.test
	if said {
		if err := r.h.say(a.id, r.id, "user", a.content, ""); err != nil {
			log.Print("gravar mensagem: ", err)
			return failure("message_not_saved")
		}
	}
	r.peers[p] = true
	if said {
		r.tell(object{"type": "user_message", "content": a.content})
	}
	r.queue = append(r.queue, a)
	r.busy = true
	if !r.running {
		r.running = true
		r.h.turns.Go(r.loop)
	}
	return nil
}

// tell exige r.mu preso.
func (r *room) tell(v object) {
	v["chatId"] = r.id
	if v["type"] == "result" {
		r.busy = len(r.queue) > 0
	}
	raw := packet(v)
	for p := range r.peers {
		p.send(raw)
	}
}

func (r *room) broadcast(v object) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tell(v)
}

func (r *room) loop() {
	for r.step() {
	}
}

func (r *room) step() bool {
	r.work.Lock()
	defer r.work.Unlock()
	r.mu.Lock()
	if len(r.queue) == 0 || r.gone || r.h.ctx.Err() != nil {
		r.running = false
		r.mu.Unlock()
		return false
	}
	a := r.queue[0]
	r.queue = r.queue[1:]
	r.busy = true
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	defer context.AfterFunc(r.h.ctx, func() { cancel(errShutdown) })()
	r.cancel = cancel
	r.mu.Unlock()

	r.spoke, r.calls, r.input, r.output, r.cost, r.billing = false, map[string]string{}, 0, 0, 0, ""
	r.tester, r.gap, r.failed = a.test, false, false
	serve := r.serve
	if a.test {
		serve = r.test
	}
	if err := serve(ctx, a); err != nil {
		if ctx.Err() == nil {
			r.problem(err)
		}
		r.broadcast(object{"type": "result", "success": false})
	}
	r.mu.Lock()
	r.cancel, r.asker = nil, nil
	r.mu.Unlock()
	return true
}

// serve só devolve erro do que falhou antes de o turno começar.
func (r *room) serve(ctx context.Context, a ask) error {
	h := r.h
	setup, done := context.WithTimeout(ctx, 30*time.Second)
	defer done()
	if a.compact {
		var err error
		if a.cwd, err = h.workdir(r.id, ""); err != nil {
			return err
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := h.db.ExecContext(setup, `INSERT OR IGNORE INTO chats(id,cwd,session,created,updated,saved) VALUES(?,?,?,?,?,0)`, r.id, a.cwd, uuid(), now, now); err != nil {
		return err
	}
	c, err := h.lookup(setup, r.id)
	if err != nil {
		return err
	}
	c.op.Lock()
	defer c.release()
	if c.busy {
		return failure("chat_busy")
	}
	if c.cwd != a.cwd {
		// O pi prende a sessão à pasta: pasta nova, sessão nova, com o histórico junto.
		sid := uuid()
		if _, err = h.db.ExecContext(setup, `UPDATE chats SET cwd=?,session=?,saved=0 WHERE id=?`, a.cwd, sid, r.id); err != nil {
			return err
		}
		c.stop()
		c.cwd, c.sid, c.file, c.saved = a.cwd, sid, "", false
	}
	mode := c.mode
	state, err := h.connect(setup, c)
	if err != nil {
		return failure("engine_failed", err.Error())
	}
	fresh := c.revision == nil
	if a.compact {
		if fresh {
			return failure("nothing_to_compact")
		}
		long, end := context.WithTimeout(ctx, 5*time.Minute)
		defer end()
		if err = c.client.Compact(long); err != nil {
			return err
		}
		if err = h.save(c, ""); err != nil {
			return err
		}
		r.broadcast(object{"type": "notice", "level": "success", "code": "compacted", "text": "Contexto compactado"})
		r.broadcast(object{"type": "result", "success": true})
		return nil
	}
	if fresh && mode != "" && mode != "build" {
		// A sessão nova nasce em "build"; não pode afrouxar o modo escolhido.
		if _, err = c.client.Prompt(setup, "/ciel modo "+mode, nil); err != nil {
			return err
		}
	}
	if h.model != "" {
		a.model = h.model
	}
	model, err := choose(setup, c.client, state, a.model)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.model, r.asker = model, c
	r.mu.Unlock()
	if a.effort != "" {
		if err = c.client.SetEffort(setup, a.effort); err != nil {
			return err
		}
	}
	prompt := a.content
	if fresh {
		if prompt, err = r.recap(setup, a); err != nil {
			return err
		}
	}
	h.run(ctx, c, r.translate, true, a.content, prompt, model)
	return nil
}

// choose recusa modelo ausente: trocar em silêncio poderia sair mais caro.
func choose(ctx context.Context, client *rpc.Client, state session.State, want string) (string, error) {
	current := ""
	if state.Model != nil {
		current = state.Model.Provider + "/" + state.Model.ID
		if want == "" || want == state.Model.ID || want == current {
			return current, nil
		}
	}
	if want == "" {
		return "", failure("no_model")
	}
	info, err := client.WebState(ctx)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(info.Models, func(m rpc.Model) bool { return m.ID == want || m.Provider+"/"+m.ID == want })
	if i < 0 {
		_, id, _ := strings.Cut(want, "/")
		if j := slices.IndexFunc(info.Models, func(m rpc.Model) bool { return m.ID == id }); j >= 0 {
			return "", failure("model_suggestion", want, info.Models[j].Provider+"/"+id)
		}
		return "", failure("model_not_found", want)
	}
	m := info.Models[i]
	return m.Provider + "/" + m.ID, client.SetModel(ctx, m.Provider, m.ID)
}

// recap junta a conversa anterior quando a sessão do motor começa do zero.
func (r *room) recap(ctx context.Context, a ask) (string, error) {
	rows, err := r.h.talks.QueryContext(ctx, `SELECT role,content FROM messages WHERE chatId=? AND role IN ('user','assistant','tester')
		AND rowid<(SELECT rowid FROM messages WHERE id=?) ORDER BY timestamp,rowid`, r.id, a.id)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var role, content string
		if err = rows.Scan(&role, &content); err != nil {
			return "", err
		}
		lines = append(lines, map[string]string{"user": "Usuário", "assistant": "Assistente", "tester": "Tester"}[role]+": "+content)
	}
	if err = rows.Err(); err != nil || len(lines) == 0 {
		return a.content, err
	}
	return "[Contexto da conversa até aqui:\n" + strings.Join(lines, "\n") + "\n]\n\n" + a.content, nil
}

func (r *room) store(id, role, content, agent string) {
	if err := r.h.say(id, r.id, role, content, agent); err != nil {
		log.Print("gravar ", role, ": ", err)
	}
}

func (r *room) problem(err error) {
	r.store(uuid(), "error", err.Error(), "")
	r.broadcast(problemEvent(err))
}

func (r *room) start(b *block) []byte {
	v := object{"type": b.role + "_start", "id": b.id, "chatId": r.id}
	if b.role == "assistant" {
		v["agentName"] = "Ciel · " + r.model
	}
	if b.role == "tester" {
		v["turn"] = true // aqui o Tester ocupa a vez: dá para parar e termina em "result"
	}
	return packet(v)
}

func (r *room) delta(b *block, text string) []byte {
	return packet(object{"type": b.role + "_delta", "id": b.id, "text": text, "chatId": r.id})
}

func (r *room) write(role, text string) {
	if r.tester {
		// O relatório é um bloco só; o que o modelo pensa não entra nele.
		if role != "tester" && role != "assistant" {
			return
		}
		if role = "tester"; r.gap && text != "" {
			r.gap, text = false, "\n\n"+text
		}
	}
	if r.open != nil && r.open.role != role {
		r.close()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.open == nil {
		r.open = &block{id: uuid(), role: role}
		for p := range r.peers {
			p.send(r.start(r.open))
		}
	}
	r.open.text += text
	for p := range r.peers {
		p.send(r.delta(r.open, text))
	}
}

// pause separa o que veio antes de uma ferramenta: outro bloco na conversa,
// outro parágrafo no relatório do Tester.
func (r *room) pause() {
	if r.tester {
		r.gap = r.open != nil && r.open.text != ""
		return
	}
	r.close()
}

// close grava o bloco, inclusive o que ficou pela metade ao parar.
func (r *room) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	b := r.open
	if b == nil {
		return
	}
	r.open = nil
	agent := ""
	if b.role == "assistant" {
		agent = "Ciel · " + r.model
	}
	if b.role != "tester" || b.text != "" {
		r.store(b.id, b.role, b.text, agent)
	}
	r.tell(object{"type": b.role + "_end", "id": b.id, "success": !r.failed})
}

func (r *room) translate(t *turn, kind string, v any) error {
	e, ok := v.(event)
	if !ok {
		return nil
	}
	text := func(key string) string { s, _ := e[key].(string); return s }
	switch kind {
	case "thinking_delta":
		r.write("thinking", text("delta"))
	case "text_delta":
		r.spoke = true
		r.write("assistant", text("delta"))
	case "usage":
		r.pause()
		n := func(key string) int { i, _ := e[key].(int); return i }
		// A entrada da última chamada é o contexto ocupado; a saída se soma.
		r.input = n("input") + n("cacheRead") + n("cacheWrite")
		r.output += n("output")
		cost, _ := e["costTotal"].(float64)
		r.cost += cost
		r.billing = text("billing")
	case "assistant_text":
		if !r.spoke {
			r.write("assistant", text("text"))
		}
		r.pause()
		r.spoke = false
	case "tool_start":
		r.pause()
		input, _ := e["input"].(object)
		if text("name") == "ask_question" || text("name") == "tasklist" {
			break // têm cartão e painel próprios
		}
		if r.tester {
			if text("name") == "bash" {
				r.broadcast(object{"type": "tester_tool", "id": r.open.id, "command": input["command"]})
			}
			break
		}
		r.toolStart(t.id, text("toolCallId"), text("name"), input)
	case "tool_end":
		if _, ok := r.calls[text("toolCallId")]; ok {
			r.toolEnd(text("toolCallId"), e, t.result)
		}
		if t.tasks != nil {
			r.tasks(t.tasks)
		}
		t.result, t.tasks = "", nil
	case "question_request":
		r.pause()
		r.wait(object{"type": "question_request", "id": e["id"], "questions": e["questions"]})
	case "question_answer":
		r.mu.Lock()
		r.waiting = nil
		r.mu.Unlock()
	case "approval_request":
		r.pause()
		name, input := translateTool(text("tool"), t.args)
		r.wait(object{"type": "approval_request", "id": e["id"], "tool": name, "input": input, "risk": t.risk, "toolId": t.asked, "next": t.next()})
	case "approval_decision":
		r.mu.Lock()
		r.waiting = nil
		if text("outcome") == "cancel" && text("by") == "none" {
			r.tell(object{"type": "notice", "level": "info", "code": "approval_expired", "text": "A aprovação expirou e a ação foi negada"})
		}
		r.mu.Unlock()
	case "provider_retry":
		if text("phase") == "start" {
			r.broadcast(object{"type": "notice", "level": "info", "code": "provider_retry", "attempt": e["attempt"], "max": e["maxAttempts"], "text": fmt.Sprintf("O provedor falhou; tentativa %v de %v", e["attempt"], e["maxAttempts"])})
		}
	case "session_compact":
		if text("phase") == "end" {
			r.broadcast(object{"type": "notice", "level": "success", "code": "compacted", "text": "Contexto compactado"})
		}
	case "turn_error":
		r.failed = true
		r.close()
		r.problem(coded{text: text("error")})
	case "turn_end":
		r.failed = text("outcome") != "ok"
		r.close()
		r.broadcast(object{"type": "result", "success": text("outcome") == "ok", "cost": r.cost, "billing": r.billing, "duration": e["ms"], "inputTokens": r.input, "outputTokens": r.output})
	}
	return nil
}

// next lista o que o modelo pediu na mesma mensagem, depois da ferramenta em revisão. O motor
// pergunta uma por vez; com a lista, a tela pode mostrar todas juntas.
func (t *turn) next() []object {
	out := []object{}
	i := slices.IndexFunc(t.batch, func(c toolCall) bool { return c.Type == "toolCall" && c.ID == t.asked })
	if t.asked == "" || i < 0 {
		return out
	}
	for _, c := range t.batch[i+1:] {
		if c.Type != "toolCall" || c.Name == "ask_question" || c.Name == "tasklist" {
			continue // têm cartão e painel próprios
		}
		name, input := translateTool(c.Name, c.Arguments)
		out = append(out, object{"id": c.ID, "tool": name, "input": input})
	}
	return out
}

// wait mostra o que espera a pessoa, também às telas que chegarem depois.
func (r *room) wait(v object) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tell(v)
	r.waiting = packet(v)
}

// tasks manda o plano no formato que os painéis já desenham (TodoWrite).
func (r *room) tasks(list []tasklist.Task) {
	todos := []object{}
	for _, task := range list {
		todos = append(todos, todo(task))
	}
	v := object{"type": "tool_use", "toolName": "TodoWrite", "toolId": uuid(), "toolInput": object{"todos": todos}}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tell(v)
	r.plan = packet(v)
}

// todo leva o texto pronto das telas atuais ("content") e os dados soltos, para a tela que escreve o seu.
func todo(task tasklist.Task) object {
	v := object{"content": task.Content, "status": task.Status, "task": task.Content, "id": task.ID}
	if task.Status != tasklist.Blocked {
		return v
	}
	why := task.BlockReason
	if why == "" {
		why = "espera " + strings.Trim(strings.ReplaceAll(fmt.Sprint(task.BlockedBy), " ", ", "), "[]")
	} else {
		v["blockReason"] = why
	}
	if len(task.BlockedBy) > 0 {
		v["blockedBy"] = task.BlockedBy
	}
	v["content"], v["status"], v["blocked"] = task.Content+" (bloqueada: "+why+")", tasklist.Pending, true
	return v
}

func (r *room) toolStart(turn, call, name string, input object) {
	name, input = translateTool(name, input)
	full, _ := json.Marshal(input)
	saved, _ := json.Marshal(persisted("", input))
	id := uuid()
	r.calls[call] = id
	// A TUI monta esta mesma linha ao vivo; gravada, ela volta ao reabrir a conversa.
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store(id, "tool", name+"("+short(string(saved), 100)+")", "")
	if _, err := r.h.talks.Exec(`INSERT INTO tool_calls(id,turnId,name,input) VALUES(?,?,?,?)`, id, turn, name, string(saved)); err != nil {
		log.Print("gravar ferramenta: ", err)
	}
	r.tell(object{"type": "tool_use", "toolName": name, "toolId": id, "toolInput": json.RawMessage(full), "tracked": true})
}

func (r *room) toolEnd(call string, e event, output string) {
	if detail, ok := e["detail"].(string); ok && output == "" {
		output = detail
	}
	name, _ := e["name"].(string)
	name, _ = translateTool(name, object{})
	id, whole := r.calls[call], output
	output = excerpt(name, whole)
	if _, err := r.h.talks.Exec(`UPDATE tool_calls SET output=?,isError=?,ms=? WHERE id=?`, output, e["isError"], e["ms"], id); err != nil {
		log.Print("gravar resultado: ", err)
	}
	lines, more := measure(name, whole)
	cut := output != whole
	if cut {
		if _, err := r.h.talks.Exec(`INSERT OR REPLACE INTO tool_outputs(id,output,lines,more) VALUES(?,?,?,?)`, id, whole, lines, more); err != nil {
			log.Print("gravar saída inteira: ", err)
			cut = false // sem ela, a tela não teria o que abrir
		}
	}
	failed, _ := e["isError"].(bool)
	v := outcome(name, output, failed, lines, more, cut)
	v["type"], v["toolId"], v["ms"] = "tool_result", id, e["ms"]
	r.broadcast(v)
}

// outcome é o resultado como a tela o recebe, ao vivo e ao reabrir. Com cut, output é só um
// trecho, e o resto está em /api/tools/{id}.
func outcome(name, output string, failed bool, lines, more int, cut bool) object {
	v := object{"ok": !failed, "output": output, "lines": lines}
	if more > 0 {
		v["more"] = more
	}
	if cut {
		v["cut"] = true
	}
	if failed {
		v["error"] = why(name, output)
		if by := denied(output); by != "" {
			v["denied"] = by
		}
	}
	return v
}

// Avisos que o read do pi põe no fim quando não leu o arquivo até o fim.
var (
	restLines = regexp.MustCompile(`\n\n\[(\d+) more lines in file\. Use offset=\d+ to continue\.\]$`)
	showLines = regexp.MustCompile(`\n\n\[Showing lines \d+-(\d+) of (\d+)[^\]\n]*\]$`)
)

// measure conta as linhas da saída e, no read, quantas do arquivo ficaram sem ler. O pi conta como
// linha o vazio depois da quebra final, que quase todo arquivo tem; aqui ele não conta.
func measure(name, output string) (lines, more int) {
	if name == "Read" {
		if m := restLines.FindStringSubmatch(output); m != nil {
			rest, _ := strconv.Atoi(m[1]) // só dígitos
			more = max(0, rest-1)
			output = strings.TrimSuffix(output, m[0])
		} else if m := showLines.FindStringSubmatch(output); m != nil {
			last, _ := strconv.Atoi(m[1]) // só dígitos
			all, _ := strconv.Atoi(m[2])  // idem
			more = max(0, all-last-1)
			output = strings.TrimSuffix(output, m[0])
		}
	}
	if output = strings.TrimSuffix(output, "\n"); output == "" {
		return 0, more
	}
	return strings.Count(output, "\n") + 1, more
}

// wholeOutput devolve a saída inteira de uma ferramenta, para quem a abriu na tela.
func (h *hub) wholeOutput(w http.ResponseWriter, r *http.Request) {
	var output string
	err := h.talks.QueryRowContext(r.Context(), `SELECT COALESCE(o.output,t.output,'') FROM tool_calls t LEFT JOIN tool_outputs o ON o.id=t.id WHERE t.id=?`, r.PathValue("id")).Scan(&output)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "ferramenta não encontrada")
		return
	}
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	respond(w, 200, object{"output": output})
}

// excerpt corta o resultado para guardar e mostrar. No bash, o que importa (o erro,
// o resumo dos testes) costuma vir no fim, então ficam o começo e o fim.
func excerpt(name, output string) string {
	const limit, head = 2048, 512
	if name != "Bash" || len(output) <= limit {
		return persisted("", output).(string)
	}
	from, to := head, len(output)-(limit-head)
	for from > 0 && !utf8.RuneStart(output[from]) {
		from--
	}
	for to < len(output) && !utf8.RuneStart(output[to]) {
		to++
	}
	return fmt.Sprintf("%s\n… [%d bytes no original]\n%s", output[:from], len(output), output[to:])
}

// why resume a falha em uma linha. No bash, o motivo (código de saída) vem no fim.
func why(name, output string) string {
	list := strings.Split(strings.TrimSpace(output), "\n")
	if name == "Bash" {
		return short(strings.TrimSpace(list[len(list)-1]), 200)
	}
	return short(strings.TrimSpace(list[0]), 200)
}

// used devolve as ferramentas da conversa, para a tela remontar as linhas ao reabrir.
func (r *room) used() object {
	out := object{}
	rows, err := r.h.talks.QueryContext(r.h.ctx, `SELECT t.id,t.name,t.input,COALESCE(t.output,''),t.isError,t.ms,o.lines,o.more FROM tool_calls t JOIN messages m ON m.id=t.id LEFT JOIN tool_outputs o ON o.id=t.id WHERE m.chatId=?`, r.id)
	if err != nil {
		log.Print("ler ferramentas: ", err)
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, input, output string
		var failed sql.NullBool
		var ms, lines, more sql.NullInt64
		if err = rows.Scan(&id, &name, &input, &output, &failed, &ms, &lines, &more); err != nil {
			log.Print("ler ferramentas: ", err)
			return out
		}
		v := object{}
		if ms.Valid {
			n, rest := int(lines.Int64), int(more.Int64)
			if !lines.Valid {
				n, rest = measure(name, output)
			}
			v = outcome(name, output, failed.Bool, n, rest, lines.Valid)
			v["ms"] = ms.Int64
		} else {
			v["running"] = r.busy
		}
		v["name"], v["input"] = name, json.RawMessage(input)
		out[id] = v
	}
	return out
}

var toolNames = map[string]string{"read": "Read", "write": "Write", "edit": "Edit", "bash": "Bash", "grep": "Grep", "find": "Glob", "ls": "LS"}

// translateTool troca nomes e campos do pi pelos que as telas conhecem.
func translateTool(name string, input object) (string, object) {
	known, ok := toolNames[name]
	if !ok {
		return name, input
	}
	out := object{}
	for k, v := range input {
		out[k] = v
	}
	if path, ok := out["path"]; ok && (name == "read" || name == "write" || name == "edit") {
		out["file_path"] = path
		delete(out, "path")
	}
	if edits, ok := out["edits"].([]any); ok && name == "edit" {
		// O cartão mostra um antes e um depois; várias trocas entram em sequência.
		var before, after []string
		for _, item := range edits {
			edit, _ := item.(object)
			before = append(before, fmt.Sprint(edit["oldText"]))
			after = append(after, fmt.Sprint(edit["newText"]))
		}
		out["old_string"], out["new_string"] = strings.Join(before, "\n"), strings.Join(after, "\n")
		delete(out, "edits")
	}
	return known, out
}
