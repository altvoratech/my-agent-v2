package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Primeiro teste da ideia; o que vale hoje é server. Rode a partir desta pasta.
var (
	piCLI, _    = filepath.Abs("../../../pi-sdk/node_modules/@earendil-works/pi-coding-agent/dist/cli.js")
	servidor, _ = filepath.Abs("../../../server/bin/my-agent-server") // "policy" é a política
)

func ok(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func main() {
	aqui, err := os.Getwd()
	ok(err)
	base, err := os.MkdirTemp("", "ciel-rpc-")
	ok(err)
	// Ctrl+C também limpa a pasta temporária; o pi e a política recebem o mesmo sinal.
	para := make(chan os.Signal, 1)
	signal.Notify(para, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-para
		os.RemoveAll(base)
		fmt.Println()
		os.Exit(130)
	}()
	codigo := roda(aqui, base, len(os.Args) > 1 && os.Args[1] == "teste")
	os.RemoveAll(base)
	os.Exit(codigo)
}

func roda(aqui, base string, teste bool) int {
	p := func(s string) string { return filepath.Join(base, s) }
	for _, d := range []string{"projeto", "vizinha", "perfil", "casa", "tmp"} {
		ok(os.Mkdir(p(d), 0o700))
	}
	ok(os.WriteFile(p("projeto/a.txt"), []byte("lido pelo pi, mandado pelo Go\n"), 0o600))
	url, err := sobeModelo()
	ok(err)
	m, _ := json.Marshal(obj{"providers": obj{"teste": obj{"baseUrl": url, "apiKey": "x", "api": "openai-completions", "models": []obj{{"id": "falso"}}}}})
	ok(os.WriteFile(p("perfil/models.json"), m, 0o600))

	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + p("casa"), "TMPDIR=" + p("tmp"), "PI_OFFLINE=1"}
	c := &ciel{cwd: p("projeto"), perfil: p("perfil")}
	c.politica, err = abre(c.cwd, env, servidor, "policy")
	ok(err)
	c.pi, err = abre(c.cwd, env, "node", piCLI, "--mode", "rpc", "--agent-dir", c.perfil, "--no-session", "--no-extensions", "-e", filepath.Join(aqui, "ponte.ts"),
		"--no-skills", "--no-context-files", "--no-prompt-templates", "--no-themes", "--tools", "read,write", "--provider", "teste", "--model", "falso")
	ok(err)
	defer c.pi.fecha()
	if teste {
		return testa(c, p)
	}
	defer c.politica.fecha()

	tecla := bufio.NewScanner(os.Stdin)
	c.escreve = func(s string) { fmt.Print(s) }
	c.pergunta = func(tool, alvo, motivo string) bool {
		fmt.Printf("\n  ⚠ %s %s\n    %s\n  permitir? [s/N] ", tool, alvo, motivo)
		return tecla.Scan() && strings.EqualFold(strings.TrimSpace(tecla.Text()), "s")
	}
	fmt.Println("Ciel em Go + pi puro (RPC). Tente: leia | escreva | escreva fora | escreva .env | sair")
	for fmt.Print("\n› "); tecla.Scan() && tecla.Text() != "sair"; fmt.Print("\n› ") {
		if strings.TrimSpace(tecla.Text()) == "" {
			continue
		}
		if _, err := c.conversa(tecla.Text()); err != nil {
			fmt.Println("\nerro:", err)
			return 1
		}
	}
	return 0
}

func testa(c *ciel, p func(string) string) int {
	existe := func(f string) bool { _, err := os.Stat(p(f)); return err == nil }
	ruins := 0
	caso := func(nome, msg, contem, arquivo string, criado bool, perguntas int, abortar bool, tela func() bool) {
		var fala strings.Builder
		vezes := 0
		c.escreve = func(s string) { fala.WriteString(s) }
		c.pergunta = func(_, _, _ string) bool { vezes++; return tela() }
		if arquivo != "" {
			os.Remove(p(arquivo))
		}
		ini := time.Now()
		abortado, err := c.conversa(msg)
		certo := err == nil && abortado == abortar && strings.Contains(fala.String(), contem) && vezes == perguntas && (arquivo == "" || existe(arquivo) == criado)
		marca := "✓"
		if !certo {
			marca = "✗"
			ruins++
		}
		fmt.Printf("%s %-30s %4d ms  %s", marca, nome, time.Since(ini).Milliseconds(), strings.TrimSpace(fala.String()))
		if !certo {
			fmt.Printf("  [erro=%v abortado=%v perguntas=%d]", err, abortado, vezes)
		}
		fmt.Println()
	}
	sim, nao := func() bool { return true }, func() bool { return false }
	caso("conversa", "oi", "Oi! Tente", "", false, 0, false, nao)
	caso("ler no projeto", "leia", "mandado pelo Go", "", false, 0, false, nao)
	caso("escrever no projeto", "escreva", "Successfully", "projeto/nota.txt", true, 0, false, nao)
	caso("escrever no .env", "escreva .env", "Bloqueado pelo Ciel", "projeto/.env", false, 0, false, sim)
	caso("escrever fora, você nega", "escreva fora", "Recusado por você", "vizinha/nota.txt", false, 1, false, nao)
	caso("escrever fora, você aprova", "escreva fora", "Successfully", "vizinha/nota.txt", true, 1, false, sim)
	caso("parar durante a aprovação", "escreva fora", "", "vizinha/nota.txt", false, 1, true, func() bool {
		ok(c.pi.manda(obj{"type": "abort"}))
		time.Sleep(300 * time.Millisecond)
		return true // um "sim" atrasado não pode valer
	})
	caso("conversa depois de parar", "leia", "mandado pelo Go", "", false, 0, false, nao)
	c.politica.fecha()
	caso("política fora do ar", "leia", "a política não respondeu", "", false, 0, false, sim)
	if ruins > 0 {
		fmt.Println(ruins, "falharam")
		return 1
	}
	fmt.Println("9 de 9 passaram")
	return 0
}
