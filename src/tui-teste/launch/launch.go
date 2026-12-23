// Package launch liga o my-agent-server para a tela, ou usa o que já está aberto.
package launch

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Server é o servidor em uso pela tela.
type Server struct {
	URL    string
	Shared bool // outra tela o ligou
	hold   io.Closer
}

// Stop solta o servidor. Ele encerra sozinho quando não houver mais tela, então não há o que esperar.
func (s *Server) Stop() {
	if s.hold != nil {
		_ = s.hold.Close() // fechar duas vezes só devolve erro
	}
}

// Start usa o servidor que responde em addr. Se não houver, liga bin ali, na pasta dir.
// Se a porta for de outro programa, usa uma livre.
func Start(ctx context.Context, bin, addr, dir string) (*Server, error) {
	if _, err := os.Stat(bin); err != nil {
		return nil, fmt.Errorf("my-agent-server not found; build it with: go build -o %s .  (in src/my-agent-server)", bin)
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	switch probe(ctx, addr) {
	case ours:
		return &Server{URL: "http://" + addr, Shared: true}, nil
	case taken:
		return spawn(ctx, bin, "0", dir)
	}
	s, err := spawn(ctx, bin, port, dir)
	if err != nil && ctx.Err() == nil && probe(ctx, addr) == ours { // outra tela ligou primeiro
		return &Server{URL: "http://" + addr, Shared: true}, nil
	}
	return s, err
}

type owner int

const (
	free owner = iota
	ours
	taken
)

// probe diz quem responde no endereço. O Express não conhece /healthz.
func probe(ctx context.Context, addr string) owner {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+addr+"/healthz", nil)
	if err != nil {
		return taken
	}
	res, err := http.DefaultClient.Do(req)
	if errors.Is(err, syscall.ECONNREFUSED) {
		return free
	}
	if err != nil {
		return taken
	}
	defer res.Body.Close()
	var health struct{ Status string }
	if json.NewDecoder(io.LimitReader(res.Body, 1024)).Decode(&health) != nil || health.Status != "ok" {
		return taken
	}
	return ours
}

func spawn(ctx context.Context, bin, port, dir string) (*Server, error) {
	// O erro vai para um arquivo, e não para um pipe: o servidor pode viver mais que esta tela.
	log, err := os.CreateTemp("", "my-agent-server-")
	if err != nil {
		return nil, err
	}
	defer func() { log.Close(); _ = os.Remove(log.Name()) }() // sobra só um temporário
	cmd := exec.Command(bin, "-port", port, "-owned")
	cmd.Dir, cmd.Env, cmd.Stderr = dir, Env(os.Environ()), log
	detach(cmd)
	hold, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	ready := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(out).ReadString('\n') // sem linha, o servidor saiu: o motivo está no log
		ready <- strings.TrimSpace(line)
	}()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var url string
	select {
	case url = <-ready:
	case <-ctx.Done():
		_ = cmd.Process.Kill() // se já saiu, não há o que encerrar
	}
	if strings.HasPrefix(url, "http://") {
		go func() { _ = cmd.Wait() }() // só recolhe o processo; quem usa a tela vê a queda pela conexão
		return &Server{URL: url, hold: hold}, nil
	}
	_ = cmd.Wait() // o código de saída não diz mais que o log
	why, _ := os.ReadFile(log.Name())
	if text := strings.TrimSpace(string(why)); text != "" {
		return nil, fmt.Errorf("my-agent-server did not start:\n%s", text[max(0, len(text)-2000):])
	}
	if ctx.Err() != nil {
		return nil, fmt.Errorf("my-agent-server did not start: %w", ctx.Err())
	}
	return nil, errors.New("my-agent-server closed without saying why")
}

// passes são as variáveis que chegam ao servidor. Uma chave de API esquecida no terminal geraria cobrança.
var passes = []string{
	"PATH", "HOME", "USER", "LANG", "TERM", "TMPDIR", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS",
	"CIEL_DIR", "LOG_DIR", "MY_AGENT_DIR", "MY_AGENT_TOOLS", "MY_AGENT_SESSION_DIR",
}

// Env monta o ambiente do servidor a partir do ambiente da tela.
func Env(environ []string) []string {
	kept, home, profile := []string{}, "", ""
	for _, kv := range environ {
		k, v, _ := strings.Cut(kv, "=")
		if v == "" || !slices.Contains(passes, k) {
			continue
		}
		switch k {
		case "HOME":
			home = v
		case "MY_AGENT_DIR":
			profile = v
			continue
		}
		kept = append(kept, kv)
	}
	if profile == "" {
		profile = filepath.Join(home, ".my-agent")
	}
	// O pi usa o mesmo perfil e não procura atualização sozinho.
	return append(kept, "MY_AGENT_DIR="+profile, "PI_CODING_AGENT_DIR="+profile, "PI_OFFLINE=1")
}
