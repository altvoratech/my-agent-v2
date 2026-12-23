package launch

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Chamado com -port, este binário faz o papel do servidor.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "-port" {
		play()
		return
	}
	os.Exit(m.Run())
}

// play imita o contrato do my-agent-server: escreve o endereço, atende /healthz e sai quando a entrada fecha.
func play() {
	fs := flag.NewFlagSet("server", flag.ExitOnError)
	port := fs.Uint("port", 0, "")
	owned := fs.Bool("owned", false, "")
	_ = fs.Parse(os.Args[1:]) // ExitOnError já encerra
	if _, err := os.Stat("broken"); err == nil {
		fmt.Fprintln(os.Stderr, "log: no space left")
		os.Exit(1)
	}
	l, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if _, err := os.Stat("mute"); err == nil {
		time.Sleep(time.Minute)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", healthy)
	mux.HandleFunc("/env", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, strings.Join(os.Environ(), "\n")) })
	mux.HandleFunc("/dir", func(w http.ResponseWriter, _ *http.Request) { d, _ := os.Getwd(); fmt.Fprint(w, d) })
	go http.Serve(l, mux)
	fmt.Printf("http://%s\n", l.Addr())
	if !*owned {
		fmt.Fprintln(os.Stderr, "missing -owned")
		os.Exit(1)
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func healthy(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, `{"status":"ok"}`) }

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func start(t *testing.T, addr, dir string) *Server {
	t.Helper()
	s, err := Start(t.Context(), os.Args[0], addr, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	return s
}

func get(t *testing.T, url string) string {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return string(raw)
}

func gone(t *testing.T, url string) {
	t.Helper()
	for range 60 {
		res, err := http.Get(url + "/healthz")
		if err != nil {
			return
		}
		res.Body.Close()
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the server is still running")
}

func TestStartsWhenNothingAnswers(t *testing.T) {
	addr, dir := freeAddr(t), t.TempDir()
	s := start(t, addr, dir)
	if s.Shared || s.URL != "http://"+addr {
		t.Fatalf("%+v", s)
	}
	if got := get(t, s.URL+"/dir"); !strings.HasSuffix(got, dir) {
		t.Fatalf("started in %q, want %q", got, dir)
	}
	s.Stop()
	gone(t, s.URL)
}

func TestUsesRunningServer(t *testing.T) {
	addr := freeAddr(t)
	first, second := start(t, addr, t.TempDir()), start(t, addr, t.TempDir())
	if !second.Shared || second.URL != first.URL {
		t.Fatalf("%+v", second)
	}
	second.Stop()
	time.Sleep(200 * time.Millisecond)
	get(t, first.URL+"/healthz")
}

// O Express responde na mesma porta e não conhece /healthz.
func TestPortTakenByAnotherServer(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html>") }))
	defer other.Close()
	addr := strings.TrimPrefix(other.URL, "http://")
	s := start(t, addr, t.TempDir())
	if s.Shared || s.URL == other.URL {
		t.Fatalf("%+v", s)
	}
	get(t, s.URL+"/healthz")
}

func TestTwoAtOnce(t *testing.T) {
	addr := freeAddr(t)
	dirs := []string{t.TempDir(), t.TempDir(), t.TempDir()}
	got, errs := make([]*Server, 3), make([]error, 3)
	var all sync.WaitGroup
	for i := range got {
		all.Go(func() { got[i], errs[i] = Start(context.Background(), os.Args[0], addr, dirs[i]) })
	}
	all.Wait()
	owners := 0
	for i, s := range got {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		defer s.Stop()
		if s.URL != "http://"+addr {
			t.Fatalf("%+v", s)
		}
		if !s.Shared {
			owners++
		}
	}
	if owners != 1 {
		t.Fatalf("%d owners", owners)
	}
}

func TestEnvHidesKeys(t *testing.T) {
	got := Env([]string{"PATH=/bin", "HOME=/h", "ANTHROPIC_API_KEY=k", "OPENAI_API_KEY=k", "MY_AGENT_DIR=/p", "MY_AGENT_TOOLS=read", "LOG_DIR=/l", "SSH_AUTH_SOCK=/s"})
	for _, want := range []string{"PATH=/bin", "MY_AGENT_DIR=/p", "PI_CODING_AGENT_DIR=/p", "MY_AGENT_TOOLS=read", "LOG_DIR=/l", "PI_OFFLINE=1"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	if text := strings.Join(got, "\n"); strings.Contains(text, "=k") || strings.Contains(text, "SSH_") {
		t.Errorf("leaked: %v", got)
	}
	if got = Env([]string{"HOME=/h"}); !slices.Contains(got, "PI_CODING_AGENT_DIR=/h/.my-agent") || strings.Contains(strings.Join(got, "\n"), "MY_AGENT_TOOLS") {
		t.Errorf("default profile or tools: %v", got)
	}
	t.Setenv("ANTHROPIC_API_KEY", "synthetic")
	s := start(t, freeAddr(t), t.TempDir())
	if env := get(t, s.URL+"/env"); strings.Contains(env, "ANTHROPIC") || !strings.Contains(env, "PI_OFFLINE=1") {
		t.Errorf("the server received: %v", env)
	}
}

func TestServerNeverReady(t *testing.T) {
	dir := t.TempDir()
	touch(t, dir+"/broken")
	if _, err := Start(t.Context(), os.Args[0], freeAddr(t), dir); err == nil || !strings.Contains(err.Error(), "no space left") {
		t.Fatalf("the reason is missing: %v", err)
	}
	mute := t.TempDir()
	touch(t, mute+"/mute")
	addr := freeAddr(t)
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	if _, err := Start(ctx, os.Args[0], addr, mute); err == nil {
		t.Fatal("expected an error")
	}
	l, err := net.Listen("tcp4", addr) // só dá certo se o processo mudo foi encerrado
	if err != nil {
		t.Fatal("a process was left behind: ", err)
	}
	l.Close()
	if _, err := Start(t.Context(), dir+"/missing", freeAddr(t), dir); err == nil || !strings.Contains(err.Error(), "go build") {
		t.Fatalf("does not say how to build: %v", err)
	}
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}
