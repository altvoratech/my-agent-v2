package rpc

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"os/exec"
	"time"
)

// StartWeb uses a fixed identity, not --continue (which could select another tab).
func StartWeb(entry, cwd, profile, dir, id string) (*Client, error) {
	return startWeb(entry, cwd, profile, dir, id, nil)
}

// StartTester liga um motor à parte: lê e roda comandos, sem a ferramenta de escrita.
func StartTester(entry, cwd, profile, dir, id, prompt string) (*Client, error) {
	return startWeb(entry, cwd, profile, dir, id, []string{"MY_AGENT_TESTER=1", "MY_AGENT_TOOLS=read,bash,ask_question,tasklist"}, "--append-system-prompt", prompt)
}

func startWeb(entry, cwd, profile, dir, id string, env []string, args ...string) (*Client, error) {
	cmd := exec.Command("node", append([]string{entry, "--no-extensions", "--session-id", id, "--session-dir", dir}, args...)...)
	cmd.Dir = cwd
	exe, _ := os.Executable()
	cmd.Env = append(os.Environ(), "MY_AGENT_DIR="+profile, "MY_AGENT_BIN="+exe, "MY_AGENT_TESTER=0")
	cmd.Env = append(cmd.Env, env...)
	cmd.Stderr = log.Writer()
	// Um neto preso ao stderr não pode segurar o encerramento.
	cmd.WaitDelay = 2 * time.Second
	isolateSignals(cmd)
	return start(cmd, 2*time.Second)
}

type Model struct {
	Provider string `json:"provider"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Context  int    `json:"contextWindow,omitempty"`
	// Thinking lista os níveis que o pi aceita neste modelo; só "off" quer dizer que não raciocina.
	Thinking []string `json:"thinking,omitempty"`
}

type WebState struct {
	Mode        string  `json:"mode"`
	PendingMode string  `json:"pendingMode,omitempty"`
	Models      []Model `json:"models"`
	Tools       []struct {
		Name               string `json:"name"`
		Description        string `json:"description"`
		Active             bool   `json:"active"`
		MayRequireApproval bool   `json:"mayRequireApproval"`
	} `json:"tools"`
}

func (c *Client) WebState(ctx context.Context) (WebState, error) {
	var state WebState
	raw, err := c.call(ctx, "get_web_state")
	if err == nil {
		err = json.Unmarshal(raw, &state)
	}
	return state, err
}

func (c *Client) SetModel(ctx context.Context, provider, id string) error {
	_, err := c.invoke(ctx, command{Type: "set_model", Provider: provider, ModelID: id})
	return err
}

func (c *Client) SetEffort(ctx context.Context, level string) error {
	_, err := c.invoke(ctx, command{Type: "set_thinking_level", Level: level})
	return err
}

// Compact resume a conversa para liberar contexto. Chama o modelo, então demora.
func (c *Client) Compact(ctx context.Context) error {
	_, err := c.call(ctx, "compact")
	return err
}

func (c *Client) Messages(ctx context.Context) (json.RawMessage, error) {
	return c.call(ctx, "get_messages")
}

// Decide answers an approval request with "approve", "refuse" or "" (cancel). Dialog responses have
// no RPC acknowledgement; the runtime owns the decision.
func (c *Client) Decide(ctx context.Context, id, decision string) error {
	return c.reply(ctx, command{Type: "extension_ui_response", ID: id, Decision: decision, Cancelled: decision == ""})
}

// Answer responde a uma pergunta do modelo; o que faltar conta como pulado.
func (c *Client) Answer(ctx context.Context, id string, answers map[string]string) error {
	return c.reply(ctx, command{Type: "extension_ui_response", ID: id, Answers: answers})
}

func (c *Client) reply(ctx context.Context, v command) error {
	select {
	case c.writes <- v:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-c.stopped:
		return c.err
	}
}
