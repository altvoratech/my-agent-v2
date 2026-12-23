// my-agent-server fica entre as telas e o motor, restrito à máquina local.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"my-agent-server/internal/config"
	"my-agent-server/internal/server"
	"my-agent-server/internal/tasklist"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "digest" {
		if err := local(context.Background(), os.Args[1:], os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "my-agent-server:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "tasklist" {
		if err := tasks(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "policy" {
		if err := judge(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "my-agent-server: política:", err)
			os.Exit(1)
		}
		return
	}
	port := flag.Uint("port", 0, "porta local (0 escolhe uma porta livre)")
	var opts server.Options
	flag.StringVar(&opts.Motor, "motor", "", "script que liga o motor (padrão: ../../pi-sdk/core/entrada.mjs a partir do binário)")
	flag.StringVar(&opts.Web, "web", "", "pasta da tela compilada")
	flag.StringVar(&opts.DB, "db", "", "banco de conversas (padrão: chat.db no perfil)")
	flag.StringVar(&opts.Model, "modelo", "", "usa sempre este modelo (provedor/id), qualquer que seja o escolhido na tela")
	parent := flag.Bool("owned", false, "encerra quando a entrada padrão fecha e não há tela aberta")
	flag.Parse()
	if opts.Motor == "" {
		exe, _ := os.Executable() // vazio só muda o erro: o motor não é achado
		opts.Motor = engineScript(exe)
	}
	if flag.NArg() != 0 || *port > 65535 {
		flag.Usage()
		os.Exit(2)
	}
	dir := os.Getenv("LOG_DIR")
	if dir == "" {
		project, err := config.CurrentProject()
		if err != nil {
			fmt.Fprintln(os.Stderr, "my-agent-server:", err)
			os.Exit(1)
		}
		dir = filepath.Join(project.Profile, "logs")
	}
	if _, err := server.OpenLog(dir); err != nil {
		fmt.Fprintln(os.Stderr, "my-agent-server: log:", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *parent {
		opts.Activity = new(server.Activity)
		var cancel context.CancelFunc
		ctx, cancel = owned(ctx, os.Stdin, opts.Activity, 2*time.Second)
		defer cancel()
	}
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	if err == nil {
		fmt.Printf("http://%s\n", listener.Addr())
		err = serve(ctx, listener, opts)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "my-agent-server:", err)
		os.Exit(1)
	}
}

// engineScript parte do binário: nunca procurar código a executar na pasta do projeto aberto.
func engineScript(exe string) string {
	return filepath.Join(filepath.Dir(exe), "..", "..", "pi-sdk", "core", "entrada.mjs")
}

// tasks aplica uma mudança ao plano de tarefas; quem chama é o pi-sdk/core/ponte.ts.
func tasks(in io.Reader, out io.Writer) error {
	var v struct {
		State  tasklist.Snapshot
		Change tasklist.Change
	}
	if err := json.NewDecoder(in).Decode(&v); err != nil {
		return err
	}
	next, err := v.State.Apply(v.Change, time.Now().UTC())
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(next)
}

// owned encerra o servidor com a tela que o ligou, mesmo que ela seja morta: a entrada fecha junto.
// Se outra tela estiver usando, espera a última sair. O tempo quieto cobre quem está chegando ou reconectando.
func owned(ctx context.Context, parent io.Reader, a *server.Activity, quiet time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		_, _ = io.Copy(io.Discard, parent) // erro ou fim dão no mesmo: o dono saiu
		if a.Idle(ctx, quiet) {
			cancel()
		}
	}()
	return ctx, cancel
}

func serve(ctx context.Context, listener net.Listener, opts server.Options) error {
	handler, closeWeb := server.Web(ctx, listener.Addr().String(), opts)
	defer closeWeb()
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 90 * time.Second}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(drain); err != nil {
			srv.Close()
			return err
		}
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
