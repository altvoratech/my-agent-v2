package chat

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// toolServer entrega a saída inteira de uma ferramenta e conta os pedidos.
func toolServer(t *testing.T, status int) (*Client, *atomic.Int64) {
	t.Helper()
	asked := new(atomic.Int64)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/models":
			fmt.Fprint(w, `{"models":[`+twoModels+`]}`)
		case r.URL.Path == "/ws":
			ws, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer ws.CloseNow()
			_, _, _ = ws.Read(r.Context()) // só segura a conexão
		case strings.HasPrefix(r.URL.Path, "/api/tools/"):
			asked.Add(1)
			w.WriteHeader(status)
			fmt.Fprintf(w, `{"output":"whole %s"}`, strings.TrimPrefix(r.URL.Path, "/api/tools/"))
		default:
			fmt.Fprint(w, `{"id":"c1"}`)
		}
	}))
	c, err := Connect(t.Context(), srv.URL, "b/b", "", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close(); srv.CloseClientConnections(); srv.Close() })
	return c, asked
}

func cutTool(c *Client, s *State, id string) {
	c.Apply(s, []byte(`{"type":"tool_use","toolId":"`+id+`","toolName":"Bash","toolInput":{"command":"x"}}`))
	c.Apply(s, []byte(`{"type":"tool_result","toolId":"`+id+`","ok":true,"output":"part","lines":900,"cut":true}`))
}

// wait aplica os eventos até a condição valer.
func wait(t *testing.T, c *Client, s *State, ok func() bool) {
	t.Helper()
	end := time.After(3 * time.Second)
	for !ok() {
		select {
		case e := <-c.Events:
			e(s)
		case <-end:
			t.Fatal("the expected event did not arrive")
		}
	}
}

func TestLoadsWholeOutputOnce(t *testing.T) {
	c, asked := toolServer(t, 200)
	s := &State{}
	cutTool(c, s, "a")
	cutTool(c, s, "b")
	c.Load(s)
	time.Sleep(50 * time.Millisecond)
	if n := asked.Load(); n != 0 {
		t.Fatalf("%d requests with everything closed", n)
	}
	s.Toggle("a")
	c.Load(s)
	c.Load(s) // a tela chama a cada desenho
	wait(t, c, s, func() bool { return s.find("a").Tool.Output == "whole a" })
	c.Load(s)
	time.Sleep(50 * time.Millisecond)
	if n := asked.Load(); n != 1 || s.find("b").Tool.Output != "part" {
		t.Fatalf("%d requests; b has %q", n, s.find("b").Tool.Output)
	}
	s.ToggleTools()
	c.Load(s)
	wait(t, c, s, func() bool { return s.find("b").Tool.Output == "whole b" })
}

// Um servidor antigo não tem a rota: o trecho fica, com um aviso, e reabrir tenta de novo.
func TestLoadFailureKeepsThePart(t *testing.T) {
	c, asked := toolServer(t, 404)
	s := &State{}
	cutTool(c, s, "a")
	s.Toggle("a")
	c.Load(s)
	tool := s.find("a").Tool
	wait(t, c, s, func() bool { return tool.Partial() != "" && !strings.Contains(tool.Partial(), "loading") })
	if tool.Output != "part" {
		t.Fatalf("output became %q", tool.Output)
	}
	c.Load(s)
	s.Toggle("a")
	s.Toggle("a")
	c.Load(s)
	wait(t, c, s, func() bool { return asked.Load() == 2 })
}
