package chat

import (
	"context"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/coder/websocket"
)

// catalog atende o mínimo para abrir uma conversa com os modelos dados.
func catalog(t *testing.T, models string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/models":
			w.Write([]byte(`{"models":[` + models + `]}`))
		case "/ws":
			ws, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer ws.CloseNow()
			ws.Read(r.Context())
		default:
			w.Write([]byte(`{"id":"c1"}`))
		}
	}))
	t.Cleanup(func() { srv.CloseClientConnections(); srv.Close() })
	return srv.URL
}

const twoModels = `{"value":"anthropic/a","label":"A","billing":"per_token"},{"value":"b/b","label":"B"}`

// openWith chama Open com estes argumentos e esta escolha salva.
func openWith(t *testing.T, saved string, start Starter, args ...string) (*Client, error) {
	t.Helper()
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	if saved != "" {
		if err := os.MkdirAll(config+"/my-agent", 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(config+"/my-agent/config.json", []byte(saved), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	oldArgs, oldFlags := os.Args, flag.CommandLine
	t.Cleanup(func() { os.Args, flag.CommandLine = oldArgs, oldFlags })
	os.Args = append([]string{"my-agent"}, args...)
	flag.CommandLine = flag.NewFlagSet("my-agent", flag.ContinueOnError)
	c, err := Open(t.Context(), start)
	if err == nil {
		t.Cleanup(c.Close)
	}
	return c, err
}

func TestExplicitURLNeverStarts(t *testing.T) {
	never := func(context.Context, string) (string, error) {
		t.Error("started a server")
		return "", errors.New("no")
	}
	if _, err := openWith(t, "", never, "-url", catalog(t, twoModels), "-dir", t.TempDir()); err != nil {
		t.Fatal(err)
	}
}

func TestStartsServerInTheProject(t *testing.T) {
	url, dir, got := catalog(t, twoModels), t.TempDir(), ""
	c, err := openWith(t, "", func(_ context.Context, d string) (string, error) { got = d; return url, nil }, "-dir", dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != dir || c.Dir != dir {
		t.Fatalf("started in %q, client in %q, want %q", got, c.Dir, dir)
	}
	missing := func(context.Context, string) (string, error) {
		t.Error("started for a missing folder")
		return url, nil
	}
	if _, err = openWith(t, "", missing, "-dir", dir+"/none"); err == nil {
		t.Fatal("opened a missing folder")
	}
}

func TestFirstModel(t *testing.T) {
	for _, tc := range []struct {
		name, saved, model, warn string
		args                     []string
	}{
		{"nothing saved prefers one not billed by token", "", "b/b", "/model", nil},
		{"saved one is kept", `{"model":"anthropic/a"}`, "anthropic/a", "", nil},
		{"saved one is gone", `{"model":"claude-old"}`, "b/b", "claude-old", nil},
		{"asked by flag", `{"model":"b/b"}`, "anthropic/a", "", []string{"-model", "anthropic/a"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := openWith(t, tc.saved, nil, append(tc.args, "-url", catalog(t, twoModels), "-dir", t.TempDir())...)
			if err != nil {
				t.Fatal(err)
			}
			if c.Model != tc.model || tc.warn == "" && c.warn != "" || !strings.Contains(c.warn, tc.warn) {
				t.Fatalf("model %q, warning %q", c.Model, c.warn)
			}
		})
	}
	if _, err := openWith(t, "", nil, "-model", "x/none", "-url", catalog(t, twoModels), "-dir", t.TempDir()); err == nil || !strings.Contains(err.Error(), "b/b") {
		t.Fatalf("a wrong -model must list the options: %v", err)
	}
	if _, err := openWith(t, "", nil, "-url", catalog(t, ""), "-dir", t.TempDir()); err == nil || !strings.Contains(err.Error(), "my-agent login") {
		t.Fatalf("without models, say how to sign in: %v", err)
	}
}
