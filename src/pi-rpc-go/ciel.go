package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
)

// filho é um processo que fala uma linha JSON por mensagem.
type filho struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

func abre(dir string, env []string, nome string, args ...string) (*filho, error) {
	c := exec.Command(nome, args...)
	c.Dir, c.Env, c.Stderr = dir, env, os.Stderr
	in, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	return &filho{c, in, bufio.NewReader(out)}, c.Start()
}

func (f *filho) manda(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = f.in.Write(append(b, '\n'))
	return err
}

func (f *filho) le(v any) error {
	b, err := f.out.ReadBytes('\n') // só LF separa mensagens
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func (f *filho) fecha() { f.in.Close(); f.cmd.Wait() }

type evento struct {
	Type, ID, Method, Title, Placeholder, Error string
	Success                                     *bool
	Aborted                                     bool
	AssistantMessageEvent                       struct{ Type, Delta string }
	Message                                     struct{ Role, StopReason, ErrorMessage string }
}

type ciel struct {
	pi, politica *filho
	cwd, perfil  string
	n            int
	pergunta     func(tool, alvo, motivo string) bool // a tela
	escreve      func(string)                         // o texto do modelo
}

// decide passa a ferramenta pela política em Go. Qualquer falha bloqueia.
func (c *ciel) decide(pedido string) string {
	var p struct {
		Tool  string
		Input struct{ Command, Path string }
	}
	if json.Unmarshal([]byte(pedido), &p) != nil || p.Tool == "" {
		return "Bloqueado pelo Ciel: pedido inválido."
	}
	c.n++
	var r struct {
		ID       int
		Status   string
		Findings []struct{ Reason string }
	}
	call := obj{"mode": "build", "builtin": true, "cwd": c.cwd, "root": c.cwd, "profile": c.perfil, "tool": p.Tool, "command": p.Input.Command, "path": p.Input.Path, "argv": []string{}, "destructive": false, "permissionGate": true, "protectedPaths": true}
	if c.politica.manda(obj{"id": c.n, "type": "evaluate", "call": call, "history": []any{}}) != nil || c.politica.le(&r) != nil || r.ID != c.n {
		return "Bloqueado pelo Ciel: a política não respondeu."
	}
	motivo := r.Status
	if len(r.Findings) > 0 {
		motivo = r.Findings[0].Reason
	}
	switch {
	case r.Status == "allow":
		return "allow"
	case r.Status != "ask":
		return "Bloqueado pelo Ciel: " + motivo
	case c.pergunta(p.Tool, p.Input.Command+p.Input.Path, motivo):
		return "allow"
	}
	return "Recusado por você: " + motivo
}

// conversa manda uma mensagem e só volta quando o pi termina o turno.
func (c *ciel) conversa(msg string) (abortado bool, err error) {
	if err = c.pi.manda(obj{"id": "p", "type": "prompt", "message": msg}); err != nil {
		return
	}
	var falha error
	for {
		var e evento
		if err = c.pi.le(&e); err != nil {
			return
		}
		switch {
		case e.Type == "response" && e.Success != nil && !*e.Success:
			return false, errors.New(e.Error)
		case e.Type == "message_update" && e.AssistantMessageEvent.Type == "text_delta":
			c.escreve(e.AssistantMessageEvent.Delta)
		case e.Type == "message_end" && e.Message.Role == "assistant":
			falha = nil
			if e.Message.StopReason == "error" {
				falha = errors.New(e.Message.ErrorMessage)
			}
		case e.Type == "extension_ui_request" && e.Method == "input" && e.Title == "ciel:tool_call":
			err = c.pi.manda(obj{"type": "extension_ui_response", "id": e.ID, "value": c.decide(e.Placeholder)})
		case e.Type == "extension_ui_request" && (e.Method == "select" || e.Method == "confirm" || e.Method == "input" || e.Method == "editor"):
			err = c.pi.manda(obj{"type": "extension_ui_response", "id": e.ID, "cancelled": true})
		case e.Type == "agent_settled":
			return e.Aborted, falha
		}
		if err != nil {
			return
		}
	}
}
