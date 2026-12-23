package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"my-agent-server/internal/server"
)

func TestLocalServerShutdown(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- serve(ctx, listener, server.Options{}) }()
	client := http.Client{Timeout: 5 * time.Second}
	response, err := client.Get("http://" + listener.Addr().String() + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("HTTP %d", response.StatusCode)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("servidor não encerrou após o cancelamento")
	}
}

// ownedServer liga um servidor com dono e devolve a entrada que o prende, o endereço e o canal do fim.
func ownedServer(t *testing.T) (parent io.Closer, url string, done chan error) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	in, out := io.Pipe()
	t.Cleanup(func() { out.Close() })
	t.Setenv("MY_AGENT_DIR", t.TempDir())
	opts := server.Options{Activity: new(server.Activity)}
	ctx, cancel := owned(t.Context(), in, opts.Activity, 200*time.Millisecond)
	t.Cleanup(cancel)
	done = make(chan error, 1)
	go func() { done <- serve(ctx, listener, opts) }()
	return out, "http://" + listener.Addr().String(), done
}

func ends(t *testing.T, done chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("o servidor não encerrou")
	}
}

func stays(t *testing.T, done chan error) {
	t.Helper()
	select {
	case <-done:
		t.Fatal("o servidor encerrou antes da hora")
	case <-time.After(700 * time.Millisecond):
	}
}

func TestOwnedStopsWithParent(t *testing.T) {
	parent, _, done := ownedServer(t)
	stays(t, done) // com o dono vivo, ficar sem tela não encerra
	parent.Close()
	ends(t, done)
}

func TestOwnedWaitsForLastScreen(t *testing.T) {
	parent, url, done := ownedServer(t)
	ws, _, err := websocket.Dial(t.Context(), "ws"+strings.TrimPrefix(url, "http")+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	parent.Close()
	stays(t, done)
	ws.CloseNow()
	ends(t, done)
}

// Uma tela que acabou de achar o servidor ainda não abriu o /ws.
func TestOwnedCountsRequests(t *testing.T) {
	parent, url, done := ownedServer(t)
	parent.Close()
	for range 6 {
		time.Sleep(100 * time.Millisecond)
		response, err := http.Get(url + "/healthz")
		if err != nil {
			t.Fatal("encerrou com pedidos chegando: ", err)
		}
		response.Body.Close()
	}
	ends(t, done)
}

func TestEngineScriptExists(t *testing.T) {
	exe, err := filepath.Abs("bin/my-agent-server")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(engineScript(exe)); err != nil {
		t.Fatal(err)
	}
}

func TestPolicyAnswersInOrder(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "projeto")
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", filepath.Join(root, "casa"))
	t.Setenv("TMPDIR", filepath.Join(root, "tmp"))
	var in, out strings.Builder
	for i, path := range []string{"nota.txt", ".env", filepath.Join(root, "vizinha/nota.txt")} {
		line, err := json.Marshal(map[string]any{"id": i + 1, "type": "evaluate", "history": []any{}, "call": map[string]any{
			"mode": "build", "builtin": true, "cwd": project, "root": project, "profile": filepath.Join(root, "perfil"),
			"tool": "write", "path": path, "permissionGate": true, "protectedPaths": true,
		}})
		if err != nil {
			t.Fatal(err)
		}
		in.Write(append(line, '\n'))
	}
	in.WriteString("{\"id\":4,\"type\":\"evaluate\"}\n{\"id\":5}\n{")
	if err := judge(strings.NewReader(in.String()), &out); err == nil {
		t.Error("pedido cortado passou sem erro")
	}
	var got []string
	for line := range strings.Lines(out.String()) {
		var v struct {
			ID       int
			Status   string
			Findings []struct{ Reason string }
		}
		if err := json.Unmarshal([]byte(line), &v); err != nil {
			t.Fatal(err)
		}
		if v.Status != "allow" && v.Status != "invalid" && (len(v.Findings) == 0 || v.Findings[0].Reason == "") {
			t.Errorf("%d: %s sem motivo", v.ID, v.Status)
		}
		got = append(got, fmt.Sprint(v.ID, " ", v.Status))
	}
	if want := "1 allow,2 deny,3 ask,4 deny,5 invalid"; strings.Join(got, ",") != want {
		t.Errorf("%q", got)
	}
}
