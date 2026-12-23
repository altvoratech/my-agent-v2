package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/coder/websocket"
	"tui-teste/chat"
)

// screen é a tela inteira ligada a um servidor falso. O teste aperta teclas e lê o que chegou lá.
type screen struct {
	t *testing.T
	model
	got  chan map[string]any
	send chan string
	drop chan bool
}

const models = `{"models":[
	{"value":"a/um","provider":"a","id":"um","label":"Um","context":200000,"thinking":["low","high"]},
	{"value":"b/dois","provider":"b","id":"dois","label":"Dois","context":8000,"thinking":["off"],"billing":"per_token"}]}`

func newScreen(t *testing.T, w, h int) *screen {
	s := &screen{t: t, got: make(chan map[string]any, 50), send: make(chan string, 50), drop: make(chan bool)}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/models", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(models)) })
	mux.HandleFunc("/api/chats", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{"id":"c1"}`)) })
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		go func() {
			for {
				select {
				case raw := <-s.send:
					_ = ws.Write(ctx, websocket.MessageText, []byte(raw)) // se caiu, o teste estoura no prazo
				case <-s.drop:
					ws.CloseNow()
				case <-ctx.Done():
					return
				}
			}
		}()
		for {
			_, raw, err := ws.Read(ctx)
			if err != nil {
				return
			}
			var v map[string]any
			if json.Unmarshal(raw, &v) == nil {
				s.got <- v
			}
		}
	})
	srv := httptest.NewServer(mux)
	c, err := chat.Connect(context.Background(), srv.URL, "a/um", "high", "/home/x/projeto")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close(); srv.CloseClientConnections(); srv.Close() })
	s.model = newModel(c)
	s.do(tea.WindowSizeMsg{Width: w, Height: h})
	return s
}

func (s *screen) do(msg tea.Msg) {
	next, _ := s.Update(msg)
	s.model = next.(model)
}

// says entrega um evento do servidor e espera ele chegar à tela.
func (s *screen) says(raw string) {
	s.t.Helper()
	s.send <- raw
	s.pump()
}

// pump aplica o próximo evento da fila.
func (s *screen) pump() {
	s.t.Helper()
	select {
	case ev := <-s.chat.Events:
		s.do(received(ev))
		s.do(redraw{})
	case <-time.After(3 * time.Second):
		s.t.Fatal("nenhum evento chegou à tela")
	}
}

func (s *screen) next(kind string) map[string]any {
	s.t.Helper()
	for {
		select {
		case v := <-s.got:
			if v["type"] == kind {
				return v
			}
		case <-time.After(3 * time.Second):
			s.t.Fatal("o servidor não recebeu " + kind)
		}
	}
}

var codes = map[string]tea.KeyPressMsg{
	"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape}, "up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown},
	"pgup": {Code: tea.KeyPgUp}, "pgdown": {Code: tea.KeyPgDown}, "tab": {Code: tea.KeyTab}, "ctrl+c": {Code: 'c', Mod: tea.ModCtrl},
	"ctrl+o": {Code: 'o', Mod: tea.ModCtrl}, "ctrl+l": {Code: 'l', Mod: tea.ModCtrl}, "space": {Code: tea.KeySpace, Text: " "},
}

// press aperta teclas nomeadas ou digita o texto, com a proteção contra tecla acidental já vencida.
func (s *screen) press(keys ...string) {
	for _, k := range keys {
		s.settle()
		if msg, ok := codes[k]; ok {
			s.do(msg)
			continue
		}
		s.do(tea.PasteMsg{Content: k})
	}
}

// settle faz de conta que a janela já está aberta há tempo.
func (s *screen) settle() {
	s.typed, s.quiz.moved = time.Time{}, time.Time{}
	if a := s.state.Approval; a != nil {
		a.Shown = time.Time{}
	}
	if a := s.state.Asking; a != nil {
		a.Shown = time.Time{}
	}
}
